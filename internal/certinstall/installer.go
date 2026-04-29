// Package certinstall handles trusting the locally generated CA in the
// host OS and (separately) Firefox's NSS trust store.
package certinstall

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// Result captures whether install succeeded and a human message.
type Result struct {
	OS       bool   `json:"os"`        // installed in OS trust store
	Firefox  bool   `json:"firefox"`   // installed in Firefox NSS DB
	Message  string `json:"message"`
}

// Installer abstracts platform-specific install logic.
type Installer interface {
	InstallOSCert(certPath string) error
	IsOSTrusted(certPath string) (bool, error)
	UninstallOSCert(certPath string) error
}

// NewPlatformInstaller returns the OS-specific Installer.
// Exported so other packages (e.g. app) can reuse it for trust checks
// without re-implementing the platform switch.
func NewPlatformInstaller() (Installer, error) {
	return newPlatformInstaller()
}

// InstallFromDir is a convenience used by `--install-cert` CLI.
func InstallFromDir(caDir string) error {
	cert := filepath.Join(caDir, "ca.crt")
	if _, err := os.Stat(cert); err != nil {
		return fmt.Errorf("ca.crt not found in %s: %w", caDir, err)
	}
	inst, err := newPlatformInstaller()
	if err != nil {
		return err
	}
	if err := inst.InstallOSCert(cert); err != nil {
		return err
	}
	if err := InstallFirefoxAll(cert); err != nil {
		// Firefox failure is non-fatal; many users don't have it.
		fmt.Fprintf(os.Stderr, "warning: Firefox cert install failed: %v\n", err)
	}
	return nil
}

// EnsureTrusted is the high-level call used at app startup.
func EnsureTrusted(certPath string) (Result, error) {
	inst, err := newPlatformInstaller()
	if err != nil {
		return Result{}, err
	}

	osOK, _ := inst.IsOSTrusted(certPath)
	res := Result{OS: osOK}

	if !osOK {
		if ierr := inst.InstallOSCert(certPath); ierr != nil {
			res.Message = "Could not install OS cert automatically: " + ierr.Error()
			return res, ierr
		}
		res.OS = true
	}

	ffErr := InstallFirefoxAll(certPath)
	res.Firefox = ffErr == nil
	if ffErr != nil && !errors.Is(ffErr, errNoFirefoxProfiles) {
		res.Message = "Firefox cert install incomplete: " + ffErr.Error()
	}
	return res, nil
}
