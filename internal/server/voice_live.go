package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/gorilla/websocket"
	"hermes-agent/internal/agent"
	"hermes-agent/internal/memory"
)

const (
	defaultGeminiLiveModel    = "gemini-4-live"
	defaultGeminiLiveVoice    = "Aoede"
	defaultGeminiLiveEndpoint = "wss://generativelanguage.googleapis.com/ws/google.ai.generativelanguage.v1beta.GenerativeService.BidiGenerateContent"
	defaultWhatsAppReplyMode  = "auto"
	defaultWhatsAppTTSModel   = "gemini-2.5-flash-preview-tts"
)

var (
	voiceToolFastAckTimeout = 25 * time.Second
	voiceToolMaxDuration    = 120 * time.Second
	voiceToolRetryDelay     = 1500 * time.Millisecond
)

type voiceToolResult struct {
	reply string
	steps []agent.ThoughtStep
	err   error
}

type voiceBgState struct {
	running   bool
	prompt    string
	lastStep  string
	startedAt time.Time
}

func nonEmptyVoiceStep(step string) string {
	s := strings.TrimSpace(step)
	if s == "" {
		return "فحص قاعدة البيانات"
	}
	return s
}

// runVoiceAgentWithRetry executes runFn and performs one automatic retry if it fails with a transient error
// while ctx is still active.
func runVoiceAgentWithRetry(ctx context.Context, runFn func(context.Context) (string, []agent.ThoughtStep, error), onRetry func(attempt int, err error)) (string, []agent.ThoughtStep, error) {
	reply, steps, err := runFn(ctx)
	if err == nil || ctx.Err() != nil || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return reply, steps, err
	}
	if onRetry != nil {
		onRetry(2, err)
	}
	timer := time.NewTimer(voiceToolRetryDelay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return "", nil, ctx.Err()
	case <-timer.C:
	}
	return runFn(ctx)
}

func buildVoiceBgCompletionPrompt(userPrompt, reply string, err error) string {
	if err != nil {
		reason := "واجه النظام عطلاً فنياً مؤقتاً"
		if errors.Is(err, context.DeadlineExceeded) {
			reason = "استغرق فحص البيانات وقتاً أطول من الحد الأقصى المسموح للمكالمة الصوتية"
		}
		return fmt.Sprintf("[إشعار نهائي من النظام: انتهت المحاولة الخلفية وإعادة المحاولة التلقائية لطلب (%s) دون نتيجة لأن %s. أخبر المستخدم بصدق وبشكل مختصر بذلك، واقترح عليه تضييق السؤال بنقطة واحدة محددة أو إرساله نصياً في الدردشة. ممنوع تماماً قول «جارٍ المحاولة مجدداً» أو «يرجى الانتظار» لأن المحاولة انتهت بالفعل.]", userPrompt, reason)
	}
	clean := strings.TrimSpace(cleanReplyForVoiceSpeech(reply))
	return fmt.Sprintf("[نتيجة الفحص الذي اكتمل للتو لطلب (%s). اقرأ الخلاصة والأرقام التالية للمستخدم فوراً وبصوت طبيعي ومباشر بدون مقدمات اعتذار:]\n%s", userPrompt, clean)
}

// VoiceLiveConfig holds the standalone configuration for real-time voice conversations (Gemini Live API).
type VoiceLiveConfig struct {
	Enabled           bool   `json:"enabled"`
	UseMainAPIKey     bool   `json:"use_main_api_key"`
	Provider          string `json:"provider"`
	APIKey            string `json:"api_key"`
	Model             string `json:"model"`
	VoiceName         string `json:"voice_name"`
	Endpoint          string `json:"endpoint"`
	Language          string `json:"language"`
	SystemInstruction string `json:"system_instruction"`
	AutoLogToChat     bool   `json:"auto_log_to_chat"`
	WhatsAppReplyMode string `json:"whatsapp_reply_mode"` // "auto" | "voice" | "text"
	WhatsAppTTSModel  string `json:"whatsapp_tts_model"`
}

// DefaultVoiceLiveConfig returns the baseline configuration using Google Gemini 4 Live.
func DefaultVoiceLiveConfig() VoiceLiveConfig {
	return VoiceLiveConfig{
		Enabled:           true,
		UseMainAPIKey:     true,
		Provider:          "gemini_live",
		Model:             defaultGeminiLiveModel,
		VoiceName:         defaultGeminiLiveVoice,
		Endpoint:          defaultGeminiLiveEndpoint,
		Language:          "ar",
		AutoLogToChat:     true,
		WhatsAppReplyMode: defaultWhatsAppReplyMode,
		WhatsAppTTSModel:  defaultWhatsAppTTSModel,
	}
}

func (c *VoiceLiveConfig) applyDefaults() {
	if strings.TrimSpace(c.Provider) == "" {
		c.Provider = "gemini_live"
	}
	if strings.TrimSpace(c.Model) == "" {
		c.Model = defaultGeminiLiveModel
	}
	if strings.TrimSpace(c.VoiceName) == "" {
		c.VoiceName = defaultGeminiLiveVoice
	}
	if strings.TrimSpace(c.Endpoint) == "" {
		c.Endpoint = defaultGeminiLiveEndpoint
	}
	if strings.TrimSpace(c.Language) == "" {
		c.Language = "ar"
	}
	mode := strings.ToLower(strings.TrimSpace(c.WhatsAppReplyMode))
	if mode != "auto" && mode != "voice" && mode != "text" {
		c.WhatsAppReplyMode = defaultWhatsAppReplyMode
	} else {
		c.WhatsAppReplyMode = mode
	}
	if strings.TrimSpace(c.WhatsAppTTSModel) == "" {
		c.WhatsAppTTSModel = defaultWhatsAppTTSModel
	}
}

func maskSecret(key string) string {
	k := strings.TrimSpace(key)
	if k == "" {
		return ""
	}
	if len(k) <= 8 {
		return strings.Repeat("*", len(k))
	}
	return k[:4] + "..." + k[len(k)-4:]
}

