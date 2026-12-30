// Package login provides the interactive LLDAP authentication screen featuring
// URL, username, masked password input, remember-session toggle, and demo mode.
package login

import (
	"context"
	"fmt"
	"strings"
	"time"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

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
	fieldOpaque
	fieldSubmit
	fieldDemo
	fieldReset
	fieldCount
)

// SuccessMsg is emitted after [lldap.Client.Login] or [lldap.Client.LoginOPAQUE] succeeds.
type SuccessMsg struct {
	URL      string
	Username string
	Tokens   lldap.AuthTokens
	Remember bool
	Client   *lldap.Client
}

// DemoMsg is emitted when the user chooses to explore in demo mode.
type DemoMsg struct{}

// ResetRequestedMsg is emitted when the user clicks Reset Password on the login screen.
type ResetRequestedMsg struct {
	URL      string
	Username string
}

type loginResultMsg struct {
	url      string
	username string
	tokens   lldap.AuthTokens
	remember bool
	client   *lldap.Client
	err      error
}

// Options configures a new login [Model].
type Options struct {
	URL           string
	Username      string
	Timeout       time.Duration
	StoragePolicy session.Policy
	StorageHint   string
	Styles        theme.Styles
}

// Model holds state for the interactive login view.
type Model struct {
	urlInput  textinput.Model
	userInput textinput.Model
	passInput textinput.Model

	focused     int
	hovered     string
	remember    bool
	opaqueLogin bool
	busy        bool
	errMsg      string

	timeout       time.Duration
	storagePolicy session.Policy
	storageHint   string
	styles        theme.Styles
}

