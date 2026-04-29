# MasterHttpRelayVPN — Desktop

Cross-platform desktop client for [MasterHttpRelayVPN](https://github.com/masterking32/MasterHttpRelayVPN), written in Go with a Svelte UI via [Wails](https://wails.io). Tunnels traffic through your own Google Apps Script deployment using domain fronting.

Runs on Windows, macOS, and Linux. Single binary (no Python, no Node.js installed on the user's machine). Includes a system tray icon, an in-app config editor, an IP scanner, and a one-click certificate installer.

## How it works

1. You deploy a small Apps Script (`apps_script/Code.gs`) under your own Google account. Google gives you a Deployment ID.
2. The desktop app runs a local HTTP / SOCKS5 proxy. When apps connect through it:
   - For most destinations, the app wraps each request in a JSON envelope and POSTs it to your Apps Script. The script fetches the URL on Google's network and returns the response.
   - The connection to Google is "domain-fronted": the visible TLS handshake uses `www.google.com` as the SNI, while the actual destination (`script.google.com`) is hidden inside the encrypted channel.
   - For Google's own services (YouTube, Drive, Maps, etc.) the app uses a cheaper path: a raw TCP tunnel with the SNI rewritten to `www.google.com`. No Apps Script quota is consumed.
3. The result is a working HTTPS proxy that survives most filtering systems because the visible traffic looks indistinguishable from regular Google usage.

## Quick start

```bash
git clone https://github.com/masterking32/MasterHttpRelayVPN-desktop.git
cd MasterHttpRelayVPN-desktop

# Install the Wails CLI once
go install github.com/wailsapp/wails/v2/cmd/wails@latest

# Run in dev mode (hot-reload of Svelte UI)
wails dev

# Or build a release binary
./scripts/build-all.sh
# Output: build/bin/mhrvpn (or .exe / .app)
```

The first time you run it, the in-app setup wizard walks you through:

1. Pasting `Code.gs` into a new Apps Script project and deploying it.
2. Entering the Deployment ID and an auth key.
3. Installing the local CA certificate so HTTPS interception works.

After that, click "Start" — your system proxy is automatically configured while the app runs and restored when you stop.

## Repository layout

```
mhrvpn-desktop/
├── main.go                     # Entry point + Wails options
├── apps_script/Code.gs         # Server-side Apps Script you deploy
├── internal/
│   ├── app/                    # Wails-bound App, system tray, lifecycle
│   ├── config/                 # JSON config, defaults, migration
│   ├── proxy/                  # HTTP CONNECT + SOCKS5 listeners, routing
│   ├── relay/                  # Apps Script client + domain fronting
│   ├── mitm/                   # Local CA + per-host leaf certs
│   ├── certinstall/            # OS / Firefox trust store install
│   ├── sysproxy/               # OS proxy settings (apply + restore)
│   ├── scanner/                # Google IP latency scanner
│   ├── logging/                # slog handler + ring buffer
│   └── version/                # Build-time version stamping
├── frontend/                   # Svelte UI (Vite)
│   ├── src/App.svelte
│   ├── src/lib/                # Status, Config, Scanner, Logs, Setup, About
│   └── src/stores/state.js     # Wails event-bound stores
├── assets/                     # App and tray icons
├── scripts/                    # build-all.sh, sign-windows.ps1, notarize-macos.sh
└── wails.json                  # Wails build config
```

## Configuration

The desktop app keeps the same JSON schema as the Python project, so you can copy your existing `config.json` over (or use the wizard's "Import existing config" button which scans common clone locations).

Key fields:

| Field | Default | Notes |
| --- | --- | --- |
| `script_id` | _empty_ | Apps Script deployment ID — required. |
| `script_ids` | `[]` | Additional deployments for round-robin load balancing (multiplies your daily quota). |
| `auth_key` | `your-secret-password-here` | Must match the auth key in `Code.gs`. **Change this.** |
| `google_ip` | `216.239.38.120` | Front IP. Use the IP scanner to find the fastest one for your network. |
| `front_domain` | `www.google.com` | SNI presented during the TLS handshake. |
| `listen_port` | `8085` | Local HTTP proxy port. |
| `socks5_port` | `1080` | Local SOCKS5 port. |
| `youtube_via_relay` | `false` | YouTube via SafeSearch-restricted front IP breaks playback; flip to `true` to send YT through Apps Script (uses quota). |

Config is stored at:

- **Windows:** `%APPDATA%\MasterHttpRelayVPN\config.json`
- **macOS:** `~/Library/Application Support/MasterHttpRelayVPN/config.json`
- **Linux:** `~/.config/masterhttprelayvpn/config.json`

Or for portable use, place a `config.json` next to the binary and the app will pick it up automatically.

## Quotas

Free Google accounts allow ~20,000 URL Fetch calls per 24 hours per Apps Script deployment. To increase capacity, deploy `Code.gs` multiple times (each gets its own ID), then list all the IDs in the "Additional Script IDs" textarea in the Configuration tab. The app will round-robin between them.

Workspace (paid) accounts get higher limits.

## SOCKS5 caveat

Telegram, BitTorrent, and some other clients pre-resolve hostnames to IPs before connecting via SOCKS5 — they ask the proxy "tunnel to 1.2.3.4:443" with no hostname. We can't MITM-and-relay an unknown hostname, so these connections fall through to a direct TCP tunnel, which won't bypass IP-level blocking. For these clients, configure them to use the **HTTP proxy** instead (where domain names are preserved end-to-end).

## Building

| Platform | Native build | Notes |
| --- | --- | --- |
| Windows | `wails build -platform windows/amd64` | Use mingw or build on Windows. |
| macOS   | `wails build -platform darwin/universal` | Native Apple Silicon + Intel. Notarize for distribution. |
| Linux   | `wails build -platform linux/amd64` | Output is a single binary; can be wrapped as AppImage. |

Wails uses native webviews, so cross-OS cross-compilation is awkward. The CI matrix in `.github/workflows/ci.yml` builds each platform on its own runner.

## License

MIT, matching the upstream Python project.

## Acknowledgements

Built on the protocol and routing logic of the original [MasterHttpRelayVPN](https://github.com/masterking32/MasterHttpRelayVPN) Python project. The desktop client preserves the same `config.json` schema and `Code.gs` server endpoint so users can move between the two without reconfiguring.
