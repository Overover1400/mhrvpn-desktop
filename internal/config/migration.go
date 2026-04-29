package config

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
)

// MigrationCandidate describes a discovered upstream config we could import.
type MigrationCandidate struct {
	Path   string
	Source string // human-readable label, e.g. "Python project"
}

// FindMigrationCandidates looks in common locations for an existing
// upstream Python project's config.json that we could offer to import.
func FindMigrationCandidates() []MigrationCandidate {
	var out []MigrationCandidate

	home, err := os.UserHomeDir()
	if err != nil {
		return out
	}

	// Common spots people clone the Python repo to.
	candidates := []string{
		filepath.Join(home, "MasterHttpRelayVPN", "config.json"),
		filepath.Join(home, "Documents", "MasterHttpRelayVPN", "config.json"),
		filepath.Join(home, "Desktop", "MasterHttpRelayVPN", "config.json"),
		filepath.Join(home, "Downloads", "MasterHttpRelayVPN", "config.json"),
		filepath.Join(home, "Projects", "MasterHttpRelayVPN", "config.json"),
		filepath.Join(home, "src", "MasterHttpRelayVPN", "config.json"),
	}

	if runtime.GOOS == "windows" {
		// Also try common Windows download paths.
		if userprofile := os.Getenv("USERPROFILE"); userprofile != "" {
			candidates = append(candidates,
				filepath.Join(userprofile, "Downloads", "MasterHttpRelayVPN", "config.json"),
			)
		}
	}

	seen := map[string]bool{}
	for _, c := range candidates {
		abs, err := filepath.Abs(c)
		if err != nil {
			continue
		}
		if seen[abs] {
			continue
		}
		seen[abs] = true
		if info, err := os.Stat(abs); err == nil && !info.IsDir() {
			out = append(out, MigrationCandidate{
				Path:   abs,
				Source: "Python project",
			})
		}
	}
	return out
}

// ImportFrom reads a config.json from the given path and merges it into
// the current config. Desktop-only fields are preserved.
func (c *Config) ImportFrom(path string) error {
	if path == "" {
		return errors.New("empty path")
	}

	imported, err := LoadOrCreate(path)
	if err != nil {
		return err
	}

	// Preserve desktop-only fields from current config.
	autoStart := c.AutoStart
	startMin := c.StartMinimized
	autoSysProxy := c.AutoSetSysProxy
	launchLogin := c.LaunchAtLogin
	uiLang := c.UILanguage

	*c = *imported

	c.AutoStart = autoStart
	c.StartMinimized = startMin
	c.AutoSetSysProxy = autoSysProxy
	c.LaunchAtLogin = launchLogin
	c.UILanguage = uiLang

	c.Normalize()
	return nil
}
