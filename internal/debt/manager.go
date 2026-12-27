package debt

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"math/rand"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/robfig/cron/v3"
	"hermes-agent/internal/agent"
	"hermes-agent/internal/database"
	"hermes-agent/internal/memory"
)

var validAccountIDRe = regexp.MustCompile(`^[A-Za-z0-9_\-\.]{1,64}$`)

// SanitizeAccountID ensures account_id contains only safe identifier characters
// before substituting into server-stored parameterized SQL templates.
func SanitizeAccountID(id string) (string, error) {
	trimmed := strings.TrimSpace(id)
	if !validAccountIDRe.MatchString(trimmed) {
		return "", fmt.Errorf("invalid account_id format")
	}
	return trimmed, nil
}

type Manager struct {
	mu      sync.Mutex
	store   *memory.LocalStore
	dbMgr   *database.Manager
	agent   *agent.Agent
	sender  agent.ChannelSender
	cron    *cron.Cron
	entries map[int64]cron.EntryID
	running map[int64]bool
	started bool
}

func NewManager(store *memory.LocalStore, dbMgr *database.Manager, ag *agent.Agent, sender agent.ChannelSender) *Manager {
	return &Manager{
		store:   store,
		dbMgr:   dbMgr,
		agent:   ag,
		sender:  sender,
		cron:    cron.New(cron.WithSeconds()),
		entries: make(map[int64]cron.EntryID),
		running: make(map[int64]bool),
	}
}

func (m *Manager) Start() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.started {
		return nil
	}

	campaigns, err := m.store.ListDebtCampaigns()
	if err != nil {
		return fmt.Errorf("failed to load debt campaigns: %w", err)
	}
	for _, c := range campaigns {
		if c.Status == "active" {
			_ = m.scheduleCampaignLocked(c)
		}
	}
	m.cron.Start()
	m.started = true
	log.Printf("[DebtManager] Started with %d active follow-up schedules", len(m.entries))
	return nil
}

func (m *Manager) Stop() {
	m.mu.Lock()
	if !m.started {
		m.mu.Unlock()
		return
	}
	ctx := m.cron.Stop()
	m.started = false
	m.mu.Unlock()
	<-ctx.Done()
}

func (m *Manager) scheduleCampaignLocked(c memory.DebtCampaign) error {
	if entryID, ok := m.entries[c.ID]; ok {
		m.cron.Remove(entryID)
		delete(m.entries, c.ID)
	}

	spec := strings.TrimSpace(c.CronExpr)
	if spec == "" {
		spec = "0 9 * * *"
	}
	if len(strings.Fields(spec)) == 5 {
		spec = "0 " + spec
	}

	cid := c.ID
	entryID, err := m.cron.AddFunc(spec, func() {
		m.RunCampaignCycle(cid, false)
	})
	if err != nil {
		return err
	}
	m.entries[c.ID] = entryID
	return nil
}

func (m *Manager) unscheduleCampaignLocked(campaignID int64) {
	if entryID, ok := m.entries[campaignID]; ok {
		m.cron.Remove(entryID)
		delete(m.entries, campaignID)
	}
}

// ResolveDefaultCountryCode determines the business/company dialing prefix from AdminPhone or Whitelist.
func (m *Manager) ResolveDefaultCountryCode(c *memory.DebtCampaign) string {
	if c != nil {
		if cc := memory.ExtractCountryCode(c.AdminPhone); cc != "" {
			return cc
		}
	}
	if m.store != nil {
		if cc := memory.ExtractCountryCode(m.store.GetFirstAdminWhatsAppPhone()); cc != "" {
			return cc
		}
	}
	return ""
}

// ResolveTargetPhone formats a debtor's raw phone with the company/admin dialing code when stored locally.
func (m *Manager) ResolveTargetPhone(c *memory.DebtCampaign, rawPhone string) string {
	cc := m.ResolveDefaultCountryCode(c)
	if cc == "" {
		digits := memory.NormalizePhone(rawPhone)
		local := strings.TrimLeft(digits, "0")
		if len(local) == 9 && (strings.HasPrefix(local, "70") || strings.HasPrefix(local, "71") || strings.HasPrefix(local, "73") || strings.HasPrefix(local, "77") || strings.HasPrefix(local, "78")) {
			cc = "967"
		}
	}
	return memory.FormatInternationalPhone(rawPhone, cc)
}

