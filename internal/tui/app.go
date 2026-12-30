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
	"github.com/pixelrazor/lldap-tui/internal/logging"
	"github.com/pixelrazor/lldap-tui/internal/session"
	"github.com/pixelrazor/lldap-tui/internal/theme"
	"github.com/pixelrazor/lldap-tui/internal/tui/components/confirm"
	"github.com/pixelrazor/lldap-tui/internal/tui/components/contextmenu"
	"github.com/pixelrazor/lldap-tui/internal/tui/components/filter"
	"github.com/pixelrazor/lldap-tui/internal/tui/components/form"
	"github.com/pixelrazor/lldap-tui/internal/tui/components/logdrawer"
	"github.com/pixelrazor/lldap-tui/internal/tui/components/multiselect"
	"github.com/pixelrazor/lldap-tui/internal/tui/components/palette"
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

	tabCount              = 3
	confirmLogoutID       = "logout"
	defaultSplitRatio     = 0.38
	minSplitRatio         = 0.22
	maxSplitRatio         = 0.65
	confirmKeyringFileID  = "storage.keyring_file"
	configDocsHeadlessURL = "https://github.com/pixelrazor/lldap-tui/blob/main/docs/configuration.md#headless-servers-no-desktop-keyring"
	defaultToastWindow    = 4 * time.Second
)

type keyringProbeResultMsg struct {
	err error
}

type configPersistResultMsg struct {
	op  string
	err error
}

type tokenPersistResultMsg struct {
	url        string
	user       string
	token      string
	client     *lldap.Client
	err        error
	sessionGen uint64
}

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
	LogBuffer    *logging.RingBuffer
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

	picker      themepicker.Model
	confirm     confirm.Model
	form        form.Model
	multi       multiselect.Model
	palette     palette.Model
	contextMenu contextmenu.Model
	logDrawer   logdrawer.Model
	toast       toast.Model
	filter      filter.Model

	rawUsers  []lldap.User
	rawGroups []lldap.Group
	rawSchema *lldap.Schema

	connected           bool
	pendingAuth         bool
	sessionGen          uint64
	claims              lldap.JWTClaims
	currentURL          string
	currentUser         string
	pendingTokenURL     string
	pendingTokenUser    string
	pendingRefreshToken string
	statusMsg           string
	errMsg              string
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
			AuthMethod:    opts.Config.EffectiveAuthMethod(),
			Timeout:       timeout,
			StoragePolicy: opts.SessionStore.Policy(),
			Styles:        styles,
			Logger:        opts.Logger,
		}),
		usersView:   users.New(styles),
		groupsView:  groups.New(styles),
		schemaView:  schema.New(styles),
		picker:      themepicker.New(opts.Registry, styles),
		confirm:     confirm.New(styles),
		form:        form.New(styles),
		multi:       multiselect.New(styles),
		palette:     palette.New(styles),
		contextMenu: contextmenu.New(styles),
		logDrawer:   logdrawer.New(opts.LogBuffer, styles),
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
		if app.pendingAuth {
			app.statusMsg = "Restoring saved session for " + opts.Config.Username + "..."
		} else {
			app.statusMsg = "Sign in to connect to LLDAP, or choose Demo Mode"
		}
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
	} else if !m.opts.DemoMode && m.shouldPromptKeyringFallback() {
		cmds = append(cmds, m.probeKeyringCmd())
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
	var userSchema, groupSchema *lldap.AttributeList
	if m.rawSchema != nil {
		userSchema = &m.rawSchema.UserSchema
		groupSchema = &m.rawSchema.GroupSchema
	}
	m.usersView.SetItems(users.BuildItems(m.rawUsers, userSchema, q))
	m.groupsView.SetItems(groups.BuildItems(m.rawGroups, groupSchema, q))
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
	m.palette.SetStyles(m.styles)
	m.contextMenu.SetStyles(m.styles)
	m.logDrawer.SetStyles(m.styles)
	m.toast.SetStyles(m.styles)
	m.filter.SetStyles(m.styles)
}

func (m *App) persistTheme(name string) tea.Cmd {
	m.opts.Config.Theme = name
	if m.opts.ConfigPath == "" {
		return nil
	}
	path, fallback := m.opts.ConfigPath, m.opts.Config
	return func() tea.Msg {
		return configPersistResultMsg{op: "theme", err: config.SaveTheme(path, fallback, name)}
	}
}

