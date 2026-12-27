package agent

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const geminiV1BetaBase = "https://generativelanguage.googleapis.com/v1beta"

func resolveGeminiGenerateModel(cfg AIConfig) string {
	m := strings.TrimSpace(cfg.Model)
	if strings.ToLower(cfg.Provider) == "gemini" && m != "" && !strings.Contains(strings.ToLower(m), "tts") {
		return strings.TrimPrefix(m, "models/")
	}
	return "gemini-3.5-flash-lite"
}

func (a *Agent) callGeminiGenerateContent(ctx context.Context, model, apiKey string, reqBody map[string]interface{}) (map[string]interface{}, error) {
	if strings.TrimSpace(apiKey) == "" {
		return nil, fmt.Errorf("مفتاح Google Gemini API غير متوفر")
	}
	m := strings.TrimPrefix(strings.TrimSpace(model), "models/")
	if m == "" {
		m = "gemini-3.5-flash-lite"
	}
	endpoint := fmt.Sprintf("%s/models/%s:generateContent", geminiV1BetaBase, m)

	bodyBytes, err := json.Marshal(reqBody)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-goog-api-key", strings.TrimSpace(apiKey))

	client := a.httpClient
	if client == nil {
		client = &http.Client{Timeout: 35 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 20<<20))
	if err != nil {
		return nil, err
	}

	var parsed map[string]interface{}
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &parsed)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	return parsed, nil
}

func extractGeminiTextFromResponse(parsed map[string]interface{}) string {
	candidates, ok := parsed["candidates"].([]interface{})
	if !ok || len(candidates) == 0 {
		return ""
	}
	c0, ok := candidates[0].(map[string]interface{})
	if !ok {
		return ""
	}
	content, ok := c0["content"].(map[string]interface{})
	if !ok {
		return ""
	}
	parts, ok := content["parts"].([]interface{})
	if !ok {
		return ""
	}
	var out strings.Builder
	for _, p := range parts {
		pm, ok := p.(map[string]interface{})
		if !ok {
			continue
		}
		if txt, ok := pm["text"].(string); ok && txt != "" {
			if out.Len() > 0 {
				out.WriteByte('\n')
			}
			out.WriteString(txt)
		}
	}
	return strings.TrimSpace(out.String())
}

// TranscribeAudio converts an inbound voice note (e.g. audio/ogg, audio/mp4, audio/mpeg) into clean text via Gemini.
func (a *Agent) TranscribeAudio(ctx context.Context, audioBytes []byte, mimeType string) (string, error) {
	if len(audioBytes) == 0 {
		return "", fmt.Errorf("empty audio payload")
	}
	cfg := a.GetConfig()
	if strings.TrimSpace(mimeType) == "" {
		mimeType = "audio/ogg"
	}
	if idx := strings.Index(mimeType, ";"); idx != -1 {
		mimeType = strings.TrimSpace(mimeType[:idx])
	}

	reqBody := map[string]interface{}{
		"contents": []map[string]interface{}{
			{
				"parts": []map[string]interface{}{
					{
						"text": "استمع إلى هذه الرسالة الصوتية واكتب تفريغاً نصياً دقيقاً وواضحاً لما قيل فيها بالضبط بنفس اللغة (العربية غالباً) بدون أي مقدمات أو تعليقات إضافية منك.",
					},
					{
						"inlineData": map[string]string{
							"mimeType": mimeType,
							"data":     base64.StdEncoding.EncodeToString(audioBytes),
						},
					},
				},
			},
		},
		"generationConfig": map[string]interface{}{
			"temperature": 0.1,
		},
	}

	callCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	parsed, err := a.callGeminiGenerateContent(callCtx, resolveGeminiGenerateModel(cfg), cfg.ResolveGeminiAPIKey(), reqBody)
	if err != nil {
		return "", err
	}
	txt := extractGeminiTextFromResponse(parsed)
	if txt == "" {
		return "", fmt.Errorf("لم يتم التعرف على كلام واضح في الرسالة الصوتية")
	}
	return txt, nil
}

// AnalyzeImage inspects an inbound WhatsApp image + optional caption and returns structured context for the agent.
func (a *Agent) AnalyzeImage(ctx context.Context, imageBytes []byte, mimeType, caption string) (string, error) {
	if len(imageBytes) == 0 {
		return "", fmt.Errorf("empty image payload")
	}
	cfg := a.GetConfig()
	if strings.TrimSpace(mimeType) == "" {
		mimeType = "image/jpeg"
	}

	instruction := "حلل هذه الصورة بدقة باللغة العربية (إن كانت إيصالاً أو فاتورة أو سند تحويل أو منتجاً أو لقطة شاشة لمحادثة/حساب، استخرج كافة الأسماء والأرقام والمبالغ والتفاصيل الظاهرة بوضوح وإيجاز)."
	if strings.TrimSpace(caption) != "" {
		instruction += "\nتعليق المرسل مع الصورة: " + strings.TrimSpace(caption)
	}

	reqBody := map[string]interface{}{
		"contents": []map[string]interface{}{
			{
				"parts": []map[string]interface{}{
					{"text": instruction},
					{
						"inlineData": map[string]string{
							"mimeType": mimeType,
							"data":     base64.StdEncoding.EncodeToString(imageBytes),
						},
					},
				},
			},
		},
		"generationConfig": map[string]interface{}{
			"temperature": 0.1,
		},
	}

	callCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	parsed, err := a.callGeminiGenerateContent(callCtx, resolveGeminiGenerateModel(cfg), cfg.ResolveGeminiAPIKey(), reqBody)
	if err != nil {
		return "", err
	}
	return extractGeminiTextFromResponse(parsed), nil
}