func (m *Manager) identityNames() (companyName, assistantName, assistantRole string) {
	if m != nil && m.agent != nil {
		cfg := m.agent.GetConfig()
		companyName = strings.TrimSpace(cfg.CompanyName)
		assistantName = strings.TrimSpace(cfg.AssistantName)
		assistantRole = strings.TrimSpace(cfg.AssistantRole)
	}
	if assistantName == "" {
		assistantName = "Orvio AI"
	}
	return companyName, assistantName, assistantRole
}

func (m *Manager) CreateDraft(c *memory.DebtCampaign, targets []memory.DebtTarget) error {
	c.Status = "draft"
	if strings.TrimSpace(c.CronExpr) == "" {
		c.CronExpr = "0 9 * * *"
	}
	if strings.TrimSpace(c.AdminPhone) == "" {
		c.AdminPhone = m.store.GetFirstAdminWhatsAppPhone()
	}
	if strings.TrimSpace(c.MessageTemplate) == "" {
		companyName, _, assistantRole := m.identityNames()
		if companyName != "" {
			if assistantRole != "" {
				c.MessageTemplate = "السلام عليكم أستاذ {{name}}، يعطيك العافية.\nمعك {{assistant_name}}، {{assistant_role}} لدى *{{company}}*، بس حبيت أذكرك بشكل ودي إن الرصيد الحالي في حسابك هو *{{balance}} {{currency}}*.\nممكن تفيدنا متى يناسبك السداد أو لو حاب نراجع الحساب سوا؟"
			} else {
				c.MessageTemplate = "السلام عليكم أستاذ {{name}}، يعطيك العافية.\nمعك {{assistant_name}} من *{{company}}*، بس حبيت أذكرك بشكل ودي إن الرصيد الحالي في حسابك هو *{{balance}} {{currency}}*.\nممكن تفيدنا متى يناسبك السداد أو لو حاب نراجع الحساب سوا؟"
			}
		} else {
			c.MessageTemplate = "السلام عليكم أستاذ {{name}}، يعطيك العافية.\nبس حبيت أذكرك بشكل ودي إن الرصيد الحالي في حسابك هو *{{balance}} {{currency}}*.\nممكن تفيدنا متى يناسبك السداد أو لو حاب نراجع الحساب سوا؟"
		}
	}
	for i := range targets {
		if strings.TrimSpace(targets[i].Phone) != "" {
			targets[i].PhoneNormalized = m.ResolveTargetPhone(c, targets[i].Phone)
		}
	}
	return m.store.CreateDebtCampaign(c, targets)
}

func (m *Manager) ApproveAndStart(campaignID int64, cronExpr, messageTemplate, adminPhone string) error {
	if strings.TrimSpace(adminPhone) == "" {
		if c, _, err := m.store.GetDebtCampaign(campaignID); err == nil && c.AdminPhone == "" {
			adminPhone = m.store.GetFirstAdminWhatsAppPhone()
		}
	}
	if err := m.store.ApproveDebtCampaign(campaignID, cronExpr, messageTemplate, adminPhone); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("حملة المديونيات رقم %d غير موجودة (ربما تم حذفها سابقاً). يجب أولاً إعادة إنشائها عبر create_debt_campaign_draft ثم اعتمادها عبر approve_and_start_debt_campaign برقمها الجديد؛ وممنوع استخدام send_whatsapp_alert أو create_scheduled_task كبديل لأن ذلك يعطل استقبال ردود العميل", campaignID)
		}
		return err
	}

	c, _, err := m.store.GetDebtCampaign(campaignID)
	if err != nil {
		return err
	}

	m.mu.Lock()
	err = m.scheduleCampaignLocked(*c)
	m.mu.Unlock()
	if err != nil {
		return fmt.Errorf("تم التفعيل لكن تعذر جدولة المهمة (%s): %w", c.CronExpr, err)
	}

	go m.RunCampaignCycle(campaignID, true)
	return nil
}

func (m *Manager) PauseCampaign(campaignID int64) error {
	m.mu.Lock()
	m.unscheduleCampaignLocked(campaignID)
	m.mu.Unlock()
	return m.store.UpdateDebtCampaignStatus(campaignID, "paused")
}

