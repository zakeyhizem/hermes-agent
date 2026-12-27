package memory

import (
	"database/sql"
	"fmt"
	"strings"
	"time"
)

type DebtCampaignStats struct {
	TotalTargets       int     `json:"total_targets"`
	TotalDebt          float64 `json:"total_debt"`
	SentCount          int     `json:"sent_count"`
	PromisedCount      int     `json:"promised_count"`
	StatementReqCount  int     `json:"statement_req_count"`
	DisputedCount      int     `json:"disputed_count"`
	PaidCount          int     `json:"paid_count"`
	NoPhoneCount       int     `json:"no_phone_count"`
	ActiveFollowup     int     `json:"active_followup"`
}

type DebtCampaign struct {
	ID                int64             `json:"id"`
	Name              string            `json:"name"`
	MinAmount         float64           `json:"min_amount"`
	Currency          string            `json:"currency"`
	Status            string            `json:"status"` // draft, active, paused, completed, cancelled
	CronExpr          string            `json:"cron_expr"`
	MessageTemplate   string            `json:"message_template"`
	BalanceQuerySQL   string            `json:"balance_query_sql"`
	StatementQuerySQL string            `json:"statement_query_sql"`
	AdminPhone        string            `json:"admin_phone"`
	LastRunAt         *time.Time        `json:"last_run_at,omitempty"`
	CreatedAt         time.Time         `json:"created_at"`
	UpdatedAt         time.Time         `json:"updated_at"`
	Stats             DebtCampaignStats `json:"stats"`
}

type DebtTarget struct {
	ID                  int64      `json:"id"`
	CampaignID          int64      `json:"campaign_id"`
	AccountID           string     `json:"account_id"`
	CustomerName        string     `json:"customer_name"`
	Phone               string     `json:"phone"`
	PhoneNormalized     string     `json:"phone_normalized"`
	Balance             float64    `json:"balance"`
	Currency            string     `json:"currency"`
	Status              string     `json:"status"` // pending, no_phone, sent, replied, promised_to_pay, statement_requested, disputed, paid, stopped
	FollowupCount       int        `json:"followup_count"`
	LastSentAt          *time.Time `json:"last_sent_at,omitempty"`
	LastReplyAt         *time.Time `json:"last_reply_at,omitempty"`
	LastCustomerMessage string     `json:"last_customer_message"`
	PromiseDate         string     `json:"promise_date"`
	PromiseAmount       string     `json:"promise_amount"`
	PromiseNote         string     `json:"promise_note"`
	StatementRequested  bool       `json:"statement_requested"`
	UpdatedAt           time.Time  `json:"updated_at"`
}

// NormalizePhone extracts digits (including Arabic-Indic/Persian) and strips leading '+' or '00' international prefix.
func NormalizePhone(raw string) string {
	var b strings.Builder
	for _, r := range raw {
		switch {
		case r >= '0' && r <= '9':
			b.WriteRune(r)
		case r >= '٠' && r <= '٩':
			b.WriteRune('0' + (r - '٠'))
		case r >= '۰' && r <= '۹':
			b.WriteRune('0' + (r - '۰'))
		}
	}
	digits := b.String()
	for strings.HasPrefix(digits, "00") && len(digits) > 4 {
		digits = strings.TrimPrefix(digits, "00")
	}
	return digits
}

// ExtractCountryCode extracts common 2- or 3-digit dialing codes from a full international phone number.
func ExtractCountryCode(phone string) string {
	digits := NormalizePhone(phone)
	if digits == "" {
		return ""
	}
	threeDigits := []string{
		"967", "966", "965", "964", "963", "962", "968", "961",
		"971", "970", "972", "973", "974", "975", "976", "977",
		"212", "213", "216", "218", "249", "222", "252", "253",
	}
	for _, cc := range threeDigits {
		if strings.HasPrefix(digits, cc) && len(digits) > len(cc)+6 {
			return cc
		}
	}
	twoDigits := []string{"20", "90", "44", "33", "49", "39", "34", "81", "86", "91"}
	for _, cc := range twoDigits {
		if strings.HasPrefix(digits, cc) && len(digits) > len(cc)+6 {
			return cc
		}
	}
	return ""
}

