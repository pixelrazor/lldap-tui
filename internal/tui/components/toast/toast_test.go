package toast

import (
	"testing"
	"time"

	"github.com/pixelrazor/lldap-tui/internal/theme"
)

func TestToastShowAndDismiss(t *testing.T) {
	reg := theme.NewRegistry()
	m := New(theme.BuildStyles(reg.Resolve("auto", true)))

	cmd := m.Show("Saved theme", KindInfo, 10*time.Millisecond)
	if !m.Active() || m.Text() != "Saved theme" {
		t.Fatalf("expected active toast, got active=%v text=%q", m.Active(), m.Text())
	}
	if cmd == nil {
		t.Fatal("expected dismiss cmd")
	}

	// Stale dismiss message should be ignored.
	m, _ = m.Update(DismissMsg{seq: m.seq - 1})
	if !m.Active() {
		t.Fatal("expected stale dismiss to be ignored")
	}

	m, _ = m.Update(DismissMsg{seq: m.seq})
	if m.Active() || m.View() != "" {
		t.Fatal("expected toast to clear after matching dismiss")
	}
}
