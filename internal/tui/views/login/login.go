// Package login provides the interactive LLDAP authentication screen featuring
// URL, username, masked password input, remember-session toggle, and demo mode.
package login

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"charm.land/log/v2"

	"github.com/pixelrazor/lldap-tui/internal/config"
	"github.com/pixelrazor/lldap-tui/internal/lldap"
	"github.com/pixelrazor/lldap-tui/internal/session"
	"github.com/pixelrazor/lldap-tui/internal/theme"
	"github.com/pixelrazor/lldap-tui/internal/tui/layout"
)

const (
	fieldURL = iota
	fieldUser
	fieldPassword
	fieldRemember
	fieldSubmit
	fieldDemo
	fieldReset
	fieldQuit
	fieldCount
)

// SuccessMsg is emitted after [lldap.Client.LoginOPAQUE] or [lldap.Client.Login] succeeds.
type SuccessMsg struct {
	URL      string
	Username string
	Tokens   lldap.AuthTokens
	Remember bool
	Client   *lldap.Client
}

// DemoMsg is emitted when the user chooses to explore in demo mode.
type DemoMsg struct{}

// QuitMsg is emitted when the user exits from the login screen.
type QuitMsg struct{}

// ResetRequestedMsg is emitted when the user clicks Reset Password on the login screen.
type ResetRequestedMsg struct {
	URL      string
	Username string
}

type loginResultMsg struct {
	url        string
	username   string
	authMethod string
	tokens     lldap.AuthTokens
	remember   bool
	client     *lldap.Client
	err        error
}

// Options configures a new login [Model].
type Options struct {
	URL           string
	Username      string
	AuthMethod    string
	Timeout       time.Duration
	StoragePolicy session.Policy
	StorageHint   string
	Styles        theme.Styles
	Logger        *log.Logger
}

// Model holds state for the interactive login view.
type Model struct {
	urlInput  textinput.Model
	userInput textinput.Model
	passInput textinput.Model

	focused    int
	hovered    string
	remember   bool
	authMethod string
	busy       bool
	resetBusy  bool
	errMsg     string
	noticeMsg  string
	noticeWarn bool

	timeout       time.Duration
	storagePolicy session.Policy
	storageHint   string
	styles        theme.Styles
	logger        *log.Logger
}

// New constructs a login [Model] pre-filled from opts.
func New(opts Options) Model {
	if opts.Timeout <= 0 {
		opts.Timeout = 15 * time.Second
	}
	if opts.StoragePolicy == "" {
		opts.StoragePolicy = session.PolicyKeyring
	}
	authMethod := config.AuthMethodOpaque
	if parsed, err := config.ParseAuthMethod(opts.AuthMethod); err == nil {
		authMethod = parsed
	}

	urlIn := textinput.New()
	urlIn.Prompt = ""
	urlIn.Placeholder = "https://ldap.example.com"
	urlIn.SetValue(opts.URL)
	urlIn.SetWidth(38)
	urlIn.SetStyles(opts.Styles.TextInput)

	userIn := textinput.New()
	userIn.Prompt = ""
	userIn.Placeholder = "admin"
	userIn.SetValue(opts.Username)
	userIn.SetWidth(38)
	userIn.SetStyles(opts.Styles.TextInput)

	passIn := textinput.New()
	passIn.Prompt = ""
	passIn.Placeholder = "password (hidden)"
	passIn.EchoMode = textinput.EchoPassword
	passIn.EchoCharacter = '•'
	passIn.SetWidth(38)
	passIn.SetStyles(opts.Styles.TextInput)

	m := Model{
		urlInput:      urlIn,
		userInput:     userIn,
		passInput:     passIn,
		remember:      opts.StoragePolicy != session.PolicyNone,
		authMethod:    authMethod,
		timeout:       opts.Timeout,
		storagePolicy: opts.StoragePolicy,
		storageHint:   opts.StorageHint,
		styles:        opts.Styles,
		logger:        opts.Logger,
	}

	switch {
	case opts.URL == "":
		m.setFocus(fieldURL)
	case opts.Username == "":
		m.setFocus(fieldUser)
	default:
		m.setFocus(fieldPassword)
	}
	return m
}

