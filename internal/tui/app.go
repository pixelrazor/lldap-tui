package tui

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"charm.land/log/v2"

	"github.com/pixelrazor/lldap-tui/internal/config"
	"github.com/pixelrazor/lldap-tui/internal/lldap"
	"github.com/pixelrazor/lldap-tui/internal/session"
	"github.com/pixelrazor/lldap-tui/internal/theme"
	"github.com/pixelrazor/lldap-tui/internal/tui/components/confirm"
	"github.com/pixelrazor/lldap-tui/internal/tui/components/filter"
	"github.com/pixelrazor/lldap-tui/internal/tui/components/form"
	"github.com/pixelrazor/lldap-tui/internal/tui/components/multiselect"
	"github.com/pixelrazor/lldap-tui/internal/tui/components/themepicker"
	"github.com/pixelrazor/lldap-tui/internal/tui/components/toast"
	"github.com/pixelrazor/lldap-tui/internal/tui/layout"
	"github.com/pixelrazor/lldap-tui/internal/tui/views/directory"
	"github.com/pixelrazor/lldap-tui/internal/tui/views/groups"
	"github.com/pixelrazor/lldap-tui/internal/tui/views/login"
	"github.com/pixelrazor/lldap-tui/internal/tui/views/schema"
	"github.com/pixelrazor/lldap-tui/internal/tui/views/users"
)

// Tab identifies the active top-level workspace tab.
type Tab int

