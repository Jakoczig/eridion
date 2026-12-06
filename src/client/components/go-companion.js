import { visibleInterval } from '../lib/visible-interval'
import { SpatialSettings } from './go-spatial'
import { useEffect, useState } from 'react'
import GoAccounts from './go-accounts'
import LauncherServices, { journalLabel } from './go-launcher-status'
import { AtlasSettings } from './go-atlas'
import GoCredits from './go-credits'
import dynamic from 'next/dynamic'
import useGoProjection from './go-projection'
const RemoteDisplays = dynamic(() => import('./remote-displays'), { ssr: false })
const JournalSettings = dynamic(() => import('./go-journal-status'), { ssr: false })
const Providers = dynamic(() => import('./go-provider-settings'), { ssr: false })
const ProviderDiagnostics = dynamic(() => import('./go-provider-settings').then(m => m.ProviderDiagnostics), { ssr: false })
const AstronomyCacheSettings = dynamic(() => import('./go-astronomy-cache'), { ssr: false })
const DataHistory = dynamic(() => import('./go-data-history'), { ssr: false })
const GameControlSettings = dynamic(() => import('./go-game-control-settings'), { ssr: false })
const BuiltinModules = dynamic(() => import('./go-field-operations').then(m => m.BuiltinModules), { ssr: false })
const Diagnostics = dynamic(() => import('./go-diagnostics'), { ssr: false })
export function CompanionSettings (props) {
  const [category, setCategory] = useState('')
  const [value, setValue] = useState(null); const [error, setError] = useState('')
  useEffect(() => { props.sendEvent('getGoLauncher').then(setValue).catch(() => setError('Owner settings unavailable')) }, [props.sendEvent])
  const save = async config => { try { setValue(await props.sendEvent('setGoCompanion', config)); setError('') } catch { setError('Settings could not be saved') } }
  const c = value?.config
  return <section className='go-companion-settings'>{['General', 'Journal & Commander', 'External Services', 'Galaxy Map', 'Advanced', 'Credits'].map(name => <button key={name} aria-expanded={category === name} aria-controls='launcher-settings-content' onClick={() => setCategory(category === name ? '' : name)}>{name}</button>)}<div id='launcher-settings-content'>{category === 'Advanced' && <><Diagnostics {...props} /><details className='go-maintenance'><summary>Maintenance tools</summary><DataHistory {...props} /><AstronomyCacheSettings {...props} /><BuiltinModules {...props} /><details className='go-data-providers'><summary>Detailed provider controls</summary><ProviderDiagnostics {...props} /></details><details><summary>Key Controls</summary><GameControlSettings {...props} /></details></details></>}{category === 'General' && <><h3>General</h3>{c && <><label className='go-setting-row'>Launcher close behavior <select value={c.closeMode} onChange={e => save({ ...c, closeMode: e.target.value })}><option value='tray'>Minimize to tray (keep service running)</option><option value='quit'>Quit service and disconnect displays</option></select></label><label className='go-setting-row'><input type='checkbox' checked={!!c.lowLatency} onChange={e => save({ ...c, lowLatency: e.target.checked })} /> Low latency: keep views ready</label><p className='go-setting-help'>Off (recommended): gameplay views are prepared only while a display shows them; journals, routes, samples and FSD tracking always continue. On: a bounded set of views stays prepared even when every display is hidden, for faster switching, at some extra CPU and memory. Never starts extra provider requests or map downloads.</p><p className='go-setting-help'>Each ERIDION terminal decides its own screen changes: the header's Auto-switch exploration pages control is the master switch, and the terminal's Galaxy Map page offers Show map during FSD. Launcher settings never switch a terminal's screens.</p></>}{value?.notice && <p role='status'>{value.notice}</p>}{error && <p role='alert'>{error}</p>}</>}{category === 'Journal & Commander' && <><JournalSettings {...props} settingsOnly /><GoAccounts {...props} launcher={props.launcher === true} /></>}{category === 'External Services' && <Providers {...props} onChange={() => props.onProvidersChange?.()} />}{category === 'Galaxy Map' && <><h3>Galaxy Map</h3>{c && [['galaxyMap', 'Enable Galaxy Map'], ['localAtlas', 'Enable Local Atlas'], ['mapDuringFSD', 'Show Map During FSD']].map(([key, label]) => <label key={key} className='go-setting-row'><input type='checkbox' checked={key === 'mapDuringFSD' ? !!c[key] : c[key] !== false} onChange={e => save({ ...c, [key]: e.target.checked })} /> {label}</label>)}<p className='go-setting-help'>Enable Galaxy Map and Enable Local Atlas choose which map renderers the host offers. Show Map During FSD and its display choices apply to the experimental terminal only; each ERIDION terminal sets this on its own Galaxy Map page.</p>{c?.mapDuringFSD && <div className='go-setting-group' role='group' aria-label='Show Map During FSD options'>{[['restore', 'Return to the previous screen after arrival or cancel'], ['owner', 'Open local dashboard'], ['allViewers', value?.lan ? 'LAN displays' : 'All paired displays']].map(([key, label]) => <label key={key} className='go-setting-row'><input type='checkbox' checked={!!c[key]} onChange={e => save({ ...c, [key]: e.target.checked })} /> {label}</label>)}{!value?.lan && value?.devices?.map(d => <label key={d.id} className='go-setting-row'><input type='checkbox' checked={c.devices?.includes(d.id) || false} onChange={e => save({ ...c, devices: e.target.checked ? [...(c.devices || []), d.id] : c.devices.filter(id => id !== d.id) })} /> {d.name}</label>)}{!c.owner && !c.allViewers && !c.devices?.length && <p className='go-setting-help'>Choose at least one display.</p>}</div>}<details><summary>Advanced map management</summary><AtlasSettings {...props} /><SpatialSettings {...props} /></details></>}{category === 'Credits' && <GoCredits />}</div></section>
}
// Launcher control states (G4H follow-up). A pressed button or panel summary
// is highlighted for about 500 ms; a persistent highlight comes only from an
// open panel (aria-expanded), an open <details> or an open native window
// (data-active), never from pointer hover or keyboard focus. See
// go-navigation-launcher.css.
const pressFeedback = event => {
  const control = event.target.closest?.('button, summary')
  if (!control || control.disabled) return
  control.classList.add('go-pressed')
  clearTimeout(control.goPressTimer)
  control.goPressTimer = setTimeout(() => control.classList.remove('go-pressed'), 500)
}

export default function GoCompanion (props) {
  useEffect(() => { if (typeof document !== 'undefined') document.title = 'ERIDION · ERID' }, [])
  const { value: journal } = useGoProjection(props, 'getJournalSummary', 'journalSummaryChanged')
  const [accounts, setAccounts] = useState(null)
  const [state, setState] = useState(null); const [panel, setPanel] = useState(''); const [error, setError] = useState('')
  useEffect(() => { let active = true; const update = () => props.sendEvent('getGoLauncher').then(v => { if (active) setState(v) }).catch(() => { if (active) setError('Service status unavailable') }); update(); const stopTimer = visibleInterval(update, 5000); return () => { active = false; stopTimer() } }, [props.sendEvent])
  // The reply is the launcher state, including real native window visibility.
  const action = name => props.sendEvent('desktopAction', { action: name }).then(v => { if (v) setState(v) }).catch(() => setError('Native window action unavailable'))
  return <main className='go-launcher scrollable' tabIndex={0} aria-label='Native companion launcher' onClickCapture={pressFeedback}><h1><i className='icon daedalus-terminal-logo' /> ERIDION</h1><h2>Native Companion · experimental</h2><GoAccounts {...props} cardsOnly onState={setAccounts} /><p className={props.connected && props.ready ? 'text-success' : 'text-danger'} role='status'>{props.connected ? props.ready ? 'SERVICE READY' : 'CONNECTING' : 'DISCONNECTED'}</p><dl><div><dt>Journal</dt><dd>{journalLabel(journal)}</dd></div><div><dt>{state?.lan ? 'Connected LAN displays' : 'Paired / connected devices'}</dt><dd>{state?.lan ? (state?.connectedDevices ?? 0) : (state?.devices?.length ?? '—') + ' / ' + (state?.connectedDevices ?? '—')}</dd></div><div><dt>Live Services</dt><dd><LauncherServices {...props} /></dd></div></dl><div className='go-launcher-actions'><button aria-expanded={panel === 'settings'} onClick={() => setPanel(panel === 'settings' ? '' : 'settings')}>Settings</button>{state && <button aria-expanded={panel === 'pairing'} onClick={() => setPanel(panel === 'pairing' ? '' : 'pairing')}>{state.lan ? 'Remote Display Server' : 'Pairing'}</button>}{state?.native ? <button disabled={!accounts || accounts.choiceRequired} data-active={state.windows?.dashboard ? 'true' : undefined} title={state.windows?.dashboard ? 'The dashboard window is open' : undefined} onClick={() => action('dashboard')}>Open Dashboard</button> : accounts && !accounts.choiceRequired ? <a href='/ship/status'>Open Dashboard (browser preview)</a> : <button disabled>Choose commander to open dashboard</button>}<button onClick={() => action('quit')}>Quit service</button></div>{panel === 'settings' && <CompanionSettings {...props} launcher />}{panel === 'pairing' && <RemoteDisplays />}{error && <p role='alert'>{error}</p>}</main>
}