func (m *Manager) ResumeCampaign(campaignID int64) error {
	if err := m.store.UpdateDebtCampaignStatus(campaignID, "active"); err != nil {
		return err
	}
	c, _, err := m.store.GetDebtCampaign(campaignID)
	if err != nil {
		return err
	}
	m.mu.Lock()
	err = m.scheduleCampaignLocked(*c)
	m.mu.Unlock()
	return err
}

func (m *Manager) CancelCampaign(campaignID int64) error {
	m.mu.Lock()
	m.unscheduleCampaignLocked(campaignID)
	m.mu.Unlock()
	return m.store.UpdateDebtCampaignStatus(campaignID, "cancelled")
}

func (m *Manager) DeleteCampaign(campaignID int64) error {
	m.mu.Lock()
	m.unscheduleCampaignLocked(campaignID)
	m.mu.Unlock()
	return m.store.DeleteDebtCampaign(campaignID)
}

func (m *Manager) RunNow(campaignID int64) {
	go m.RunCampaignCycle(campaignID, false)
}

func (m *Manager) StopCustomer(targetID int64) error {
	return m.store.UpdateDebtTargetStatus(targetID, "stopped", "", "", "إيقاف يدوي من الإدارة", false)
}

func (m *Manager) UpdateTargetStatus(targetID int64, status string) error {
	return m.store.UpdateDebtTargetStatus(targetID, status, "", "", "", false)
}

// ShouldSkipFollowup returns true if the customer must NOT receive automated follow-up reminders.
func ShouldSkipFollowup(t memory.DebtTarget) bool {
	if strings.TrimSpace(t.PhoneNormalized) == "" {
		return true
	}
	switch t.Status {
	case "no_phone", "promised_to_pay", "paid", "stopped":
		return true
	default:
		return false
	}
}

func formatBalanceNumber(v float64) string {
	rounded := math.Round(v*100) / 100
	intPart := int64(math.Abs(rounded))
	frac := math.Abs(rounded) - float64(intPart)

	s := strconv.FormatInt(intPart, 10)
	var parts []string
	for len(s) > 3 {
		parts = append([]string{s[len(s)-3:]}, parts...)
		s = s[:len(s)-3]
	}
	parts = append([]string{s}, parts...)
	res := strings.Join(parts, ",")
	if v < 0 {
		res = "-" + res
	}
	if frac > 0.005 {
		res += fmt.Sprintf("%.2f", frac)[1:]
	}
	return res
}

func renderDebtMessage(template string, t memory.DebtTarget, campaignCurrency, companyName, assistantName, assistantRole string) string {
	cur := strings.TrimSpace(t.Currency)
	if cur == "" {
		cur = strings.TrimSpace(campaignCurrency)
	}
	companyName = strings.TrimSpace(companyName)
	assistantName = strings.TrimSpace(assistantName)
	assistantRole = strings.TrimSpace(assistantRole)
	if assistantName == "" {
		assistantName = "Orvio AI"
	}
	r := strings.NewReplacer(
		"{{name}}", t.CustomerName,
		"{{balance}}", formatBalanceNumber(t.Balance),
		"{{currency}}", cur,
		"{{account_id}}", t.AccountID,
		"{{company}}", companyName,
		"{{company_name}}", companyName,
		"{{assistant_name}}", assistantName,
		"{{assistant_role}}", assistantRole,
		"{{role}}", assistantRole,
	)
	rendered := r.Replace(template)
	if companyName != "" && !strings.Contains(strings.ToLower(rendered), strings.ToLower(companyName)) {
		if strings.Contains(rendered, "إدارة الحسابات") {
			rendered = strings.Replace(rendered, "إدارة الحسابات", "إدارة الحسابات — "+companyName, 1)
		} else {
			rendered = strings.TrimRight(rendered, "\r\n ") + "\n— " + companyName
		}
	}
	return rendered
}

