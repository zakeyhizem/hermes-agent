package channels

import (
	"strings"
	"sync"
	"time"
)

type batchBucket struct {
	messages   []string
	firstAt    time.Time
	debounce   time.Duration
	timer      *time.Timer
	processing bool
}

// MessageBatcher collects rapid consecutive inbound messages per key and flushes
// them together once the sender pauses for the sliding debounce window (capped by maxWait).
type MessageBatcher struct {
	mu      sync.Mutex
	maxWait time.Duration
	onFlush func(key string, messages []string)
	buckets map[string]*batchBucket
}

// NewMessageBatcher creates a per-sender sliding-window debouncer with a maximum burst wait cap.
func NewMessageBatcher(maxWait time.Duration, onFlush func(key string, messages []string)) *MessageBatcher {
	return &MessageBatcher{
		maxWait: maxWait,
		onFlush: onFlush,
		buckets: make(map[string]*batchBucket),
	}
}

func (b *MessageBatcher) computeWait(firstAt time.Time, debounce time.Duration) time.Duration {
	wait := debounce
	if wait < 0 {
		wait = 0
	}
	if b.maxWait > 0 && !firstAt.IsZero() {
		elapsed := time.Since(firstAt)
		remaining := b.maxWait - elapsed
		if remaining <= 0 {
			return 0
		}
		if wait > remaining {
			wait = remaining
		}
	}
	return wait
}

// Enqueue appends a non-empty message for key and resets its sliding debounce timer.
func (b *MessageBatcher) Enqueue(key, text string, debounce time.Duration) {
	if strings.TrimSpace(text) == "" {
		return
	}

	b.mu.Lock()
	defer b.mu.Unlock()

	bucket, ok := b.buckets[key]
	if !ok {
		bucket = &batchBucket{}
		b.buckets[key] = bucket
	}

	bucket.messages = append(bucket.messages, text)
	bucket.debounce = debounce

	if bucket.processing {
		return
	}

	if bucket.firstAt.IsZero() {
		bucket.firstAt = time.Now()
	}

	wait := b.computeWait(bucket.firstAt, debounce)
	if bucket.timer != nil {
		bucket.timer.Stop()
	}
	bucket.timer = time.AfterFunc(wait, func() {
		b.flush(key)
	})
}

func (b *MessageBatcher) flush(key string) {
	b.mu.Lock()
	bucket, ok := b.buckets[key]
	if !ok || bucket.processing || len(bucket.messages) == 0 {
		b.mu.Unlock()
		return
	}

	msgs := bucket.messages
	bucket.messages = nil
	bucket.firstAt = time.Time{}
	bucket.timer = nil
	bucket.processing = true
	onFlush := b.onFlush
	b.mu.Unlock()

	if onFlush != nil {
		onFlush(key, msgs)
	}

	b.mu.Lock()
	defer b.mu.Unlock()
	bucket, ok = b.buckets[key]
	if !ok {
		return
	}
	bucket.processing = false

	if len(bucket.messages) > 0 {
		bucket.firstAt = time.Now()
		wait := b.computeWait(bucket.firstAt, bucket.debounce)
		bucket.timer = time.AfterFunc(wait, func() {
			b.flush(key)
		})
	} else {
		delete(b.buckets, key)
	}
}

// Clear stops all pending debounce timers and discards unsent buffered bursts.
func (b *MessageBatcher) Clear() {
	b.mu.Lock()
	defer b.mu.Unlock()
	for k, bucket := range b.buckets {
		if bucket.timer != nil {
			bucket.timer.Stop()
			bucket.timer = nil
		}
		bucket.messages = nil
		delete(b.buckets, k)
	}
}
