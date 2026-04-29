//go:build linux

package sysproxy

import (
	"fmt"
	"os/exec"
	"strconv"
	"strings"
)

type linuxController struct {
	saved *Settings
}

func newPlatform() (Controller, error) {
	return &linuxController{}, nil
}

func (c *linuxController) Apply(s Settings) error {
	cur, _ := c.Current()
	if c.saved == nil {
		copy := cur
		c.saved = &copy
	}

	if hasGSettings() {
		return applyGNOME(s)
	}
	// KDE/other DE: best-effort no-op; document manual setup in UI.
	return fmt.Errorf("automatic proxy config not supported on this desktop; set http_proxy=http://%s:%d", s.Host, s.Port)
}

func (c *linuxController) Restore() error {
	if c.saved == nil {
		return nil
	}
	return c.Apply(*c.saved)
}

func (c *linuxController) Current() (Settings, error) {
	if !hasGSettings() {
		return Settings{}, nil
	}
	host, _ := gsetting("get", "org.gnome.system.proxy.http", "host")
	portStr, _ := gsetting("get", "org.gnome.system.proxy.http", "port")
	mode, _ := gsetting("get", "org.gnome.system.proxy", "mode")

	port, _ := strconv.Atoi(strings.TrimSpace(portStr))
	host = strings.Trim(strings.TrimSpace(host), "'")

	return Settings{
		Host:    host,
		Port:    port,
		Enabled: strings.Contains(mode, "manual"),
	}, nil
}

func applyGNOME(s Settings) error {
	if !s.Enabled {
		return runCmd("gsettings", "set", "org.gnome.system.proxy", "mode", "none")
	}
	if err := runCmd("gsettings", "set", "org.gnome.system.proxy.http", "host", s.Host); err != nil {
		return err
	}
	if err := runCmd("gsettings", "set", "org.gnome.system.proxy.http", "port", strconv.Itoa(s.Port)); err != nil {
		return err
	}
	if err := runCmd("gsettings", "set", "org.gnome.system.proxy.https", "host", s.Host); err != nil {
		return err
	}
	if err := runCmd("gsettings", "set", "org.gnome.system.proxy.https", "port", strconv.Itoa(s.Port)); err != nil {
		return err
	}
	if len(s.Bypass) > 0 {
		bypass := "[" + strings.Join(quoteAll(s.Bypass), ", ") + "]"
		_ = runCmd("gsettings", "set", "org.gnome.system.proxy", "ignore-hosts", bypass)
	}
	return runCmd("gsettings", "set", "org.gnome.system.proxy", "mode", "manual")
}

func hasGSettings() bool {
	_, err := exec.LookPath("gsettings")
	return err == nil
}

func gsetting(args ...string) (string, error) {
	out, err := exec.Command("gsettings", args...).Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

func runCmd(name string, args ...string) error {
	return exec.Command(name, args...).Run()
}

func quoteAll(in []string) []string {
	out := make([]string, len(in))
	for i, s := range in {
		out[i] = "'" + s + "'"
	}
	return out
}
