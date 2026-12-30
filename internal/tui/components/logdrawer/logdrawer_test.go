package logdrawer

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/pixelrazor/lldap-tui/internal/logging"
	"github.com/pixelrazor/lldap-tui/internal/theme"
	"github.com/pixelrazor/lldap-tui/internal/tui/layout"
)

func TestLogDrawerToggleScrollAndClear(t *testing.T) {
	reg := theme.NewRegistry()
	styles := theme.BuildStyles(reg.Resolve("auto", true))
	buf := logging.NewRingBuffer(20)
	for i := range 10 {
		_, _ = fmt.Fprintf(buf, "line-%d\n", i)
	}

	m := New(buf, styles)
	if m.IsOpen() {
		t.Fatal("expected drawer closed initially")
	}
	m.Toggle()
	if !m.IsOpen() {
		t.Fatal("expected drawer open after Toggle")
	}

	zones := layout.NewRegistry()
	out := m.View(80, 6, 10, zones)
	if !strings.Contains(out, "line-9") {
		t.Fatalf("expected newest line in drawer view, got:\n%s", out)
	}
	if id, ok := zones.Hit(5, 11); !ok || id != "drawer.logs" {
		t.Fatalf("expected drawer.logs hit-zone, got id=%q ok=%v", id, ok)
	}

	// Scroll up reveals earlier lines.
	m, _ = m.Update(tea.MouseWheelMsg{Button: tea.MouseWheelUp}, zones)
	m, _ = m.Update(tea.MouseWheelMsg{Button: tea.MouseWheelUp}, zones)
	out = m.View(80, 6, 10, zones)
	if strings.Contains(out, "line-9") {
		t.Fatalf("expected scrolling up to hide newest line, got:\n%s", out)
	}

	m.Clear()
	if buf.Len() != 0 {
		t.Fatalf("expected empty buffer after Clear, got %d", buf.Len())
	}
	m.Close()
	if m.IsOpen() {
		t.Fatal("expected drawer closed after Close")
	}
}
