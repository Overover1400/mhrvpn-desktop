<script>
  import { config, saveConfig } from '../stores/state.js'

  let dirty = false
  let saving = false
  let savedAt = 0

  let local = null
  $: if ($config && !local) local = JSON.parse(JSON.stringify($config))

  function markDirty() { dirty = true }

  // Multi-line string <-> array helpers
  let scriptIDsText = ''
  let blockHostsText = ''
  let bypassHostsText = ''
  let directGoogleExcludeText = ''

  $: if (local) {
    if (scriptIDsText === '') scriptIDsText = (local.script_ids || []).join('\n')
    if (blockHostsText === '') blockHostsText = (local.block_hosts || []).join('\n')
    if (bypassHostsText === '') bypassHostsText = (local.bypass_hosts || []).join('\n')
    if (directGoogleExcludeText === '') directGoogleExcludeText = (local.direct_google_exclude || []).join('\n')
  }

  function linesToArray(s) {
    return s.split('\n').map(x => x.trim()).filter(Boolean)
  }

  async function onSave() {
    if (!local) return
    saving = true
    local.script_ids = linesToArray(scriptIDsText)
    local.block_hosts = linesToArray(blockHostsText)
    local.bypass_hosts = linesToArray(bypassHostsText)
    local.direct_google_exclude = linesToArray(directGoogleExcludeText)
    try {
      await saveConfig(local)
      dirty = false
      savedAt = Date.now()
    } catch (e) {
      alert(String(e))
    }
    saving = false
  }

  function onRevert() {
    local = JSON.parse(JSON.stringify($config))
    scriptIDsText = (local.script_ids || []).join('\n')
    blockHostsText = (local.block_hosts || []).join('\n')
    bypassHostsText = (local.bypass_hosts || []).join('\n')
    directGoogleExcludeText = (local.direct_google_exclude || []).join('\n')
    dirty = false
  }
</script>

