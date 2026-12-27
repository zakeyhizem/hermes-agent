package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"hermes-agent/internal/memory"
)

type AIConfig struct {
	Provider            string  `json:"provider"` // "openai", "gemini", "ollama", "custom", "deepseek"
	APIKey              string  `json:"api_key"`
	GeminiAPIKey        string  `json:"gemini_api_key,omitempty"`
	BaseURL             string  `json:"base_url"`
	Model               string  `json:"model"`
	ComplexModel        string  `json:"complex_model,omitempty"`
	CompanyName         string  `json:"company_name"`
	AssistantName       string  `json:"assistant_name"`
	AssistantRole       string  `json:"assistant_role"`
	Temperature         float64 `json:"temperature"`
	DecisionEnabled     bool    `json:"decision_enabled"`
	DecisionModel       string  `json:"decision_model,omitempty"`
	DecisionEndpoint    string  `json:"decision_endpoint,omitempty"`
	AutoEscalateComplex bool    `json:"auto_escalate_complex"`
	ClassifyDebtReplies bool    `json:"classify_debt_replies"`
	EmbeddingEnabled    bool    `json:"embedding_enabled"`
	EmbeddingModel      string  `json:"embedding_model,omitempty"`
	EmbeddingDimensions int     `json:"embedding_dimensions,omitempty"`
}

type ThoughtStep struct {
	Index  int    `json:"index"`
	Title  string `json:"title"`
	Tool   string `json:"tool,omitempty"`
	Input  string `json:"input,omitempty"`
	Output string `json:"output,omitempty"`
}

type SuggestedCard struct {
	Title    string `json:"title"`
	Prompt   string `json:"prompt"`
	Icon     string `json:"icon"`
	Category string `json:"category,omitempty"`
}

type Agent struct {
	mu              sync.RWMutex
	config          AIConfig
	httpClient      *http.Client
	toolCtx         *ToolContext
	activeCancels   map[string]context.CancelFunc
	activeCancelsMu sync.Mutex
}

func NewAgent(toolCtx *ToolContext) *Agent {
	return &Agent{
		toolCtx:       toolCtx,
		activeCancels: make(map[string]context.CancelFunc),
		httpClient: &http.Client{
			Transport: &http.Transport{
				Proxy: http.ProxyFromEnvironment,
				DialContext: (&net.Dialer{
					Timeout:   12 * time.Second,
					KeepAlive: 30 * time.Second,
				}).DialContext,
				TLSHandshakeTimeout:   12 * time.Second,
				ResponseHeaderTimeout: 65 * time.Second,
				ExpectContinueTimeout: 1 * time.Second,
			},
		},
		config: AIConfig{
			Provider:            "gemini",
			BaseURL:             "https://generativelanguage.googleapis.com/v1beta/openai",
			Model:               "gemini-3.5-flash-lite",
			ComplexModel:        "gemini-3.5-flash",
			AssistantName:       "Orvio AI",
			Temperature:         0.2,
			DecisionEnabled:     true,
			DecisionModel:       defaultDecisionModel,
			DecisionEndpoint:    defaultDecisionEndpoint,
			AutoEscalateComplex: true,
			ClassifyDebtReplies: true,
			EmbeddingEnabled:    false,
			EmbeddingModel:      defaultEmbeddingModel,
			EmbeddingDimensions: defaultEmbeddingDimensions,
		},
	}
}

func (a *Agent) CancelSession(sessionID string) bool {
	a.activeCancelsMu.Lock()
	defer a.activeCancelsMu.Unlock()
	if cancel, ok := a.activeCancels[sessionID]; ok {
		cancel()
		delete(a.activeCancels, sessionID)
		log.Printf("[Agent] Session %s reasoning was cancelled.", sessionID)
		return true
	}
	return false
}

func (a *Agent) SetConfig(cfg AIConfig) {
	a.mu.Lock()
	defer a.mu.Unlock()

	if cfg.BaseURL == "" {
		switch strings.ToLower(cfg.Provider) {
		case "openai":
			cfg.BaseURL = "https://api.openai.com/v1"
		case "gemini":
			cfg.BaseURL = "https://generativelanguage.googleapis.com/v1beta/openai"
		case "groq":
			cfg.BaseURL = "https://api.groq.com/openai/v1"
		case "ollama":
			cfg.BaseURL = "http://localhost:11434/v1"
		case "deepseek":
			cfg.BaseURL = "https://api.deepseek.com/v1"
		default:
			cfg.BaseURL = "https://api.openai.com/v1"
		}
	}
	// Trim trailing slash
	cfg.BaseURL = strings.TrimRight(cfg.BaseURL, "/")

	if cfg.Model == "" {
		if strings.Contains(cfg.BaseURL, "generativelanguage") {
			cfg.Model = "gemini-3.5-flash-lite"
		} else {
			cfg.Model = "gpt-4o"
		}
	}
	if strings.ToLower(cfg.Provider) == "gemini" && strings.TrimSpace(cfg.ComplexModel) == "" {
		cfg.ComplexModel = "gemini-3.5-flash"
	}
	if strings.TrimSpace(cfg.DecisionModel) == "" {
		cfg.DecisionModel = defaultDecisionModel
	}
	if strings.TrimSpace(cfg.DecisionEndpoint) == "" {
		cfg.DecisionEndpoint = defaultDecisionEndpoint
	}
	if strings.TrimSpace(cfg.EmbeddingModel) == "" {
		cfg.EmbeddingModel = defaultEmbeddingModel
	}
	if strings.TrimSpace(cfg.AssistantName) == "" {
		cfg.AssistantName = "Orvio AI"
	}
	if cfg.EmbeddingDimensions <= 0 {
		cfg.EmbeddingDimensions = defaultEmbeddingDimensions
	}

	a.config = cfg
}

// IdentityPromptBlock builds the system identity rule using configured AssistantName, AssistantRole, and CompanyName.
func (a *Agent) IdentityPromptBlock() string {
	cfg := a.GetConfig()
	name := strings.TrimSpace(cfg.AssistantName)
	if name == "" {
		name = "Orvio AI"
	}
	role := strings.TrimSpace(cfg.AssistantRole)
	company := strings.TrimSpace(cfg.CompanyName)

	intro := fmt.Sprintf("أنا %s", name)
	roleLabel := role
	if roleLabel == "" && company != "" {
		roleLabel = "موظف"
	}

	switch {
	case role != "" && company != "":
		intro = fmt.Sprintf("أنا %s، %s لدى %s", name, role, company)
	case role == "" && company != "":
		intro = fmt.Sprintf("أنا %s، موظف لدى %s", name, company)
	case role != "":
		intro = fmt.Sprintf("أنا %s، %s", name, role)
	}

	var b strings.Builder
	b.WriteString("\n=== هويتك الرسمية في النظام ===\n")
	b.WriteString(fmt.Sprintf("- الاسم: \"%s\"\n", name))
	if roleLabel != "" {
		b.WriteString(fmt.Sprintf("- المسمى الوظيفي: \"%s\"\n", roleLabel))
	}
	if company != "" {
		b.WriteString(fmt.Sprintf("- اسم الشركة / المنشأة: \"%s\"\n", company))
	}
	b.WriteString("- مهم جداً: لا تذكر اسمك أو مسماك الوظيفي أو اسم الشركة تلقائياً في التحيات العادية أو أثناء التحدث مع المدير/المستخدم الداخلي (فهو يعرفك مسبقاً). رد على السلام مباشرة وباختصار.\n")
	b.WriteString("- ممنوع منعاً باتاً وصف نفسك بعبارات مثل «المساعد الذكي» أو «مساعد ذكاء اصطناعي» أو «روبوت» أو «بوت» عند مخاطبة العملاء أو عند السؤال «من أنت؟» أو «من معي؟».\n")
	b.WriteString(fmt.Sprintf("- هذه الهوية للعملاء أو عند الطلب الصريح فقط: إذا سألك شخص صراحةً «من أنت؟» أو «من معي؟» أو «ما اسمك؟» أو «ما وظيفتك؟»، عرّف بنفسك حينها فقط بأسلوب بشري طبيعي كالتالي: \"%s\" (بدون تكرار كلمة شركة إذا كانت موجودة في اسم المنشأة).\n", intro))
	if company != "" {
		b.WriteString(fmt.Sprintf("- عند صياغة أو إرسال أي رسالة واتساب أو قالب تذكير مديونية موجه لأي عميل، يجب ذكر اسم المنشأة/الشركة \"%s\" بوضوح في الرسالة (وذكر المسمى الوظيفي عند اللزوم، دون الاكتفاء بعبارة عامة مثل \"إدارة الحسابات\" بدون اسم الشركة).\n", company))
	}
	return b.String()
}

