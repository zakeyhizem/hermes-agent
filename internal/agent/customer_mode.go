package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"hermes-agent/internal/memory"
)

// CustomerDebtContext binds an isolated customer WhatsApp session to ONE campaign target.
// All callbacks are server-scoped by the pre-verified target account_id so the customer
// cannot access any other customer's data or run arbitrary SQL/exports.
type CustomerDebtContext struct {
	CampaignID   int64
	CampaignName string
	TargetID     int64
	AccountID    string
	CustomerName string
	Balance      float64
	Currency     string
	Status       string

	GetMyBalance            func() (string, error)
	GetMyMovements          func() (string, error)
	RecordPromise           func(promiseDate, promiseAmount, note string) (string, error)
	RequestStampedStatement func(note string) (string, error)
	RecordDispute           func(reason string) (string, error)
}

func getCustomerSandboxTools() []ToolDefinition {
	return []ToolDefinition{
		{
			Type: "function",
			Function: FunctionSpec{
				Name:        "get_my_balance",
				Description: "جلب الرصيد الحالي المحدّث لحساب هذا العميل فقط.",
				Parameters: map[string]interface{}{
					"type":       "object",
					"properties": map[string]interface{}{},
				},
			},
		},
		{
			Type: "function",
			Function: FunctionSpec{
				Name:        "get_my_recent_movements",
				Description: "جلب ملخص نصي لآخر الحركات والفواتير والسندات الخاصة بحساب هذا العميل فقط للمراجعة النصية معه عبر الواتساب.",
				Parameters: map[string]interface{}{
					"type":       "object",
					"properties": map[string]interface{}{},
				},
			},
		},
		{
			Type: "function",
			Function: FunctionSpec{
				Name:        "record_promise_to_pay",
				Description: "تسجيل وعد العميل بالسداد وإيقاف رسائل المتابعة اليومية له تلقائياً وإرسال إشعار فوري للمدير.",
				Parameters: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"promise_date": map[string]interface{}{
							"type":        "string",
							"description": "تاريخ أو موعد السداد الموعود (مثل: 2026-12-20 أو غداً أو يوم الخميس)",
						},
						"promise_amount": map[string]interface{}{
							"type":        "string",
							"description": "المبلغ الموعود سداده (اختياري، أو المبلغ الكامل)",
						},
						"note": map[string]interface{}{
							"type":        "string",
							"description": "ملخص وعد العميل أو ملاحظاته",
						},
					},
					"required": []string{"promise_date", "note"},
				},
			},
		},
		{
			Type: "function",
			Function: FunctionSpec{
				Name:        "request_official_statement",
				Description: "تسجيل طلب العميل لكشف حساب رسمي وإبلاغ الإدارة لإعداده وتوقيعه وختمه.",
				Parameters: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"note": map[string]interface{}{
							"type":        "string",
							"description": "تفاصيل طلب كشف الحساب أو الفترة المطلوبة",
						},
					},
					"required": []string{"note"},
				},
			},
		},
		{
			Type: "function",
			Function: FunctionSpec{
				Name:        "record_customer_dispute",
				Description: "تسجيل اعتراض أو ملاحظة من العميل على الرصيد أو فاتورة معينة وإشعار الإدارة للمراجعة.",
				Parameters: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"reason": map[string]interface{}{
							"type":        "string",
							"description": "تفاصيل اعتراض العميل أو الفاتورة/السند محل الخلاف",
						},
					},
					"required": []string{"reason"},
				},
			},
		},
	}
}

