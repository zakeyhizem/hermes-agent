package channels

import (
	"strings"
	"testing"

	waE2E "go.mau.fi/whatsmeow/proto/waE2E"
	"google.golang.org/protobuf/proto"
)

func TestExtractQuotedMessageTextAndPrepend(t *testing.T) {
	alertText := "📄 طلب كشف حساب للعميل شركة المثال (رقم واتساب: 967700000001)"
	extMsg := &waE2E.Message{
		ExtendedTextMessage: &waE2E.ExtendedTextMessage{
			Text: proto.String("أبلغه أن الفاتورة رقم 1042 تشمل 5 أجهزة"),
			ContextInfo: &waE2E.ContextInfo{
				QuotedMessage: &waE2E.Message{
					Conversation: proto.String(alertText),
				},
			},
		},
	}

	gotQuoted := extractQuotedMessageText(extMsg)
	if gotQuoted != alertText {
		t.Fatalf("extractQuotedMessageText(extMsg) = %q, want %q", gotQuoted, alertText)
	}

	combined := prependQuotedContext(gotQuoted, "أبلغه أن الفاتورة رقم 1042 تشمل 5 أجهزة")
	if !strings.Contains(combined, "967700000001") || !strings.Contains(combined, "أبلغه أن الفاتورة رقم 1042 تشمل 5 أجهزة") {
		t.Fatalf("expected both quoted alert and manager reply in combined text, got %q", combined)
	}

	audioMsg := &waE2E.Message{
		AudioMessage: &waE2E.AudioMessage{
			ContextInfo: &waE2E.ContextInfo{
				QuotedMessage: &waE2E.Message{
					ExtendedTextMessage: &waE2E.ExtendedTextMessage{
						Text: proto.String("إشعار صوتي مقتبس"),
					},
				},
			},
		},
	}
	if got := extractQuotedMessageText(audioMsg); got != "إشعار صوتي مقتبس" {
		t.Fatalf("extractQuotedMessageText(audioMsg) = %q, want %q", got, "إشعار صوتي مقتبس")
	}

	if passthrough := prependQuotedContext("", "رسالة عادية"); passthrough != "رسالة عادية" {
		t.Fatalf("expected passthrough without quote, got %q", passthrough)
	}
}
