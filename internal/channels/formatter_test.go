package channels

import (
	"path/filepath"
	"strings"
	"testing"

	"hermes-agent/internal/memory"
)

func TestFormatForWhatsApp(t *testing.T) {
	input := `أهلاً وسهلاً بك أستاذ **أحمد خالد** 👋

معك هيرمس، مساعدك الذكي لإدارة وتحليل قواعد بيانات شركتك. أنا متصل وجاهز للعمل الآن.

يمكنني مساعدتك في:

| الخدمة | الوصف |
|---|---|
| 📊 **الإحصائيات والتقارير** | استخراج أرقام المبيعات، الأرباح، الحركة اليومية/الشهرية |
| 🔍 **الاستعلام عن البيانات** | البحث عن عميل، فاتورة، صنف، أو أي سجل محدد |
| 🗂️ **استكشاف الجداول** | معرفة هيكل قاعدة البيانات وحفظه في الذاكرة للوصول السريع |
| ⏰ **المراقبة الدورية** | جدولة تقارير تلقائية تُرسل لك على الواتساب/التلجرام |
| 🚨 **التنبيهات الفورية** | إرسال تنبيه واتساب عند أي حالة طارئة |

ما الذي تحب أن نبدأ به؟ مثلاً:
- «اعرض لي الجداول المتاحة في قاعدة البيانات»
- «كم إجمالي المبيعات هذا الشهر؟»
- «أرسل لي تقرير يومي الساعة 9 صباحاً»

أنا في انتظارك 🚀`

	formatted := FormatForWhatsApp(input)

	if strings.Contains(formatted, "|---|---|") {
		t.Errorf("Expected raw table separator to be removed, got:\n%s", formatted)
	}

	if strings.Contains(formatted, "**أحمد خالد**") {
		t.Errorf("Expected double asterisks to be converted to single asterisks, got:\n%s", formatted)
	}

	if !strings.Contains(formatted, "*أحمد خالد*") {
		t.Errorf("Expected single asterisks for bold, got:\n%s", formatted)
	}

	if !strings.Contains(formatted, "• *📊 الإحصائيات والتقارير:* استخراج أرقام المبيعات") {
		t.Errorf("Expected clean bullet item for table row, got:\n%s", formatted)
	}

	t.Logf("Formatted WhatsApp output:\n%s", formatted)
}

func TestFormatInternationalPhone(t *testing.T) {
	cases := []struct {
		raw      string
		cc       string
		expected string
	}{
		{"700000001", "967", "967700000001"},
		{"0700000001", "967", "967700000001"},
		{"+967 700-000-001", "967", "967700000001"},
		{"00967700000001", "967", "967700000001"},
		{"966501234567", "967", "966501234567"},
		{"٠٧٠٠٠٠٠٠٠١", "967", "967700000001"},
		{"967700000001", "967", "967700000001"},
	}
	for _, tc := range cases {
		got := FormatInternationalPhone(tc.raw, tc.cc)
		if got != tc.expected {
			t.Errorf("FormatInternationalPhone(%q, %q) = %q, want %q", tc.raw, tc.cc, got, tc.expected)
		}
	}
}

func TestRouterSilentForUnknownWhatsAppSender(t *testing.T) {
	store, err := memory.NewLocalStore(filepath.Join(t.TempDir(), "router_test.db"))
	if err != nil {
		t.Fatalf("NewLocalStore failed: %v", err)
	}
	defer store.Close()

	if err := store.AddWhitelistEntry(&memory.WhitelistEntry{
		Channel:    "all",
		Identifier: "967700000099",
		Label:      "المدير",
	}); err != nil {
		t.Fatalf("AddWhitelistEntry failed: %v", err)
	}

	r := NewRouter(store, nil, nil, nil)
	if !r.IsWhatsAppSenderAccepted("967700000099") {
		t.Fatalf("expected whitelisted admin to be accepted")
	}
	if r.IsWhatsAppSenderAccepted("967799999999") {
		t.Fatalf("expected unknown WhatsApp number to be rejected silently")
	}
	reply := r.HandleInbound("whatsapp", "967799999999", "مرحبا")
	if reply != "" {
		t.Fatalf("expected completely silent empty reply for unknown WhatsApp sender, got %q", reply)
	}
}
