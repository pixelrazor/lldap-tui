package logging

import (
	"fmt"
	"strings"
	"sync"
	"testing"
)

func TestRingBufferEvictionPartialAndClear(t *testing.T) {
	rb := NewRingBuffer(3)
	_, _ = rb.Write([]byte("one\ntwo\n"))
	_, _ = rb.Write([]byte("thr"))
	_, _ = rb.Write([]byte("ee\nfour\n"))

	got := rb.Lines()
	if len(got) != 3 || got[0] != "two" || got[1] != "three" || got[2] != "four" {
		t.Fatalf("unexpected ring buffer lines: %v", got)
	}

	rb.Clear()
	if rb.Len() != 0 {
		t.Fatalf("expected 0 lines after Clear, got %d", rb.Len())
	}
}

func TestRingBufferConcurrentAndNewTUI(t *testing.T) {
	rb := NewRingBuffer(50)
	logger, closeFn, err := NewTUI(Options{Level: "info", Ring: rb})
	if err != nil {
		t.Fatalf("NewTUI failed: %v", err)
	}
	defer func() { _ = closeFn() }()

	var wg sync.WaitGroup
	for i := range 20 {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			logger.Info(fmt.Sprintf("msg-%d", id))
			_ = rb.Lines()
		}(i)
	}
	wg.Wait()

	lines := rb.Lines()
	if len(lines) != 20 {
		t.Fatalf("expected 20 captured log lines, got %d", len(lines))
	}
	if !strings.Contains(strings.Join(lines, "\n"), "msg-0") {
		t.Fatalf("expected msg-0 in captured logs: %v", lines)
	}
}