// FormatInternationalPhone ensures a phone number carries a dialing code, using defaultCountryCode for <=10 digit local numbers.
func FormatInternationalPhone(rawPhone, defaultCountryCode string) string {
	trimmed := strings.TrimSpace(rawPhone)
	if strings.Contains(trimmed, "@") {
		return trimmed
	}
	explicitIntl := strings.HasPrefix(trimmed, "+")
	var b strings.Builder
	for _, r := range trimmed {
		switch {
		case r >= '0' && r <= '9':
			b.WriteRune(r)
		case r >= '٠' && r <= '٩':
			b.WriteRune('0' + (r - '٠'))
		case r >= '۰' && r <= '۹':
			b.WriteRune('0' + (r - '۰'))
		}
	}
	digits := b.String()
	if strings.HasPrefix(digits, "00") && len(digits) > 4 {
		explicitIntl = true
		digits = strings.TrimPrefix(digits, "00")
	}
	if digits == "" {
		return ""
	}
	if explicitIntl || len(digits) >= 11 {
		return digits
	}
	if defaultCountryCode != "" && !strings.HasPrefix(digits, defaultCountryCode) {
		local := strings.TrimLeft(digits, "0")
		if local != "" {
			return defaultCountryCode + local
		}
	}
	return digits
}

// PhoneMatches checks if two phone numbers represent the same WhatsApp subscriber
// using exact normalized equality or matching trailing 9 digits.
func PhoneMatches(a, b string) bool {
	na := NormalizePhone(a)
	nb := NormalizePhone(b)
	if na == "" || nb == "" {
		return false
	}
	if na == nb {
		return true
	}
	if len(na) >= 9 && len(nb) >= 9 {
		return na[len(na)-9:] == nb[len(nb)-9:]
	}
	return false
}

