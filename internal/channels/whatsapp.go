package channels

import (
	"context"
	"database/sql"
	"encoding/base64"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/skip2/go-qrcode"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/store/sqlstore"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	waLog "go.mau.fi/whatsmeow/util/log"
	"google.golang.org/protobuf/proto"
	_ "modernc.org/sqlite"
)

type WhatsAppStatus string

const (
	StatusDisconnected WhatsAppStatus = "disconnected"
	StatusConnecting   WhatsAppStatus = "connecting"
	StatusQRReady      WhatsAppStatus = "qr_ready"
	StatusLoggedIn     WhatsAppStatus = "logged_in"
)

type MessageHandler func(senderPhone string, messageText string) string

type waBatchMeta struct {
	chatJID         types.JID
	senderPhone     string
	inboundWasVoice bool
}

type WhatsAppManager struct {
	mu               sync.RWMutex
	client           *whatsmeow.Client
	container        *sqlstore.Container
	db               *sql.DB
	status           WhatsAppStatus
	qrCodeDataURL    string
	handler          MessageHandler
	filter           func(senderPhone string) bool
	debounceCheck    func(senderPhone string) time.Duration
	onStatusChange   func(status WhatsAppStatus, qrURL string)
	transcriber      func(ctx context.Context, data []byte, mimeType string) (string, error)
	imageAnalyzer    func(ctx context.Context, data []byte, mimeType, caption string) (string, error)
	voiceReplyConfig func() (mode string, voiceName string, ttsModel string)
	ttsSynthesizer   func(ctx context.Context, text, voiceName, ttsModel string) ([]byte, int, error)
	dbPath           string
	ctx              context.Context
	cancel           context.CancelFunc
	sentMsgIDs       sync.Map
	batcher          *MessageBatcher
	batchMeta        map[string]waBatchMeta
}

func NewWhatsAppManager(dbPath string) (*WhatsAppManager, error) {
	ctx, cancel := context.WithCancel(context.Background())
	wm := &WhatsAppManager{
		dbPath:    dbPath,
		status:    StatusDisconnected,
		ctx:       ctx,
		cancel:    cancel,
		batchMeta: make(map[string]waBatchMeta),
	}
	wm.batcher = NewMessageBatcher(25*time.Second, func(key string, msgs []string) {
		wm.mu.RLock()
		meta, ok := wm.batchMeta[key]
		wm.mu.RUnlock()
		if !ok || len(msgs) == 0 {
			return
		}
		combined := strings.Join(msgs, "\n")
		log.Printf("[WhatsApp] Processing %d batched message(s) from %s (voice=%v)", len(msgs), meta.senderPhone, meta.inboundWasVoice)
		wm.processAndReply(meta.chatJID, meta.senderPhone, combined, 2*time.Second, meta.inboundWasVoice)
	})
	return wm, nil
}

func (wm *WhatsAppManager) SetHandler(h MessageHandler) {
	wm.mu.Lock()
	defer wm.mu.Unlock()
	wm.handler = h
}

func (wm *WhatsAppManager) SetFilter(f func(senderPhone string) bool) {
	wm.mu.Lock()
	defer wm.mu.Unlock()
	wm.filter = f
}

func (wm *WhatsAppManager) SetDebounceCheck(fn func(senderPhone string) time.Duration) {
	wm.mu.Lock()
	defer wm.mu.Unlock()
	wm.debounceCheck = fn
}

func (wm *WhatsAppManager) SetAudioTranscriber(fn func(ctx context.Context, data []byte, mimeType string) (string, error)) {
	wm.mu.Lock()
	defer wm.mu.Unlock()
	wm.transcriber = fn
}

func (wm *WhatsAppManager) SetImageAnalyzer(fn func(ctx context.Context, data []byte, mimeType, caption string) (string, error)) {
	wm.mu.Lock()
	defer wm.mu.Unlock()
	wm.imageAnalyzer = fn
}

