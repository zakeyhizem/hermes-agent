package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"hermes-agent/internal/agent"
	"hermes-agent/internal/memory"
)

func TestVoiceLiveConfigHelpers(t *testing.T) {
	cfg := DefaultVoiceLiveConfig()
	if cfg.Model != "gemini-4-live" || cfg.VoiceName != "Aoede" || !cfg.AutoLogToChat {
		t.Fatalf("unexpected default voice config: %+v", cfg)
	}

	if maskSecret("") != "" {
		t.Fatal("expected empty mask for empty secret")
	}
	if maskSecret("short") != "*****" {
		t.Fatalf("unexpected short mask: %q", maskSecret("short"))
	}
	if maskSecret("AIzaSy1234567890wxyz") != "AIza...wxyz" {
		t.Fatalf("unexpected long mask: %q", maskSecret("AIzaSy1234567890wxyz"))
	}

	wsURL, err := buildGeminiLiveWSURL("", "secretKey123")
	if err != nil {
		t.Fatalf("buildGeminiLiveWSURL failed: %v", err)
	}
	if !strings.HasPrefix(wsURL, "wss://generativelanguage.googleapis.com/") || !strings.Contains(wsURL, "key=secretKey123") {
		t.Fatalf("unexpected WS URL: %s", wsURL)
	}

	if _, err := buildGeminiLiveWSURL("http://invalid.scheme", "k"); err == nil {
		t.Fatal("expected error for non-ws scheme")
	}

	setup := buildGeminiLiveSetup(cfg, "تعليمات")
	b, _ := json.Marshal(setup)
	js := string(b)
	for _, needle := range []string{"models/gemini-4-live", `"AUDIO"`, `"Aoede"`, "inputAudioTranscription", "outputAudioTranscription", "ask_orvio_system"} {
		if !strings.Contains(js, needle) {
			t.Fatalf("setup JSON missing %s: %s", needle, js)
		}
	}
}

func TestCleanReplyForVoiceSpeech(t *testing.T) {
	raw := "أهلاً بك، إجمالي المبيعات **250,000 ريال**.\n```a2ui\n{\"type\":\"chart\"}\n```\nشكراً."
	cleaned := cleanReplyForVoiceSpeech(raw)
	if strings.Contains(cleaned, "```") || strings.Contains(cleaned, "**") {
		t.Fatalf("expected markdown/code blocks stripped, got: %q", cleaned)
	}
	if !strings.Contains(cleaned, "250,000 ريال") || !strings.Contains(cleaned, "رسم بياني") {
		t.Fatalf("expected core text and chart note preserved, got: %q", cleaned)
	}
}

