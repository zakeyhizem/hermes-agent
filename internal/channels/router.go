package channels

import (
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"time"

	"hermes-agent/internal/agent"
	"hermes-agent/internal/memory"
)

// DebtorInboundDebounce waits briefly after the last message from a debtor
// so consecutive messages are collected into one natural reply.
const DebtorInboundDebounce = 7 * time.Second

type DebtInboundHandler interface {
	HandleInboundDebtCustomer(senderPhone, text string) (handled bool, reply string)
	HasActiveDebtCustomer(senderPhone string) bool
}

type Router struct {
	store       *memory.LocalStore
	whatsapp    *WhatsAppManager
	telegram    *TelegramManager
	agent       *agent.Agent
	debtHandler DebtInboundHandler
}

func (r *Router) SetDebtHandler(h DebtInboundHandler) {
	r.debtHandler = h
}

// IsWhatsAppSenderAccepted returns true only for whitelisted admins or active debt campaign customers.
func (r *Router) IsWhatsAppSenderAccepted(senderPhone string) bool {
	if r.store != nil {
		if allowed, err := r.store.IsAllowed("whatsapp", senderPhone); err == nil && allowed {
			return true
		}
	}
	if r.debtHandler != nil && r.debtHandler.HasActiveDebtCustomer(senderPhone) {
		return true
	}
	return false
}

// GetWhatsAppDebounce returns the inbound batching window for a sender.
// Whitelisted admins receive instant responses (0); active debtors are debounced
// so consecutive rapid messages are batched together.
func (r *Router) GetWhatsAppDebounce(senderPhone string) time.Duration {
	if r.store != nil {
		if allowed, err := r.store.IsAllowed("whatsapp", senderPhone); err == nil && allowed {
			return 0
		}
	}
	if r.debtHandler != nil && r.debtHandler.HasActiveDebtCustomer(senderPhone) {
		return DebtorInboundDebounce
	}
	return 0
}

func NewRouter(store *memory.LocalStore, wa *WhatsAppManager, tg *TelegramManager, ag *agent.Agent) *Router {
	r := &Router{
		store:    store,
		whatsapp: wa,
		telegram: tg,
		agent:    ag,
	}

	// Wire incoming handlers
	if wa != nil {
		wa.SetFilter(func(senderPhone string) bool {
			return r.IsWhatsAppSenderAccepted(senderPhone)
		})
		wa.SetDebounceCheck(r.GetWhatsAppDebounce)
		wa.SetHandler(func(senderPhone, messageText string) string {
			return r.HandleInbound("whatsapp", senderPhone, messageText)
		})
		if ag != nil {
			wa.SetAudioTranscriber(ag.TranscribeAudio)
			wa.SetImageAnalyzer(ag.AnalyzeImage)
			wa.SetTTSSynthesizer(ag.SynthesizeSpeechPCM)
			wa.SetVoiceReplyConfig(func() (string, string, string) {
				mode := "auto"
				voiceName := "Aoede"
				ttsModel := "gemini-2.5-flash-preview-tts"
				if store != nil {
					if raw, err := store.GetSetting("voice_live_config"); err == nil && strings.TrimSpace(raw) != "" {
						var vcfg struct {
							VoiceName         string `json:"voice_name"`
							WhatsAppReplyMode string `json:"whatsapp_reply_mode"`
							WhatsAppTTSModel  string `json:"whatsapp_tts_model"`
						}
						if json.Unmarshal([]byte(raw), &vcfg) == nil {
							if strings.TrimSpace(vcfg.WhatsAppReplyMode) != "" {
								mode = strings.TrimSpace(vcfg.WhatsAppReplyMode)
							}
							if strings.TrimSpace(vcfg.VoiceName) != "" {
								voiceName = strings.TrimSpace(vcfg.VoiceName)
							}
							if strings.TrimSpace(vcfg.WhatsAppTTSModel) != "" {
								ttsModel = strings.TrimSpace(vcfg.WhatsAppTTSModel)
							}
						}
					}
				}
				return mode, voiceName, ttsModel
			})
		}
	}

	if tg != nil {
		tg.SetHandler(func(senderID, messageText string) string {
			return r.HandleInbound("telegram", senderID, messageText)
		})
	}

	return r
}

