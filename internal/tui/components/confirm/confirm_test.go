package confirm

import (
	"regexp"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/pixelrazor/lldap-tui/internal/theme"
	"github.com/pixelrazor/lldap-tui/internal/tui/layout"
)

var ansiCSIRe = regexp.MustCompile(`\x1b(?:\][^\x07\x1b]*(?:\x07|\x1b\\)|\[[0-?]*[ -/]*[@-~])`)

func TestConfirmKeyboardAndMouse(t *testing.T) {
	reg := theme.NewRegistry()
	m := New(theme.BuildStyles(reg.Resolve("auto", true)))
	m.Open("logout", "Log out?", "End current session.")

	zones := layout.NewRegistry()
	_ = m.View(80, 24, zones)

	// Clicking outside cancels.
	got, cmd := m.Update(tea.MouseClickMsg{X: 0, Y: 0, Button: tea.MouseLeft}, zones)
	if got.IsOpen() {
		t.Fatal("expected click outside to close modal")
	}
	res := cmd().(ResultMsg)
	if res.ID != "logout" || res.Confirmed {
		t.Fatalf("unexpected cancel result: %+v", res)
	}

	// Pressing 'y' confirms.
	m.Open("logout", "Log out?", "End current session.")
	got, cmd = m.Update(tea.KeyPressMsg{Code: 'y', Text: "y"}, zones)
	if got.IsOpen() {
		t.Fatal("expected y to close modal")
	}
	res = cmd().(ResultMsg)
	if res.ID != "logout" || !res.Confirmed {
		t.Fatalf("expected confirmed result, got %+v", res)
	}
}

func TestConfirmCustomLabelsAndHyperlinkHitZones(t *testing.T) {
	reg := theme.NewRegistry()
	m := New(theme.BuildStyles(reg.Resolve("auto", true)))
	m.Open("storage.keyring_file", "No OS keyring detected", "Line one\nLine two")
	m.SetLabels("No", "Save to file")
	m.SetLink("More info: ", "Config docs ↗", "https://example.com/docs")

	zones := layout.NewRegistry()
	out := m.View(100, 30, zones)
	if !strings.Contains(out, "\x1b]8;;https://example.com/docs") {
		t.Fatalf("expected OSC 8 hyperlink sequence in confirm View output, got:\n%q", out)
	}
	plain := ansiCSIRe.ReplaceAllString(out, "")
	for _, want := range []string{"No", "Save to file", "Config docs ↗"} {
		if !strings.Contains(plain, want) {
			t.Fatalf("expected %q in confirm plain text output, got:\n%s", want, plain)
		}
	}

	findZone := func(target string) (int, int, bool) {
		for y := range 30 {
			for x := range 100 {
				if id, ok := zones.Hit(x, y); ok && id == target {
					return x, y, true
				}
			}
		}
		return 0, 0, false
	}

	okX, okY, foundOK := findZone("confirm.ok")
	if !foundOK {
		t.Fatal("expected confirm.ok hit-zone to be registered")
	}
	_, cmd := m.Update(tea.MouseClickMsg{X: okX, Y: okY, Button: tea.MouseLeft}, zones)
	if res := cmd().(ResultMsg); !res.Confirmed {
		t.Fatalf("expected confirm.ok click to emit Confirmed=true, got %+v", res)
	}

	// Re-open and test cancel hit-zone.
	m.Open("storage.keyring_file", "No OS keyring detected", "Line one\nLine two")
	m.SetLabels("No", "Save to file")
	m.SetLink("More info: ", "Config docs ↗", "https://example.com/docs")
	zones.Reset()
	_ = m.View(100, 30, zones)
	cancelX, cancelY, foundCancel := findZone("confirm.cancel")
	if !foundCancel {
		t.Fatal("expected confirm.cancel hit-zone to be registered")
	}
	_, cmd = m.Update(tea.MouseClickMsg{X: cancelX, Y: cancelY, Button: tea.MouseLeft}, zones)
	if res := cmd().(ResultMsg); res.Confirmed {
		t.Fatalf("expected confirm.cancel click to emit Confirmed=false, got %+v", res)
	}
}
