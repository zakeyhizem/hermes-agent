package agent

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDecisionRouterAndDebtorClassifier(t *testing.T) {
	var capturedKey string
	var capturedReq DecisionRequest

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req DecisionRequest
		capturedKey = r.Header.Get("x-goog-api-key")
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("failed to decode DecisionRequest: %v", err)
		}
		capturedReq = req

		resp := map[string]interface{}{
			"answers": map[string]interface{}{},
		}
		if _, isRoute := req.Questions["intent"]; isRoute {
			resp["answers"] = map[string]interface{}{
				"intent": map[string]interface{}{
					"type":       "choice",
					"choice":     "complex_analysis",
					"confidence": 0.92,
				},
				"needs_database": map[string]interface{}{
					"type":       "noul",
					"noul":       0.96,
					"confidence": 0.96,
				},
				"needs_strong_model": map[string]interface{}{
					"type":       "noul",
					"noul":       0.84,
					"confidence": 0.84,
				},
			}
		} else if _, isDebt := req.Questions["customer_intent"]; isDebt {
			resp["answers"] = map[string]interface{}{
				"customer_intent": map[string]interface{}{
					"type":       "choice",
					"choice":     "promise_to_pay",
					"confidence": 0.94,
				},
				"has_payment_promise": map[string]interface{}{
					"type":       "noul",
					"noul":       0.93,
					"confidence": 0.93,
				},
				"wants_official_statement": map[string]interface{}{
					"type":       "noul",
					"noul":       0.04,
					"confidence": 0.96,
				},
				"is_disputing": map[string]interface{}{
					"type":       "noul",
					"noul":       0.02,
					"confidence": 0.98,
				},
			}
		} else {
			resp["answers"] = map[string]interface{}{
				"needs_db": map[string]interface{}{
					"type":       "noul",
					"noul":       0.91,
					"confidence": 0.91,
				},
			}
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer srv.Close()

	ag := NewAgent(&ToolContext{})
	ag.SetConfig(AIConfig{
		Provider:            "gemini",
		APIKey:              "AIzaSharedTestKey",
		Model:               "gemini-3.5-flash-lite",
		ComplexModel:        "gemini-3.5-flash",
		DecisionEnabled:     true,
		DecisionModel:       "gemini-decision-2",
		DecisionEndpoint:    srv.URL,
		AutoEscalateComplex: true,
		ClassifyDebtReplies: true,
	})

	route, err := ag.RouteUserMessage(context.Background(), "حلل لي مقارنة مبيعات الفروع مع المرتجعات والمقبوضات")
	if err != nil {
		t.Fatalf("RouteUserMessage failed: %v", err)
	}
	if capturedKey != "AIzaSharedTestKey" || capturedReq.Model != "gemini-decision-2" {
		t.Fatalf("unexpected header/model: key=%q model=%q", capturedKey, capturedReq.Model)
	}
	if route == nil || route.Intent != "complex_analysis" || route.NeedsStrongModel < 0.8 {
		t.Fatalf("unexpected RouteDecision: %+v", route)
	}

	debtDec, err := ag.ClassifyDebtorMessage(context.Background(), "إن شاء الله بسدد لكم بكرة الصباح 5000")
	if err != nil {
		t.Fatalf("ClassifyDebtorMessage failed: %v", err)
	}
	if debtDec == nil || debtDec.Intent != "promise_to_pay" || debtDec.HasPaymentPromise < 0.9 {
		t.Fatalf("unexpected DebtorIntentDecision: %+v", debtDec)
	}

	msg, err := ag.TestDecisionConfig(ag.GetConfig())
	if err != nil || !strings.Contains(msg, "gemini-decision-2") {
		t.Fatalf("TestDecisionConfig unexpected: msg=%q err=%v", msg, err)
	}
}