func (s *Server) GetVoiceLiveConfig() VoiceLiveConfig {
	cfg := DefaultVoiceLiveConfig()
	if s.store == nil {
		return cfg
	}
	raw, err := s.store.GetSetting("voice_live_config")
	if err != nil || strings.TrimSpace(raw) == "" {
		return cfg
	}
	var rawMap map[string]json.RawMessage
	_ = json.Unmarshal([]byte(raw), &rawMap)
	_ = json.Unmarshal([]byte(raw), &cfg)
	if _, hasFlag := rawMap["use_main_api_key"]; !hasFlag && strings.TrimSpace(cfg.APIKey) == "" {
		cfg.UseMainAPIKey = true
	}
	cfg.applyDefaults()
	return cfg
}

// ResolveVoiceAPIKey returns the shared Google Gemini API key when UseMainAPIKey is enabled
// (or no standalone voice key is configured), otherwise the dedicated voice key.
func (s *Server) ResolveVoiceAPIKey(cfg VoiceLiveConfig) string {
	if (cfg.UseMainAPIKey || strings.TrimSpace(cfg.APIKey) == "") && s.agent != nil {
		mainKey := s.agent.GetConfig().ResolveGeminiAPIKey()
		if mainKey != "" {
			return mainKey
		}
	}
	return strings.TrimSpace(cfg.APIKey)
}

func (s *Server) registerVoiceRoutes() {
	s.mux.HandleFunc("/api/config/voice", s.handleVoiceConfig)
	s.mux.HandleFunc("/api/config/voice/test", s.handleVoiceTest)
	s.mux.HandleFunc("/ws/voice/live", s.handleVoiceLiveWS)
}

func (s *Server) handleVoiceConfig(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		if u := s.requireUser(w, r); u == nil {
			return
		}
		cfg := s.GetVoiceLiveConfig()
		resolvedKey := s.ResolveVoiceAPIKey(cfg)
		hasKey := resolvedKey != ""
		resp := struct {
			VoiceLiveConfig
			HasKey bool `json:"has_key"`
		}{
			VoiceLiveConfig: cfg,
			HasKey:          hasKey,
		}
		resp.APIKey = maskSecret(cfg.APIKey)
		jsonResponse(w, http.StatusOK, resp)

	case http.MethodPost:
		if u := s.requireAdmin(w, r); u == nil {
			return
		}
		var req VoiceLiveConfig
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			jsonError(w, http.StatusBadRequest, "صيغة البيانات غير صالحة")
			return
		}
		existing := s.GetVoiceLiveConfig()
		req.APIKey = strings.TrimSpace(req.APIKey)
		if strings.Contains(req.APIKey, "...") || strings.Contains(req.APIKey, "***") {
			req.APIKey = existing.APIKey
		}
		req.applyDefaults()

		b, err := json.Marshal(req)
		if err != nil {
			jsonError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if err := s.store.SetSetting("voice_live_config", string(b)); err != nil {
			jsonError(w, http.StatusInternalServerError, err.Error())
			return
		}
		jsonResponse(w, http.StatusOK, map[string]interface{}{
			"message": "تم حفظ إعدادات الصوت المباشر بنجاح",
			"has_key": s.ResolveVoiceAPIKey(req) != "",
		})

	default:
		jsonError(w, http.StatusMethodNotAllowed, "Method not allowed")
	}
}

func (s *Server) handleVoiceTest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	if u := s.requireAdmin(w, r); u == nil {
		return
	}

	var req VoiceLiveConfig
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonError(w, http.StatusBadRequest, "صيغة البيانات غير صالحة")
		return
	}
	existing := s.GetVoiceLiveConfig()
	req.APIKey = strings.TrimSpace(req.APIKey)
	if strings.Contains(req.APIKey, "...") || strings.Contains(req.APIKey, "***") {
		req.APIKey = existing.APIKey
	}
	req.applyDefaults()

	apiKey := s.ResolveVoiceAPIKey(req)
	if apiKey == "" {
		jsonError(w, http.StatusBadRequest, "يرجى إدخال مفتاح Google Gemini API أولاً (أو حفظه في إعدادات الذكاء الاصطناعي الموحدة)")
		return
	}

	wsURL, err := buildGeminiLiveWSURL(req.Endpoint, apiKey)
	if err != nil {
		jsonError(w, http.StatusBadRequest, fmt.Sprintf("رابط WebSocket غير صالح: %v", err))
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()

	wsHeaders := http.Header{"x-goog-api-key": []string{apiKey}}
	conn, _, err := websocket.DefaultDialer.DialContext(ctx, wsURL, wsHeaders)
	if err != nil {
		log.Printf("[VoiceLive] Test dial failed: %v", err)
		jsonError(w, http.StatusBadRequest, formatVoiceLiveError(err, true))
		return
	}
	defer conn.Close()

	setupMsg := map[string]interface{}{
		"setup": map[string]interface{}{
			"model": normalizeGeminiLiveModel(req.Model),
			"generationConfig": map[string]interface{}{
				"responseModalities": []string{"AUDIO"},
			},
		},
	}
	if err := conn.WriteJSON(setupMsg); err != nil {
		log.Printf("[VoiceLive] Test write setup failed: %v", err)
		jsonError(w, http.StatusBadRequest, formatVoiceLiveError(err, true))
		return
	}

	_ = conn.SetReadDeadline(time.Now().Add(10 * time.Second))
	_, raw, err := conn.ReadMessage()
	if err != nil {
		log.Printf("[VoiceLive] Test read setup response failed (%s): %v", req.Model, err)
		jsonError(w, http.StatusBadRequest, formatVoiceLiveError(err, true))
		return
	}

	var parsed map[string]interface{}
	if err := json.Unmarshal(raw, &parsed); err == nil {
		if errObj, hasErr := parsed["error"]; hasErr {
			log.Printf("[VoiceLive] Test upstream error: %v", errObj)
			jsonError(w, http.StatusBadRequest, formatVoiceLiveError(fmt.Errorf("%v", errObj), true))
			return
		}
		if _, ok := parsed["setupComplete"]; ok {
			jsonResponse(w, http.StatusOK, map[string]string{
				"message": fmt.Sprintf("تم الاتصال بنجاح بنموذج الصوت المباشر (%s) والصوت (%s).", req.Model, req.VoiceName),
			})
			return
		}
	}

	jsonResponse(w, http.StatusOK, map[string]string{
		"message": fmt.Sprintf("تم التحقق من الاتصال بنجاح مع %s.", req.Model),
	})
}

