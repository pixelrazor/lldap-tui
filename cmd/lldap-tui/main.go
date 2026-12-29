// Command lldap-tui runs the Bubble Tea v2 terminal UI for LLDAP.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/pixelrazor/lldap-tui/internal/config"
	"github.com/pixelrazor/lldap-tui/internal/lldap"
	"github.com/pixelrazor/lldap-tui/internal/theme"
	"github.com/pixelrazor/lldap-tui/internal/tui"
)

var version = "dev"

func main() {
	var (
		flagURL      = flag.String("url", "", "LLDAP base URL (e.g. http://localhost:17170)")
		flagUsername = flag.String("username", "", "LLDAP username for login")
		flagTheme    = flag.String("theme", "", "Theme name or 'auto'")
		flagConfig   = flag.String("config", "", "Path to config.json")
		flagVersion  = flag.Bool("version", false, "Print version and exit")
	)
	flag.Parse()

	if *flagVersion {
		fmt.Printf("lldap-tui %s\n", version)
		return
	}

	if logPath := os.Getenv("BUBBLETEA_LOG"); logPath != "" {
		if _, err := tea.LogToFile(logPath, "lldap-tui"); err != nil {
			log.Fatalf("open bubbletea log: %v", err)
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
		log.Fatalf("load config: %v", err)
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
		fmt.Fprintf(os.Stderr, "warning: failed to load custom themes from %s: %v\n", cfg.ThemesDir, err)
	}

	var client *lldap.Client
	if cfg.URL != "" {
		timeout := time.Duration(cfg.TimeoutSeconds) * time.Second
		client = lldap.NewClient(cfg.URL, lldap.WithTimeout(timeout))
		if password := config.PasswordFromEnv(); cfg.Username != "" && password != "" {
			ctx, cancel := context.WithTimeout(context.Background(), timeout)
			_, err := client.Login(ctx, cfg.Username, password)
			cancel()
			if err != nil {
				log.Fatalf("lldap login failed: %v", err)
			}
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
		log.Fatalf("run tui: %v", err)
	}
}
