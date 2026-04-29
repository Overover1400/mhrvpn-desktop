package app

import (
	"github.com/masterking32/mhrvpn-desktop/internal/certinstall"
)

// newCertChecker returns the platform Installer used by GetStatus to
// query whether the OS already trusts our CA. It's a thin shim so tests
// can stub it out without touching certinstall directly.
func newCertChecker() (certinstall.Installer, error) {
	return certinstall.NewPlatformInstaller()
}