const (
	// TabUsers displays LLDAP user accounts.
	TabUsers Tab = iota
	// TabGroups displays LLDAP groups and their members.
	TabGroups
	// TabSchema displays LLDAP user and group attribute schemas.
	TabSchema

	tabCount           = 3
	confirmLogoutID    = "logout"
	defaultSplitRatio  = 0.38
	minSplitRatio      = 0.22
	maxSplitRatio      = 0.65
	defaultToastWindow = 4 * time.Second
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

type appMode int

const (
	modeLogin appMode = iota
	modeWorkspace
)

// Options configures a new [App] model.
type Options struct {
	Config       config.Config
	ConfigPath   string
	Registry     *theme.Registry
	Client       *lldap.Client
	SessionStore session.Store
	Logger       *log.Logger
	Version      string
	DemoMode     bool
}

// App is the thin root [tea.Model] coordinator for lldap-tui. It delegates
// rendering and interaction to focused views and modal components while owning
// shared state (theme, session, hit-zone registry, and active tab).
type App struct {
	opts Options

	mode      appMode
	activeTab Tab
	width     int
	height    int

	isDark      bool
	themeName   string
	activeTheme theme.Theme
	styles      theme.Styles
	pickerSaved string

	keys KeyMap
	help help.Model

	zones           *layout.Registry
	mouseEnabled    bool
	splitRatio      float64
	draggingDivider bool
	hoveredZone     string

	loginView  login.Model
	usersView  directory.Model
	groupsView directory.Model
	schemaView directory.Model

	picker  themepicker.Model
	confirm confirm.Model
	form    form.Model
	multi   multiselect.Model
	toast   toast.Model
	filter  filter.Model

	rawUsers  []lldap.User
	rawGroups []lldap.Group
	rawSchema *lldap.Schema

	connected   bool
	pendingAuth bool
	sessionGen  uint64
	claims      lldap.JWTClaims
	currentURL  string
	currentUser string
	storageHint string
	statusMsg   string
	errMsg      string
}

// NewApp constructs the root [App] model using opts.
// When opts.Client is already authenticated, it enters the workspace immediately.
// When opts.DemoMode is true, it loads sample data without requiring a server.
// Otherwise, it opens the interactive masked login screen (attempting a cached
// session refresh in [App.Init] when a refresh token is available).
func NewApp(opts Options) App {
	if opts.Registry == nil {
		opts.Registry = theme.NewRegistry()
	}
	if opts.Version == "" {
		opts.Version = "dev"
	}
	if opts.SessionStore == nil {
		opts.SessionStore = session.NewMemoryStore()
	}

	resolved := opts.Registry.Resolve(opts.Config.Theme, true)
	styles := theme.BuildStyles(resolved)

	h := help.New()
	h.Styles = styles.Help

	timeout := time.Duration(opts.Config.TimeoutSeconds) * time.Second
	if timeout <= 0 {
		timeout = 15 * time.Second
	}

	connected := opts.Client != nil && opts.Client.Token() != ""
	var claims lldap.JWTClaims
	if connected {
		if parsed, err := lldap.ParseJWTClaims(opts.Client.Token()); err == nil {
			claims = parsed
		}
	}

	mode := modeLogin
	if connected || opts.DemoMode {
		mode = modeWorkspace
	}

	app := App{
		opts:         opts,
		mode:         mode,
		activeTab:    TabUsers,
		isDark:       true,
		themeName:    resolved.Name,
		activeTheme:  resolved,
		styles:       styles,
		keys:         DefaultKeyMap(),
		help:         h,
		zones:        layout.NewRegistry(),
		mouseEnabled: opts.Config.MouseEnabled(),
		splitRatio:   defaultSplitRatio,
		loginView: login.New(login.Options{
			URL:           opts.Config.URL,
			Username:      opts.Config.Username,
			Timeout:       timeout,
			StoragePolicy: opts.SessionStore.Policy(),
			Styles:        styles,
		}),
		usersView:   users.New(styles),
		groupsView:  groups.New(styles),
		schemaView:  schema.New(styles),
		picker:      themepicker.New(opts.Registry, styles),
		confirm:     confirm.New(styles),
		form:        form.New(styles),
		multi:       multiselect.New(styles),
		toast:       toast.New(styles),
		filter:      filter.New(styles),
		connected:   connected,
		claims:      claims,
		currentURL:  opts.Config.URL,
		currentUser: opts.Config.Username,
	}

	switch {
	case connected:
		app.statusMsg = "Connecting to " + opts.Config.URL + "..."
	case opts.DemoMode:
		app.enterDemoMode()
	default:
		app.pendingAuth = opts.Config.URL != "" && opts.Config.Username != "" && opts.SessionStore.Policy() != session.PolicyNone
		app.statusMsg = "Sign in to connect to LLDAP, or choose Demo Mode"
	}

	return app
}

// Init sends [tea.RequestBackgroundColor] for automatic light/dark theming and
// kicks off either initial data loading or cached session refresh.
func (m App) Init() tea.Cmd {
	cmds := []tea.Cmd{tea.RequestBackgroundColor}
	if m.connected {
		cmds = append(cmds, m.fetchDataCmd())
	} else if m.pendingAuth {
		cmds = append(cmds, m.tryCachedRefreshCmd())
	}
	return tea.Batch(cmds...)
}

func (m *App) enterDemoMode() {
	m.sessionGen++
	m.mode = modeWorkspace
	m.connected = false
	m.pendingAuth = false
	m.claims = lldap.JWTClaims{}
	m.rawUsers, m.rawGroups, m.rawSchema = demoData()
	m.refreshViewItems()
	m.statusMsg = "Demo mode — press L or click DEMO MODE to sign in"
}

func (m *App) refreshViewItems() {
	q := m.filter.Value()
	m.usersView.SetItems(users.BuildItems(m.rawUsers, q))
	m.groupsView.SetItems(groups.BuildItems(m.rawGroups, q))
	if m.isSelfService() {
		m.schemaView.SetEmptyMessage("Schema inspection requires administrator privileges.")
	} else {
		m.schemaView.SetEmptyMessage("No matching attributes.")
	}
	m.schemaView.SetItems(schema.BuildItems(m.rawSchema, q))
}

func (m *App) applyTheme(t theme.Theme) {
	m.activeTheme = t
	m.themeName = t.Name
	m.styles = theme.BuildStyles(t)
	m.help.Styles = m.styles.Help
	m.loginView.SetStyles(m.styles)
	m.usersView.SetStyles(m.styles)
	m.groupsView.SetStyles(m.styles)
	m.schemaView.SetStyles(m.styles)
	m.picker.SetStyles(m.styles)
	m.confirm.SetStyles(m.styles)
	m.form.SetStyles(m.styles)
	m.multi.SetStyles(m.styles)
	m.toast.SetStyles(m.styles)
	m.filter.SetStyles(m.styles)
}

func (m *App) persistTheme(name string) {
	m.opts.Config.Theme = name
	if m.opts.ConfigPath == "" {
		return
	}
	if err := config.Save(m.opts.ConfigPath, m.opts.Config); err != nil && m.opts.Logger != nil {
		m.opts.Logger.Warn("failed to persist theme", "err", err)
	}
}

func (m *App) activeView() *directory.Model {
	switch m.activeTab {
	case TabGroups:
		return &m.groupsView
	case TabSchema:
		return &m.schemaView
	default:
		return &m.usersView
	}
}

func (m App) requestTimeout() time.Duration {
	if m.opts.Config.TimeoutSeconds > 0 {
		return time.Duration(m.opts.Config.TimeoutSeconds) * time.Second
	}
	return 15 * time.Second
}

func (m App) tryCachedRefreshCmd() tea.Cmd {
	store := m.opts.SessionStore
	url := m.opts.Config.URL
	user := m.opts.Config.Username
	timeout := m.requestTimeout()
	gen := m.sessionGen
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()

		rt, err := store.Get(ctx, url, user)
		if err != nil {
			return sessionRefreshResultMsg{err: err, sessionGen: gen}
		}

		client := lldap.NewClient(
			url,
			lldap.WithTimeout(timeout),
			lldap.WithRefreshToken(rt),
			lldap.WithOnTokenRefreshed(func(tok lldap.AuthTokens) {
				if tok.RefreshToken != "" {
					sctx, scancel := context.WithTimeout(context.Background(), 3*time.Second)
					defer scancel()
					_ = store.Set(sctx, url, user, tok.RefreshToken)
				}
			}),
		)
		tokens, err := client.Refresh(ctx)
		if err != nil {
			return sessionRefreshResultMsg{err: err, sessionGen: gen}
		}
		return sessionRefreshResultMsg{tokens: tokens, client: client, sessionGen: gen}
	}
}

