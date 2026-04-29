<script>
  import { onMount } from 'svelte'
  import { status, stateLabel, startProxy, stopProxy, testRelay } from '../stores/state.js'

  let busy = false
  let testResult = null

  async function onToggle() {
    busy = true
    try {
      if ($status.state === 'running') {
        await stopProxy()
      } else if ($status.state === 'stopped' || $status.state === 'error') {
        await startProxy()
      }
    } catch (e) {
      console.error(e)
      alert(String(e))
    }
    busy = false
  }

  async function onTest() {
    testResult = { state: 'running' }
    const r = await testRelay()
    testResult = r
  }

  function uptime(startedAt) {
    if (!startedAt) return '—'
    const s = Math.max(0, Math.floor(Date.now()/1000) - startedAt)
    const h = Math.floor(s / 3600), m = Math.floor((s % 3600) / 60), sec = s % 60
    if (h) return `${h}h ${m}m ${sec}s`
    if (m) return `${m}m ${sec}s`
    return `${sec}s`
  }

  let now = Date.now()
  onMount(() => {
    const t = setInterval(() => (now = Date.now()), 1000)
    return () => clearInterval(t)
  })
  // re-derive uptime when `now` changes
  $: _tick = now
</script>

<div class="panel">
  <div class="header">
    <div>
      <div class="title">Connection</div>
      <div class="state-row">
        <span class="dot" style="background:{$stateLabel.color}"></span>
        <span class="state-text">{$stateLabel.text}</span>
      </div>
    </div>
    <button
      class="primary"
      class:stop={$status.state === 'running'}
      on:click={onToggle}
      disabled={busy || $status.state === 'starting' || $status.state === 'stopping'}
    >
      {$status.state === 'running' ? 'Stop' : 'Start'}
    </button>
  </div>

  {#if $status.error}
    <div class="error-box">{$status.error}</div>
  {/if}

  <div class="grid">
    <div class="cell">
      <div class="cell-label">HTTP proxy</div>
      <div class="cell-value">{$status.httpAddr || '—'}</div>
    </div>
    <div class="cell">
      <div class="cell-label">SOCKS5 proxy</div>
      <div class="cell-value">{$status.socksAddr || '—'}</div>
    </div>
    <div class="cell">
      <div class="cell-label">Uptime</div>
      <div class="cell-value">{uptime($status.startedAt)}</div>
    </div>
    <div class="cell">
      <div class="cell-label">CA trust</div>
      <div class="cell-value">
        {$status.osCertTrusted ? '✓ OS trusts CA' : '✗ CA not trusted'}
        {#if $status.firefoxCertInstalled}<span class="badge">Firefox ✓</span>{/if}
      </div>
    </div>
  </div>

  <div class="actions">
    <button on:click={onTest} disabled={testResult?.state === 'running'}>
      Test relay
    </button>
    {#if testResult}
      {#if testResult.state === 'running'}
        <span class="muted">Testing…</span>
      {:else if testResult.ok}
        <span class="ok">✓ Relay reachable</span>
      {:else}
        <span class="bad">✗ {testResult.error}</span>
      {/if}
    {/if}
  </div>
</div>

<style>
  .panel { background: var(--card); border: 1px solid var(--border); border-radius: 12px; padding: 22px; }
  .header { display: flex; justify-content: space-between; align-items: flex-start; }
  .title { font-size: 13px; text-transform: uppercase; letter-spacing: 0.08em; color: var(--muted); margin-bottom: 6px; }
  .state-row { display: flex; align-items: center; gap: 10px; }
  .dot { width: 12px; height: 12px; border-radius: 50%; box-shadow: 0 0 12px currentColor; }
  .state-text { font-size: 22px; font-weight: 600; }
  .error-box { margin-top: 14px; padding: 10px 12px; background: rgba(225,85,85,0.08); border: 1px solid rgba(225,85,85,0.3); border-radius: 8px; color: #ff8888; font-size: 13px; }
  .grid { margin-top: 22px; display: grid; grid-template-columns: 1fr 1fr; gap: 14px; }
  .cell { background: var(--bg); border: 1px solid var(--border); border-radius: 8px; padding: 12px 14px; }
  .cell-label { font-size: 11px; text-transform: uppercase; letter-spacing: 0.06em; color: var(--muted); margin-bottom: 4px; }
  .cell-value { font-family: 'JetBrains Mono', ui-monospace, monospace; font-size: 13px; }
  .badge { margin-left: 6px; font-size: 11px; padding: 2px 6px; background: var(--bg2); border-radius: 4px; color: var(--muted); }
  .actions { margin-top: 18px; display: flex; align-items: center; gap: 12px; }
  .ok { color: #3acb6e; font-size: 13px; }
  .bad { color: #e15555; font-size: 13px; }
  .muted { color: var(--muted); font-size: 13px; }
  button.primary { padding: 10px 22px; font-size: 14px; font-weight: 600; background: #3acb6e; color: #07140c; }
  button.primary.stop { background: #e15555; color: white; }
  button.primary:disabled { opacity: 0.5; cursor: not-allowed; }
</style>
