package deviceagent

import (
	"sync"
	"testing"
	"time"

	"github.com/nightlume/icedot/server/internal/device"
)

func TestSenderCoalescesTextAndFlushesControlImmediately(t *testing.T) {
	var (
		mu      sync.Mutex
		batches [][]device.Event
		notify  = make(chan struct{}, 16)
	)
	s := &sender{
		ch:   make(chan device.Event, 64),
		dead: make(chan struct{}),
		done: make(chan struct{}),
		stop: func() {},
		postFn: func(b []device.Event) bool {
			cp := make([]device.Event, len(b))
			copy(cp, b)
			mu.Lock()
			batches = append(batches, cp)
			mu.Unlock()
			notify <- struct{}{}
			return true
		},
	}
	go s.loop()

	// Rapid text deltas followed by a control event should coalesce text and flush right away.
	start := time.Now()
	s.send(device.Event{Type: device.EvText, Text: "你"})
	s.send(device.Event{Type: device.EvText, Text: "好"})
	s.send(device.Event{Type: device.EvMessageEnd})
	select {
	case <-notify:
	case <-time.After(200 * time.Millisecond):
		t.Fatal("timed out waiting for immediate control flush")
	}
	if elapsed := time.Since(start); elapsed > 15*time.Millisecond {
		// Allow slight scheduler jitter, but it must not wait the full batchWait.
		if elapsed >= batchWait {
			t.Fatalf("expected immediate flush on EvMessageEnd, took %v", elapsed)
		}
	}

	// Pure text deltas coalesce and flush within batchWait.
	s.send(device.Event{Type: device.EvText, Text: "foo"})
	s.send(device.Event{Type: device.EvText, Text: "bar"})
	select {
	case <-notify:
	case <-time.After(200 * time.Millisecond):
		t.Fatal("timed out waiting for text batch flush")
	}

	s.close()

	mu.Lock()
	defer mu.Unlock()
	if len(batches) != 2 {
		t.Fatalf("expected 2 batches, got %d: %+v", len(batches), batches)
	}
	if len(batches[0]) != 2 || batches[0][0].Text != "你好" || batches[0][1].Type != device.EvMessageEnd {
		t.Fatalf("unexpected first batch: %+v", batches[0])
	}
	if len(batches[1]) != 1 || batches[1][0].Text != "foobar" {
		t.Fatalf("unexpected second batch: %+v", batches[1])
	}
}