func (m App) fetchDataCmd() tea.Cmd {
	client := m.opts.Client
	timeout := m.requestTimeout()
	selfService := m.isSelfService()
	selfID := m.effectiveUserID()
	gen := m.sessionGen
	return func() tea.Msg {
		if client == nil {
			return DataLoadedMsg{Err: errors.New("not signed in"), sessionGen: gen}
		}
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()

		if selfService {
			if selfID == "" {
				return DataLoadedMsg{Err: errors.New("unable to determine signed-in user"), sessionGen: gen}
			}
			u, err := client.GetUser(ctx, selfID)
			if err != nil {
				return DataLoadedMsg{Err: err, sessionGen: gen}
			}
			var users []lldap.User
			if u != nil {
				users = []lldap.User{*u}
			}
			return DataLoadedMsg{
				Users:      users,
				Groups:     selfServiceGroups(u),
				sessionGen: gen,
			}
		}

		u, err := client.ListUsers(ctx)
		if err != nil {
			return DataLoadedMsg{Err: err, sessionGen: gen}
		}
		g, err := client.ListGroups(ctx)
		if err != nil {
			return DataLoadedMsg{Err: err, sessionGen: gen}
		}
		s, err := client.GetSchema(ctx)
		if err != nil {
			return DataLoadedMsg{Err: err, sessionGen: gen}
		}
		return DataLoadedMsg{Users: u, Groups: g, Schema: s, sessionGen: gen}
	}
}

func (m App) logoutCmd() tea.Cmd {
	client := m.opts.Client
	store := m.opts.SessionStore
	url := m.currentURL
	user := m.currentUser
	timeout := m.requestTimeout()
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()

		var logoutErr error
		if client != nil {
			logoutErr = client.Logout(ctx)
		}
		if err := store.Delete(ctx, url, user); err != nil && !errors.Is(err, session.ErrNotFound) && logoutErr == nil {
			logoutErr = err
		}
		return logoutDoneMsg{err: logoutErr}
	}
}