func (m *Manager) RunCampaignCycle(campaignID int64, isInitial bool) {
	m.mu.Lock()
	if m.running[campaignID] {
		m.mu.Unlock()
		return
	}
	m.running[campaignID] = true
	m.mu.Unlock()

	defer func() {
		m.mu.Lock()
		delete(m.running, campaignID)
		m.mu.Unlock()
	}()

	c, targets, err := m.store.GetDebtCampaign(campaignID)
	if err != nil {
		log.Printf("[DebtManager] Failed to load campaign %d: %v", campaignID, err)
		return
	}
	if c.Status != "active" {
		return
	}

	sentThisCycle := 0
	for _, t := range targets {
		// Re-check campaign status before each dispatch so pause/cancel takes effect immediately
		latestC, _, err := m.store.GetDebtCampaign(campaignID)
		if err != nil || latestC.Status != "active" {
			break
		}

		if ShouldSkipFollowup(t) {
			continue
		}

		// Live balance re-check on scheduled daily runs if balance query SQL was captured
		if !isInitial && strings.TrimSpace(c.BalanceQuerySQL) != "" && m.dbMgr != nil && m.dbMgr.IsConnected() {
			if liveBal, ok := m.QueryCustomerBalanceValue(c, &t); ok {
				t.Balance = liveBal
				_ = m.store.UpdateDebtTargetBalance(t.ID, liveBal)
				if liveBal <= 0 {
					_ = m.store.UpdateDebtTargetStatus(t.ID, "paid", "", "", "تم السداد بالكامل (تحديث تلقائي من قاعدة البيانات)", false)
					continue
				}
			}
		}

		if m.sender == nil {
			log.Printf("[DebtManager] ChannelSender is nil, skipping WhatsApp send for target %d", t.ID)
			continue
		}

		destPhone := m.ResolveTargetPhone(c, t.PhoneNormalized)
		if destPhone == "" {
			destPhone = m.ResolveTargetPhone(c, t.Phone)
		}
		if destPhone != "" && destPhone != t.PhoneNormalized {
			t.PhoneNormalized = destPhone
			_ = m.store.UpdateDebtTargetPhone(t.ID, destPhone)
		}
		if destPhone == "" {
			continue
		}

		companyName, assistantName, assistantRole := m.identityNames()
		msg := renderDebtMessage(c.MessageTemplate, t, c.Currency, companyName, assistantName, assistantRole)
		if err := m.sender.SendWhatsApp(destPhone, msg); err != nil {
			log.Printf("[DebtManager] Failed to send WhatsApp to %s (%s): %v", t.CustomerName, destPhone, err)
			_ = m.store.UpdateDebtTargetStatus(t.ID, "", "", "", "تعذر الإرسال عبر واتساب: "+err.Error(), false)
			continue
		}

		_ = m.store.RecordDebtTargetSent(t.ID, time.Now())
		_ = m.store.AddChatMessage(&memory.ChatMessage{
			SessionID: memory.DebtCustomerSessionID(c.ID, t.ID),
			Role:      "assistant",
			Content:   msg,
		})
		sentThisCycle++

		// Anti-ban throttling: random 8-14 second pause between WhatsApp messages
		delay := time.Duration(8+rand.Intn(7)) * time.Second
		time.Sleep(delay)
	}

	_ = m.store.UpdateDebtCampaignLastRun(campaignID, time.Now())
	log.Printf("[DebtManager] Campaign %d cycle complete (initial=%v, sent=%d)", campaignID, isInitial, sentThisCycle)

	if !isInitial {
		_ = m.SendManagerReport(campaignID)
	}
}

func (m *Manager) resolveAdminPhone(c *memory.DebtCampaign) string {
	if c != nil && strings.TrimSpace(c.AdminPhone) != "" {
		return memory.NormalizePhone(c.AdminPhone)
	}
	return m.store.GetFirstAdminWhatsAppPhone()
}

func (m *Manager) NotifyManager(c *memory.DebtCampaign, msg string) {
	if m.sender == nil {
		return
	}
	adminPhone := m.ResolveTargetPhone(c, m.resolveAdminPhone(c))
	if adminPhone == "" {
		adminPhone = m.resolveAdminPhone(c)
	}
	if adminPhone == "" {
		log.Printf("[DebtManager] Cannot notify manager: no admin WhatsApp phone configured")
		return
	}
	if err := m.sender.SendWhatsApp(adminPhone, msg); err != nil {
		log.Printf("[DebtManager] Failed notifying manager (%s): %v", adminPhone, err)
		return
	}
	if m.store != nil {
		_ = m.store.AddChatMessage(&memory.ChatMessage{
			SessionID: "whatsapp:" + adminPhone,
			Role:      "assistant",
			Content:   msg,
		})
	}
}