// SetStyles updates the active [theme.Styles] and textinput styling.
func (m *Model) SetStyles(styles theme.Styles) {
	m.styles = styles
	m.urlInput.SetStyles(styles.TextInput)
	m.userInput.SetStyles(styles.TextInput)
	m.passInput.SetStyles(styles.TextInput)
}

// SetError displays an inline error message on the login form.
func (m *Model) SetError(msg string) {
	m.errMsg = msg
	m.noticeMsg = ""
	m.busy = false
	m.resetBusy = false
}

// SetNotice displays an inline informational or warning notice on the login form.
func (m *Model) SetNotice(msg string, warn bool) {
	m.noticeMsg = msg
	m.noticeWarn = warn
	m.errMsg = ""
	m.busy = false
	m.resetBusy = false
}

// SetResetBusy toggles the busy indicator on the Reset Password button.
func (m *Model) SetResetBusy(busy bool) {
	m.resetBusy = busy
	if busy {
		m.errMsg = ""
		m.noticeMsg = ""
	}
}

// SetStorageInfo updates the displayed session storage policy and optional hint.
func (m *Model) SetStorageInfo(policy session.Policy, hint string) {
	m.storagePolicy = policy
	m.storageHint = hint
	m.remember = policy != session.PolicyNone
}

// SetAuthMethod updates the authentication method used on submit, falling back
// to [config.AuthMethodOpaque] if method is empty or invalid.
func (m *Model) SetAuthMethod(method string) {
	authMethod := config.AuthMethodOpaque
	if parsed, err := config.ParseAuthMethod(method); err == nil {
		authMethod = parsed
	}
	m.authMethod = authMethod
}

// EditingText reports whether focus is currently inside a text input field.
func (m Model) EditingText() bool {
	return m.focused == fieldURL || m.focused == fieldUser || m.focused == fieldPassword
}

// ClearPassword wipes the password field.
func (m *Model) ClearPassword() {
	m.passInput.SetValue("")
}

// SetConnection updates the URL and username inputs (clearing password and
// inline banners) and focuses the first incomplete field.
func (m *Model) SetConnection(url, username string) tea.Cmd {
	m.urlInput.SetValue(url)
	m.userInput.SetValue(username)
	m.passInput.SetValue("")
	m.errMsg = ""
	m.noticeMsg = ""
	m.busy = false
	m.resetBusy = false
	switch {
	case url == "":
		return m.setFocus(fieldURL)
	case username == "":
		return m.setFocus(fieldUser)
	default:
		return m.setFocus(fieldPassword)
	}
}

func (m *Model) setFocus(idx int) tea.Cmd {
	m.focused = ((idx % fieldCount) + fieldCount) % fieldCount
	m.urlInput.Blur()
	m.userInput.Blur()
	m.passInput.Blur()

	switch m.focused {
	case fieldURL:
		return m.urlInput.Focus()
	case fieldUser:
		return m.userInput.Focus()
	case fieldPassword:
		return m.passInput.Focus()
	default:
		return nil
	}
}

func (m *Model) forwardToFocusedInput(msg tea.Msg) tea.Cmd {
	var cmd tea.Cmd
	switch m.focused {
	case fieldURL:
		m.urlInput, cmd = m.urlInput.Update(msg)
	case fieldUser:
		m.userInput, cmd = m.userInput.Update(msg)
	case fieldPassword:
		m.passInput, cmd = m.passInput.Update(msg)
	}
	return cmd
}