// Update handles terminal events (including [tea.BackgroundColorMsg],
// [tea.WindowSizeMsg], [tea.KeyPressMsg], and mouse events), delegates to child
// views/modals, and processes async LLDAP responses.
func (m App) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	// Always let toast dismiss ticks run.
	var toastCmd tea.Cmd
	m.toast, toastCmd = m.toast.Update(msg)

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		if msg.Width > 2 {
			m.help.SetWidth(msg.Width - 2)
			m.filter.SetWidth(msg.Width - 2)
		}
		return m, toastCmd

	case tea.BackgroundColorMsg:
		m.isDark = msg.IsDark()
		if m.opts.Config.Theme == "" || strings.EqualFold(m.opts.Config.Theme, "auto") {
			m.applyTheme(m.opts.Registry.Resolve("auto", m.isDark))
		}
		return m, toastCmd

	case sessionRefreshResultMsg:
		if msg.sessionGen != m.sessionGen {
			return m, toastCmd
		}
		m.pendingAuth = false
		if msg.err != nil {
			if errors.Is(msg.err, session.ErrKeyringUnavailable) {
				m.storageHint = "OS keyring unavailable — set token_storage=\"file\" to persist."
				m.loginView.SetStorageInfo(m.opts.SessionStore.Policy(), m.storageHint)
			}
			if m.opts.Logger != nil {
				m.opts.Logger.Debug("cached session refresh skipped", "err", msg.err)
			}
			return m, toastCmd
		}
		m.sessionGen++
		m.opts.Client = msg.client
		m.connected = true
		m.mode = modeWorkspace
		m.claims = lldap.JWTClaims{}
		if parsed, err := lldap.ParseJWTClaims(msg.tokens.Token); err == nil {
			m.claims = parsed
			m.currentUser = parsed.User
		}
		m.statusMsg = "Restored session for " + m.currentUser
		return m, tea.Batch(toastCmd, m.fetchDataCmd())

	case login.SuccessMsg:
		m.sessionGen++
		m.pendingAuth = false
		m.opts.Client = msg.Client
		m.currentURL = msg.URL
		m.currentUser = msg.Username
		m.connected = true
		m.mode = modeWorkspace
		m.errMsg = ""
		m.claims = lldap.JWTClaims{}
		if parsed, err := lldap.ParseJWTClaims(msg.Tokens.Token); err == nil {
			m.claims = parsed
		}
		var cmds []tea.Cmd
		if toastCmd != nil {
			cmds = append(cmds, toastCmd)
		}
		if msg.Remember && msg.Tokens.RefreshToken != "" {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			err := m.opts.SessionStore.Set(ctx, msg.URL, msg.Username, msg.Tokens.RefreshToken)
			cancel()
			if errors.Is(err, session.ErrKeyringUnavailable) {
				m.storageHint = "OS keyring unavailable — session kept in memory."
				m.loginView.SetStorageInfo(m.opts.SessionStore.Policy(), m.storageHint)
				cmds = append(cmds, m.toast.Show(m.storageHint, toast.KindWarn, defaultToastWindow))
			} else if err != nil && m.opts.Logger != nil {
				m.opts.Logger.Warn("failed to store refresh token", "err", err)
			}
		}
		m.statusMsg = "Signed in as " + msg.Username
		cmds = append(cmds, m.toast.Show("Signed in as "+msg.Username, toast.KindInfo, defaultToastWindow), m.fetchDataCmd())
		return m, tea.Batch(cmds...)

	case login.DemoMsg:
		m.enterDemoMode()
		return m, tea.Batch(toastCmd, m.toast.Show("Exploring demo data", toast.KindInfo, defaultToastWindow))

	case login.ResetRequestedMsg:
		return m, tea.Batch(toastCmd, m.handleResetRequested(msg))

	case resetSettingsMsg:
		m.loginView.SetResetBusy(false)
		if m.mode != modeLogin {
			return m, toastCmd
		}
		if msg.err != nil {
			return m, tea.Batch(toastCmd, m.toast.Show("Could not check server settings: "+msg.err.Error(), toast.KindError, defaultToastWindow))
		}
		if !msg.enabled {
			return m, tea.Batch(toastCmd, m.toast.Show("Password reset is not enabled on this server", toast.KindWarn, defaultToastWindow))
		}
		return m, tea.Batch(toastCmd, m.openResetStep1Form(msg.url, msg.username))

	case resetStep1DoneMsg:
		if m.mode != modeLogin {
			return m, toastCmd
		}
		if msg.err != nil {
			var httpErr *lldap.HTTPStatusError
			if errors.As(msg.err, &httpErr) && (httpErr.StatusCode == http.StatusBadRequest || httpErr.StatusCode == http.StatusNotFound) {
				if m.opts.Logger != nil {
					m.opts.Logger.Debug("password reset request returned non-2xx", "status", httpErr.StatusCode)
				}
				return m, tea.Batch(toastCmd, m.toast.Show("If the account exists, a reset email was sent", toast.KindInfo, defaultToastWindow), m.openResetStep2Form(msg.url, ""))
			}
			if m.opts.Logger != nil {
				m.opts.Logger.Warn("password reset request failed", "err", msg.err)
			}
			return m, tea.Batch(toastCmd, m.toast.Show("Could not send reset email. Please try again later.", toast.KindError, defaultToastWindow))
		}
		return m, tea.Batch(toastCmd, m.toast.Show("If the account exists, a reset email was sent", toast.KindInfo, defaultToastWindow), m.openResetStep2Form(msg.url, ""))

	case resetDoneMsg:
		if msg.err != nil {
			return m, tea.Batch(toastCmd, m.toast.Show("Password reset failed: "+msg.err.Error(), toast.KindError, defaultToastWindow))
		}
		m.statusMsg = "Password reset complete for " + msg.userID
		return m, tea.Batch(toastCmd, m.toast.Show(m.statusMsg, toast.KindInfo, defaultToastWindow))

	case logoutDoneMsg:
		m.sessionGen++
		m.opts.Client = nil
		m.connected = false
		m.pendingAuth = false
		m.claims = lldap.JWTClaims{}
		m.currentURL = ""
		m.currentUser = ""
		m.errMsg = ""
		m.statusMsg = ""
		m.draggingDivider = false
		m.picker.Close()
		m.confirm.Close()
		m.form.Close()
		m.multi.Close()
		m.filter.Clear()
		m.rawUsers, m.rawGroups, m.rawSchema = nil, nil, nil
		m.refreshViewItems()
		m.loginView.ClearPassword()
		m.mode = modeLogin
		if msg.err != nil && m.opts.Logger != nil {
			m.opts.Logger.Warn("logout returned warning", "err", msg.err)
		}
		return m, tea.Batch(toastCmd, m.toast.Show("Signed out", toast.KindInfo, defaultToastWindow))

	case themepicker.PreviewMsg:
		m.applyTheme(msg.Theme)
		return m, toastCmd

	case themepicker.SelectedMsg:
		m.applyTheme(msg.Theme)
		m.persistTheme(msg.Theme.Name)
		m.statusMsg = "Theme set to " + msg.Theme.DisplayName
		return m, tea.Batch(toastCmd, m.toast.Show("Theme: "+msg.Theme.DisplayName, toast.KindInfo, defaultToastWindow))

	case themepicker.CancelledMsg:
		if prev, ok := m.opts.Registry.Get(m.pickerSaved); ok {
			m.applyTheme(prev)
		}
		m.statusMsg = "Theme unchanged (" + m.activeTheme.DisplayName + ")"
		return m, toastCmd

	case confirm.ResultMsg:
		switch {
		case msg.ID == confirmLogoutID && msg.Confirmed:
			return m, tea.Batch(toastCmd, m.logoutCmd())
		case strings.HasPrefix(msg.ID, confirmUserDelPrefix) && msg.Confirmed:
			return m, tea.Batch(toastCmd, m.handleUserDeleteConfirm(strings.TrimPrefix(msg.ID, confirmUserDelPrefix)))
		case strings.HasPrefix(msg.ID, confirmGroupDelPrefix) && msg.Confirmed:
			if gid, err := strconv.Atoi(strings.TrimPrefix(msg.ID, confirmGroupDelPrefix)); err == nil {
				return m, tea.Batch(toastCmd, m.handleGroupDeleteConfirm(gid))
			}
		}
		return m, toastCmd

	case form.SubmitMsg:
		switch {
		case msg.ID == formGroupCreateID || strings.HasPrefix(msg.ID, formGroupEditPrefix):
			return m, tea.Batch(toastCmd, m.handleGroupFormSubmit(msg))
		case strings.HasPrefix(msg.ID, formPasswordPrefix):
			return m, tea.Batch(toastCmd, m.handlePasswordFormSubmit(msg))
		case msg.ID == formResetStep1ID || msg.ID == formResetStep2ID:
			return m, tea.Batch(toastCmd, m.handleResetFormSubmit(msg))
		default:
			return m, tea.Batch(toastCmd, m.handleUserFormSubmit(msg))
		}

	case form.CancelledMsg:
		return m, toastCmd

	case multiselect.SubmitMsg:
		return m, tea.Batch(toastCmd, m.handleMembershipSubmit(msg))

	case multiselect.CancelledMsg:
		return m, toastCmd

	case mutationDoneMsg:
		if msg.sessionGen != m.sessionGen {
			return m, toastCmd
		}
		var cmds []tea.Cmd
		if toastCmd != nil {
			cmds = append(cmds, toastCmd)
		}
		if msg.err != nil {
			m.errMsg = msg.err.Error()
			m.statusMsg = "Action failed"
			cmds = append(cmds, m.toast.Show(msg.err.Error(), toast.KindError, defaultToastWindow))
		} else {
			m.errMsg = ""
			m.statusMsg = msg.summary
			cmds = append(cmds, m.toast.Show(msg.summary, toast.KindInfo, defaultToastWindow))
		}
		if msg.refresh && m.connected && m.opts.Client != nil {
			cmds = append(cmds, m.fetchDataCmd())
		}
		return m, tea.Batch(cmds...)

	case directory.ActivateMsg:
		switch m.activeTab {
		case TabUsers:
			if ok, reason := m.canEditUser(msg.Item.ID); !ok {
				return m, tea.Batch(toastCmd, m.toast.Show(reason, toast.KindWarn, defaultToastWindow))
			}
			return m, tea.Batch(toastCmd, m.openEditUserForm(msg.Item.ID))
		case TabGroups:
			if ok, reason := m.canManageDirectory(); !ok {
				return m, tea.Batch(toastCmd, m.toast.Show(reason, toast.KindWarn, defaultToastWindow))
			}
			if gid, err := strconv.Atoi(msg.Item.ID); err == nil {
				return m, tea.Batch(toastCmd, m.openEditGroupForm(gid))
			}
		}
		m.statusMsg = "Selected " + msg.Item.Label
		return m, toastCmd

	case DataLoadedMsg:
		if msg.sessionGen != m.sessionGen {
			return m, toastCmd
		}
		if msg.Err != nil {
			m.errMsg = msg.Err.Error()
			m.statusMsg = "Refresh failed"
			return m, tea.Batch(toastCmd, m.toast.Show("Refresh failed: "+msg.Err.Error(), toast.KindError, defaultToastWindow))
		}
		m.rawUsers = msg.Users
		m.rawGroups = msg.Groups
		m.rawSchema = msg.Schema
		m.errMsg = ""
		m.refreshViewItems()
		m.statusMsg = fmt.Sprintf("Loaded %d users, %d groups", len(m.rawUsers), len(m.rawGroups))
		return m, toastCmd

	case tea.MouseMotionMsg:
		if m.draggingDivider && m.width > 0 {
			ratio := float64(msg.X) / float64(m.width)
			if ratio < minSplitRatio {
				ratio = minSplitRatio
			}
			if ratio > maxSplitRatio {
				ratio = maxSplitRatio
			}
			m.splitRatio = ratio
			return m, toastCmd
		}
		if m.zones != nil {
			if id, ok := m.zones.Hit(msg.X, msg.Y); ok {
				m.hoveredZone = id
			} else {
				m.hoveredZone = ""
			}
		}
		if m.picker.IsOpen() {
			var cmd tea.Cmd
			m.picker, cmd = m.picker.Update(msg, m.zones)
			return m, tea.Batch(toastCmd, cmd)
		}
		if m.confirm.IsOpen() {
			var cmd tea.Cmd
			m.confirm, cmd = m.confirm.Update(msg, m.zones)
			return m, tea.Batch(toastCmd, cmd)
		}
		if m.form.IsOpen() {
			var cmd tea.Cmd
			m.form, cmd = m.form.Update(msg, m.zones)
			return m, tea.Batch(toastCmd, cmd)
		}
		if m.multi.IsOpen() {
			var cmd tea.Cmd
			m.multi, cmd = m.multi.Update(msg, m.zones)
			return m, tea.Batch(toastCmd, cmd)
		}
		if m.mode == modeLogin {
			var cmd tea.Cmd
			m.loginView, cmd = m.loginView.Update(msg, m.zones)
			return m, tea.Batch(toastCmd, cmd)
		}
		view := m.activeView()
		updated, cmd := view.Update(msg, m.zones)
		*view = updated
		return m, tea.Batch(toastCmd, cmd)

	case tea.MouseReleaseMsg:
		if m.draggingDivider {
			m.draggingDivider = false
			return m, toastCmd
		}
		return m, toastCmd

	case tea.MouseClickMsg:
		if msg.Button == tea.MouseLeft && m.zones != nil {
			if m.picker.IsOpen() {
				var cmd tea.Cmd
				m.picker, cmd = m.picker.Update(msg, m.zones)
				return m, tea.Batch(toastCmd, cmd)
			}
			if m.confirm.IsOpen() {
				var cmd tea.Cmd
				m.confirm, cmd = m.confirm.Update(msg, m.zones)
				return m, tea.Batch(toastCmd, cmd)
			}
			if m.form.IsOpen() {
				var cmd tea.Cmd
				m.form, cmd = m.form.Update(msg, m.zones)
				return m, tea.Batch(toastCmd, cmd)
			}
			if m.multi.IsOpen() {
				var cmd tea.Cmd
				m.multi, cmd = m.multi.Update(msg, m.zones)
				return m, tea.Batch(toastCmd, cmd)
			}
			if id, ok := m.zones.Hit(msg.X, msg.Y); ok {
				switch id {
				case "header.theme":
					m.openThemePicker()
					return m, toastCmd
				case "header.auth":
					if m.connected {
						m.confirm.Open(confirmLogoutID, "Sign out?", "Revoke this session token and return to the login screen.")
					} else {
						m.mode = modeLogin
					}
					return m, toastCmd
				case "tab.0":
					m.activeTab = TabUsers
					return m, toastCmd
				case "tab.1":
					m.activeTab = TabGroups
					return m, toastCmd
				case "tab.2":
					m.activeTab = TabSchema
					return m, toastCmd
				case "pane.divider":
					m.draggingDivider = true
					return m, toastCmd
				}
			}
			if m.mode == modeLogin {
				var cmd tea.Cmd
				m.loginView, cmd = m.loginView.Update(msg, m.zones)
				return m, tea.Batch(toastCmd, cmd)
			}
			view := m.activeView()
			updated, cmd := view.Update(msg, m.zones)
			*view = updated
			return m, tea.Batch(toastCmd, cmd)
		}
		return m, toastCmd

	case tea.MouseWheelMsg:
		if m.picker.IsOpen() {
			var cmd tea.Cmd
			m.picker, cmd = m.picker.Update(msg, m.zones)
			return m, tea.Batch(toastCmd, cmd)
		}
		if m.multi.IsOpen() {
			var cmd tea.Cmd
			m.multi, cmd = m.multi.Update(msg, m.zones)
			return m, tea.Batch(toastCmd, cmd)
		}
		if m.confirm.IsOpen() || m.form.IsOpen() {
			return m, toastCmd
		}
		if m.mode == modeWorkspace {
			view := m.activeView()
			updated, cmd := view.Update(msg, m.zones)
			*view = updated
			return m, tea.Batch(toastCmd, cmd)
		}
		return m, toastCmd

	case tea.KeyPressMsg:
		if msg.String() == "ctrl+c" {
			return m, tea.Quit
		}
		if m.picker.IsOpen() {
			var cmd tea.Cmd
			m.picker, cmd = m.picker.Update(msg, m.zones)
			return m, tea.Batch(toastCmd, cmd)
		}
		if m.confirm.IsOpen() {
			var cmd tea.Cmd
			m.confirm, cmd = m.confirm.Update(msg, m.zones)
			return m, tea.Batch(toastCmd, cmd)
		}
		if m.form.IsOpen() {
			var cmd tea.Cmd
			m.form, cmd = m.form.Update(msg, m.zones)
			return m, tea.Batch(toastCmd, cmd)
		}
		if m.multi.IsOpen() {
			var cmd tea.Cmd
			m.multi, cmd = m.multi.Update(msg, m.zones)
			return m, tea.Batch(toastCmd, cmd)
		}
		if m.mode == modeLogin {
			if msg.String() == "T" {
				m.openThemePicker()
				return m, toastCmd
			}
			var cmd tea.Cmd
			m.loginView, cmd = m.loginView.Update(msg, m.zones)
			return m, tea.Batch(toastCmd, cmd)
		}
		if m.filter.Active() {
			switch msg.String() {
			case "esc":
				m.filter.Clear()
				m.refreshViewItems()
				return m, toastCmd
			case "enter":
				m.filter.Deactivate()
				return m, toastCmd
			}
			var cmd tea.Cmd
			m.filter, cmd = m.filter.Update(msg)
			m.refreshViewItems()
			return m, tea.Batch(toastCmd, cmd)
		}
		next, cmd := m.updateWorkspaceKey(msg)
		return next, tea.Batch(toastCmd, cmd)
	}

	return m, toastCmd
}

