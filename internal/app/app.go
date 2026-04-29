// Package app is the glue between the GUI/tray and the proxy core.
// All methods that need to be callable from Svelte must be on App and
// accept/return JSON-serializable types.
package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/masterking32/mhrvpn-desktop/internal/certinstall"
	"github.com/masterking32/mhrvpn-desktop/internal/config"
	"github.com/masterking32/mhrvpn-desktop/internal/logging"
	"github.com/masterking32/mhrvpn-desktop/internal/mitm"
	"github.com/masterking32/mhrvpn-desktop/internal/proxy"
	"github.com/masterking32/mhrvpn-desktop/internal/relay"
	"github.com/masterking32/mhrvpn-desktop/internal/scanner"
	"github.com/masterking32/mhrvpn-desktop/internal/sysproxy"
	"github.com/masterking32/mhrvpn-desktop/internal/version"

	wailsRuntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// State represents the proxy's current run-state.
type State string

const (
	StateStopped  State = "stopped"
	StateStarting State = "starting"
	StateRunning  State = "running"
	StateStopping State = "stopping"
	StateError    State = "error"
)

// Status is what the UI polls / receives via events.
type Status struct {
	State           State  `json:"state"`
	Error           string `json:"error,omitempty"`
	HTTPAddr        string `json:"httpAddr,omitempty"`
	SocksAddr       string `json:"socksAddr,omitempty"`
	StartedAt       int64  `json:"startedAt,omitempty"`
	BytesUp         uint64 `json:"bytesUp,omitempty"`
	BytesDown       uint64 `json:"bytesDown,omitempty"`
	OSCertTrusted   bool   `json:"osCertTrusted"`
	FirefoxInstalled bool  `json:"firefoxCertInstalled"`
}

// App is the root struct exposed to Wails.
type App struct {
	cfg        *config.Config
	cfgPath    string
	logger     *slog.Logger
	wailsCtx   context.Context

	mu         sync.Mutex
	state      State
	statusErr  string
	startedAt  time.Time
	cancelRun  context.CancelFunc
	httpAddr   string
	socksAddr  string

	ca         *mitm.CA
	leaf       *mitm.LeafCache
	sysProxy   sysproxy.Controller
}

// New constructs an unstarted App.
func New(cfg *config.Config, cfgPath string, logger *slog.Logger) *App {
	return &App{
		cfg:     cfg,
		cfgPath: cfgPath,
		logger:  logger,
		state:   StateStopped,
	}
}

// OnStartup is called by Wails after the window context is ready.
func (a *App) OnStartup(ctx context.Context) {
	a.wailsCtx = ctx
	a.startTrayIcon()
	a.streamLogsToFrontend()

	if a.cfg.AutoStart {
		go func() {
			time.Sleep(500 * time.Millisecond)
			if err := a.StartProxy(); err != nil {
				a.logger.Warn("auto-start failed", "err", err)
			}
		}()
	}
}

// OnShutdown is called by Wails when the app is exiting.
func (a *App) OnShutdown(ctx context.Context) {
	_ = a.StopProxy()
	a.stopTrayIcon()
}

// --- Bound methods (callable from Svelte) ---

// GetConfig returns the current config to the UI.
func (a *App) GetConfig() *config.Config {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.cfg
}

// SaveConfig persists a new config from the UI. The proxy is NOT auto-restarted.
func (a *App) SaveConfig(newCfg *config.Config) error {
	if newCfg == nil {
		return errors.New("nil config")
	}
	newCfg.Normalize()

	a.mu.Lock()
	a.cfg = newCfg
	a.mu.Unlock()

	if err := config.Save(a.cfgPath, newCfg); err != nil {
		return err
	}
	a.emitConfigChanged()
	return nil
}