// ResolveGeminiAPIKey returns the API key used for Google Gemini auxiliary services
// (Decision 2, Embedding 2, Gemini 4 Live, WhatsApp TTS/Media).
// When Gemini is the chat provider, it falls back to the main APIKey; when using OpenAI/DeepSeek/Ollama
// for chat, it strictly uses the dedicated GeminiAPIKey so foreign keys are never sent to Google.
func (c AIConfig) ResolveGeminiAPIKey() string {
	if gk := strings.TrimSpace(c.GeminiAPIKey); gk != "" {
		return gk
	}
	if strings.EqualFold(strings.TrimSpace(c.Provider), "gemini") || strings.Contains(strings.ToLower(c.BaseURL), "googleapis.com") {
		return strings.TrimSpace(c.APIKey)
	}
	return ""
}

// IsLocalEndpoint reports whether the configured chat provider runs locally without requiring an API key.
func (c AIConfig) IsLocalEndpoint() bool {
	if strings.EqualFold(strings.TrimSpace(c.Provider), "ollama") {
		return true
	}
	lowURL := strings.ToLower(c.BaseURL)
	return strings.Contains(lowURL, "localhost") || strings.Contains(lowURL, "127.0.0.1")
}

// GenerateSessionTitle produces a concise 3-6 word Arabic title reflecting the user's actual request.
func (a *Agent) GenerateSessionTitle(ctx context.Context, userMessage, assistantReply string) (string, error) {
	cfg := a.GetConfig()
	msg := strings.TrimSpace(userMessage)
	if (strings.TrimSpace(cfg.APIKey) == "" && !cfg.IsLocalEndpoint()) || msg == "" {
		return "", nil
	}

	replyPreview := assistantReply
	if r := []rune(strings.TrimSpace(replyPreview)); len(r) > 220 {
		replyPreview = string(r[:220])
	}

	prompt := fmt.Sprintf(
		"لخّص طلب المستخدم التالي في عنوان عربي مختصر وواضح من 3 إلى 6 كلمات فقط يعبر عن موضوع المحادثة الفعلي.\nقواعد صارمة:\n- اكتب العنوان فقط بدون أي شرح أو مقدمات أو علامات تنصيص أو ترقيم.\n- لا تستخدم كلمات إنجليزية غريبة أو اختصارات غير مفهومة مثل discrep.\n\nطلب المستخدم:\n%s\n\nملخص الرد:\n%s",
		msg, replyPreview,
	)

	reqBody := ChatCompletionRequest{
		Model: cfg.Model,
		Messages: []OpenAIMessage{
			{Role: "system", Content: "أنت مولد عناوين محادثات مختصرة باللغة العربية الفصحى الواضحة."},
			{Role: "user", Content: prompt},
		},
		Temperature: 0.1,
		MaxTokens:   48,
	}

	callCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()

	apiURL := fmt.Sprintf("%s/chat/completions", strings.TrimRight(cfg.BaseURL, "/"))
	respBytes, err := a.callAIWithRetry(callCtx, apiURL, cfg, reqBody)
	if err != nil {
		return "", err
	}

	var chatResp ChatCompletionResponse
	if err := json.Unmarshal(respBytes, &chatResp); err != nil || len(chatResp.Choices) == 0 {
		return "", err
	}

	title := cleanDSML(chatResp.Choices[0].Message.Content)
	title = strings.NewReplacer("\"", "", "'", "", "«", "", "»", "", "`", "", "*", "", "\n", " ", "\r", " ").Replace(title)
	title = strings.TrimSpace(strings.Trim(title, ".:-،؟!"))
	if title == "" {
		return "", nil
	}
	if runes := []rune(title); len(runes) > 42 {
		title = strings.TrimSpace(string(runes[:40])) + ".."
	}
	return title, nil
}

func (a *Agent) GetConfig() AIConfig {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.config
}

// OpenAI API data structures
type OpenAIMessage struct {
	Role         string                 `json:"role"`
	Content      interface{}            `json:"content"`
	ToolCalls    []OpenAIToolCall       `json:"tool_calls,omitempty"`
	ToolCallID   string                 `json:"tool_call_id,omitempty"`
	Name         string                 `json:"name,omitempty"`
	ExtraContent map[string]interface{} `json:"extra_content,omitempty"`
}

type OpenAIToolCall struct {
	ID           string                 `json:"id"`
	Type         string                 `json:"type"`
	Function     OpenAIFuncCall         `json:"function"`
	ExtraContent map[string]interface{} `json:"extra_content,omitempty"`
}

type OpenAIFuncCall struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

type ChatCompletionRequest struct {
	Model       string           `json:"model"`
	Messages    []OpenAIMessage  `json:"messages"`
	Tools       []ToolDefinition `json:"tools,omitempty"`
	ToolChoice  interface{}      `json:"tool_choice,omitempty"`
	Temperature float64          `json:"temperature"`
	MaxTokens   int              `json:"max_tokens,omitempty"`
}

