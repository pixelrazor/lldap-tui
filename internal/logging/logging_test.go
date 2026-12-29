package logging

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFromEnv(t *testing.T) {
	t.Setenv("LLDAP_TUI_LOG", "/tmp/lldap-test.log")
	t.Setenv("LLDAP_TUI_LOG_LEVEL", "debug")

	opts := FromEnv()
	if opts.FilePath != "/tmp/lldap-test.log" {
		t.Fatalf("unexpected FilePath: %q", opts.FilePath)
	}
	if opts.Level != "debug" {
		t.Fatalf("unexpected Level: %q", opts.Level)
	}
}

func TestNewCLIWritesFormattedError(t *testing.T) {
	var buf bytes.Buffer
	logger := NewCLI(&buf)
	logger.Error("boom", "reason", "bad config")

	out := buf.String()
	if !strings.Contains(out, "lldap-tui") || !strings.Contains(out, "boom") {
		t.Fatalf("expected styled CLI error output, got %q", out)
	}
}

func TestNewTUIDiscardByDefault(t *testing.T) {
	logger, closeFn, err := NewTUI(Options{})
	if err != nil {
		t.Fatalf("NewTUI failed: %v", err)
	}
	defer func() { _ = closeFn() }()

	logger.Info("should discard cleanly")
}

func TestNewTUIInvalidLevel(t *testing.T) {
	if _, _, err := NewTUI(Options{Level: "verbose"}); err == nil {
		t.Fatal("expected error for invalid log level, got nil")
	}
}

func TestNewTUIWriterRespectsLevel(t *testing.T) {
	var buf bytes.Buffer
	logger, closeFn, err := NewTUI(Options{Writer: &buf, Level: "warn"})
	if err != nil {
		t.Fatalf("NewTUI failed: %v", err)
	}
	defer func() { _ = closeFn() }()

	logger.Info("hidden info")
	logger.Warn("visible warning")

	out := buf.String()
	if strings.Contains(out, "hidden info") {
		t.Fatalf("expected info message to be filtered out, got %q", out)
	}
	if !strings.Contains(out, "visible warning") {
		t.Fatalf("expected warning message in output, got %q", out)
	}
}

func TestNewTUIFilePermissionsAndOutput(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "lldap-tui.log")
	logger, closeFn, err := NewTUI(Options{FilePath: path, Level: "debug"})
	if err != nil {
		t.Fatalf("NewTUI failed: %v", err)
	}

	logger.Debug("starting up", "version", "test")
	if err := closeFn(); err != nil {
		t.Fatalf("closeFn failed: %v", err)
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("Stat failed: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Fatalf("expected log file mode 0600, got %o", perm)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile failed: %v", err)
	}
	if !strings.Contains(string(data), "starting up") {
		t.Fatalf("expected log entry in file, got %q", string(data))
	}
}
