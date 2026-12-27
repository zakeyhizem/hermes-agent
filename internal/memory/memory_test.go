package memory

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLocalStore(t *testing.T) {
	dbPath := "test_memory.db"
	defer os.Remove(dbPath)

	store, err := NewLocalStore(dbPath)
	if err != nil {
		t.Fatalf("failed to open local store: %v", err)
	}
	defer store.Close()

	// 1. Test Settings
	if err := store.SetSetting("test_key", "hello_hermes"); err != nil {
		t.Fatalf("failed to set setting: %v", err)
	}
	val, err := store.GetSetting("test_key")
	if err != nil || val != "hello_hermes" {
		t.Fatalf("expected 'hello_hermes', got '%s'", val)
	}

	// 2. Test Schema Memory
	item := &SchemaItem{
		TableName:   "invoices",
		Summary:     "جدول الفواتير الصادرة للعملاء",
		ColumnsJSON: `[{"name": "id", "data_type": "INTEGER"}]`,
	}
	if err := store.SaveSchemaItem(item); err != nil {
		t.Fatalf("failed to save schema item: %v", err)
	}

	allItems, err := store.GetAllSchemaItems()
	if err != nil {
		t.Fatalf("failed to get all items: %v", err)
	}
	if len(allItems) != 1 {
		t.Fatalf("expected 1 item in memory, got %d", len(allItems))
	}

	found, err := store.SearchSchemaMemory("فواتير")
	if err != nil {
		t.Fatalf("search error: %v", err)
	}
	if len(found) != 1 {
		t.Fatalf("expected 1 item, got %d", len(found))
	}

	// 3. Test Chat History
	msg1 := &ChatMessage{
		SessionID: "test_session",
		Role:      "user",
		Content:   "ما هو إجمالي المبيعات؟",
	}
	msg2 := &ChatMessage{
		SessionID: "test_session",
		Role:      "assistant",
		Content:   "إجمالي المبيعات هو 150,000 ريال",
	}
	_ = store.AddChatMessage(msg1)
	_ = store.AddChatMessage(msg2)

	history, err := store.GetChatHistory("test_session", 10)
	if err != nil || len(history) != 2 {
		t.Fatalf("expected 2 messages, got %d", len(history))
	}

	// 4. Test Whitelist
	w1 := &WhitelistEntry{
		Channel:    "whatsapp",
		Identifier: "966501112233",
		Label:      "المدير العام",
	}
	if err := store.AddWhitelistEntry(w1); err != nil {
		t.Fatalf("failed to add whitelist: %v", err)
	}

	allowed, err := store.IsAllowed("whatsapp", "966501112233")
	if err != nil || !allowed {
		t.Fatalf("expected allowed for whitelisted number")
	}

	blocked, err := store.IsAllowed("whatsapp", "966599999999")
	if err != nil || blocked {
		t.Fatalf("expected blocked for unknown number")
	}

	// 5. Test Scheduled Task
	task := &ScheduledTask{
		Name:            "فحص الحسابات اليومي",
		CronExpr:        "@daily",
		Prompt:          "افحص الفروقات اليومية",
		Channel:         "whatsapp",
		TargetRecipient: "966501112233",
		Enabled:         true,
	}
	if err := store.AddScheduledTask(task); err != nil {
		t.Fatalf("failed to add task: %v", err)
	}

	tasks, err := store.GetAllScheduledTasks()
	if err != nil || len(tasks) != 1 {
		t.Fatalf("expected 1 task, got %d", len(tasks))
	}
}