func (m *App) persistConnection(url, username string) tea.Cmd {
	m.opts.Config.URL = url
	m.opts.Config.Username = username
	if m.opts.ConfigPath == "" {
		return nil
	}
	path, fallback := m.opts.ConfigPath, m.opts.Config
	return func() tea.Msg {
		return configPersistResultMsg{op: "connection", err: config.SaveConnection(path, fallback, url, username)}
	}
}

func (m *App) attachTokenRefreshCallback(client *lldap.Client, url, username string) {
	if client == nil || m.opts.SessionStore.Policy() == session.PolicyNone {
		return
	}
	store := m.opts.SessionStore
	client.SetOnTokenRefreshed(func(tok lldap.AuthTokens) {
		if tok.RefreshToken != "" {
			sctx, scancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer scancel()
			_ = store.Set(sctx, url, username, tok.RefreshToken)
		}
	})
}

func (m *App) activeView() *directory.Model {
	if !m.isAdmin() {
		return &m.usersView
	}
	switch m.activeTab {
	case TabGroups:
		return &m.groupsView
	case TabSchema:
		return &m.schemaView
	default:
		return &m.usersView
	}
}

func (m App) isDemo() bool {
	return !m.connected || m.opts.Client == nil
}

func (m *App) notifyInfo(msg string) tea.Cmd {
	m.statusMsg = msg
	return m.toast.Show(msg, toast.KindInfo, defaultToastWindow)
}

func (m App) hasOpenModal() bool {
	return m.contextMenu.IsOpen() || m.palette.IsOpen() || m.picker.IsOpen() || m.confirm.IsOpen() || m.form.IsOpen() || m.multi.IsOpen()
}

func (m App) shouldPromptKeyringFallback() bool {
	return !m.opts.DemoMode &&
		!m.opts.Config.KeyringPrompted &&
		m.opts.SessionStore != nil &&
		m.opts.SessionStore.Policy() == session.PolicyKeyring
}

func (m App) probeKeyringCmd() tea.Cmd {
	prober, ok := m.opts.SessionStore.(session.Prober)
	if !ok {
		return nil
	}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		return keyringProbeResultMsg{err: prober.Probe(ctx)}
	}
}

func (m *App) openKeyringFallbackPrompt() {
	m.opts.Config.KeyringPrompted = true
	m.confirm.Open(
		confirmKeyringFileID,
		"No OS keyring detected",
		"Save sessions to a private file to stay signed in?\nOnly a revocable token is stored — never your password.",
	)
	m.confirm.SetLabels("No", "Save to file")
	m.confirm.SetLink("More info: ", "Config docs ↗", configDocsHeadlessURL)
}

func (m *App) handleKeyringFallbackConfirm(useFile bool) tea.Cmd {
	m.opts.Config.KeyringPrompted = true
	pendingURL, pendingUser, pendingToken := m.pendingTokenURL, m.pendingTokenUser, m.pendingRefreshToken
	m.pendingTokenURL, m.pendingTokenUser, m.pendingRefreshToken = "", "", ""

	var cmds []tea.Cmd
	if useFile {
		store, err := session.NewStore(session.PolicyFile, "")
		if err != nil {
			if m.opts.Logger != nil {
				m.opts.Logger.Warn("failed to initialize file session store", "err", err)
			}
			return m.toast.Show("Could not enable file session storage: "+err.Error(), toast.KindError, defaultToastWindow)
		}
		m.opts.SessionStore = store
		m.opts.Config.TokenStorage = string(session.PolicyFile)
		if m.opts.ConfigPath != "" {
			path, fallback := m.opts.ConfigPath, m.opts.Config
			cmds = append(cmds, func() tea.Msg {
				return configPersistResultMsg{
					op:  "token_storage",
					err: config.SaveTokenStorage(path, fallback, string(session.PolicyFile), true),
				}
			})
		}
		m.loginView.SetStorageInfo(session.PolicyFile, "")
		if pendingToken != "" && pendingURL != "" && pendingUser != "" {
			client := m.opts.Client
			gen := m.sessionGen
			cmds = append(cmds, func() tea.Msg {
				ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
				defer cancel()
				err := store.Set(ctx, pendingURL, pendingUser, pendingToken)
				return tokenPersistResultMsg{
					url:        pendingURL,
					user:       pendingUser,
					token:      pendingToken,
					client:     client,
					err:        err,
					sessionGen: gen,
				}
			})
		}
		cmds = append(cmds, m.toast.Show("Sessions will be saved to a private file", toast.KindInfo, defaultToastWindow))
		return tea.Batch(cmds...)
	}

	m.opts.SessionStore = session.NewMemoryStore()
	m.opts.Config.TokenStorage = string(session.PolicyNone)
	if m.opts.ConfigPath != "" {
		path, fallback := m.opts.ConfigPath, m.opts.Config
		cmds = append(cmds, func() tea.Msg {
			return configPersistResultMsg{
				op:  "token_storage",
				err: config.SaveTokenStorage(path, fallback, string(session.PolicyNone), true),
			}
		})
	}
	m.loginView.SetStorageInfo(session.PolicyNone, "")
	return tea.Batch(cmds...)
}

