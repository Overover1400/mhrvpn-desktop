<script>
  import { onMount, afterUpdate } from 'svelte'
  import { logs, loadInitialLogs } from '../stores/state.js'

  let viewport
  let autoScroll = true
  let filter = ''
  let levelFilter = ''

  onMount(loadInitialLogs)

  afterUpdate(() => {
    if (autoScroll && viewport) viewport.scrollTop = viewport.scrollHeight
  })

  function clear() { logs.set([]) }

  $: visible = $logs.filter(e => {
    if (levelFilter && e.level.trim() !== levelFilter) return false
    if (filter && !e.message.toLowerCase().includes(filter.toLowerCase())) return false
    return true
  })

  function levelColor(l) {
    const t = (l || '').trim()
    return t === 'ERROR' ? '#e15555'
         : t === 'WARN'  ? '#e0b34a'
         : t === 'DEBUG' ? '#7e8794'
         :                  '#4dc8e0'
  }

  function fmtTime(t) {
    try {
      const d = new Date(t)
      return d.toLocaleTimeString([], { hour12: false }) + '.' + String(d.getMilliseconds()).padStart(3, '0')
    } catch { return '' }
  }
</script>

<div class="panel">
  <div class="bar">
    <input type="text" placeholder="Filter messages…" bind:value={filter} />
    <select bind:value={levelFilter}>
      <option value="">All levels</option>
      <option value="DEBUG">Debug</option>
      <option value="INFO">Info</option>
      <option value="WARN">Warn</option>
      <option value="ERROR">Error</option>
    </select>
    <label class="check">
      <input type="checkbox" bind:checked={autoScroll} /> Auto-scroll
    </label>
    <button on:click={clear}>Clear</button>
  </div>

  <div class="viewport" bind:this={viewport}>
    {#each visible as e (e.time + e.message)}
      <div class="line">
        <span class="ts">{fmtTime(e.time)}</span>
        <span class="lvl" style="color:{levelColor(e.level)}">{e.level}</span>
        <span class="msg">{e.message}</span>
      </div>
    {/each}
    {#if !visible.length}
      <div class="empty">No log lines.</div>
    {/if}
  </div>
</div>

<style>
  .panel { background: var(--card); border: 1px solid var(--border); border-radius: 12px; padding: 0; overflow: hidden; }
  .bar { display: flex; align-items: center; gap: 10px; padding: 12px; border-bottom: 1px solid var(--border); }
  .bar input[type=text] { flex: 1; padding: 6px 10px; background: var(--bg); border: 1px solid var(--border); border-radius: 6px; color: var(--text); font-size: 12px; }
  .bar select { padding: 6px 10px; background: var(--bg); border: 1px solid var(--border); border-radius: 6px; color: var(--text); font-size: 12px; }
  .check { display: flex; align-items: center; gap: 6px; font-size: 12px; color: var(--muted); }
  .viewport { height: 360px; overflow-y: auto; padding: 10px 14px; font-family: 'JetBrains Mono', ui-monospace, monospace; font-size: 12px; line-height: 1.45; }
  .line { display: flex; gap: 10px; padding: 1px 0; }
  .ts { color: var(--muted); flex-shrink: 0; }
  .lvl { width: 50px; flex-shrink: 0; font-weight: 600; }
  .msg { color: var(--text); white-space: pre-wrap; word-break: break-word; }
  .empty { color: var(--muted); font-size: 12px; padding: 20px 0; text-align: center; }
</style>
