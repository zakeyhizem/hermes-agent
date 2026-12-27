package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const (
	defaultDecisionModel       = "gemini-decision-2"
	defaultDecisionEndpoint    = "https://generativelanguage.googleapis.com/v1beta/decisions"
	defaultEmbeddingModel      = "gemini-embedding-2"
	defaultEmbeddingDimensions = 768
)

// DecisionQuestion defines a single classification or scoring question sent to the Gemini Decisions API.
type DecisionQuestion struct {
	Type         string            `json:"type"` // "noul", "choice", or "score"
	Instructions string            `json:"instructions"`
	Criteria     map[string]string `json:"criteria,omitempty"`
	Levels       int               `json:"levels,omitempty"`
}

// DecisionRequest matches Google's POST /v1beta/decisions schema.
type DecisionRequest struct {
	Model     string                      `json:"model"`
	Input     string                      `json:"input"`
	Questions map[string]DecisionQuestion `json:"questions"`
}

// DecisionAnswer contains calibrated probabilities for one question.
type DecisionAnswer struct {
	Type          string             `json:"type"`
	Noul          float64            `json:"noul,omitempty"`
	Choice        string             `json:"choice,omitempty"`
	Score         float64            `json:"score,omitempty"`
	Probabilities map[string]float64 `json:"probabilities,omitempty"`
	Confidence    float64            `json:"confidence"`
}

// DecisionResponse represents the zero-output-token response from Gemini Decision 2.
type DecisionResponse struct {
	Answers       map[string]DecisionAnswer `json:"answers"`
	UsageMetadata json.RawMessage           `json:"usageMetadata,omitempty"`
	Error         *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Status  string `json:"status"`
	} `json:"error,omitempty"`
}

// RouteDecision holds the pre-execution routing classification for a user prompt.
type RouteDecision struct {
	Intent           string  `json:"intent"`
	NeedsDatabase    float64 `json:"needs_database"`
	NeedsStrongModel float64 `json:"needs_strong_model"`
	Confidence       float64 `json:"confidence"`
	LatencyMs        int64   `json:"latency_ms"`
}

// DebtorIntentDecision holds the fast intent classification for a debtor's WhatsApp message.
type DebtorIntentDecision struct {
	Intent            string  `json:"intent"`
	HasPaymentPromise float64 `json:"has_payment_promise"`
	WantsStatement    float64 `json:"wants_statement"`
	IsDisputing       float64 `json:"is_disputing"`
	Confidence        float64 `json:"confidence"`
	LatencyMs         int64   `json:"latency_ms"`
}

// EvaluateDecisionsWithConfig executes a single-pass classification request against Gemini Decisions API.
func (a *Agent) EvaluateDecisionsWithConfig(ctx context.Context, cfg AIConfig, input string, questions map[string]DecisionQuestion) (*DecisionResponse, time.Duration, error) {
	geminiKey := cfg.ResolveGeminiAPIKey()
	if geminiKey == "" {
		return nil, 0, fmt.Errorf("مفتاح Google Gemini API غير مضبوط")
	}
	model := strings.TrimSpace(cfg.DecisionModel)
	if model == "" {
		model = defaultDecisionModel
	}
	endpoint := strings.TrimSpace(cfg.DecisionEndpoint)
	if endpoint == "" {
		endpoint = defaultDecisionEndpoint
	}

	payload := DecisionRequest{
		Model:     model,
		Input:     input,
		Questions: questions,
	}
	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return nil, 0, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-goog-api-key", geminiKey)

	client := a.httpClient
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}

	started := time.Now()
	resp, err := client.Do(req)
	latency := time.Since(started)
	if err != nil {
		return nil, latency, err
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, latency, err
	}

	var parsed DecisionResponse
	if len(respBytes) > 0 {
		_ = json.Unmarshal(respBytes, &parsed)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg := strings.TrimSpace(string(respBytes))
		if parsed.Error != nil && parsed.Error.Message != "" {
			msg = parsed.Error.Message
		}
		return nil, latency, fmt.Errorf("HTTP %d: %s", resp.StatusCode, msg)
	}
	if parsed.Error != nil {
		return nil, latency, fmt.Errorf("API error: %s", parsed.Error.Message)
	}
	return &parsed, latency, nil
}

