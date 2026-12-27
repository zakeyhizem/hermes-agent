package channels

import (
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"hermes-agent/internal/memory"
)

func TestMessageBatcherCombinesConsecutiveMessages(t *testing.T) {
	var mu sync.Mutex
	var flushes [][]string
	done := make(chan struct{}, 1)

	b := NewMessageBatcher(500*time.Millisecond, func(key string, msgs []string) {
		mu.Lock()
		flushes = append(flushes, msgs)
		mu.Unlock()
		select {
		case done <- struct{}{}:
		default:
		}
	})
	defer b.Clear()

	inputs := []string{"السلام عليكم", "كم باقي علي؟", "وكمان أرسلي التفاصيل", "لو سمحت"}
	for _, msg := range inputs {
		b.Enqueue("cust1", msg, 80*time.Millisecond)
		time.Sleep(25 * time.Millisecond)
	}

	select {
	case <-done:
	case <-time.After(1 * time.Second):
		t.Fatal("timed out waiting for batch flush")
	}

	time.Sleep(100 * time.Millisecond)
	mu.Lock()
	defer mu.Unlock()
	if len(flushes) != 1 {
		t.Fatalf("expected 1 flush, got %d: %+v", len(flushes), flushes)
	}
	if strings.Join(flushes[0], "\n") != strings.Join(inputs, "\n") {
		t.Fatalf("expected %v, got %v", inputs, flushes[0])
	}
}

func TestMessageBatcherMaxWaitCapsContinuousBurst(t *testing.T) {
	var mu sync.Mutex
	var flushes [][]string
	firstDone := make(chan struct{}, 1)

	b := NewMessageBatcher(100*time.Millisecond, func(key string, msgs []string) {
		mu.Lock()
		flushes = append(flushes, msgs)
		mu.Unlock()
		select {
		case firstDone <- struct{}{}:
		default:
		}
	})
	defer b.Clear()

	start := time.Now()
	for i := 0; i < 6; i++ {
		b.Enqueue("cust1", "msg", 80*time.Millisecond)
		time.Sleep(30 * time.Millisecond)
	}

	select {
	case <-firstDone:
	case <-time.After(500 * time.Millisecond):
		t.Fatal("expected maxWait cap to flush burst promptly")
	}

	elapsed := time.Since(start)
	if elapsed > 280*time.Millisecond {
		t.Fatalf("flush took too long (%v); maxWait cap failed", elapsed)
	}
}

func TestMessageBatcherQueuesWhileProcessing(t *testing.T) {
	var mu sync.Mutex
	var flushes [][]string
	var active int32
	var maxConcurrent int32
	batch1Started := make(chan struct{})
	allDone := make(chan struct{})

	b := NewMessageBatcher(500*time.Millisecond, func(key string, msgs []string) {
		cur := atomic.AddInt32(&active, 1)
		for {
			prev := atomic.LoadInt32(&maxConcurrent)
			if cur <= prev || atomic.CompareAndSwapInt32(&maxConcurrent, prev, cur) {
				break
			}
		}

		mu.Lock()
		n := len(flushes) + 1
		flushes = append(flushes, msgs)
		mu.Unlock()

		if n == 1 {
			close(batch1Started)
			time.Sleep(80 * time.Millisecond)
		}
		atomic.AddInt32(&active, -1)
		if n == 2 {
			close(allDone)
		}
	})
	defer b.Clear()

	b.Enqueue("cust1", "first", 30*time.Millisecond)
	select {
	case <-batch1Started:
	case <-time.After(500 * time.Millisecond):
		t.Fatal("timed out waiting for batch 1 to start")
	}

	b.Enqueue("cust1", "second-a", 30*time.Millisecond)
	b.Enqueue("cust1", "second-b", 30*time.Millisecond)

	select {
	case <-allDone:
	case <-time.After(1 * time.Second):
		t.Fatal("timed out waiting for batch 2 flush")
	}

	if atomic.LoadInt32(&maxConcurrent) != 1 {
		t.Fatalf("expected sequential execution, maxConcurrent=%d", maxConcurrent)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(flushes) != 2 || len(flushes[1]) != 2 || flushes[1][0] != "second-a" || flushes[1][1] != "second-b" {
		t.Fatalf("unexpected batches: %+v", flushes)
	}
}

type mockDebtHandler struct {
	debtorPhone string
}

func (m *mockDebtHandler) HandleInboundDebtCustomer(senderPhone, text string) (bool, string) {
	return senderPhone == m.debtorPhone, ""
}

func (m *mockDebtHandler) HasActiveDebtCustomer(senderPhone string) bool {
	return senderPhone == m.debtorPhone
}

func TestRouterDebouncesDebtorsOnly(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "router_test.db")
	store, err := memory.NewLocalStore(dbPath)
	if err != nil {
		t.Fatalf("NewLocalStore failed: %v", err)
	}
	defer store.Close()

	if err := store.AddWhitelistEntry(&memory.WhitelistEntry{
		Channel:    "whatsapp",
		Identifier: "967770000000",
		Label:      "المدير",
	}); err != nil {
		t.Fatalf("AddWhitelistEntry failed: %v", err)
	}

	r := NewRouter(store, nil, nil, nil)
	r.SetDebtHandler(&mockDebtHandler{debtorPhone: "967700000001"})

	if got := r.GetWhatsAppDebounce("967770000000"); got != 0 {
		t.Fatalf("expected 0 debounce for whitelisted admin, got %v", got)
	}
	if got := r.GetWhatsAppDebounce("967700000001"); got != DebtorInboundDebounce {
		t.Fatalf("expected %v debounce for active debtor, got %v", DebtorInboundDebounce, got)
	}
	if got := r.GetWhatsAppDebounce("967711111111"); got != 0 {
		t.Fatalf("expected 0 debounce for unknown sender, got %v", got)
	}
}