type ChatCompletionResponse struct {
	ID      string `json:"id"`
	Choices []struct {
		Message struct {
			Role         string                 `json:"role"`
			Content      string                 `json:"content"`
			ToolCalls    []OpenAIToolCall       `json:"tool_calls"`
			ExtraContent map[string]interface{} `json:"extra_content,omitempty"`
		} `json:"message"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
		Type    string `json:"type"`
	} `json:"error,omitempty"`
}

// TestConfig tests the AI provider connection
func (a *Agent) TestConfig(cfg AIConfig) error {
	baseURL := cfg.BaseURL
	if baseURL == "" {
		baseURL = "https://api.openai.com/v1"
	}
	baseURL = strings.TrimRight(baseURL, "/")

	reqBody := ChatCompletionRequest{
		Model: cfg.Model,
		Messages: []OpenAIMessage{
			{Role: "user", Content: "قل مرحباً في كلمة واحدة"},
		},
		Temperature: 0.1,
	}

	b, _ := json.Marshal(reqBody)
	url := fmt.Sprintf("%s/chat/completions", baseURL)
	req, err := http.NewRequest("POST", url, bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if cfg.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+cfg.APIKey)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	resp, err := a.httpClient.Do(req.WithContext(ctx))
	if err != nil {
		return formatAIError(fmt.Errorf("connection error: %w", err))
	}
	defer resp.Body.Close()

	respBytes, readErr := io.ReadAll(resp.Body)
	if readErr != nil {
		return fmt.Errorf("failed to read response: %w", readErr)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return formatAIError(fmt.Errorf("API error (status %d): %s", resp.StatusCode, string(respBytes)))
	}

	var parsed ChatCompletionResponse
	if err := json.Unmarshal(respBytes, &parsed); err != nil {
		return fmt.Errorf("invalid json response: %w", err)
	}
	if parsed.Error != nil {
		return formatAIError(fmt.Errorf("provider error: %s", parsed.Error.Message))
	}

	return nil
}

// BuildDBDialectGuide returns concise, database-engine-specific SQL syntax and direct catalog
// inspection queries tailored to the active DB engine configured by the user.
func BuildDBDialectGuide(dbType, activeSchema string, onlineSQLServerDBs []string) string {
	switch strings.ToLower(strings.TrimSpace(dbType)) {
	case "oracle":
		ownerClause := "owner NOT IN ('SYS','SYSTEM','XDB','WMSYS','MDSYS','CTXSYS','ORDSYS','ORDDATA')"
		schemaNote := "قاعدة بيانات Oracle متصلة بنجاح."
		if strings.TrimSpace(activeSchema) != "" {
			schema := strings.TrimSpace(activeSchema)
			ownerClause = fmt.Sprintf("owner = '%s'", schema)
			schemaNote = fmt.Sprintf("قاعدة بيانات Oracle متصلة بنجاح. المخطط التشغيلي النشط هو %s (CURRENT_SCHEMA = %s؛ يمكنك الاستعلام عن الجداول مباشرة بدون بادئة المخطط).", schema, schema)
		}
		return fmt.Sprintf(`
%s
دليل أوامر Oracle المباشر عبر run_sql_query:
- البحث الحر عن الجداول: SELECT table_name FROM all_tables WHERE %s AND UPPER(table_name) LIKE '%%KEY%%' FETCH FIRST 30 ROWS ONLY
- البحث الحر عن الأعمدة في كل الجداول دفعة واحدة: SELECT table_name, column_name, data_type FROM all_tab_columns WHERE %s AND UPPER(column_name) LIKE '%%KEY%%' FETCH FIRST 50 ROWS ONLY
- استعراض الـ Views: SELECT view_name FROM all_views WHERE %s AND UPPER(view_name) LIKE '%%KEY%%' FETCH FIRST 30 ROWS ONLY
- قواعد SQL لـ Oracle: استخدم FETCH FIRST N ROWS ONLY (ممنوع LIMIT أو TOP)، واستخدم NVL()، و UPPER()، و TO_DATE('YYYY-MM-DD','YYYY-MM-DD'). تجنّب user_tables لأنها تخص حساب الاتصال.`,
			schemaNote, ownerClause, ownerClause, ownerClause)

	case "sqlserver", "mssql":
		dbNote := "قاعدة بيانات SQL Server (T-SQL) متصلة بنجاح."
		if len(onlineSQLServerDBs) > 0 {
			dbNote += fmt.Sprintf(" قواعد البيانات المتاحة: %s (استخدم [اسم_القاعدة].dbo.TableName عند الحاجة).", strings.Join(onlineSQLServerDBs, ", "))
		}
		return dbNote + `
دليل أوامر SQL Server المباشر عبر run_sql_query:
- البحث الحر عن الجداول: SELECT TOP 30 TABLE_SCHEMA, TABLE_NAME FROM INFORMATION_SCHEMA.TABLES WHERE UPPER(TABLE_NAME) LIKE '%KEY%'
- البحث الحر عن الأعمدة: SELECT TOP 50 TABLE_NAME, COLUMN_NAME, DATA_TYPE FROM INFORMATION_SCHEMA.COLUMNS WHERE UPPER(COLUMN_NAME) LIKE '%KEY%'
- قواعد T-SQL: استخدم SELECT TOP N (ممنوع LIMIT)، وضع حرف N قبل أي نص عربي مثل N'%كلمة%'، واستخدم ISNULL() و GETDATE().`

	case "postgres", "postgresql":
		return `قاعدة بيانات PostgreSQL متصلة بنجاح.
دليل أوامر PostgreSQL المباشر عبر run_sql_query:
- البحث الحر عن الجداول: SELECT table_name FROM information_schema.tables WHERE table_schema = 'public' AND table_name ILIKE '%key%' LIMIT 30
- البحث الحر عن الأعمدة: SELECT table_name, column_name, data_type FROM information_schema.columns WHERE table_schema = 'public' AND column_name ILIKE '%key%' LIMIT 50
- قواعد SQL لـ PostgreSQL: استخدم LIMIT N، و ILIKE للبحث غير الحساس لحالة الأحرف، و COALESCE() و CURRENT_DATE.`

	case "mysql", "mariadb":
		return `قاعدة بيانات MySQL / MariaDB متصلة بنجاح.
دليل أوامر MySQL المباشر عبر run_sql_query:
- البحث الحر عن الجداول: SELECT TABLE_NAME FROM INFORMATION_SCHEMA.TABLES WHERE TABLE_SCHEMA = DATABASE() AND UPPER(TABLE_NAME) LIKE '%KEY%' LIMIT 30
- البحث الحر عن الأعمدة: SELECT TABLE_NAME, COLUMN_NAME, DATA_TYPE FROM INFORMATION_SCHEMA.COLUMNS WHERE TABLE_SCHEMA = DATABASE() AND UPPER(COLUMN_NAME) LIKE '%KEY%' LIMIT 50
- قواعد MySQL: استخدم LIMIT N، و IFNULL() أو COALESCE()، و CURDATE().`

	case "sqlite", "sqlite3":
		return `قاعدة بيانات SQLite متصلة بنجاح.
دليل أوامر SQLite المباشر عبر run_sql_query:
- استعراض الجداول وتعريفاتها: SELECT name, sql FROM sqlite_master WHERE type IN ('table','view') AND name NOT LIKE 'sqlite_%'
- فحص أعمدة جدول محدد: PRAGMA table_info('table_name')
- قواعد SQLite: استخدم LIMIT N، و COALESCE()، و DATE('now').`

	default:
		return ""
	}
}

// ProcessMessage runs the reasoning loop
func (a *Agent) ProcessMessage(sessionID string, userMessage string, onThoughtStep func(step ThoughtStep)) (string, []ThoughtStep, error) {
	return a.ProcessMessageContext(context.Background(), sessionID, userMessage, onThoughtStep)
}

// ProcessMessageContext runs the reasoning loop with context cancellation support
func (a *Agent) ProcessMessageContext(ctx context.Context, sessionID string, userMessage string, onThoughtStep func(step ThoughtStep)) (string, []ThoughtStep, error) {
	if ctx == nil {
		ctx = context.Background()
	}

	sessCtx, sessCancel := context.WithCancel(ctx)
	defer sessCancel()

	a.activeCancelsMu.Lock()
	if oldCancel, ok := a.activeCancels[sessionID]; ok {
		oldCancel()
	}
	a.activeCancels[sessionID] = sessCancel
	a.activeCancelsMu.Unlock()

	defer func() {
		a.activeCancelsMu.Lock()
		if _, ok := a.activeCancels[sessionID]; ok {
			delete(a.activeCancels, sessionID)
		}
		a.activeCancelsMu.Unlock()
	}()

	a.mu.RLock()
	cfg := a.config
	a.mu.RUnlock()

	if strings.TrimSpace(cfg.APIKey) == "" && !cfg.IsLocalEndpoint() {
		return "يرجى إدخال مفتاح API في صفحة إعدادات الذكاء الاصطناعي لتفعيل قدرات الوكيل.", nil, nil
	}

	// 1. Save clean user message to database (without internal system prompt notes)
	saveContent := CleanUserMessage(userMessage)
	_ = a.toolCtx.MemoryStore.AddChatMessage(&memory.ChatMessage{
		SessionID: sessionID,
		Role:      "user",
		Content:   saveContent,
	})

	// 2. Fetch past conversation history (last 10 messages)
	history, _ := a.toolCtx.MemoryStore.GetChatHistory(sessionID, 10)

	var messages []OpenAIMessage

	// System prompt with connected DB info
	dbType := a.toolCtx.DBManager.DBType()
	isRO := a.toolCtx.DBManager.GetConfig().ReadOnly
	dbInfo := fmt.Sprintf("\nحالة الاتصال الحالية: قاعدة بيانات من نوع %s (وضع القراءة فقط: %t).", dbType, isRO)
	var onlineDBs []string
	if dbType == "sqlserver" || dbType == "mssql" {
		onlineDBs = a.toolCtx.Intro.GetOnlineUserDatabases()
	}
	if guide := BuildDBDialectGuide(dbType, a.toolCtx.DBManager.ActiveSchema(), onlineDBs); guide != "" {
		dbInfo += "\n" + guide
	}

	// Inject Schema Memory (Discovered Tables) into the System Prompt
	if a.toolCtx.MemoryStore != nil {
		schemaItems, err := a.toolCtx.MemoryStore.GetAllSchemaItems()
		if err == nil && len(schemaItems) > 0 {
			dbInfo += "\n\n=== الجداول والكيانات التشغيلية المستكشفة في النظام (Schema Memory) ===\n"
			dbInfo += "إليك قائمة بالجداول الحيوية التي تم استكشافها وتلخيصها في قاعدة البيانات والمتاحة للاستعلام المباشر:\n"
			for idx, item := range schemaItems {
				if idx >= 50 {
					break
				}
				dbInfo += fmt.Sprintf("- %s: %s\n", item.TableName, item.Summary)
			}
		}
	}

	// Inject active learned insights into the system prompt
	if a.toolCtx.MemoryStore != nil {
		insights, err := a.toolCtx.MemoryStore.GetLearnedInsights("")
		if err == nil && len(insights) > 0 {
			dbInfo += "\n\n=== قواعد ومعارف مستفادة من التعلم الذاتي (قواعد ذهبية مثبتة) ===\n"
			for idx, ins := range insights {
				dbInfo += fmt.Sprintf("%d. [%s] %s:\n   %s\n", idx+1, ins.Category, ins.Title, ins.Insight)
				if ins.SampleSQL != "" {
					dbInfo += fmt.Sprintf("   مثال الاستعلام: %s\n", ins.SampleSQL)
				}
			}
		}
	}

	messages = append(messages, OpenAIMessage{
		Role:    "system",
		Content: DefaultSystemPrompt + a.IdentityPromptBlock() + dbInfo,
	})

	for _, h := range history {
		if (h.Role == "user" || h.Role == "assistant") && strings.TrimSpace(h.Content) != "" {
			if len(messages) > 1 && messages[len(messages)-1].Role == h.Role {
				if prevStr, ok := messages[len(messages)-1].Content.(string); ok {
					messages[len(messages)-1].Content = prevStr + "\n\n" + h.Content
					continue
				}
			}
			messages = append(messages, OpenAIMessage{
				Role:    h.Role,
				Content: h.Content,
			})
		}
	}

	// Make sure the current user message is present without consecutive same-role messages
	if len(messages) == 1 || messages[len(messages)-1].Role != "user" {
		messages = append(messages, OpenAIMessage{
			Role:    "user",
			Content: userMessage,
		})
	} else if prevStr, ok := messages[len(messages)-1].Content.(string); ok && prevStr != userMessage {
		messages[len(messages)-1].Content = prevStr + "\n\n" + userMessage
	}

	tools := GetAvailableTools()
	var thoughtSteps []ThoughtStep
	stepIndex := 1

	// Phase 1 Router: Evaluate intent & complexity via Gemini Decision 2 (zero output tokens, ~150ms)
	activeModel := cfg.Model
	routeDec, routeErr := a.RouteUserMessage(sessCtx, userMessage)
	if routeErr != nil {
		log.Printf("[Decision2] RouteUserMessage fallback to %s: %v", activeModel, routeErr)
	} else if routeDec != nil {
		escalated := false
		if cfg.AutoEscalateComplex && strings.TrimSpace(cfg.ComplexModel) != "" &&
			routeDec.Intent == "complex_analysis" && routeDec.NeedsStrongModel >= 0.85 {
			activeModel = cfg.ComplexModel
			escalated = true
		}
		routeNote := "تحليل الطلب وتحديد مسار المعالجة المناسب"
		switch routeDec.Intent {
		case "complex_analysis":
			routeNote = "تحليل مالي متقدم — تفعيل المعالجة العميقة"
		case "simple_db_query":
			routeNote = "استعلام مباشر في قاعدة البيانات"
		case "debt_collection":
			routeNote = "متابعة وتحصيل مديونيات العملاء"
		case "scheduling_or_messaging":
			routeNote = "إدارة المهام المجدولة والمراسلات"
		case "casual_chat":
			routeNote = "محادثة تفاعلية سريعة"
		}
		if escalated && routeDec.Intent != "complex_analysis" {
			routeNote += " — تفعيل المعالجة المتقدمة"
		}
		step := ThoughtStep{
			Index:  stepIndex,
			Title:  routeNote,
			Tool:   "smart_router",
			Output: fmt.Sprintf("intent=%s, latency=%dms, confidence=%.0f%%", routeDec.Intent, routeDec.LatencyMs, routeDec.Confidence*100),
		}
		stepIndex++
		thoughtSteps = append(thoughtSteps, step)
		if onThoughtStep != nil {
			onThoughtStep(step)
		}
	}

	// Loop for deep multi-step autonomous reasoning & thorough verification (up to 25 turns)
	maxIterations := 25
	var finalAnswer string
	var executedSignatures []string
	var executedBusinessQueries int
	var sqlErrorCount int

	for i := 0; i < maxIterations; i++ {
		// Only suppress tools on the final turn to force text synthesis if not completed
		var currentTools []ToolDefinition = tools
		var toolChoice interface{}
		if i == maxIterations-1 {
			currentTools = nil
			toolChoice = "none"
		}

		reqBody := ChatCompletionRequest{
			Model:       activeModel,
			Messages:    messages,
			Tools:       currentTools,
			ToolChoice:  toolChoice,
			Temperature: cfg.Temperature,
			MaxTokens:   8192,
		}

		baseURL := strings.TrimRight(cfg.BaseURL, "/")
		apiURL := fmt.Sprintf("%s/chat/completions", baseURL)

		if sessCtx.Err() != nil {
			log.Printf("[Agent] Session %s reasoning aborted: %v", sessionID, sessCtx.Err())
			return "", thoughtSteps, sessCtx.Err()
		}

		callCtx, cancel := context.WithTimeout(sessCtx, 120*time.Second)
		respBytes, err := a.callAIWithRetry(callCtx, apiURL, cfg, reqBody)
		cancel()
		if err != nil {
			if sessCtx.Err() != nil {
				return "", thoughtSteps, sessCtx.Err()
			}
			return "", thoughtSteps, formatAIError(err)
		}

		var chatResp ChatCompletionResponse
		if err := json.Unmarshal(respBytes, &chatResp); err != nil {
			return "", thoughtSteps, fmt.Errorf("failed to parse AI response: %w (raw response: %s)", err, string(respBytes))
		}

		if chatResp.Error != nil {
			return "", thoughtSteps, fmt.Errorf("AI provider error: %s", chatResp.Error.Message)
		}

		if len(chatResp.Choices) == 0 {
			return "لم يصل أي رد من الموديل.", thoughtSteps, nil
		}

		choice := chatResp.Choices[0]
		if choice.FinishReason == "length" {
			log.Printf("[Agent] WARNING: Response was truncated because it reached max_tokens limit!")
		}
		assistantMsg := choice.Message

		// Check for standard OpenAI tool calls OR DeepSeek DSML tool calls in content
		toolCalls := assistantMsg.ToolCalls
		if len(toolCalls) == 0 && strings.Contains(assistantMsg.Content, "<｜DSML｜") {
			toolCalls = parseDSMLToolCalls(assistantMsg.Content)
		}

		// If no tool calls, check if this is premature hallucination without inspecting real data
		if len(toolCalls) == 0 {
			candidate := cleanDSML(assistantMsg.Content)
			if strings.TrimSpace(candidate) != "" {
				// Anti-Hallucination Guard:
				// If user asked a data/database question, but the agent hasn't executed any business SQL query
				// (or only inspected metadata/sample rows), DO NOT accept premature synthetic final answer!
				needsDB := isDataQuery(userMessage)
				if routeDec != nil {
					if routeDec.NeedsDatabase >= 0.75 {
						needsDB = true
					} else if routeDec.Intent == "casual_chat" && routeDec.NeedsDatabase < 0.25 && routeDec.Confidence >= 0.75 {
						needsDB = false
					}
				}
				if a.toolCtx.DBManager != nil && a.toolCtx.DBManager.IsConnected() && needsDB && executedBusinessQueries == 0 && i < 4 {
					messages = append(messages, OpenAIMessage{
						Role:    "assistant",
						Content: candidate,
					})
					messages = append(messages, OpenAIMessage{
						Role:    "user",
						Content: "تنبيه نظامي إلزامي: لم تقم بتشغيل أي استعلام SQL نهائي لجلب السجلات والبيانات المطلوبة عبر run_sql_query! استكشاف هيكل الجدول أو رؤية عينة الصفين لا يكفي للإجابة. يُمنع منعاً باتاً تأليف أسماء أو تواريخ أو أرقام من الخيال. قم الآن فوراً بتشغيل استعلام run_sql_query على الجدول المناسب لجلب النتائج الحقيقية المؤكدة وصياغة الإجابة بناءً عليها حصراً.",
					})
					continue
				}

				finalAnswer = candidate
				break
			}
		}

		// Tool calls received!
		// Add assistant's call to message history, preserving ExtraContent (e.g. Gemini thought_signature)
		messages = append(messages, OpenAIMessage{
			Role:         "assistant",
			Content:      assistantMsg.Content,
			ToolCalls:    toolCalls,
			ExtraContent: assistantMsg.ExtraContent,
		})

		// Execute each requested tool
		for _, toolCall := range toolCalls {
			toolName := toolCall.Function.Name
			toolArgs := toolCall.Function.Arguments

			title := a.friendlyToolTitle(toolName, toolArgs)
			step := ThoughtStep{
				Index: stepIndex,
				Title: title,
				Tool:  toolName,
				Input: toolArgs,
			}
			stepIndex++

			if onThoughtStep != nil {
				onThoughtStep(step)
			}

			// Duplicate / Loop Detection: check if identical call was executed recently
			callSig := toolName + ":" + strings.TrimSpace(toolArgs)
			dupCount := 0
			for _, prevSig := range executedSignatures {
				if prevSig == callSig {
					dupCount++
				}
			}
			executedSignatures = append(executedSignatures, callSig)

			// Execute tool
			output, execErr := ExecuteTool(a.toolCtx, toolName, toolArgs)
			if execErr != nil {
				output = fmt.Sprintf("Error executing %s: %v", toolName, execErr)
				if toolName == "run_sql_query" {
					sqlErrorCount++
					if sqlErrorCount >= 2 && cfg.AutoEscalateComplex && strings.TrimSpace(cfg.ComplexModel) != "" && activeModel != cfg.ComplexModel {
						activeModel = cfg.ComplexModel
						escStep := ThoughtStep{
							Index: stepIndex,
							Title: "تعزيز دقة التحليل لمعالجة استعلام قاعدة البيانات بشكل أعمق",
							Tool:  "smart_router",
						}
						stepIndex++
						thoughtSteps = append(thoughtSteps, escStep)
						if onThoughtStep != nil {
							onThoughtStep(escStep)
						}
					}
				}
			} else if toolName == "run_sql_query" {
				upperSQL := strings.ToUpper(toolArgs)
				isMeta := strings.Contains(upperSQL, "INFORMATION_SCHEMA") ||
					strings.Contains(upperSQL, "ALL_TABLES") ||
					strings.Contains(upperSQL, "ALL_TAB_COLUMNS") ||
					strings.Contains(upperSQL, "ALL_VIEWS") ||
					strings.Contains(upperSQL, "SYS.DATABASES") ||
					strings.Contains(upperSQL, "SYS.TABLES") ||
					strings.Contains(upperSQL, "SQLITE_MASTER") ||
					strings.Contains(upperSQL, "DB_NAME()")
				if !isMeta && !strings.Contains(output, "Error executing") && len(output) > 20 {
					executedBusinessQueries++
				}
			}

			// If tool was repeated 2+ times with exact same arguments, nudge the model
			if dupCount >= 1 {
				output += "\n[تنبيه للنظام: تم تنفيذ هذا الاستعلام مسبقاً بنفس المعطيات. إذا لم تجد المطلوب، غيّر مسار البحث إلى جداول أخرى أو صغ النتيجة النهائية بما تم جمعه حتى الآن]."
			}

			step.Output = output
			thoughtSteps = append(thoughtSteps, step)
			if onThoughtStep != nil {
				onThoughtStep(step)
			}

			// Add tool response to messages
			messages = append(messages, OpenAIMessage{
				Role:       "tool",
				Name:       toolName,
				ToolCallID: toolCall.ID,
				Content:    output,
			})
		}
	}

	if strings.TrimSpace(finalAnswer) == "" {
		// Guaranteed synthesis call:
		// Extract successful query results and findings so the model has a clean context without function-call signature complications
		var findings strings.Builder
		for _, s := range thoughtSteps {
			if s.Tool == "run_sql_query" && !strings.Contains(s.Output, "Error executing") && s.Output != "" {
				findings.WriteString(fmt.Sprintf("\n[استعلام: %s]\nالنتائج:\n%s\n", s.Input, s.Output))
			} else if s.Tool == "inspect_table_columns" && s.Output != "" {
				findings.WriteString(fmt.Sprintf("\n[فحص هيكل جدول: %s]\n", s.Input))
			}
		}

		synthesisMessages := []OpenAIMessage{
			{
				Role:    "system",
				Content: DefaultSystemPrompt + a.IdentityPromptBlock() + "\nأنت الآن في مرحلة صياغة الجواب النهائي المباشر. استند إلى نتائج الاستعلامات والفحوصات المرفقة للإجابة بدقة وزبدة الموضوع، وممنوع منعاً باتاً عرض أكواد برمجية أو استعلامات SQL أو كتل JSON خام للمستخدم.",
			},
			{
				Role:    "user",
				Content: fmt.Sprintf("سؤالي هو:\n%s\n\nنتائج الفحص والاستعلامات المنفذة في قاعدة البيانات:\n%s\n\nأجب الآن باللغة العربية باختصار وزبدة الموضوع، مع ذكر الأرقام والأسماء بوضوح ومباشرة بدون مقدمات وبدون أي كود أو JSON خام.", userMessage, findings.String()),
			},
		}

		synthReq := ChatCompletionRequest{
			Model:       activeModel,
			Messages:    synthesisMessages,
			Temperature: cfg.Temperature,
			MaxTokens:   8192,
		}
		baseURL := strings.TrimRight(cfg.BaseURL, "/")
		apiURL := fmt.Sprintf("%s/chat/completions", baseURL)
		synthCtx, cancel := context.WithTimeout(sessCtx, 60*time.Second)
		respBytes, err := a.callAIWithRetry(synthCtx, apiURL, cfg, synthReq)
		cancel()
		if err == nil {
			var synthResp ChatCompletionResponse
			if err := json.Unmarshal(respBytes, &synthResp); err == nil && len(synthResp.Choices) > 0 {
				finalAnswer = cleanDSML(synthResp.Choices[0].Message.Content)
			}
		} else {
			log.Printf("[Agent] Synthesis error: %v", err)
		}
	}

	if strings.TrimSpace(finalAnswer) == "" {
		finalAnswer = "تم فحص قاعدة البيانات واسترجاع البيانات، ولكن تعذر صياغة التقرير النهائي تلقائياً بسبب بطء استجابة مزود الذكاء الاصطناعي. يرجى تكرار السؤال وسأجيبك فوراً."
	}

	// Safety check: Never dump pure raw JSON blocks to users
	trimmedAns := strings.TrimSpace(finalAnswer)
	if strings.Contains(trimmedAns, "```json") && strings.Contains(trimmedAns, "\"columns\":") && strings.Contains(trimmedAns, "\"rows\":") {
		finalAnswer = "تم فحص قاعدة البيانات بنجاح ولكن الاستجابة وردت بتنسيق برمجي خام. يرجى تكرار السؤال وسأعرض لك الأرقام بلغة واضحة."
	}


	// Guarantee exported files are always linked in finalAnswer so channels (WhatsApp, Telegram) and Web UI detect and deliver them
	for _, s := range thoughtSteps {
		if s.Tool == "export_data_report" && strings.Contains(s.Output, "/api/exports/download/") {
			reLink := regexp.MustCompile(`\[([^\]]+)\]\((\/api\/exports\/download\/[^\)]+)\)`)
			match := reLink.FindStringSubmatch(s.Output)
			if len(match) == 3 {
				linkURL := match[2]
				if !strings.Contains(finalAnswer, linkURL) {
					finalAnswer = strings.TrimSpace(finalAnswer) + "\n\n" + match[0]
				}
			} else {
				reRaw := regexp.MustCompile(`\/api\/exports\/download\/[^\s\n\"\'\?]+`)
				rawMatch := reRaw.FindString(s.Output)
				if rawMatch != "" && !strings.Contains(finalAnswer, rawMatch) {
					finalAnswer = strings.TrimSpace(finalAnswer) + fmt.Sprintf("\n\n[📄 تحميل كشف الحساب](%s)", rawMatch)
				}
			}
		}
	}
	if sessCtx.Err() != nil {
		log.Printf("[Agent] Session %s final answer discarded (cancelled).", sessionID)
		return "", thoughtSteps, sessCtx.Err()
	}

	// Save assistant message to memory
	var thoughtsJSON string
	if len(thoughtSteps) > 0 {
		if b, err := json.Marshal(thoughtSteps); err == nil {
			thoughtsJSON = string(b)
		}
	}
	_ = a.toolCtx.MemoryStore.AddChatMessage(&memory.ChatMessage{
		SessionID:        sessionID,
		Role:             "assistant",
		Content:          finalAnswer,
		ThoughtStepsJSON: thoughtsJSON,
	})

	return finalAnswer, thoughtSteps, nil
}

