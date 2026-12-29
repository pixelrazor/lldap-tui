package tui

import (
	"context"
	"fmt"
	"strings"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/pixelrazor/lldap-tui/internal/config"
	"github.com/pixelrazor/lldap-tui/internal/lldap"
	"github.com/pixelrazor/lldap-tui/internal/theme"
)

// Tab identifies the active top-level view.
type Tab int

const (
	// TabUsers displays LLDAP user accounts.
	TabUsers Tab = iota
	// TabGroups displays LLDAP groups and their members.
	TabGroups
	// TabSchema displays LLDAP user and group attribute schemas.
	TabSchema

	tabCount = 3
)

func (t Tab) String() string {
	switch t {
	case TabUsers:
		return "Users"
	case TabGroups:
		return "Groups"
	case TabSchema:
		return "Schema"
	default:
		return "Unknown"
	}
}

// Options configures a new [App] model.
type Options struct {
	Config   config.Config
	Registry *theme.Registry
	Client   *lldap.Client
	Version  string
}

type dataLoadedMsg struct {
	users  []lldap.User
	groups []lldap.Group
	schema *lldap.Schema
	err    error
}

// App is the root [tea.Model] for lldap-tui.
type App struct {
	opts Options

	activeTab Tab
	width     int
	height    int

	isDark      bool
	themeName   string
	activeTheme theme.Theme
	styles      theme.Styles

	keys KeyMap
	help help.Model

	showThemePicker bool
	pickerIndex     int
	pickerBackup    string

	users  []lldap.User
	groups []lldap.Group
	schema *lldap.Schema
	cursor int

	connected bool
	statusMsg string
	errMsg    string
}

// NewApp constructs the root [App] model using opts. When opts.Client is nil or
// unauthenticated, demo preview data is loaded so the UI is immediately explorable.
func NewApp(opts Options) App {
	if opts.Registry == nil {
		opts.Registry = theme.NewRegistry()
	}
	if opts.Version == "" {
		opts.Version = "dev"
	}

	resolved := opts.Registry.Resolve(opts.Config.Theme, true)
	styles := theme.BuildStyles(resolved)

	h := help.New()
	h.Styles = styles.Help

	connected := opts.Client != nil && opts.Client.Token() != ""
	app := App{
		opts:        opts,
		activeTab:   TabUsers,
		isDark:      true,
		themeName:   resolved.Name,
		activeTheme: resolved,
		styles:      styles,
		keys:        DefaultKeyMap(),
		help:        h,
		connected:   connected,
	}

	if !connected {
		app.users, app.groups, app.schema = demoData()
		app.statusMsg = "Showing demo data — pass --url, --username, and LLDAP_TUI_PASSWORD to connect"
	} else {
		app.statusMsg = "Connecting to " + opts.Config.URL + "..."
	}

	return app
}

// Init sends [tea.RequestBackgroundColor] for automatic light/dark theming
// and fetches LLDAP data when a connected [lldap.Client] is configured.
func (m App) Init() tea.Cmd {
	cmds := []tea.Cmd{tea.RequestBackgroundColor}
	if m.connected {
		cmds = append(cmds, m.fetchDataCmd())
	}
	return tea.Batch(cmds...)
}

func (m App) fetchDataCmd() tea.Cmd {
	client := m.opts.Client
	return func() tea.Msg {
		ctx := context.Background()
		users, err := client.ListUsers(ctx)
		if err != nil {
			return dataLoadedMsg{err: err}
		}
		groups, err := client.ListGroups(ctx)
		if err != nil {
			return dataLoadedMsg{err: err}
		}
		schema, err := client.GetSchema(ctx)
		if err != nil {
			return dataLoadedMsg{err: err}
		}
		return dataLoadedMsg{
			users:  users,
			groups: groups,
			schema: schema,
		}
	}
}

func (m *App) applyTheme(t theme.Theme) {
	m.activeTheme = t
	m.themeName = t.Name
	m.styles = theme.BuildStyles(t)
	m.help.Styles = m.styles.Help
}

func (m App) listLen() int {
	switch m.activeTab {
	case TabUsers:
		return len(m.users)
	case TabGroups:
		return len(m.groups)
	case TabSchema:
		if m.schema == nil {
			return 0
		}
		return len(m.schema.UserSchema.Attributes) + len(m.schema.GroupSchema.Attributes)
	default:
		return 0
	}
}

