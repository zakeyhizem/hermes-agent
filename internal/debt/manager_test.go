package debt

import (
	"path/filepath"
	"strings"
	"testing"

	"hermes-agent/internal/agent"
	"hermes-agent/internal/memory"
)

func TestSanitizeAccountIDAndSkipRules(t *testing.T) {
	if _, err := SanitizeAccountID("ACC-1024"); err != nil {
		t.Fatalf("expected valid account ID, got %v", err)
	}
	for _, bad := range []string{"", "1 OR 1=1", "1'; DROP TABLE x;--", "ACC 123"} {
		if _, err := SanitizeAccountID(bad); err == nil {
			t.Fatalf("expected invalid account ID to be rejected: %q", bad)
		}
	}

	skipCases := []memory.DebtTarget{
		{PhoneNormalized: "", Status: "pending"},
		{PhoneNormalized: "967771234567", Status: "no_phone"},
		{PhoneNormalized: "967771234567", Status: "promised_to_pay"},
		{PhoneNormalized: "967771234567", Status: "paid"},
		{PhoneNormalized: "967771234567", Status: "stopped"},
	}
	for _, tc := range skipCases {
		if !ShouldSkipFollowup(tc) {
			t.Fatalf("expected target with status=%q phone=%q to be skipped", tc.Status, tc.PhoneNormalized)
		}
	}

	if ShouldSkipFollowup(memory.DebtTarget{PhoneNormalized: "967771234567", Status: "sent"}) {
		t.Fatalf("expected active 'sent' target to continue daily follow-up")
	}
}

func TestManagerReportIncludesPromisedAndStatements(t *testing.T) {
	tmpDir := t.TempDir()
	store, err := memory.NewLocalStore(filepath.Join(tmpDir, "mgr_test.db"))
	if err != nil {
		t.Fatalf("NewLocalStore failed: %v", err)
	}
	defer store.Close()

	mgr := NewManager(store, nil, nil, nil)
	c := &memory.DebtCampaign{Name: "متابعة مديونيات ديسمبر", MinAmount: 10000, Currency: "ريال"}
	targets := []memory.DebtTarget{
		{AccountID: "101", CustomerName: "مؤسسة المثال", Phone: "967771111111", Balance: 42500},
		{AccountID: "102", CustomerName: "شركة النور", Phone: "967772222222", Balance: 18000},
	}
	if err := mgr.CreateDraft(c, targets); err != nil {
		t.Fatalf("CreateDraft failed: %v", err)
	}

	_ = store.UpdateDebtTargetStatus(targets[0].ID, "promised_to_pay", "2026-12-18", "42500", "وعد بالتحويل البنكي", false)
	_ = store.UpdateDebtTargetStatus(targets[1].ID, "statement_requested", "", "", "طلب كشف مختوم آخر 3 شهور", true)

	report, err := mgr.BuildManagerReport(c.ID)
	if err != nil {
		t.Fatalf("BuildManagerReport failed: %v", err)
	}
	if !strings.Contains(report, "مؤسسة المثال") || !strings.Contains(report, "2026-12-18") {
		t.Fatalf("expected promised customer details in report:\n%s", report)
	}
	if !strings.Contains(report, "شركة النور") || !strings.Contains(report, "موقعاً ومختوماً") {
		t.Fatalf("expected stamped statement request in report:\n%s", report)
	}
}

func TestResolveTargetPhoneUsesAdminCountryCode(t *testing.T) {
	tmpDir := t.TempDir()
	store, err := memory.NewLocalStore(filepath.Join(tmpDir, "phone_test.db"))
	if err != nil {
		t.Fatalf("NewLocalStore failed: %v", err)
	}
	defer store.Close()

	mgr := NewManager(store, nil, nil, nil)
	c := &memory.DebtCampaign{AdminPhone: "967700000099"}

	if got := mgr.ResolveTargetPhone(c, "700000001"); got != "967700000001" {
		t.Fatalf("ResolveTargetPhone(700000001) = %q, want 967700000001", got)
	}
	if got := mgr.ResolveTargetPhone(c, "0700000001"); got != "967700000001" {
		t.Fatalf("ResolveTargetPhone(0700000001) = %q, want 967700000001", got)
	}
	if got := mgr.ResolveTargetPhone(c, "966501234567"); got != "966501234567" {
		t.Fatalf("ResolveTargetPhone(966501234567) = %q, want 966501234567", got)
	}
}