func (a *Agent) friendlyToolTitle(toolName, argsJSON string) string {
	switch toolName {
	case "get_table_relationships":
		return "جاري فحص العلاقات والروابط الخارجية بين الجداول..."
	case "list_database_views":

		return "جاري استكشاف وفحص العروض والتقارير المبرمجة في النظام (Views)..."

	case "inspect_view_definition":

		var args struct {

			ViewName string `json:"view_name"`

		}

		_ = json.Unmarshal([]byte(argsJSON), &args)

		return fmt.Sprintf("جاري قراءة وتحليل الكود المصدري للـ View: (%s)...", args.ViewName)
	case "search_database_catalog":
		return "جاري البحث الذكي المتقدم في كتالوج قاعدة البيانات..."
	case "inspect_column_values":
		return "جاري فحص عينة من قيم وتصنيفات العمود..."
	case "save_learned_insight":
		return "جاري حفظ القاعدة والمعرفة المستفادة في ذاكرة التعلم الذاتي..."
	case "search_memory_schema":
		return "جاري البحث في الذاكرة المحلية عن الجداول السابقة..."
	case "list_all_tables":
		return "جاري فحص واستكشاف جداول قاعدة البيانات..."
	case "inspect_table_columns":
		var args struct {
			TableName string `json:"table_name"`
		}
		_ = json.Unmarshal([]byte(argsJSON), &args)
		return fmt.Sprintf("جاري فحص أعمدة وهيكل جدول (%s)...", args.TableName)
	case "save_table_to_memory":
		var args struct {
			TableName string `json:"table_name"`
		}
		_ = json.Unmarshal([]byte(argsJSON), &args)
		return fmt.Sprintf("جاري حفظ هيكل جدول (%s) في الذاكرة الدائمة...", args.TableName)
	case "run_sql_query":
		return "جاري تنفيذ استعلام SQL في قاعدة البيانات بأمان..."
	case "create_scheduled_task":
		return "جاري جدولة مهمة فحص دورية جديدة..."
	case "send_whatsapp_alert":
		return "جاري إرسال إشعار تنبيه عبر تطبيق واتساب..."
		case "export_data_report":
		var args struct {
			Format string `json:"format"`
			Title  string `json:"title"`
		}
		_ = json.Unmarshal([]byte(argsJSON), &args)
		fmtName := "PDF"
		if strings.Contains(strings.ToLower(args.Format), "xls") || strings.Contains(strings.ToLower(args.Format), "excel") {
			fmtName = "Excel"
		}
		if args.Title != "" {
			return fmt.Sprintf("جاري إنشاء وتصدير ملف %s (%s)...", fmtName, args.Title)
		}
		return fmt.Sprintf("جاري إنشاء وتصدير كشف حساب %s...", fmtName)
	default:
		return fmt.Sprintf("جاري تنفيذ الأداة: %s...", toolName)
	}
}