// Update handles keyboard, mouse, and login completion events.
func (m Model) Update(msg tea.Msg, zones *layout.Registry) (Model, tea.Cmd) {
	switch msg := msg.(type) {
	case loginResultMsg:
		m.busy = false
		if msg.err != nil {
			if m.logger != nil {
				m.logger.Warn("login failed", "url", msg.url, "user", msg.username, "auth_method", msg.authMethod, "err", msg.err)
			}
			errText := msg.err.Error()
			if msg.authMethod != config.AuthMethodSimple {
				var statusErr *lldap.HTTPStatusError
				if errors.As(msg.err, &statusErr) {
					switch statusErr.StatusCode {
					case http.StatusNotFound, http.StatusMethodNotAllowed, http.StatusNotImplemented:
						errText += " (if this server does not support OPAQUE, retry with --auth-method simple)"
					}
				}
			}
			m.errMsg = errText
			return m, nil
		}
		if m.logger != nil {
			m.logger.Info("login succeeded", "url", msg.url, "user", msg.username)
		}
		m.errMsg = ""
		m.passInput.SetValue("")
		return m, func() tea.Msg {
			return SuccessMsg{
				URL:      msg.url,
				Username: msg.username,
				Tokens:   msg.tokens,
				Remember: msg.remember,
				Client:   msg.client,
			}
		}

	case tea.MouseMotionMsg:
		if zones != nil {
			if id, ok := zones.Hit(msg.X, msg.Y); ok {
				m.hovered = id
			} else {
				m.hovered = ""
			}
		}
		return m, nil

	case tea.MouseClickMsg:
		if msg.Button != tea.MouseLeft || zones == nil {
			return m, nil
		}
		id, ok := zones.Hit(msg.X, msg.Y)
		if !ok {
			return m, nil
		}
		if id == "login.quit" {
			m.passInput.SetValue("")
			return m, func() tea.Msg { return QuitMsg{} }
		}
		if m.busy || m.resetBusy {
			return m, nil
		}
		switch id {
		case "login.url":
			return m, m.setFocus(fieldURL)
		case "login.user":
			return m, m.setFocus(fieldUser)
		case "login.pass":
			return m, m.setFocus(fieldPassword)
		case "login.remember":
			_ = m.setFocus(fieldRemember)
			if m.storagePolicy != session.PolicyNone {
				m.remember = !m.remember
			}
			return m, nil
		case "login.submit":
			_ = m.setFocus(fieldSubmit)
			return m.submit()
		case "login.demo":
			m.passInput.SetValue("")
			return m, func() tea.Msg { return DemoMsg{} }
		case "login.reset":
			_ = m.setFocus(fieldReset)
			m.passInput.SetValue("")
			url := strings.TrimSpace(m.urlInput.Value())
			user := strings.TrimSpace(m.userInput.Value())
			return m, func() tea.Msg { return ResetRequestedMsg{URL: url, Username: user} }
		}
		return m, nil

	case tea.KeyPressMsg:
		if msg.String() == "esc" {
			m.passInput.SetValue("")
			return m, func() tea.Msg { return QuitMsg{} }
		}
		if m.busy || m.resetBusy {
			return m, nil
		}
		switch msg.String() {
		case "q":
			if !m.EditingText() {
				m.passInput.SetValue("")
				return m, func() tea.Msg { return QuitMsg{} }
			}
		case "tab", "down":
			return m, m.setFocus(m.focused + 1)
		case "shift+tab", "up":
			return m, m.setFocus(m.focused - 1)
		case "left":
			if m.focused == fieldDemo || m.focused == fieldReset || m.focused == fieldQuit {
				return m, m.setFocus(m.focused - 1)
			}
		case "right":
			if m.focused == fieldSubmit || m.focused == fieldDemo || m.focused == fieldReset {
				return m, m.setFocus(m.focused + 1)
			}
		case "ctrl+d":
			m.passInput.SetValue("")
			return m, func() tea.Msg { return DemoMsg{} }
		case "ctrl+r":
			m.passInput.SetValue("")
			url := strings.TrimSpace(m.urlInput.Value())
			user := strings.TrimSpace(m.userInput.Value())
			return m, func() tea.Msg { return ResetRequestedMsg{URL: url, Username: user} }
		case " ", "space":
			if m.focused == fieldRemember {
				if m.storagePolicy != session.PolicyNone {
					m.remember = !m.remember
				}
				return m, nil
			}
		case "enter":
			switch m.focused {
			case fieldDemo:
				m.passInput.SetValue("")
				return m, func() tea.Msg { return DemoMsg{} }
			case fieldReset:
				m.passInput.SetValue("")
				url := strings.TrimSpace(m.urlInput.Value())
				user := strings.TrimSpace(m.userInput.Value())
				return m, func() tea.Msg { return ResetRequestedMsg{URL: url, Username: user} }
			case fieldQuit:
				m.passInput.SetValue("")
				return m, func() tea.Msg { return QuitMsg{} }
			case fieldRemember:
				if m.storagePolicy != session.PolicyNone {
					m.remember = !m.remember
				}
				return m, nil
			case fieldURL:
				return m, m.setFocus(fieldUser)
			case fieldUser:
				return m, m.setFocus(fieldPassword)
			case fieldPassword, fieldSubmit:
				return m.submit()
			}
		}

		return m, m.forwardToFocusedInput(msg)

	default:
		return m, m.forwardToFocusedInput(msg)
	}
}

