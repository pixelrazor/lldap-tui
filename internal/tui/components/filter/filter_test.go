package filter

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/pixelrazor/lldap-tui/internal/theme"
)

func TestFilterLifecycle(t *testing.T) {
	reg := theme.NewRegistry()
	m := New(theme.BuildStyles(reg.Resolve("auto", true)))
	m.SetWidth(40)

	_ = m.Activate()
	m, _ = m.Update(tea.KeyPressMsg{Code: 'a', Text: "a"})
	m, _ = m.Update(tea.KeyPressMsg{Code: 'l', Text: "l"})
	if !m.Active() || m.Value() != "al" {
		t.Fatalf("expected active filter 'al', got active=%v val=%q", m.Active(), m.Value())
	}

	m.Deactivate()
	if m.Active() || m.Value() != "al" {
		t.Fatalf("expected blurred filter preserving 'al', got active=%v val=%q", m.Active(), m.Value())
	}

	m.Clear()
	if m.Value() != "" {
		t.Fatalf("expected cleared value, got %q", m.Value())
	}
}
