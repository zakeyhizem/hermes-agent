package server

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"hermes-agent/internal/agent"
	"hermes-agent/internal/channels"
	"hermes-agent/internal/database"
	"hermes-agent/internal/debt"
	"hermes-agent/internal/memory"
	"hermes-agent/internal/scheduler"
)

type sessionEntry struct {
	UserID    int64
	ExpiresAt time.Time
}

type loginAttemptInfo struct {
	Count       int
	WindowStart time.Time
}

type Server struct {
	store     *memory.LocalStore
	dbMgr     *database.Manager
	agent     *agent.Agent
	analyzer  *agent.SchemaAnalyzer
	waMgr     *channels.WhatsAppManager
	tgMgr     *channels.TelegramManager
	scheduler *scheduler.CronManager
	debtMgr   *debt.Manager
	hub       *Hub
	webFS     fs.FS
	mux       *http.ServeMux

	sessions      map[string]sessionEntry
	sessionMu     sync.RWMutex
	loginAttempts map[string]loginAttemptInfo
	loginMu       sync.Mutex
}

func NewServer(
	store *memory.LocalStore,
	dbMgr *database.Manager,
	ag *agent.Agent,
	waMgr *channels.WhatsAppManager,
	tgMgr *channels.TelegramManager,
	sched *scheduler.CronManager,
	hub *Hub,
	webFS fs.FS,
) *Server {
	s := &Server{
		store:         store,
		dbMgr:         dbMgr,
		agent:         ag,
		waMgr:         waMgr,
		tgMgr:         tgMgr,
		scheduler:     sched,
		hub:           hub,
		webFS:         webFS,
		mux:           http.NewServeMux(),
		sessions:      make(map[string]sessionEntry),
		loginAttempts: make(map[string]loginAttemptInfo),
	}
	s.analyzer = agent.NewSchemaAnalyzer(ag, dbMgr, store, s.hub.Broadcast)

	s.registerRoutes()
	return s
}

func (s *Server) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "SAMEORIGIN")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		s.mux.ServeHTTP(w, r)
	})
}

func (s *Server) registerRoutes() {
	// WebSocket (authenticated)
	s.mux.HandleFunc("/ws", s.handleWS)

	// API Status
	s.mux.HandleFunc("/api/status", s.handleStatus)

	// Database Config & Actions
	s.mux.HandleFunc("/api/config/db", s.handleDBConfig)
	s.mux.HandleFunc("/api/config/db/test", s.handleDBTest)
	s.mux.HandleFunc("/api/config/db/toggle_ro", s.handleDBToggleRO)
	s.mux.HandleFunc("/api/db/analyze", s.handleDBAnalyze)
	s.mux.HandleFunc("/api/db/analyze/status", s.handleDBAnalyzeStatus)

	// AI Config & Actions
	s.mux.HandleFunc("/api/config/ai", s.handleAIConfig)
	s.mux.HandleFunc("/api/config/ai/test", s.handleAITest)
	s.mux.HandleFunc("/api/config/decision/test", s.handleDecisionTest)

	// Channels
	s.mux.HandleFunc("/api/channels/whatsapp/qr", s.handleWhatsAppQR)
	s.mux.HandleFunc("/api/channels/whatsapp/reconnect", s.handleWhatsAppReconnect)
	s.mux.HandleFunc("/api/channels/whatsapp/logout", s.handleWhatsAppLogout)
	s.mux.HandleFunc("/api/channels/telegram", s.handleTelegramConfig)

	// Whitelist
	s.mux.HandleFunc("/api/whitelist", s.handleWhitelist)
	s.mux.HandleFunc("/api/whitelist/add", s.handleWhitelistAdd)
	s.mux.HandleFunc("/api/whitelist/delete", s.handleWhitelistDelete)

	// Self-Learning Insights (التعلم الذاتي)
	s.mux.HandleFunc("/api/learning/insights", s.handleLearningInsights)
	s.mux.HandleFunc("/api/learning/insights/add", s.handleLearningInsightAdd)
	s.mux.HandleFunc("/api/learning/insights/update", s.handleLearningInsightUpdate)
	s.mux.HandleFunc("/api/learning/insights/delete", s.handleLearningInsightDelete)
	s.mux.HandleFunc("/api/learning/insights/clear", s.handleLearningInsightClear)

	// Schema Memory
	s.mux.HandleFunc("/api/memory/schema", s.handleSchemaMemory)
	s.mux.HandleFunc("/api/memory/schema/update", s.handleSchemaMemoryUpdate)
	s.mux.HandleFunc("/api/memory/schema/delete", s.handleSchemaMemoryDelete)
	s.mux.HandleFunc("/api/memory/schema/clear", s.handleSchemaMemoryClear)

	// Scheduled Tasks
	s.mux.HandleFunc("/api/scheduler/tasks", s.handleSchedulerTasks)
	s.mux.HandleFunc("/api/scheduler/tasks/add", s.handleSchedulerTaskAdd)
	s.mux.HandleFunc("/api/scheduler/tasks/toggle", s.handleSchedulerTaskToggle)
	s.mux.HandleFunc("/api/scheduler/tasks/delete", s.handleSchedulerTaskDelete)
	s.mux.HandleFunc("/api/scheduler/tasks/run", s.handleSchedulerTaskRun)

	// Debt Collection & Follow-Up Campaigns
	s.registerDebtRoutes()

	// Real-Time Voice Live API (Gemini Live)
	s.registerVoiceRoutes()

	// Chat
	s.mux.HandleFunc("/api/chat/history", s.handleChatHistory)
	s.mux.HandleFunc("/api/chat/sessions", s.handleChatSessions)
	s.mux.HandleFunc("/api/chat/session/update", s.handleChatSessionUpdate)
	s.mux.HandleFunc("/api/chat/session/delete", s.handleChatSessionDelete)
	s.mux.HandleFunc("/api/chat/message", s.handleChatMessage)
	s.mux.HandleFunc("/api/chat/stop", s.handleChatStop)
	s.mux.HandleFunc("/api/chat/rollback", s.handleChatRollback)
	s.mux.HandleFunc("/api/chat/clear", s.handleChatClear)
	s.mux.HandleFunc("/api/chat/suggested-prompts", s.handleSuggestedPrompts)

	// Auth & Users
	s.mux.HandleFunc("/api/auth/login", s.handleLogin)
	s.mux.HandleFunc("/api/auth/me", s.handleMe)
	s.mux.HandleFunc("/api/auth/logout", s.handleLogout)
	s.mux.HandleFunc("/api/users", s.handleUsers)
	s.mux.HandleFunc("/api/users/add", s.handleUserAdd)
	s.mux.HandleFunc("/api/users/update", s.handleUserUpdate)
	s.mux.HandleFunc("/api/users/delete", s.handleUserDelete)
	s.mux.HandleFunc("/api/profile/update", s.handleProfileUpdate)

	// File Exports Download
	s.mux.HandleFunc("/api/exports/download/", s.handleExportDownload)

	// Web Static Files (Dashboard)
	if s.webFS != nil {
		fileServer := http.FileServer(http.FS(s.webFS))
		s.mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
			w.Header().Set("Pragma", "no-cache")
			w.Header().Set("Expires", "0")
			fileServer.ServeHTTP(w, r)
		})
	}
}

// ---------------- Helper Methods ----------------