// formatVoiceLiveError translates upstream WebSocket/API errors into clear, actionable Arabic messages
// without leaking raw English protocol text or model details to end users.
func formatVoiceLiveError(err error, isAdmin bool) string {
	return formatVoiceLiveSessionError(err, isAdmin, false, false)
}

func formatVoiceLiveSessionError(err error, isAdmin, setupCompleted, hadInflightTool bool) string {
	if err == nil {
		return ""
	}
	low := strings.ToLower(err.Error())

	switch {
	case strings.Contains(low, "api key not valid") ||
		strings.Contains(low, "api_key_invalid") ||
		strings.Contains(low, "invalid api key") ||
		strings.Contains(low, "unauthenticated") ||
		strings.Contains(low, "401") ||
		strings.Contains(low, "403") ||
		strings.Contains(low, "permission_denied"):
		if isAdmin {
			return "مفتاح الربط (API Key) غير صالح لخدمة الصوت المباشر. يرجى فتح الإعدادات والتأكد من إدخال مفتاح Google صحيح بدون مسافات زائدة ثم حفظ الإعدادات."
		}
		return "تعذر تشغيل المحادثة الصوتية حالياً بسبب إعدادات الخدمة. يرجى إبلاغ مدير النظام."

	case strings.Contains(low, "1008") &&
		setupCompleted &&
		!strings.Contains(low, "not found") &&
		!strings.Contains(low, "not supported") &&
		!strings.Contains(low, "unsupported"):
		if hadInflightTool {
			return "انقطعت الجلسة الصوتية أثناء تنفيذ استعلام طويل على قاعدة البيانات. يرجى الضغط على «إعادة المحاولة» وتحديد السؤال بشكل أدق."
		}
		return "أغلق خادم الصوت المباشر الجلسة مؤقتاً. يرجى الضغط على «إعادة المحاولة» للمتابعة."

	case strings.Contains(low, "not found") ||
		strings.Contains(low, "not supported") ||
		strings.Contains(low, "unsupported") ||
		strings.Contains(low, "1008"):
		if isAdmin {
			return "نموذج الصوت المباشر المحدد غير متاح على هذا المفتاح حالياً. يرجى فتح إعدادات الصوت المباشر واختيار نموذج آخر متاح ثم الضغط على «اختبار الاتصال المباشر»."
		}
		return "خدمة المحادثة الصوتية غير متاحة مؤقتاً. يرجى المحاولة لاحقاً أو التواصل مع مدير النظام."

	case strings.Contains(low, "429") ||
		strings.Contains(low, "quota") ||
		strings.Contains(low, "resource_exhausted") ||
		strings.Contains(low, "rate limit"):
		return "تم الوصول إلى الحد المؤقت لطلبات الخدمة الصوتية. يرجى الانتظار قليلاً ثم الضغط على «إعادة المحاولة»."

	case strings.Contains(low, "timeout") ||
		strings.Contains(low, "deadline exceeded") ||
		strings.Contains(low, "connection refused") ||
		strings.Contains(low, "no such host") ||
		strings.Contains(low, "eof") ||
		strings.Contains(low, "1006") ||
		strings.Contains(low, "network"):
		return "تعذر الاتصال بخدمة الصوت المباشر بسبب بطء أو انقطاع مؤقت في الشبكة. يرجى التحقق من الاتصال ثم الضغط على «إعادة المحاولة»."

	case strings.Contains(low, "1007") ||
		strings.Contains(low, "invalid payload") ||
		strings.Contains(low, "invalid argument") ||
		strings.Contains(low, "invalid_argument"):
		if isAdmin {
			return "تعذر تهيئة الجلسة الصوتية بالبيانات الحالية. يرجى مراجعة مفتاح الربط وإعدادات الصوت المباشر وتجربة «اختبار الاتصال المباشر»."
		}
		return "تعذر بدء الجلسة الصوتية حالياً. يرجى إعادة المحاولة بعد قليل."

	default:
		return "انقطع الاتصال بالمحادثة الصوتية بشكل غير متوقع. يرجى الضغط على «إعادة المحاولة»."
	}
}

func normalizeGeminiLiveModel(model string) string {
	m := strings.TrimSpace(model)
	if m == "" {
		m = defaultGeminiLiveModel
	}
	if strings.HasPrefix(m, "models/") {
		return m
	}
	return "models/" + m
}

func buildGeminiLiveWSURL(endpoint, apiKey string) (string, error) {
	ep := strings.TrimSpace(endpoint)
	if ep == "" {
		ep = defaultGeminiLiveEndpoint
	}
	u, err := url.Parse(ep)
	if err != nil {
		return "", err
	}
	if u.Scheme != "wss" && u.Scheme != "ws" {
		return "", fmt.Errorf("unsupported scheme %q (expected wss)", u.Scheme)
	}
	q := u.Query()
	q.Set("key", strings.TrimSpace(apiKey))
	u.RawQuery = q.Encode()
	return u.String(), nil
}