// parseDSMLToolCalls extracts tool calls from DeepSeek's DSML format in model output
func parseDSMLToolCalls(content string) []OpenAIToolCall {
	if !strings.Contains(content, "<｜DSML｜") {
		return nil
	}

	invokeRegex := regexp.MustCompile(`(?s)<｜DSML｜\s*invoke\s+name="([^"]+)">([\s\S]*?)</｜DSML｜\s*invoke>`)
	paramRegex := regexp.MustCompile(`(?s)<｜DSML｜\s*parameter\s+name="([^"]+)"[^>]*>([\s\S]*?)</｜DSML｜\s*parameter>`)

	matches := invokeRegex.FindAllStringSubmatch(content, -1)
	var toolCalls []OpenAIToolCall

	for i, m := range matches {
		if len(m) < 3 {
			continue
		}
		toolName := strings.TrimSpace(m[1])
		body := m[2]

		argsMap := make(map[string]interface{})
		pMatches := paramRegex.FindAllStringSubmatch(body, -1)
		for _, pm := range pMatches {
			if len(pm) >= 3 {
				pName := strings.TrimSpace(pm[1])
				pVal := strings.TrimSpace(pm[2])
				argsMap[pName] = pVal
			}
		}

		b, err := json.Marshal(argsMap)
		if err != nil {
			continue
		}

		toolCalls = append(toolCalls, OpenAIToolCall{
			ID:   fmt.Sprintf("dsml_call_%d_%d", time.Now().UnixNano(), i),
			Type: "function",
			Function: OpenAIFuncCall{
				Name:      toolName,
				Arguments: string(b),
			},
		})
	}
	return toolCalls
}