func jsonResponse(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

func jsonError(w http.ResponseWriter, status int, msg string) {
	jsonResponse(w, status, map[string]string{"error": msg})
}

func (s *Server) requireUser(w http.ResponseWriter, r *http.Request) *memory.User {
	u := s.authenticateRequest(r)
	if u == nil {
		jsonError(w, http.StatusUnauthorized, "يرجى تسجيل الدخول أولاً")
		return nil
	}
	return u
}

func (s *Server) requireAdmin(w http.ResponseWriter, r *http.Request) *memory.User {
	u := s.requireUser(w, r)
	if u == nil {
		return nil
	}
	if u.ID != 1 && u.Role != "admin" {
		jsonError(w, http.StatusForbidden, "هذا الإجراء متاح لمدير النظام فقط في وضع العرض التجريبي (Demo Mode)")
		return nil
	}
	return u
}

func (s *Server) handleWS(w http.ResponseWriter, r *http.Request) {
	if s.authenticateRequest(r) == nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	s.hub.HandleWebSocket(w, r)
}

// ---------------- Route Handlers ----------------

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		jsonError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	authed := s.authenticateRequest(r) != nil
	waStatus, _ := s.waMgr.GetStatus()
	waPhoneFull, waPhoneLocal := s.waMgr.GetConnectedPhone()
	tgRunning := s.tgMgr.IsRunning()
	dbConnected := s.dbMgr.IsConnected()
	dbCfg := s.dbMgr.GetConfig()
	aiCfg := s.agent.GetConfig()
	voiceCfg := s.GetVoiceLiveConfig()
	voiceKey := s.ResolveVoiceAPIKey(voiceCfg)

	dbInfo := map[string]interface{}{
		"connected": dbConnected,
		"type":      dbCfg.Type,
		"read_only": dbCfg.ReadOnly,
	}
	waInfo := map[string]interface{}{
		"status": waStatus,
	}
	if authed {
		dbInfo["database"] = dbCfg.Database
		dbInfo["host"] = dbCfg.Host
		waInfo["phone"] = waPhoneFull
		waInfo["phone_local"] = waPhoneLocal
	}

	resp := map[string]interface{}{
		"database": dbInfo,
		"whatsapp": waInfo,
		"telegram": map[string]interface{}{
			"running": tgRunning,
		},
		"ai": map[string]interface{}{
			"provider":       aiCfg.Provider,
			"model":          aiCfg.Model,
			"has_key":        aiCfg.APIKey != "" || aiCfg.IsLocalEndpoint(),
			"has_gemini_key": aiCfg.ResolveGeminiAPIKey() != "",
			"company_name":   aiCfg.CompanyName,
			"assistant_name": aiCfg.AssistantName,
			"assistant_role": aiCfg.AssistantRole,
		},
		"voice": map[string]interface{}{
			"enabled":             voiceCfg.Enabled && voiceKey != "",
			"has_key":             voiceKey != "",
			"use_main_api_key":    voiceCfg.UseMainAPIKey,
			"model":               voiceCfg.Model,
			"voice_name":          voiceCfg.VoiceName,
			"whatsapp_reply_mode": voiceCfg.WhatsAppReplyMode,
		},
		"decision": map[string]interface{}{
			"enabled": aiCfg.DecisionEnabled && aiCfg.ResolveGeminiAPIKey() != "",
			"model":   aiCfg.DecisionModel,
		},
		"embedding": map[string]interface{}{
			"enabled":    aiCfg.EmbeddingEnabled && aiCfg.ResolveGeminiAPIKey() != "",
			"model":      aiCfg.EmbeddingModel,
			"dimensions": aiCfg.EmbeddingDimensions,
		},
	}
	jsonResponse(w, http.StatusOK, resp)
}

func (s *Server) handleDBConfig(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		if u := s.requireUser(w, r); u == nil {
			return
		}
		cfg := s.dbMgr.GetConfig()
		cfg.Password = "" // Do not leak password
		jsonResponse(w, http.StatusOK, cfg)

	case http.MethodPost:
		if u := s.requireAdmin(w, r); u == nil {
			return
		}
		var cfg database.DBConfig
		if err := json.NewDecoder(r.Body).Decode(&cfg); err != nil {
			jsonError(w, http.StatusBadRequest, "Invalid request body")
			return
		}

		if err := s.dbMgr.Connect(cfg); err != nil {
			jsonError(w, http.StatusBadRequest, formatDBError(err, cfg))
			return
		}

		// Save DB config to local store
		b, _ := json.Marshal(cfg)
		_ = s.store.SetSetting("db_config", string(b))

		// Check database fingerprint and existing schema items
		newFP := cfg.Fingerprint()
		oldFP, _ := s.store.GetSetting("explored_db_fingerprint")
		existingItems, _ := s.store.GetAllSchemaItems()

		isNewDB := (oldFP == "" || !strings.EqualFold(oldFP, newFP))
		alreadyExplored := (!isNewDB && len(existingItems) > 0)

		s.hub.Broadcast("db_status", map[string]interface{}{
			"connected": true,
			"type":      cfg.Type,
			"read_only": cfg.ReadOnly,
		})

		if isNewDB {
			// Clear schema memory and suggestions cache for the new DB
			_ = s.store.ClearAllSchemaMemory()
			_ = s.store.SetSetting("suggested_prompts_cache", "")
			_ = s.store.SetSetting("explored_db_fingerprint", newFP)

			// Autonomously start analyzing database schema immediately
			go func() {
				time.Sleep(300 * time.Millisecond)
				_ = s.analyzer.StartAnalysis(true)
			}()

			jsonResponse(w, http.StatusOK, map[string]interface{}{
				"message":          "تم الاتصال بالقاعدة الجديدة وحفظ الإعدادات بنجاح! بدأ الاستكشاف والتحليل التلقائي للجداول الآن.",
				"is_new_db":        true,
				"already_explored": false,
				"analyzing":        true,
			})
			return
		}

		if alreadyExplored {
			jsonResponse(w, http.StatusOK, map[string]interface{}{
				"message":          fmt.Sprintf("تم الاتصال وحفظ الإعدادات بنجاح. هذه القاعدة مستكشفة ومحفوظة مسبقاً في الذاكرة (%d جدولاً).", len(existingItems)),
				"is_new_db":        false,
				"already_explored": true,
				"tables_count":     len(existingItems),
				"analyzing":        false,
			})
			return
		}

		// Same DB but empty schema items -> explore
		_ = s.store.SetSetting("suggested_prompts_cache", "")
		go func() {
			time.Sleep(300 * time.Millisecond)
			_ = s.analyzer.StartAnalysis(false)
		}()

		jsonResponse(w, http.StatusOK, map[string]interface{}{
			"message":          "تم الاتصال وحفظ الإعدادات بنجاح! جاري استكشاف وتحليل جداول القاعدة.",
			"is_new_db":        false,
			"already_explored": false,
			"analyzing":        true,
		})
	default:
		jsonError(w, http.StatusMethodNotAllowed, "Method not allowed")
	}
}

func (s *Server) handleDBTest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	if u := s.requireAdmin(w, r); u == nil {
		return
	}

	var cfg database.DBConfig
	if err := json.NewDecoder(r.Body).Decode(&cfg); err != nil {
		jsonError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	if err := s.dbMgr.TestConnection(cfg); err != nil {
		jsonError(w, http.StatusBadRequest, formatDBError(err, cfg))
		return
	}

	jsonResponse(w, http.StatusOK, map[string]string{"message": "الاتصال بقاعدة البيانات ناجح!"})
}

func formatDBError(err error, cfg database.DBConfig) string {
	if err == nil {
		return ""
	}
	raw := strings.ToLower(err.Error())

	// 1. Timeout / Unreachable host
	if strings.Contains(raw, "i/o timeout") || strings.Contains(raw, "timeout") || strings.Contains(raw, "deadline exceeded") {
		return fmt.Sprintf("فشل الاتصال: تعذر الوصول إلى الخادم '%s:%d' (انتهت مهلة الانتظار Timeout). يرجى التأكد من كتابة عنوان المضيف (IP) ورقم المنفذ بشكل صحيح، والتأكد من تشغيل خادم القاعدة وسماح الجدار الناري (Firewall) بالاتصال.", cfg.Host, cfg.Port)
	}

	// 2. Connection Refused
	if strings.Contains(raw, "connection refused") || strings.Contains(raw, "connectex: no connection could be made") || strings.Contains(raw, "actively refused") {
		return fmt.Sprintf("فشل الاتصال: تم رفض الاتصال على المنفذ %d للمضيف '%s'. تأكد من أن خدمة %s قيد التشغيل بالفعل وتستمع على هذا المنفذ.", cfg.Port, cfg.Host, cfg.Type)
	}

	// 3. Invalid credentials / Login failed
	if strings.Contains(raw, "login failed") || strings.Contains(raw, "access denied") || strings.Contains(raw, "authentication failed") || strings.Contains(raw, "password authentication failed") || strings.Contains(raw, "18456") || strings.Contains(raw, "1045") || strings.Contains(raw, "ora-01017") {
		return fmt.Sprintf("فشل الاتصال: بيانات تسجيل الدخول غير صحيحة. اسم المستخدم '%s' أو كلمة المرور غير مقبولة من خادم القاعدة.", cfg.User)
	}

	// 4. Database not found / Unknown database
	if strings.Contains(raw, "cannot open database") || strings.Contains(raw, "database does not exist") || strings.Contains(raw, "unknown database") || strings.Contains(raw, "4060") || strings.Contains(raw, "1049") || strings.Contains(raw, "3d000") || strings.Contains(raw, "ora-12514") {
		return fmt.Sprintf("فشل الاتصال: اسم قاعدة البيانات '%s' غير موجود على هذا الخادم. يرجى التأكد من كتابة اسم القاعدة بدقة.", cfg.Database)
	}

	// 5. Host not found / DNS error
	if strings.Contains(raw, "no such host") || strings.Contains(raw, "getaddrinfo") {
		return fmt.Sprintf("فشل الاتصال: تعذر العثور على عنوان المضيف '%s'. يرجى التأكد من كتابة عنوان IP أو اسم الخادم بشكل سليم.", cfg.Host)
	}

	// 6. SSL / TLS Certificate issues
	if strings.Contains(raw, "certificate") || strings.Contains(raw, "x509") || strings.Contains(raw, "tls") || strings.Contains(raw, "handshake") {
		return "فشل الاتصال: مشكلة في شهادة الأمان (SSL/TLS). يرجى التحقق من إعدادات التشفير في الخادم."
	}

	// Fallback
	return fmt.Sprintf("فشل الاتصال بقاعدة البيانات: %v", err)
}