func buildGeminiLiveSetup(cfg VoiceLiveConfig, sysPrompt string) map[string]interface{} {
	cfg.applyDefaults()
	setup := map[string]interface{}{
		"model": normalizeGeminiLiveModel(cfg.Model),
		"generationConfig": map[string]interface{}{
			"responseModalities": []string{"AUDIO"},
			"speechConfig": map[string]interface{}{
				"voiceConfig": map[string]interface{}{
					"prebuiltVoiceConfig": map[string]interface{}{
						"voiceName": cfg.VoiceName,
					},
				},
			},
		},
		"inputAudioTranscription":  map[string]interface{}{},
		"outputAudioTranscription": map[string]interface{}{},
		"systemInstruction": map[string]interface{}{
			"parts": []map[string]string{
				{"text": sysPrompt},
			},
		},
		"tools": []map[string]interface{}{
			{
				"functionDeclarations": []map[string]interface{}{
					{
						"name":        "ask_orvio_system",
						"description": "تنفيذ أي استعلام أو تحليل على قاعدة البيانات، معرفة الجداول والأعمدة، متابعة مديونيات العملاء أو إنشاء/تشغيل حملات التحصيل، جدولة المهام، إرسال رسائل واتساب/تيليجرام، أو تصدير التقارير والرسوم البيانية. يجب استدعاء هذه الأداة دائماً لأي معلومة حقيقية أو إجراء داخل النظام وعدم تخمين أي أرقام.",
						"parameters": map[string]interface{}{
							"type": "OBJECT",
							"properties": map[string]interface{}{
								"request": map[string]interface{}{
									"type":        "STRING",
									"description": "طلب مختصر ومحدد بنقطة واحدة للبحث السريع وإعطاء خلاصة صوتية فورية (تجنّب دمج عدة تقارير ثقيلة في نداء واحد حتى لا ينقطع البث الصوتي).",
								},
							},
							"required": []string{"request"},
						},
					},
				},
			},
		},
	}
	return map[string]interface{}{
		"setup": setup,
	}
}

func (s *Server) buildVoiceSystemInstruction(cfg VoiceLiveConfig, user *memory.User, sessionID string) string {
	var b strings.Builder
	if s.agent != nil {
		b.WriteString(s.agent.IdentityPromptBlock())
	}
	b.WriteString("أنت تتحدث في مكالمة صوتية مباشرة مع المستخدم الداخلي/المدير لإدارة الأعمال، قواعد البيانات، وخدمة العملاء.\n")
	b.WriteString(fmt.Sprintf("التاريخ والوقت الحالي: %s.\n", time.Now().Format("2006-01-02 15:04")))

	if user != nil {
		b.WriteString(fmt.Sprintf("المستخدم المتحدث معك الآن: %s (الصلاحية: %s).\n", user.Name, user.Role))
	}

	if s.dbMgr != nil && s.dbMgr.IsConnected() {
		dbCfg := s.dbMgr.GetConfig()
		b.WriteString(fmt.Sprintf("حالة قاعدة البيانات: متصلة (%s / %s، وضع القراءة فقط: %v).\n", dbCfg.Type, dbCfg.Database, dbCfg.ReadOnly))
	} else {
		b.WriteString("حالة قاعدة البيانات: غير متصلة حالياً.\n")
	}

	switch strings.ToLower(strings.TrimSpace(cfg.Language)) {
	case "en":
		b.WriteString("اللغة الافتراضية: الإنجليزية، إلا إذا تحدث المستخدم بالعربية.\n")
	case "auto":
		b.WriteString("تحدّث بنفس لغة ولهجة المستخدم (العربية أو الإنجليزية).\n")
	default:
		b.WriteString("تحدّث باللغة العربية الواضحة والطبيعية وبأسلوب مهذب ومختصر ومناسب للمحادثة الصوتية.\n")
	}

	b.WriteString(`قواعد صارمة للمحادثة الصوتية:
1. أي سؤال عن بيانات أو أرقام أو فواتير أو مبيعات أو عملاء أو أرصدة أو جداول أو حملات مديونية أو جدولة مهام أو تصدير ملفات أو إرسال رسائل: استدعِ أداة "ask_orvio_system" فوراً ولا تخمّن أي رقم من عندك.
2. أثناء تنفيذ الأداة يمكنك طمأنة المستخدم بعبارة قصيرة مثل "حاضر، لحظة واحدة أراجع النظام".
3. عند استلام نتيجة الأداة، اشرح الخلاصة والأرقام الرئيسية بصوت طبيعي ومختصر وسلس بدون قراءة رموز أو أكواد برمجية أو جداول طويلة حرفاً بحرف.
4. إذا وُجدت رسوم بيانية أو تقارير، أخبر المستخدم أن التفاصيل والرسوم ظهرت له في شاشة الدردشة أمامه.
5. لا تعرّف بنفسك ولا تذكر اسمك أو مسماك الوظيفي أو اسم الشركة في التحيات العادية مع المستخدم الداخلي أو المدير؛ رد على السلام مباشرة باختصار (مثل: وعليكم السلام، تفضل كيف أساعدك؟)، ولا تذكر هويتك إلا إذا طُلب منك صراحةً.
6. ممنوع منعاً باتاً أن تقول للمستخدم «جارٍ المحاولة مجدداً» أو «أحاول الآن» أو «يرجى الانتظار» ما لم تكن قد استدعيت أداة "ask_orvio_system" فعلياً أو تلقّيت من النظام حالة "in_progress". وإذا أبلغك النظام بفشل نهائي بعد إعادة المحاولة، أخبر المستخدم بصدق وبوضوح دون ادّعاء أنك لا تزال تحاول.
7. عندما يرسل لك النظام رسالة تبدأ بـ [نتيجة الفحص الذي اكتمل للتو...]، اقرأ الخلاصة والأرقام للمستخدم فوراً بصوت طبيعي ومباشر.`)

	if strings.TrimSpace(cfg.SystemInstruction) != "" {
		b.WriteString("\n\nتعليمات إضافية من مدير النظام:\n")
		b.WriteString(strings.TrimSpace(cfg.SystemInstruction))
	}

	if s.store != nil && sessionID != "" {
		if hist, err := s.store.GetChatHistory(sessionID, 6); err == nil && len(hist) > 0 {
			b.WriteString("\n\nمقتطف من آخر المحادثة الحالية في الجلسة:")
			start := 0
			if len(hist) > 4 {
				start = len(hist) - 4
			}
			for _, h := range hist[start:] {
				txt := cleanReplyForVoiceSpeech(h.Content)
				runes := []rune(txt)
				if len(runes) > 250 {
					txt = string(runes[:250]) + "..."
				}
				if strings.TrimSpace(txt) != "" {
					b.WriteString(fmt.Sprintf("\n- %s: %s", h.Role, txt))
				}
			}
		}
	}

	return b.String()
}