func (m Model) submit() (Model, tea.Cmd) {
	m.noticeMsg = ""
	url := strings.TrimSpace(m.urlInput.Value())
	username := strings.TrimSpace(m.userInput.Value())
	password := m.passInput.Value()

	if url == "" {
		m.errMsg = "Server URL is required."
		return m, m.setFocus(fieldURL)
	}
	normalizedURL, err := lldap.ValidateBaseURL(url)
	if err != nil {
		m.errMsg = err.Error()
		return m, m.setFocus(fieldURL)
	}
	if username == "" {
		m.errMsg = "Username is required."
		return m, m.setFocus(fieldUser)
	}
	if password == "" {
		m.errMsg = "Password is required."
		return m, m.setFocus(fieldPassword)
	}

	m.busy = true
	m.errMsg = ""
	remember := m.remember && m.storagePolicy != session.PolicyNone
	authMethod := m.authMethod
	if authMethod == "" {
		authMethod = config.AuthMethodOpaque
	}
	timeout := m.timeout
	logger := m.logger

	return m, func() tea.Msg {
		if logger != nil {
			logger.Debug("submitting login", "url", normalizedURL, "user", username, "auth_method", authMethod)
		}
		client := lldap.NewClient(normalizedURL, lldap.WithTimeout(timeout))
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		var (
			tokens lldap.AuthTokens
			err    error
		)
		if authMethod == config.AuthMethodSimple {
			tokens, err = client.Login(ctx, username, password)
		} else {
			tokens, err = client.LoginOPAQUE(ctx, username, password)
		}
		return loginResultMsg{
			url:        normalizedURL,
			username:   username,
			authMethod: authMethod,
			tokens:     tokens,
			remember:   remember,
			client:     client,
			err:        err,
		}
	}
}