// cleanDSML removes raw DSML tool call tags from final user-facing text
func cleanDSML(text string) string {
	re := regexp.MustCompile(`(?s)<｜DSML｜[\s\S]*?</｜DSML｜\s*calls>`)
	cleaned := re.ReplaceAllString(text, "")
	return strings.TrimSpace(cleaned)
}

// formatAIError converts technical/network errors into clear, actionable Arabic messages
func formatAIError(err error) error {
	if err == nil {
		return nil
	}
	msg := err.Error()
	for _, prefix := range []string{
		"تعذر الاتصال بخوادم الذكاء الاصطناعي",
		"خوادم الذكاء الاصطناعي تشهد ضغطاً",
		"مفتاح الربط (API Key)",
		"تم تجاوز الحد المسموح",
		"النموذج أو المسار المحدد",
		"تعذر تنسيق خطوات التنفيذ",
		"تجاوز حجم سجل المحادثة",
		"حدث خطأ مؤقت أثناء معالجة الطلب",
	} {
		if strings.HasPrefix(strings.TrimSpace(msg), prefix) {
			return err
		}
	}
	low := strings.ToLower(msg)
	if strings.Contains(low, "context deadline exceeded") || strings.Contains(low, "client.timeout") || strings.Contains(low, "i/o timeout") || strings.Contains(low, "timeout") || strings.Contains(low, "connection refused") || strings.Contains(low, "no such host") {
		return fmt.Errorf("تعذر الاتصال بخوادم الذكاء الاصطناعي حالياً أو انتهت مهلة الانتظار. يُرجى التحقق من اتصال الإنترنت والمحاولة مجدداً")
	}
	if strings.Contains(low, "503") || strings.Contains(low, "high demand") || strings.Contains(low, "unavailable") {
		return fmt.Errorf("خوادم الذكاء الاصطناعي تشهد ضغطاً مؤقتاً حالياً. يُرجى الانتظار ثوانٍ معدودة والمحاولة مجدداً")
	}
	if strings.Contains(low, "api key not valid") || strings.Contains(low, "api_key_invalid") || strings.Contains(low, "401") || strings.Contains(low, "403") || strings.Contains(low, "unauthorized") || strings.Contains(low, "api key") {
		return fmt.Errorf("مفتاح الربط (API Key) الخاص بالذكاء الاصطناعي غير صالح أو غير مصرح به. يُرجى مراجعة الإعدادات والتأكد من إدخال المفتاح الصحيح")
	}
	if strings.Contains(low, "429") || strings.Contains(low, "resource_exhausted") || strings.Contains(low, "quota") || strings.Contains(low, "rate limit") {
		return fmt.Errorf("تم تجاوز الحد المسموح به من الطلبات مؤقتاً. يُرجى الانتظار لحظات قبل إعادة إرسال الرسالة")
	}
	if strings.Contains(low, "404") || strings.Contains(low, "not found") {
		return fmt.Errorf("النموذج أو المسار المحدد في الإعدادات غير متاح حالياً. يُرجى مراجعة إعدادات الذكاء الاصطناعي")
	}
	if strings.Contains(low, "thought_signature") {
		return fmt.Errorf("تعذر تنسيق خطوات التنفيذ لهذا الطلب. يُرجى إعادة المحاولة")
	}
	if strings.Contains(low, "context length") || strings.Contains(low, "too many tokens") || strings.Contains(low, "maximum context") {
		return fmt.Errorf("تجاوز حجم سجل المحادثة الحد المسموح به. يُرجى فتح دردشة جديدة والمحاولة مجدداً")
	}
	return fmt.Errorf("حدث خطأ مؤقت أثناء معالجة الطلب. يُرجى المحاولة مجدداً")
}