func TestVoiceConfigRoutesAndAuth(t *testing.T) {
	store, err := memory.NewLocalStore(filepath.Join(t.TempDir(), "voice_srv.db"))
	if err != nil {
		t.Fatalf("NewLocalStore failed: %v", err)
	}
	defer store.Close()

	srv := &Server{
		store:    store,
		mux:      http.NewServeMux(),
		sessions: make(map[string]sessionEntry),
	}
	srv.registerVoiceRoutes()

	// 1. Unauthenticated requests must be rejected with 401
	reqUnauth := httptest.NewRequest(http.MethodGet, "/api/config/voice", nil)
	recUnauth := httptest.NewRecorder()
	srv.mux.ServeHTTP(recUnauth, reqUnauth)
	if recUnauth.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for unauthenticated GET /api/config/voice, got %d", recUnauth.Code)
	}

	reqWSUnauth := httptest.NewRequest(http.MethodGet, "/ws/voice/live", nil)
	recWSUnauth := httptest.NewRecorder()
	srv.mux.ServeHTTP(recWSUnauth, reqWSUnauth)
	if recWSUnauth.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for unauthenticated WS /ws/voice/live, got %d", recWSUnauth.Code)
	}

	// 2. Admin saves voice config with real key, GET returns masked key
	srv.sessions["admin-tok"] = sessionEntry{UserID: 1, ExpiresAt: time.Now().Add(time.Hour)}
	payload := `{"enabled":true,"provider":"gemini_live","api_key":"AIzaSyTestLiveSecret9988","model":"gemini-4-live","voice_name":"Puck","language":"ar","auto_log_to_chat":true}`
	reqSave := httptest.NewRequest(http.MethodPost, "/api/config/voice", bytes.NewBufferString(payload))
	reqSave.AddCookie(&http.Cookie{Name: "hermes_token", Value: "admin-tok"})
	recSave := httptest.NewRecorder()
	srv.mux.ServeHTTP(recSave, reqSave)
	if recSave.Code != http.StatusOK {
		t.Fatalf("expected 200 on admin POST /api/config/voice, got %d: %s", recSave.Code, recSave.Body.String())
	}

	// Re-save with masked placeholder must preserve original API key
	payloadMasked := `{"enabled":true,"provider":"gemini_live","api_key":"AIza...9988","model":"gemini-3.8-live","voice_name":"Kore","language":"ar","auto_log_to_chat":false}`
	reqResave := httptest.NewRequest(http.MethodPost, "/api/config/voice", bytes.NewBufferString(payloadMasked))
	reqResave.AddCookie(&http.Cookie{Name: "hermes_token", Value: "admin-tok"})
	recResave := httptest.NewRecorder()
	srv.mux.ServeHTTP(recResave, reqResave)
	if recResave.Code != http.StatusOK {
		t.Fatalf("expected 200 on re-save, got %d", recResave.Code)
	}

	stored := srv.GetVoiceLiveConfig()
	if stored.APIKey != "AIzaSyTestLiveSecret9988" || stored.Model != "gemini-3.8-live" || stored.VoiceName != "Kore" || stored.AutoLogToChat {
		t.Fatalf("unexpected persisted voice config: %+v", stored)
	}

	reqGet := httptest.NewRequest(http.MethodGet, "/api/config/voice", nil)
	reqGet.AddCookie(&http.Cookie{Name: "hermes_token", Value: "admin-tok"})
	recGet := httptest.NewRecorder()
	srv.mux.ServeHTTP(recGet, reqGet)
	if recGet.Code != http.StatusOK || !strings.Contains(recGet.Body.String(), `"AIza...9988"`) || strings.Contains(recGet.Body.String(), "TestLiveSecret") {
		t.Fatalf("unexpected GET /api/config/voice response (%d): %s", recGet.Code, recGet.Body.String())
	}

	// 3. Shared main API key resolution when UseMainAPIKey is true
	ag := agent.NewAgent(&agent.ToolContext{})
	ag.SetConfig(agent.AIConfig{Provider: "gemini", APIKey: "AIzaMainPlatformKey"})
	srv.agent = ag

	sharedCfg := DefaultVoiceLiveConfig()
	if got := srv.ResolveVoiceAPIKey(sharedCfg); got != "AIzaMainPlatformKey" {
		t.Fatalf("expected shared main API key, got %q", got)
	}
	overrideCfg := VoiceLiveConfig{UseMainAPIKey: false, APIKey: "AIzaSeparateVoiceKey"}
	if got := srv.ResolveVoiceAPIKey(overrideCfg); got != "AIzaSeparateVoiceKey" {
		t.Fatalf("expected explicit voice override key, got %q", got)
	}
}

func TestFormatVoiceLiveError(t *testing.T) {
	apiKeyErr := errors.New("websocket: close 1007 (invalid payload data): API key not valid. Please pass a valid API key.")
	adminMsg := formatVoiceLiveError(apiKeyErr, true)
	if !strings.Contains(adminMsg, "مفتاح الربط") || strings.Contains(adminMsg, "websocket:") || strings.Contains(adminMsg, "invalid payload") {
		t.Fatalf("expected clean Arabic admin message for invalid API key, got: %q", adminMsg)
	}
	userMsg := formatVoiceLiveError(apiKeyErr, false)
	if !strings.Contains(userMsg, "مدير النظام") || strings.Contains(userMsg, "API key") {
		t.Fatalf("expected clean Arabic user message for invalid API key, got: %q", userMsg)
	}

	modelErr := errors.New("websocket: close 1008 (policy violation): models/gemini-4-live is not found for API version v1beta")
	if msg := formatVoiceLiveError(modelErr, true); !strings.Contains(msg, "غير متاح") || strings.Contains(msg, "gemini-4-live") {
		t.Fatalf("expected clean Arabic model-not-found message, got: %q", msg)
	}

	rateErr := errors.New("HTTP 429 RESOURCE_EXHAUSTED quota exceeded")
	if msg := formatVoiceLiveError(rateErr, true); !strings.Contains(msg, "الحد المؤقت") {
		t.Fatalf("expected Arabic rate-limit message, got: %q", msg)
	}

	netErr := errors.New("dial tcp: i/o timeout")
	if msg := formatVoiceLiveError(netErr, false); !strings.Contains(msg, "الشبكة") {
		t.Fatalf("expected Arabic network timeout message, got: %q", msg)
	}

	midSession1008 := errors.New("websocket: close 1008 (policy violation): Operation is not implemented, or supported, or enabled.")
	if msg := formatVoiceLiveSessionError(midSession1008, true, true, true); !strings.Contains(msg, "استعلام طويل") || strings.Contains(msg, "غير متاح") {
		t.Fatalf("expected long-query Arabic message for mid-session 1008 with inflight tool, got: %q", msg)
	}
	if msg := formatVoiceLiveSessionError(midSession1008, true, true, false); !strings.Contains(msg, "أغلق خادم الصوت المباشر الجلسة") || strings.Contains(msg, "غير متاح") {
		t.Fatalf("expected clean session-closed Arabic message for mid-session 1008 without inflight tool, got: %q", msg)
	}
	if msg := formatVoiceLiveSessionError(midSession1008, true, false, false); !strings.Contains(msg, "غير متاح") {
		t.Fatalf("expected model-unavailable Arabic message for pre-setup 1008, got: %q", msg)
	}
}