// View renders the centered login dialog inside width x height starting at
// terminal row originY and registers hit-zones.
func (m Model) View(width, height, originY int, zones *layout.Registry) string {
	labelStyle := func(idx int, text string) string {
		if m.focused == idx {
			return m.styles.SectionTitle.Render(text)
		}
		return m.styles.Muted.Render(text)
	}

	checkMark := "[ ]"
	if m.remember && m.storagePolicy != session.PolicyNone {
		checkMark = "[x]"
	}
	rememberText := fmt.Sprintf("%s Remember session", checkMark)
	rememberStyle := m.styles.Checkbox
	if m.storagePolicy == session.PolicyNone {
		rememberText = "[ ] Remember session (disabled)"
		rememberStyle = m.styles.Muted
	}
	if m.focused == fieldRemember || m.hovered == "login.remember" {
		rememberStyle = m.styles.ListHover
	}
	rememberLine := rememberStyle.Render(rememberText)

	submitLabel := "Sign In"
	if m.busy {
		submitLabel = "Signing in..."
	}
	submitStyle := m.styles.Button
	if m.focused == fieldSubmit {
		submitStyle = m.styles.ButtonActive
	} else if m.hovered == "login.submit" {
		submitStyle = m.styles.ButtonHover
	}

	demoStyle := m.styles.Button
	if m.focused == fieldDemo {
		demoStyle = m.styles.ButtonActive
	} else if m.hovered == "login.demo" {
		demoStyle = m.styles.ButtonHover
	}

	resetLabel := "Reset Password"
	if m.resetBusy {
		resetLabel = "Checking..."
	}
	resetStyle := m.styles.Button
	if m.focused == fieldReset {
		resetStyle = m.styles.ButtonActive
	} else if m.hovered == "login.reset" {
		resetStyle = m.styles.ButtonHover
	}

	quitStyle := m.styles.Button
	if m.focused == fieldQuit {
		quitStyle = m.styles.ButtonActive
	} else if m.hovered == "login.quit" {
		quitStyle = m.styles.ButtonHover
	}

	submitBtn := submitStyle.Render(submitLabel)
	demoBtn := demoStyle.Render("Demo Mode")
	resetBtn := resetStyle.Render(resetLabel)
	quitBtn := quitStyle.Render("Quit")
	buttons := lipgloss.JoinHorizontal(lipgloss.Center, submitBtn, "  ", demoBtn, "  ", resetBtn, "  ", quitBtn)

	const modalWidth = 68
	const innerMaxW = modalWidth - 4 // padding(2 left + 2 right)
	wrap := lipgloss.NewStyle().Width(innerMaxW)

	lines := []string{m.styles.ModalTitle.Render("◈ Sign in to LLDAP")}
	// border(1) + top padding(1) + title block height
	relY := 2 + lipgloss.Height(lines[0])

	type zoneEntry struct {
		id string
		y  int
		h  int
	}
	var fieldZones []zoneEntry

	addField := func(id string, label, input string) {
		lbl := wrap.Render(label)
		in := wrap.Render(input)
		h := lipgloss.Height(lbl) + lipgloss.Height(in)
		fieldZones = append(fieldZones, zoneEntry{id: id, y: relY, h: h})
		lines = append(lines, lbl, in)
		relY += h
	}
	addBlank := func() {
		lines = append(lines, "")
		relY++
	}
	addControl := func(id, content string) {
		r := wrap.Render(content)
		h := lipgloss.Height(r)
		if id != "" {
			fieldZones = append(fieldZones, zoneEntry{id: id, y: relY, h: h})
		}
		lines = append(lines, r)
		relY += h
	}

	addField("login.url", labelStyle(fieldURL, "Server URL"), m.urlInput.View())
	addBlank()
	addField("login.user", labelStyle(fieldUser, "Username"), m.userInput.View())
	addBlank()
	addField("login.pass", labelStyle(fieldPassword, "Password"), m.passInput.View())
	addBlank()
	addControl("login.remember", rememberLine)

	if lldap.IsInsecureRemoteURL(m.urlInput.Value()) {
		warnMsg := "Plain http:// sends session tokens and directory traffic unencrypted."
		if m.authMethod == config.AuthMethodSimple {
			warnMsg = "Plain http:// sends credentials unencrypted."
		}
		addControl("", m.styles.BadgeWarn.Render("WARN")+" "+m.styles.Muted.Render(warnMsg))
	}
	if m.storageHint != "" {
		addControl("", m.styles.Muted.Render(m.storageHint))
	}
	if m.errMsg != "" {
		addBlank()
		addControl("", m.styles.BadgeErr.Render("ERROR")+" "+m.styles.DetailValue.Render(m.errMsg))
	}
	if m.noticeMsg != "" {
		addBlank()
		badge := m.styles.BadgeOK.Render("OK")
		if m.noticeWarn {
			badge = m.styles.BadgeWarn.Render("NOTICE")
		}
		addControl("", badge+" "+m.styles.DetailValue.Render(m.noticeMsg))
	}
	addBlank()
	btnY := relY
	lines = append(lines, buttons)
	relY += lipgloss.Height(buttons)
	addBlank()
	addControl("", m.styles.Muted.Render("tab/click focus • enter submit • ctrl+d demo • ctrl+r reset • esc/q quit • T themes"))

	box := m.styles.Modal.Width(modalWidth).Render(lipgloss.JoinVertical(lipgloss.Left, lines...))
	bw, bh := lipgloss.Size(box)
	ox := max((width-bw)/2, 0)
	oy := max((height-bh)/2, 0)
	innerX := ox + 1 + 2 // border(1) + padding(2)
	innerW := max(bw-6, 10)

	if zones != nil {
		for _, fz := range fieldZones {
			zones.Register(fz.id, layout.Rect{X: innerX, Y: originY + oy + fz.y, W: innerW, H: fz.h})
		}
		sw := lipgloss.Width(submitBtn)
		dw := lipgloss.Width(demoBtn)
		rw := lipgloss.Width(resetBtn)
		qw := lipgloss.Width(quitBtn)
		by := originY + oy + btnY
		zones.Register("login.submit", layout.Rect{X: innerX, Y: by, W: sw, H: 1})
		zones.Register("login.demo", layout.Rect{X: innerX + sw + 2, Y: by, W: dw, H: 1})
		zones.Register("login.reset", layout.Rect{X: innerX + sw + 2 + dw + 2, Y: by, W: rw, H: 1})
		zones.Register("login.quit", layout.Rect{X: innerX + sw + 2 + dw + 2 + rw + 2, Y: by, W: qw, H: 1})
	}

	return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, box)
}