// TestDecisionConfig verifies connectivity and authentication against Gemini Decision 2.
func (a *Agent) TestDecisionConfig(cfg AIConfig) (string, error) {
	if cfg.ResolveGeminiAPIKey() == "" {
		return "", fmt.Errorf("يرجى إدخال مفتاح Google Gemini API أولاً في خانة خدمات Google المساندة")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()

	resp, latency, err := a.EvaluateDecisionsWithConfig(ctx, cfg, "كم إجمالي مبيعات اليوم حسب الفواتير؟", map[string]DecisionQuestion{
		"needs_db": {
			Type:         "noul",
			Instructions: "Does this message require querying an enterprise SQL/ERP database or business records?",
		},
	})
	if err != nil {
		return "", fmt.Errorf("تعذر الاتصال بنموذج القرارات (%s): %v", nonEmptyStr(cfg.DecisionModel, defaultDecisionModel), err)
	}
	prob := 0.0
	if ans, ok := resp.Answers["needs_db"]; ok {
		prob = ans.Noul
	}
	return fmt.Sprintf("تم الاتصال بنجاح بـ %s خلال %dms (احتمال الحاجة لقاعدة البيانات: %.0f%%).",
		nonEmptyStr(cfg.DecisionModel, defaultDecisionModel), latency.Milliseconds(), prob*100), nil
}

// RouteUserMessage evaluates user intent, database requirement, and query complexity before generation.
func (a *Agent) RouteUserMessage(ctx context.Context, userMessage string) (*RouteDecision, error) {
	cfg := a.GetConfig()
	if !cfg.DecisionEnabled || cfg.ResolveGeminiAPIKey() == "" || strings.TrimSpace(userMessage) == "" {
		return nil, nil
	}

	callCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()

	questions := map[string]DecisionQuestion{
		"intent": {
			Type:         "choice",
			Instructions: "Classify the user's primary intent for this enterprise ERP & database AI assistant.",
			Criteria: map[string]string{
				"casual_chat":             "Greeting, small talk, clarification question, or general knowledge needing no database query.",
				"simple_db_query":         "Single-metric lookup, basic table list, count, or straightforward filter on database tables.",
				"complex_analysis":        "Multi-table financial reconciliation, accounting joins, comparative KPI breakdown, anomaly audit, or complex SQL aggregation.",
				"debt_collection":         "Creating, reviewing, starting, pausing, or reporting on customer debt follow-up WhatsApp campaigns.",
				"scheduling_or_messaging": "Creating scheduled recurring reports/cron jobs, sending WhatsApp/Telegram messages, or saving learned rules.",
			},
		},
		"needs_database": {
			Type:         "noul",
			Instructions: "Does answering accurately require executing SQL queries or inspecting tables in the enterprise database?",
		},
		"needs_strong_model": {
			Type:         "noul",
			Instructions: "Does this request involve complex multi-table joins, accounting reconciliations, date comparisons, or multi-step reasoning that benefits from a stronger model than a lightweight flash-lite model?",
		},
	}

	resp, latency, err := a.EvaluateDecisionsWithConfig(callCtx, cfg, userMessage, questions)
	if err != nil {
		return nil, err
	}

	dec := &RouteDecision{
		Intent:    "simple_db_query",
		LatencyMs: latency.Milliseconds(),
	}
	if a1, ok := resp.Answers["intent"]; ok {
		if a1.Choice != "" {
			dec.Intent = a1.Choice
		}
		dec.Confidence = a1.Confidence
	}
	if a2, ok := resp.Answers["needs_database"]; ok {
		dec.NeedsDatabase = a2.Noul
	}
	if a3, ok := resp.Answers["needs_strong_model"]; ok {
		dec.NeedsStrongModel = a3.Noul
	}
	return dec, nil
}

// ClassifyDebtorMessage evaluates inbound WhatsApp customer messages before passing to the chat model.
func (a *Agent) ClassifyDebtorMessage(ctx context.Context, customerMessage string) (*DebtorIntentDecision, error) {
	cfg := a.GetConfig()
	if !cfg.DecisionEnabled || !cfg.ClassifyDebtReplies || cfg.ResolveGeminiAPIKey() == "" || strings.TrimSpace(customerMessage) == "" {
		return nil, nil
	}

	callCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()

	questions := map[string]DecisionQuestion{
		"customer_intent": {
			Type:         "choice",
			Instructions: "Classify what the debtor customer is expressing in their WhatsApp reply.",
			Criteria: map[string]string{
				"promise_to_pay":     "States when or how they will pay, e.g., tomorrow, Thursday, next week, after salary, or a specific date/amount.",
				"request_statement":  "Asks for an account statement, kashf hisab, invoice breakdown PDF/copy, or detailed ledger verification.",
				"balance_or_details": "Asks how much they owe, which invoice is open, or checks recent movements.",
				"dispute_or_paid":    "Claims they already paid, denies the balance, or raises a billing dispute.",
				"general_reply":      "Greeting, acknowledgment (thanks/ok), or vague non-committal reply.",
			},
		},
		"has_payment_promise": {
			Type:         "noul",
			Instructions: "Did the customer commit to a payment date, timeframe, or specific payment plan?",
		},
		"wants_official_statement": {
			Type:         "noul",
			Instructions: "Is the customer asking for a statement of account (كشف حساب)?",
		},
		"is_disputing": {
			Type:         "noul",
			Instructions: "Is the customer disputing the debt or claiming they already settled it?",
		},
	}

	resp, latency, err := a.EvaluateDecisionsWithConfig(callCtx, cfg, customerMessage, questions)
	if err != nil {
		return nil, err
	}

	dec := &DebtorIntentDecision{
		Intent:    "general_reply",
		LatencyMs: latency.Milliseconds(),
	}
	if a1, ok := resp.Answers["customer_intent"]; ok {
		if a1.Choice != "" {
			dec.Intent = a1.Choice
		}
		dec.Confidence = a1.Confidence
	}
	if a2, ok := resp.Answers["has_payment_promise"]; ok {
		dec.HasPaymentPromise = a2.Noul
	}
	if a3, ok := resp.Answers["wants_official_statement"]; ok {
		dec.WantsStatement = a3.Noul
	}
	if a4, ok := resp.Answers["is_disputing"]; ok {
		dec.IsDisputing = a4.Noul
	}
	return dec, nil
}

func nonEmptyStr(val, fallback string) string {
	if strings.TrimSpace(val) != "" {
		return strings.TrimSpace(val)
	}
	return fallback
}