func TestDebtStoreLifecycle(t *testing.T) {
	if !PhoneMatches("+967 770-123-456", "00967770123456") {
		t.Fatalf("expected PhoneMatches to match international prefixes")
	}
	if !PhoneMatches("0501234567", "966501234567") {
		t.Fatalf("expected PhoneMatches to match trailing 9 digits")
	}

	tmpDir := t.TempDir()
	store, err := NewLocalStore(filepath.Join(tmpDir, "debt_test.db"))
	if err != nil {
		t.Fatalf("failed to create store: %v", err)
	}
	defer store.Close()

	camp := &DebtCampaign{
		Name:            "حملة تحصيل فوق 10000",
		MinAmount:       10000,
		Currency:        "ريال",
		MessageTemplate: "مرحباً {{name}} رصيدك {{balance}} {{currency}}",
	}
	targets := []DebtTarget{
		{AccountID: "ACC1", CustomerName: "شركة النور", Phone: "+967771234567", Balance: 25000},
		{AccountID: "ACC2", CustomerName: "مؤسسة الأمل", Phone: "", Balance: 15000},
	}
	if err := store.CreateDebtCampaign(camp, targets); err != nil {
		t.Fatalf("CreateDebtCampaign failed: %v", err)
	}

	// Draft campaigns must NOT return active inbound targets
	if c, _, _ := store.GetActiveDebtTargetByPhone("967771234567"); c != nil {
		t.Fatalf("expected nil active target while campaign is draft")
	}

	if err := store.ApproveDebtCampaign(camp.ID, "0 9 * * *", "", "967770000000"); err != nil {
		t.Fatalf("ApproveDebtCampaign failed: %v", err)
	}

	c, tgt, err := store.GetActiveDebtTargetByPhone("00967771234567")
	if err != nil || c == nil || tgt == nil || tgt.AccountID != "ACC1" {
		t.Fatalf("expected active target ACC1 after approval, got err=%v tgt=%v", err, tgt)
	}

	if err := store.UpdateDebtTargetStatus(tgt.ID, "promised_to_pay", "2026-12-20", "25000", "سداد يوم الأحد", false); err != nil {
		t.Fatalf("UpdateDebtTargetStatus failed: %v", err)
	}

	loadedC, loadedTargets, err := store.GetDebtCampaign(camp.ID)
	if err != nil {
		t.Fatalf("GetDebtCampaign failed: %v", err)
	}
	if loadedC.Stats.PromisedCount != 1 || loadedC.Stats.NoPhoneCount != 1 {
		t.Fatalf("unexpected stats: %+v", loadedC.Stats)
	}
	if len(loadedTargets) != 2 || loadedTargets[0].PromiseDate != "2026-12-20" {
		t.Fatalf("unexpected loaded targets: %+v", loadedTargets)
	}

	// Regression check for SQLite MaxOpenConns(1): ListDebtCampaigns must not deadlock on nested queries.
	list, err := store.ListDebtCampaigns()
	if err != nil {
		t.Fatalf("ListDebtCampaigns failed: %v", err)
	}
	if len(list) != 1 || list[0].Stats.PromisedCount != 1 || list[0].Stats.NoPhoneCount != 1 {
		t.Fatalf("unexpected ListDebtCampaigns output: %+v", list)
	}

	// Verify isolated debtor lookup and cleanup on campaign deletion.
	gotCamp, gotTgt, err := store.GetDebtTargetByID(tgt.ID)
	if err != nil || gotCamp.ID != camp.ID || gotTgt.ID != tgt.ID {
		t.Fatalf("GetDebtTargetByID failed: err=%v camp=%v tgt=%v", err, gotCamp, gotTgt)
	}
	debtSID := DebtCustomerSessionID(camp.ID, tgt.ID)
	if err := store.AddChatMessage(&ChatMessage{SessionID: debtSID, Role: "assistant", Content: "تذكير بالمديونية"}); err != nil {
		t.Fatalf("AddChatMessage for debt customer failed: %v", err)
	}
	msgs, err := store.GetChatHistory(debtSID, 50)
	if err != nil || len(msgs) != 1 {
		t.Fatalf("expected 1 message in debt chat history, got err=%v len=%d", err, len(msgs))
	}
	if err := store.DeleteDebtCampaign(camp.ID); err != nil {
		t.Fatalf("DeleteDebtCampaign failed: %v", err)
	}
	msgsAfterDelete, err := store.GetChatHistory(debtSID, 50)
	if err != nil || len(msgsAfterDelete) != 0 {
		t.Fatalf("expected debt chat history cleanup on campaign delete, got err=%v len=%d", err, len(msgsAfterDelete))
	}
}

func TestGetRecentChatSessionsNoDeadlock(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "sessions_test.db")
	store, err := NewLocalStore(dbPath)
	if err != nil {
		t.Fatalf("NewLocalStore failed: %v", err)
	}
	defer store.Close()

	// Strictly enforce 1 connection to catch any nested query inside an open rows cursor.
	store.DB().SetMaxOpenConns(1)

	if err := store.AddWhitelistEntry(&WhitelistEntry{
		Channel:    "whatsapp",
		Identifier: "967700000001",
		Label:      "عميل تجريبي",
	}); err != nil {
		t.Fatalf("AddWhitelistEntry failed: %v", err)
	}

	for _, sid := range []string{"whatsapp:967700000001", "telegram:12345", "web:u1:test1", DebtCustomerSessionID(1, 99)} {
		if err := store.AddChatMessage(&ChatMessage{
			SessionID: sid,
			Role:      "user",
			Content:   "مرحبا",
		}); err != nil {
			t.Fatalf("AddChatMessage(%s) failed: %v", sid, err)
		}
	}

	sessions, err := store.GetRecentChatSessionsForUser(&User{ID: 1, Role: "admin"}, 20)
	if err != nil {
		t.Fatalf("GetRecentChatSessionsForUser failed: %v", err)
	}
	if len(sessions) != 3 {
		t.Fatalf("expected 3 non-debt sessions, got %d", len(sessions))
	}
	for _, s := range sessions {
		if strings.HasPrefix(s.SessionID, "debt_customer:") {
			t.Fatalf("debt_customer session %q leaked into regular chat sessions", s.SessionID)
		}
	}

	byID := make(map[string]ChatSession, len(sessions))
	for _, s := range sessions {
		byID[s.SessionID] = s
	}
	if byID["whatsapp:967700000001"].SenderLabel != "عميل تجريبي" {
		t.Fatalf("expected whatsapp label 'عميل تجريبي', got %q", byID["whatsapp:967700000001"].SenderLabel)
	}
	if !strings.HasPrefix(byID["web:u1:test1"].SenderLabel, "المستخدم: ") {
		t.Fatalf("expected web:u1:test1 label with prefix 'المستخدم: ', got %q", byID["web:u1:test1"].SenderLabel)
	}
}