// StartProxy starts the listeners.
func (a *App) StartProxy() error {
	a.mu.Lock()
	if a.state == StateRunning || a.state == StateStarting {
		a.mu.Unlock()
		return errors.New("proxy is already running")
	}
	if err := a.cfg.Validate(); err != nil {
		a.mu.Unlock()
		return err
	}
	a.state = StateStarting
	a.statusErr = ""
	a.mu.Unlock()
	a.emitStatus()

	// Init MITM CA + leaf cache.
	caDir := config.CADir(a.cfgPath)
	ca, err := mitm.LoadOrCreate(caDir)
	if err != nil {
		a.markError(err)
		return err
	}
	a.ca = ca

	leaf, err := mitm.NewLeafCache(ca)
	if err != nil {
		a.markError(err)
		return err
	}
	a.leaf = leaf

	// Auto-trust cert if config says so. Non-blocking: log on failure.
	go func() {
		if _, err := certinstall.EnsureTrusted(ca.CertPath()); err != nil {
			a.logger.Warn("CA auto-trust failed; install manually if browsers show errors", "err", err)
		}
	}()

	// Build relay client + proxy server.
	rc, err := relay.New(a.cfg)
	if err != nil {
		a.markError(err)
		return err
	}

	router := proxy.NewRouter(a.cfg)
	srv := proxy.NewServer(a.cfg, a.logger, rc, leaf, router)

	ctx, cancel := context.WithCancel(context.Background())
	a.mu.Lock()
	a.cancelRun = cancel
	a.mu.Unlock()

	// Run HTTP listener.
	go func() {
		if err := srv.Run(ctx); err != nil && !errors.Is(err, context.Canceled) {
			a.logger.Error("http proxy stopped with error", "err", err)
			a.markError(err)
		}
	}()

	// Run SOCKS5 listener if enabled.
	if a.cfg.Socks5Enabled {
		s5 := proxy.NewSocks5Server(a.cfg, a.logger, srv)
		go func() {
			if err := s5.Run(ctx); err != nil && !errors.Is(err, context.Canceled) {
				a.logger.Error("socks5 stopped with error", "err", err)
			}
		}()
	}

	// Wait briefly for the listener to bind, then snapshot addresses.
	time.Sleep(200 * time.Millisecond)
	if addr := srv.Addr(); addr != nil {
		a.httpAddr = addr.String()
	}
	if a.cfg.Socks5Enabled {
		a.socksAddr = fmt.Sprintf("%s:%d", a.cfg.ListenHost, a.cfg.Socks5Port)
	}

	// Apply system proxy.
	if a.cfg.AutoSetSysProxy {
		if a.sysProxy == nil {
			a.sysProxy, _ = sysproxy.New()
		}
		if a.sysProxy != nil {
			if err := a.sysProxy.Apply(sysproxy.Settings{
				Host:    "127.0.0.1",
				Port:    a.cfg.ListenPort,
				Bypass:  sysproxy.DefaultBypass,
				Enabled: true,
			}); err != nil {
				a.logger.Warn("set system proxy failed", "err", err)
			} else {
				a.logger.Info("system proxy configured")
			}
		}
	}

	a.mu.Lock()
	a.state = StateRunning
	a.startedAt = time.Now()
	a.mu.Unlock()
	a.emitStatus()
	a.refreshTrayIcon()
	a.logger.Info("proxy started", "http", a.httpAddr, "socks", a.socksAddr)
	return nil
}

// StopProxy stops the listeners and restores system proxy.
func (a *App) StopProxy() error {
	a.mu.Lock()
	if a.state == StateStopped {
		a.mu.Unlock()
		return nil
	}
	a.state = StateStopping
	cancel := a.cancelRun
	a.cancelRun = nil
	a.mu.Unlock()
	a.emitStatus()

	if cancel != nil {
		cancel()
	}

	if a.sysProxy != nil {
		if err := a.sysProxy.Restore(); err != nil {
			a.logger.Warn("restore system proxy failed", "err", err)
		}
	}

	a.mu.Lock()
	a.state = StateStopped
	a.httpAddr = ""
	a.socksAddr = ""
	a.mu.Unlock()
	a.emitStatus()
	a.refreshTrayIcon()
	a.logger.Info("proxy stopped")
	return nil
}

// GetStatus returns the current run status.
func (a *App) GetStatus() Status {
	a.mu.Lock()
	defer a.mu.Unlock()
	st := Status{
		State:     a.state,
		Error:     a.statusErr,
		HTTPAddr:  a.httpAddr,
		SocksAddr: a.socksAddr,
	}
	if !a.startedAt.IsZero() {
		st.StartedAt = a.startedAt.Unix()
	}
	if a.ca != nil {
		inst, err := newCertChecker()
		if err == nil {
			ok, _ := inst.IsOSTrusted(a.ca.CertPath())
			st.OSCertTrusted = ok
		}
	}
	return st
}