func (m *App) openThemePicker() {
	m.pickerSaved = m.themeName
	m.picker.Open(m.themeName)
}

func (m App) updateWorkspaceKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch {
	case key.Matches(msg, m.keys.Quit):
		return m, tea.Quit
	case key.Matches(msg, m.keys.Help):
		m.help.ShowAll = !m.help.ShowAll
		return m, nil
	case key.Matches(msg, m.keys.Filter):
		return m, m.filter.Activate()
	case key.Matches(msg, m.keys.NextTab):
		m.activeTab = (m.activeTab + 1) % tabCount
		return m, nil
	case key.Matches(msg, m.keys.PrevTab):
		m.activeTab = (m.activeTab - 1 + tabCount) % tabCount
		return m, nil
	case key.Matches(msg, m.keys.TabUsers):
		m.activeTab = TabUsers
		return m, nil
	case key.Matches(msg, m.keys.TabGroups):
		m.activeTab = TabGroups
		return m, nil
	case key.Matches(msg, m.keys.TabSchema):
		m.activeTab = TabSchema
		return m, nil
	case key.Matches(msg, m.keys.Create):
		if ok, reason := m.canManageDirectory(); !ok {
			return m, m.toast.Show(reason, toast.KindWarn, defaultToastWindow)
		}
		switch m.activeTab {
		case TabUsers:
			return m, m.openCreateUserForm()
		case TabGroups:
			return m, m.openCreateGroupForm()
		}
		return m, nil
	case key.Matches(msg, m.keys.Edit):
		switch m.activeTab {
		case TabUsers:
			if item, ok := m.usersView.Selected(); ok {
				if allowed, reason := m.canEditUser(item.ID); !allowed {
					return m, m.toast.Show(reason, toast.KindWarn, defaultToastWindow)
				}
				return m, m.openEditUserForm(item.ID)
			}
		case TabGroups:
			if ok, reason := m.canManageDirectory(); !ok {
				return m, m.toast.Show(reason, toast.KindWarn, defaultToastWindow)
			}
			if item, ok := m.groupsView.Selected(); ok {
				if gid, err := strconv.Atoi(item.ID); err == nil {
					return m, m.openEditGroupForm(gid)
				}
			}
		}
		return m, nil
	case key.Matches(msg, m.keys.Delete):
		if ok, reason := m.canManageDirectory(); !ok {
			return m, m.toast.Show(reason, toast.KindWarn, defaultToastWindow)
		}
		switch m.activeTab {
		case TabUsers:
			m.openDeleteUserConfirm()
		case TabGroups:
			return m, m.openDeleteGroupConfirm()
		}
		return m, nil
	case key.Matches(msg, m.keys.Members):
		if ok, reason := m.canManageDirectory(); !ok {
			return m, m.toast.Show(reason, toast.KindWarn, defaultToastWindow)
		}
		switch m.activeTab {
		case TabUsers:
			return m, m.openUserMembershipsModal()
		case TabGroups:
			return m, m.openGroupMembersModal()
		}
		return m, nil
	case key.Matches(msg, m.keys.SetPassword):
		if m.activeTab == TabUsers {
			if item, ok := m.usersView.Selected(); ok {
				return m, m.openSetPasswordModal(item.ID)
			}
		}
		return m, nil
	case key.Matches(msg, m.keys.CycleTheme):
		next := m.opts.Registry.Next(m.themeName)
		m.applyTheme(next)
		m.persistTheme(next.Name)
		m.statusMsg = "Theme: " + next.DisplayName
		return m, m.toast.Show("Theme: "+next.DisplayName, toast.KindInfo, defaultToastWindow)
	case key.Matches(msg, m.keys.ThemePicker):
		m.openThemePicker()
		return m, nil
	case key.Matches(msg, m.keys.Logout):
		if m.connected {
			m.confirm.Open(confirmLogoutID, "Sign out?", "Revoke this session token and return to the login screen.")
		} else {
			m.mode = modeLogin
		}
		return m, nil
	case key.Matches(msg, m.keys.Refresh):
		if !m.connected {
			return m, m.toast.Show("Demo mode — sign in to refresh live data", toast.KindWarn, defaultToastWindow)
		}
		m.statusMsg = "Refreshing..."
		return m, m.fetchDataCmd()
	}

	view := m.activeView()
	updated, cmd := view.Update(msg, m.zones)
	*view = updated
	return m, cmd
}