func (m *Manager) BuildManagerReport(campaignID int64) (string, error) {
	c, targets, err := m.store.GetDebtCampaign(campaignID)
	if err != nil {
		return "", err
	}

	var promised []memory.DebtTarget
	var stmtReqs []memory.DebtTarget
	var disputes []memory.DebtTarget
	for _, t := range targets {
		switch t.Status {
		case "promised_to_pay":
			promised = append(promised, t)
		case "disputed":
			disputes = append(disputes, t)
		}
		if t.StatementRequested || t.Status == "statement_requested" {
			stmtReqs = append(stmtReqs, t)
		}
	}

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("📊 *تقرير متابعة المديونيات: %s*\n", c.Name))
	sb.WriteString(fmt.Sprintf("⏰ التوقيت: %s\n", time.Now().Format("2006-01-02 15:04")))
	sb.WriteString(fmt.Sprintf("• إجمالي العملاء بالحملة: %d | المرسل لهم: %d | قيد المتابعة اليومية: %d | مسدد: %d\n",
		c.Stats.TotalTargets, c.Stats.SentCount, c.Stats.ActiveFollowup, c.Stats.PaidCount))

	sb.WriteString(fmt.Sprintf("\n🤝 *العملاء الذين وعدوا بالسداد (%d) — تم إيقاف مراسلتهم تلقائياً:*\n", len(promised)))
	if len(promised) == 0 {
		sb.WriteString("• لا يوجد وعود سداد مسجلة حتى الآن.\n")
	} else {
		for i, t := range promised {
			sb.WriteString(fmt.Sprintf("%d. *%s* (الرصيد: %s %s)\n   📅 الموعد: %s",
				i+1, t.CustomerName, formatBalanceNumber(t.Balance), nonEmpty(t.Currency, c.Currency), nonEmpty(t.PromiseDate, "غير محدد")))
			if t.PromiseAmount != "" {
				sb.WriteString(fmt.Sprintf(" | 💰 المبلغ: %s", t.PromiseAmount))
			}
			if t.PromiseNote != "" {
				sb.WriteString(fmt.Sprintf("\n   📝 ملاحظة: %s", t.PromiseNote))
			}
			sb.WriteString("\n")
		}
	}

	if len(stmtReqs) > 0 {
		sb.WriteString(fmt.Sprintf("\n📄 *طلبات كشف حساب رسمي (تتطلب إرساله موقعاً ومختوماً من الإدارة) (%d):*\n", len(stmtReqs)))
		for i, t := range stmtReqs {
			sb.WriteString(fmt.Sprintf("%d. *%s* (%s) — %s\n", i+1, t.CustomerName, t.Phone, nonEmpty(t.PromiseNote, "طلب كشف حساب للمطابقة")))
		}
	}

	if len(disputes) > 0 {
		sb.WriteString(fmt.Sprintf("\n⚠️ *اعتراضات تحتاج مراجعة الإدارة (%d):*\n", len(disputes)))
		for i, t := range disputes {
			sb.WriteString(fmt.Sprintf("%d. *%s* (%s) — %s\n", i+1, t.CustomerName, t.Phone, nonEmpty(t.PromiseNote, t.LastCustomerMessage)))
		}
	}

	return sb.String(), nil
}

func (m *Manager) SendManagerReport(campaignID int64) error {
	c, _, err := m.store.GetDebtCampaign(campaignID)
	if err != nil {
		return err
	}
	report, err := m.BuildManagerReport(campaignID)
	if err != nil {
		return err
	}
	m.NotifyManager(c, report)
	return nil
}

func nonEmpty(v, fallback string) string {
	if strings.TrimSpace(v) != "" {
		return v
	}
	return fallback
}

// QueryCustomerBalanceValue evaluates campaign.BalanceQuerySQL for one sanitized account_id.
func (m *Manager) QueryCustomerBalanceValue(c *memory.DebtCampaign, t *memory.DebtTarget) (float64, bool) {
	if strings.TrimSpace(c.BalanceQuerySQL) == "" || m.dbMgr == nil || !m.dbMgr.IsConnected() {
		return t.Balance, false
	}
	safeID, err := SanitizeAccountID(t.AccountID)
	if err != nil {
		return t.Balance, false
	}
	sqlText := strings.ReplaceAll(c.BalanceQuerySQL, "{{ACCOUNT_ID}}", safeID)
	res, err := m.dbMgr.ExecuteQuery(sqlText, 5)
	if err != nil || len(res.Rows) == 0 || len(res.Columns) == 0 {
		return t.Balance, false
	}
	// Prefer a column named balance/رصيد, otherwise take first numeric column
	var candidate interface{}
	row0 := res.Rows[0]
	for _, col := range res.Columns {
		low := strings.ToLower(col)
		if strings.Contains(low, "bal") || strings.Contains(low, "رصيد") || strings.Contains(low, "debt") || strings.Contains(low, "amount") {
			candidate = row0[col]
			break
		}
	}
	if candidate == nil {
		for _, col := range res.Columns {
			if _, ok := toFloat(row0[col]); ok {
				candidate = row0[col]
				break
			}
		}
	}
	if f, ok := toFloat(candidate); ok {
		return f, true
	}
	return t.Balance, false
}