func (wm *WhatsAppManager) SetVoiceReplyConfig(fn func() (mode string, voiceName string, ttsModel string)) {
	wm.mu.Lock()
	defer wm.mu.Unlock()
	wm.voiceReplyConfig = fn
}

func (wm *WhatsAppManager) SetTTSSynthesizer(fn func(ctx context.Context, text, voiceName, ttsModel string) ([]byte, int, error)) {
	wm.mu.Lock()
	defer wm.mu.Unlock()
	wm.ttsSynthesizer = fn
}

func (wm *WhatsAppManager) SetOnStatusChange(cb func(status WhatsAppStatus, qrURL string)) {
	wm.mu.Lock()
	defer wm.mu.Unlock()
	wm.onStatusChange = cb
}

func (wm *WhatsAppManager) GetStatus() (WhatsAppStatus, string) {
	wm.mu.RLock()
	defer wm.mu.RUnlock()
	return wm.status, wm.qrCodeDataURL
}

// GetConnectedPhone returns the full international number and the local phone number without country code
func (wm *WhatsAppManager) GetConnectedPhone() (full string, local string) {
	wm.mu.RLock()
	defer wm.mu.RUnlock()

	var raw string
	if wm.client != nil && wm.client.Store != nil && wm.client.Store.ID != nil {
		raw = wm.client.Store.ID.User
	} else if wm.container != nil {
		if dev, err := wm.container.GetFirstDevice(context.Background()); err == nil && dev != nil && dev.ID != nil {
			raw = dev.ID.User
		}
	}

	if raw == "" {
		return "", ""
	}

	if idx := strings.Index(raw, ":"); idx != -1 {
		raw = raw[:idx]
	}

	var digits strings.Builder
	for _, r := range raw {
		if r >= '0' && r <= '9' {
			digits.WriteRune(r)
		}
	}
	full = digits.String()
	local = StripCountryCode(full)
	return full, local
}

// StripCountryCode removes common international dialing prefixes to return the local subscriber number
func StripCountryCode(phone string) string {
	phone = strings.TrimPrefix(phone, "+")
	phone = strings.TrimPrefix(phone, "00")

	// 3-digit country codes
	threeDigits := []string{
		"967", "966", "965", "964", "963", "962", "968", "961",
		"971", "970", "972", "973", "974", "975", "976", "977",
		"212", "213", "216", "218", "249", "222", "252", "253",
	}
	for _, cc := range threeDigits {
		if strings.HasPrefix(phone, cc) && len(phone) > len(cc)+4 {
			return strings.TrimPrefix(phone, cc)
		}
	}

	// 2-digit country codes
	twoDigits := []string{"20", "90", "44", "33", "49", "39", "34", "81", "86", "91"}
	for _, cc := range twoDigits {
		if strings.HasPrefix(phone, cc) && len(phone) > len(cc)+4 {
			return strings.TrimPrefix(phone, cc)
		}
	}

	// 1-digit country codes
	oneDigit := []string{"1", "7"}
	for _, cc := range oneDigit {
		if strings.HasPrefix(phone, cc) && len(phone) > len(cc)+5 {
			return strings.TrimPrefix(phone, cc)
		}
	}

	return phone
}

// FormatInternationalPhone normalizes a local or international phone string to E.164 digits
// (without '+'), automatically prepending defaultCountryCode to local subscriber numbers.
func FormatInternationalPhone(rawPhone, defaultCountryCode string) string {
	trimmed := strings.TrimSpace(rawPhone)
	if strings.Contains(trimmed, "@") {
		return trimmed
	}

	explicitIntl := strings.HasPrefix(trimmed, "+")
	var b strings.Builder
	for _, r := range trimmed {
		switch {
		case r >= '0' && r <= '9':
			b.WriteRune(r)
		case r >= '٠' && r <= '٩':
			b.WriteRune('0' + (r - '٠'))
		case r >= '۰' && r <= '۹':
			b.WriteRune('0' + (r - '۰'))
		}
	}
	digits := b.String()
	if strings.HasPrefix(digits, "00") && len(digits) > 4 {
		explicitIntl = true
		digits = strings.TrimPrefix(digits, "00")
	}
	if digits == "" {
		return ""
	}
	if explicitIntl || len(digits) >= 11 {
		return digits
	}
	if defaultCountryCode != "" && !strings.HasPrefix(digits, defaultCountryCode) {
		local := strings.TrimLeft(digits, "0")
		if local != "" {
			return defaultCountryCode + local
		}
	}
	return digits
}

