// Command lldap-tui runs the Bubble Tea v2 terminal UI for LLDAP.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	tea "charm.land/bubbletea/v2"

	_ "github.com/pixelrazor/lldap-tui/internal/avatar/codecs" // register BMP/TIFF/WebP avatar decoders
	"github.com/pixelrazor/lldap-tui/internal/config"
	"github.com/pixelrazor/lldap-tui/internal/lldap"
	"github.com/pixelrazor/lldap-tui/internal/logging"
	"github.com/pixelrazor/lldap-tui/internal/session"
	"github.com/pixelrazor/lldap-tui/internal/theme"
	"github.com/pixelrazor/lldap-tui/internal/tui"
)

var version = "dev"

func main() {
	envLog := logging.FromEnv()

	var (
		flagURL        = flag.String("url", "", "LLDAP base URL (e.g. http://localhost:17170)")
		flagUsername   = flag.String("username", "", "LLDAP username for login")
		flagProfile    = flag.String("profile", "", "Named server profile from config.json")
		flagAuthMethod = flag.String("auth-method", "", "Authentication method: opaque (default) or simple")
		flagTheme      = flag.String("theme", "", "Theme name or 'auto'")
		flagConfig     = flag.String("config", "", "Path to config.json")
		flagLogFile    = flag.String("log-file", envLog.FilePath, "Write structured TUI logs to this file (env: LLDAP_TUI_LOG)")
		flagLogLevel   = flag.String("log-level", envLog.Level, "Log level: debug, info, warn, error (env: LLDAP_TUI_LOG_LEVEL)")
		flagNoMouse    = flag.Bool("no-mouse", false, "Disable mouse tracking")
		flagDemo       = flag.Bool("demo", false, "Start directly in demo mode")
		flagVersion    = flag.Bool("version", false, "Print version and exit")
	)
	flag.Parse()

	if *flagVersion {
		fmt.Printf("lldap-tui %s\n", version)
		return
	}

	cliLog := logging.NewCLI(os.Stderr)
	logBuf := logging.NewRingBuffer(500)

	tuiLog, closeLog, err := logging.NewTUI(logging.Options{
		FilePath: *flagLogFile,
		Level:    *flagLogLevel,
		Ring:     logBuf,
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
	if *flagProfile != "" {
		if err := cfg.SelectProfile(*flagProfile); err != nil {
			cliLog.Error("failed to select profile", "profile", *flagProfile, "err", err)
			os.Exit(1)
		}
	}
	config.ApplyEnv(&cfg)

	if *flagAuthMethod != "" {
		cfg.SetAuthMethodOverride(*flagAuthMethod)
	}
	if *flagURL != "" {
		cfg.URL = *flagURL
	}
	if *flagUsername != "" {
		cfg.Username = *flagUsername
	}
	if *flagTheme != "" {
		cfg.Theme = *flagTheme
	}
	if *flagNoMouse {
		f := false
		cfg.Mouse = &f
	}

	authMethod, err := config.ParseAuthMethod(cfg.EffectiveAuthMethod())
	if err != nil {
		cliLog.Error("invalid auth method", "value", cfg.EffectiveAuthMethod(), "err", err)
		os.Exit(1)
	}
	policy, err := session.ParsePolicy(cfg.TokenStorage)
	if err != nil {
		cliLog.Error("invalid token storage policy", "value", cfg.TokenStorage, "err", err)
		os.Exit(1)
	}
	store, err := session.NewStore(policy, "")
	if err != nil {
		cliLog.Error("failed to initialize session store", "policy", policy, "err", err)
		os.Exit(1)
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
		"auth_method", authMethod,
		"token_storage", policy,
		"mouse", cfg.MouseEnabled(),
	)

	var client *lldap.Client
	if !*flagDemo && cfg.URL != "" {
		timeout := time.Duration(cfg.TimeoutSeconds) * time.Second
		if password := config.PasswordFromEnv(); cfg.Username != "" && password != "" {
			client = lldap.NewClient(cfg.URL, lldap.WithTimeout(timeout))
			ctx, cancel := context.WithTimeout(context.Background(), timeout)
			var (
				tokens   lldap.AuthTokens
				loginErr error
			)
			if authMethod == config.AuthMethodSimple {
				tokens, loginErr = client.Login(ctx, cfg.Username, password)
			} else {
				tokens, loginErr = client.LoginOPAQUE(ctx, cfg.Username, password)
			}
			cancel()
			if loginErr != nil {
				cliLog.Error("lldap login failed", "url", cfg.URL, "user", cfg.Username, "auth_method", authMethod, "err", loginErr)
				os.Exit(1)
			}
			if tokens.RefreshToken != "" && store.Policy() != session.PolicyNone {
				sctx, scancel := context.WithTimeout(context.Background(), 3*time.Second)
				_ = store.Set(sctx, cfg.URL, cfg.Username, tokens.RefreshToken)
				scancel()
				url, user := cfg.URL, cfg.Username
				client.SetOnTokenRefreshed(func(tok lldap.AuthTokens) {
					if tok.RefreshToken != "" {
						rctx, rcancel := context.WithTimeout(context.Background(), 3*time.Second)
						defer rcancel()
						_ = store.Set(rctx, url, user, tok.RefreshToken)
					}
				})
				if cfgPath != "" {
					if err := config.SaveConnection(cfgPath, cfg, cfg.URL, cfg.Username); err != nil {
						tuiLog.Warn("failed to persist connection info", "err", err)
					}
				}
			}
			tuiLog.Info("authenticated via environment credentials", "url", cfg.URL, "user", cfg.Username)
		}
	}

	app := tui.NewApp(tui.Options{
		Config:       cfg,
		ConfigPath:   cfgPath,
		Registry:     reg,
		Client:       client,
		SessionStore: store,
		Logger:       tuiLog,
		LogBuffer:    logBuf,
		Version:      version,
		DemoMode:     *flagDemo,
	})

	p := tea.NewProgram(app)
	if _, err := p.Run(); err != nil {
		cliLog.Error("tui exited with error", "err", err)
		tuiLog.Error("tui exited with error", "err", err)
		os.Exit(1)
	}
}
