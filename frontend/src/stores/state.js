import { writable, derived } from 'svelte/store'

// Wails injects two globals at runtime:
//   window.go       — bound Go method namespaces
//   window.runtime  — event bus (EventsOn / EventsEmit)
//
// During `vite dev` outside Wails, these are undefined; we shim them so
// the UI can still render with empty data instead of crashing.
const wailsReady = typeof window !== 'undefined' && !!window.go && !!window.runtime

export const status = writable({
  state: 'stopped',
  httpAddr: '',
  socksAddr: '',
  startedAt: 0,
  osCertTrusted: false,
  firefoxCertInstalled: false,
  error: '',
})

export const config = writable(null)
export const logs = writable([])
export const connected = writable(wailsReady)

const App = window.go?.app?.App

export async function refreshStatus() {
  if (!App) return
  status.set(await App.GetStatus())
}

export async function refreshConfig() {
  if (!App) return
  config.set(await App.GetConfig())
}

export async function loadInitialLogs() {
  if (!App) return
  const snapshot = await App.LogsSnapshot()
  logs.set(snapshot || [])
}

export async function startProxy() {
  if (!App) throw new Error('Wails not ready')
  await App.StartProxy()
}

export async function stopProxy() {
  if (!App) throw new Error('Wails not ready')
  await App.StopProxy()
}

export async function saveConfig(c) {
  if (!App) return
  await App.SaveConfig(c)
  await refreshConfig()
}

export async function testRelay() {
  if (!App) return null
  try {
    await App.TestRelay()
    return { ok: true }
  } catch (e) {
    return { ok: false, error: String(e) }
  }
}

export async function scanGoogleIPs() {
  if (!App) return []
  return await App.ScanGoogleIPs()
}

export async function installCert() {
  if (!App) return null
  return await App.InstallCert()
}

export async function importPythonConfig() {
  if (!App) return
  await App.ImportPythonConfig()
  await refreshConfig()
}

export async function getCodeGS() {
  if (!App) return ''
  return await App.GetCodeGS()
}

export async function getCAPath() {
  if (!App) return ''
  return await App.GetCAPath()
}

export async function getVersion() {
  if (!App) return ''
  return await App.GetVersion()
}

// Convenience: derived store that summarizes state for the header badge.
export const stateLabel = derived(status, ($s) => {
  switch ($s.state) {
    case 'running':  return { color: '#3acb6e', text: 'Running' }
    case 'starting': return { color: '#e0b34a', text: 'Starting…' }
    case 'stopping': return { color: '#e0b34a', text: 'Stopping…' }
    case 'error':    return { color: '#e15555', text: 'Error' }
    default:          return { color: '#7e8794', text: 'Stopped' }
  }
})

// Wire up Wails events.
if (wailsReady) {
  window.runtime.EventsOn('status', (s) => status.set(s))
  window.runtime.EventsOn('config-changed', (c) => config.set(c))
  window.runtime.EventsOn('log', (entry) => {
    logs.update((l) => {
      const next = l.length >= 1500 ? l.slice(-1499) : l
      return [...next, entry]
    })
  })
}
