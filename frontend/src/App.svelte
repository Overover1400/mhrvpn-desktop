<script>
  import { onMount } from 'svelte'
  import { config, refreshConfig, refreshStatus, loadInitialLogs } from './stores/state.js'
  import StatusPanel from './lib/StatusPanel.svelte'
  import ConfigPanel from './lib/ConfigPanel.svelte'
  import ScannerPanel from './lib/ScannerPanel.svelte'
  import LogPanel from './lib/LogPanel.svelte'
  import SetupWizard from './lib/SetupWizard.svelte'
  import About from './lib/About.svelte'

  let route = 'status'
  let needsSetup = false

  onMount(async () => {
    await refreshConfig()
    await refreshStatus()
    await loadInitialLogs()

    // Show wizard if relay isn't configured yet.
    needsSetup = !$config?.script_id || $config?.auth_key === 'your-secret-password-here'
    if (needsSetup) route = 'setup'
  })

  function done() { needsSetup = false; route = 'status' }
</script>

<div class="app">
  <aside class="sidebar">
    <div class="brand">
      <div class="logo"></div>
      <div class="brand-text">
        <div class="brand-title">Master</div>
        <div class="brand-sub">HttpRelayVPN</div>
      </div>
    </div>

    <nav>
      <button class:active={route === 'status'}  on:click={() => (route = 'status')}>Status</button>
      <button class:active={route === 'config'}  on:click={() => (route = 'config')}>Configuration</button>
      <button class:active={route === 'scanner'} on:click={() => (route = 'scanner')}>IP scanner</button>
      <button class:active={route === 'logs'}    on:click={() => (route = 'logs')}>Logs</button>
      <button class:active={route === 'setup'}   on:click={() => (route = 'setup')}>Setup wizard</button>
      <button class:active={route === 'about'}   on:click={() => (route = 'about')}>About</button>
    </nav>
  </aside>

  <main>
    {#if route === 'setup'}
      <SetupWizard onDone={done} />
    {:else if route === 'status'}
      <StatusPanel />
      <div style="margin-top:18px"></div>
      <LogPanel />
    {:else if route === 'config'}
      <ConfigPanel />
    {:else if route === 'scanner'}
      <ScannerPanel />
    {:else if route === 'logs'}
      <LogPanel />
    {:else if route === 'about'}
      <About />
    {/if}
  </main>
</div>

<style>
  :global(:root) {
    --bg:     #131419;
    --bg2:    #1a1c23;
    --card:   #1d1f27;
    --border: #2a2d36;
    --text:   #e2e6ec;
    --muted:  #8a93a3;
  }
  :global(*) { box-sizing: border-box; }
  :global(body) {
    margin: 0;
    background: var(--bg);
    color: var(--text);
    font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, 'Helvetica Neue', Arial, sans-serif;
    font-size: 14px;
    -webkit-font-smoothing: antialiased;
    overflow: hidden;
  }
  :global(button) {
    background: var(--bg2);
    color: var(--text);
    border: 1px solid var(--border);
    border-radius: 6px;
    padding: 6px 12px;
    font-size: 13px;
    cursor: pointer;
    font-family: inherit;
  }
  :global(button:hover) { background: var(--border); }

  .app { display: grid; grid-template-columns: 220px 1fr; height: 100vh; }
  .sidebar {
    background: var(--bg2);
    border-right: 1px solid var(--border);
    padding: 22px 14px;
    display: flex;
    flex-direction: column;
    gap: 24px;
  }
  .brand { display: flex; gap: 10px; align-items: center; padding: 0 6px; }
  .logo { width: 32px; height: 32px; border-radius: 8px; background: linear-gradient(135deg, #3acb6e, #19a14f); }
  .brand-title { font-weight: 600; font-size: 14px; line-height: 1; }
  .brand-sub { font-size: 11px; color: var(--muted); margin-top: 2px; }

  nav { display: flex; flex-direction: column; gap: 2px; }
  nav button {
    text-align: left;
    background: transparent;
    border: none;
    border-radius: 6px;
    padding: 8px 12px;
    color: var(--muted);
    font-size: 13px;
  }
  nav button:hover { background: var(--bg); color: var(--text); }
  nav button.active { background: rgba(58,203,110,0.1); color: #3acb6e; }

  main { padding: 22px; overflow-y: auto; }
</style>