// GetVersion returns version info to the UI.
func (a *App) GetVersion() string {
	return version.String()
}

// GetCAPath returns the path to ca.crt for manual install.
func (a *App) GetCAPath() string {
	return config.CADir(a.cfgPath) + "/ca.crt"
}

// GetCodeGS returns the contents of the Apps Script Code.gs the user must
// paste into Google Apps Script. Embedded at build time.
func (a *App) GetCodeGS() string {
	return CodeGSContents
}

// InstallCert runs certificate trust install on demand.
func (a *App) InstallCert() certinstall.Result {
	if a.ca == nil {
		ca, err := mitm.LoadOrCreate(config.CADir(a.cfgPath))
		if err != nil {
			return certinstall.Result{Message: err.Error()}
		}
		a.ca = ca
	}
	res, err := certinstall.EnsureTrusted(a.ca.CertPath())
	if err != nil && res.Message == "" {
		res.Message = err.Error()
	}
	return res
}

// ScanGoogleIPs runs a scan and returns results to the UI.
func (a *App) ScanGoogleIPs() []scanner.Result {
	a.logger.Info("scanning Google IPs")
	return scanner.Scan(context.Background(), a.cfg.FrontDomain, 4*time.Second, 8)
}

// TestRelay sends a test request through the relay to confirm setup.
// Returns nil error on success, descriptive error otherwise.
func (a *App) TestRelay() error {
	if err := a.cfg.Validate(); err != nil {
		return err
	}
	rc, err := relay.New(a.cfg)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	resp, err := rc.Do(ctx, "GET", "https://www.google.com/generate_204", nil, nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 200 && resp.StatusCode < 400 {
		return nil
	}
	return fmt.Errorf("relay returned status %d", resp.StatusCode)
}

// ImportPythonConfig looks for an upstream config and imports it.
func (a *App) ImportPythonConfig() error {
	candidates := config.FindMigrationCandidates()
	if len(candidates) == 0 {
		return errors.New("no Python project config found in common locations")
	}
	if err := a.cfg.ImportFrom(candidates[0].Path); err != nil {
		return err
	}
	return config.Save(a.cfgPath, a.cfg)
}

// MigrationCandidates returns paths to discoverable upstream configs.
func (a *App) MigrationCandidates() []config.MigrationCandidate {
	return config.FindMigrationCandidates()
}

// Quit fully exits the app (used by tray menu).
func (a *App) Quit() {
	if a.wailsCtx != nil {
		wailsRuntime.Quit(a.wailsCtx)
	}
}

// ShowWindow brings the main window forward.
func (a *App) ShowWindow() {
	if a.wailsCtx != nil {
		wailsRuntime.WindowShow(a.wailsCtx)
		wailsRuntime.WindowUnminimise(a.wailsCtx)
	}
}

// HideWindow hides to tray.
func (a *App) HideWindow() {
	if a.wailsCtx != nil {
		wailsRuntime.WindowHide(a.wailsCtx)
	}
}

// LogsSnapshot returns the current ring buffer for initial UI render.
func (a *App) LogsSnapshot() []logging.Entry {
	return logging.Ring.Snapshot()
}

// --- internal ---

func (a *App) markError(err error) {
	a.mu.Lock()
	a.state = StateError
	a.statusErr = err.Error()
	a.mu.Unlock()
	a.emitStatus()
	a.refreshTrayIcon()
}

func (a *App) emitStatus() {
	if a.wailsCtx == nil {
		return
	}
	wailsRuntime.EventsEmit(a.wailsCtx, "status", a.GetStatus())
}

func (a *App) emitConfigChanged() {
	if a.wailsCtx == nil {
		return
	}
	wailsRuntime.EventsEmit(a.wailsCtx, "config-changed", a.cfg)
}

// streamLogsToFrontend pushes new log entries to the UI as Wails events.
func (a *App) streamLogsToFrontend() {
	ch := logging.Ring.Subscribe()
	go func() {
		for e := range ch {
			if a.wailsCtx == nil {
				continue
			}
			wailsRuntime.EventsEmit(a.wailsCtx, "log", e)
		}
	}()
}

// RunHeadless runs the proxy without a GUI; used in CLI mode.
func (a *App) RunHeadless(ctx context.Context) error {
	if err := a.StartProxy(); err != nil {
		return err
	}
	<-ctx.Done()
	return a.StopProxy()
}
