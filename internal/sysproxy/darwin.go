//go:build darwin

package sysproxy

import (
	"fmt"
	"os/exec"
	"strconv"
	"strings"
)

type macController struct {
	saved map[string]Settings // per network service
}

func newPlatform() (Controller, error) {
	return &macController{saved: map[string]Settings{}}, nil
}

func (c *macController) Apply(s Settings) error {
	services, err := listNetworkServices()
	if err != nil {
		return err
	}
	for _, svc := range services {
		if _, ok := c.saved[svc]; !ok {
			cur, _ := readService(svc)
			c.saved[svc] = cur
		}

		if !s.Enabled {
			_ = run("networksetup", "-setwebproxystate", svc, "off")
			_ = run("networksetup", "-setsecurewebproxystate", svc, "off")
			continue
		}

		_ = run("networksetup", "-setwebproxy", svc, s.Host, strconv.Itoa(s.Port))
		_ = run("networksetup", "-setsecurewebproxy", svc, s.Host, strconv.Itoa(s.Port))
		_ = run("networksetup", "-setwebproxystate", svc, "on")
		_ = run("networksetup", "-setsecurewebproxystate", svc, "on")
		if len(s.Bypass) > 0 {
			args := append([]string{"-setproxybypassdomains", svc}, s.Bypass...)
			_ = run("networksetup", args...)
		}
	}
	return nil
}

func (c *macController) Restore() error {
	for svc, s := range c.saved {
		applyOne(svc, s)
	}
	return nil
}

func (c *macController) Current() (Settings, error) {
	services, err := listNetworkServices()
	if err != nil || len(services) == 0 {
		return Settings{}, err
	}
	return readService(services[0])
}

func applyOne(svc string, s Settings) {
	if !s.Enabled {
		_ = run("networksetup", "-setwebproxystate", svc, "off")
		_ = run("networksetup", "-setsecurewebproxystate", svc, "off")
		return
	}
	_ = run("networksetup", "-setwebproxy", svc, s.Host, strconv.Itoa(s.Port))
	_ = run("networksetup", "-setsecurewebproxy", svc, s.Host, strconv.Itoa(s.Port))
	_ = run("networksetup", "-setwebproxystate", svc, "on")
	_ = run("networksetup", "-setsecurewebproxystate", svc, "on")
}

func listNetworkServices() ([]string, error) {
	out, err := exec.Command("networksetup", "-listallnetworkservices").Output()
	if err != nil {
		return nil, err
	}
	var services []string
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "*") || strings.Contains(line, "asterisk") {
			continue
		}
		services = append(services, line)
	}
	return services, nil
}

func readService(svc string) (Settings, error) {
	out, _ := exec.Command("networksetup", "-getwebproxy", svc).Output()
	s := Settings{}
	for _, line := range strings.Split(string(out), "\n") {
		parts := strings.SplitN(line, ":", 2)
		if len(parts) != 2 {
			continue
		}
		k := strings.TrimSpace(parts[0])
		v := strings.TrimSpace(parts[1])
		switch k {
		case "Enabled":
			s.Enabled = v == "Yes"
		case "Server":
			s.Host = v
		case "Port":
			fmt.Sscanf(v, "%d", &s.Port)
		}
	}
	return s, nil
}

func run(name string, args ...string) error {
	return exec.Command(name, args...).Run()
}
