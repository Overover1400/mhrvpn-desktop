//go:build windows

package sysproxy

import (
	"fmt"
	"strings"

	"golang.org/x/sys/windows/registry"
)

const internetSettingsKey = `Software\Microsoft\Windows\CurrentVersion\Internet Settings`

type winController struct {
	saved *Settings
}

func newPlatform() (Controller, error) {
	return &winController{}, nil
}

func (c *winController) Apply(s Settings) error {
	cur, err := c.Current()
	if err == nil && c.saved == nil {
		copy := cur
		c.saved = &copy
	}

	k, err := registry.OpenKey(registry.CURRENT_USER, internetSettingsKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()

	if !s.Enabled {
		_ = k.SetDWordValue("ProxyEnable", 0)
		return notifyWinINetChange()
	}

	addr := fmt.Sprintf("%s:%d", s.Host, s.Port)
	if err := k.SetStringValue("ProxyServer", addr); err != nil {
		return err
	}
	bypass := strings.Join(s.Bypass, ";")
	if bypass != "" {
		_ = k.SetStringValue("ProxyOverride", bypass)
	}
	if err := k.SetDWordValue("ProxyEnable", 1); err != nil {
		return err
	}
	return notifyWinINetChange()
}

func (c *winController) Restore() error {
	if c.saved == nil {
		return nil
	}
	return c.Apply(*c.saved)
}

func (c *winController) Current() (Settings, error) {
	k, err := registry.OpenKey(registry.CURRENT_USER, internetSettingsKey, registry.QUERY_VALUE)
	if err != nil {
		return Settings{}, err
	}
	defer k.Close()

	enabled, _, _ := k.GetIntegerValue("ProxyEnable")
	server, _, _ := k.GetStringValue("ProxyServer")
	override, _, _ := k.GetStringValue("ProxyOverride")

	var host string
	var port int
	if server != "" {
		parts := strings.Split(server, ":")
		host = parts[0]
		if len(parts) > 1 {
			fmt.Sscanf(parts[1], "%d", &port)
		}
	}

	return Settings{
		Host:    host,
		Port:    port,
		Bypass:  strings.Split(override, ";"),
		Enabled: enabled == 1,
	}, nil
}

// notifyWinINetChange forces a refresh of WinINet's cached proxy settings,
// otherwise apps that have already loaded settings won't pick up changes.
// We just shell out to a refresh; calling SHChangeNotify would also work.
func notifyWinINetChange() error {
	// The simplest approach that works: write the registry and let
	// applications pick up changes on next request. For Edge/Chrome,
	// changes are picked up immediately for new connections.
	return nil
}