func toFloat(v interface{}) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case float32:
		return float64(x), true
	case int:
		return float64(x), true
	case int64:
		return float64(x), true
	case string:
		clean := strings.ReplaceAll(strings.TrimSpace(x), ",", "")
		if f, err := strconv.ParseFloat(clean, 64); err == nil {
			return f, true
		}
	}
	return 0, false
}

func formatQueryRowsText(res *database.QueryResult) string {
	if res == nil || len(res.Rows) == 0 {
		return "لا توجد حركات مسجلة."
	}
	var sb strings.Builder
	for i, row := range res.Rows {
		var pairs []string
		for _, col := range res.Columns {
			if v, exists := row[col]; exists && v != nil {
				val := fmt.Sprintf("%v", v)
				if strings.TrimSpace(val) != "" {
					pairs = append(pairs, fmt.Sprintf("%s: %s", col, val))
				}
			}
		}
		sb.WriteString(fmt.Sprintf("%d) %s\n", i+1, strings.Join(pairs, " | ")))
	}
	return sb.String()
}

// HasActiveDebtCustomer returns true if senderPhone belongs to an active debt campaign target.
func (m *Manager) HasActiveDebtCustomer(senderPhone string) bool {
	if m == nil || m.store == nil {
		return false
	}
	c, t, err := m.store.GetActiveDebtTargetByPhone(senderPhone)
	return err == nil && c != nil && t != nil
}