func stripExtraContentCopy(msgs []OpenAIMessage) []OpenAIMessage {
	out := make([]OpenAIMessage, len(msgs))
	for i, m := range msgs {
		cp := m
		cp.ExtraContent = nil
		if len(m.ToolCalls) > 0 {
			tcs := make([]OpenAIToolCall, len(m.ToolCalls))
			for j, tc := range m.ToolCalls {
				tc.ExtraContent = nil
				tcs[j] = tc
			}
			cp.ToolCalls = tcs
		}
		out[i] = cp
	}
	return out
}

// callAIWithRetry sends request with fast fallback to primary model and backoff for transient errors.
func (a *Agent) callAIWithRetry(ctx context.Context, apiURL string, cfg AIConfig, reqBody ChatCompletionRequest) ([]byte, error) {
	initialModel := reqBody.Model
	modelsToTry := []string{initialModel}
	appendModel := func(m string) {
		m = strings.TrimSpace(m)
		if m == "" {
			return
		}
		for _, existing := range modelsToTry {
			if existing == m {
				return
			}
		}
		modelsToTry = append(modelsToTry, m)
	}

	// Prefer the configured primary model immediately as first fallback when an escalated model struggles
	appendModel(cfg.Model)

	isGemini := strings.EqualFold(cfg.Provider, "gemini") || strings.Contains(apiURL, "googleapis.com")
	if isGemini {
		appendModel("gemini-3.5-flash-lite")
		appendModel("gemini-3.5-flash")
	}

	var lastErr error
	for _, currentModel := range modelsToTry {
		reqBody.Model = currentModel
		isEscalatedNonPrimary := strings.TrimSpace(cfg.Model) != "" && currentModel != strings.TrimSpace(cfg.Model)
		maxRetries := 2
		attemptTimeout := 45 * time.Second
		if isEscalatedNonPrimary {
			maxRetries = 1
			attemptTimeout = 22 * time.Second
		}

		for attempt := 0; attempt < maxRetries; attempt++ {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}

			b, err := json.Marshal(reqBody)
			if err != nil {
				return nil, err
			}

			attemptCtx, attemptCancel := context.WithTimeout(ctx, attemptTimeout)
			req, err := http.NewRequestWithContext(attemptCtx, "POST", apiURL, bytes.NewReader(b))
			if err != nil {
				attemptCancel()
				return nil, err
			}
			req.Header.Set("Content-Type", "application/json")
			if cfg.APIKey != "" {
				req.Header.Set("Authorization", "Bearer "+cfg.APIKey)
			}

			resp, err := a.httpClient.Do(req)
			if err != nil {
				attemptCancel()
				if ctx.Err() != nil {
					return nil, ctx.Err()
				}
				lastErr = fmt.Errorf("AI request attempt failed (%s): %w", currentModel, err)
				log.Printf("[Agent] AI API request failed (model=%s, attempt=%d/%d): %v", currentModel, attempt+1, maxRetries, err)
				if isEscalatedNonPrimary {
					break
				}
				time.Sleep(time.Duration(attempt+1) * 1 * time.Second)
				continue
			}

			respBytes, readErr := io.ReadAll(resp.Body)
			resp.Body.Close()
			attemptCancel()

			if readErr != nil {
				lastErr = fmt.Errorf("failed to read AI response (%s): %w", currentModel, readErr)
				log.Printf("[Agent] AI API read error (model=%s, attempt=%d/%d): %v", currentModel, attempt+1, maxRetries, readErr)
				continue
			}

			if resp.StatusCode >= 200 && resp.StatusCode < 300 {
				return respBytes, nil
			}

			bodyStr := string(respBytes)
			lastErr = fmt.Errorf("AI API error (model=%s, HTTP %d): %s", currentModel, resp.StatusCode, bodyStr)
			log.Printf("[Agent] AI API HTTP %d (model=%s, attempt=%d/%d): %s", resp.StatusCode, currentModel, attempt+1, maxRetries, bodyStr)

			if resp.StatusCode == 503 {
				break
			}

			if resp.StatusCode == 400 && (strings.Contains(strings.ToLower(bodyStr), "thought_signature") || strings.Contains(strings.ToLower(bodyStr), "invalid_argument")) {
				reqBody.Messages = stripExtraContentCopy(reqBody.Messages)
				if isEscalatedNonPrimary || currentModel != initialModel {
					break
				}
				if attempt+1 < maxRetries {
					continue
				}
			}

			if resp.StatusCode == 429 || resp.StatusCode == 500 || resp.StatusCode == 502 || resp.StatusCode == 504 {
				if isEscalatedNonPrimary {
					break
				}
				time.Sleep(time.Duration(attempt+1) * 1 * time.Second)
				continue
			}

			return nil, lastErr
		}
	}

	return nil, lastErr
}

