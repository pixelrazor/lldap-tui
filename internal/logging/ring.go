package logging

import (
	"slices"
	"strings"
	"sync"
)

const defaultMaxRingLines = 500

// RingBuffer is a thread-safe [io.Writer] that retains the most recent log lines
// in memory for display inside the TUI debug log drawer.
type RingBuffer struct {
	mu       sync.Mutex
	maxLines int
	lines    []string
	partial  string
}

// NewRingBuffer creates a [RingBuffer] keeping up to maxLines completed lines.
// Values <= 0 default to 500.
func NewRingBuffer(maxLines int) *RingBuffer {
	if maxLines <= 0 {
		maxLines = defaultMaxRingLines
	}
	return &RingBuffer{
		maxLines: maxLines,
		lines:    make([]string, 0, min(maxLines, 64)),
	}
}

// Write appends p to the ring buffer, splitting on newlines and dropping the
// oldest lines when capacity is exceeded.
func (b *RingBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	data := b.partial + string(p)
	parts := strings.Split(data, "\n")
	b.partial = parts[len(parts)-1]
	for _, line := range parts[:len(parts)-1] {
		line = strings.TrimRight(line, "\r")
		if len(b.lines) >= b.maxLines {
			copy(b.lines, b.lines[1:])
			b.lines[len(b.lines)-1] = line
		} else {
			b.lines = append(b.lines, line)
		}
	}
	return len(p), nil
}

// Lines returns a snapshot copy of retained log lines (including any buffered
// trailing partial line).
func (b *RingBuffer) Lines() []string {
	b.mu.Lock()
	defer b.mu.Unlock()

	out := slices.Clone(b.lines)
	if b.partial != "" {
		out = append(out, b.partial)
	}
	return out
}

// Len returns the number of lines currently held in the buffer.
func (b *RingBuffer) Len() int {
	b.mu.Lock()
	defer b.mu.Unlock()

	n := len(b.lines)
	if b.partial != "" {
		n++
	}
	return n
}

// Clear drops all buffered lines.
func (b *RingBuffer) Clear() {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.lines = b.lines[:0]
	b.partial = ""
}
