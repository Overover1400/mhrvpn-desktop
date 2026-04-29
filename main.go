package main

import (
	"context"
	"embed"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/masterking32/mhrvpn-desktop/internal/app"
	"github.com/masterking32/mhrvpn-desktop/internal/certinstall"
	"github.com/masterking32/mhrvpn-desktop/internal/config"
	"github.com/masterking32/mhrvpn-desktop/internal/logging"
	"github.com/masterking32/mhrvpn-desktop/internal/scanner"
	"github.com/masterking32/mhrvpn-desktop/internal/version"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/linux"
	"github.com/wailsapp/wails/v2/pkg/options/mac"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
)

//go:embed all:frontend/dist
var assets embed.FS

//go:embed assets/appicon.png
var icon []byte

func main() {
	var (
		headless    = flag.Bool("headless", false, "Run without GUI (CLI mode)")
		configPath  = flag.String("c", "", "Path to config file")
		installCert = flag.Bool("install-cert", false, "Install CA certificate and exit")
		scanIPs     = flag.Bool("scan", false, "Scan Google IPs and exit")
		showVersion = flag.Bool("version", false, "Print version and exit")
		logLevel    = flag.String("log-level", "", "Override log level (DEBUG/INFO/WARNING/ERROR)")
	)
	flag.Parse()

	if *showVersion {
		fmt.Println(version.String())
		return
	}

	cfgPath := *configPath
	if cfgPath == "" {
		cfgPath = config.DefaultPath()
	}

	cfg, err := config.LoadOrCreate(cfgPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "config error: %v\n", err)
		os.Exit(1)
	}
	if *logLevel != "" {
		cfg.LogLevel = *logLevel
	}

	logger := logging.New(cfg.LogLevel)
	slog.SetDefault(logger)

	// One-shot subcommands
	if *installCert {
		dataDir := filepath.Dir(cfgPath)
		if err := certinstall.InstallFromDir(filepath.Join(dataDir, "ca")); err != nil {
			logger.Error("certificate install failed", "err", err)
			os.Exit(1)
		}
		logger.Info("certificate installed successfully")
		return
	}
	if *scanIPs {
		if err := scanner.RunCLI(context.Background(), cfg); err != nil {
			os.Exit(1)
		}
		return
	}

	a := app.New(cfg, cfgPath, logger)

	if *headless {
		if err := a.RunHeadless(context.Background()); err != nil {
			logger.Error("headless run failed", "err", err)
			os.Exit(1)
		}
		return
	}

	// GUI mode
	err = wails.Run(&options.App{
		Title:            "MasterHttpRelayVPN",
		Width:            980,
		Height:           720,
		MinWidth:         760,
		MinHeight:        560,
		AssetServer:      &assetserver.Options{Assets: assets},
		BackgroundColour: &options.RGBA{R: 18, G: 18, B: 22, A: 1},
		OnStartup:        a.OnStartup,
		OnShutdown:       a.OnShutdown,
		Bind:             []interface{}{a},
		HideWindowOnClose: true, // Close button hides; tray controls quit
		Windows: &windows.Options{
			WebviewIsTransparent: false,
			DisableWindowIcon:    false,
		},
		Mac: &mac.Options{
			TitleBar: mac.TitleBarHiddenInset(),
			About: &mac.AboutInfo{
				Title:   "MasterHttpRelayVPN",
				Message: "Domain-fronted proxy.\n" + version.String(),
				Icon:    icon,
			},
		},
		Linux: &linux.Options{
			Icon:        icon,
			ProgramName: "mhrvpn",
		},
	})
	if err != nil {
		logger.Error("wails error", "err", err)
		os.Exit(1)
	}
}