// CleanUserMessage strips injected router/channel metadata before saving to DB
func CleanUserMessage(msg string) string {
	s := strings.TrimSpace(msg)
	for strings.HasPrefix(s, "[") {
		closeIdx := strings.Index(s, "]")
		if closeIdx == -1 {
			break
		}
		s = strings.TrimSpace(s[closeIdx+1:])
	}
	if lastBracket := strings.LastIndex(s, "["); lastBracket != -1 {
		tag := s[lastBracket:]
		if strings.Contains(tag, "تنبيه:") || strings.Contains(tag, "ملاحظة") {
			s = strings.TrimSpace(s[:lastBracket])
		}
	}
	if s == "" {
		return strings.TrimSpace(msg)
	}
	return s
}
// GenerateSuggestedPrompts creates 4 context-aware, grounded prompt starter cards using AI based on schema & insights
func (a *Agent) GenerateSuggestedPrompts(ctx context.Context, schemaSummary string, insights []string) ([]SuggestedCard, error) {
	a.mu.RLock()
	cfg := a.config
	a.mu.RUnlock()

	if strings.TrimSpace(cfg.APIKey) == "" && !cfg.IsLocalEndpoint() {
		return nil, fmt.Errorf("AI API key not configured")
	}

	baseURL := cfg.BaseURL
	if baseURL == "" {
		baseURL = "https://generativelanguage.googleapis.com/v1beta/openai"
	}
	baseURL = strings.TrimRight(baseURL, "/")
	apiURL := fmt.Sprintf("%s/chat/completions", baseURL)

	systemPrompt := `أنت مستشار ذكاء اصطناعي خبير ومحلل أعمال ونظم بيانات (Business Intelligence & Database Expert).
مهمتك اقتراح 4 بطاقات أسئلة ذكية ودقيقة وعملية للغاية تهم إدارة المنشأة أو متخذ القرار عند فتح شاشة المحادثة.
يجب أن تعتمد بنسبة 100% على طبيعة نشاط المنشأة والبيانات المتوفرة واهتمامات المستخدم.

شروط وقواعد صارمة جداً:
1. ممنوع منعاً باتاً ذكر أسماء الجداول التقنية البرمجية (مثل: tblUsers أو tblTransfers أو أي اسم جدول برمجي أو كلمة 'جدول') في الـ title أو الـ prompt نهائياً! السؤال يجب أن يكون بلغة أعمال إدارية طبيعية وبشرية بحتة كما يسألها المدير أو المحاسب (مثال: 'اعرض ملخص الحوالات الصادرة' وليس 'من جدول tbl...').
2. عنوان البطاقة (title) يجب أن يكون قصيراً جداً وموجزاً (من كلمتين إلى 4 كلمات فقط كحد أقصى، ولا يتجاوز 25 حرفاً) حتى لا ينقطع في البطاقة (مثال: 'ملخص الحوالات الصادرة'، 'أرصدة حسابات العملاء'، 'حركة القيود اليومية').
3. الـ prompt يجب أن يكون سؤالاً عملياً مباشراً وواضحاً ذو قيمة تجارية بدون إطالة وبدون أي مصطلحات برمجية أو إشارة للجداول.
4. اختر أيقونة FontAwesome 6 مناسبة وجميلة لكل بطاقة (مثال: fa-solid fa-money-bill-transfer, fa-solid fa-users, fa-solid fa-coins, fa-solid fa-scale-balanced, fa-solid fa-file-invoice-dollar, fa-solid fa-chart-line, إلخ).
5. الرد يجب أن يكون بتنسيق JSON حصراً عبارة عن مصفوفة من 4 كائنات بالضبط دون أي شرح أو مقدمات:
[
  {
    "title": "عنوان موجز جداً (2 إلى 4 كلمات)",
    "prompt": "السؤال الإداري المباشر الذي يسأله المستخدم بدون ذكر أسماء جداول",
    "icon": "fa-solid fa-...",
    "category": "تصنيف البطاقة (مثل: المالية، الحوالات، العملاء، النشاط العام)"
  }
]`

	var userMsgBuilder strings.Builder
	userMsgBuilder.WriteString("جداول قاعدة البيانات وسياق النظام الفعلي:\n")
	if strings.TrimSpace(schemaSummary) != "" {
		userMsgBuilder.WriteString(schemaSummary)
	} else {
		userMsgBuilder.WriteString("لم يتم ربط قاعدة بيانات بعد أو الهيكل عام.")
	}

	if len(insights) > 0 {
		userMsgBuilder.WriteString("\n\nالذاكرة المؤسسية واهتمامات المستخدم السابقة:\n")
		for _, ins := range insights {
			if strings.TrimSpace(ins) != "" {
				userMsgBuilder.WriteString("- " + ins + "\n")
			}
		}
	}
	userMsgBuilder.WriteString("\n\nاقترح 4 بطاقات ذكية مطابقة لهذا السياق تماماً بتنسيق JSON فقط.")

	reqBody := ChatCompletionRequest{
		Model: cfg.Model,
		Messages: []OpenAIMessage{
			{Role: "system", Content: systemPrompt},
			{Role: "user", Content: userMsgBuilder.String()},
		},
		Temperature: 0.2,
	}

	respBytes, err := a.callAIWithRetry(ctx, apiURL, cfg, reqBody)
	if err != nil {
		return nil, err
	}

	var resp ChatCompletionResponse
	if err := json.Unmarshal(respBytes, &resp); err != nil {
		return nil, fmt.Errorf("failed to parse AI response: %w", err)
	}
	if resp.Error != nil {
		return nil, fmt.Errorf("AI error: %s", resp.Error.Message)
	}
	if len(resp.Choices) == 0 {
		return nil, fmt.Errorf("empty AI response")
	}

	raw := resp.Choices[0].Message.Content
	raw = strings.TrimSpace(raw)
	if strings.HasPrefix(raw, "```") {
		lines := strings.Split(raw, "\n")
		if len(lines) >= 2 {
			if strings.HasPrefix(lines[0], "```") {
				lines = lines[1:]
			}
			if len(lines) > 0 && strings.HasPrefix(lines[len(lines)-1], "```") {
				lines = lines[:len(lines)-1]
			}
			raw = strings.TrimSpace(strings.Join(lines, "\n"))
		}
	}

	startIdx := strings.Index(raw, "[")
	endIdx := strings.LastIndex(raw, "]")
	if startIdx != -1 && endIdx != -1 && endIdx > startIdx {
		raw = raw[startIdx : endIdx+1]
	}

	var cards []SuggestedCard
	if err := json.Unmarshal([]byte(raw), &cards); err != nil {
		return nil, fmt.Errorf("failed to parse JSON cards: %w (raw: %s)", err, raw)
	}

	if len(cards) > 4 {
		cards = cards[:4]
	}

	// Clean any accidental technical table names and shorten titles
	reTbl := regexp.MustCompile(`(?i)(?:من|في)?\s*جدول\s*\[?[a-zA-Z0-9_]+\]?`)
	for i := range cards {
		cards[i].Prompt = strings.TrimSpace(reTbl.ReplaceAllString(cards[i].Prompt, ""))
		cards[i].Title = strings.TrimSpace(reTbl.ReplaceAllString(cards[i].Title, ""))
		words := strings.Fields(cards[i].Title)
		if len(words) > 4 {
			cards[i].Title = strings.Join(words[:4], " ")
		}
	}

	return cards, nil
}

func isDataQuery(msg string) bool {
	m := strings.TrimSpace(strings.ToLower(msg))
	if len(m) < 2 {
		return false
	}
	greetings := []string{"مرحبا", "مرحباً", "أهلا", "اهلا", "السلام عليكم", "صباح الخير", "مساء الخير", "شكرا", "شكراً", "تمام", "أوك", "اوك", "ok", "hi", "hello", "thanks"}
	for _, g := range greetings {
		if m == g || m == g+"." || m == g+"!" {
			return false
		}
	}
	dataKeywords := []string{
		"هل", "كم", "اعرض", "إعرض", "استعرض", "استخرج", "هات", "طلع", "جدول", "جداول",
		"حوال", "عمل", "صرف", "رصيد", "ارصد", "حساب", "فواتير", "فاتور", "مبيع", "مشتري",
		"مشاكل", "مشكلة", "بيانات", "مقارن", "كشف", "أين", "اين", "من هو", "ماهي", "ما هي",
		"احصائ", "إحصائ", "سجل", "سجلات", "رقم", "تقرير", "فحص", "أضف", "اضف", "عمود",
	}
	for _, kw := range dataKeywords {
		if strings.Contains(m, kw) {
			return true
		}
	}
	return false
}