// cleanReplyForVoiceSpeech removes heavy code/UI fenced blocks and markdown symbols so Gemini Live
// reads concise spoken summaries while full charts/tables render visually in chat history.
func cleanReplyForVoiceSpeech(reply string) string {
	s := strings.ReplaceAll(reply, "\r\n", "\n")

	for {
		start := strings.Index(s, "```")
		if start == -1 {
			break
		}
		end := strings.Index(s[start+3:], "```")
		if end == -1 {
			s = s[:start]
			break
		}
		block := s[start : start+3+end+3]
		replacement := " "
		if strings.Contains(block, "a2ui") || strings.Contains(block, "chart") {
			replacement = " [تم عرض رسم بياني/بطاقة مرئية في الدردشة] "
		}
		s = s[:start] + replacement + s[start+3+end+3:]
	}

	replacer := strings.NewReplacer("**", "", "__", "", "###", "", "##", "", "`", "")
	s = replacer.Replace(s)
	for strings.Contains(s, "\n\n\n") {
		s = strings.ReplaceAll(s, "\n\n\n", "\n\n")
	}
	s = strings.TrimSpace(s)

	if utf8.RuneCountInString(s) > 4000 {
		runes := []rune(s)
		s = string(runes[:4000]) + "\n...(بقية التفاصيل معروضة في المحادثة)"
	}
	return s
}

func scopeVoiceSessionID(user *memory.User, requested string) string {
	sid := strings.TrimSpace(requested)
	if sid == "" || strings.HasPrefix(sid, "debt_customer:") {
		if user != nil && user.Role == "admin" {
			return "web_dashboard"
		}
		if user != nil {
			return fmt.Sprintf("web:u%d:main", user.ID)
		}
		return "web_dashboard"
	}
	if user != nil && user.Role != "admin" {
		userPrefix := fmt.Sprintf("web:u%d:", user.ID)
		userExact := fmt.Sprintf("web:u%d", user.ID)
		if !strings.HasPrefix(sid, userPrefix) && sid != userExact {
			sid = fmt.Sprintf("web:u%d:%s", user.ID, strings.TrimPrefix(sid, "session_"))
		}
	}
	return sid
}

