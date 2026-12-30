package tui

import (
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/pixelrazor/lldap-tui/internal/tui/layout"
	"github.com/pixelrazor/lldap-tui/internal/tui/views/directory"
)

type footerAction struct {
	ID          string
	Key         string
	Label       string
	Destructive bool
}

func (m App) renderFooterActions(width, y int) string {
	actions := m.footerActions()
	availW := max(width-2, 1) // StatusBar has Padding(0, 1).
	sep := m.styles.FooterSep.Render(" • ")
	sepW := lipgloss.Width(sep)
	ellipsis := m.styles.FooterSep.Render(" …")
	ellipsisW := lipgloss.Width(ellipsis)

	var b strings.Builder
	curX := 1
	usedW := 0

	for i, act := range actions {
		plain := act.Key + " " + act.Label
		chipW := lipgloss.Width(plain)
		addSep := i > 0
		needed := chipW
		if addSep {
			needed += sepW
		}
		reserve := 0
		if i < len(actions)-1 {
			reserve = ellipsisW
		}
		if usedW+needed+reserve > availW && i > 0 {
			b.WriteString(ellipsis)
			break
		}
		if addSep {
			b.WriteString(sep)
			curX += sepW
			usedW += sepW
		}

		zoneID := "footer.action." + act.ID
		var chip string
		if m.hoveredZone == zoneID {
			if act.Destructive {
				chip = m.styles.FooterDangerHover.Render(plain)
			} else {
				chip = m.styles.FooterHover.Render(plain)
			}
		} else {
			chip = m.styles.FooterKey.Render(act.Key) + m.styles.FooterDesc.Render(" "+act.Label)
		}
		b.WriteString(chip)
		if m.zones != nil {
			m.zones.Register(zoneID, layout.Rect{X: curX, Y: y, W: chipW, H: 1})
		}
		curX += chipW
		usedW += chipW
	}

	return m.styles.StatusBar.Width(width).Render(b.String())
}

func (m *App) openContextMenu(msg directory.ContextMenuMsg) {
	m.contextMenu.Open(msg.X, msg.Y, m.contextMenuItems(msg.HasItem, msg.Item))
}