{#if local}
  <div class="panel">
    <h2>Configuration</h2>

    <section>
      <h3>Apps Script relay</h3>
      <div class="row">
        <label>Primary Script ID</label>
        <input type="text" bind:value={local.script_id} on:input={markDirty} placeholder="AKfycbx..." />
      </div>
      <div class="row">
        <label>Additional Script IDs (one per line)</label>
        <textarea rows="3" bind:value={scriptIDsText} on:input={markDirty}></textarea>
        <small>Multiple deployments are load-balanced round-robin to multiply your daily quota.</small>
      </div>
      <div class="row">
        <label>Auth key</label>
        <input type="text" bind:value={local.auth_key} on:input={markDirty} placeholder="shared secret with Code.gs" />
      </div>
    </section>

    <section>
      <h3>Domain fronting</h3>
      <div class="row two">
        <div>
          <label>Google IP</label>
          <input type="text" bind:value={local.google_ip} on:input={markDirty} placeholder="216.239.38.120" />
        </div>
        <div>
          <label>Front domain (SNI)</label>
          <input type="text" bind:value={local.front_domain} on:input={markDirty} placeholder="www.google.com" />
        </div>
      </div>
    </section>

    <section>
      <h3>Listeners</h3>
      <div class="row two">
        <div>
          <label>HTTP listen host</label>
          <input type="text" bind:value={local.listen_host} on:input={markDirty} />
        </div>
        <div>
          <label>HTTP port</label>
          <input type="number" bind:value={local.listen_port} on:input={markDirty} />
        </div>
      </div>
      <div class="row two">
        <div>
          <label class="check"><input type="checkbox" bind:checked={local.socks5_enabled} on:change={markDirty} /> Enable SOCKS5</label>
        </div>
        <div>
          <label>SOCKS5 port</label>
          <input type="number" bind:value={local.socks5_port} on:input={markDirty} disabled={!local.socks5_enabled} />
        </div>
      </div>
      <div class="row">
        <label class="check"><input type="checkbox" bind:checked={local.lan_sharing} on:change={markDirty} /> Allow LAN sharing (binds to 0.0.0.0)</label>
      </div>
    </section>

    <section>
      <h3>Routing</h3>
      <div class="row">
        <label>Block hosts (one per line, leading dot for suffix match)</label>
        <textarea rows="3" bind:value={blockHostsText} on:input={markDirty}></textarea>
      </div>
      <div class="row">
        <label>Bypass hosts (direct, no relay)</label>
        <textarea rows="3" bind:value={bypassHostsText} on:input={markDirty}></textarea>
      </div>
      <div class="row">
        <label>Force-relay these Google hosts (instead of SNI rewrite)</label>
        <textarea rows="3" bind:value={directGoogleExcludeText} on:input={markDirty}></textarea>
      </div>
      <div class="row">
        <label class="check"><input type="checkbox" bind:checked={local.youtube_via_relay} on:change={markDirty} /> Send YouTube through relay (uses quota; needed for restricted videos)</label>
      </div>
    </section>

    <section>
      <h3>Desktop</h3>
      <div class="row">
        <label class="check"><input type="checkbox" bind:checked={local.auto_start} on:change={markDirty} /> Start proxy when app launches</label>
      </div>
      <div class="row">
        <label class="check"><input type="checkbox" bind:checked={local.start_minimized} on:change={markDirty} /> Start minimized to tray</label>
      </div>
      <div class="row">
        <label class="check"><input type="checkbox" bind:checked={local.auto_set_sys_proxy} on:change={markDirty} /> Auto-configure system proxy when running</label>
      </div>
      <div class="row">
        <label>Log level</label>
        <select bind:value={local.log_level} on:change={markDirty}>
          <option value="DEBUG">DEBUG</option>
          <option value="INFO">INFO</option>
          <option value="WARNING">WARNING</option>
          <option value="ERROR">ERROR</option>
        </select>
      </div>
    </section>

    <div class="footer">
      <button on:click={onSave} disabled={!dirty || saving} class="primary">
        {saving ? 'Saving…' : (dirty ? 'Save changes' : 'Saved')}
      </button>
      <button on:click={onRevert} disabled={!dirty}>Revert</button>
      {#if savedAt && !dirty}<span class="muted">Saved · changes apply on next start</span>{/if}
    </div>
  </div>
{/if}

<style>
  .panel { background: var(--card); border: 1px solid var(--border); border-radius: 12px; padding: 22px; }
  h2 { font-size: 15px; text-transform: uppercase; letter-spacing: 0.08em; color: var(--muted); margin: 0 0 18px 0; }
  section { margin-bottom: 24px; padding-bottom: 18px; border-bottom: 1px solid var(--border); }
  section:last-of-type { border-bottom: none; }
  h3 { font-size: 14px; margin: 0 0 12px 0; color: var(--text); }
  .row { margin-bottom: 12px; }
  .row.two { display: grid; grid-template-columns: 1fr 1fr; gap: 12px; }
  label { display: block; font-size: 12px; color: var(--muted); margin-bottom: 4px; }
  label.check { display: flex; align-items: center; gap: 8px; color: var(--text); cursor: pointer; }
  input[type=text], input[type=number], textarea, select {
    width: 100%; padding: 8px 10px; background: var(--bg); border: 1px solid var(--border);
    border-radius: 6px; color: var(--text); font-family: inherit; font-size: 13px;
  }
  textarea { font-family: 'JetBrains Mono', ui-monospace, monospace; font-size: 12px; }
  small { display: block; margin-top: 4px; color: var(--muted); font-size: 11px; }
  .footer { display: flex; align-items: center; gap: 12px; margin-top: 18px; }
  button.primary { background: #3acb6e; color: #07140c; padding: 8px 16px; font-weight: 600; }
  button.primary:disabled { opacity: 0.4; }
  .muted { color: var(--muted); font-size: 12px; }
</style>