func (m *App) clampCursor() {
	n := m.listLen()
	if n == 0 {
		m.cursor = 0
		return
	}
	if m.cursor >= n {
		m.cursor = n - 1
	}
	if m.cursor < 0 {
		m.cursor = 0
	}
}

// Update handles terminal events (including [tea.BackgroundColorMsg] and
// [tea.WindowSizeMsg]), [tea.KeyPressMsg] inputs, and async LLDAP responses.
func (m App) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		if msg.Width > 2 {
			m.help.SetWidth(msg.Width - 2)
		}
		return m, nil

	case tea.BackgroundColorMsg:
		m.isDark = msg.IsDark()
		if m.opts.Config.Theme == "" || strings.EqualFold(m.opts.Config.Theme, "auto") {
			m.applyTheme(m.opts.Registry.Resolve("auto", m.isDark))
		}
		return m, nil

	case dataLoadedMsg:
		if msg.err != nil {
			m.errMsg = msg.err.Error()
			m.statusMsg = "Refresh failed"
			return m, nil
		}
		m.users = msg.users
		m.groups = msg.groups
		m.schema = msg.schema
		m.errMsg = ""
		m.clampCursor()
		m.statusMsg = fmt.Sprintf("Loaded %d users, %d groups", len(m.users), len(m.groups))
		return m, nil

	case tea.KeyPressMsg:
		if m.showThemePicker {
			return m.updateThemePicker(msg)
		}
		return m.updateNormal(msg)
	}

	return m, nil
}

func (m App) updateThemePicker(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	themes := m.opts.Registry.List()
	if len(themes) == 0 {
		m.showThemePicker = false
		return m, nil
	}

	switch {
	case msg.String() == "ctrl+c":
		return m, tea.Quit
	case msg.String() == "esc" || key.Matches(msg, m.keys.ThemePicker):
		if backup, ok := m.opts.Registry.Get(m.pickerBackup); ok {
			m.applyTheme(backup)
		}
		m.showThemePicker = false
		m.statusMsg = "Theme unchanged (" + m.activeTheme.DisplayName + ")"
		return m, nil
	case key.Matches(msg, m.keys.Down):
		m.pickerIndex = (m.pickerIndex + 1) % len(themes)
		m.applyTheme(themes[m.pickerIndex])
		return m, nil
	case key.Matches(msg, m.keys.Up):
		m.pickerIndex = (m.pickerIndex - 1 + len(themes)) % len(themes)
		m.applyTheme(themes[m.pickerIndex])
		return m, nil
	case msg.String() == "enter":
		chosen := themes[m.pickerIndex]
		m.applyTheme(chosen)
		m.showThemePicker = false
		m.statusMsg = "Theme set to " + chosen.DisplayName
		return m, nil
	}
	return m, nil
}

func (m App) updateNormal(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch {
	case key.Matches(msg, m.keys.Quit):
		return m, tea.Quit

	case key.Matches(msg, m.keys.Help):
		m.help.ShowAll = !m.help.ShowAll
		return m, nil

	case key.Matches(msg, m.keys.NextTab):
		m.activeTab = (m.activeTab + 1) % tabCount
		m.cursor = 0
		return m, nil

	case key.Matches(msg, m.keys.PrevTab):
		m.activeTab = (m.activeTab - 1 + tabCount) % tabCount
		m.cursor = 0
		return m, nil

	case key.Matches(msg, m.keys.TabUsers):
		m.activeTab = TabUsers
		m.cursor = 0
		return m, nil

	case key.Matches(msg, m.keys.TabGroups):
		m.activeTab = TabGroups
		m.cursor = 0
		return m, nil

	case key.Matches(msg, m.keys.TabSchema):
		m.activeTab = TabSchema
		m.cursor = 0
		return m, nil

	case key.Matches(msg, m.keys.Down):
		if n := m.listLen(); n > 0 && m.cursor < n-1 {
			m.cursor++
		}
		return m, nil

	case key.Matches(msg, m.keys.Up):
		if m.cursor > 0 {
			m.cursor--
		}
		return m, nil

	case key.Matches(msg, m.keys.CycleTheme):
		next := m.opts.Registry.Next(m.themeName)
		m.applyTheme(next)
		m.statusMsg = "Theme: " + next.DisplayName
		return m, nil

	case key.Matches(msg, m.keys.ThemePicker):
		themes := m.opts.Registry.List()
		m.pickerBackup = m.themeName
		m.pickerIndex = 0
		for i, t := range themes {
			if t.Name == m.themeName {
				m.pickerIndex = i
				break
			}
		}
		m.showThemePicker = true
		return m, nil

	case key.Matches(msg, m.keys.Refresh):
		if !m.connected {
			m.statusMsg = "Demo mode — configure LLDAP credentials to refresh live data"
			return m, nil
		}
		m.statusMsg = "Refreshing..."
		return m, m.fetchDataCmd()
	}

	return m, nil
}

