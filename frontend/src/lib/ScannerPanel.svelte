<script>
  import { scanGoogleIPs, config, saveConfig } from '../stores/state.js'

  let results = []
  let scanning = false
  let scannedAt = 0

  async function onScan() {
    scanning = true
    results = []
    try {
      results = await scanGoogleIPs()
      scannedAt = Date.now()
    } catch (e) {
      alert(String(e))
    }
    scanning = false
  }

  async function useIP(ip) {
    const c = JSON.parse(JSON.stringify($config))
    c.google_ip = ip
    await saveConfig(c)
  }

  function ms(ns) {
    if (!ns) return '—'
    return Math.round(ns / 1_000_000) + ' ms'
  }
</script>

<div class="panel">
  <div class="head">
    <div>
      <h2>Google IP scanner</h2>
      <p class="hint">
        Probes Google frontend IPs to find the fastest one for fronting.
        Run this periodically — the optimal IP changes with your network conditions.
      </p>
    </div>
    <button class="primary" on:click={onScan} disabled={scanning}>
      {scanning ? 'Scanning…' : 'Start scan'}
    </button>
  </div>

  {#if results.length}
    <table>
      <thead>
        <tr><th>IP</th><th>Latency</th><th>Status</th><th></th></tr>
      </thead>
      <tbody>
        {#each results as r}
          <tr class:bad={!r.ok} class:current={$config?.google_ip === r.ip}>
            <td class="mono">{r.ip}</td>
            <td>{r.ok ? ms(r.latency) : '—'}</td>
            <td>{r.ok ? '✓ reachable' : 'timeout'}</td>
            <td>
              {#if r.ok && $config?.google_ip !== r.ip}
                <button on:click={() => useIP(r.ip)}>Use</button>
              {:else if $config?.google_ip === r.ip}
                <span class="muted">in use</span>
              {/if}
            </td>
          </tr>
        {/each}
      </tbody>
    </table>
  {:else if !scanning}
    <p class="empty">No scan yet. Click "Start scan" to find the fastest Google IP.</p>
  {/if}
</div>

<style>
  .panel { background: var(--card); border: 1px solid var(--border); border-radius: 12px; padding: 22px; }
  .head { display: flex; justify-content: space-between; align-items: flex-start; gap: 16px; margin-bottom: 18px; }
  h2 { font-size: 15px; text-transform: uppercase; letter-spacing: 0.08em; color: var(--muted); margin: 0 0 6px 0; }
  .hint { color: var(--muted); font-size: 12px; margin: 0; max-width: 520px; }
  table { width: 100%; border-collapse: collapse; }
  th, td { padding: 8px 10px; text-align: left; font-size: 13px; border-bottom: 1px solid var(--border); }
  th { color: var(--muted); font-weight: 500; font-size: 11px; text-transform: uppercase; letter-spacing: 0.06em; }
  tr.bad td { color: var(--muted); }
  tr.current { background: rgba(58,203,110,0.08); }
  .mono { font-family: 'JetBrains Mono', ui-monospace, monospace; }
  .muted { color: var(--muted); font-size: 12px; }
  .empty { color: var(--muted); font-size: 13px; }
  button.primary { background: #3acb6e; color: #07140c; padding: 8px 16px; font-weight: 600; }
  button.primary:disabled { opacity: 0.4; }
</style>