// View renders the full alternate-screen [tea.View] with optional mouse tracking.
func (m App) View() tea.View {
	w := m.width
	if w <= 0 {
		w = 100
	}
	h := m.height
	if h <= 0 {
		h = 30
	}

	if m.zones != nil {
		m.zones.Reset()
	}

	var screen string
	if m.mode == modeLogin {
		header := m.renderHeader(w)
		headerH := lipgloss.Height(header)
		bodyH := max(h-headerH, 10)
		body := m.loginView.View(w, bodyH, headerH, m.zones)
		screen = lipgloss.JoinVertical(lipgloss.Left, header, body)
	} else {
		header := m.renderHeader(w)
		tabBar := m.renderTabBar(w)
		footer := m.renderFooter(w)
		originY := lipgloss.Height(header) + lipgloss.Height(tabBar)

		var filterBar string
		if m.filter.Active() || m.filter.Value() != "" {
			filterBar = m.filter.View()
			originY += lipgloss.Height(filterBar)
		}

		bodyH := max(h-originY-lipgloss.Height(footer), 5)
		divHovered := m.hoveredZone == "pane.divider" || m.draggingDivider
		body := m.activeView().View(w, bodyH, originY, m.splitRatio, divHovered, m.zones)

		parts := []string{header, tabBar}
		if filterBar != "" {
			parts = append(parts, filterBar)
		}
		parts = append(parts, body, footer)
		screen = lipgloss.JoinVertical(lipgloss.Left, parts...)
	}

	if m.picker.IsOpen() {
		modal := m.picker.View(w, h, m.zones)
		screen = lipgloss.Place(w, h, lipgloss.Center, lipgloss.Center, modal)
	} else if m.confirm.IsOpen() {
		modal := m.confirm.View(w, h, m.zones)
		screen = lipgloss.Place(w, h, lipgloss.Center, lipgloss.Center, modal)
	} else if m.form.IsOpen() {
		modal := m.form.View(w, h, m.zones)
		screen = lipgloss.Place(w, h, lipgloss.Center, lipgloss.Center, modal)
	} else if m.multi.IsOpen() {
		modal := m.multi.View(w, h, m.zones)
		screen = lipgloss.Place(w, h, lipgloss.Center, lipgloss.Center, modal)
	}

	v := tea.NewView(screen)
	v.AltScreen = true
	v.WindowTitle = "lldap-tui"
	if m.mouseEnabled {
		v.MouseMode = tea.MouseModeAllMotion
	} else {
		v.MouseMode = tea.MouseModeNone
	}
	return v
}