// NormalizeOutboundPhone ensures an outbound WhatsApp number includes the connected account's country code.
func (wm *WhatsAppManager) NormalizeOutboundPhone(phone string) string {
	full, local := wm.GetConnectedPhone()
	cc := ""
	if full != "" && local != "" && len(full) > len(local) && strings.HasSuffix(full, local) {
		cc = strings.TrimSuffix(full, local)
	}
	return FormatInternationalPhone(phone, cc)
}

func (wm *WhatsAppManager) updateStatus(status WhatsAppStatus, qr string) {
	wm.mu.Lock()
	wm.status = status
	wm.qrCodeDataURL = qr
	cb := wm.onStatusChange
	wm.mu.Unlock()

	if cb != nil {
		cb(status, qr)
	}
}

// Start initializes the WhatsApp client and connection
func (wm *WhatsAppManager) Start() error {
	wm.mu.Lock()
	if wm.client != nil && wm.client.IsConnected() {
		wm.mu.Unlock()
		return nil
	}
	// If an existing client/db was open, ensure both are cleanly closed before reopening
	if wm.client != nil {
		wm.client.Disconnect()
		wm.client = nil
	}
	if wm.db != nil {
		_ = wm.db.Close()
		wm.db = nil
	}
	wm.mu.Unlock()

	dsn := fmt.Sprintf("file:%s?_pragma=foreign_keys(1)&_pragma=busy_timeout(15000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)", wm.dbPath)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return fmt.Errorf("failed to open whatsapp sqlite: %w", err)
	}
	db.SetMaxOpenConns(1)

	logger := waLog.Stdout("WhatsApp", "INFO", true)
	container := sqlstore.NewWithDB(db, "sqlite3", logger)
	if err := container.Upgrade(context.Background()); err != nil {
		db.Close()
		return fmt.Errorf("container upgrade failed: %w", err)
	}

	deviceStore, err := container.GetFirstDevice(context.Background())
	if err != nil {
		db.Close()
		return fmt.Errorf("failed to get device: %w", err)
	}

	client := whatsmeow.NewClient(deviceStore, logger)
	client.AddEventHandler(wm.eventHandler)

	wm.mu.Lock()
	wm.db = db
	wm.container = container
	wm.client = client
	wm.mu.Unlock()

	if client.Store.ID == nil {
		// Needs QR scan
		wm.updateStatus(StatusConnecting, "")
		qrChan, _ := client.GetQRChannel(context.Background())
		if err := client.Connect(); err != nil {
			return fmt.Errorf("connect failed: %w", err)
		}

		go func() {
			for evt := range qrChan {
				if evt.Event == "code" {
					// Generate QR Image as Data URL
					pngData, err := qrcode.Encode(evt.Code, qrcode.Medium, 256)
					if err == nil {
						b64 := base64.StdEncoding.EncodeToString(pngData)
						dataURL := "data:image/png;base64," + b64
						wm.updateStatus(StatusQRReady, dataURL)
					}
				} else if evt.Event == "success" {
					wm.updateStatus(StatusLoggedIn, "")
				} else if evt.Event == "timeout" {
					wm.updateStatus(StatusDisconnected, "")
				}
			}
		}()
	} else {
		// Already logged in
		wm.updateStatus(StatusConnecting, "")
		if err := client.Connect(); err != nil {
			return fmt.Errorf("reconnect failed: %w", err)
		}
		wm.updateStatus(StatusLoggedIn, "")
	}

	return nil
}