// View renders the full alternate-screen [tea.View].
func (m App) View() tea.View {
	w := m.width
	if w <= 0 {
		w = 100
	}
	h := m.height
	if h <= 0 {
		h = 30
	}

	header := m.renderHeader(w)
	tabBar := m.renderTabBar(w)
	footer := m.renderFooter(w)

	chromeHeight := lipgloss.Height(header) + lipgloss.Height(tabBar) + lipgloss.Height(footer)
	bodyHeight := max(h-chromeHeight, 5)

	body := m.renderBody(w, bodyHeight)
	screen := lipgloss.JoinVertical(lipgloss.Left, header, tabBar, body, footer)

	if m.showThemePicker {
		modal := m.renderThemePickerModal()
		screen = lipgloss.Place(w, h, lipgloss.Center, lipgloss.Center, modal)
	}

	v := tea.NewView(screen)
	v.AltScreen = true
	v.WindowTitle = "lldap-tui"
	return v
}

func (m App) renderHeader(width int) string {
	title := m.styles.Title.Render("◈ lldap-tui")
	version := m.styles.Muted.Render(m.opts.Version)
	themeBadge := m.styles.Badge.Render("theme: " + m.activeTheme.DisplayName)

	var modeBadge string
	if m.connected {
		modeBadge = m.styles.BadgeOK.Render("CONNECTED")
	} else {
		modeBadge = m.styles.BadgeWarn.Render("DEMO MODE")
	}

	left := lipgloss.JoinHorizontal(lipgloss.Center, title, " ", version)
	right := lipgloss.JoinHorizontal(lipgloss.Center, themeBadge, " ", modeBadge)
	gap := max(width-lipgloss.Width(left)-lipgloss.Width(right)-2, 1)

	return m.styles.Header.Width(width).Render(left + strings.Repeat(" ", gap) + right)
}

func (m App) renderTabBar(width int) string {
	tabs := []Tab{TabUsers, TabGroups, TabSchema}
	rendered := make([]string, len(tabs))
	for i, tab := range tabs {
		label := fmt.Sprintf("%d %s", i+1, tab.String())
		if tab == m.activeTab {
			rendered[i] = m.styles.TabActive.Render(label)
		} else {
			rendered[i] = m.styles.TabInactive.Render(label)
		}
	}
	return m.styles.TabBar.Width(width).Render(lipgloss.JoinHorizontal(lipgloss.Left, rendered...))
}

func (m App) renderBody(width, height int) string {
	if width >= 80 {
		listWidth := max(width*38/100, 30)
		detailWidth := width - listWidth
		listPane := m.styles.PanelFocused.Width(listWidth).Height(height).Render(m.renderListContent(listWidth - 4))
		detailPane := m.styles.Panel.Width(detailWidth).Height(height).Render(m.renderDetailContent())
		return lipgloss.JoinHorizontal(lipgloss.Top, listPane, detailPane)
	}

	return m.styles.PanelFocused.Width(width).Height(height).Render(m.renderListContent(width - 4))
}

