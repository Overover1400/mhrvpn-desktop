// Package sysproxy configures the OS-level HTTP/HTTPS proxy settings so
// the user doesn't have to fiddle with browser settings.
package sysproxy

// Settings describes the desired proxy state.
type Settings struct {
	Host    string
	Port    int
	Bypass  []string // hosts/CIDRs to bypass
	Enabled bool
}

// Controller is implemented per-OS.
type Controller interface {
	Apply(s Settings) error
	Restore() error
	Current() (Settings, error)
}

// New returns the OS-appropriate Controller.
func New() (Controller, error) {
	return newPlatform()
}

// DefaultBypass is a reasonable list of hosts to never proxy.
var DefaultBypass = []string{
	"localhost",
	"127.0.0.1",
	"::1",
	"*.local",
	"169.254/16",
	"10.*",
	"192.168.*",
}
