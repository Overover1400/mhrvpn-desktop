<script>
  import { onMount } from 'svelte'
  import { config, saveConfig, getCodeGS, installCert, testRelay, importPythonConfig } from '../stores/state.js'

  export let onDone = () => {}

  let step = 1
  let codeGS = ''
  let copied = false
  let migrationCandidates = []
  let installing = false
  let installResult = null
  let testing = false
  let testResult = null

  let local = null
  $: if ($config && !local) local = JSON.parse(JSON.stringify($config))

  onMount(async () => {
    codeGS = await getCodeGS()
    try {
      // Wails App namespace not directly imported here; use raw runtime if present
      if (window.go?.app?.App?.MigrationCandidates) {
        migrationCandidates = await window.go.app.App.MigrationCandidates() || []
      }
    } catch {}
  })

  async function copyCode() {
    try {
      await navigator.clipboard.writeText(codeGS)
      copied = true
      setTimeout(() => (copied = false), 2000)
    } catch (e) {
      alert('Copy failed: ' + e)
    }
  }

  async function importExisting() {
    try {
      await importPythonConfig()
      step = 4
    } catch (e) {
      alert(String(e))
    }
  }

  async function onInstall() {
    installing = true
    try {
      installResult = await installCert()
    } catch (e) {
      installResult = { os: false, message: String(e) }
    }
    installing = false
  }

  async function onTest() {
    testing = true
    if (local) await saveConfig(local)
    testResult = await testRelay()
    testing = false
  }

  async function finish() {
    if (local) await saveConfig(local)
    onDone()
  }
</script>

