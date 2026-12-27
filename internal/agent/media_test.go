package agent

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestIdentityPromptBlock(t *testing.T) {
	ag := NewAgent(&ToolContext{})
	ag.SetConfig(AIConfig{
		Provider:      "gemini",
		CompanyName:   "شركة المثال",
		AssistantName: "أحمد خالد",
		AssistantRole: "موظف حسابات",
	})
	block := ag.IdentityPromptBlock()
	for _, want := range []string{
		"أحمد خالد",
		"موظف حسابات",
		"شركة المثال",
		"أنا أحمد خالد، موظف حسابات لدى شركة المثال",
		"لا تذكر اسمك أو مسماك الوظيفي أو اسم الشركة تلقائياً",
		"ممنوع منعاً باتاً وصف نفسك بعبارات مثل «المساعد الذكي»",
	} {
		if !strings.Contains(block, want) {
			t.Fatalf("expected identity block to contain %q, got:\n%s", want, block)
		}
	}
}

func TestCleanTextForWhatsAppSpeech(t *testing.T) {
	raw := "أهلاً بك، تم مراجعة الحساب:\n```sql\nSELECT * FROM bills;\n```\nالرصيد **15,000 ريال**."
	clean := CleanTextForWhatsAppSpeech(raw)
	if strings.Contains(clean, "SELECT") || strings.Contains(clean, "**") || strings.Contains(clean, "```") {
		t.Fatalf("expected markdown/code removed from speech text, got: %q", clean)
	}
	if !strings.Contains(clean, "15,000 ريال") {
		t.Fatalf("expected key figures preserved in speech text, got: %q", clean)
	}
}

func TestGenerateSessionTitle(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"choices": []map[string]interface{}{
				{"message": map[string]string{"content": "«تقرير مبيعات اليوم والفواتير»"}},
			},
		})
	}))
	defer srv.Close()

	ag := NewAgent(&ToolContext{})
	ag.SetConfig(AIConfig{
		Provider: "gemini",
		APIKey:   "AIzaTestTitleKey",
		BaseURL:  srv.URL,
		Model:    "gemini-3.5-flash-lite",
	})

	title, err := ag.GenerateSessionTitle(context.Background(), "كم إجمالي مبيعات اليوم؟", "بلغ إجمالي المبيعات 50 الف ريال.")
	if err != nil {
		t.Fatalf("GenerateSessionTitle failed: %v", err)
	}
	if title != "تقرير مبيعات اليوم والفواتير" {
		t.Fatalf("unexpected cleaned title: %q", title)
	}
}

func TestExtractGeminiTextHelper(t *testing.T) {
	sample := map[string]interface{}{
		"candidates": []interface{}{
			map[string]interface{}{
				"content": map[string]interface{}{
					"parts": []interface{}{
						map[string]interface{}{"text": "مرحباً، أريد معرفة رصيدي."},
					},
				},
			},
		},
	}
	if got := extractGeminiTextFromResponse(sample); got != "مرحباً، أريد معرفة رصيدي." {
		t.Fatalf("unexpected extracted text: %q", got)
	}

	b64 := base64.StdEncoding.EncodeToString([]byte("PCM"))
	if b64 == "" {
		t.Fatal("base64 unexpected empty")
	}
}

func TestBuildDBDialectGuidePerEngine(t *testing.T) {
	ora := BuildDBDialectGuide("oracle", "IAS2025", nil)
	if !strings.Contains(ora, "ALL_TAB_COLUMNS") && !strings.Contains(ora, "all_tab_columns") {
		t.Fatalf("expected Oracle catalog guidance, got: %s", ora)
	}
	if !strings.Contains(ora, "FETCH FIRST") || strings.Contains(ora, "N'%") {
		t.Fatalf("expected Oracle FETCH FIRST and no SQL Server N'%%' noise, got: %s", ora)
	}

	mssql := BuildDBDialectGuide("sqlserver", "", []string{"demo_erp_db"})
	if !strings.Contains(mssql, "SELECT TOP") || !strings.Contains(mssql, "N'%") || !strings.Contains(mssql, "demo_erp_db") {
		t.Fatalf("unexpected SQL Server guide: %s", mssql)
	}

	pg := BuildDBDialectGuide("postgres", "", nil)
	if !strings.Contains(pg, "ILIKE") || !strings.Contains(pg, "LIMIT") {
		t.Fatalf("unexpected PostgreSQL guide: %s", pg)
	}

	my := BuildDBDialectGuide("mysql", "", nil)
	if !strings.Contains(my, "DATABASE()") || !strings.Contains(my, "LIMIT") {
		t.Fatalf("unexpected MySQL guide: %s", my)
	}

	sq := BuildDBDialectGuide("sqlite", "", nil)
	if !strings.Contains(sq, "sqlite_master") || !strings.Contains(sq, "PRAGMA") {
		t.Fatalf("unexpected SQLite guide: %s", sq)
	}
}