func (wm *WhatsAppManager) resolvePhoneNumber(info *types.MessageInfo) string {
	// 1. If SenderAlt is a phone number
	if info.SenderAlt.Server == types.DefaultUserServer && info.SenderAlt.User != "" {
		return info.SenderAlt.User
	}
	// 2. If Sender itself is a phone number
	if info.Sender.Server == types.DefaultUserServer && info.Sender.User != "" {
		return info.Sender.User
	}
	// 3. If direct chat is with a phone number
	if !info.IsGroup && info.Chat.Server == types.DefaultUserServer && info.Chat.User != "" {
		return info.Chat.User
	}
	// 4. Try GetAltJID on Device store if available
	wm.mu.RLock()
	client := wm.client
	wm.mu.RUnlock()
	if client != nil && client.Store != nil {
		if alt, err := client.Store.GetAltJID(context.Background(), info.Sender); err == nil && alt.Server == types.DefaultUserServer && alt.User != "" {
			return alt.User
		}
		if alt, err := client.Store.GetAltJID(context.Background(), info.Chat); err == nil && alt.Server == types.DefaultUserServer && alt.User != "" {
			return alt.User
		}
	}
	// 5. Fallback
	if info.Sender.User != "" {
		return info.Sender.User
	}
	return info.Chat.User
}

func (wm *WhatsAppManager) eventHandler(evt interface{}) {
	switch v := evt.(type) {
	case *events.Connected:
		wm.updateStatus(StatusLoggedIn, "")

	case *events.LoggedOut:
		wm.updateStatus(StatusDisconnected, "")

	case *events.Message:
		// Prevent processing bot's own outbound messages
		if _, wasSentByBot := wm.sentMsgIDs.Load(v.Info.ID); wasSentByBot {
			return
		}

		// Handle IsFromMe (e.g. user messaging their own bot from their phone)
		if v.Info.IsFromMe {
			wm.mu.RLock()
			myUser := ""
			if wm.client != nil && wm.client.Store != nil && wm.client.Store.ID != nil {
				myUser = wm.client.Store.ID.User
			}
			wm.mu.RUnlock()

			// If messaging oneself: allow processing!
			// If sending an outbound message to another contact: ignore.
			if myUser == "" || v.Info.Chat.User != myUser {
				return
			}
		}

		senderPhone := wm.resolvePhoneNumber(&v.Info)
		chatJID := v.Info.Chat

		wm.mu.RLock()
		handler := wm.handler
		filter := wm.filter
		debounceCheck := wm.debounceCheck
		client := wm.client
		transcriber := wm.transcriber
		imageAnalyzer := wm.imageAnalyzer
		wm.mu.RUnlock()

		// Silently ignore unknown senders before downloading media, sending typing presence, or calling handler
		if filter != nil && !filter(senderPhone) {
			return
		}
		if handler == nil || client == nil {
			return
		}

		msgText := ""
		inboundWasVoice := false
		quotedText := extractQuotedMessageText(v.Message)
		if v.Message.GetConversation() != "" {
			msgText = v.Message.GetConversation()
		} else if v.Message.GetExtendedTextMessage() != nil {
			msgText = prependQuotedContext(quotedText, v.Message.GetExtendedTextMessage().GetText())
		} else if audioMsg := v.Message.GetAudioMessage(); audioMsg != nil {
			inboundWasVoice = true
			if transcriber == nil {
				log.Printf("[WhatsApp] Inbound audio from %s skipped: no transcriber configured", senderPhone)
				return
			}
			go func() {
				audioBytes, err := client.Download(context.Background(), audioMsg)
				if err != nil {
					log.Printf("[WhatsApp] Failed downloading voice message from %s: %v", senderPhone, err)
					return
				}
				transcript, err := transcriber(context.Background(), audioBytes, audioMsg.GetMimetype())
				if err != nil || strings.TrimSpace(transcript) == "" {
					log.Printf("[WhatsApp] Failed transcribing voice message from %s: %v", senderPhone, err)
					return
				}
				wm.dispatchInboundText(chatJID, senderPhone, prependQuotedContext(quotedText, strings.TrimSpace(transcript)), true, debounceCheck)
			}()
			return
		} else if imgMsg := v.Message.GetImageMessage(); imgMsg != nil {
			caption := strings.TrimSpace(imgMsg.GetCaption())
			if imageAnalyzer == nil {
				if caption == "" {
					return
				}
				msgText = prependQuotedContext(quotedText, caption)
			} else {
				go func() {
					imgBytes, err := client.Download(context.Background(), imgMsg)
					if err != nil {
						log.Printf("[WhatsApp] Failed downloading image from %s: %v", senderPhone, err)
						if caption != "" {
							wm.dispatchInboundText(chatJID, senderPhone, prependQuotedContext(quotedText, caption), false, debounceCheck)
						}
						return
					}
					analysis, err := imageAnalyzer(context.Background(), imgBytes, imgMsg.GetMimetype(), caption)
					if err != nil || strings.TrimSpace(analysis) == "" {
						log.Printf("[WhatsApp] Image analysis fallback for %s: %v", senderPhone, err)
						if caption != "" {
							wm.dispatchInboundText(chatJID, senderPhone, prependQuotedContext(quotedText, caption), false, debounceCheck)
						}
						return
					}
					combined := fmt.Sprintf("[تحليل الصورة المرفقة: %s]", strings.TrimSpace(analysis))
					if caption != "" {
						combined = caption + "\n" + combined
					}
					wm.dispatchInboundText(chatJID, senderPhone, prependQuotedContext(quotedText, combined), false, debounceCheck)
				}()
				return
			}
		}

		if strings.TrimSpace(msgText) == "" {
			return
		}
		wm.dispatchInboundText(chatJID, senderPhone, msgText, inboundWasVoice, debounceCheck)
	}
}

