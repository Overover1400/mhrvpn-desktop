//go:build !linux

package app

import (
	_ "embed"
	"sync"

	"github.com/getlantern/systray"
	wailsRuntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

//go:embed assets_tray/icon-idle.png
var iconIdle []byte

//go:embed assets_tray/icon-active.png
var iconActive []byte

//go:embed assets_tray/icon-error.png
var iconError []byte

type trayState struct {
	mu       sync.Mutex
	started  bool
	stopOnce sync.Once
	stopCh   chan struct{}

	itemShow  *systray.MenuItem
	itemHide  *systray.MenuItem
	itemStart *systray.MenuItem
	itemStop  *systray.MenuItem
	itemQuit  *systray.MenuItem
}

var tray = &trayState{stopCh: make(chan struct{})}

// startTrayIcon launches the systray loop in a goroutine. systray takes
// over the main thread on macOS; getlantern/systray handles that for us
// by using a dispatch loop. Wails v2 already runs its own main loop, so
// we run systray in a goroutine — works on Win/Linux. On macOS the tray
// will appear once the Wails NSApplication is up.
func (a *App) startTrayIcon() {
	tray.mu.Lock()
	if tray.started {
		tray.mu.Unlock()
		return
	}
	tray.started = true
	tray.mu.Unlock()

	onReady := func() {
		systray.SetIcon(iconIdle)
		systray.SetTitle("")
		systray.SetTooltip("MasterHttpRelayVPN — stopped")

		tray.itemShow = systray.AddMenuItem("Show window", "Open the main window")
		tray.itemHide = systray.AddMenuItem("Hide window", "Hide to tray")
		systray.AddSeparator()
		tray.itemStart = systray.AddMenuItem("Start proxy", "Start the local proxy")
		tray.itemStop = systray.AddMenuItem("Stop proxy", "Stop the local proxy")
		tray.itemStop.Disable()
		systray.AddSeparator()
		tray.itemQuit = systray.AddMenuItem("Quit", "Exit MasterHttpRelayVPN")

		go func() {
			for {
				select {
				case <-tray.stopCh:
					return
				case <-tray.itemShow.ClickedCh:
					if a.wailsCtx != nil {
						wailsRuntime.WindowShow(a.wailsCtx)
						wailsRuntime.WindowUnminimise(a.wailsCtx)
					}
				case <-tray.itemHide.ClickedCh:
					if a.wailsCtx != nil {
						wailsRuntime.WindowHide(a.wailsCtx)
					}
				case <-tray.itemStart.ClickedCh:
					go func() {
						if err := a.StartProxy(); err != nil {
							a.logger.Warn("tray start failed", "err", err)
						}
					}()
				case <-tray.itemStop.ClickedCh:
					go func() {
						_ = a.StopProxy()
					}()
				case <-tray.itemQuit.ClickedCh:
					a.Quit()
					return
				}
			}
		}()
	}

	onExit := func() {
		// Nothing to do; Wails owns app lifecycle.
	}

	go systray.Run(onReady, onExit)
}

// stopTrayIcon tears down the tray.
func (a *App) stopTrayIcon() {
	tray.stopOnce.Do(func() {
		close(tray.stopCh)
		systray.Quit()
	})
}

// refreshTrayIcon updates the icon and menu enable-state to match a.state.
func (a *App) refreshTrayIcon() {
	if tray.itemStart == nil {
		return // tray not yet initialized
	}
	a.mu.Lock()
	st := a.state
	a.mu.Unlock()

	switch st {
	case StateRunning:
		systray.SetIcon(iconActive)
		systray.SetTooltip("MasterHttpRelayVPN — running")
		tray.itemStart.Disable()
		tray.itemStop.Enable()
	case StateStarting, StateStopping:
		systray.SetIcon(iconIdle)
		systray.SetTooltip("MasterHttpRelayVPN — " + string(st))
		tray.itemStart.Disable()
		tray.itemStop.Disable()
	case StateError:
		systray.SetIcon(iconError)
		systray.SetTooltip("MasterHttpRelayVPN — error")
		tray.itemStart.Enable()
		tray.itemStop.Disable()
	default: // StateStopped
		systray.SetIcon(iconIdle)
		systray.SetTooltip("MasterHttpRelayVPN — stopped")
		tray.itemStart.Enable()
		tray.itemStop.Disable()
	}
}