func TestFormatAIErrorIdempotentAndSpecific(t *testing.T) {
	first := formatAIError(errors.New("context deadline exceeded"))
	second := formatAIError(first)
	if !strings.Contains(second.Error(), "انتهت مهلة الانتظار") || strings.Contains(second.Error(), "حدث خطأ مؤقت") {
		t.Fatalf("expected second formatAIError call to preserve specific timeout reason, got: %q", second.Error())
	}

	tokErr := formatAIError(errors.New("maximum context length exceeded"))
	if !strings.Contains(tokErr.Error(), "تجاوز حجم سجل المحادثة") {
		t.Fatalf("expected token length Arabic error, got: %q", tokErr.Error())
	}
}

func TestCallAIWithRetryFastFallbackToPrimary(t *testing.T) {
	var seenModels []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		bodyBytes, _ := io.ReadAll(r.Body)
		var req ChatCompletionRequest
		_ = json.Unmarshal(bodyBytes, &req)
		seenModels = append(seenModels, req.Model)

		if req.Model == "gemini-3.5-flash" {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(`{"error":{"message":"high demand"}}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"choices": []map[string]interface{}{
				{"message": map[string]interface{}{"role": "assistant", "content": "ok"}},
			},
		})
	}))
	defer srv.Close()

	ag := NewAgent(&ToolContext{})
	cfg := AIConfig{
		Provider: "gemini",
		APIKey:   "AIzaTestFallbackKey",
		BaseURL:  srv.URL,
		Model:    "gemini-3.5-flash-lite",
	}
	reqBody := ChatCompletionRequest{
		Model:    "gemini-3.5-flash",
		Messages: []OpenAIMessage{{Role: "user", Content: "test"}},
	}

	respBytes, err := ag.callAIWithRetry(context.Background(), srv.URL+"/chat/completions", cfg, reqBody)
	if err != nil {
		t.Fatalf("expected immediate fallback to primary model, got err: %v", err)
	}
	if !strings.Contains(string(respBytes), `"content":"ok"`) {
		t.Fatalf("unexpected fallback response: %s", string(respBytes))
	}
	if len(seenModels) != 2 || seenModels[0] != "gemini-3.5-flash" || seenModels[1] != "gemini-3.5-flash-lite" {
		t.Fatalf("expected fast fallback sequence [gemini-3.5-flash, gemini-3.5-flash-lite], got %v", seenModels)
	}
}

func TestResolveGeminiAPIKeyDecoupled(t *testing.T) {
	// 1. Gemini chat shares main APIKey when GeminiAPIKey is empty
	gemCfg := AIConfig{
		Provider: "gemini",
		APIKey:   "AIzaChatKey",
		BaseURL:  "https://generativelanguage.googleapis.com/v1beta/openai",
	}
	if got := gemCfg.ResolveGeminiAPIKey(); got != "AIzaChatKey" {
		t.Fatalf("expected AIzaChatKey for gemini provider, got %q", got)
	}

	// 2. OpenAI chat with dedicated GeminiAPIKey keeps Google key isolated
	oaCfg := AIConfig{
		Provider:     "openai",
		APIKey:       "sk-openai-chat",
		GeminiAPIKey: "AIzaGoogleAuxKey",
		BaseURL:      "https://api.openai.com/v1",
	}
	if got := oaCfg.ResolveGeminiAPIKey(); got != "AIzaGoogleAuxKey" {
		t.Fatalf("expected AIzaGoogleAuxKey when OpenAI is chat provider, got %q", got)
	}

	// 3. OpenAI chat without GeminiAPIKey must NOT leak sk-... key to Google services
	oaNoGem := AIConfig{
		Provider: "openai",
		APIKey:   "sk-openai-only",
		BaseURL:  "https://api.openai.com/v1",
	}
	if got := oaNoGem.ResolveGeminiAPIKey(); got != "" {
		t.Fatalf("expected empty Google key when OpenAI is used without GeminiAPIKey, got %q", got)
	}

	// 4. Local Ollama detection
	olCfg := AIConfig{
		Provider:     "ollama",
		BaseURL:      "http://localhost:11434/v1",
		GeminiAPIKey: "AIzaHybridKey",
	}
	if !olCfg.IsLocalEndpoint() {
		t.Fatalf("expected IsLocalEndpoint=true for ollama")
	}
	if got := olCfg.ResolveGeminiAPIKey(); got != "AIzaHybridKey" {
		t.Fatalf("expected hybrid Gemini key alongside Ollama, got %q", got)
	}
}
