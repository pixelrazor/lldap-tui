// Command lldap-tui runs the Bubble Tea v2 terminal UI for LLDAP.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/pixelrazor/lldap-tui/internal/config"
	"github.com/pixelrazor/lldap-tui/internal/lldap"
	"github.com/pixelrazor/lldap-tui/internal/logging"
	"github.com/pixelrazor/lldap-tui/internal/theme"
	"github.com/pixelrazor/lldap-tui/internal/tui"
)

var version = "dev"

func main() {
	envLog := logging.FromEnv()

	var (
		flagURL      = flag.String("url", "", "LLDAP base URL (e.g. http://localhost:17170)")
		flagUsername = flag.String("username", "", "LLDAP username for login")
		flagTheme    = flag.String("theme", "", "Theme name or 'auto'")
		flagConfig   = flag.String("config", "", "Path to config.json")
		flagLogFile  = flag.String("log-file", envLog.FilePath, "Write structured TUI logs to this file (env: LLDAP_TUI_LOG)")
		flagLogLevel = flag.String("log-level", envLog.Level, "Log level: debug, info, warn, error (env: LLDAP_TUI_LOG_LEVEL)")
		flagVersion  = flag.Bool("version", false, "Print version and exit")
	)
	flag.Parse()

	if *flagVersion {
		fmt.Printf("lldap-tui %s\n", version)
		return
	}

	cliLog := logging.NewCLI(os.Stderr)

	tuiLog, closeLog, err := logging.NewTUI(logging.Options{
		FilePath: *flagLogFile,
		Level:    *flagLogLevel,
	})
	if err != nil {
		cliLog.Error("failed to initialize logger", "err", err)
		os.Exit(1)
	}
	defer func() { _ = closeLog() }()

	if logPath := os.Getenv("BUBBLETEA_LOG"); logPath != "" {
		if _, err := tea.LogToFile(logPath, "lldap-tui"); err != nil {
			cliLog.Error("failed to open bubbletea log", "path", logPath, "err", err)
			os.Exit(1)
		}
	}

	cfgPath := *flagConfig
	if cfgPath == "" {
		if p, err := config.DefaultConfigPath(); err == nil {
			cfgPath = p
		}
	}

	cfg, err := config.Load(cfgPath)
	if err != nil {
		cliLog.Error("failed to load config", "path", cfgPath, "err", err)
		os.Exit(1)
	}
	config.ApplyEnv(&cfg)

	if *flagURL != "" {
		cfg.URL = *flagURL
	}
	if *flagUsername != "" {
		cfg.Username = *flagUsername
	}
	if *flagTheme != "" {
		cfg.Theme = *flagTheme
	}

	reg := theme.NewRegistry()
	if err := reg.LoadDir(cfg.ThemesDir); err != nil {
		cliLog.Warn("failed to load custom themes", "dir", cfg.ThemesDir, "err", err)
		tuiLog.Warn("failed to load custom themes", "dir", cfg.ThemesDir, "err", err)
	}

	tuiLog.Info("starting lldap-tui",
		"version", version,
		"config", cfgPath,
		"themes", len(reg.List()),
		"url", cfg.URL,
	)

	var client *lldap.Client
	if cfg.URL != "" {
		timeout := time.Duration(cfg.TimeoutSeconds) * time.Second
		client = lldap.NewClient(cfg.URL, lldap.WithTimeout(timeout))
		if password := config.PasswordFromEnv(); cfg.Username != "" && password != "" {
			ctx, cancel := context.WithTimeout(context.Background(), timeout)
			_, err := client.Login(ctx, cfg.Username, password)
			cancel()
			if err != nil {
				cliLog.Error("lldap login failed", "url", cfg.URL, "user", cfg.Username, "err", err)
				os.Exit(1)
			}
			tuiLog.Info("authenticated via environment credentials", "url", cfg.URL, "user", cfg.Username)
		}
	}

	app := tui.NewApp(tui.Options{
		Config:   cfg,
		Registry: reg,
		Client:   client,
		Version:  version,
	})

	p := tea.NewProgram(app)
	if _, err := p.Run(); err != nil {
		cliLog.Error("tui exited with error", "err", err)
		tuiLog.Error("tui exited with error", "err", err)
		os.Exit(1)
	}
}