func extractQuotedMessageText(msg *waE2E.Message) string {
	if msg == nil {
		return ""
	}
	var ci *waE2E.ContextInfo
	switch {
	case msg.GetExtendedTextMessage() != nil && msg.GetExtendedTextMessage().GetContextInfo() != nil:
		ci = msg.GetExtendedTextMessage().GetContextInfo()
	case msg.GetAudioMessage() != nil && msg.GetAudioMessage().GetContextInfo() != nil:
		ci = msg.GetAudioMessage().GetContextInfo()
	case msg.GetImageMessage() != nil && msg.GetImageMessage().GetContextInfo() != nil:
		ci = msg.GetImageMessage().GetContextInfo()
	}
	if ci == nil || ci.GetQuotedMessage() == nil {
		return ""
	}
	q := ci.GetQuotedMessage()
	var text string
	switch {
	case strings.TrimSpace(q.GetConversation()) != "":
		text = q.GetConversation()
	case q.GetExtendedTextMessage() != nil && strings.TrimSpace(q.GetExtendedTextMessage().GetText()) != "":
		text = q.GetExtendedTextMessage().GetText()
	case q.GetImageMessage() != nil && strings.TrimSpace(q.GetImageMessage().GetCaption()) != "":
		text = q.GetImageMessage().GetCaption()
	case q.GetDocumentMessage() != nil && strings.TrimSpace(q.GetDocumentMessage().GetCaption()) != "":
		text = q.GetDocumentMessage().GetCaption()
	}
	text = strings.TrimSpace(text)
	if r := []rune(text); len(r) > 800 {
		text = string(r[:800]) + "..."
	}
	return text
}

func prependQuotedContext(quoted, body string) string {
	quoted = strings.TrimSpace(quoted)
	if quoted == "" || strings.TrimSpace(body) == "" {
		return body
	}
	return fmt.Sprintf("[رداً على الرسالة المقتبسة في واتساب:\n%s\n]\n\n%s", quoted, body)
}