func (m App) renderListContent(innerWidth int) string {
	var b strings.Builder
	b.WriteString(m.styles.SectionTitle.Render(m.activeTab.String()))
	b.WriteString("\n\n")

	renderRow := func(idx int, text string) {
		style := m.styles.ListItem
		prefix := "  "
		if idx == m.cursor {
			style = m.styles.ListSelected
			prefix = "▸ "
		}
		if innerWidth > 4 && len(text) > innerWidth-2 {
			text = text[:innerWidth-3] + "…"
		}
		b.WriteString(style.Width(max(innerWidth, 10)).Render(prefix + text))
		b.WriteByte('\n')
	}

	switch m.activeTab {
	case TabUsers:
		if len(m.users) == 0 {
			b.WriteString(m.styles.Muted.Render("No users loaded."))
			break
		}
		for i, u := range m.users {
			label := u.ID
			if u.DisplayName != "" {
				label = fmt.Sprintf("%s  (%s)", u.ID, u.DisplayName)
			}
			renderRow(i, label)
		}

	case TabGroups:
		if len(m.groups) == 0 {
			b.WriteString(m.styles.Muted.Render("No groups loaded."))
			break
		}
		for i, g := range m.groups {
			renderRow(i, fmt.Sprintf("%s  [%d]", g.DisplayName, len(g.Users)))
		}

	case TabSchema:
		if m.schema == nil {
			b.WriteString(m.styles.Muted.Render("No schema loaded."))
			break
		}
		idx := 0
		for _, attr := range m.schema.UserSchema.Attributes {
			renderRow(idx, fmt.Sprintf("user.%s (%s)", attr.Name, attr.AttributeType))
			idx++
		}
		for _, attr := range m.schema.GroupSchema.Attributes {
			renderRow(idx, fmt.Sprintf("group.%s (%s)", attr.Name, attr.AttributeType))
			idx++
		}
	}

	return b.String()
}

func (m App) renderDetailContent() string {
	var b strings.Builder
	kv := func(k, v string) {
		b.WriteString(m.styles.DetailKey.Render(k))
		b.WriteString(m.styles.DetailValue.Render(v))
		b.WriteByte('\n')
	}

	switch m.activeTab {
	case TabUsers:
		if len(m.users) == 0 {
			return m.styles.Muted.Render("Select a user to inspect details.")
		}
		u := m.users[m.cursor]
		b.WriteString(m.styles.SectionTitle.Render("User Details"))
		b.WriteString("\n\n")
		kv("ID", u.ID)
		kv("Display Name", u.DisplayName)
		kv("Email", u.Email)
		kv("First Name", u.FirstName)
		kv("Last Name", u.LastName)
		kv("Created", u.CreationDate)
		kv("UUID", u.UUID)
		groups := make([]string, len(u.Groups))
		for i, g := range u.Groups {
			groups[i] = g.DisplayName
		}
		if len(groups) == 0 {
			kv("Groups", "—")
		} else {
			kv("Groups", strings.Join(groups, ", "))
		}

	case TabGroups:
		if len(m.groups) == 0 {
			return m.styles.Muted.Render("Select a group to inspect members.")
		}
		g := m.groups[m.cursor]
		b.WriteString(m.styles.SectionTitle.Render("Group Details"))
		b.WriteString("\n\n")
		kv("ID", fmt.Sprintf("%d", g.ID))
		kv("Display Name", g.DisplayName)
		kv("Created", g.CreationDate)
		kv("UUID", g.UUID)
		members := make([]string, len(g.Users))
		for i, u := range g.Users {
			members[i] = u.ID
		}
		if len(members) == 0 {
			kv("Members", "—")
		} else {
			kv("Members", strings.Join(members, ", "))
		}

	case TabSchema:
		if m.schema == nil {
			return m.styles.Muted.Render("No schema metadata available.")
		}
		userAttrs := m.schema.UserSchema.Attributes
		var scope string
		var attr lldap.AttributeSchema
		if m.cursor < len(userAttrs) {
			scope = "user"
			attr = userAttrs[m.cursor]
		} else {
			gi := m.cursor - len(userAttrs)
			if gi < len(m.schema.GroupSchema.Attributes) {
				scope = "group"
				attr = m.schema.GroupSchema.Attributes[gi]
			}
		}
		if scope == "" {
			return m.styles.Muted.Render("Select an attribute to inspect.")
		}
		b.WriteString(m.styles.SectionTitle.Render("Attribute Schema"))
		b.WriteString("\n\n")
		kv("Scope", scope)
		kv("Name", attr.Name)
		kv("Type", attr.AttributeType)
		kv("List", fmt.Sprintf("%t", attr.IsList))
		kv("Visible", fmt.Sprintf("%t", attr.IsVisible))
		kv("Editable", fmt.Sprintf("%t", attr.IsEditable))
		kv("Hardcoded", fmt.Sprintf("%t", attr.IsHardcoded))
		kv("Readonly", fmt.Sprintf("%t", attr.IsReadonly))
	}

	return b.String()
}

