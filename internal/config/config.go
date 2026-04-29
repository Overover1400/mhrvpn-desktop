// Package config loads, validates, and persists user configuration.
// The schema is intentionally compatible with the upstream Python project's
// config.json so users can migrate by copying the file over.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// Config mirrors the upstream config.example.json schema, plus a few
// desktop-only fields. All json tags must match the Python version exactly.
type Config struct {
	// --- Core relay settings ---
	Mode         string   `json:"mode"`         // always "apps_script" for v1
	GoogleIP     string   `json:"google_ip"`    // Google frontend IP for fronting
	FrontDomain  string   `json:"front_domain"` // SNI / Host header front
	ScriptID     string   `json:"script_id"`    // single deployment
	ScriptIDs    []string `json:"script_ids"`   // load-balanced deployments
	AuthKey      string   `json:"auth_key"`     // shared secret with Code.gs
	ListenHost   string   `json:"listen_host"`
	ListenPort   int      `json:"listen_port"`
	Socks5Enabled bool    `json:"socks5_enabled"`
	Socks5Port   int      `json:"socks5_port"`
	LogLevel     string   `json:"log_level"`
	VerifySSL    bool     `json:"verify_ssl"`
	LANSharing   bool     `json:"lan_sharing"`

	// --- Timeouts ---
	RelayTimeout      int `json:"relay_timeout"`
	TLSConnectTimeout int `json:"tls_connect_timeout"`
	TCPConnectTimeout int `json:"tcp_connect_timeout"`

	// --- Body limits ---
	MaxResponseBodyBytes int64 `json:"max_response_body_bytes"`

	// --- Chunked download ---
	ChunkedDownloadExtensions []string `json:"chunked_download_extensions"`
	ChunkedDownloadMinSize    int64    `json:"chunked_download_min_size"`
	ChunkedDownloadChunkSize  int64    `json:"chunked_download_chunk_size"`
	ChunkedDownloadMaxParallel int     `json:"chunked_download_max_parallel"`
	ChunkedDownloadMaxChunks   int     `json:"chunked_download_max_chunks"`

	// --- Routing ---
	BlockHosts          []string `json:"block_hosts"`
	BypassHosts         []string `json:"bypass_hosts"`
	DirectGoogleExclude []string `json:"direct_google_exclude"`
	YoutubeViaRelay     bool     `json:"youtube_via_relay"`

	// --- Desktop-only fields (ignored by Python version) ---
	AutoStart        bool   `json:"auto_start,omitempty"`         // start proxy on app launch
	StartMinimized   bool   `json:"start_minimized,omitempty"`    // hide main window on launch
	AutoSetSysProxy  bool   `json:"auto_set_sys_proxy,omitempty"` // configure OS proxy on start
	LaunchAtLogin    bool   `json:"launch_at_login,omitempty"`
	UILanguage       string `json:"ui_language,omitempty"` // "en" / "fa" / "auto"
}

var (
	mu sync.RWMutex
)

// LoadOrCreate reads config from path, creating defaults if absent.
func LoadOrCreate(path string) (*Config, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("create config dir: %w", err)
	}

	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		c := Default()
		if err := Save(path, c); err != nil {
			return nil, err
		}
		return c, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read config: %w", err)
	}

	c := Default()
	// Decode into the defaults so unset fields remain populated.
	if err := json.Unmarshal(data, c); err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}
	c.Normalize()
	return c, nil
}

// Save persists the config atomically (write tmp + rename).
func Save(path string, c *Config) error {
	mu.Lock()
	defer mu.Unlock()

	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal: %w", err)
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return fmt.Errorf("write tmp: %w", err)
	}
	return os.Rename(tmp, path)
}

// AllScriptIDs returns the canonical set of deployment IDs to use.
// Combines script_id (single) with script_ids (multi) and dedupes.
func (c *Config) AllScriptIDs() []string {
	seen := map[string]struct{}{}
	var out []string
	add := func(id string) {
		if id == "" {
			return
		}
		if _, ok := seen[id]; ok {
			return
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	add(c.ScriptID)
	for _, id := range c.ScriptIDs {
		add(id)
	}
	return out
}

// Validate returns nil if the config is usable for starting the proxy.
func (c *Config) Validate() error {
	if len(c.AllScriptIDs()) == 0 {
		return errors.New("script_id is required (paste your Apps Script Deployment ID)")
	}
	if c.AuthKey == "" || c.AuthKey == "your-secret-password-here" {
		return errors.New("auth_key must be set to a non-default secret")
	}
	if c.ListenPort < 1 || c.ListenPort > 65535 {
		return fmt.Errorf("listen_port out of range: %d", c.ListenPort)
	}
	if c.Socks5Enabled && (c.Socks5Port < 1 || c.Socks5Port > 65535) {
		return fmt.Errorf("socks5_port out of range: %d", c.Socks5Port)
	}
	if c.GoogleIP == "" {
		return errors.New("google_ip is empty")
	}
	if c.FrontDomain == "" {
		return errors.New("front_domain is empty")
	}
	return nil
}

// Normalize applies LAN-sharing implications and trims strings.
func (c *Config) Normalize() {
	if c.LANSharing && (c.ListenHost == "" || c.ListenHost == "127.0.0.1" || c.ListenHost == "localhost") {
		c.ListenHost = "0.0.0.0"
	}
	if c.ListenHost == "" {
		c.ListenHost = "127.0.0.1"
	}
	if c.Mode == "" {
		c.Mode = "apps_script"
	}
}