<div class="wizard">
  <div class="card">
    <div class="steps">
      {#each [1, 2, 3, 4, 5] as n}
        <div class="step" class:active={step === n} class:done={step > n}>{n}</div>
      {/each}
    </div>

    {#if step === 1}
      <h2>Welcome to MasterHttpRelayVPN</h2>
      <p>
        This setup walks you through getting a working proxy in about 3 minutes.
        You'll need a free Google account.
      </p>

      {#if migrationCandidates.length}
        <div class="info">
          <strong>Existing config detected:</strong>
          <code>{migrationCandidates[0].path}</code>
          <p>You can skip the rest of setup by importing it.</p>
          <button class="primary" on:click={importExisting}>Import existing config</button>
        </div>
      {/if}

      <div class="footer">
        <button class="primary" on:click={() => (step = 2)}>Get started</button>
      </div>

    {:else if step === 2}
      <h2>Step 1 — Deploy Code.gs</h2>
      <ol>
        <li>Open <a href="https://script.google.com/" target="_blank">script.google.com</a> in your browser and create a new project.</li>
        <li>Replace the contents of <code>Code.gs</code> with the script below.</li>
        <li>Click <strong>Deploy → New deployment → Web app</strong>. Set "Execute as: Me", "Who has access: Anyone".</li>
        <li>Copy the <strong>Deployment ID</strong> (the long string after <code>/macros/s/</code> in the URL).</li>
      </ol>

      <div class="code-wrap">
        <button class="copy" on:click={copyCode}>{copied ? 'Copied!' : 'Copy'}</button>
        <pre>{codeGS}</pre>
      </div>

      <div class="footer">
        <button on:click={() => (step = 1)}>Back</button>
        <button class="primary" on:click={() => (step = 3)}>Next</button>
      </div>

    {:else if step === 3 && local}
      <h2>Step 2 — Paste deployment details</h2>
      <div class="row">
        <label>Deployment ID</label>
        <input type="text" bind:value={local.script_id} placeholder="AKfycbx..." />
      </div>
      <div class="row">
        <label>Auth key (must match the AUTH_KEY in your Code.gs)</label>
        <input type="text" bind:value={local.auth_key} />
        <small>Pick something hard to guess. Anyone with this key can use your relay.</small>
      </div>

      <div class="footer">
        <button on:click={() => (step = 2)}>Back</button>
        <button class="primary" on:click={onTest} disabled={testing || !local.script_id || !local.auth_key}>
          {testing ? 'Testing…' : 'Test relay'}
        </button>
        {#if testResult?.ok}
          <span class="ok">✓ Working</span>
          <button class="primary" on:click={() => (step = 4)}>Continue</button>
        {:else if testResult}
          <span class="bad">✗ {testResult.error}</span>
        {/if}
      </div>

    {:else if step === 4}
      <h2>Step 3 — Trust the local CA</h2>
      <p>
        To proxy HTTPS traffic, the app generates a local certificate authority
        and your OS needs to trust it. This runs in your user account only —
        it does not require system admin rights on Windows or macOS.
      </p>
      <button class="primary" on:click={onInstall} disabled={installing}>
        {installing ? 'Installing…' : 'Install certificate'}
      </button>

      {#if installResult}
        <div class="info" class:bad={!installResult.os}>
          {#if installResult.os}
            <strong>✓ OS trust installed.</strong>
            {installResult.firefox ? 'Firefox profiles updated.' : 'No Firefox profiles to update.'}
          {:else}
            <strong>✗ OS install incomplete:</strong> {installResult.message}
          {/if}
        </div>
      {/if}

      <div class="footer">
        <button on:click={() => (step = 3)}>Back</button>
        <button class="primary" on:click={() => (step = 5)} disabled={!installResult?.os}>Continue</button>
      </div>

    {:else if step === 5}
      <h2>You're all set</h2>
      <p>
        Click "Finish" below — you'll land on the main screen where you can
        start the proxy. The app will automatically configure your system
        proxy settings while running, and restore them when you stop or quit.
      </p>
      <p class="hint">
        For best performance, run the IP scanner from the Scanner tab and
        switch to the fastest IP for your network.
      </p>
      <div class="footer">
        <button class="primary" on:click={finish}>Finish</button>
      </div>
    {/if}
  </div>
</div>

<style>
  .wizard { max-width: 720px; margin: 24px auto; }
  .card { background: var(--card); border: 1px solid var(--border); border-radius: 12px; padding: 32px; }
  .steps { display: flex; gap: 8px; margin-bottom: 28px; }
  .step { width: 28px; height: 28px; border-radius: 50%; display: grid; place-items: center; background: var(--bg); color: var(--muted); font-size: 13px; font-weight: 600; border: 1px solid var(--border); }
  .step.active { background: #3acb6e; color: #07140c; border-color: #3acb6e; }
  .step.done { background: rgba(58,203,110,0.15); color: #3acb6e; border-color: rgba(58,203,110,0.4); }
  h2 { margin: 0 0 12px 0; font-size: 22px; }
  p, ol li { color: var(--text); line-height: 1.55; font-size: 14px; }
  ol { padding-left: 20px; }
  ol li { margin-bottom: 8px; }
  code { font-family: 'JetBrains Mono', ui-monospace, monospace; background: var(--bg); padding: 2px 6px; border-radius: 4px; font-size: 12px; }
  .info { margin-top: 16px; padding: 12px 14px; background: rgba(58,203,110,0.08); border: 1px solid rgba(58,203,110,0.3); border-radius: 8px; font-size: 13px; }
  .info.bad { background: rgba(225,85,85,0.08); border-color: rgba(225,85,85,0.3); }
  .info code { display: block; margin: 6px 0; }
  .row { margin-bottom: 14px; }
  label { display: block; font-size: 12px; color: var(--muted); margin-bottom: 4px; }
  input[type=text] { width: 100%; padding: 10px 12px; background: var(--bg); border: 1px solid var(--border); border-radius: 6px; color: var(--text); font-family: 'JetBrains Mono', ui-monospace, monospace; font-size: 13px; }
  small { display: block; margin-top: 4px; color: var(--muted); font-size: 11px; }
  .code-wrap { position: relative; margin: 14px 0; }
  .code-wrap pre { background: var(--bg); border: 1px solid var(--border); border-radius: 8px; padding: 14px; max-height: 280px; overflow: auto; font-size: 11px; color: #c8d3df; font-family: 'JetBrains Mono', ui-monospace, monospace; }
  .copy { position: absolute; top: 8px; right: 8px; padding: 4px 10px; font-size: 11px; }
  .footer { display: flex; align-items: center; gap: 12px; margin-top: 24px; }
  .primary { background: #3acb6e; color: #07140c; padding: 8px 18px; font-weight: 600; }
  .primary:disabled { opacity: 0.4; }
  .ok { color: #3acb6e; font-size: 13px; }
  .bad { color: #e15555; font-size: 13px; }
  .hint { color: var(--muted); font-size: 13px; }
</style>