func (m *App) dispatchActiveModal(msg tea.Msg) (handled bool, cmd tea.Cmd) {
	switch {
	case m.contextMenu.IsOpen():
		m.contextMenu, cmd = m.contextMenu.Update(msg, m.zones)
		return true, cmd
	case m.palette.IsOpen():
		m.palette, cmd = m.palette.Update(msg, m.zones)
		return true, cmd
	case m.picker.IsOpen():
		m.picker, cmd = m.picker.Update(msg, m.zones)
		return true, cmd
	case m.confirm.IsOpen():
		if _, isWheel := msg.(tea.MouseWheelMsg); !isWheel {
			m.confirm, cmd = m.confirm.Update(msg, m.zones)
		}
		return true, cmd
	case m.form.IsOpen():
		if _, isWheel := msg.(tea.MouseWheelMsg); !isWheel {
			m.form, cmd = m.form.Update(msg, m.zones)
		}
		return true, cmd
	case m.multi.IsOpen():
		m.multi, cmd = m.multi.Update(msg, m.zones)
		return true, cmd
	default:
		return false, nil
	}
}

func (m App) renderActiveModal(w, h int) (string, bool) {
	switch {
	case m.palette.IsOpen():
		return m.palette.View(w, h, m.zones), true
	case m.picker.IsOpen():
		return m.picker.View(w, h, m.zones), true
	case m.confirm.IsOpen():
		return m.confirm.View(w, h, m.zones), true
	case m.form.IsOpen():
		return m.form.View(w, h, m.zones), true
	case m.multi.IsOpen():
		return m.multi.View(w, h, m.zones), true
	default:
		return "", false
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
			// Non-fatal: older servers or restricted proxies may omit schema for regular users.
			s, _ := client.GetSchema(ctx)
			var users []lldap.User
			if u != nil {
				users = []lldap.User{*u}
			}
			return DataLoadedMsg{
				Users:      users,
				Groups:     selfServiceGroups(u),
				Schema:     s,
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

	case configPersistResultMsg:
		if msg.err != nil && m.opts.Logger != nil {
			m.opts.Logger.Warn("failed to persist config update", "op", msg.op, "err", msg.err)
		}
		return m, toastCmd

	case tokenPersistResultMsg:
		if msg.sessionGen != m.sessionGen {
			return m, toastCmd
		}
		if msg.err == nil {
			m.attachTokenRefreshCallback(msg.client, msg.url, msg.user)
		} else if errors.Is(msg.err, session.ErrKeyringUnavailable) {
			if m.shouldPromptKeyringFallback() && !m.hasOpenModal() {
				m.pendingTokenURL = msg.url
				m.pendingTokenUser = msg.user
				m.pendingRefreshToken = msg.token
				m.openKeyringFallbackPrompt()
			} else if m.opts.Logger != nil {
				m.opts.Logger.Debug("keyring unavailable; session kept in memory")
			}
		} else if m.opts.Logger != nil {
			m.opts.Logger.Warn("failed to store refresh token", "err", msg.err)
		}
		return m, toastCmd

	case keyringProbeResultMsg:
		if errors.Is(msg.err, session.ErrKeyringUnavailable) && m.shouldPromptKeyringFallback() && !m.hasOpenModal() {
			m.openKeyringFallbackPrompt()
		} else if msg.err != nil && m.opts.Logger != nil {
			m.opts.Logger.Debug("keyring probe unavailable", "err", msg.err)
		}
		return m, toastCmd

	case sessionRefreshResultMsg:
		if msg.sessionGen != m.sessionGen {
			return m, toastCmd
		}
		m.pendingAuth = false
		if msg.err != nil {
			m.statusMsg = "Sign in to connect to LLDAP, or choose Demo Mode"
			if errors.Is(msg.err, session.ErrKeyringUnavailable) {
				if m.shouldPromptKeyringFallback() && !m.hasOpenModal() {
					m.openKeyringFallbackPrompt()
				}
			} else if !errors.Is(msg.err, session.ErrNotFound) {
				m.statusMsg = "Saved session could not be restored — please sign in"
				m.loginView.SetNotice("Saved session expired or server unreachable — please sign in.", true)
			}
			if m.opts.Logger != nil {
				m.opts.Logger.Debug("cached session refresh skipped", "err", msg.err)
			}
			return m, toastCmd
		}
		m.sessionGen++
		m.opts.Client = msg.client
		m.currentURL = m.opts.Config.URL
		m.connected = true
		m.mode = modeWorkspace
		m.claims = lldap.JWTClaims{}
		if parsed, err := lldap.ParseJWTClaims(msg.tokens.Token); err == nil {
			m.claims = parsed
			if parsed.User != "" {
				m.currentUser = parsed.User
			}
		}
		if m.currentUser == "" {
			m.currentUser = m.opts.Config.Username
		}
		if !m.isAdmin() {
			m.activeTab = TabUsers
		}
		m.statusMsg = "Restored session for " + m.currentUser
		return m, tea.Batch(toastCmd, m.toast.Show("Restored session for "+m.currentUser, toast.KindInfo, defaultToastWindow), m.fetchDataCmd())

	case login.SuccessMsg:
		m.sessionGen++
		m.pendingAuth = false
		prevURL, prevUser := m.opts.Config.URL, m.opts.Config.Username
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
		if !m.isAdmin() {
			m.activeTab = TabUsers
		}
		var cmds []tea.Cmd
		if toastCmd != nil {
			cmds = append(cmds, toastCmd)
		}
		if connCmd := m.persistConnection(msg.URL, msg.Username); connCmd != nil {
			cmds = append(cmds, connCmd)
		}
		switch {
		case msg.Remember && msg.Tokens.RefreshToken != "":
			store := m.opts.SessionStore
			url, user, token := msg.URL, msg.Username, msg.Tokens.RefreshToken
			client := msg.Client
			gen := m.sessionGen
			cmds = append(cmds, func() tea.Msg {
				ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
				defer cancel()
				err := store.Set(ctx, url, user, token)
				if err == nil && prevURL != "" && prevUser != "" && (prevURL != url || prevUser != user) {
					_ = store.Delete(ctx, prevURL, prevUser)
				}
				return tokenPersistResultMsg{
					url:        url,
					user:       user,
					token:      token,
					client:     client,
					err:        err,
					sessionGen: gen,
				}
			})
		case !msg.Remember && m.opts.SessionStore.Policy() != session.PolicyNone:
			store := m.opts.SessionStore
			url, user := msg.URL, msg.Username
			cmds = append(cmds, func() tea.Msg {
				ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
				defer cancel()
				_ = store.Delete(ctx, url, user)
				if prevURL != "" && prevUser != "" && (prevURL != url || prevUser != user) {
					_ = store.Delete(ctx, prevURL, prevUser)
				}
				return nil
			})
		}
		if m.opts.Logger != nil {
			m.opts.Logger.Info("entered workspace after login", "url", msg.URL, "user", msg.Username, "remember", msg.Remember)
		}
		m.statusMsg = "Signed in as " + msg.Username
		cmds = append(cmds, m.toast.Show("Signed in as "+msg.Username, toast.KindInfo, defaultToastWindow), m.fetchDataCmd())
		return m, tea.Batch(cmds...)

	case login.DemoMsg:
		m.enterDemoMode()
		return m, tea.Batch(toastCmd, m.toast.Show("Exploring demo data", toast.KindInfo, defaultToastWindow))

	case login.QuitMsg:
		return m, tea.Quit

	case login.ResetRequestedMsg:
		return m, tea.Batch(toastCmd, m.handleResetRequested(msg))

	case resetSettingsMsg:
		m.loginView.SetResetBusy(false)
		if m.mode != modeLogin {
			return m, toastCmd
		}
		if msg.err != nil {
			if m.opts.Logger != nil {
				m.opts.Logger.Warn("failed to fetch server settings", "url", msg.url, "err", msg.err)
			}
			errText := "Could not check server settings: " + msg.err.Error()
			m.loginView.SetError(errText)
			return m, tea.Batch(toastCmd, m.toast.Show(errText, toast.KindError, defaultToastWindow))
		}
		if !msg.enabled {
			if m.opts.Logger != nil {
				m.opts.Logger.Info("password reset disabled on server", "url", msg.url)
			}
			notice := "Password reset is not enabled on this server (SMTP not configured in LLDAP)."
			m.loginView.SetNotice(notice, true)
			return m, tea.Batch(toastCmd, m.toast.Show(notice, toast.KindWarn, defaultToastWindow))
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
			m.loginView.SetError("Could not send reset email. Please try again later.")
			return m, tea.Batch(toastCmd, m.toast.Show("Could not send reset email. Please try again later.", toast.KindError, defaultToastWindow))
		}
		return m, tea.Batch(toastCmd, m.toast.Show("If the account exists, a reset email was sent", toast.KindInfo, defaultToastWindow), m.openResetStep2Form(msg.url, ""))

	case resetDoneMsg:
		if msg.err != nil {
			errText := "Password reset failed: " + msg.err.Error()
			m.loginView.SetError(errText)
			return m, tea.Batch(toastCmd, m.toast.Show(errText, toast.KindError, defaultToastWindow))
		}
		m.statusMsg = "Password reset complete for " + msg.userID
		m.loginView.SetNotice(m.statusMsg, false)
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
		m.palette.Close()
		m.contextMenu.Close()
		m.logDrawer.Close()
		m.filter.Clear()
		m.rawUsers, m.rawGroups, m.rawSchema = nil, nil, nil
		m.refreshViewItems()
		m.loginView.ClearPassword()
		m.mode = modeLogin
		if m.opts.Logger != nil {
			if msg.err != nil {
				m.opts.Logger.Warn("logout returned warning", "err", msg.err)
			} else {
				m.opts.Logger.Info("signed out")
			}
		}
		return m, tea.Batch(toastCmd, m.toast.Show("Signed out", toast.KindInfo, defaultToastWindow))

	case contextmenu.SelectMsg:
		return m, tea.Batch(toastCmd, m.executePaletteCommand(msg.ID))

	case contextmenu.CancelledMsg:
		return m, toastCmd

	case palette.ExecuteMsg:
		return m, tea.Batch(toastCmd, m.executePaletteCommand(msg.ID))

	case palette.CancelledMsg:
		return m, toastCmd

	case themepicker.PreviewMsg:
		m.applyTheme(msg.Theme)
		return m, toastCmd

	case themepicker.SelectedMsg:
		m.applyTheme(msg.Theme)
		m.statusMsg = "Theme set to " + msg.Theme.DisplayName
		return m, tea.Batch(toastCmd, m.persistTheme(msg.Theme.Name), m.toast.Show("Theme: "+msg.Theme.DisplayName, toast.KindInfo, defaultToastWindow))

	case themepicker.CancelledMsg:
		if prev, ok := m.opts.Registry.Get(m.pickerSaved); ok {
			m.applyTheme(prev)
		}
		m.statusMsg = "Theme unchanged (" + m.activeTheme.DisplayName + ")"
		return m, toastCmd

	case confirm.ResultMsg:
		switch {
		case msg.ID == confirmKeyringFileID:
			return m, tea.Batch(toastCmd, m.handleKeyringFallbackConfirm(msg.Confirmed))
		case msg.ID == confirmLogoutID && msg.Confirmed:
			return m, tea.Batch(toastCmd, m.logoutCmd())
		case msg.Confirmed:
			if userID, ok := strings.CutPrefix(msg.ID, confirmUserDelPrefix); ok {
				return m, tea.Batch(toastCmd, m.handleUserDeleteConfirm(userID))
			}
			if rawGID, ok := strings.CutPrefix(msg.ID, confirmGroupDelPrefix); ok {
				if gid, err := strconv.Atoi(rawGID); err == nil {
					return m, tea.Batch(toastCmd, m.handleGroupDeleteConfirm(gid))
				}
			}
			if strings.HasPrefix(msg.ID, confirmSchemaAttrDelPrefix) || strings.HasPrefix(msg.ID, confirmSchemaClassDelPrefix) {
				return m, tea.Batch(toastCmd, m.handleSchemaDeleteConfirm(msg.ID))
			}
		}
		return m, toastCmd

	case form.SubmitMsg:
		switch {
		case msg.ID == formGroupCreateID || strings.HasPrefix(msg.ID, formGroupEditPrefix):
			return m, tea.Batch(toastCmd, m.handleGroupFormSubmit(msg))
		case msg.ID == formSchemaAttrCreateID || msg.ID == formSchemaClassCreateID:
			return m, tea.Batch(toastCmd, m.handleSchemaFormSubmit(msg))
		case strings.HasPrefix(msg.ID, formUserAttrsPrefix) || strings.HasPrefix(msg.ID, formGroupAttrsPrefix):
			return m, tea.Batch(toastCmd, m.handleAttributesFormSubmit(msg))
		case strings.HasPrefix(msg.ID, formPasswordPrefix):
			return m, tea.Batch(toastCmd, m.handlePasswordFormSubmit(msg))
		case msg.ID == formResetStep1ID || msg.ID == formResetStep2ID:
			return m, tea.Batch(toastCmd, m.handleResetFormSubmit(msg))
		case msg.ID == formUserCreateID || msg.ID == formUserEditID:
			return m, tea.Batch(toastCmd, m.handleUserFormSubmit(msg))
		default:
			if m.opts.Logger != nil {
				m.opts.Logger.Warn("unhandled form submission id", "id", msg.ID)
			}
			return m, toastCmd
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
			if m.opts.Logger != nil {
				m.opts.Logger.Warn("mutation failed", "summary", msg.summary, "err", msg.err)
			}
			m.errMsg = msg.err.Error()
			m.statusMsg = "Action failed"
			cmds = append(cmds, m.toast.Show(msg.err.Error(), toast.KindError, defaultToastWindow))
		} else {
			if m.opts.Logger != nil {
				m.opts.Logger.Debug("mutation succeeded", "summary", msg.summary)
			}
			m.errMsg = ""
			cmds = append(cmds, m.notifyInfo(msg.summary))
		}
		if msg.refresh && !m.isDemo() {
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

	case directory.ContextMenuMsg:
		m.openContextMenu(msg)
		return m, toastCmd

	case DataLoadedMsg:
		if msg.sessionGen != m.sessionGen {
			return m, toastCmd
		}
		if msg.Err != nil {
			if m.opts.Logger != nil {
				m.opts.Logger.Warn("directory refresh failed", "err", msg.Err)
			}
			m.errMsg = msg.Err.Error()
			m.statusMsg = "Refresh failed"
			return m, tea.Batch(toastCmd, m.toast.Show("Refresh failed: "+msg.Err.Error(), toast.KindError, defaultToastWindow))
		}
		if m.opts.Logger != nil {
			m.opts.Logger.Debug("directory data loaded", "users", len(msg.Users), "groups", len(msg.Groups))
		}
		m.rawUsers = msg.Users
		m.rawGroups = msg.Groups
		m.rawSchema = msg.Schema
		m.errMsg = ""
		m.refreshViewItems()
		if m.isSelfService() {
			m.statusMsg = "Loaded profile for " + m.effectiveUserID()
		} else {
			m.statusMsg = fmt.Sprintf("Loaded %d users, %d groups", len(m.rawUsers), len(m.rawGroups))
		}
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
		if handled, cmd := m.dispatchActiveModal(msg); handled {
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
		if m.zones == nil {
			return m, toastCmd
		}
		if msg.Button == tea.MouseRight && m.contextMenu.IsOpen() {
			if id, ok := m.zones.Hit(msg.X, msg.Y); ok && (id == "modal.contextmenu" || strings.HasPrefix(id, "contextmenu.")) {
				m.contextMenu.Close()
				return m, toastCmd
			}
			// Close and fall through so right-clicking another row re-targets in one click.
			m.contextMenu.Close()
		}
		if handled, cmd := m.dispatchActiveModal(msg); handled {
			return m, tea.Batch(toastCmd, cmd)
		}
		if msg.Button == tea.MouseRight {
			if m.mode == modeWorkspace {
				view := m.activeView()
				updated, cmd := view.Update(msg, m.zones)
				*view = updated
				return m, tea.Batch(toastCmd, cmd)
			}
			return m, toastCmd
		}
		if msg.Button == tea.MouseLeft {
			if id, ok := m.zones.Hit(msg.X, msg.Y); ok {
				if actionID, ok := strings.CutPrefix(id, "footer.action."); ok {
					return m, tea.Batch(toastCmd, m.executePaletteCommand(actionID))
				}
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
		if handled, cmd := m.dispatchActiveModal(msg); handled {
			return m, tea.Batch(toastCmd, cmd)
		}
		if m.mode == modeWorkspace {
			if m.logDrawer.IsOpen() && m.zones != nil {
				if id, ok := m.zones.Hit(msg.X, msg.Y); ok && id == "drawer.logs" {
					var cmd tea.Cmd
					m.logDrawer, cmd = m.logDrawer.Update(msg, m.zones)
					return m, tea.Batch(toastCmd, cmd)
				}
			}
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
		if handled, cmd := m.dispatchActiveModal(msg); handled {
			return m, tea.Batch(toastCmd, cmd)
		}
		if m.mode == modeLogin {
			if msg.String() == "ctrl+p" {
				return m, tea.Batch(toastCmd, m.openCommandPalette())
			}
			if msg.String() == "T" && !m.loginView.EditingText() {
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

	default:
		// Forward internal async/tick messages (such as loginResultMsg and
		// textinput cursor blink messages) to the active input owner.
		var cmds []tea.Cmd
		if toastCmd != nil {
			cmds = append(cmds, toastCmd)
		}
		switch {
		case m.palette.IsOpen():
			var cmd tea.Cmd
			m.palette, cmd = m.palette.Update(msg, m.zones)
			if cmd != nil {
				cmds = append(cmds, cmd)
			}
		case m.form.IsOpen():
			var cmd tea.Cmd
			m.form, cmd = m.form.Update(msg, m.zones)
			if cmd != nil {
				cmds = append(cmds, cmd)
			}
		case m.mode == modeLogin:
			var cmd tea.Cmd
			m.loginView, cmd = m.loginView.Update(msg, m.zones)
			if cmd != nil {
				cmds = append(cmds, cmd)
			}
		case m.filter.Active():
			var cmd tea.Cmd
			m.filter, cmd = m.filter.Update(msg)
			if cmd != nil {
				cmds = append(cmds, cmd)
			}
		}
		return m, tea.Batch(cmds...)
	}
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
		if !m.isAdmin() {
			return m, nil
		}
		m.activeTab = (m.activeTab + 1) % tabCount
		return m, nil
	case key.Matches(msg, m.keys.PrevTab):
		if !m.isAdmin() {
			return m, nil
		}
		m.activeTab = (m.activeTab - 1 + tabCount) % tabCount
		return m, nil
	case key.Matches(msg, m.keys.TabUsers):
		if !m.isAdmin() {
			return m, nil
		}
		m.activeTab = TabUsers
		return m, nil
	case key.Matches(msg, m.keys.TabGroups):
		if !m.isAdmin() {
			return m, nil
		}
		m.activeTab = TabGroups
		return m, nil
	case key.Matches(msg, m.keys.TabSchema):
		if !m.isAdmin() {
			return m, nil
		}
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
		case TabSchema:
			return m, m.openCreateSchemaAttrForm()
		}
		return m, nil
	case key.Matches(msg, m.keys.NewObjectClass):
		if m.activeTab != TabSchema {
			return m, nil
		}
		if ok, reason := m.canManageDirectory(); !ok {
			return m, m.toast.Show(reason, toast.KindWarn, defaultToastWindow)
		}
		return m, m.openCreateSchemaClassForm()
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
	case key.Matches(msg, m.keys.Attributes):
		switch m.activeTab {
		case TabUsers:
			if item, ok := m.usersView.Selected(); ok {
				return m, m.openUserAttributesForm(item.ID)
			}
		case TabGroups:
			if item, ok := m.groupsView.Selected(); ok {
				if gid, err := strconv.Atoi(item.ID); err == nil {
					return m, m.openGroupAttributesForm(gid)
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
		case TabSchema:
			return m, m.openDeleteSchemaItemConfirm()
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
		m.statusMsg = "Theme: " + next.DisplayName
		return m, tea.Batch(m.persistTheme(next.Name), m.toast.Show("Theme: "+next.DisplayName, toast.KindInfo, defaultToastWindow))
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
	case key.Matches(msg, m.keys.CommandPalette):
		return m, m.openCommandPalette()
	case key.Matches(msg, m.keys.LogDrawer):
		m.logDrawer.Toggle()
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
		footer := m.renderLoginFooter(w)
		headerH := lipgloss.Height(header)
		footerH := lipgloss.Height(footer)
		bodyH := max(h-headerH-footerH, 10)
		body := m.loginView.View(w, bodyH, headerH, m.zones)
		screen = lipgloss.JoinVertical(lipgloss.Left, header, body, footer)
	} else {
		header := m.renderHeader(w)
		statusLine := m.renderStatusLine(w)
		statusH := lipgloss.Height(statusLine)
		var fullHelp string
		helpH := 1
		if m.help.ShowAll {
			fullHelp = m.styles.StatusBar.Width(w).Render(m.help.View(m.keys.forContext(m.activeTab, m.isAdmin(), m.isSelfService())))
			helpH = lipgloss.Height(fullHelp)
		}
		footerH := statusH + helpH
		originY := lipgloss.Height(header)
		parts := []string{header}
		if m.isAdmin() {
			tabBar := m.renderTabBar(w)
			originY += lipgloss.Height(tabBar)
			parts = append(parts, tabBar)
		}

		var filterBar string
		if m.filter.Active() || m.filter.Value() != "" {
			filterBar = m.filter.View()
			originY += lipgloss.Height(filterBar)
			parts = append(parts, filterBar)
		}

		drawerH := 0
		if m.logDrawer.IsOpen() {
			drawerH = min(9, max(h-originY-footerH-5, 4))
		}
		bodyH := max(h-originY-footerH-drawerH, 5)
		divHovered := m.hoveredZone == "pane.divider" || m.draggingDivider
		body := m.activeView().View(w, bodyH, originY, m.splitRatio, divHovered, m.zones)

		parts = append(parts, body)
		if drawerH > 0 {
			parts = append(parts, m.logDrawer.View(w, drawerH, originY+bodyH, m.zones))
		}
		helpY := originY + bodyH + drawerH + statusH
		helpLine := fullHelp
		if !m.help.ShowAll {
			helpLine = m.renderFooterActions(w, helpY)
		}
		footer := lipgloss.JoinVertical(lipgloss.Left, statusLine, helpLine)
		parts = append(parts, footer)
		screen = lipgloss.JoinVertical(lipgloss.Left, parts...)
	}

	if m.contextMenu.IsOpen() {
		if box, ox, oy, ok := m.contextMenu.View(w, h, m.zones); ok {
			screen = lipgloss.NewCompositor(
				lipgloss.NewLayer(screen),
				lipgloss.NewLayer(box).X(ox).Y(oy).Z(1),
			).Render()
		}
	} else if modal, ok := m.renderActiveModal(w, h); ok {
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
	} else if m.mode == modeWorkspace {
		authBadge = m.styles.BadgeWarn.Render("DEMO MODE")
	}

	left := lipgloss.JoinHorizontal(lipgloss.Center, title, " ", ver)
	right := themeBadge
	if authBadge != "" {
		right = lipgloss.JoinHorizontal(lipgloss.Center, themeBadge, " ", authBadge)
	}
	gap := max(width-lipgloss.Width(left)-lipgloss.Width(right)-2, 1)

	if m.zones != nil {
		tw := lipgloss.Width(themeBadge)
		rightStartX := 1 + lipgloss.Width(left) + gap
		m.zones.Register("header.theme", layout.Rect{X: rightStartX, Y: 0, W: tw, H: 1})
		if authBadge != "" {
			aw := lipgloss.Width(authBadge)
			m.zones.Register("header.auth", layout.Rect{X: rightStartX + tw + 1, Y: 0, W: aw, H: 1})
		}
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

func (m App) renderLoginFooter(width int) string {
	status := m.statusMsg
	if m.toast.Active() {
		status = m.toast.View()
	}
	return m.styles.StatusBar.Width(width).Render(status)
}

func (m App) renderStatusLine(width int) string {
	status := m.statusMsg
	if m.toast.Active() {
		status = m.toast.View()
	} else if m.errMsg != "" {
		status = m.styles.BadgeErr.Render("ERROR") + " " + m.errMsg
	}
	return m.styles.StatusBar.Width(width).Render(status)
}