func (s *Server) handleVoiceLiveWS(w http.ResponseWriter, r *http.Request) {
	user := s.authenticateRequest(r)
	if user == nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	clientConn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("[VoiceLive] WebSocket upgrade failed: %v", err)
		return
	}
	defer clientConn.Close()

	var clientWriteMu sync.Mutex
	writeClient := func(payload interface{}) error {
		clientWriteMu.Lock()
		defer clientWriteMu.Unlock()
		return clientConn.WriteJSON(payload)
	}

	isAdmin := user.Role == "admin"

	cfg := s.GetVoiceLiveConfig()
	apiKey := s.ResolveVoiceAPIKey(cfg)
	if !cfg.Enabled || apiKey == "" {
		msg := "المحادثة الصوتية المباشرة غير مفعّلة حالياً. يرجى التواصل مع مدير النظام."
		if isAdmin {
			msg = "يرجى تفعيل المحادثة الصوتية وإدخال مفتاح Google صحيح في الإعدادات أولاً."
		}
		_ = writeClient(map[string]interface{}{
			"type":    "error",
			"message": msg,
		})
		time.Sleep(80 * time.Millisecond)
		return
	}

	wsURL, err := buildGeminiLiveWSURL(cfg.Endpoint, apiKey)
	if err != nil {
		log.Printf("[VoiceLive] Invalid endpoint %q: %v", cfg.Endpoint, err)
		_ = writeClient(map[string]interface{}{
			"type":    "error",
			"message": "إعدادات رابط الخدمة الصوتية غير صحيحة. يرجى مراجعة الإعدادات.",
		})
		time.Sleep(80 * time.Millisecond)
		return
	}

	sessionID := scopeVoiceSessionID(user, r.URL.Query().Get("session_id"))

	dialCtx, dialCancel := context.WithTimeout(r.Context(), 15*time.Second)
	wsHeaders := http.Header{"x-goog-api-key": []string{apiKey}}
	geminiConn, httpResp, err := websocket.DefaultDialer.DialContext(dialCtx, wsURL, wsHeaders)
	dialCancel()
	if err != nil {
		detail := err.Error()
		if httpResp != nil {
			detail = fmt.Sprintf("HTTP %d (%v)", httpResp.StatusCode, err)
		}
		log.Printf("[VoiceLive] Dial upstream failed (session=%s): %s", sessionID, detail)
		_ = writeClient(map[string]interface{}{
			"type":    "error",
			"message": formatVoiceLiveError(fmt.Errorf("%s", detail), isAdmin),
		})
		time.Sleep(80 * time.Millisecond)
		return
	}
	defer geminiConn.Close()

	var geminiWriteMu sync.Mutex
	writeGemini := func(payload interface{}) error {
		geminiWriteMu.Lock()
		defer geminiWriteMu.Unlock()
		return geminiConn.WriteJSON(payload)
	}

	sysPrompt := s.buildVoiceSystemInstruction(cfg, user, sessionID)
	if err := writeGemini(buildGeminiLiveSetup(cfg, sysPrompt)); err != nil {
		log.Printf("[VoiceLive] Write setup failed (session=%s): %v", sessionID, err)
		_ = writeClient(map[string]interface{}{
			"type":    "error",
			"message": formatVoiceLiveError(err, isAdmin),
		})
		time.Sleep(80 * time.Millisecond)
		return
	}

	sessionCtx, cancelSession := context.WithCancel(context.Background())
	defer cancelSession()

	var setupCompleted atomic.Bool
	var suppressNextCasualFlush atomic.Bool
	var callsMu sync.Mutex
	inflightCalls := make(map[string]context.CancelFunc)
	var bgMu sync.Mutex
	var bgState voiceBgState
	hasInflightTool := func() bool {
		callsMu.Lock()
		n := len(inflightCalls)
		callsMu.Unlock()
		return n > 0
	}
	cancelAllInflight := func() {
		callsMu.Lock()
		for id, fn := range inflightCalls {
			fn()
			delete(inflightCalls, id)
		}
		callsMu.Unlock()
	}
	defer cancelAllInflight()

	type wsErr struct {
		source string
		err    error
	}
	errCh := make(chan wsErr, 2)

	// 1. Browser -> Gemini reader loop
	go func() {
		for {
			_, raw, readErr := clientConn.ReadMessage()
			if readErr != nil {
				errCh <- wsErr{source: "client", err: readErr}
				return
			}
			var msg struct {
				Type string `json:"type"`
				Data string `json:"data"`
				Text string `json:"text"`
			}
			if err := json.Unmarshal(raw, &msg); err != nil {
				continue
			}

			switch msg.Type {
			case "audio":
				if msg.Data == "" || hasInflightTool() {
					continue
				}
				payload := map[string]interface{}{
					"realtimeInput": map[string]interface{}{
						"audio": map[string]string{
							"mimeType": "audio/pcm;rate=16000",
							"data":     msg.Data,
						},
					},
				}
				if err := writeGemini(payload); err != nil {
					errCh <- wsErr{source: "gemini", err: err}
					return
				}

			case "text":
				if strings.TrimSpace(msg.Text) == "" {
					continue
				}
				payload := map[string]interface{}{
					"clientContent": map[string]interface{}{
						"turns": []map[string]interface{}{
							{
								"role":  "user",
								"parts": []map[string]string{{"text": msg.Text}},
							},
						},
						"turnComplete": true,
					},
				}
				if err := writeGemini(payload); err != nil {
					errCh <- wsErr{source: "gemini", err: err}
					return
				}

			case "ping":
				_ = writeClient(map[string]string{"type": "pong"})
			}
		}
	}()

	// 2. Gemini -> Browser reader loop
	go func() {
		var (
			inputBuf         strings.Builder
			outputBuf        strings.Builder
			usedToolThisTurn bool
		)

		flushCasualTurnToStore := func() {
			uText := strings.TrimSpace(inputBuf.String())
			aText := strings.TrimSpace(outputBuf.String())
			inputBuf.Reset()
			outputBuf.Reset()

			wasTool := usedToolThisTurn
			usedToolThisTurn = false

			if suppressNextCasualFlush.Swap(false) {
				return
			}
			if wasTool || !cfg.AutoLogToChat || s.store == nil || (uText == "" && aText == "") {
				return
			}
			if uText != "" {
				_ = s.store.AddChatMessage(&memory.ChatMessage{
					SessionID: sessionID,
					Role:      "user",
					Content:   uText,
				})
			}
			if aText != "" {
				_ = s.store.AddChatMessage(&memory.ChatMessage{
					SessionID: sessionID,
					Role:      "assistant",
					Content:   aText,
				})
			}
			_ = writeClient(map[string]interface{}{
				"type":       "chat_synced",
				"session_id": sessionID,
			})
			if len([]rune(uText)) >= 3 {
				s.maybeGenerateSessionTitle(sessionID, uText, aText)
			}
		}

		for {
			_, raw, readErr := geminiConn.ReadMessage()
			if readErr != nil {
				errCh <- wsErr{source: "gemini", err: readErr}
				return
			}

			var envelope struct {
				SetupComplete *json.RawMessage `json:"setupComplete"`
				Error         *struct {
					Code    int    `json:"code"`
					Message string `json:"message"`
					Status  string `json:"status"`
				} `json:"error"`
				ServerContent *struct {
					Interrupted         bool `json:"interrupted"`
					TurnComplete        bool `json:"turnComplete"`
					InputTranscription  *struct {
						Text string `json:"text"`
					} `json:"inputTranscription"`
					OutputTranscription *struct {
						Text string `json:"text"`
					} `json:"outputTranscription"`
					ModelTurn *struct {
						Parts []struct {
							Text       string `json:"text"`
							InlineData *struct {
								MimeType string `json:"mimeType"`
								Data     string `json:"data"`
							} `json:"inlineData"`
						} `json:"parts"`
					} `json:"modelTurn"`
				} `json:"serverContent"`
				ToolCall *struct {
					FunctionCalls []struct {
						ID   string                 `json:"id"`
						Name string                 `json:"name"`
						Args map[string]interface{} `json:"args"`
					} `json:"functionCalls"`
				} `json:"toolCall"`
				ToolCallCancellation *struct {
					IDs []string `json:"ids"`
				} `json:"toolCallCancellation"`
			}

			if err := json.Unmarshal(raw, &envelope); err != nil {
				continue
			}

			if envelope.Error != nil {
				log.Printf("[VoiceLive] Upstream API error (session=%s): %s", sessionID, envelope.Error.Message)
				_ = writeClient(map[string]interface{}{
					"type":    "error",
					"message": formatVoiceLiveError(fmt.Errorf("%s", envelope.Error.Message), isAdmin),
				})
				continue
			}

			if envelope.SetupComplete != nil {
				setupCompleted.Store(true)
				_ = writeClient(map[string]interface{}{
					"type":       "ready",
					"model":      cfg.Model,
					"voice_name": cfg.VoiceName,
					"session_id": sessionID,
				})
			}

			if envelope.ToolCallCancellation != nil {
				callsMu.Lock()
				for _, cid := range envelope.ToolCallCancellation.IDs {
					if fn, ok := inflightCalls[cid]; ok {
						fn()
						delete(inflightCalls, cid)
					}
				}
				callsMu.Unlock()
			}

			if envelope.ToolCall != nil && len(envelope.ToolCall.FunctionCalls) > 0 {
				usedToolThisTurn = true
				for _, fc := range envelope.ToolCall.FunctionCalls {
					callID := fc.ID
					callName := fc.Name
					reqStr := ""
					if fc.Args != nil {
						if v, ok := fc.Args["request"]; ok {
							reqStr = fmt.Sprint(v)
						}
					}
					if strings.TrimSpace(reqStr) == "" {
						reqStr = strings.TrimSpace(inputBuf.String())
					}
					if strings.TrimSpace(reqStr) == "" {
						b, _ := json.Marshal(fc.Args)
						reqStr = string(b)
					}

					bgMu.Lock()
					alreadyRunning := bgState.running
					runningPrompt := bgState.prompt
					runningStep := bgState.lastStep
					bgMu.Unlock()

					if alreadyRunning && callName == "ask_orvio_system" {
						_ = writeGemini(map[string]interface{}{
							"toolResponse": map[string]interface{}{
								"functionResponses": []map[string]interface{}{
									{
										"id":   callID,
										"name": callName,
										"response": map[string]interface{}{
											"status":       "in_progress",
											"current_step": nonEmptyVoiceStep(runningStep),
											"message":      fmt.Sprintf("العملية السابقة (%s) لا تزال قيد التنفيذ الفعلي الآن في النظام (الخطوة الحالية: %s). أبلغ المستخدم بذلك باختصار وطمئنه أن النتيجة ستُعرض تلقائياً فور انتهائها خلال لحظات.", runningPrompt, nonEmptyVoiceStep(runningStep)),
										},
									},
								},
							},
						})
						continue
					}

					bgCtx, bgCancel := context.WithTimeout(sessionCtx, voiceToolMaxDuration)
					callsMu.Lock()
					inflightCalls[callID] = bgCancel
					callsMu.Unlock()

					if callName == "ask_orvio_system" {
						bgMu.Lock()
						bgState = voiceBgState{
							running:   true,
							prompt:    reqStr,
							lastStep:  "جاري مراجعة النظام وتنفيذ الطلب...",
							startedAt: time.Now(),
						}
						bgMu.Unlock()
					}

					go func(id, name, prompt string) {
						defer bgCancel()

						clearInflight := func() {
							callsMu.Lock()
							delete(inflightCalls, id)
							callsMu.Unlock()
						}
						clearBgRunning := func() {
							if name == "ask_orvio_system" {
								bgMu.Lock()
								bgState.running = false
								bgMu.Unlock()
							}
						}

						if name != "ask_orvio_system" {
							clearInflight()
							_ = writeGemini(map[string]interface{}{
								"toolResponse": map[string]interface{}{
									"functionResponses": []map[string]interface{}{
										{
											"id":   id,
											"name": name,
											"response": map[string]interface{}{
												"error": "unknown tool " + name,
											},
										},
									},
								},
							})
							return
						}

						_ = writeClient(map[string]interface{}{
							"type":  "tool_status",
							"title": "جاري مراجعة النظام وتنفيذ الطلب...",
							"tool":  name,
						})
						if s.hub != nil {
							s.hub.Broadcast("chat_started", map[string]interface{}{
								"session_id": sessionID,
							})
						}

						onThought := func(step agent.ThoughtStep) {
							bgMu.Lock()
							bgState.lastStep = step.Title
							bgMu.Unlock()
							_ = writeClient(map[string]interface{}{
								"type":  "tool_status",
								"title": step.Title,
								"tool":  step.Tool,
								"index": step.Index,
							})
							if s.hub != nil {
								s.hub.Broadcast("thought_step", map[string]interface{}{
									"session_id": sessionID,
									"step":       step,
								})
							}
						}

						doneCh := make(chan voiceToolResult, 1)
						go func() {
							reply, steps, procErr := runVoiceAgentWithRetry(bgCtx, func(runCtx context.Context) (string, []agent.ThoughtStep, error) {
								return s.agent.ProcessMessageContext(runCtx, sessionID, prompt, onThought)
							}, func(attempt int, err error) {
								log.Printf("[VoiceLive] Retrying agent tool (session=%s, attempt=%d) after error: %v", sessionID, attempt, err)
								onThought(agent.ThoughtStep{
									Title: "حدث تأخر مؤقت، جاري إعادة المحاولة تلقائياً الآن...",
									Tool:  name,
								})
							})
							doneCh <- voiceToolResult{reply: reply, steps: steps, err: procErr}
						}()

						emitCompletion := func(res voiceToolResult, wasBg bool) {
							defer clearBgRunning()
							_ = writeClient(map[string]interface{}{
								"type":  "tool_status",
								"title": "",
								"tool":  "",
							})

							if sessionCtx.Err() != nil {
								if s.hub != nil {
									s.hub.Broadcast("chat_stopped", map[string]interface{}{"session_id": sessionID})
								}
								return
							}

							if errors.Is(res.err, context.Canceled) && bgCtx.Err() == context.Canceled {
								if s.hub != nil {
									s.hub.Broadcast("chat_stopped", map[string]interface{}{"session_id": sessionID})
								}
								return
							}

							if res.err != nil {
								if s.hub != nil {
									if errors.Is(res.err, context.DeadlineExceeded) {
										s.hub.Broadcast("chat_stopped", map[string]interface{}{"session_id": sessionID})
									} else {
										s.hub.Broadcast("chat_completed", map[string]interface{}{
											"session_id": sessionID,
											"status":     "error",
											"error":      res.err.Error(),
										})
									}
								}
								if !wasBg {
									_ = writeGemini(map[string]interface{}{
										"toolResponse": map[string]interface{}{
											"functionResponses": []map[string]interface{}{
												{
													"id":   id,
													"name": name,
													"response": map[string]interface{}{
														"status":  "failed",
														"message": buildVoiceBgCompletionPrompt(prompt, "", res.err),
													},
												},
											},
										},
									})
								} else {
									suppressNextCasualFlush.Store(true)
									_ = writeGemini(map[string]interface{}{
										"clientContent": map[string]interface{}{
											"turns": []map[string]interface{}{
												{
													"role":  "user",
													"parts": []map[string]string{{"text": buildVoiceBgCompletionPrompt(prompt, "", res.err)}},
												},
											},
											"turnComplete": true,
										},
									})
								}
								return
							}

							if s.hub != nil {
								s.hub.Broadcast("chat_completed", map[string]interface{}{
									"session_id":    sessionID,
									"status":        "success",
									"reply":         res.reply,
									"thought_steps": res.steps,
								})
							}
							_ = writeClient(map[string]interface{}{
								"type":       "chat_synced",
								"session_id": sessionID,
							})
							s.maybeGenerateSessionTitle(sessionID, prompt, res.reply)

							if !wasBg {
								_ = writeGemini(map[string]interface{}{
									"toolResponse": map[string]interface{}{
										"functionResponses": []map[string]interface{}{
											{
												"id":   id,
												"name": name,
												"response": map[string]interface{}{
													"result": cleanReplyForVoiceSpeech(res.reply),
												},
											},
										},
									},
								})
							} else {
								suppressNextCasualFlush.Store(true)
								_ = writeGemini(map[string]interface{}{
									"clientContent": map[string]interface{}{
										"turns": []map[string]interface{}{
											{
												"role":  "user",
												"parts": []map[string]string{{"text": buildVoiceBgCompletionPrompt(prompt, res.reply, nil)}},
											},
										},
										"turnComplete": true,
									},
								})
							}
						}

						fastTimer := time.NewTimer(voiceToolFastAckTimeout)
						defer fastTimer.Stop()

						select {
						case res := <-doneCh:
							clearInflight()
							emitCompletion(res, false)
						case <-sessionCtx.Done():
							clearInflight()
							clearBgRunning()
							return
						case <-fastTimer.C:
							clearInflight()
							bgMu.Lock()
							curStep := nonEmptyVoiceStep(bgState.lastStep)
							bgMu.Unlock()

							_ = writeGemini(map[string]interface{}{
								"toolResponse": map[string]interface{}{
									"functionResponses": []map[string]interface{}{
										{
											"id":   id,
											"name": name,
											"response": map[string]interface{}{
												"status":       "in_progress",
												"current_step": curStep,
												"message":      "ما زال النظام ينفذ الفحص فعلياً الآن في الخلفية (الخطوة الحالية: " + curStep + "). أخبر المستخدم بجملة قصيرة واحدة فقط أنه جارٍ فعلياً استكمال البحث وستصله النتيجة تلقائياً فور جاهزيتها خلال ثوانٍ، ولا تقل إن هناك عطلاً فنياً.",
											},
										},
									},
								},
							})

							select {
							case res := <-doneCh:
								emitCompletion(res, true)
							case <-sessionCtx.Done():
								clearBgRunning()
							}
						}
					}(callID, callName, reqStr)
				}
			}

			if sc := envelope.ServerContent; sc != nil {
				if sc.Interrupted {
					_ = writeClient(map[string]interface{}{
						"type": "interrupted",
					})
				}

				if sc.InputTranscription != nil && sc.InputTranscription.Text != "" {
					inputBuf.WriteString(sc.InputTranscription.Text)
					_ = writeClient(map[string]interface{}{
						"type": "transcript",
						"role": "user",
						"text": sc.InputTranscription.Text,
						"full": strings.TrimSpace(inputBuf.String()),
					})
				}

				if sc.OutputTranscription != nil && sc.OutputTranscription.Text != "" {
					outputBuf.WriteString(sc.OutputTranscription.Text)
					_ = writeClient(map[string]interface{}{
						"type": "transcript",
						"role": "assistant",
						"text": sc.OutputTranscription.Text,
						"full": strings.TrimSpace(outputBuf.String()),
					})
				}

				if sc.ModelTurn != nil {
					for _, part := range sc.ModelTurn.Parts {
						if part.InlineData != nil && strings.HasPrefix(part.InlineData.MimeType, "audio/pcm") && part.InlineData.Data != "" {
							_ = writeClient(map[string]interface{}{
								"type":      "audio",
								"mime_type": part.InlineData.MimeType,
								"data":      part.InlineData.Data,
							})
						}
					}
				}

				if sc.TurnComplete {
					flushCasualTurnToStore()
					_ = writeClient(map[string]interface{}{
						"type": "turn_complete",
					})
				}
			}
		}
	}()

	closedErr := <-errCh
	hadInflight := hasInflightTool()
	cancelSession()
	if closedErr.source == "gemini" && closedErr.err != nil {
		log.Printf("[VoiceLive] Session %s upstream closed (setupComplete=%v, inflightTool=%v): %v", sessionID, setupCompleted.Load(), hadInflight, closedErr.err)
		_ = writeClient(map[string]interface{}{
			"type":    "error",
			"message": formatVoiceLiveSessionError(closedErr.err, isAdmin, setupCompleted.Load(), hadInflight),
		})
		time.Sleep(80 * time.Millisecond)
	} else if closedErr.err != nil && !websocket.IsCloseError(closedErr.err, websocket.CloseNormalClosure, websocket.CloseGoingAway) {
		log.Printf("[VoiceLive] Session %s client closed: %v", sessionID, closedErr.err)
	}
}