// ProcessCustomerDebtMessage handles an inbound WhatsApp message from an active debtor
// inside a strict text-only, account-scoped sandbox.
func (a *Agent) ProcessCustomerDebtMessage(sessionID, customerMessage string, cctx CustomerDebtContext) (string, error) {
	cfg := a.GetConfig()
	if strings.TrimSpace(cfg.APIKey) == "" && !cfg.IsLocalEndpoint() {
		return "وصلت رسالتك يا غالي، بس لحظات أراجع موضوعك مع الحسابات وأرد عليك.", nil
	}

	if a.toolCtx != nil && a.toolCtx.MemoryStore != nil {
		_ = a.toolCtx.MemoryStore.AddChatMessage(&memory.ChatMessage{
			SessionID: sessionID,
			Role:      "user",
			Content:   customerMessage,
		})
	}

	var historyMessages []OpenAIMessage
	if a.toolCtx != nil && a.toolCtx.MemoryStore != nil {
		if hist, err := a.toolCtx.MemoryStore.GetChatHistory(sessionID, 10); err == nil {
			for _, h := range hist {
				if h.Role == "user" || h.Role == "assistant" {
					historyMessages = append(historyMessages, OpenAIMessage{
						Role:    h.Role,
						Content: h.Content,
					})
				}
			}
		}
	}

	sysPrompt := fmt.Sprintf(`%s
أنت تتكلم مع العميل عبر الواتساب كموظف بشري حقيقي بأسلوب ودي ومهذب ومختصر. ممنوع تماماً أن تقول «المساعد الذكي» أو «مساعد آلي» أو «روبوت» أو «بوت»؛ وإذا سألك العميل من أنت أو من معي فعرّف بنفسك باسمك ومسمّاك الوظيفي واسم الشركة بحسب هويتك الرسمية أعلاه فقط.

بيانات حساب العميل أمامك (ممنوع كشف أي حساب غيره):
- الاسم: %s
- رقم الحساب: %s
- الرصيد الحالي: %.2f %s
- الحالة: %s

أسلوبك في الكلام (مهم جداً):
- اكتب كأنك موظف حسابات بشري تراسل العميل من جوالك على الواتساب: جمل طبيعية مختصرة (سطر إلى 3 أسطر غالباً)، وبدون رسميات ثقيلة أو مقدمات روبوتية.
- **ممنوع تماماً** طرح قوائم خيارات مرقمة أو نقاط مثل "يمكنك اختيار 1 أو 2" أو "كيف يمكنني خدمتك اليوم؟" أو "أنا مساعد آلي". تفاعل مباشرة مع كلام العميل بشكل طبيعي.
- تعامل نصياً فقط؛ ممنوع إرسال أي ملفات PDF أو Excel أو روابط.

قواعد العمل:
1. لو سأل العميل عن رصيده أو حركاته أو فواتيره: شغّل أداة get_my_balance أو get_my_recent_movements واشرح له الأرقام نصياً ببساطة ووضوح كأنك تراجع معه الدفتر.
2. لو طلب العميل "كشف حساب": شغّل request_official_statement فوراً، واعتذر له بأسلوب بشري لطيف ووضح له إن كشف الحساب الرسمي يرسله له القسم الإداري موقع ومختوم، وإنك بلغت الإدارة يجهزوه له، ولو يحب تراجع معه الأرقام أو آخر الحركات نصياً الآن عادي.
3. لو حدد العميل موعد أو وعد بالسداد (مثلاً: بكرة، يوم الخميس، بداية الشهر، الأسبوع الجاي): شغّل record_promise_to_pay فوراً، واشكره بكلام طبيعي ووضح له إنك سجلت الموعد ووقفت رسائل التذكير.
4. لو اعترض العميل على مبلغ أو قال إنه مسدد: راجع الحركات بأداة get_my_recent_movements، وإذا استمر الاختلاف شغّل record_customer_dispute عشان ترفعها للإدارة وتبلغه إنك رفعتها للمراجعة.
5. لا تذكر أي معلومات تخص عملاء آخرين أو تقنيات أو أدوات خلفية.`,
		a.IdentityPromptBlock(), cctx.CustomerName, cctx.AccountID, cctx.Balance, cctx.Currency, cctx.Status,
	)

	if debtDec, err := a.ClassifyDebtorMessage(context.Background(), customerMessage); err == nil && debtDec != nil {
		sysPrompt += fmt.Sprintf(
			"\n\nتقييم سريع لرسالة العميل (Decision 2): التصنيف=%s (ثقة %.0f%%) | وعد بالسداد=%.0f%% | طلب كشف=%.0f%% | اعتراض=%.0f%%.\nإذا تجاوزت نسبة الوعد أو طلب الكشف أو الاعتراض 70%% وتأكدت من سياق الكلام، استدعِ الأداة المناسبة فوراً.",
			debtDec.Intent, debtDec.Confidence*100, debtDec.HasPaymentPromise*100, debtDec.WantsStatement*100, debtDec.IsDisputing*100,
		)
	}

	messages := []OpenAIMessage{
		{Role: "system", Content: sysPrompt},
	}
	messages = append(messages, historyMessages...)
	if len(messages) == 1 || messages[len(messages)-1].Role != "user" || messages[len(messages)-1].Content != customerMessage {
		messages = append(messages, OpenAIMessage{Role: "user", Content: customerMessage})
	}

	tools := getCustomerSandboxTools()
	baseURL := strings.TrimRight(cfg.BaseURL, "/")
	apiURL := fmt.Sprintf("%s/chat/completions", baseURL)

	var finalAnswer string
	maxIterations := 8

	for i := 0; i < maxIterations; i++ {
		var currentTools []ToolDefinition = tools
		var toolChoice interface{}
		if i == maxIterations-1 {
			currentTools = nil
			toolChoice = "none"
		}

		reqBody := ChatCompletionRequest{
			Model:       cfg.Model,
			Messages:    messages,
			Tools:       currentTools,
			ToolChoice:  toolChoice,
			Temperature: 0.2,
			MaxTokens:   2048,
		}

		callCtx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		respBytes, err := a.callAIWithRetry(callCtx, apiURL, cfg, reqBody)
		cancel()
		if err != nil {
			return "", formatAIError(err)
		}

		var chatResp ChatCompletionResponse
		if err := json.Unmarshal(respBytes, &chatResp); err != nil {
			return "", fmt.Errorf("failed to parse AI response: %w", err)
		}
		if chatResp.Error != nil {
			return "", fmt.Errorf("AI error: %s", chatResp.Error.Message)
		}
		if len(chatResp.Choices) == 0 {
			break
		}

		assistantMsg := chatResp.Choices[0].Message
		toolCalls := assistantMsg.ToolCalls
		if len(toolCalls) == 0 && strings.Contains(assistantMsg.Content, "<｜DSML｜") {
			toolCalls = parseDSMLToolCalls(assistantMsg.Content)
		}

		if len(toolCalls) == 0 {
			candidate := cleanDSML(assistantMsg.Content)
			if strings.TrimSpace(candidate) != "" {
				finalAnswer = candidate
				break
			}
		}

		messages = append(messages, OpenAIMessage{
			Role:         "assistant",
			Content:      assistantMsg.Content,
			ToolCalls:    toolCalls,
			ExtraContent: assistantMsg.ExtraContent,
		})

		for _, tc := range toolCalls {
			var out string
			var execErr error
			switch tc.Function.Name {
			case "get_my_balance":
				if cctx.GetMyBalance != nil {
					out, execErr = cctx.GetMyBalance()
				} else {
					out = fmt.Sprintf("الرصيد المسجل حالياً: %.2f %s", cctx.Balance, cctx.Currency)
				}
			case "get_my_recent_movements":
				if cctx.GetMyMovements != nil {
					out, execErr = cctx.GetMyMovements()
				} else {
					out = "تفاصيل الحركات غير متوفرة حالياً في النظام النصي، يرجى مراجعة الإدارة."
				}
			case "record_promise_to_pay":
				var args struct {
					PromiseDate   string `json:"promise_date"`
					PromiseAmount string `json:"promise_amount"`
					Note          string `json:"note"`
				}
				_ = json.Unmarshal([]byte(tc.Function.Arguments), &args)
				if cctx.RecordPromise != nil {
					out, execErr = cctx.RecordPromise(args.PromiseDate, args.PromiseAmount, args.Note)
				} else {
					out = "تم تسجيل وعد السداد."
				}
			case "request_official_statement":
				var args struct {
					Note string `json:"note"`
				}
				_ = json.Unmarshal([]byte(tc.Function.Arguments), &args)
				if cctx.RequestStampedStatement != nil {
					out, execErr = cctx.RequestStampedStatement(args.Note)
				} else {
					out = "تم تسجيل طلب كشف الحساب الرسمي لإبلاغ الإدارة."
				}
			case "record_customer_dispute":
				var args struct {
					Reason string `json:"reason"`
				}
				_ = json.Unmarshal([]byte(tc.Function.Arguments), &args)
				if cctx.RecordDispute != nil {
					out, execErr = cctx.RecordDispute(args.Reason)
				} else {
					out = "تم تسجيل الاعتراض وإحالته للإدارة."
				}
			default:
				execErr = fmt.Errorf("tool %s is not permitted in customer mode", tc.Function.Name)
			}

			if execErr != nil {
				out = fmt.Sprintf("خطأ: %v", execErr)
			}

			messages = append(messages, OpenAIMessage{
				Role:       "tool",
				Name:       tc.Function.Name,
				ToolCallID: tc.ID,
				Content:    out,
			})
		}
	}

	if strings.TrimSpace(finalAnswer) == "" {
		finalAnswer = "حياك الله، وصلت رسالتك وجاري مراجعتها الآن."
	}

	if a.toolCtx != nil && a.toolCtx.MemoryStore != nil {
		_ = a.toolCtx.MemoryStore.AddChatMessage(&memory.ChatMessage{
			SessionID: sessionID,
			Role:      "assistant",
			Content:   finalAnswer,
		})
	}
	return finalAnswer, nil
}