// HandleInboundDebtCustomer implements the WhatsApp inbound router hook for active debtors.
func (m *Manager) HandleInboundDebtCustomer(senderPhone, text string) (bool, string) {
	c, t, err := m.store.GetActiveDebtTargetByPhone(senderPhone)
	if err != nil || c == nil || t == nil {
		return false, ""
	}

	_ = m.store.RecordDebtTargetInbound(t.ID, text, time.Now())

	cctx := agent.CustomerDebtContext{
		CampaignID:   c.ID,
		CampaignName: c.Name,
		TargetID:     t.ID,
		AccountID:    t.AccountID,
		CustomerName: t.CustomerName,
		Balance:      t.Balance,
		Currency:     nonEmpty(t.Currency, c.Currency),
		Status:       t.Status,
		GetMyBalance: func() (string, error) {
			if bal, ok := m.QueryCustomerBalanceValue(c, t); ok {
				_ = m.store.UpdateDebtTargetBalance(t.ID, bal)
				return fmt.Sprintf("الرصيد الحالي المحدّث في النظام: %s %s", formatBalanceNumber(bal), nonEmpty(t.Currency, c.Currency)), nil
			}
			return fmt.Sprintf("الرصيد المسجل: %s %s", formatBalanceNumber(t.Balance), nonEmpty(t.Currency, c.Currency)), nil
		},
		GetMyMovements: func() (string, error) {
			if strings.TrimSpace(c.StatementQuerySQL) == "" || m.dbMgr == nil || !m.dbMgr.IsConnected() {
				return fmt.Sprintf("الرصيد القائم: %s %s. (تفاصيل الحركات التفصيلية غير مفعلة لهذا الحساب، يمكنك طلب كشف حساب رسمي موقع ومختوم من الإدارة).", formatBalanceNumber(t.Balance), nonEmpty(t.Currency, c.Currency)), nil
			}
			safeID, err := SanitizeAccountID(t.AccountID)
			if err != nil {
				return "", err
			}
			sqlText := strings.ReplaceAll(c.StatementQuerySQL, "{{ACCOUNT_ID}}", safeID)
			res, err := m.dbMgr.ExecuteQuery(sqlText, 15)
			if err != nil {
				return fmt.Sprintf("تعذر جلب الحركات اللحظية، الرصيد المسجل: %s %s.", formatBalanceNumber(t.Balance), nonEmpty(t.Currency, c.Currency)), nil
			}
			return formatQueryRowsText(res), nil
		},
		RecordPromise: func(promiseDate, promiseAmount, note string) (string, error) {
			if err := m.store.UpdateDebtTargetStatus(t.ID, "promised_to_pay", promiseDate, promiseAmount, note, false); err != nil {
				return "", err
			}
			custPhone := nonEmpty(t.PhoneNormalized, t.Phone)
			alert := fmt.Sprintf("🤝 *وعد بالسداد — تم إيقاف المراسلة اليومية للعميل تلقائياً*\n• الحملة: %s\n• العميل: %s (رقم واتساب: %s)\n• الرصيد: %s %s\n• الموعد الموعود: %s\n• المبلغ الموعود: %s\n• ملاحظة: %s",
				c.Name, t.CustomerName, custPhone, formatBalanceNumber(t.Balance), nonEmpty(t.Currency, c.Currency),
				nonEmpty(promiseDate, "غير محدد"), nonEmpty(promiseAmount, "كامل الرصيد"), note)
			m.NotifyManager(c, alert)
			return "تم تسجيل وعد السداد وإيقاف المتابعة اليومية للعميل وإرسال إشعار فوري للمدير.", nil
		},
		RequestStampedStatement: func(note string) (string, error) {
			if err := m.store.UpdateDebtTargetStatus(t.ID, "", "", "", note, true); err != nil {
				return "", err
			}
			custPhone := nonEmpty(t.PhoneNormalized, t.Phone)
			alert := fmt.Sprintf("📄 *طلب كشف حساب رسمي موقع ومختوم*\n• الحملة: %s\n• العميل: %s (رقم واتساب: %s)\n• الرصيد: %s %s\n• التفاصيل: %s\nيرجى إصدار الكشف وإرساله للعميل موقعاً ومختوماً من الإدارة.",
				c.Name, t.CustomerName, custPhone, formatBalanceNumber(t.Balance), nonEmpty(t.Currency, c.Currency), nonEmpty(note, "طلب كشف حساب للمطابقة"))
			m.NotifyManager(c, alert)
			return "تم تسجيل طلب كشف الحساب الرسمي وإشعار الإدارة لإصداره موقعاً ومختوماً.", nil
		},
		RecordDispute: func(reason string) (string, error) {
			if err := m.store.UpdateDebtTargetStatus(t.ID, "disputed", "", "", reason, false); err != nil {
				return "", err
			}
			custPhone := nonEmpty(t.PhoneNormalized, t.Phone)
			alert := fmt.Sprintf("⚠️ *ملاحظة / اعتراض عميل يحتاج مراجعة الإدارة*\n• الحملة: %s\n• العميل: %s (رقم واتساب: %s)\n• الرصيد: %s %s\n• السبب: %s",
				c.Name, t.CustomerName, custPhone, formatBalanceNumber(t.Balance), nonEmpty(t.Currency, c.Currency), reason)
			m.NotifyManager(c, alert)
			return "تم تسجيل الاعتراض وإحالته للإدارة المالية للمراجعة.", nil
		},
	}

	sessionID := memory.DebtCustomerSessionID(c.ID, t.ID)
	reply, err := m.agent.ProcessCustomerDebtMessage(sessionID, text, cctx)
	if err != nil {
		log.Printf("[DebtManager] Customer reply error (c=%d, t=%d): %v", c.ID, t.ID, err)
		return true, "وصلت رسالتك يا غالي، جاري مراجعة الحساب مع القسم المالي وبرجع لك بعد شوي."
	}
	return true, reply
}

// ---------------- Agent Tool Interface Implementation ----------------