func (m App) renderThemePickerModal() string {
	themes := m.opts.Registry.List()
	var b strings.Builder
	b.WriteString(m.styles.ModalTitle.Render("Select Theme"))
	b.WriteString("\n")
	for i, t := range themes {
		label := fmt.Sprintf("%s  (%s)", t.DisplayName, t.Appearance)
		if i == m.pickerIndex {
			b.WriteString(m.styles.ListSelected.Width(34).Render("▸ " + label))
		} else {
			b.WriteString(m.styles.ListItem.Width(34).Render("  " + label))
		}
		b.WriteByte('\n')
	}
	b.WriteString("\n")
	b.WriteString(m.styles.Muted.Render("↑/↓ preview • enter apply • esc cancel"))
	return m.styles.Modal.Render(b.String())
}

func (m App) renderFooter(width int) string {
	status := m.statusMsg
	if m.errMsg != "" {
		status = m.styles.BadgeErr.Render("ERROR") + " " + m.errMsg
	}
	statusLine := m.styles.StatusBar.Width(width).Render(status)
	helpLine := m.styles.StatusBar.Width(width).Render(m.help.View(m.keys))
	return lipgloss.JoinVertical(lipgloss.Left, statusLine, helpLine)
}

func demoData() ([]lldap.User, []lldap.Group, *lldap.Schema) {
	admins := lldap.Group{ID: 1, DisplayName: "lldap_admin"}
	devs := lldap.Group{ID: 2, DisplayName: "developers"}
	users := []lldap.User{
		{
			ID:           "admin",
			Email:        "admin@example.com",
			DisplayName:  "Administrator",
			FirstName:    "Admin",
			LastName:     "User",
			CreationDate: "2026-01-15T10:00:00Z",
			UUID:         "00000000-0000-0000-0000-000000000001",
			Groups:       []lldap.Group{admins},
		},
		{
			ID:           "alice",
			Email:        "alice@example.com",
			DisplayName:  "Alice Chen",
			FirstName:    "Alice",
			LastName:     "Chen",
			CreationDate: "2026-03-22T14:30:00Z",
			UUID:         "00000000-0000-0000-0000-000000000002",
			Groups:       []lldap.Group{admins, devs},
		},
		{
			ID:           "bob",
			Email:        "bob@example.com",
			DisplayName:  "Bob Rivera",
			FirstName:    "Bob",
			LastName:     "Rivera",
			CreationDate: "2026-06-08T09:15:00Z",
			UUID:         "00000000-0000-0000-0000-000000000003",
			Groups:       []lldap.Group{devs},
		},
	}

	groups := []lldap.Group{
		{
			ID:           1,
			DisplayName:  "lldap_admin",
			CreationDate: "2026-01-15T10:00:00Z",
			UUID:         "10000000-0000-0000-0000-000000000001",
			Users:        []lldap.User{users[0], users[1]},
		},
		{
			ID:           2,
			DisplayName:  "developers",
			CreationDate: "2026-02-01T12:00:00Z",
			UUID:         "10000000-0000-0000-0000-000000000002",
			Users:        []lldap.User{users[1], users[2]},
		},
	}

	schema := &lldap.Schema{
		UserSchema: lldap.AttributeList{
			Attributes: []lldap.AttributeSchema{
				{Name: "mail", AttributeType: "STRING", IsVisible: true, IsEditable: true, IsHardcoded: true},
				{Name: "display_name", AttributeType: "STRING", IsVisible: true, IsEditable: true, IsHardcoded: true},
				{Name: "first_name", AttributeType: "STRING", IsVisible: true, IsEditable: true, IsHardcoded: true},
				{Name: "last_name", AttributeType: "STRING", IsVisible: true, IsEditable: true, IsHardcoded: true},
			},
		},
		GroupSchema: lldap.AttributeList{
			Attributes: []lldap.AttributeSchema{
				{Name: "display_name", AttributeType: "STRING", IsVisible: true, IsEditable: true, IsHardcoded: true},
			},
		},
	}

	return users, groups, schema
}