func (m App) renderHeader(width int) string {
	title := m.styles.Title.Render("◈ lldap-tui")
	ver := m.styles.Muted.Render(m.opts.Version)

	themeStyle := m.styles.Badge
	if m.hoveredZone == "header.theme" {
		themeStyle = m.styles.BadgeHover
	}
	themeBadge := themeStyle.Render("theme: " + m.activeTheme.DisplayName)

	var authBadge string
	if m.connected {
		label := "CONNECTED"
		if m.currentUser != "" {
			label = m.currentUser
			if m.claims.IsAdmin() {
				label += " ★"
			} else if m.isSelfService() {
				label += " (self)"
			}
		}
		authBadge = m.styles.BadgeOK.Render(label)
	} else {
		authBadge = m.styles.BadgeWarn.Render("DEMO MODE")
	}

	left := lipgloss.JoinHorizontal(lipgloss.Center, title, " ", ver)
	right := lipgloss.JoinHorizontal(lipgloss.Center, themeBadge, " ", authBadge)
	gap := max(width-lipgloss.Width(left)-lipgloss.Width(right)-2, 1)

	if m.zones != nil {
		tw := lipgloss.Width(themeBadge)
		aw := lipgloss.Width(authBadge)
		rightStartX := 1 + lipgloss.Width(left) + gap
		m.zones.Register("header.theme", layout.Rect{X: rightStartX, Y: 0, W: tw, H: 1})
		m.zones.Register("header.auth", layout.Rect{X: rightStartX + tw + 1, Y: 0, W: aw, H: 1})
	}

	return m.styles.Header.Width(width).Render(left + strings.Repeat(" ", gap) + right)
}

