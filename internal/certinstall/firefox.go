package certinstall

import (
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

var errNoFirefoxProfiles = errors.New("no Firefox profiles found")

// InstallFirefoxAll iterates known Firefox profile directories and installs
// the cert into each NSS DB (cert9.db). Returns errNoFirefoxProfiles if none
// were found.
func InstallFirefoxAll(certPath string) error {
	profiles, err := firefoxProfiles()
	if err != nil {
		return err
	}
	if len(profiles) == 0 {
		return errNoFirefoxProfiles
	}

	bin, err := nssCertutilBinary()
	if err != nil {
		return fmt.Errorf("certutil (NSS) not found; install nss-tools: %w", err)
	}

	var firstErr error
	for _, p := range profiles {
		dbPath := "sql:" + p
		// Remove any existing entry under the same nickname so re-install
		// is idempotent.
		_ = exec.Command(bin, "-D", "-d", dbPath, "-n", "MasterHttpRelayVPN").Run()

		cmd := exec.Command(bin, "-A", "-d", dbPath,
			"-n", "MasterHttpRelayVPN", "-t", "C,,", "-i", certPath)
		out, err := cmd.CombinedOutput()
		if err != nil && firstErr == nil {
			firstErr = fmt.Errorf("certutil -A in %s: %w (%s)", p, err, string(out))
		}
	}
	return firstErr
}

func firefoxProfiles() ([]string, error) {
	root, err := firefoxRoot()
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(root); err != nil {
		return nil, nil
	}

	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}

	var out []string
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		profile := filepath.Join(root, e.Name())
		// Only directories that contain cert9.db are real profiles.
		if _, err := os.Stat(filepath.Join(profile, "cert9.db")); err == nil {
			out = append(out, profile)
		}
	}
	return out, nil
}

func firefoxRoot() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	switch runtime.GOOS {
	case "windows":
		appdata := os.Getenv("APPDATA")
		if appdata == "" {
			return "", errors.New("APPDATA not set")
		}
		return filepath.Join(appdata, "Mozilla", "Firefox", "Profiles"), nil
	case "darwin":
		return filepath.Join(home, "Library", "Application Support", "Firefox", "Profiles"), nil
	default:
		return filepath.Join(home, ".mozilla", "firefox"), nil
	}
}

// nssCertutilBinary locates the NSS `certutil` (NOT Windows certutil!).
// Looks in common Firefox install dirs first, then $PATH.
func nssCertutilBinary() (string, error) {
	candidates := []string{}
	switch runtime.GOOS {
	case "windows":
		// Firefox bundles certutil.exe in some builds.
		for _, p := range []string{
			`C:\Program Files\Mozilla Firefox\certutil.exe`,
			`C:\Program Files (x86)\Mozilla Firefox\certutil.exe`,
		} {
			candidates = append(candidates, p)
		}
	case "darwin":
		candidates = append(candidates,
			"/Applications/Firefox.app/Contents/MacOS/certutil",
		)
	}

	for _, c := range candidates {
		if _, err := os.Stat(c); err == nil {
			return c, nil
		}
	}

	if path, err := exec.LookPath("certutil"); err == nil {
		// On Windows the system certutil is a different binary; prefer
		// nss-bundled one if available, else error.
		if runtime.GOOS == "windows" && !strings.Contains(strings.ToLower(path), "firefox") {
			return "", errors.New("system certutil found but not NSS")
		}
		return path, nil
	}
	return "", errors.New("certutil not in PATH")
}

// base64DecodeStrict is a small wrapper used by platform installers.
func base64DecodeStrict(s string) ([]byte, error) {
	return base64.StdEncoding.DecodeString(s)
}
