// Package logging configures structured Charm [log.Logger] instances for
// CLI startup diagnostics and alt-screen TUI file logging.
package logging

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"charm.land/log/v2"
)

// Options configures a TUI logger created by [NewTUI].
type Options struct {
	FilePath string
	Level    string
	Writer   io.Writer
}

// FromEnv reads logging defaults from LLDAP_TUI_LOG and LLDAP_TUI_LOG_LEVEL.
func FromEnv() Options {
	return Options{
		FilePath: os.Getenv("LLDAP_TUI_LOG"),
		Level:    os.Getenv("LLDAP_TUI_LOG_LEVEL"),
	}
}

// NewCLI returns a styled [log.Logger] suitable for pre-TUI errors written to w.
// When w is nil, [os.Stderr] is used.
func NewCLI(w io.Writer) *log.Logger {
	if w == nil {
		w = os.Stderr
	}
	return log.NewWithOptions(w, log.Options{
		Prefix:          "lldap-tui",
		ReportTimestamp: false,
		Level:           log.InfoLevel,
	})
}

// NewTUI returns a [log.Logger] configured for use while Bubble Tea owns the terminal.
// Logs are written to opts.Writer if provided, otherwise appended to opts.FilePath
// (created with 0600 permissions inside a 0700 parent directory), or discarded via
// [io.Discard] so terminal rendering is never corrupted.
// Call the returned cleanup function on exit to close any opened log file.
func NewTUI(opts Options) (*log.Logger, func() error, error) {
	level := log.InfoLevel
	if s := strings.TrimSpace(opts.Level); s != "" {
		parsed, err := log.ParseLevel(s)
		if err != nil {
			return nil, nil, fmt.Errorf("parse log level %q: %w", s, err)
		}
		level = parsed
	}

	noop := func() error { return nil }

	if opts.Writer != nil {
		logger := log.NewWithOptions(opts.Writer, log.Options{
			Prefix:          "lldap-tui",
			Level:           level,
			ReportTimestamp: true,
		})
		return logger, noop, nil
	}

	if opts.FilePath == "" {
		logger := log.NewWithOptions(io.Discard, log.Options{
			Prefix: "lldap-tui",
			Level:  level,
		})
		return logger, noop, nil
	}

	dir := filepath.Dir(opts.FilePath)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, nil, fmt.Errorf("create log dir %q: %w", dir, err)
	}

	// #nosec G304 -- log file path is explicitly provided by the user.
	f, err := os.OpenFile(opts.FilePath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return nil, nil, fmt.Errorf("open log file %q: %w", opts.FilePath, err)
	}

	logger := log.NewWithOptions(f, log.Options{
		Prefix:          "lldap-tui",
		Level:           level,
		ReportTimestamp: true,
	})
	return logger, f.Close, nil
}