func (wm *WhatsAppManager) dispatchInboundText(chatJID types.JID, senderPhone, msgText string, inboundWasVoice bool, debounceCheck func(string) time.Duration) {
	var debounce time.Duration
	if debounceCheck != nil {
		debounce = debounceCheck(senderPhone)
	}
	if debounce > 0 && wm.batcher != nil {
		key := chatJID.String()
		wm.mu.Lock()
		prev := wm.batchMeta[key]
		wm.batchMeta[key] = waBatchMeta{
			chatJID:         chatJID,
			senderPhone:     senderPhone,
			inboundWasVoice: prev.inboundWasVoice || inboundWasVoice,
		}
		wm.mu.Unlock()
		wm.batcher.Enqueue(key, msgText, debounce)
		return
	}
	go wm.processAndReply(chatJID, senderPhone, msgText, 0, inboundWasVoice)
}

func (wm *WhatsAppManager) processAndReply(chatJID types.JID, senderPhone, msgText string, minTypingDelay time.Duration, inboundWasVoice bool) {
	wm.mu.RLock()
	handler := wm.handler
	client := wm.client
	voiceCfgFn := wm.voiceReplyConfig
	ttsFn := wm.ttsSynthesizer
	wm.mu.RUnlock()

	if handler == nil || client == nil {
		return
	}

	replyMode := "text"
	voiceName := "Aoede"
	ttsModel := "gemini-2.5-flash-preview-tts"
	if voiceCfgFn != nil {
		replyMode, voiceName, ttsModel = voiceCfgFn()
	}
	wantVoice := (replyMode == "voice" || (replyMode == "auto" && inboundWasVoice)) && ttsFn != nil

	presenceMedia := types.ChatPresenceMediaText
	if wantVoice {
		presenceMedia = types.ChatPresenceMediaAudio
	}

	// 1. Send composing presence immediately
	typingStart := time.Now()
	_ = client.SendChatPresence(context.Background(), chatJID, types.ChatPresenceComposing, presenceMedia)

	// Keep sending composing presence every 4.5s while processing
	stopTyping := make(chan struct{})
	go func() {
		ticker := time.NewTicker(4500 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-stopTyping:
				return
			case <-ticker.C:
				_ = client.SendChatPresence(context.Background(), chatJID, types.ChatPresenceComposing, presenceMedia)
			}
		}
	}()

	reply := handler(senderPhone, msgText)
	if reply != "" && minTypingDelay > 0 {
		if remaining := minTypingDelay - time.Since(typingStart); remaining > 0 {
			time.Sleep(remaining)
		}
	}

	if reply != "" {
		// 1. Detect any export files from the agent response
		exportFiles := FindExportFiles(reply)

		// 2. Clean unusable localhost export links from text for WhatsApp
		cleanReply := CleanExportLinks(reply)
		formattedReply := FormatForWhatsApp(cleanReply)

		sentVoice := false
		if wantVoice && strings.TrimSpace(cleanReply) != "" {
			if pcm, sr, synErr := ttsFn(context.Background(), cleanReply, voiceName, ttsModel); synErr == nil && len(pcm) > 0 {
				if ogg, secs, wave, encErr := EncodePCMToOggOpus(pcm, sr); encErr == nil {
					if sendErr := wm.SendVoiceNoteToJID(chatJID, ogg, secs, wave); sendErr == nil {
						sentVoice = true
					} else {
						log.Printf("[WhatsApp] Failed to send voice note to %s (falling back to text): %v", chatJID, sendErr)
					}
				} else {
					log.Printf("[WhatsApp] OGG/Opus encode failed (falling back to text): %v", encErr)
				}
			} else if synErr != nil {
				log.Printf("[WhatsApp] TTS synthesis failed (falling back to text): %v", synErr)
			}
		}

		// Only send text message if voice wasn't sent and there is actual descriptive text remaining
		if !sentVoice && strings.TrimSpace(formattedReply) != "" {
			replyMsg := &waE2E.Message{
				Conversation: proto.String(formattedReply),
			}
			resp, err := client.SendMessage(context.Background(), chatJID, replyMsg)
			if err != nil {
				log.Printf("[WhatsApp] Failed to send reply to %s: %v", chatJID, err)
			} else {
				wm.sentMsgIDs.Store(resp.ID, time.Now())
			}
		}

		// 3. Automatically deliver any generated export files directly to the chat
		for _, f := range exportFiles {
			log.Printf("[WhatsApp] Delivering exported file directly to %s: %s", chatJID, f.Path)
			if err := wm.SendDocumentToJID(chatJID, f.Path, f.Title); err != nil {
				log.Printf("[WhatsApp] Failed to send document %s: %v", f.Path, err)
			}
		}
	}

	close(stopTyping)
	_ = client.SendChatPresence(context.Background(), chatJID, types.ChatPresencePaused, presenceMedia)
}