func TestRenderDebtMessageIncludesCompanyName(t *testing.T) {
	tgt := memory.DebtTarget{
		AccountID:    "11201001",
		CustomerName: "شركة المثال",
		Balance:      7046119,
		Currency:     "ريال يمني",
	}

	// 1. Placeholder replacement including role
	tplWithVars := "مرحباً {{name}}، معك {{assistant_name}}، {{assistant_role}} لدى {{company}} بخصوص رصيد {{balance}} {{currency}}."
	got := renderDebtMessage(tplWithVars, tgt, "", "شركة الأفق", "أحمد خالد", "موظف حسابات")
	if !strings.Contains(got, "شركة الأفق") || !strings.Contains(got, "أحمد خالد") || !strings.Contains(got, "موظف حسابات") || !strings.Contains(got, "7,046,119") {
		t.Fatalf("expected placeholders to be replaced cleanly, got: %s", got)
	}

	// 2. Custom template omitting company name gets auto-appended signature
	tplPlain := "السلام عليكم {{name}}، رصيدك {{balance}} {{currency}}."
	gotPlain := renderDebtMessage(tplPlain, tgt, "", "شركة الأفق", "أحمد خالد", "موظف حسابات")
	if !strings.Contains(gotPlain, "— شركة الأفق") {
		t.Fatalf("expected missing company name to be auto-appended, got: %s", gotPlain)
	}

	// 3. Template containing generic 'إدارة الحسابات' enriches with company name once
	tplGeneric := "نرجو السداد — إدارة الحسابات"
	gotGeneric := renderDebtMessage(tplGeneric, tgt, "", "شركة الأفق", "أحمد خالد", "موظف حسابات")
	if !strings.Contains(gotGeneric, "إدارة الحسابات — شركة الأفق") {
		t.Fatalf("expected 'إدارة الحسابات' to be enriched with company name, got: %s", gotGeneric)
	}

	// 4. Empty company name leaves plain template unchanged
	gotNoCo := renderDebtMessage(tplPlain, tgt, "", "", "أحمد خالد", "موظف حسابات")
	if strings.Contains(gotNoCo, "—") {
		t.Fatalf("expected no trailing company signature when companyName is empty, got: %s", gotNoCo)
	}
}

func TestCreateDraftDefaultTemplateWithCompany(t *testing.T) {
	tmpDir := t.TempDir()
	store, err := memory.NewLocalStore(filepath.Join(tmpDir, "draft_company.db"))
	if err != nil {
		t.Fatalf("NewLocalStore failed: %v", err)
	}
	defer store.Close()

	ag := agent.NewAgent(nil)
	ag.SetConfig(agent.AIConfig{
		CompanyName:   "شركة الأفق",
		AssistantName: "أحمد خالد",
		AssistantRole: "موظف حسابات",
	})
	mgr := NewManager(store, nil, ag, nil)

	c := &memory.DebtCampaign{Name: "حملة تجريبية", Currency: "ريال يمني"}
	targets := []memory.DebtTarget{
		{AccountID: "202727", CustomerName: "شركة المثال", Phone: "700000001", Balance: 7046119},
	}
	if err := mgr.CreateDraft(c, targets); err != nil {
		t.Fatalf("CreateDraft failed: %v", err)
	}
	if !strings.Contains(c.MessageTemplate, "{{company}}") || !strings.Contains(c.MessageTemplate, "{{assistant_name}}") || !strings.Contains(c.MessageTemplate, "{{assistant_role}}") {
		t.Fatalf("expected default MessageTemplate to include {{company}}, {{assistant_name}}, and {{assistant_role}}, got: %s", c.MessageTemplate)
	}
}

func TestApproveAndStartMissingCampaignReturnsActionableError(t *testing.T) {
	tmpDir := t.TempDir()
	store, err := memory.NewLocalStore(filepath.Join(tmpDir, "missing_camp.db"))
	if err != nil {
		t.Fatalf("NewLocalStore failed: %v", err)
	}
	defer store.Close()

	mgr := NewManager(store, nil, nil, nil)
	err = mgr.ApproveAndStart(99999, "", "", "")
	if err == nil || !strings.Contains(err.Error(), "create_debt_campaign_draft") {
		t.Fatalf("expected actionable error referencing create_debt_campaign_draft, got: %v", err)
	}
}

type stubChannelSender struct {
	sentWA []struct {
		phone string
		msg   string
	}
}

func (s *stubChannelSender) SendWhatsApp(phone, message string) error {
	s.sentWA = append(s.sentWA, struct {
		phone string
		msg   string
	}{phone: phone, msg: message})
	return nil
}

func (s *stubChannelSender) SendTelegram(chatID, message string) error {
	return nil
}

func TestNotifyManagerLogsAlertToAdminWhatsAppSession(t *testing.T) {
	tmpDir := t.TempDir()
	store, err := memory.NewLocalStore(filepath.Join(tmpDir, "notify_admin.db"))
	if err != nil {
		t.Fatalf("NewLocalStore failed: %v", err)
	}
	defer store.Close()

	sender := &stubChannelSender{}
	mgr := NewManager(store, nil, nil, sender)
	c := &memory.DebtCampaign{AdminPhone: "967700000099"}
	alert := "📄 *طلب كشف حساب رسمي*\n• العميل: شركة المثال (رقم واتساب: 967700000001)"

	mgr.NotifyManager(c, alert)

	if len(sender.sentWA) != 1 || sender.sentWA[0].phone != "967700000099" {
		t.Fatalf("expected SendWhatsApp to 967700000099, got %+v", sender.sentWA)
	}
	hist, err := store.GetChatHistory("whatsapp:967700000099", 5)
	if err != nil {
		t.Fatalf("GetChatHistory failed: %v", err)
	}
	if len(hist) != 1 || hist[0].Role != "assistant" || hist[0].Content != alert {
		t.Fatalf("expected alert saved in whatsapp:967700000099 history, got %+v", hist)
	}
}
