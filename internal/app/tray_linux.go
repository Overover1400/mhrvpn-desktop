//go:build linux

package app

// On Linux we deliberately skip the in-process tray icon for two reasons:
//
//  1. getlantern/systray and Wails both want to own the GTK main loop.
//     Running them in the same process causes a SIGABRT during gtk_init.
//
//  2. Modern GNOME (the default desktop on Ubuntu 22.04+ / 24.04) does
//     not render legacy tray icons in its top bar by default; users have
//     to install the AppIndicator GNOME Shell extension to see them.
//     KDE, XFCE, and Cinnamon do show them, but the GTK-loop conflict
//     above still applies.
//
// If you want a tray icon on Linux, the cleanest path is a separate
// helper binary that runs alongside the main app and talks to it over
// a Unix socket. That's out of scope for v1.

func (a *App) startTrayIcon()   {}
func (a *App) stopTrayIcon()    {}
func (a *App) refreshTrayIcon() {}
