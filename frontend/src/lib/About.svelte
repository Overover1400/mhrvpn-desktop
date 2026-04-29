<script>
  import { onMount } from 'svelte'
  import { getVersion, getCAPath } from '../stores/state.js'

  let version = ''
  let caPath = ''

  onMount(async () => {
    version = await getVersion()
    caPath = await getCAPath()
  })
</script>

<div class="panel">
  <h2>About</h2>
  <div class="row"><span class="k">Version</span><span class="v">{version}</span></div>
  <div class="row"><span class="k">CA file</span><span class="v mono">{caPath}</span></div>
  <div class="row">
    <span class="k">Project</span>
    <span class="v">
      <a href="https://github.com/masterking32/MasterHttpRelayVPN" target="_blank">github.com/masterking32/MasterHttpRelayVPN</a>
    </span>
  </div>

  <hr />

  <h3>How it works</h3>
  <p>
    MasterHttpRelayVPN tunnels your traffic through a Google Apps Script
    web app deployed under your own Google account. The connection to
    Google is "domain-fronted" — the visible TLS handshake looks like a
    normal request to www.google.com, while the actual destination
    (script.google.com) is hidden inside the encrypted channel. Most
    middleboxes only see the SNI, which makes the relay traffic look
    indistinguishable from regular Google usage.
  </p>

  <h3>Quotas</h3>
  <p>
    Free Google accounts allow about 20,000 URL Fetch calls per 24 hours
    per Apps Script deployment. You can deploy multiple copies of the
    same Code.gs and add all the deployment IDs to "Additional Script
    IDs" — the desktop app will round-robin between them and your
    effective quota multiplies accordingly.
  </p>

  <h3>Limits</h3>
  <p>
    SOCKS5 has a fundamental limitation: many clients (Telegram,
    BitTorrent) pre-resolve hostnames to IP addresses before connecting,
    so they ask SOCKS5 to "tunnel to 1.2.3.4:443" — at which point we no
    longer have the hostname needed to MITM-and-relay. Such connections
    fall through to a direct TCP tunnel, which won't bypass IP-based
    blocking. For these clients, configure them to use the HTTP proxy
    instead, where domain names are preserved.
  </p>
</div>

<style>
  .panel { background: var(--card); border: 1px solid var(--border); border-radius: 12px; padding: 22px; }
  h2 { font-size: 15px; text-transform: uppercase; letter-spacing: 0.08em; color: var(--muted); margin: 0 0 18px 0; }
  h3 { font-size: 14px; margin: 18px 0 8px 0; }
  .row { display: flex; gap: 16px; padding: 8px 0; border-bottom: 1px solid var(--border); }
  .k { width: 100px; color: var(--muted); font-size: 13px; }
  .v { color: var(--text); font-size: 13px; flex: 1; word-break: break-all; }
  .mono { font-family: 'JetBrains Mono', ui-monospace, monospace; font-size: 12px; }
  hr { border: none; border-top: 1px solid var(--border); margin: 18px 0; }
  p { color: var(--text); line-height: 1.55; font-size: 13px; margin: 0 0 8px 0; }
  a { color: #4dc8e0; }
</style>