func (s *LocalStore) CreateDebtCampaign(c *DebtCampaign, targets []DebtTarget) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now().Format(time.RFC3339)
	if strings.TrimSpace(c.Status) == "" {
		c.Status = "draft"
	}
	if strings.TrimSpace(c.CronExpr) == "" {
		c.CronExpr = "0 9 * * *"
	}

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() {
		_ = tx.Rollback()
	}()

	res, err := tx.Exec(
		`INSERT INTO debt_campaigns (name, min_amount, currency, status, cron_expr, message_template, balance_query_sql, statement_query_sql, admin_phone, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		c.Name, c.MinAmount, c.Currency, c.Status, c.CronExpr, c.MessageTemplate, c.BalanceQuerySQL, c.StatementQuerySQL, c.AdminPhone, now, now,
	)
	if err != nil {
		return err
	}
	cid, err := res.LastInsertId()
	if err != nil {
		return err
	}
	c.ID = cid
	c.CreatedAt = parseTime(now)
	c.UpdatedAt = c.CreatedAt

	stmt, err := tx.Prepare(
		`INSERT INTO debt_campaign_targets (campaign_id, account_id, customer_name, phone, phone_normalized, balance, currency, status, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(campaign_id, account_id) DO UPDATE SET
		   customer_name = excluded.customer_name,
		   phone = excluded.phone,
		   phone_normalized = excluded.phone_normalized,
		   balance = excluded.balance,
		   currency = excluded.currency,
		   status = excluded.status,
		   updated_at = excluded.updated_at`,
	)
	if err != nil {
		return err
	}
	defer stmt.Close()

	for i := range targets {
		t := &targets[i]
		t.CampaignID = cid
		if strings.TrimSpace(t.PhoneNormalized) == "" {
			t.PhoneNormalized = NormalizePhone(t.Phone)
		} else {
			t.PhoneNormalized = NormalizePhone(t.PhoneNormalized)
		}
		if t.PhoneNormalized == "" {
			t.Status = "no_phone"
		} else if strings.TrimSpace(t.Status) == "" {
			t.Status = "pending"
		}
		if strings.TrimSpace(t.Currency) == "" {
			t.Currency = c.Currency
		}
		resT, err := stmt.Exec(cid, t.AccountID, t.CustomerName, t.Phone, t.PhoneNormalized, t.Balance, t.Currency, t.Status, now)
		if err != nil {
			return err
		}
		if tid, err := resT.LastInsertId(); err == nil {
			t.ID = tid
		}
		t.UpdatedAt = c.CreatedAt
	}

	return tx.Commit()
}

func (s *LocalStore) GetDebtCampaign(id int64) (*DebtCampaign, []DebtTarget, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var c DebtCampaign
	var lastRun, createdAt, updatedAt string
	err := s.db.QueryRow(
		`SELECT id, name, min_amount, currency, status, cron_expr, message_template, balance_query_sql, statement_query_sql, admin_phone, last_run_at, created_at, updated_at
		 FROM debt_campaigns WHERE id = ?`, id,
	).Scan(&c.ID, &c.Name, &c.MinAmount, &c.Currency, &c.Status, &c.CronExpr, &c.MessageTemplate, &c.BalanceQuerySQL, &c.StatementQuerySQL, &c.AdminPhone, &lastRun, &createdAt, &updatedAt)
	if err != nil {
		return nil, nil, err
	}
	if lastRun != "" {
		t := parseTime(lastRun)
		c.LastRunAt = &t
	}
	c.CreatedAt = parseTime(createdAt)
	c.UpdatedAt = parseTime(updatedAt)

	rows, err := s.db.Query(
		`SELECT id, campaign_id, account_id, customer_name, phone, phone_normalized, balance, currency, status, followup_count,
		        last_sent_at, last_reply_at, last_customer_message, promise_date, promise_amount, promise_note, statement_requested, updated_at
		 FROM debt_campaign_targets WHERE campaign_id = ? ORDER BY balance DESC, id ASC`, id,
	)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()

	var targets []DebtTarget
	for rows.Next() {
		var t DebtTarget
		var lastSent, lastReply, tUpdated string
		var stmtReq int
		if err := rows.Scan(
			&t.ID, &t.CampaignID, &t.AccountID, &t.CustomerName, &t.Phone, &t.PhoneNormalized, &t.Balance, &t.Currency,
			&t.Status, &t.FollowupCount, &lastSent, &lastReply, &t.LastCustomerMessage, &t.PromiseDate, &t.PromiseAmount,
			&t.PromiseNote, &stmtReq, &tUpdated,
		); err != nil {
			continue
		}
		if lastSent != "" {
			ts := parseTime(lastSent)
			t.LastSentAt = &ts
		}
		if lastReply != "" {
			tr := parseTime(lastReply)
			t.LastReplyAt = &tr
		}
		t.StatementRequested = stmtReq == 1
		t.UpdatedAt = parseTime(tUpdated)
		accumulateCampaignStats(&c.Stats, t)
		targets = append(targets, t)
	}
	return &c, targets, nil
}

func accumulateCampaignStats(st *DebtCampaignStats, t DebtTarget) {
	st.TotalTargets++
	st.TotalDebt += t.Balance
	if t.FollowupCount > 0 {
		st.SentCount++
	}
	if t.StatementRequested || t.Status == "statement_requested" {
		st.StatementReqCount++
	}
	switch t.Status {
	case "promised_to_pay":
		st.PromisedCount++
	case "disputed":
		st.DisputedCount++
	case "paid":
		st.PaidCount++
	case "no_phone":
		st.NoPhoneCount++
	case "pending", "sent", "replied", "statement_requested":
		if t.PhoneNormalized != "" {
			st.ActiveFollowup++
		}
	}
}

func (s *LocalStore) ListDebtCampaigns() ([]DebtCampaign, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	rows, err := s.db.Query(
		`SELECT id, name, min_amount, currency, status, cron_expr, message_template, balance_query_sql, statement_query_sql, admin_phone, last_run_at, created_at, updated_at
		 FROM debt_campaigns ORDER BY id DESC`,
	)
	if err != nil {
		return nil, err
	}

	var list []DebtCampaign
	byID := make(map[int64]int)
	for rows.Next() {
		var c DebtCampaign
		var lastRun, createdAt, updatedAt string
		if err := rows.Scan(
			&c.ID, &c.Name, &c.MinAmount, &c.Currency, &c.Status, &c.CronExpr, &c.MessageTemplate,
			&c.BalanceQuerySQL, &c.StatementQuerySQL, &c.AdminPhone, &lastRun, &createdAt, &updatedAt,
		); err != nil {
			continue
		}
		if lastRun != "" {
			t := parseTime(lastRun)
			c.LastRunAt = &t
		}
		c.CreatedAt = parseTime(createdAt)
		c.UpdatedAt = parseTime(updatedAt)
		byID[c.ID] = len(list)
		list = append(list, c)
	}
	// Close rows before issuing a second query (SetMaxOpenConns(1) holds the sole pool conn while rows are open).
	rows.Close()
	if len(list) == 0 {
		return []DebtCampaign{}, nil
	}

	tRows, err := s.db.Query(
		`SELECT campaign_id, balance, phone_normalized, status, followup_count, statement_requested FROM debt_campaign_targets`,
	)
	if err == nil {
		for tRows.Next() {
			var cid int64
			var bal float64
			var phoneNorm, status string
			var fCount, stmtReq int
			if err := tRows.Scan(&cid, &bal, &phoneNorm, &status, &fCount, &stmtReq); err != nil {
				continue
			}
			if idx, ok := byID[cid]; ok {
				accumulateCampaignStats(&list[idx].Stats, DebtTarget{
					Balance:            bal,
					PhoneNormalized:    phoneNorm,
					Status:             status,
					FollowupCount:      fCount,
					StatementRequested: stmtReq == 1,
				})
			}
		}
		tRows.Close()
	}
	return list, nil
}

func (s *LocalStore) ApproveDebtCampaign(id int64, cronExpr, messageTemplate, adminPhone string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now().Format(time.RFC3339)
	sets := []string{"status = 'active'", "updated_at = ?"}
	args := []interface{}{now}
	if strings.TrimSpace(cronExpr) != "" {
		sets = append(sets, "cron_expr = ?")
		args = append(args, strings.TrimSpace(cronExpr))
	}
	if strings.TrimSpace(messageTemplate) != "" {
		sets = append(sets, "message_template = ?")
		args = append(args, messageTemplate)
	}
	if strings.TrimSpace(adminPhone) != "" {
		sets = append(sets, "admin_phone = ?")
		args = append(args, NormalizePhone(adminPhone))
	}
	args = append(args, id)
	res, err := s.db.Exec(fmt.Sprintf("UPDATE debt_campaigns SET %s WHERE id = ?", strings.Join(sets, ", ")), args...)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (s *LocalStore) UpdateDebtCampaignStatus(id int64, status string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().Format(time.RFC3339)
	_, err := s.db.Exec(`UPDATE debt_campaigns SET status = ?, updated_at = ? WHERE id = ?`, status, now, id)
	return err
}

func (s *LocalStore) UpdateDebtCampaignLastRun(id int64, t time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	ts := t.Format(time.RFC3339)
	_, err := s.db.Exec(`UPDATE debt_campaigns SET last_run_at = ?, updated_at = ? WHERE id = ?`, ts, ts, id)
	return err
}

func (s *LocalStore) DeleteDebtCampaign(id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	sessionPrefix := fmt.Sprintf("debt_customer:c%d:%%", id)
	_, _ = s.db.Exec(`DELETE FROM chat_session_metadata WHERE session_id LIKE ?`, sessionPrefix)
	_, _ = s.db.Exec(`DELETE FROM chat_messages WHERE session_id LIKE ?`, sessionPrefix)
	_, err := s.db.Exec(`DELETE FROM debt_campaigns WHERE id = ?`, id)
	return err
}

// DebtCustomerSessionID returns the isolated chat session identifier for a campaign debtor.
func DebtCustomerSessionID(campaignID, targetID int64) string {
	return fmt.Sprintf("debt_customer:c%d:t%d", campaignID, targetID)
}

// GetDebtTargetByID loads a single debt target and its parent campaign by target ID.
func (s *LocalStore) GetDebtTargetByID(targetID int64) (*DebtCampaign, *DebtTarget, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var t DebtTarget
	var c DebtCampaign
	var lastSent, lastReply, tUpdated string
	var lastRun, cCreated, cUpdated string
	var stmtReq int

	err := s.db.QueryRow(
		`SELECT t.id, t.campaign_id, t.account_id, t.customer_name, t.phone, t.phone_normalized, t.balance, t.currency,
		        t.status, t.followup_count, t.last_sent_at, t.last_reply_at, t.last_customer_message,
		        t.promise_date, t.promise_amount, t.promise_note, t.statement_requested, t.updated_at,
		        c.id, c.name, c.min_amount, c.currency, c.status, c.cron_expr, c.message_template,
		        c.balance_query_sql, c.statement_query_sql, c.admin_phone, c.last_run_at, c.created_at, c.updated_at
		 FROM debt_campaign_targets t
		 INNER JOIN debt_campaigns c ON c.id = t.campaign_id
		 WHERE t.id = ?`,
		targetID,
	).Scan(
		&t.ID, &t.CampaignID, &t.AccountID, &t.CustomerName, &t.Phone, &t.PhoneNormalized, &t.Balance, &t.Currency,
		&t.Status, &t.FollowupCount, &lastSent, &lastReply, &t.LastCustomerMessage,
		&t.PromiseDate, &t.PromiseAmount, &t.PromiseNote, &stmtReq, &tUpdated,
		&c.ID, &c.Name, &c.MinAmount, &c.Currency, &c.Status, &c.CronExpr, &c.MessageTemplate,
		&c.BalanceQuerySQL, &c.StatementQuerySQL, &c.AdminPhone, &lastRun, &cCreated, &cUpdated,
	)
	if err != nil {
		return nil, nil, err
	}
	if lastSent != "" {
		ts := parseTime(lastSent)
		t.LastSentAt = &ts
	}
	if lastReply != "" {
		tr := parseTime(lastReply)
		t.LastReplyAt = &tr
	}
	t.StatementRequested = stmtReq == 1
	t.UpdatedAt = parseTime(tUpdated)
	if lastRun != "" {
		tl := parseTime(lastRun)
		c.LastRunAt = &tl
	}
	c.CreatedAt = parseTime(cCreated)
	c.UpdatedAt = parseTime(cUpdated)
	return &c, &t, nil
}

func (s *LocalStore) RecordDebtTargetSent(targetID int64, sentAt time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	ts := sentAt.Format(time.RFC3339)
	_, err := s.db.Exec(
		`UPDATE debt_campaign_targets
		 SET followup_count = followup_count + 1,
		     last_sent_at = ?,
		     status = CASE WHEN status IN ('pending', 'no_phone') THEN 'sent' ELSE status END,
		     updated_at = ?
		 WHERE id = ?`,
		ts, ts, targetID,
	)
	return err
}

func (s *LocalStore) RecordDebtTargetInbound(targetID int64, msg string, at time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	ts := at.Format(time.RFC3339)
	_, err := s.db.Exec(
		`UPDATE debt_campaign_targets
		 SET last_reply_at = ?,
		     last_customer_message = ?,
		     status = CASE WHEN status IN ('pending', 'sent') THEN 'replied' ELSE status END,
		     updated_at = ?
		 WHERE id = ?`,
		ts, msg, ts, targetID,
	)
	return err
}

func (s *LocalStore) UpdateDebtTargetStatus(targetID int64, status, promiseDate, promiseAmount, promiseNote string, statementRequested bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	ts := time.Now().Format(time.RFC3339)
	stmtVal := 0
	if statementRequested {
		stmtVal = 1
	}
	_, err := s.db.Exec(
		`UPDATE debt_campaign_targets
		 SET status = COALESCE(NULLIF(?, ''), status),
		     promise_date = CASE WHEN ? != '' THEN ? ELSE promise_date END,
		     promise_amount = CASE WHEN ? != '' THEN ? ELSE promise_amount END,
		     promise_note = CASE WHEN ? != '' THEN ? ELSE promise_note END,
		     statement_requested = CASE WHEN ? = 1 THEN 1 ELSE statement_requested END,
		     updated_at = ?
		 WHERE id = ?`,
		status, promiseDate, promiseDate, promiseAmount, promiseAmount, promiseNote, promiseNote, stmtVal, ts, targetID,
	)
	return err
}

func (s *LocalStore) UpdateDebtTargetBalance(targetID int64, balance float64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	ts := time.Now().Format(time.RFC3339)
	_, err := s.db.Exec(`UPDATE debt_campaign_targets SET balance = ?, updated_at = ? WHERE id = ?`, balance, ts, targetID)
	return err
}

func (s *LocalStore) UpdateDebtTargetPhone(targetID int64, normalizedPhone string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	ts := time.Now().Format(time.RFC3339)
	_, err := s.db.Exec(`UPDATE debt_campaign_targets SET phone_normalized = ?, updated_at = ? WHERE id = ?`, normalizedPhone, ts, targetID)
	return err
}

func (s *LocalStore) GetActiveDebtTargetByPhone(senderPhone string) (*DebtCampaign, *DebtTarget, error) {
	s.mu.RLock()
	rows, err := s.db.Query(
		`SELECT t.id, t.campaign_id, t.account_id, t.customer_name, t.phone, t.phone_normalized, t.balance, t.currency,
		        t.status, t.followup_count, t.last_sent_at, t.last_reply_at, t.last_customer_message,
		        t.promise_date, t.promise_amount, t.promise_note, t.statement_requested, t.updated_at,
		        c.id, c.name, c.min_amount, c.currency, c.status, c.cron_expr, c.message_template,
		        c.balance_query_sql, c.statement_query_sql, c.admin_phone, c.last_run_at, c.created_at, c.updated_at
		 FROM debt_campaign_targets t
		 INNER JOIN debt_campaigns c ON c.id = t.campaign_id
		 WHERE c.status = 'active' AND t.status NOT IN ('paid', 'stopped') AND t.phone_normalized != ''
		 ORDER BY t.updated_at DESC, t.id DESC`,
	)
	if err != nil {
		s.mu.RUnlock()
		return nil, nil, err
	}

	var matchedCampaign *DebtCampaign
	var matchedTarget *DebtTarget
	for rows.Next() {
		var t DebtTarget
		var c DebtCampaign
		var lastSent, lastReply, tUpdated string
		var lastRun, cCreated, cUpdated string
		var stmtReq int
		if err := rows.Scan(
			&t.ID, &t.CampaignID, &t.AccountID, &t.CustomerName, &t.Phone, &t.PhoneNormalized, &t.Balance, &t.Currency,
			&t.Status, &t.FollowupCount, &lastSent, &lastReply, &t.LastCustomerMessage,
			&t.PromiseDate, &t.PromiseAmount, &t.PromiseNote, &stmtReq, &tUpdated,
			&c.ID, &c.Name, &c.MinAmount, &c.Currency, &c.Status, &c.CronExpr, &c.MessageTemplate,
			&c.BalanceQuerySQL, &c.StatementQuerySQL, &c.AdminPhone, &lastRun, &cCreated, &cUpdated,
		); err != nil {
			continue
		}
		if PhoneMatches(senderPhone, t.PhoneNormalized) {
			if lastSent != "" {
				ts := parseTime(lastSent)
				t.LastSentAt = &ts
			}
			if lastReply != "" {
				tr := parseTime(lastReply)
				t.LastReplyAt = &tr
			}
			t.StatementRequested = stmtReq == 1
			t.UpdatedAt = parseTime(tUpdated)
			if lastRun != "" {
				tl := parseTime(lastRun)
				c.LastRunAt = &tl
			}
			c.CreatedAt = parseTime(cCreated)
			c.UpdatedAt = parseTime(cUpdated)
			matchedCampaign = &c
			matchedTarget = &t
			break
		}
	}
	rows.Close()
	s.mu.RUnlock()
	if matchedTarget == nil {
		return nil, nil, nil
	}
	return matchedCampaign, matchedTarget, nil
}

func (s *LocalStore) GetFirstAdminWhatsAppPhone() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var identifier string
	err := s.db.QueryRow(
		`SELECT identifier FROM whitelist WHERE channel IN ('whatsapp', 'all') ORDER BY id ASC LIMIT 1`,
	).Scan(&identifier)
	if err != nil {
		return ""
	}
	return NormalizePhone(identifier)
}