// New constructs a login [Model] pre-filled from opts.
func New(opts Options) Model {
	if opts.Timeout <= 0 {
		opts.Timeout = 15 * time.Second
	}
	if opts.StoragePolicy == "" {
		opts.StoragePolicy = session.PolicyKeyring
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
		timeout:       opts.Timeout,
		storagePolicy: opts.StoragePolicy,
		storageHint:   opts.StorageHint,
		styles:        opts.Styles,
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
	m.busy = false
}

// SetStorageInfo updates the displayed session storage policy and optional hint.
func (m *Model) SetStorageInfo(policy session.Policy, hint string) {
	m.storagePolicy = policy
	m.storageHint = hint
	if policy == session.PolicyNone {
		m.remember = false
	}
}

// ClearPassword wipes the password field.
func (m *Model) ClearPassword() {
	m.passInput.SetValue("")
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

// Update handles keyboard, mouse, and login completion events.
func (m Model) Update(msg tea.Msg, zones *layout.Registry) (Model, tea.Cmd) {
	switch msg := msg.(type) {
	case loginResultMsg:
		m.busy = false
		if msg.err != nil {
			m.errMsg = msg.err.Error()
			return m, nil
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
		if msg.Button != tea.MouseLeft || zones == nil || m.busy {
			return m, nil
		}
		id, ok := zones.Hit(msg.X, msg.Y)
		if !ok {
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
			m.remember = !m.remember
			return m, nil
		case "login.opaque":
			_ = m.setFocus(fieldOpaque)
			m.opaqueLogin = !m.opaqueLogin
			return m, nil
		case "login.submit":
			_ = m.setFocus(fieldSubmit)
			return m.submit()
		case "login.demo":
			return m, func() tea.Msg { return DemoMsg{} }
		case "login.reset":
			url := strings.TrimSpace(m.urlInput.Value())
			user := strings.TrimSpace(m.userInput.Value())
			return m, func() tea.Msg { return ResetRequestedMsg{URL: url, Username: user} }
		}
		return m, nil

	case tea.KeyPressMsg:
		if m.busy {
			return m, nil
		}
		switch msg.String() {
		case "tab", "down":
			return m, m.setFocus(m.focused + 1)
		case "shift+tab", "up":
			return m, m.setFocus(m.focused - 1)
		case "ctrl+d":
			return m, func() tea.Msg { return DemoMsg{} }
		case "ctrl+r":
			url := strings.TrimSpace(m.urlInput.Value())
			user := strings.TrimSpace(m.userInput.Value())
			return m, func() tea.Msg { return ResetRequestedMsg{URL: url, Username: user} }
		case " ", "space":
			switch m.focused {
			case fieldRemember:
				m.remember = !m.remember
				return m, nil
			case fieldOpaque:
				m.opaqueLogin = !m.opaqueLogin
				return m, nil
			}
		case "enter":
			switch m.focused {
			case fieldDemo:
				return m, func() tea.Msg { return DemoMsg{} }
			case fieldReset:
				url := strings.TrimSpace(m.urlInput.Value())
				user := strings.TrimSpace(m.userInput.Value())
				return m, func() tea.Msg { return ResetRequestedMsg{URL: url, Username: user} }
			case fieldRemember:
				m.remember = !m.remember
				return m, nil
			case fieldOpaque:
				m.opaqueLogin = !m.opaqueLogin
				return m, nil
			case fieldURL:
				return m, m.setFocus(fieldUser)
			case fieldUser:
				return m, m.setFocus(fieldPassword)
			case fieldPassword, fieldSubmit:
				return m.submit()
			}
		}

		var cmd tea.Cmd
		switch m.focused {
		case fieldURL:
			m.urlInput, cmd = m.urlInput.Update(msg)
		case fieldUser:
			m.userInput, cmd = m.userInput.Update(msg)
		case fieldPassword:
			m.passInput, cmd = m.passInput.Update(msg)
		}
		return m, cmd
	}

	return m, nil
}

func (m Model) submit() (Model, tea.Cmd) {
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
	useOpaque := m.opaqueLogin
	timeout := m.timeout

	return m, func() tea.Msg {
		client := lldap.NewClient(normalizedURL, lldap.WithTimeout(timeout))
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		var (
			tokens lldap.AuthTokens
			err    error
		)
		if useOpaque {
			tokens, err = client.LoginOPAQUE(ctx, username, password)
		} else {
			tokens, err = client.Login(ctx, username, password)
		}
		return loginResultMsg{
			url:      normalizedURL,
			username: username,
			tokens:   tokens,
			remember: remember,
			client:   client,
			err:      err,
		}
	}
}

func (m Model) storageLabel() string {
	switch m.storagePolicy {
	case session.PolicyKeyring:
		return "OS keyring (refresh token only)"
	case session.PolicyFile:
		return "0600 session file (opt-in)"
	default:
		return "in-memory only (not persisted)"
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
	if m.remember {
		checkMark = "[x]"
	}
	rememberLine := m.styles.Checkbox.Render(fmt.Sprintf("%s Remember session (%s)", checkMark, m.storageLabel()))
	if m.focused == fieldRemember || m.hovered == "login.remember" {
		rememberLine = m.styles.ListHover.Render(fmt.Sprintf("%s Remember session (%s)", checkMark, m.storageLabel()))
	}

	opaqueMark := "[ ]"
	if m.opaqueLogin {
		opaqueMark = "[x]"
	}
	opaqueLine := m.styles.Checkbox.Render(fmt.Sprintf("%s Use OPAQUE login (zero-knowledge)", opaqueMark))
	if m.focused == fieldOpaque || m.hovered == "login.opaque" {
		opaqueLine = m.styles.ListHover.Render(fmt.Sprintf("%s Use OPAQUE login (zero-knowledge)", opaqueMark))
	}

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

	resetStyle := m.styles.Button
	if m.focused == fieldReset {
		resetStyle = m.styles.ButtonActive
	} else if m.hovered == "login.reset" {
		resetStyle = m.styles.ButtonHover
	}

	submitBtn := submitStyle.Render(submitLabel)
	demoBtn := demoStyle.Render("Demo Mode")
	resetBtn := resetStyle.Render("Reset Password")
	buttons := lipgloss.JoinHorizontal(lipgloss.Center, submitBtn, "  ", demoBtn, "  ", resetBtn)

	lines := []string{
		m.styles.ModalTitle.Render("◈ Sign in to LLDAP"),
		labelStyle(fieldURL, "Server URL"),
		m.urlInput.View(),
		"",
		labelStyle(fieldUser, "Username"),
		m.userInput.View(),
		"",
		labelStyle(fieldPassword, "Password"),
		m.passInput.View(),
		"",
		rememberLine,
		opaqueLine,
	}

	insecureHTTP := lldap.IsInsecureRemoteURL(m.urlInput.Value())
	if insecureHTTP {
		lines = append(lines, m.styles.BadgeWarn.Render("WARN")+" "+m.styles.Muted.Render("Plain http:// sends credentials unencrypted."))
	}
	if m.storageHint != "" {
		lines = append(lines, m.styles.Muted.Render(m.storageHint))
	}
	if m.errMsg != "" {
		lines = append(lines, "", m.styles.BadgeErr.Render("ERROR")+" "+m.styles.DetailValue.Render(m.errMsg))
	}
	lines = append(lines, "", buttons, "", m.styles.Muted.Render("tab/click focus • enter submit • ctrl+d demo • ctrl+r reset • T themes"))

	box := m.styles.Modal.Width(56).Render(lipgloss.JoinVertical(lipgloss.Left, lines...))
	bw, bh := lipgloss.Size(box)
	ox := max((width-bw)/2, 0)
	oy := max((height-bh)/2, 0)
	innerX := ox + 1 + 2
	innerW := max(bw-6, 10)
	// border(1) + padding(1) + title(1) + title MarginBottom(1) = 4
	baseY := originY + oy + 4

	if zones != nil {
		zones.Register("login.url", layout.Rect{X: innerX, Y: baseY, W: innerW, H: 2})
		zones.Register("login.user", layout.Rect{X: innerX, Y: baseY + 3, W: innerW, H: 2})
		zones.Register("login.pass", layout.Rect{X: innerX, Y: baseY + 6, W: innerW, H: 2})
		zones.Register("login.remember", layout.Rect{X: innerX, Y: baseY + 9, W: innerW, H: 1})
		zones.Register("login.opaque", layout.Rect{X: innerX, Y: baseY + 10, W: innerW, H: 1})

		btnY := baseY + 12
		if insecureHTTP {
			btnY++
		}
		if m.storageHint != "" {
			btnY++
		}
		if m.errMsg != "" {
			btnY += 2
		}
		sw := lipgloss.Width(submitBtn)
		dw := lipgloss.Width(demoBtn)
		rw := lipgloss.Width(resetBtn)
		zones.Register("login.submit", layout.Rect{X: innerX, Y: btnY, W: sw, H: 1})
		zones.Register("login.demo", layout.Rect{X: innerX + sw + 2, Y: btnY, W: dw, H: 1})
		zones.Register("login.reset", layout.Rect{X: innerX + sw + 2 + dw + 2, Y: btnY, W: rw, H: 1})
	}

	return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, box)
}
