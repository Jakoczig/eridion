import { visibleInterval } from '../lib/visible-interval'
import { SpatialSettings } from './go-spatial'
import { useEffect, useState } from 'react'
import GoAccounts from './go-accounts'
import LauncherServices, { journalLabel } from './go-launcher-status'
import { AtlasSettings, mapSize } from './go-atlas'
import GoCredits from './go-credits'
import GoPrivacy from './go-privacy'
import GoUpdates, { UpdateNotice } from './go-updates'
import dynamic from 'next/dynamic'
import useGoProjection from './go-projection'
const RemoteDisplays = dynamic(() => import('./remote-displays'), { ssr: false })
const JournalSettings = dynamic(() => import('./go-journal-status'), { ssr: false })
const Providers = dynamic(() => import('./go-provider-settings'), { ssr: false })
const GameControlSettings = dynamic(() => import('./go-game-control-settings'), { ssr: false })
const Diagnostics = dynamic(() => import('./go-diagnostics'), { ssr: false })
const PublicationSession = dynamic(() => import('./go-publication-session'), { ssr: false })
const FirstRun = dynamic(() => import('./go-first-run'), { ssr: false })
// 19 December (maintainer request and approved prototype): Enable Galaxy
// Map and Enable detailed local atlas decide the map data; each terminal
// keeps its own map behaviour (Terminal Settings › Navigation). The former
// launcher rules (Show Map During FSD, Return, Open local dashboard, LAN and
// paired displays) are gone; their stored values stay in the profile and
// reach no display. Turning the map off stops every map download first and
// then offers to delete the downloaded map data, naming what it holds.
export function mapDataSizes (atlas, spatial) {
  const galaxy = atlas?.installed ? atlas.cacheBytes || 0 : 0
  const local = (spatial?.bubbleInstalled ? spatial.bubbleDiskBytes || 0 : 0) + (spatial?.cacheBytes || 0) + (spatial?.offlineBytes || 0) + (spatial?.installed ? spatial.metadataBytes || 0 : 0)
  return { galaxy, local, total: galaxy + local }
}
function GalaxyMapSettings (props) {
  const { config: c, save, sendEvent } = props
  const [notice, setNotice] = useState('')
  const galaxy = c.galaxyMap !== false; const local = c.localAtlas !== false
  // 22 December: "Pause on metered connection" follows the connection the
  // operating system reports. When it reports none, the downloads that wait
  // for it are named here, and only the owner's switch lets them run.
  const [connection, setConnection] = useState(null)
  useEffect(() => {
    let active = true
    const load = () => sendEvent('getGoAtlasStatus').then(async a => { const s = await sendEvent('getGoSpatialStatus').catch(() => null); if (active) setConnection({ cost: a?.connection, waits: !!a?.metered || !!s?.metered }) }).catch(() => {})
    load()
    const stop = visibleInterval(load, 5000)
    return () => { active = false; stop() }
  }, [sendEvent])
  const turnOff = async () => {
    setNotice('')
    await save({ ...c, galaxyMap: false })
    let atlas, spatial
    try { [atlas, spatial] = await Promise.all([sendEvent('getGoAtlasStatus'), sendEvent('getGoSpatialStatus')]) } catch { return }
    const size = mapDataSizes(atlas, spatial)
    if (!size.total) return
    if (!window.confirm(`Galaxy Map turned off.\n\nAlso delete the downloaded map data?\nGalaxy atlas: ${mapSize(size.galaxy)}\nSpatial atlas (Bubble, regional cache, offline atlas): ${mapSize(size.local)}\n\nJournal history, settings and all other data are kept. Cancel keeps the map data on disk.`)) return
    try {
      await sendEvent('clearGoAtlas', { confirm: true })
      await sendEvent('clearGoSpatial', { confirm: true })
      setNotice('Map data deleted. It installs again when you turn the Galaxy Map on.')
      window.dispatchEvent(new Event('eridion-atlas-changed'))
    } catch (e) { setNotice(e.message || 'Some map data could not be deleted; the map stays off.') }
  }
  return (
    <>
      <h3>Galaxy Map</h3>
      <label className='go-setting-row'><input type='checkbox' checked={galaxy} onChange={e => e.target.checked ? save({ ...c, galaxyMap: true }) : turnOff()} /> Enable Galaxy Map</label>
      <label className='go-setting-row' aria-disabled={!galaxy}><input type='checkbox' disabled={!galaxy} checked={galaxy && local} onChange={e => save({ ...c, localAtlas: e.target.checked })} /> Enable detailed local atlas</label>
      {galaxy && connection?.cost === 'unknown' && (connection.waits || c.mapsUnknownCost) && (
        <div className='go-map-connection' data-map-connection='unknown'>
          <p role='status'>{c.mapsUnknownCost ? 'This computer does not report whether the connection is metered. Map downloads run anyway, as you allowed.' : 'Map downloads are waiting: this computer does not report whether the connection is metered.'}</p>
          <label className='go-setting-row'><input type='checkbox' checked={!!c.mapsUnknownCost} onChange={e => save({ ...c, mapsUnknownCost: e.target.checked })} /> Download when the connection type is unknown</label>
        </div>
      )}
      {notice && <p role='status'>{notice}</p>}
      <AtlasSettings {...props} enabled={galaxy} />
      <SpatialSettings {...props} enabled={galaxy && local} />
    </>
  )
}
export function CompanionSettings (props) {
  const [category, setCategory] = useState(props.initial || '')
  const [value, setValue] = useState(null); const [error, setError] = useState('')
  useEffect(() => { props.sendEvent('getGoLauncher').then(setValue).catch(() => setError('Owner settings unavailable')) }, [props.sendEvent])
  const save = async config => { try { setValue(await props.sendEvent('setGoCompanion', config)); setError('') } catch { setError('Settings could not be saved') } }
  const c = value?.config
  return <section className='go-companion-settings'>{['General', 'Journal & Commander', 'External Services', 'Galaxy Map', 'Advanced', 'Privacy', 'Credits'].map(name => <button key={name} aria-expanded={category === name} aria-controls='launcher-settings-content' onClick={() => setCategory(category === name ? '' : name)}>{name}</button>)}<div id='launcher-settings-content'>{category === 'Advanced' && <Diagnostics {...props} />}{category === 'General' && <><h3>General</h3><GoUpdates {...props} />{c && <><label className='go-setting-row'>Launcher close behavior <select value={c.closeMode} onChange={e => save({ ...c, closeMode: e.target.value })}><option value='tray'>Minimize to tray (keep service running)</option><option value='quit'>Quit service and disconnect displays</option></select></label><label className='go-setting-row'><input type='checkbox' checked={!!c.lowLatency} onChange={e => save({ ...c, lowLatency: e.target.checked })} /> Low latency: keep views ready</label><p className='go-setting-help'>Off (recommended): gameplay views are prepared only while a display shows them; journals, routes, samples and FSD tracking always continue. On: a bounded set of views stays prepared even when every display is hidden, for faster switching, at some extra CPU and memory. Never starts extra provider requests or map downloads.</p><p className='go-setting-help'>Each ERIDION terminal decides its own screen changes: the top bar's Auto-switch exploration pages control, with Show Map During FSD in the terminal's Settings.</p></>}{value?.notice && <p role='status'>{value.notice}</p>}{error && <p role='alert'>{error}</p>}<GameControlSettings {...props} /></>}{category === 'Journal & Commander' && <><JournalSettings {...props} settingsOnly /><GoAccounts {...props} launcher={props.launcher === true} /></>}{category === 'External Services' && <Providers {...props} onChange={() => props.onProvidersChange?.()} />}{category === 'Galaxy Map' && c && <GalaxyMapSettings {...props} config={c} save={save} />}{category === 'Privacy' && <GoPrivacy />}{category === 'Credits' && <GoCredits />}</div></section>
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
  const [state, setState] = useState(null); const [panel, setPanel] = useState(''); const [openAt, setOpenAt] = useState(''); const [error, setError] = useState('')
  // The first launch replaces the launcher until the host records a completed
  // setup (new, upgraded or partly reset profiles).
  const [setup, setSetup] = useState(null)
  useEffect(() => {
    if (!props.connected) return
    let active = true; let timer
    const load = () => props.sendEvent('getGoSetup').then(v => { if (active) setSetup(old => old || v) }).catch(e => {
      if (!active) return
      // A host without a private profile has no setup; an interrupted
      // request is asked again, so a first launch is never skipped by it.
      if (/unavailable/i.test(e?.message || '')) setSetup(old => old || { completed: true, unavailable: true })
      else timer = setTimeout(load, 1000)
    })
    load()
    return () => { active = false; clearTimeout(timer) }
  }, [props.sendEvent, props.connected])
  useEffect(() => { let active = true; const update = () => props.sendEvent('getGoLauncher').then(v => { if (active) setState(v) }).catch(() => { if (active) setError('Service status unavailable') }); update(); const stopTimer = visibleInterval(update, 5000); return () => { active = false; stopTimer() } }, [props.sendEvent])
  // The reply is the launcher state, including real native window visibility.
  const action = name => props.sendEvent('desktopAction', { action: name }).then(v => { if (v) setState(v) }).catch(() => setError('Native window action unavailable'))
  // Nothing is shown until the host has said whether this is a first launch.
  if (!setup && props.connected) return null
  if (setup && !setup.completed) return <FirstRun {...props} setup={setup} onDone={setSetup} />
  return <main className='go-launcher scrollable' tabIndex={0} aria-label='Native companion launcher' onClickCapture={pressFeedback}><h1><img className='go-emblem' src='/eridion-logo.svg' alt='' aria-hidden='true' /> ERIDION</h1><h2>Native Companion</h2>{setup?.tested && <p role='status'>Setup saved. {setup.tested.length ? `Checking the services you allowed: ${setup.tested.length}.` : 'No online service is allowed; you can set them up in Settings › External Services.'}</p>}<GoAccounts {...props} cardsOnly onState={setAccounts} /><p className={props.connected && props.ready ? 'text-success' : 'text-danger'} role='status'>{props.connected ? props.ready ? 'SERVICE READY' : 'CONNECTING' : 'DISCONNECTED'}</p>{props.connected && <UpdateNotice {...props} onOpen={() => { setOpenAt('General'); setPanel('settings') }} />}<dl><div><dt>Journal</dt><dd>{journalLabel(journal)}</dd></div><div><dt>{state?.lan ? 'Connected LAN displays' : 'Paired / connected devices'}</dt><dd>{state?.lan ? (state?.connectedDevices ?? 0) : (state?.devices?.length ?? '—') + ' / ' + (state?.connectedDevices ?? '—')}</dd></div><div><dt>Live Services</dt><dd><LauncherServices {...props} /><PublicationSession {...props} /></dd></div></dl><div className='go-launcher-actions'><button aria-expanded={panel === 'settings'} onClick={() => { setOpenAt(''); setPanel(panel === 'settings' ? '' : 'settings') }}>Settings</button>{state && <button aria-expanded={panel === 'pairing'} onClick={() => setPanel(panel === 'pairing' ? '' : 'pairing')}>{state.lan ? 'Remote Display Server' : 'Pairing'}</button>}{state?.native ? <button disabled={!accounts || accounts.choiceRequired} data-active={state.windows?.dashboard ? 'true' : undefined} title={state.windows?.dashboard ? 'The dashboard window is open' : undefined} onClick={() => action('dashboard')}>Open Dashboard</button> : accounts && !accounts.choiceRequired ? <a href='/ship/status'>Open Dashboard (browser preview)</a> : <button disabled>Choose commander to open dashboard</button>}<button onClick={() => action('quit')}>Quit service</button></div>{panel === 'settings' && <CompanionSettings key={openAt} {...props} initial={openAt} launcher />}{panel === 'pairing' && <RemoteDisplays />}{error && <p role='alert'>{error}</p>}</main>
}
