package config

import (
	"os"
	"path/filepath"
	"runtime"
)

// Default returns a Config populated with values matching the upstream
// Python project's config.example.json defaults.
func Default() *Config {
	return &Config{
		Mode:          "apps_script",
		GoogleIP:      "216.239.38.120",
		FrontDomain:   "www.google.com",
		AuthKey:       "your-secret-password-here",
		ListenHost:    "127.0.0.1",
		ListenPort:    8085,
		Socks5Enabled: true,
		Socks5Port:    1080,
		LogLevel:      "INFO",
		VerifySSL:     true,
		LANSharing:    false,

		RelayTimeout:      25,
		TLSConnectTimeout: 15,
		TCPConnectTimeout: 10,

		MaxResponseBodyBytes: 209715200, // 200 MiB

		ChunkedDownloadExtensions: []string{
			".zip", ".rar", ".7z", ".tar", ".gz", ".tgz", ".bz2", ".xz",
			".iso", ".dmg", ".pkg", ".deb", ".rpm", ".msi", ".exe",
			".apk", ".ipa", ".jar",
			".mp4", ".mkv", ".avi", ".mov", ".webm", ".flv",
			".mp3", ".flac", ".wav", ".m4a",
			".pdf",
		},
		ChunkedDownloadMinSize:     5242880, // 5 MiB
		ChunkedDownloadChunkSize:   524288,  // 512 KiB
		ChunkedDownloadMaxParallel: 8,
		ChunkedDownloadMaxChunks:   256,

		BlockHosts: []string{},
		BypassHosts: []string{
			"localhost",
			".local",
			".lan",
			".home.arpa",
		},
		DirectGoogleExclude: []string{
			"docs.google.com",
			"drive.google.com",
			"sheets.google.com",
			"script.google.com",
			"apps-script.googleusercontent.com",
		},
		YoutubeViaRelay: false,

		// Desktop defaults
		AutoStart:       false,
		StartMinimized:  false,
		AutoSetSysProxy: true,
		LaunchAtLogin:   false,
		UILanguage:      "auto",
	}
}

// DefaultPath returns the conventional config location for the host OS.
// Order of preference: $MHRVPN_CONFIG, portable mode (next to binary),
// user config dir.
func DefaultPath() string {
	if env := os.Getenv("MHRVPN_CONFIG"); env != "" {
		return env
	}

	// Portable mode: config.json next to the binary.
	if exe, err := os.Executable(); err == nil {
		portable := filepath.Join(filepath.Dir(exe), "config.json")
		if _, err := os.Stat(portable); err == nil {
			return portable
		}
	}

	// User config dir.
	dir, err := os.UserConfigDir()
	if err != nil {
		// Last-resort fallback.
		dir = "."
	}
	appDir := filepath.Join(dir, appDirName())
	return filepath.Join(appDir, "config.json")
}

func appDirName() string {
	switch runtime.GOOS {
	case "darwin":
		return "MasterHttpRelayVPN"
	case "windows":
		return "MasterHttpRelayVPN"
	default:
		return "masterhttprelayvpn"
	}
}

// DataDir returns the directory containing the config.
func DataDir(configPath string) string {
	return filepath.Dir(configPath)
}

// CADir returns the path to the CA cert directory (alongside config).
func CADir(configPath string) string {
	return filepath.Join(DataDir(configPath), "ca")
}