func (s *Server) handleDBToggleRO(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	if u := s.requireAdmin(w, r); u == nil {
		return
	}

	var payload struct {
		ReadOnly bool `json:"read_only"`
	}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		jsonError(w, http.StatusBadRequest, "Invalid request")
		return
	}

	s.dbMgr.SetReadOnly(payload.ReadOnly)
	cfg := s.dbMgr.GetConfig()
	b, _ := json.Marshal(cfg)
	_ = s.store.SetSetting("db_config", string(b))

	jsonResponse(w, http.StatusOK, map[string]interface{}{
		"read_only": payload.ReadOnly,
		"message":   "تم تعديل وضع الصلاحيات بنجاح",
	})
}

func (s *Server) handleDBAnalyze(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	if u := s.requireAdmin(w, r); u == nil {
		return
	}
	var req struct {
		Force bool `json:"force"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)

	if err := s.analyzer.StartAnalysis(req.Force); err != nil {
		jsonError(w, http.StatusBadRequest, err.Error())
		return
	}
	jsonResponse(w, http.StatusOK, map[string]string{"message": "تم بدء تحليل واستكشاف جداول القاعدة في الخلفية بنجاح"})
}

func (s *Server) handleDBAnalyzeStatus(w http.ResponseWriter, r *http.Request) {
	if u := s.requireUser(w, r); u == nil {
		return
	}
	jsonResponse(w, http.StatusOK, s.analyzer.GetStatus())
}

func (s *Server) handleAIConfig(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		if u := s.requireUser(w, r); u == nil {
			return
		}
		cfg := s.agent.GetConfig()
		cfg.APIKey = maskSecret(cfg.APIKey)
		cfg.GeminiAPIKey = maskSecret(cfg.GeminiAPIKey)
		jsonResponse(w, http.StatusOK, cfg)

	case http.MethodPost:
		if u := s.requireAdmin(w, r); u == nil {
			return
		}
		var cfg agent.AIConfig
		if err := json.NewDecoder(r.Body).Decode(&cfg); err != nil {
			jsonError(w, http.StatusBadRequest, "Invalid request body")
			return
		}

		prev := s.agent.GetConfig()
		// If user didn't enter a new key, keep the existing one
		cfg.APIKey = strings.TrimSpace(cfg.APIKey)
		if strings.Contains(cfg.APIKey, "...") || cfg.APIKey == "*****" {
			cfg.APIKey = strings.TrimSpace(prev.APIKey)
		}
		cfg.GeminiAPIKey = strings.TrimSpace(cfg.GeminiAPIKey)
		if strings.Contains(cfg.GeminiAPIKey, "...") || cfg.GeminiAPIKey == "*****" {
			cfg.GeminiAPIKey = strings.TrimSpace(prev.GeminiAPIKey)
		}
		// Auto-preserve previous Google key when switching chat away from Gemini unless a dedicated key is already present
		if strings.EqualFold(prev.Provider, "gemini") && !strings.EqualFold(cfg.Provider, "gemini") && cfg.GeminiAPIKey == "" && strings.TrimSpace(prev.APIKey) != "" {
			cfg.GeminiAPIKey = strings.TrimSpace(prev.APIKey)
		}

		s.agent.SetConfig(cfg)
		b, _ := json.Marshal(cfg)
		_ = s.store.SetSetting("ai_config", string(b))

		jsonResponse(w, http.StatusOK, map[string]string{"message": "تم حفظ إعدادات الذكاء الاصطناعي بنجاح"})
	default:
		jsonError(w, http.StatusMethodNotAllowed, "Method not allowed")
	}
}

func (s *Server) handleAITest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	if u := s.requireAdmin(w, r); u == nil {
		return
	}

	var cfg agent.AIConfig
	if err := json.NewDecoder(r.Body).Decode(&cfg); err != nil {
		jsonError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	prev := s.agent.GetConfig()
	cfg.APIKey = strings.TrimSpace(cfg.APIKey)
	if strings.Contains(cfg.APIKey, "...") || cfg.APIKey == "*****" {
		cfg.APIKey = strings.TrimSpace(prev.APIKey)
	}
	cfg.GeminiAPIKey = strings.TrimSpace(cfg.GeminiAPIKey)
	if strings.Contains(cfg.GeminiAPIKey, "...") || cfg.GeminiAPIKey == "*****" {
		cfg.GeminiAPIKey = strings.TrimSpace(prev.GeminiAPIKey)
	}

	if err := s.agent.TestConfig(cfg); err != nil {
		jsonError(w, http.StatusBadRequest, fmt.Sprintf("فشل الاتصال بمزود الذكاء الاصطناعي: %v", err))
		return
	}

	jsonResponse(w, http.StatusOK, map[string]string{"message": "الاتصال بموديل الذكاء الاصطناعي ناجح!"})
}

func (s *Server) handleDecisionTest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	if u := s.requireAdmin(w, r); u == nil {
		return
	}

	var cfg agent.AIConfig
	if err := json.NewDecoder(r.Body).Decode(&cfg); err != nil {
		jsonError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	prev := s.agent.GetConfig()
	cfg.APIKey = strings.TrimSpace(cfg.APIKey)
	if strings.Contains(cfg.APIKey, "...") || cfg.APIKey == "*****" {
		cfg.APIKey = strings.TrimSpace(prev.APIKey)
	}
	cfg.GeminiAPIKey = strings.TrimSpace(cfg.GeminiAPIKey)
	if strings.Contains(cfg.GeminiAPIKey, "...") || cfg.GeminiAPIKey == "*****" {
		cfg.GeminiAPIKey = strings.TrimSpace(prev.GeminiAPIKey)
	}

	msg, err := s.agent.TestDecisionConfig(cfg)
	if err != nil {
		jsonError(w, http.StatusBadRequest, err.Error())
		return
	}
	jsonResponse(w, http.StatusOK, map[string]string{"message": msg})
}

func (s *Server) handleWhatsAppQR(w http.ResponseWriter, r *http.Request) {
	if u := s.requireUser(w, r); u == nil {
		return
	}
	status, qrURL := s.waMgr.GetStatus()
	waPhoneFull, waPhoneLocal := s.waMgr.GetConnectedPhone()
	jsonResponse(w, http.StatusOK, map[string]interface{}{
		"status":      status,
		"qr":          qrURL,
		"phone":       waPhoneFull,
		"phone_local": waPhoneLocal,
	})
}

func (s *Server) handleWhatsAppReconnect(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	if u := s.requireAdmin(w, r); u == nil {
		return
	}
	go func() {
		_ = s.waMgr.Start()
	}()
	jsonResponse(w, http.StatusOK, map[string]string{"message": "جاري إعادة بدء اتصال واتساب..."})
}

func (s *Server) handleWhatsAppLogout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	if u := s.requireAdmin(w, r); u == nil {
		return
	}
	if err := s.waMgr.Logout(); err != nil {
		jsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	_ = s.waMgr.ResetStore()
	jsonResponse(w, http.StatusOK, map[string]string{"message": "تم تسجيل الخروج بنجاح"})
}

func (s *Server) handleTelegramConfig(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		if u := s.requireUser(w, r); u == nil {
			return
		}
		token, _ := s.store.GetSetting("telegram_token")
		masked := ""
		if len(token) > 8 {
			masked = token[:5] + "..." + token[len(token)-4:]
		}
		jsonResponse(w, http.StatusOK, map[string]interface{}{
			"running": s.tgMgr.IsRunning(),
			"token":   masked,
		})

	case http.MethodPost:
		if u := s.requireAdmin(w, r); u == nil {
			return
		}
		var req struct {
			Token  string `json:"token"`
			Action string `json:"action"` // "start" or "stop"
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			jsonError(w, http.StatusBadRequest, "Invalid request body")
			return
		}

		if req.Action == "stop" {
			s.tgMgr.Stop()
			jsonResponse(w, http.StatusOK, map[string]string{"message": "تم إيقاف بوت التليجرام"})
			return
		}

		token := req.Token
		if strings.Contains(token, "...") {
			token, _ = s.store.GetSetting("telegram_token")
		}

		if token == "" {
			jsonError(w, http.StatusBadRequest, "Token is required")
			return
		}

		if err := s.tgMgr.Start(token); err != nil {
			jsonError(w, http.StatusBadRequest, fmt.Sprintf("فشل تشغيل بوت التليجرام: %v", err))
			return
		}

		_ = s.store.SetSetting("telegram_token", token)
		jsonResponse(w, http.StatusOK, map[string]string{"message": "تم تشغيل بوت التليجرام بنجاح"})
	default:
		jsonError(w, http.StatusMethodNotAllowed, "Method not allowed")
	}
}

func (s *Server) handleWhitelist(w http.ResponseWriter, r *http.Request) {
	if u := s.requireUser(w, r); u == nil {
		return
	}
	entries, err := s.store.GetAllWhitelistEntries()
	if err != nil {
		jsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	jsonResponse(w, http.StatusOK, entries)
}

func (s *Server) handleWhitelistAdd(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	if u := s.requireAdmin(w, r); u == nil {
		return
	}

	var entry memory.WhitelistEntry
	if err := json.NewDecoder(r.Body).Decode(&entry); err != nil {
		jsonError(w, http.StatusBadRequest, "Invalid body")
		return
	}

	if entry.Identifier == "" {
		jsonError(w, http.StatusBadRequest, "Identifier is required")
		return
	}
	if entry.Channel == "" {
		entry.Channel = "all"
	}

	if err := s.store.AddWhitelistEntry(&entry); err != nil {
		jsonError(w, http.StatusInternalServerError, err.Error())
		return
	}

	jsonResponse(w, http.StatusOK, entry)
}

func (s *Server) handleWhitelistDelete(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	if u := s.requireAdmin(w, r); u == nil {
		return
	}

	var req struct {
		ID int64 `json:"id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonError(w, http.StatusBadRequest, "Invalid request")
		return
	}

	if err := s.store.DeleteWhitelistEntry(req.ID); err != nil {
		jsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	jsonResponse(w, http.StatusOK, map[string]string{"message": "تم حذف المعرف من القائمة البيضاء"})
}

func (s *Server) handleSchemaMemory(w http.ResponseWriter, r *http.Request) {
	if u := s.requireUser(w, r); u == nil {
		return
	}
	items, err := s.store.GetAllSchemaItems()
	if err != nil {
		jsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	jsonResponse(w, http.StatusOK, items)
}

func (s *Server) handleSchemaMemoryUpdate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	if u := s.requireAdmin(w, r); u == nil {
		return
	}

	var req struct {
		ID      int64  `json:"id"`
		Summary string `json:"summary"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonError(w, http.StatusBadRequest, "Invalid request")
		return
	}

	if err := s.store.UpdateSchemaSummary(req.ID, req.Summary); err != nil {
		jsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	jsonResponse(w, http.StatusOK, map[string]string{"message": "تم تحديث الوصف بنجاح"})
}

func (s *Server) handleSchemaMemoryDelete(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	if u := s.requireAdmin(w, r); u == nil {
		return
	}

	var req struct {
		ID int64 `json:"id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonError(w, http.StatusBadRequest, "Invalid request")
		return
	}

	if err := s.store.DeleteSchemaItem(req.ID); err != nil {
		jsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	jsonResponse(w, http.StatusOK, map[string]string{"message": "تم حذف الجدول من الذاكرة"})
}

func (s *Server) handleSchemaMemoryClear(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	if u := s.requireAdmin(w, r); u == nil {
		return
	}

	if err := s.store.ClearAllSchemaMemory(); err != nil {
		jsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	jsonResponse(w, http.StatusOK, map[string]string{"message": "تم مسح جميع الجداول من الذاكرة بنجاح"})
}

func (s *Server) handleSchedulerTasks(w http.ResponseWriter, r *http.Request) {
	if u := s.requireUser(w, r); u == nil {
		return
	}
	tasks, err := s.store.GetAllScheduledTasks()
	if err != nil {
		jsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	jsonResponse(w, http.StatusOK, tasks)
}

func (s *Server) handleSchedulerTaskAdd(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	if u := s.requireAdmin(w, r); u == nil {
		return
	}

	var task memory.ScheduledTask
	if err := json.NewDecoder(r.Body).Decode(&task); err != nil {
		jsonError(w, http.StatusBadRequest, "Invalid body")
		return
	}

	task.Enabled = true
	if err := s.store.AddScheduledTask(&task); err != nil {
		jsonError(w, http.StatusInternalServerError, err.Error())
		return
	}

	_ = s.scheduler.ScheduleTask(task)
	jsonResponse(w, http.StatusOK, task)
}

func (s *Server) handleSchedulerTaskToggle(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	if u := s.requireAdmin(w, r); u == nil {
		return
	}

	var req struct {
		ID      int64 `json:"id"`
		Enabled bool  `json:"enabled"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonError(w, http.StatusBadRequest, "Invalid request")
		return
	}

	if err := s.store.ToggleScheduledTask(req.ID, req.Enabled); err != nil {
		jsonError(w, http.StatusInternalServerError, err.Error())
		return
	}

	if !req.Enabled {
		s.scheduler.RemoveTask(req.ID)
	} else {
		tasks, _ := s.store.GetAllScheduledTasks()
		for _, t := range tasks {
			if t.ID == req.ID {
				_ = s.scheduler.ScheduleTask(t)
				break
			}
		}
	}

	jsonResponse(w, http.StatusOK, map[string]string{"message": "تم تحديث حالة المهمة"})
}

func (s *Server) handleSchedulerTaskDelete(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	if u := s.requireAdmin(w, r); u == nil {
		return
	}

	var req struct {
		ID int64 `json:"id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonError(w, http.StatusBadRequest, "Invalid request")
		return
	}

	s.scheduler.RemoveTask(req.ID)
	if err := s.store.DeleteScheduledTask(req.ID); err != nil {
		jsonError(w, http.StatusInternalServerError, err.Error())
		return
	}

	jsonResponse(w, http.StatusOK, map[string]string{"message": "تم حذف المهمة المجدولة"})
}

func (s *Server) handleSchedulerTaskRun(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	if u := s.requireAdmin(w, r); u == nil {
		return
	}

	var req struct {
		ID int64 `json:"id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonError(w, http.StatusBadRequest, "Invalid request")
		return
	}

	tasks, _ := s.store.GetAllScheduledTasks()
	for _, t := range tasks {
		if t.ID == req.ID {
			go s.scheduler.ExecuteTask(t)
			jsonResponse(w, http.StatusOK, map[string]string{"message": "جاري تنفيذ المهمة الآن..."})
			return
		}
	}

	jsonError(w, http.StatusNotFound, "المهمة غير موجودة")
}

func (s *Server) handleChatHistory(w http.ResponseWriter, r *http.Request) {
	user := s.authenticateRequest(r)
	if user == nil {
		jsonResponse(w, http.StatusOK, map[string]any{
			"cards":  generateFallbackCards(nil),
			"cached": false,
		})
		return
	}

	limit := 50
	if l := r.URL.Query().Get("limit"); l != "" {
		if n, err := strconv.Atoi(l); err == nil && n > 0 {
			limit = n
		}
	}

	sessionID := r.URL.Query().Get("session_id")
	if sessionID == "" {
		if user.Role == "admin" {
			sessionID = "web_dashboard"
		} else {
			sessionID = fmt.Sprintf("web:u%d:main", user.ID)
		}
	}

	// BOLA/IDOR Security: Non-admin users cannot access other users' chats, WhatsApp, or Telegram
	if user.Role != "admin" {
		userPrefix := fmt.Sprintf("web:u%d:", user.ID)
		userExact := fmt.Sprintf("web:u%d", user.ID)
		if !strings.HasPrefix(sessionID, userPrefix) && sessionID != userExact {
			jsonError(w, http.StatusForbidden, "غير مصرح لك بالاطلاع على محادثات مستخدم آخر أو قنوات الإدارة")
			return
		}
	}

	msgs, err := s.store.GetChatHistory(sessionID, limit)
	if err != nil {
		jsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	jsonResponse(w, http.StatusOK, msgs)
}

func (s *Server) handleChatMessage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	user := s.authenticateRequest(r)
	if user == nil {
		jsonError(w, http.StatusUnauthorized, "يرجى تسجيل الدخول للمتابعة")
		return
	}

	var req struct {
		SessionID string `json:"session_id"`
		Message   string `json:"message"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	if strings.TrimSpace(req.Message) == "" {
		jsonError(w, http.StatusBadRequest, "Message cannot be empty")
		return
	}

	if req.SessionID == "" {
		if user.Role == "admin" {
			req.SessionID = "web_dashboard"
		} else {
			req.SessionID = fmt.Sprintf("web:u%d:main", user.ID)
		}
	}

	// BOLA/IDOR Security: Ensure regular user cannot send messages into other sessions
	if user.Role != "admin" {
		userPrefix := fmt.Sprintf("web:u%d:", user.ID)
		userExact := fmt.Sprintf("web:u%d", user.ID)
		if !strings.HasPrefix(req.SessionID, userPrefix) && req.SessionID != userExact {
			req.SessionID = fmt.Sprintf("web:u%d:%s", user.ID, strings.TrimPrefix(req.SessionID, "session_"))
		}
	}

	// Broadcast chat_started to websocket so all clients and tabs know this session is working
	s.hub.Broadcast("chat_started", map[string]interface{}{
		"session_id": req.SessionID,
	})

	// Stream thoughts to websocket
	onThought := func(step agent.ThoughtStep) {
		s.hub.Broadcast("thought_step", map[string]interface{}{
			"session_id": req.SessionID,
			"step":       step,
		})
	}

	reply, steps, err := s.agent.ProcessMessageContext(r.Context(), req.SessionID, req.Message, onThought)
	if err != nil {
		if errors.Is(err, context.Canceled) || r.Context().Err() != nil {
			log.Printf("[Chat] Session %s reasoning stopped/cancelled by user.", req.SessionID)
			s.hub.Broadcast("chat_stopped", map[string]interface{}{
				"session_id": req.SessionID,
			})
			return
		}
		log.Printf("ProcessMessage error: %v", err)
		s.hub.Broadcast("chat_completed", map[string]interface{}{
			"session_id": req.SessionID,
			"status":     "error",
			"error":      err.Error(),
		})
		jsonError(w, http.StatusInternalServerError, fmt.Sprintf("خطأ أثناء معالجة الطلب: %v", err))
		return
	}

	// Broadcast chat_completed on success
	s.hub.Broadcast("chat_completed", map[string]interface{}{
		"session_id":    req.SessionID,
		"status":        "success",
		"reply":         reply,
		"thought_steps": steps,
	})

	// Generate concise Arabic conversation title asynchronously on first substantive exchange
	s.maybeGenerateSessionTitle(req.SessionID, req.Message, reply)

	resp := map[string]interface{}{
		"reply":         reply,
		"thought_steps": steps,
	}
	jsonResponse(w, http.StatusOK, resp)
}

func (s *Server) maybeGenerateSessionTitle(sessionID, userMsg, assistantReply string) {
	if s.store == nil || s.agent == nil {
		return
	}
	sid := strings.TrimSpace(sessionID)
	if sid == "" || strings.HasPrefix(sid, "debt_customer:") {
		return
	}
	if len([]rune(strings.TrimSpace(userMsg))) < 3 {
		return
	}
	if s.store.HasCustomSessionTitle(sid) {
		return
	}

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		title, err := s.agent.GenerateSessionTitle(ctx, userMsg, assistantReply)
		if err != nil || strings.TrimSpace(title) == "" {
			return
		}
		if s.store.HasCustomSessionTitle(sid) {
			return
		}
		if err := s.store.UpdateSessionMetadata(sid, &title, nil, nil); err == nil && s.hub != nil {
			s.hub.Broadcast("session_title_updated", map[string]interface{}{
				"session_id": sid,
				"title":      title,
			})
		}
	}()
}

func (s *Server) handleChatStop(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	user := s.authenticateRequest(r)
	if user == nil {
		jsonError(w, http.StatusUnauthorized, "يرجى تسجيل الدخول للمتابعة")
		return
	}

	var req struct {
		SessionID string `json:"session_id"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	if req.SessionID != "" {
		s.agent.CancelSession(req.SessionID)
		s.hub.Broadcast("chat_stopped", map[string]interface{}{
			"session_id": req.SessionID,
		})
	}

	jsonResponse(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleChatRollback(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	user := s.authenticateRequest(r)
	if user == nil {
		jsonError(w, http.StatusUnauthorized, "يرجى تسجيل الدخول للمتابعة")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 1048576)
	var req struct {
		SessionID string `json:"session_id"`
		MessageID int64  `json:"message_id"`
	}
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil || req.SessionID == "" || req.MessageID <= 0 {
		jsonError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	// Immediately cancel any in-flight agent reasoning for this session
	s.agent.CancelSession(req.SessionID)
	s.hub.Broadcast("chat_stopped", map[string]interface{}{
		"session_id": req.SessionID,
	})

	if user.Role != "admin" {
		userPrefix := fmt.Sprintf("web:u%d:", user.ID)
		userExact := fmt.Sprintf("web:u%d", user.ID)
		if !strings.HasPrefix(req.SessionID, userPrefix) && req.SessionID != userExact {
			jsonError(w, http.StatusForbidden, "غير مصرح لك بتعديل هذه المحادثة")
			return
		}
	}

	if err := s.store.RollbackChatFromMessage(req.SessionID, req.MessageID); err != nil {
		log.Printf("[ChatRollback] DB Error: %v", err)
		jsonError(w, http.StatusInternalServerError, "فشل التراجع عن الرسائل")
		return
	}

	jsonResponse(w, http.StatusOK, map[string]string{"status": "ok", "message": "تم التراجع بنجاح"})
}

func (s *Server) handleChatClear(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	user := s.authenticateRequest(r)
	if user == nil {
		jsonError(w, http.StatusUnauthorized, "يرجى تسجيل الدخول للمتابعة")
		return
	}

	var req struct {
		SessionID string `json:"session_id"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	if req.SessionID == "" {
		if user.Role == "admin" {
			req.SessionID = "web_dashboard"
		} else {
			req.SessionID = fmt.Sprintf("web:u%d:main", user.ID)
		}
	}

	if user.Role != "admin" {
		userPrefix := fmt.Sprintf("web:u%d:", user.ID)
		userExact := fmt.Sprintf("web:u%d", user.ID)
		if !strings.HasPrefix(req.SessionID, userPrefix) && req.SessionID != userExact {
			jsonError(w, http.StatusForbidden, "غير مصرح لك بمسح هذه المحادثة")
			return
		}
	}

	if err := s.store.ClearChatHistory(req.SessionID); err != nil {
		jsonError(w, http.StatusInternalServerError, err.Error())
		return
	}

	jsonResponse(w, http.StatusOK, map[string]string{"message": "تم مسح المحادثة بنجاح"})
}

func (s *Server) handleChatSessions(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		jsonError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	user := s.authenticateRequest(r)
	if user == nil {
		jsonError(w, http.StatusUnauthorized, "يرجى تسجيل الدخول للمتابعة")
		return
	}

	limit := 30
	if l := r.URL.Query().Get("limit"); l != "" {
		if n, err := strconv.Atoi(l); err == nil && n > 0 {
			limit = n
		}
	}

	// Scoped session list: Admin sees all, regular user sees only their own!
	sessions, err := s.store.GetRecentChatSessionsForUser(user, limit)
	if err != nil {
		jsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if sessions == nil {
		sessions = []memory.ChatSession{}
	}
	jsonResponse(w, http.StatusOK, sessions)
}

func (s *Server) handleChatSessionUpdate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	user := s.authenticateRequest(r)
	if user == nil {
		jsonError(w, http.StatusUnauthorized, "يرجى تسجيل الدخول للمتابعة")
		return
	}

	var req struct {
		SessionID  string  `json:"session_id"`
		Title      *string `json:"title,omitempty"`
		IsPinned   *bool   `json:"is_pinned,omitempty"`
		IsArchived *bool   `json:"is_archived,omitempty"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.SessionID) == "" {
		jsonError(w, http.StatusBadRequest, "session_id مطلوب")
		return
	}

	if user.Role != "admin" {
		userPrefix := fmt.Sprintf("web:u%d:", user.ID)
		userExact := fmt.Sprintf("web:u%d", user.ID)
		if !strings.HasPrefix(req.SessionID, userPrefix) && req.SessionID != userExact {
			jsonError(w, http.StatusForbidden, "غير مصرح لك بتعديل هذه المحادثة")
			return
		}
	}

	if err := s.store.UpdateSessionMetadata(req.SessionID, req.Title, req.IsPinned, req.IsArchived); err != nil {
		jsonError(w, http.StatusInternalServerError, err.Error())
		return
	}

	jsonResponse(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleChatSessionDelete(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	user := s.authenticateRequest(r)
	if user == nil {
		jsonError(w, http.StatusUnauthorized, "يرجى تسجيل الدخول للمتابعة")
		return
	}

	var req struct {
		SessionID string `json:"session_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.SessionID == "" {
		jsonError(w, http.StatusBadRequest, "SessionID is required")
		return
	}

	if user.Role != "admin" {
		userPrefix := fmt.Sprintf("web:u%d:", user.ID)
		userExact := fmt.Sprintf("web:u%d", user.ID)
		if !strings.HasPrefix(req.SessionID, userPrefix) && req.SessionID != userExact {
			jsonError(w, http.StatusForbidden, "غير مصرح لك بحذف هذه المحادثة")
			return
		}
	}

	if err := s.store.ClearChatHistory(req.SessionID); err != nil {
		jsonError(w, http.StatusInternalServerError, err.Error())
		return
	}

	jsonResponse(w, http.StatusOK, map[string]string{"message": "تم حذف المحادثة"})
}

// ---------------- Auth & User Management Handlers ----------------

func (s *Server) authenticateRequest(r *http.Request) *memory.User {
	token := ""
	if authHeader := r.Header.Get("Authorization"); strings.HasPrefix(authHeader, "Bearer ") {
		token = strings.TrimPrefix(authHeader, "Bearer ")
	} else if cookie, err := r.Cookie("hermes_token"); err == nil {
		token = cookie.Value
	}

	if token == "" {
		return nil
	}

	s.sessionMu.RLock()
	sess, ok := s.sessions[token]
	s.sessionMu.RUnlock()
	if !ok {
		return nil
	}
	if time.Now().After(sess.ExpiresAt) {
		s.sessionMu.Lock()
		delete(s.sessions, token)
		s.sessionMu.Unlock()
		return nil
	}

	u, err := s.store.GetUserByID(sess.UserID)
	if err != nil {
		return nil
	}
	return u
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	clientIP := r.RemoteAddr
	if idx := strings.LastIndex(clientIP, ":"); idx > 0 {
		clientIP = clientIP[:idx]
	}

	s.loginMu.Lock()
	info := s.loginAttempts[clientIP]
	if time.Since(info.WindowStart) > 5*time.Minute {
		info = loginAttemptInfo{Count: 0, WindowStart: time.Now()}
	}
	if info.Count >= 15 {
		s.loginMu.Unlock()
		jsonError(w, http.StatusTooManyRequests, "تم تجاوز الحد المسموح لمحاولات تسجيل الدخول. يرجى المحاولة بعد عدة دقائق.")
		return
	}
	s.loginMu.Unlock()

	var req struct {
		Identifier string `json:"identifier"`
		Password   string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonError(w, http.StatusBadRequest, "بيانات الطلب غير صالحة")
		return
	}

	u, err := s.store.AuthenticateUser(req.Identifier, req.Password)
	if err != nil {
		s.loginMu.Lock()
		cur := s.loginAttempts[clientIP]
		if time.Since(cur.WindowStart) > 5*time.Minute {
			cur = loginAttemptInfo{Count: 1, WindowStart: time.Now()}
		} else {
			cur.Count++
		}
		s.loginAttempts[clientIP] = cur
		s.loginMu.Unlock()
		jsonError(w, http.StatusUnauthorized, err.Error())
		return
	}

	s.loginMu.Lock()
	delete(s.loginAttempts, clientIP)
	s.loginMu.Unlock()

	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		jsonError(w, http.StatusInternalServerError, "فشل إنشاء جلسة آمنة")
		return
	}
	token := hex.EncodeToString(b)

	s.sessionMu.Lock()
	s.sessions[token] = sessionEntry{
		UserID:    u.ID,
		ExpiresAt: time.Now().Add(7 * 24 * time.Hour),
	}
	s.sessionMu.Unlock()

	http.SetCookie(w, &http.Cookie{
		Name:     "hermes_token",
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		MaxAge:   30 * 24 * 3600,
		SameSite: http.SameSiteLaxMode,
	})

	jsonResponse(w, http.StatusOK, map[string]interface{}{
		"status": "ok",
		"token":  token,
		"user":   u,
	})
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		jsonError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	u := s.authenticateRequest(r)
	if u == nil {
		jsonResponse(w, http.StatusOK, map[string]interface{}{
			"authenticated": false,
		})
		return
	}

	jsonResponse(w, http.StatusOK, map[string]interface{}{
		"authenticated": true,
		"user":          u,
	})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	token := ""
	if authHeader := r.Header.Get("Authorization"); strings.HasPrefix(authHeader, "Bearer ") {
		token = strings.TrimPrefix(authHeader, "Bearer ")
	} else if cookie, err := r.Cookie("hermes_token"); err == nil {
		token = cookie.Value
	}

	if token != "" {
		s.sessionMu.Lock()
		delete(s.sessions, token)
		s.sessionMu.Unlock()
	}

	http.SetCookie(w, &http.Cookie{
		Name:     "hermes_token",
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		MaxAge:   -1,
	})

	jsonResponse(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleUsers(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		jsonError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	currentUser := s.authenticateRequest(r)
	if currentUser == nil {
		jsonError(w, http.StatusUnauthorized, "يرجى تسجيل الدخول أولاً")
		return
	}

	users, err := s.store.GetUsers(currentUser.ID)
	if err != nil {
		jsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if users == nil {
		users = []memory.User{}
	}

	jsonResponse(w, http.StatusOK, users)
}

func (s *Server) handleUserAdd(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	currentUser := s.authenticateRequest(r)
	if currentUser == nil || currentUser.ID != 1 {
		jsonError(w, http.StatusForbidden, "غير مصرح لك بإضافة مستخدمين")
		return
	}

	var req struct {
		Username string `json:"username"`
		Name     string `json:"name"`
		Email    string `json:"email"`
		Phone    string `json:"phone"`
		Password string `json:"password"`
		Role     string `json:"role"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonError(w, http.StatusBadRequest, "بيانات غير صالحة")
		return
	}

	newUser := &memory.User{
		Username: req.Username,
		Name:     req.Name,
		Email:    req.Email,
		Phone:    req.Phone,
		Role:     req.Role,
	}

	if err := s.store.CreateUser(newUser, req.Password); err != nil {
		jsonError(w, http.StatusBadRequest, err.Error())
		return
	}

	jsonResponse(w, http.StatusOK, map[string]interface{}{
		"status": "ok",
		"user":   newUser,
	})
}

func (s *Server) handleUserUpdate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	currentUser := s.authenticateRequest(r)
	if currentUser == nil || currentUser.ID != 1 {
		jsonError(w, http.StatusForbidden, "غير مصرح لك بتعديل بيانات المستخدمين")
		return
	}

	var req struct {
		ID       int64  `json:"id"`
		Username string `json:"username"`
		Name     string `json:"name"`
		Email    string `json:"email"`
		Phone    string `json:"phone"`
		Password string `json:"password"`
		Role     string `json:"role"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.ID == 0 {
		jsonError(w, http.StatusBadRequest, "بيانات غير صالحة")
		return
	}

	targetUser, err := s.store.GetUserByID(req.ID)
	if err != nil {
		jsonError(w, http.StatusNotFound, "المستخدم غير موجود")
		return
	}

	targetUser.Username = req.Username
	targetUser.Name = req.Name
	targetUser.Email = req.Email
	targetUser.Phone = req.Phone
	if req.Role != "" {
		targetUser.Role = req.Role
	}

	if err := s.store.UpdateUser(targetUser, req.Password); err != nil {
		jsonError(w, http.StatusBadRequest, err.Error())
		return
	}

	jsonResponse(w, http.StatusOK, map[string]interface{}{
		"status": "ok",
		"user":   targetUser,
	})
}

func (s *Server) handleUserDelete(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	currentUser := s.authenticateRequest(r)
	if currentUser == nil || currentUser.ID != 1 {
		jsonError(w, http.StatusForbidden, "غير مصرح لك بحذف المستخدمين - هذه الصلاحية خاصة بالمدير العام فقط")
		return
	}

	var req struct {
		ID int64 `json:"id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.ID == 0 {
		jsonError(w, http.StatusBadRequest, "معرف المستخدم مطلوب")
		return
	}

	if req.ID == 1 {
		jsonError(w, http.StatusBadRequest, "لا يمكن حذف حساب المدير العام الرئيسي")
		return
	}

	if err := s.store.DeleteUser(req.ID); err != nil {
		jsonError(w, http.StatusBadRequest, err.Error())
		return
	}

	jsonResponse(w, http.StatusOK, map[string]string{"status": "ok", "message": "تم حذف المستخدم بنجاح"})
}

func (s *Server) handleProfileUpdate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	currentUser := s.authenticateRequest(r)
	if currentUser == nil {
		jsonError(w, http.StatusUnauthorized, "يرجى تسجيل الدخول أولاً")
		return
	}

	// Regular users cannot update profile in demo mode (only Admin can)
	if currentUser.ID != 1 && currentUser.Role != "admin" {
		jsonError(w, http.StatusForbidden, "تعديل البيانات الشخصية معطل في النسخة التجريبية (Demo Mode). التعديل متاح للمدير فقط.")
		return
	}

	var req struct {
		Username        string `json:"username"`
		Name            string `json:"name"`
		Email           string `json:"email"`
		Phone           string `json:"phone"`
		NewPassword     string `json:"new_password"`
		CurrentPassword string `json:"current_password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonError(w, http.StatusBadRequest, "بيانات غير صالحة")
		return
	}

	// Verify current password if changing password
	if req.NewPassword != "" {
		if req.CurrentPassword == "" {
			jsonError(w, http.StatusBadRequest, "يرجى إدخال كلمة المرور الحالية لتأكيد التغيير")
			return
		}
		if _, err := s.store.AuthenticateUser(currentUser.Username, req.CurrentPassword); err != nil {
			jsonError(w, http.StatusBadRequest, "كلمة المرور الحالية غير صحيحة")
			return
		}
	}

	if req.Username != "" {
		currentUser.Username = req.Username
	}
	if req.Name != "" {
		currentUser.Name = req.Name
	}
	currentUser.Email = req.Email
	currentUser.Phone = req.Phone

	if err := s.store.UpdateUser(currentUser, req.NewPassword); err != nil {
		jsonError(w, http.StatusBadRequest, err.Error())
		return
	}

	jsonResponse(w, http.StatusOK, map[string]interface{}{
		"status": "ok",
		"user":   currentUser,
	})
}


func (s *Server) handleExportDownload(w http.ResponseWriter, r *http.Request) {
	if u := s.requireUser(w, r); u == nil {
		return
	}
	prefix := "/api/exports/download/"
	if !strings.HasPrefix(r.URL.Path, prefix) {
		http.NotFound(w, r)
		return
	}
	rawName := strings.TrimPrefix(r.URL.Path, prefix)
	rawName, _ = url.PathUnescape(rawName)
	cleanName := filepath.Base(rawName)
	if cleanName == "" || cleanName == "." || cleanName == "/" || strings.Contains(cleanName, "..") || strings.ContainsAny(cleanName, "/\\") {
		http.Error(w, "اسم ملف غير صالح", http.StatusBadRequest)
		return
	}

	filePath := filepath.Join(".", "exports", cleanName)
	if _, err := os.Stat(filePath); os.IsNotExist(err) {
		http.Error(w, "الملف غير موجود أو انتهت صلاحيته", http.StatusNotFound)
		return
	}

	ext := strings.ToLower(filepath.Ext(cleanName))
	switch ext {
	case ".pdf":
		w.Header().Set("Content-Type", "application/pdf")
	case ".xlsx":
		w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	case ".csv":
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	default:
		w.Header().Set("Content-Type", "application/octet-stream")
	}

	w.Header().Set("X-Frame-Options", "SAMEORIGIN")
	if r.URL.Query().Get("inline") == "true" || r.URL.Query().Get("preview") == "true" {
		w.Header().Set("Content-Disposition", fmt.Sprintf("inline; filename=\"%s\"", cleanName))
	} else {
		w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s\"", cleanName))
	}
	http.ServeFile(w, r, filePath)
}

func (s *Server) handleLearningInsights(w http.ResponseWriter, r *http.Request) {
	if u := s.requireUser(w, r); u == nil {
		return
	}
	search := r.URL.Query().Get("search")
	insights, err := s.store.GetLearnedInsights(search)
	if err != nil {
		jsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if insights == nil {
		insights = []memory.LearnedInsight{}
	}
	jsonResponse(w, http.StatusOK, insights)
}

func (s *Server) handleLearningInsightAdd(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	if u := s.requireAdmin(w, r); u == nil {
		return
	}
	var item memory.LearnedInsight
	if err := json.NewDecoder(r.Body).Decode(&item); err != nil {
		jsonError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	if item.Title == "" || item.Insight == "" {
		jsonError(w, http.StatusBadRequest, "العنوان وتفاصيل المعرفة حقول مطلوبة")
		return
	}
	if item.Source == "" {
		item.Source = "manual"
	}
	if item.Category == "" {
		item.Category = "accounting"
	}
	if err := s.store.AddLearnedInsight(&item); err != nil {
		jsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	jsonResponse(w, http.StatusOK, item)
}

func (s *Server) handleLearningInsightUpdate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	if u := s.requireAdmin(w, r); u == nil {
		return
	}
	var item memory.LearnedInsight
	if err := json.NewDecoder(r.Body).Decode(&item); err != nil {
		jsonError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	if item.ID <= 0 || item.Title == "" || item.Insight == "" {
		jsonError(w, http.StatusBadRequest, "معرف المعرفة والعنوان والتفاصيل مطلوبة")
		return
	}
	if err := s.store.UpdateLearnedInsight(&item); err != nil {
		jsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	jsonResponse(w, http.StatusOK, item)
}

func (s *Server) handleLearningInsightDelete(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	if u := s.requireAdmin(w, r); u == nil {
		return
	}
	var req struct {
		ID int64 `json:"id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	if err := s.store.DeleteLearnedInsight(req.ID); err != nil {
		jsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	jsonResponse(w, http.StatusOK, map[string]string{"message": "تم حذف المعرفة بنجاح"})
}

func (s *Server) handleLearningInsightClear(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	if u := s.requireAdmin(w, r); u == nil {
		return
	}
	if err := s.store.ClearLearnedInsights(); err != nil {
		jsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	jsonResponse(w, http.StatusOK, map[string]string{"message": "تم مسح جميع المعارف بنجاح"})
}

func (s *Server) handleSuggestedPrompts(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		jsonError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	user := s.authenticateRequest(r)
	if user == nil {
		jsonError(w, http.StatusUnauthorized, "يرجى تسجيل الدخول للمتابعة")
		return
	}

	refresh := r.URL.Query().Get("refresh") == "true"

	// 1. If not forcing refresh, check cache first (and invalidate if it has technical table names or long titles)
	if !refresh {
		if cached, err := s.store.GetSetting("suggested_prompts_cache"); err == nil && cached != "" {
			var cards []agent.SuggestedCard
			if err := json.Unmarshal([]byte(cached), &cards); err == nil && len(cards) >= 4 {
				hasTableOrLong := false
				for _, c := range cards {
					pLower := strings.ToLower(c.Prompt)
					tLower := strings.ToLower(c.Title)
					if strings.Contains(pLower, "جدول") || strings.Contains(pLower, "tbl") || strings.Contains(tLower, "tbl") || len([]rune(c.Title)) > 30 {
						hasTableOrLong = true
						break
					}
				}
				if !hasTableOrLong {
					jsonResponse(w, http.StatusOK, map[string]any{
						"cards":  cards,
						"cached": true,
					})
					return
				}
			}
		}
	}

	// 2. Build Schema Summary and Insights
	var schemaSummary strings.Builder
	var tableNames []string
	tableSet := make(map[string]bool)

	// Collect from Store Schema Items first
	if items, err := s.store.GetAllSchemaItems(); err == nil && len(items) > 0 {
		schemaSummary.WriteString("ملخص الجداول المستكشفة في الذاكرة المؤسسية:\n")
		for _, item := range items {
			tblName := strings.TrimSpace(item.TableName)
			if tblName != "" && !tableSet[tblName] {
				tableSet[tblName] = true
				tableNames = append(tableNames, tblName)
			}
			if item.Summary != "" {
				schemaSummary.WriteString(fmt.Sprintf("- جدول %s: %s\n", tblName, item.Summary))
			}
		}
	}

	// Also inspect live DB if connected
	if s.dbMgr != nil && s.dbMgr.IsConnected() {
		intro := database.NewIntrospector(s.dbMgr)
		if tbls, err := intro.ListAllTables(); err == nil && len(tbls) > 0 {
			schemaSummary.WriteString(fmt.Sprintf("\nقاعدة البيانات متصلة بنوع (%s)، وعدد الجداول الكلية (%d).\n", s.dbMgr.DBType(), len(tbls)))
			for _, t := range tbls {
				tblName := strings.TrimSpace(t)
				if tblName != "" && !tableSet[tblName] {
					tableSet[tblName] = true
					tableNames = append(tableNames, tblName)
				}
			}
		}
	}

	// Get learned insights from user/system memory
	var insights []string
	if learned, err := s.store.GetLearnedInsights(""); err == nil && len(learned) > 0 {
		for i, l := range learned {
			if i >= 8 {
				break
			}
			insights = append(insights, fmt.Sprintf("[%s] %s: %s", l.Category, l.Title, l.Insight))
		}
	}

	// 3. Try AI Generation
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()

	var cards []agent.SuggestedCard
	var err error

	if s.agent != nil && (schemaSummary.Len() > 0 || len(insights) > 0) {
		cards, err = s.agent.GenerateSuggestedPrompts(ctx, schemaSummary.String(), insights)
	}

	// 4. Fallback if AI generation failed or wasn't applicable
	if err != nil || len(cards) < 4 {
		cards = generateFallbackCards(tableNames)
	}

	// 5. Cache result
	if b, err := json.Marshal(cards); err == nil {
		_ = s.store.SetSetting("suggested_prompts_cache", string(b))
	}

	jsonResponse(w, http.StatusOK, map[string]any{
		"cards":  cards,
		"cached": false,
	})
}

func generateFallbackCards(tableNames []string) []agent.SuggestedCard {
	var cards []agent.SuggestedCard
	lowerTables := make([]string, len(tableNames))
	for i, t := range tableNames {
		lowerTables[i] = strings.ToLower(t)
	}

	hasMatch := func(keywords ...string) bool {
		for _, lt := range lowerTables {
			for _, kw := range keywords {
				if strings.Contains(lt, strings.ToLower(kw)) {
					return true
				}
			}
		}
		return false
	}

	if hasMatch("transfer", "outgoing", "incoming", "remittance", "حوال", "تحويل", "صراف") {
		cards = append(cards, agent.SuggestedCard{
			Title:    "ملخص الحوالات الصادرة",
			Prompt:   "اعرض لي ملخصاً لآخر الحوالات والتحويلات مع إجمالي المبالغ والعملات",
			Icon:     "fa-solid fa-money-bill-transfer",
			Category: "الحوالات والعمليات",
		})
	}

	if hasMatch("currenc", "عمل", "صرف") {
		cards = append(cards, agent.SuggestedCard{
			Title:    "أسعار صرف العملات",
			Prompt:   "استعرض قائمة العملات المعتمدة وأسعار الصرف الحالية المسجلة",
			Icon:     "fa-solid fa-coins",
			Category: "العملات والأسعار",
		})
	}

	if hasMatch("customer", "client", "agent", "عميل", "زبون", "وكيل") {
		cards = append(cards, agent.SuggestedCard{
			Title:    "أرصدة حسابات العملاء",
			Prompt:   "استعرض أهم حسابات العملاء وأرصدتهم الإجمالية أو أرقام التواصل",
			Icon:     "fa-solid fa-users",
			Category: "العملاء والوكلاء",
		})
	}

	if hasMatch("account", "entry", "ledger", "journal", "قيد", "حساب", "صندوق") {
		cards = append(cards, agent.SuggestedCard{
			Title:    "حركة القيود الحديثة",
			Prompt:   "حلل حركة العمليات والقيود المسجلة خلال الفترة الأخيرة مع المبالغ",
			Icon:     "fa-solid fa-scale-balanced",
			Category: "الحسابات والمالية",
		})
	}

	if hasMatch("invoice", "bill", "sale", "فاتورة", "مبيع") {
		cards = append(cards, agent.SuggestedCard{
			Title:    "ملخص المبيعات والفواتير",
			Prompt:   "اعرض لي ملخصاً لآخر الفواتير والمبيعات مع إجمالي المبالغ",
			Icon:     "fa-solid fa-file-invoice-dollar",
			Category: "المبيعات والفوترة",
		})
	}

	if hasMatch("item", "product", "material", "صنف", "منتج", "مخزون") {
		cards = append(cards, agent.SuggestedCard{
			Title:    "مراقبة حركة المخزون",
			Prompt:   "اعرض عينة من أهم الأصناف المسجلة مع كمياتها وأسعارها",
			Icon:     "fa-solid fa-boxes-stacked",
			Category: "المستودعات والمخزون",
		})
	}

	defaults := []agent.SuggestedCard{
		{
			Title:    "أرصدة الحسابات الإجمالية",
			Prompt:   "استعرض أرصدة الحسابات الرئيسية الإجمالية والنشاط الأخير",
			Icon:     "fa-solid fa-wallet",
			Category: "الحسابات والمالية",
		},
		{
			Title:    "أحدث العمليات المسجلة",
			Prompt:   "اعرض لي ملخصاً شاملاً لأحدث العمليات والقيود المسجلة في النظام",
			Icon:     "fa-solid fa-clock-rotate-left",
			Category: "النشاط العام",
		},
		{
			Title:    "مقارنة الحركات المالية",
			Prompt:   "قارن بين إجمالي العمليات وحركات اليوم والفترات السابقة",
			Icon:     "fa-solid fa-chart-line",
			Category: "التحليل المالي",
		},
		{
			Title:    "دليل العملات والأسعار",
			Prompt:   "استعرض قائمة العملات المعتمدة وأسعار الصرف الحالية المسجلة",
			Icon:     "fa-solid fa-coins",
			Category: "العملات والأسعار",
		},
	}

	for _, d := range defaults {
		if len(cards) >= 4 {
			break
		}
		duplicate := false
		for _, c := range cards {
			if c.Title == d.Title {
				duplicate = true
				break
			}
		}
		if !duplicate {
			cards = append(cards, d)
		}
	}

	return cards
}