// SendVoiceNoteToJID uploads and sends an OGG/Opus push-to-talk voice note with waveform.
func (wm *WhatsAppManager) SendVoiceNoteToJID(chatJID types.JID, oggBytes []byte, durationSec uint32, waveform []byte) error {
	wm.mu.RLock()
	client := wm.client
	wm.mu.RUnlock()

	if client == nil || !client.IsConnected() {
		return fmt.Errorf("whatsapp is not connected")
	}

	uploaded, err := client.Upload(context.Background(), oggBytes, whatsmeow.MediaAudio)
	if err != nil {
		return fmt.Errorf("failed to upload audio: %w", err)
	}

	msg := &waE2E.Message{
		AudioMessage: &waE2E.AudioMessage{
			URL:           proto.String(uploaded.URL),
			DirectPath:    proto.String(uploaded.DirectPath),
			MediaKey:      uploaded.MediaKey,
			Mimetype:      proto.String("audio/ogg; codecs=opus"),
			FileSHA256:    uploaded.FileSHA256,
			FileEncSHA256: uploaded.FileEncSHA256,
			FileLength:    proto.Uint64(uploaded.FileLength),
			Seconds:       proto.Uint32(durationSec),
			PTT:           proto.Bool(true),
			Waveform:      waveform,
		},
	}

	resp, err := client.SendMessage(context.Background(), chatJID, msg)
	if err != nil {
		return err
	}
	wm.sentMsgIDs.Store(resp.ID, time.Now())
	return nil
}

// SendDocumentToJID sends a native file document to a WhatsApp chat JID
func (wm *WhatsAppManager) SendDocumentToJID(chatJID types.JID, filePath string, fileName string) error {
	wm.mu.RLock()
	client := wm.client
	wm.mu.RUnlock()

	if client == nil || !client.IsConnected() {
		return fmt.Errorf("whatsapp is not connected")
	}

	data, err := os.ReadFile(filePath)
	if err != nil {
		return fmt.Errorf("failed to read file '%s': %w", filePath, err)
	}

	mimeType := "application/octet-stream"
	ext := strings.ToLower(filepath.Ext(filePath))
	switch ext {
	case ".pdf":
		mimeType = "application/pdf"
	case ".xlsx":
		mimeType = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	case ".xls":
		mimeType = "application/vnd.ms-excel"
	case ".csv":
		mimeType = "text/csv"
	}

	resp, err := client.Upload(context.Background(), data, whatsmeow.MediaDocument)
	if err != nil {
		return fmt.Errorf("failed to upload document to whatsapp: %w", err)
	}

	if fileName == "" {
		fileName = filepath.Base(filePath)
	}
	if !strings.Contains(fileName, ".") {
		fileName += ext
	}

	docMsg := &waE2E.DocumentMessage{
		Title:         proto.String(fileName),
		FileName:      proto.String(fileName),
		Mimetype:      proto.String(mimeType),
		URL:           &resp.URL,
		DirectPath:    &resp.DirectPath,
		MediaKey:      resp.MediaKey,
		FileEncSHA256: resp.FileEncSHA256,
		FileSHA256:    resp.FileSHA256,
		FileLength:    &resp.FileLength,
	}

	res, err := client.SendMessage(context.Background(), chatJID, &waE2E.Message{
		DocumentMessage: docMsg,
	})
	if err == nil {
		wm.sentMsgIDs.Store(res.ID, time.Now())
	}
	return err
}