// CleanTextForWhatsAppSpeech strips markdown, code fences, and long tables so TTS sounds natural.
func CleanTextForWhatsAppSpeech(text string) string {
	s := strings.ReplaceAll(text, "\r\n", "\n")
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
		s = s[:start] + " " + s[start+3+end+3:]
	}
	s = strings.NewReplacer("**", "", "__", "", "###", "", "##", "", "`", "", "*", "", "|", "،").Replace(s)
	for strings.Contains(s, "  ") {
		s = strings.ReplaceAll(s, "  ", " ")
	}
	for strings.Contains(s, "\n\n\n") {
		s = strings.ReplaceAll(s, "\n\n\n", "\n\n")
	}
	s = strings.TrimSpace(s)
	if runes := []rune(s); len(runes) > 1500 {
		s = strings.TrimSpace(string(runes[:1500])) + "."
	}
	return s
}

// SynthesizeSpeechPCM generates 24kHz mono PCM16 audio bytes using Google Gemini TTS.
func (a *Agent) SynthesizeSpeechPCM(ctx context.Context, text, voiceName, ttsModel string) ([]byte, int, error) {
	cfg := a.GetConfig()
	geminiKey := cfg.ResolveGeminiAPIKey()
	if geminiKey == "" {
		return nil, 0, fmt.Errorf("مفتاح Google Gemini API غير متوفر")
	}
	cleanText := CleanTextForWhatsAppSpeech(text)
	if cleanText == "" {
		return nil, 0, fmt.Errorf("empty speech text")
	}
	if strings.TrimSpace(voiceName) == "" {
		voiceName = "Aoede"
	}

	modelsToTry := make([]string, 0, 4)
	addUnique := func(m string) {
		m = strings.TrimPrefix(strings.TrimSpace(m), "models/")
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
	addUnique(ttsModel)
	addUnique("gemini-2.5-flash-preview-tts")
	addUnique("gemini-3.8-flash-tts")
	addUnique("gemini-2.5-flash-tts")

	reqBody := map[string]interface{}{
		"contents": []map[string]interface{}{
			{
				"parts": []map[string]string{
					{"text": "اقرأ النص التالي بصوت طبيعي واضح ومهذب وبنطق عربي سليم دون إضافة أي كلمات خارج النص:\n" + cleanText},
				},
			},
		},
		"generationConfig": map[string]interface{}{
			"responseModalities": []string{"AUDIO"},
			"speechConfig": map[string]interface{}{
				"voiceConfig": map[string]interface{}{
					"prebuiltVoiceConfig": map[string]interface{}{
						"voiceName": strings.TrimSpace(voiceName),
					},
				},
			},
		},
	}

	var lastErr error
	for _, m := range modelsToTry {
		callCtx, cancel := context.WithTimeout(ctx, 35*time.Second)
		parsed, err := a.callGeminiGenerateContent(callCtx, m, geminiKey, reqBody)
		cancel()
		if err != nil {
			lastErr = err
			continue
		}
		candidates, _ := parsed["candidates"].([]interface{})
		if len(candidates) == 0 {
			lastErr = fmt.Errorf("no audio candidates from %s", m)
			continue
		}
		c0, _ := candidates[0].(map[string]interface{})
		content, _ := c0["content"].(map[string]interface{})
		parts, _ := content["parts"].([]interface{})
		for _, p := range parts {
			pm, _ := p.(map[string]interface{})
			inline, _ := pm["inlineData"].(map[string]interface{})
			if inline == nil {
				continue
			}
			b64, _ := inline["data"].(string)
			if b64 == "" {
				continue
			}
			pcm, decErr := base64.StdEncoding.DecodeString(b64)
			if decErr == nil && len(pcm) > 0 {
				sampleRate := 24000
				if mt, ok := inline["mimeType"].(string); ok && strings.Contains(mt, "rate=16000") {
					sampleRate = 16000
				}
				return pcm, sampleRate, nil
			}
		}
		lastErr = fmt.Errorf("empty audio inlineData from %s", m)
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("failed to synthesize speech")
	}
	return nil, 0, lastErr
}