func (r *Router) HandleInbound(channel, sender, text string) string {
	log.Printf("[%s] Incoming message from %s: %s", channel, sender, text)

	// Check Whitelist
	allowed, err := r.store.IsAllowed(channel, sender)
	if err != nil {
		log.Printf("Whitelist check error: %v", err)
	}
	if !allowed {
		if channel == "whatsapp" && r.debtHandler != nil {
			if handled, reply := r.debtHandler.HandleInboundDebtCustomer(sender, text); handled {
				return reply
			}
		}
		// Remain completely silent for unknown/non-tracked WhatsApp numbers
		if channel == "whatsapp" {
			return ""
		}
		return "⚠️ عذراً، هذا المعرف غير مصرح له بالتواصل مع النظام."
	}

	sessionID := fmt.Sprintf("%s:%s", channel, sender)
	
	// Get authorized user name/label if registered
	label, _ := r.store.GetWhitelistLabel(channel, sender)

	trimmed := strings.TrimSpace(text)
	cmd := strings.ToLower(trimmed)

	// Built-in Telegram & WhatsApp Bot Commands
	switch {
	case cmd == "/new" || cmd == "/start" || trimmed == "جديد":
		_ = r.store.ClearChatHistory(sessionID)
		greetingName := "عزيزي المستخدم"
		if label != "" {
			greetingName = label
		}
		return fmt.Sprintf("✨ مرحباً بك %s، تم بدء محادثة جديدة بنجاح، كيف يمكنني مساعدتك اليوم؟", greetingName)

	case cmd == "/delete" || cmd == "/clear" || trimmed == "حذف" || trimmed == "مسح":
		_ = r.store.ClearChatHistory(sessionID)
		return "🗑️ تم مسح وحذف سجل هذه المحادثة بالكامل بنجاح.\n\nيمكنك الآن إرسال أي استفسار جديد لبدء محادثة نظيفة."

	case cmd == "/last" || cmd == "/result" || trimmed == "اخر نتيجة" || trimmed == "آخر نتيجة" || trimmed == "النتيجة":
		history, err := r.store.GetChatHistory(sessionID, 15)
		if err == nil && len(history) > 0 {
			for i := len(history) - 1; i >= 0; i-- {
				if history[i].Role == "assistant" && history[i].Content != "" {
					return fmt.Sprintf("📊 *آخر نتيجة مسجلة في المحادثة:*\n\n%s", history[i].Content)
				}
			}
		}
		return "ℹ️ لا توجد نتائج سابقة مسجلة في هذه الجلسة حتى الآن."

	case cmd == "/help" || cmd == "/commands" || trimmed == "اوامر" || trimmed == "أوامر" || trimmed == "مساعدة":
		return "🤖 *قائمة أوامر وكيل Orvio AI للتحكم:*\n\n" +
			"• */new* أو *جديد* : بدء محادثة جديدة وتصفير السياق\n" +
			"• */clear* أو */delete* أو *حذف* : مسح سجل المحادثة الحالي بالكامل\n" +
			"• */last* أو *اخر نتيجة* : إعادة إرسال آخر نتيجة أو تقرير تم استخراجه\n" +
			"• */help* أو *اوامر* : عرض قائمة الأوامر هذه\n\n" +
			"💡 أو يمكنك كتابة سؤالك مباشرة بأي صيغة وسيقوم Orvio AI بالبحث والاستعلام من قاعدة البيانات فوراً!"
	}

	promptMessage := text
	if label != "" {
		promptMessage = fmt.Sprintf("[المستخدم المعتمد: %s]\n\n%s", label, text)
	}
	if channel == "whatsapp" {
		promptMessage += "\n\n[تنبيه: الرد سيُرسل عبر WhatsApp. تكلم بأسلوب بشري طبيعي ومختصر كموظف محترف بدون جداول، بدون مقدمات ترحيبية آلية، وبدون طرح قوائم خيارات مرقمة إلا إذا طُلب منك. في حال تصدير ملف أو كشف حساب، سيتم تسليمه للمستخدم كملف ومستند أصلي في المحادثة مباشرة، فلا تضع أي روابط تنزيل في النص. مهم جداً: إذا طلب منك المدير إبلاغ عميل أو الرد عليه (مثل: «قوله ...» أو «رد عليه ...» أو «بلغه ...» أو بالرد على إشعار عميل)، فلا ترد على المدير بصفته العميل؛ بل استخرج رقم العميل من الإشعار/الرسالة المقتبسة أو قاعدة البيانات واستدعِ أداة send_whatsapp_alert فوراً برسالة مهذبة موجهة للعميل مباشرة، ثم أكّد للمدير أنه تم الإرسال مع عرض نص الرسالة]."
	} else if channel == "telegram" {
		promptMessage += "\n\n[تنبيه: الرد سيُعرض عبر Telegram. في حال تصدير ملف أو كشف حساب، سيتم تسليمه للمستخدم كملف ومستند أصلي في المحادثة مباشرة، فلا تضع أي روابط تنزيل أو روابط محلية في النص مطلقاً]."
	}

	reply, _, err := r.agent.ProcessMessage(sessionID, promptMessage, nil)
	if err != nil {
		log.Printf("Agent process error: %v", err)
		return fmt.Sprintf("حدث خطأ أثناء معالجة طلبك: %v", err)
	}

	return reply
}

// ChannelSender interface implementation
func (r *Router) SendWhatsApp(phone, message string) error {
	if r.whatsapp == nil {
		return fmt.Errorf("whatsapp service not available")
	}
	exportFiles := FindExportFiles(message)
	cleanMsg := CleanExportLinks(message)
	var err error
	if strings.TrimSpace(cleanMsg) != "" {
		err = r.whatsapp.SendMessage(phone, cleanMsg)
	}
	for _, f := range exportFiles {
		_ = r.whatsapp.SendDocument(phone, f.Path, f.Title)
	}
	return err
}

func (r *Router) SendTelegram(chatID, message string) error {
	if r.telegram == nil {
		return fmt.Errorf("telegram service not available")
	}
	exportFiles := FindExportFiles(message)
	cleanMsg := CleanExportLinks(message)
	var err error
	if strings.TrimSpace(cleanMsg) != "" {
		err = r.telegram.SendMessage(chatID, cleanMsg)
	}
	for _, f := range exportFiles {
		_ = r.telegram.SendDocument(chatID, f.Path, f.Title)
	}
	return err
}