// SendDocument sends a native file document to a phone number or JID
func (wm *WhatsAppManager) SendDocument(phoneOrJID string, filePath string, fileName string) error {
	phoneOrJID = wm.NormalizeOutboundPhone(phoneOrJID)

	var recipient types.JID
	if strings.Contains(phoneOrJID, "@") {
		var err error
		recipient, err = types.ParseJID(phoneOrJID)
		if err != nil {
			recipient = types.NewJID(phoneOrJID, types.DefaultUserServer)
		}
	} else {
		recipient = types.NewJID(phoneOrJID, types.DefaultUserServer)
	}

	return wm.SendDocumentToJID(recipient, filePath, fileName)
}

// SendMessage sends a text message to a phone number or JID
func (wm *WhatsAppManager) SendMessage(phone string, text string) error {
	wm.mu.RLock()
	client := wm.client
	wm.mu.RUnlock()

	if client == nil || !client.IsConnected() {
		return fmt.Errorf("whatsapp is not connected")
	}

	rawPhone := phone
	phone = wm.NormalizeOutboundPhone(phone)
	if phone == "" {
		return fmt.Errorf("invalid destination phone number")
	}

	var recipient types.JID
	if strings.Contains(phone, "@") {
		var err error
		recipient, err = types.ParseJID(phone)
		if err != nil {
			recipient = types.NewJID(phone, types.DefaultUserServer)
		}
	} else {
		recipient = types.NewJID(phone, types.DefaultUserServer)
	}

	msg := &waE2E.Message{
		Conversation: proto.String(FormatForWhatsApp(text)),
	}

	var resp whatsmeow.SendResponse
	var err error
	for attempt := 0; attempt < 3; attempt++ {
		resp, err = client.SendMessage(context.Background(), recipient, msg)
		if err == nil {
			wm.sentMsgIDs.Store(resp.ID, time.Now())
			return nil
		}
		errMsg := err.Error()
		if !strings.Contains(errMsg, "database is locked") && !strings.Contains(errMsg, "SQLITE_BUSY") {
			break
		}
		time.Sleep(1500 * time.Millisecond)
	}
	log.Printf("[WhatsApp] SendMessage to %s (raw=%s) failed: %v", recipient.String(), rawPhone, err)
	return err
}

// Logout unlinks the current device
func (wm *WhatsAppManager) Logout() error {
	wm.mu.Lock()
	defer wm.mu.Unlock()

	if wm.client != nil {
		err := wm.client.Logout(context.Background())
		wm.client.Disconnect()
		wm.status = StatusDisconnected
		wm.qrCodeDataURL = ""
		return err
	}
	return nil
}

// Disconnect gracefully disconnects
func (wm *WhatsAppManager) Disconnect() {
	if wm.batcher != nil {
		wm.batcher.Clear()
	}

	wm.mu.Lock()
	defer wm.mu.Unlock()

	if wm.client != nil {
		wm.client.Disconnect()
		wm.status = StatusDisconnected
	}
}

// CleanAndReset removes whatsapp local store so new QR can be requested
func (wm *WhatsAppManager) ResetStore() error {
	wm.Disconnect()
	wm.mu.Lock()
	if wm.db != nil {
		_ = wm.db.Close()
		wm.db = nil
	}
	wm.container = nil
	wm.client = nil
	dbPath := wm.dbPath
	wm.mu.Unlock()

	_ = os.Remove(dbPath + "-wal")
	_ = os.Remove(dbPath + "-shm")
	return os.Remove(dbPath)
}