func (m *Manager) CreateDraftFromTool(reqJSON string) (string, error) {
	var payload struct {
		Name              string  `json:"name"`
		MinAmount         float64 `json:"min_amount"`
		Currency          string  `json:"currency"`
		CronExpr          string  `json:"cron_expr"`
		MessageTemplate   string  `json:"message_template"`
		BalanceQuerySQL   string  `json:"balance_query_sql"`
		StatementQuerySQL string  `json:"statement_query_sql"`
		AdminPhone        string  `json:"admin_phone"`
		Targets           []struct {
			AccountID    string  `json:"account_id"`
			CustomerName string  `json:"customer_name"`
			Phone        string  `json:"phone"`
			Balance      float64 `json:"balance"`
			Currency     string  `json:"currency"`
		} `json:"targets"`
	}
	if err := json.Unmarshal([]byte(reqJSON), &payload); err != nil {
		return "", fmt.Errorf("صيغة بيانات الحملة غير صالحة: %w", err)
	}
	if strings.TrimSpace(payload.Name) == "" {
		payload.Name = fmt.Sprintf("متابعة مديونيات %s", time.Now().Format("2006-01-02"))
	}
	if len(payload.Targets) == 0 {
		return "", fmt.Errorf("قائمة العملاء فارغة؛ يجب تمرير عميل واحد على الأقل")
	}

	c := &memory.DebtCampaign{
		Name:              payload.Name,
		MinAmount:         payload.MinAmount,
		Currency:          payload.Currency,
		CronExpr:          payload.CronExpr,
		MessageTemplate:   payload.MessageTemplate,
		BalanceQuerySQL:   payload.BalanceQuerySQL,
		StatementQuerySQL: payload.StatementQuerySQL,
		AdminPhone:        payload.AdminPhone,
	}
	targets := make([]memory.DebtTarget, 0, len(payload.Targets))
	for idx, item := range payload.Targets {
		accID := strings.TrimSpace(item.AccountID)
		if accID == "" {
			accID = fmt.Sprintf("CUST_%d", idx+1)
		}
		targets = append(targets, memory.DebtTarget{
			AccountID:    accID,
			CustomerName: item.CustomerName,
			Phone:        item.Phone,
			Balance:      item.Balance,
			Currency:     item.Currency,
		})
	}
	if err := m.CreateDraft(c, targets); err != nil {
		return "", err
	}
	created, _, err := m.store.GetDebtCampaign(c.ID)
	if err != nil {
		return fmt.Sprintf("تم إنشاء مسودة الحملة برقم %d.", c.ID), nil
	}
	companyName, assistantName, assistantRole := m.identityNames()
	preview := created.MessageTemplate
	if len(targets) > 0 {
		preview = renderDebtMessage(created.MessageTemplate, targets[0], created.Currency, companyName, assistantName, assistantRole)
	}
	b, _ := json.MarshalIndent(map[string]interface{}{
		"campaign_id":     created.ID,
		"name":            created.Name,
		"company_name":    companyName,
		"assistant_role":  assistantRole,
		"status":          created.Status,
		"cron_expr":       created.CronExpr,
		"stats":           created.Stats,
		"message_preview": preview,
	}, "", "  ")
	return string(b), nil
}

func (m *Manager) ApproveAndStartFromTool(campaignID int64, cronExpr, messageTemplate, adminPhone string) (string, error) {
	if err := m.ApproveAndStart(campaignID, cronExpr, messageTemplate, adminPhone); err != nil {
		return "", err
	}
	c, _, _ := m.store.GetDebtCampaign(campaignID)
	cronDesc := cronExpr
	if c != nil {
		cronDesc = c.CronExpr
	}
	return fmt.Sprintf("✅ تمت الموافقة على الحملة رقم %d، وبدأت المراسلة المبدئية عبر الواتساب مع جدولة المتابعة اليومية تلقائياً (%s).", campaignID, cronDesc), nil
}

func (m *Manager) GetReportFromTool(campaignID int64, sendToManager bool) (string, error) {
	if sendToManager {
		if err := m.SendManagerReport(campaignID); err != nil {
			return "", err
		}
	}
	return m.BuildManagerReport(campaignID)
}

func (m *Manager) ManageFromTool(campaignID int64, action string, targetID int64) (string, error) {
	switch strings.ToLower(strings.TrimSpace(action)) {
	case "pause":
		return "تم إيقاف الحملة مؤقتاً.", m.PauseCampaign(campaignID)
	case "resume":
		return "تم استئناف الحملة.", m.ResumeCampaign(campaignID)
	case "cancel":
		return "تم إلغاء الحملة بالكامل.", m.CancelCampaign(campaignID)
	case "run_now":
		m.RunNow(campaignID)
		return "تم بدء دورة متابعة فورية الآن في الخلفية.", nil
	case "stop_customer":
		if targetID <= 0 {
			return "", fmt.Errorf("target_id مطلوب لإيقاف مراسلة عميل محدد")
		}
		return "تم إيقاف مراسلة العميل المحدد.", m.StopCustomer(targetID)
	default:
		return "", fmt.Errorf("إجراء غير معروف: %s", action)
	}
}