func TestRunVoiceAgentWithRetryRetriesTransientError(t *testing.T) {
	origDelay := voiceToolRetryDelay
	voiceToolRetryDelay = 5 * time.Millisecond
	defer func() { voiceToolRetryDelay = origDelay }()

	attempts := 0
	retried := false
	reply, _, err := runVoiceAgentWithRetry(context.Background(), func(ctx context.Context) (string, []agent.ThoughtStep, error) {
		attempts++
		if attempts == 1 {
			return "", nil, errors.New("temporary 503 upstream failure")
		}
		return "نجح الفحص في المحاولة الثانية", nil, nil
	}, func(attempt int, err error) {
		if attempt == 2 {
			retried = true
		}
	})
	if err != nil || attempts != 2 || !retried || reply != "نجح الفحص في المحاولة الثانية" {
		t.Fatalf("expected genuine 2nd attempt success, got attempts=%d retried=%v err=%v reply=%q", attempts, retried, err, reply)
	}
}

func TestRunVoiceAgentWithRetryDoesNotRetryCancelledContext(t *testing.T) {
	origDelay := voiceToolRetryDelay
	voiceToolRetryDelay = 5 * time.Millisecond
	defer func() { voiceToolRetryDelay = origDelay }()

	ctx, cancel := context.WithCancel(context.Background())
	attempts := 0
	_, _, err := runVoiceAgentWithRetry(ctx, func(runCtx context.Context) (string, []agent.ThoughtStep, error) {
		attempts++
		cancel()
		return "", nil, context.Canceled
	}, nil)
	if !errors.Is(err, context.Canceled) || attempts != 1 {
		t.Fatalf("expected 1 attempt on cancelled context, got attempts=%d err=%v", attempts, err)
	}
}

func TestBuildVoiceBgCompletionPrompt(t *testing.T) {
	okPrompt := buildVoiceBgCompletionPrompt("ديون الموردين", "إجمالي الالتزامات **450,000 ريال**.", nil)
	if !strings.Contains(okPrompt, "نتيجة الفحص الذي اكتمل للتو") || !strings.Contains(okPrompt, "450,000 ريال") || strings.Contains(okPrompt, "**") {
		t.Fatalf("unexpected success completion prompt: %q", okPrompt)
	}

	failPrompt := buildVoiceBgCompletionPrompt("ديون الموردين", "", context.DeadlineExceeded)
	if !strings.Contains(failPrompt, "انتهت المحاولة الخلفية") || !strings.Contains(failPrompt, "ممنوع تماماً قول «جارٍ المحاولة مجدداً»") {
		t.Fatalf("unexpected failure completion prompt: %q", failPrompt)
	}
}

func TestVoiceKeyIsolationWhenChatUsesNonGemini(t *testing.T) {
	ag := agent.NewAgent(&agent.ToolContext{})
	srv := &Server{agent: ag}
	vcfg := DefaultVoiceLiveConfig()

	// Hybrid mode: Ollama chat + dedicated GeminiAPIKey
	ag.SetConfig(agent.AIConfig{
		Provider:     "ollama",
		BaseURL:      "http://localhost:11434/v1",
		Model:        "qwen2.5:14b",
		GeminiAPIKey: "AIzaHybridVoiceKey",
	})
	if got := srv.ResolveVoiceAPIKey(vcfg); got != "AIzaHybridVoiceKey" {
		t.Fatalf("expected dedicated GeminiAPIKey for Live Voice alongside Ollama, got %q", got)
	}

	// OpenAI chat WITHOUT GeminiAPIKey must not pass sk-... to Gemini Live
	ag.SetConfig(agent.AIConfig{
		Provider: "openai",
		APIKey:   "sk-openai-only",
		BaseURL:  "https://api.openai.com/v1",
		Model:    "gpt-4o",
	})
	if got := srv.ResolveVoiceAPIKey(vcfg); got != "" {
		t.Fatalf("expected empty voice key when chat is OpenAI and no GeminiAPIKey is set, got %q", got)
	}
}