func (m App) renderTabBar(width int) string {
	tabs := []Tab{TabUsers, TabGroups, TabSchema}
	rendered := make([]string, len(tabs))
	x := 1
	for i, tab := range tabs {
		label := fmt.Sprintf("%d %s", i+1, tab.String())
		zoneID := fmt.Sprintf("tab.%d", i)
		style := m.styles.TabInactive
		switch {
		case tab == m.activeTab:
			style = m.styles.TabActive
		case m.hoveredZone == zoneID:
			style = m.styles.TabHover
		}
		r := style.Render(label)
		rendered[i] = r
		if m.zones != nil {
			w := lipgloss.Width(r)
			m.zones.Register(zoneID, layout.Rect{X: x, Y: 1, W: w, H: 1})
			x += w
		}
	}
	return m.styles.TabBar.Width(width).Render(lipgloss.JoinHorizontal(lipgloss.Left, rendered...))
}

func (m App) renderFooter(width int) string {
	status := m.statusMsg
	if m.toast.Active() {
		status = m.toast.View()
	} else if m.errMsg != "" {
		status = m.styles.BadgeErr.Render("ERROR") + " " + m.errMsg
	}
	statusLine := m.styles.StatusBar.Width(width).Render(status)
	helpLine := m.styles.StatusBar.Width(width).Render(m.help.View(m.keys.forContext(m.activeTab, m.isAdmin())))
	return lipgloss.JoinVertical(lipgloss.Left, statusLine, helpLine)
}

func demoData() ([]lldap.User, []lldap.Group, *lldap.Schema) {
	admins := lldap.Group{ID: 1, DisplayName: "lldap_admin"}
	devs := lldap.Group{ID: 2, DisplayName: "developers"}
	u := []lldap.User{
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

	g := []lldap.Group{
		{
			ID:           1,
			DisplayName:  "lldap_admin",
			CreationDate: "2026-01-15T10:00:00Z",
			UUID:         "10000000-0000-0000-0000-000000000001",
			Users:        []lldap.User{u[0], u[1]},
		},
		{
			ID:           2,
			DisplayName:  "developers",
			CreationDate: "2026-02-01T12:00:00Z",
			UUID:         "10000000-0000-0000-0000-000000000002",
			Users:        []lldap.User{u[1], u[2]},
		},
	}

	s := &lldap.Schema{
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

	return u, g, s
}
