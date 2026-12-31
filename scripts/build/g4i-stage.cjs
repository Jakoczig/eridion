const fs = require('node:fs/promises')
const path = require('node:path')
const { radarStyle } = require('./g4g-bio-surface.cjs')
const { stageTerminal } = require('./g4i-terminal-stage.cjs')

// G4I physical-test corrections to the canonical staged frontend.

// Compact Biologicals cards: a small thumbnail, the name and terrain on
// readable lines, and value and status kept on one line each. The DAEDALUS
// colours, borders and section headings are unchanged.
const bioCardStyle = `
/* G4I: compact Biologicals cards with readable lines */
.bio-list__entry:not(.bio-list__entry--active):not(.bio-list__entry--hidden) { padding: .45rem .75rem; gap: .75rem; }
.bio-list__thumb { width: 6.4rem; height: 6.4rem; }
.bio-list__row-info { flex: 1 1 auto; min-width: 0; line-height: 1.3; }
.bio-list__row-info .bio-list__species-name { display: block; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.bio-list__row-terrain { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.bio-list__row-value { flex: 0 0 auto; white-space: nowrap; text-align: right; }
.bio-list__row-status { flex: 0 0 7rem; white-space: normal; line-height: 1.2; text-align: right; }
`

async function stageBioCards (original) {
  const css = path.join(original, 'src/client/css/panels/exploration-panel.css')
  const source = (await fs.readFile(css, 'utf8')).replaceAll('\r\n', '\n')
  if (!source.includes('.bio-list__thumb {') || !source.includes('.bio-list__row-value')) throw Error('Pinned Biologicals card styles changed')
  await fs.writeFile(css, source + bioCardStyle + radarStyle)
}

// The terminal Settings dialog offers Theme and Navigation (G4I). In the canonical Go
// host the Sounds, Exploration and Integrations panels have no backend
// (getPreferences answers an empty object and setPreferences is not
// served); provider settings live in the launcher. Theme preferences stay
// in this display's local storage, as before. No setting reaches a LAN
// display through this dialog.
const settingsPatches = [
  ['src/client/lib/navigation-items.js', `    {
      name: 'Theme',
      icon: 'color-picker'
    },
    {
      name: 'Sounds',
      icon: 'sound'
    },
    {
      name: 'Exploration',
      icon: 'scan'
    },
    {
      name: 'Integrations',
      icon: 'route'
    }
  ]`, `    {
      name: 'Theme',
      icon: 'color-picker'
    },
    {
      name: 'Navigation',
      icon: 'route'
    }
  ]`],
  ['src/client/components/settings.js', `        {activeSettingsPanel === 'Sounds' && <SoundSettings visible={visible} />}
        {activeSettingsPanel === 'Exploration' && <ExplorationSettings visible={visible} />}
        {activeSettingsPanel === 'Integrations' && <IntegrationsSettings visible={visible} />}
`, `        {activeSettingsPanel === 'Navigation' && <NavigationSettings />}
`],
  ['src/client/components/settings.js', "import { sendEvent, eventListener } from 'lib/socket'", "import { sendEvent, eventListener, socketOptions, setSocketOption } from 'lib/socket'\nimport { useGalaxyAvailable } from 'lib/g4j-galaxy'"],
  ['src/client/components/settings.js', 'function ThemeSettings () {', `// G4I final refinement: this display's FSD map preferences, subordinate to
// the header's Auto-switch exploration pages control and stored with it.
function NavigationSettings () {
  const read = () => ({ auto: socketOptions.explorationAutoSwitch === true, map: socketOptions.galaxyMapDuringFSD === true, restore: socketOptions.galaxyMapRestore !== false })
  const [prefs, setPrefs] = useState(read)
  // 19 December: greyed out (and kept) while the Galaxy Map is turned off.
  const galaxy = useGalaxyAvailable()
  useEffect(() => eventListener('socketOptionChanged', () => setPrefs(read())), [])
  const set = (key, value) => { setSocketOption(key, value); setPrefs(read()) }
  return (
    <div className='modal-dialog__panel modal-dialog__panel--with-navigation scrollable' data-g4i-navigation-settings data-galaxy-available={galaxy}>
      <h3 className='text-primary'>Navigation</h3>
      <label style={{ display: 'flex', alignItems: 'center', gap: '.5rem', cursor: 'pointer', opacity: galaxy ? 1 : 0.5 }} title={galaxy ? 'Needs Auto-switch exploration pages in the top bar' : 'The Galaxy Map is turned off in the ERIDION launcher'}>
        <input type='checkbox' checked={prefs.map} disabled={!galaxy || !prefs.auto} onChange={e => set('galaxyMapDuringFSD', e.target.checked)} />
        Show Map During FSD
      </label>
      <label style={{ display: 'flex', alignItems: 'center', gap: '.5rem', cursor: 'pointer', opacity: galaxy ? 1 : 0.5 }} title={galaxy ? 'Return to Route on arrival; otherwise stay on the map until the next exploration change' : 'The Galaxy Map is turned off in the ERIDION launcher'}>
        <input type='checkbox' checked={prefs.restore} disabled={!galaxy || !prefs.auto || !prefs.map} onChange={e => set('galaxyMapRestore', e.target.checked)} />
        Return After Jump
      </label>
    </div>
  )
}

function ThemeSettings () {`]
]

async function stageSettings (original) {
  for (const [file, anchor, replacement] of settingsPatches) {
    const target = path.join(original, file)
    const source = (await fs.readFile(target, 'utf8')).replaceAll('\r\n', '\n')
    if (source.split(anchor).length !== 2) throw Error('Pinned settings anchor changed: ' + file)
    await fs.writeFile(target, source.replace(anchor, replacement))
  }
}

// The Controls section leaves the terminal's primary navigation (G4I). Its
// pages stay valid destinations, so bookmarks and direct links keep working
// (the button pane is an authorized canonical route). Every Ship › Status
// switch (lights, night vision, cargo hatch, landing gear, hardpoints) runs
// through the host's native game control and keeps showing the game's
// Status flags. Before this, only lights and night vision were wired: the
// landing gear switch stayed the original disabled one.
async function stageControls (original) {
  const client = path.join(original, 'src/client')
  const nav = path.join(client, 'components/primary-navigation.js')
  const navSource = (await fs.readFile(nav, 'utf8')).replaceAll('\r\n', '\n')
  const entry = "  { name: 'Media', abbr: 'Media', path: '/media' },\n  { name: 'Controls', abbr: 'Ctrl', path: '/controls' }\n"
  if (navSource.split(entry).length !== 2) throw Error('Pinned primary navigation changed')
  await fs.writeFile(nav, navSource.replace(entry, "  { name: 'Media', abbr: 'Media', path: '/media' }\n"))
  await fs.copyFile(path.join(__dirname, 'g4i/native-controls.js'), path.join(client, 'components/g4i-native-controls.js'))
  await fs.copyFile(path.join(__dirname, 'g4i/native-toggles.js'), path.join(client, 'components/g4i-native-toggles.js'))
  const instrumentation = path.join(client, 'components/panels/ship/ship-status/ship-instrumentation.js')
  let source = (await fs.readFile(instrumentation, 'utf8')).replaceAll('\r\n', '\n')
  const switches = '<table className={`ship-panel__switches table--layout ' + '$' + "{!ship.onBoard ? 'text-muted' : ''}`}>"
  const anchors = [
    ["import { useEffect, useRef } from 'react'\n", "import { useEffect, useRef } from 'react'\nimport { useNativeControls } from 'components/g4i-native-toggles'\n"],
    ['  const scaledContent = useRef()\n', '  const scaledContent = useRef()\n  const native = useNativeControls()\n'],
    [switches, switches.slice(0, -1) + " style={{ pointerEvents: 'auto' }}>"],
    ["                    onChange={() => toggleSwitch('lights')}\n                    disabled\n                  />\n                  <span className='checkbox__control' />\n", "                    onChange={() => native.run('shipLights.toggle')}\n                    aria-disabled={!native.can('shipLights.toggle')}\n                  />\n                  <span className='checkbox__control' title={native.title('shipLights.toggle')} style={native.pending('shipLights.toggle') ? { filter: 'opacity(.65)' } : native.can('shipLights.toggle') ? undefined : { filter: 'opacity(.4)' }} />\n"],
    ["                    onChange={() => toggleSwitch('nightVision')}\n                    disabled\n                  />\n                  <span className='checkbox__control' />\n", "                    onChange={() => native.run('nightVision.toggle')}\n                    aria-disabled={!native.can('nightVision.toggle')}\n                  />\n                  <span className='checkbox__control' title={native.title('nightVision.toggle')} style={native.pending('nightVision.toggle') ? { filter: 'opacity(.65)' } : native.can('nightVision.toggle') ? undefined : { filter: 'opacity(.4)' }} />\n"],
    ["                    onChange={() => toggleSwitch('cargoHatch')}\n                    disabled\n                  />\n                  <span className='checkbox__control' />\n", "                    onChange={() => native.run('cargoScoop.toggle')}\n                    aria-disabled={!native.can('cargoScoop.toggle')}\n                  />\n                  <span className='checkbox__control' title={native.title('cargoScoop.toggle')} style={native.pending('cargoScoop.toggle') ? { filter: 'opacity(.65)' } : native.can('cargoScoop.toggle') ? undefined : { filter: 'opacity(.4)' }} />\n"],
    ["                    onChange={() => toggleSwitch('landingGear')}\n                    disabled\n                  />\n                  <span className='checkbox__control' />\n", "                    onChange={() => native.run('landingGear.toggle')}\n                    aria-disabled={!native.can('landingGear.toggle')}\n                  />\n                  <span className='checkbox__control' title={native.title('landingGear.toggle')} style={native.pending('landingGear.toggle') ? { filter: 'opacity(.65)' } : native.can('landingGear.toggle') ? undefined : { filter: 'opacity(.4)' }} />\n"],
    ["                    onChange={() => toggleSwitch('hardpoints')}\n                    disabled\n                  />\n                  <span className='checkbox__control' />\n", "                    onChange={() => native.run('hardpoints.toggle')}\n                    aria-disabled={!native.can('hardpoints.toggle')}\n                  />\n                  <span className='checkbox__control' title={native.title('hardpoints.toggle')} style={native.pending('hardpoints.toggle') ? { filter: 'opacity(.65)' } : native.can('hardpoints.toggle') ? undefined : { filter: 'opacity(.4)' }} />\n"],
    // 12 December (second round): nothing is written under the switches;
    // the switch is the state, its tooltip the reason, the rest diagnostics.
    // 13 December: the primary range indicator is the current unboosted
    // jump range from the host (fuel, cargo, loadout), never the theoretical
    // maximum; unknown shows a dash with the reason as its tooltip. The
    // theoretical maximum stays in the ship statistics.
    ["                <span className='text-muted'>Max jump dist</span>\n                <span className={`value " + '$' + "{!ship.onBoard ? 'text-muted' : ''}`}>{ship.maxJumpRange || '-'} Ly</span>\n",
      "                <span className='text-muted'>Jump range</span>\n                <span className={`value " + '$' + "{!ship.onBoard ? 'text-muted' : ''}`} data-current-jump-range={ship.currentJumpRange ?? ''} title={ship.currentJumpRange == null ? (ship.currentJumpRangeNote || 'Unavailable') : 'Current range with this fuel and cargo, without supercharge'}>{ship.currentJumpRange == null ? '-' : ship.currentJumpRange.toFixed(2)} Ly</span>\n"]
  ]
  for (const [anchor, replacement] of anchors) {
    if (source.split(anchor).length !== 2) throw Error('Pinned ship instrumentation anchor changed: ' + anchor.slice(0, 40))
    source = source.replace(anchor, replacement)
  }
  await fs.writeFile(instrumentation, source)
}

// Biological evidence levels (G4I): a signal count says organisms are
// present (FSS or DSS), a genus comes from the commander's own Detailed
// Surface Scan, a species only from the genetic sampler. A predicted species
// in a DSS-confirmed genus reads "Genus confirmed"; provider data never
// changes these labels.
const evidencePatches = [
  ['src/client/pages/exploration/system.js',
    "<span className={species.isConfirmed ? '' : 'text-muted'}>{species.isScanned ? 'Analysed' : species.isConfirmed ? (Number.isFinite(species.samples) ? species.samples + ' / 3' : 'Observed') : species.evidenceState === 'possible' ? 'Plausible' : 'Uncertain'}</span>",
    "<span className={species.isConfirmed ? '' : 'text-muted'} title={species.isConfirmed ? 'Species confirmed by your genetic sampler' : species.codexIdentified ? 'Species identified on this body by a Codex entry (a scan); not yet sampled' : species.genusConfirmed ? 'Genus confirmed by your Detailed Surface Scan; the species is predicted from the body conditions' : 'Predicted from the body conditions; not observed'}>{species.isScanned ? 'Analysed' : species.isConfirmed ? (Number.isFinite(species.samples) ? species.samples + ' / 3' : 'Observed') : species.codexIdentified ? 'Species identified' : species.genusConfirmed ? 'Genus confirmed' : species.evidenceState === 'possible' ? 'Plausible' : 'Uncertain'}</span>"],
  ['src/client/pages/exploration/biologicals.js',
    "{!isScanned && bio.probability == null && <span className='text-muted'>Predicted</span>}",
    "{!isScanned && bio.probability == null && <span className='text-muted' title={bio.codexIdentified ? 'Species identified on this body by a Codex entry (a scan); not yet sampled' : bio.genusConfirmed ? 'Genus confirmed by your Detailed Surface Scan; the species is predicted' : 'Predicted from the body conditions; not observed'}>{bio.codexIdentified ? 'Species identified' : bio.genusConfirmed ? 'Genus confirmed' : 'Predicted'}</span>}"]
]

async function stageEvidence (original) {
  for (const [file, anchor, replacement] of evidencePatches) {
    const target = path.join(original, file)
    const source = (await fs.readFile(target, 'utf8')).replaceAll('\r\n', '\n')
    if (source.split(anchor).length !== 2) throw Error('Pinned biological evidence anchor changed: ' + file)
    await fs.writeFile(target, source.replace(anchor, replacement))
  }
}

// Terminal connection lifecycle (G4I P0-01): a failed send cannot spin the
// flush loop; every outstanding request settles when the connection drops
// instead of waiting forever; actions are never queued for replay after a
// reconnect; an unreadable reply settles its request with an error; and
// frontend exceptions reach the host's local diagnostic log, sanitized and
// rate limited.
const socketPatches = [
  ['  setSocketOption,\n  devLog\n', '  setSocketOption,\n  reportClientError,\n  devLog\n'],
  ['let deferredEventQueue = [] // Store events waiting to be sent (used when server is not ready yet or offline)\n',
    `let deferredEventQueue = [] // Store events waiting to be sent (used when server is not ready yet or offline)
let rejectors = {} // G4I: settle outstanding requests when the connection drops
let g4iDisconnectedAt = 0
// Actions are sent only on an open connection, never replayed later.
const G4I_ACTION = /^(run|set|save|start|cancel|activate|confirm|delete|edit|import|export|configure|install|remove|rollback|clear|disconnect|backfill|toggle|choose|copy|begin|test)|^(systemMediaTransport|desktopAction|setGoDemand)$/
function rejectOutstanding (reason) {
  const pending = rejectors
  rejectors = {}
  for (const reject of Object.values(pending)) reject(new Error(reason))
}
let clientReports = []
function reportClientError (kind, value) {
  try {
    const now = Date.now()
    clientReports = clientReports.filter(t => now - t < 60000)
    if (clientReports.length >= 10 || !socket || socket.readyState !== WebSocket.OPEN) return
    clientReports.push(now)
    const text = String(value?.message ?? value ?? '').replace(/https?:\\/\\/\\S+/g, '[url]').slice(0, 240)
    socket.send(JSON.stringify({ requestId: generateUuid(), name: 'reportGoClientError', message: { kind, message: text, page: window.location.pathname.slice(0, 80) } }))
  } catch {}
}
if (typeof window !== 'undefined') {
  window.addEventListener('error', event => reportClientError('exception', event?.error ?? event?.message))
  window.addEventListener('unhandledrejection', event => reportClientError('rejection', event?.reason))
}
`],
  ['  // Reset on reconnect\n  callbackHandlers = {}\n  deferredEventQueue = []\n',
    "  // Reset on reconnect\n  rejectOutstanding('The connection to ERIDION was interrupted. Retry.')\n  callbackHandlers = {}\n  deferredEventQueue = []\n"],
  ["    } catch (e) {\n      console.error('Failed to parse socket message:', e)\n      return\n    }",
    `    } catch (e) {
      console.error('Failed to parse socket message:', e)
      // An unreadable reply still settles its request (no endless loader).
      try {
        const failedId = JSON.parse(event.data)?.requestId
        if (failedId && callbackHandlers[failedId]) callbackHandlers[failedId](new MessageEvent('message', { data: JSON.stringify({ requestId: failedId, error: 'The terminal could not read this reply. Retry.' }) }), setSocketState)
      } catch {}
      reportClientError('reply', e)
      return
    }`],
  ['      } catch (e) {\n        // Edge case for flakey connections\n        socketDebugMessage(\'Failed to deliver queued message socket server\', requestId, name, message)\n      }',
    "      } catch (e) {\n        // Edge case for flakey connections\n        socketDebugMessage('Failed to deliver queued message socket server', requestId, name, message)\n        break // G4I: the close handler settles the rest; never spin\n      }"],
  ['  socket.onclose = (e) => {\n', "  socket.onclose = (e) => {\n    g4iDisconnectedAt = g4iDisconnectedAt || Date.now()\n    rejectOutstanding('The connection to ERIDION was interrupted. Retry.')\n"],
  ['    galaxyFlight.open()\n', "    galaxyFlight.open()\n    if (g4iDisconnectedAt) {\n      reportClientError('reconnect', 'Reconnected after ' + Math.round((Date.now() - g4iDisconnectedAt) / 1000) + ' s')\n      g4iDisconnectedAt = 0\n    }\n"],
  ['    let timer = null\n    callbackHandlers[requestId] = (event, setSocketState) => {\n      if (timer) clearTimeout(timer)\n      const parsed = JSON.parse(event.data)\n      delete callbackHandlers[requestId]',
    `    let timer = null
    rejectors[requestId] = (error) => {
      if (timer) clearTimeout(timer)
      delete callbackHandlers[requestId]
      delete rejectors[requestId]
      deferredEventQueue = deferredEventQueue.filter(queued => queued.requestId !== requestId)
      reject(error)
    }
    callbackHandlers[requestId] = (event, setSocketState) => {
      if (timer) clearTimeout(timer)
      const parsed = JSON.parse(event.data)
      delete callbackHandlers[requestId]
      delete rejectors[requestId]`],
  ['        delete callbackHandlers[requestId]\n        if (process.env.NODE_ENV === \'development\') devLog(`[SEND] TIMEOUT',
    "        delete callbackHandlers[requestId]\n        delete rejectors[requestId]\n        deferredEventQueue = deferredEventQueue.filter(queued => queued.requestId !== requestId)\n        reportClientError('timeout', name + ' timed out after ' + timeout + ' ms')\n        if (process.env.NODE_ENV === 'development') devLog(`[SEND] TIMEOUT"],
  ['    if (socket && socket.readyState === WebSocket.OPEN) {\n      socket.send(JSON.stringify({ requestId, name, message }))\n    } else {\n      deferredEventQueue.push({ requestId, name, message })\n    }',
    `    if (socket && socket.readyState === WebSocket.OPEN) {
      try {
        socket.send(JSON.stringify({ requestId, name, message }))
      } catch {
        rejectors[requestId]?.(new Error('The connection to ERIDION was interrupted. Retry.'))
      }
    } else if (G4I_ACTION.test(name)) {
      rejectors[requestId]?.(new Error('Not connected to ERIDION; nothing was sent. Retry when connected.'))
    } else {
      deferredEventQueue.push({ requestId, name, message })
    }`]
]

async function stageSocket (original) {
  const target = path.join(original, 'src/client/lib/socket.js')
  let source = (await fs.readFile(target, 'utf8')).replaceAll('\r\n', '\n')
  for (const [anchor, replacement] of socketPatches) {
    if (source.split(anchor).length !== 2) throw Error('Pinned socket lifecycle anchor changed: ' + anchor.slice(0, 50))
    source = source.replace(anchor, replacement)
  }
  await fs.writeFile(target, source)
}

// Data Inventory (G4I P0-03): a failed or timed-out read offers Retry
// instead of a dead end; the host bounds the read and explains the error.
const inventoryPatches = [
  ['  const [loadError, setLoadError] = useState(false)\n', '  const [loadError, setLoadError] = useState(false)\n  const [g4iRetry, setG4iRetry] = useState(0)\n'],
  ['  }, [connected, ready, router.isReady])', '  }, [connected, ready, router.isReady, g4iRetry])'],
  ["<span style={{ fontSize: '1rem' }}>Try again later.</span>", "<button type='button' style={{ marginTop: '1rem' }} onClick={() => { setLoadError(false); setComponentReady(false); setG4iRetry(n => n + 1) }}>Retry</button>"]
]

async function stageInventory (original) {
  const target = path.join(original, 'src/client/pages/exploration/inventory.js')
  let source = (await fs.readFile(target, 'utf8')).replaceAll('\r\n', '\n')
  for (const [anchor, replacement] of inventoryPatches) {
    if (source.split(anchor).length !== 2) throw Error('Pinned inventory anchor changed: ' + anchor.slice(0, 40))
    source = source.replace(anchor, replacement)
  }
  await fs.writeFile(target, source)
}

// One display name for an organism (consolidated item 3). The host's
// species name already contains the genus ("Concha Renibus", "Roseum Brain
// Tree"); the System row printed the genus again ("Concha Concha Renibus")
// and Biologicals only removed a leading genus. Identifiers, catalogue data
// and taxonomy are unchanged; only the label is formatted.
const speciesNameHelper = `
function g4iSpeciesName (genus, species) {
  const g = String(genus || '').trim()
  const s = String(species || '').trim()
  if (!g || !s) return { full: s || g, rest: s }
  const lg = g.toLowerCase()
  const ls = s.toLowerCase()
  if (ls === lg) return { full: s, rest: '' }
  if (ls.startsWith(lg + ' ')) return { full: s, rest: s.slice(g.length + 1) }
  // A trailing genus is part of the species name ("Roseum Brain Tree"):
  // the full name is the epithet shown under the genus label.
  if (ls.endsWith(' ' + lg)) return { full: s, rest: s }
  return { full: g + ' ' + s, rest: s }
}

`
const speciesNamePatches = [
  ['src/client/pages/exploration/system.js', 'function SpeciesRow (', speciesNameHelper + 'function SpeciesRow (', 1],
  ['src/client/pages/exploration/system.js', '<span>{species.genus} {species.species}</span>', '<span>{g4iSpeciesName(species.genus, species.species).full}</span>', 1],
  ['src/client/pages/exploration/biologicals.js', '// ----- Biological List Entry -----', speciesNameHelper + '// ----- Biological List Entry -----', 1],
  ['src/client/pages/exploration/biologicals.js', "{bio.species.replace(bio.genus + ' ', '')}", '{g4iSpeciesName(bio.genus, bio.species).rest}', 2]
]

// System Value sort and row with biological potential (consolidated item
// 2). The host adds bioPotential (observed, identified, predicted low/high,
// conditional first-logged extra, unknown signals). The original sorted by
// mappedValue + bioValue, so a planet whose species were not yet sampled
// sorted as if it had no biology. Other sort modes are unchanged.
const systemValueHelper = `
function g4iValueSort (body) {
  return (body.mappedValue || 0) + Math.max(body.bioValue || 0, body.bioPotential?.sortValue || 0)
}

function g4iCredits (value) {
  return value >= 1000000 ? (value / 1000000).toFixed(1) + 'M Cr' : Math.round(value).toLocaleString() + ' Cr'
}

function G4IBioPotential ({ potential }) {
  if (!potential) return null
  const predicted = (potential.identified || 0) + (potential.high || 0)
  if (predicted <= 0 && !potential.unknown) return null
  const base = (potential.observed || 0) + predicted
  const parts = ['Estimate, not an observation.']
  if (potential.conditional) parts.push('The body has not reported its signals: this is the most valuable plausible species, if there is any biology.')
  if (potential.observed > 0) parts.push('Sampled: ' + potential.observed.toLocaleString() + ' Cr.')
  if (potential.identified > 0) parts.push('Identified by a Codex entry, not sampled: ' + potential.identified.toLocaleString() + ' Cr.')
  if (potential.high > 0 && !potential.conditional) parts.push('Predicted for the remaining signals, one species per genus: ' + (potential.low > 0 ? potential.low.toLocaleString() + ' to ' : 'up to ') + potential.high.toLocaleString() + ' Cr.')
  if (potential.firstLogged > 0) parts.push('If every counted species is first logged: ' + potential.sortValue.toLocaleString() + ' Cr in all (conditional). The Value column sorts by this.')
  if (potential.unknown > 0) parts.push(potential.unknown === 1 ? 'One signal cannot be predicted from the available data.' : potential.unknown + ' signals cannot be predicted from the available data.')
  return (
    <div className='text-muted exploration-system__bio-potential' style={{ fontSize: '1.2rem', whiteSpace: 'nowrap' }} title={parts.join(' ')}>
      {predicted > 0 ? <>{potential.conditional ? 'Possible bio ' : 'Bio up to '}{g4iCredits(base)}{potential.firstLogged > 0 ? ' · first ' + g4iCredits(potential.sortValue) : ''}{potential.unknown > 0 ? ' + ?' : ''}</> : <>Bio potential ?</>}
    </div>
  )
}

`
const systemValuePatches = [
  ['function BodyRow (', systemValueHelper + 'function BodyRow (', 1],
  ["case 'value': va = (a.mappedValue || 0) + (a.bioValue || 0); vb = (b.mappedValue || 0) + (b.bioValue || 0); break", "case 'value': va = g4iValueSort(a); vb = g4iValueSort(b); break", 1],
  ["            return <span className='text-muted'>—</span>\n          })()}\n", "            if (body.bioPotential && ((body.bioPotential.identified || 0) + (body.bioPotential.high || 0) > 0 || body.bioPotential.unknown > 0)) return null\n            return <span className='text-muted'>—</span>\n          })()}\n          <G4IBioPotential potential={body.bioPotential} />\n", 1]
]

async function stageSystemValue (original) {
  const target = path.join(original, 'src/client/pages/exploration/system.js')
  let source = (await fs.readFile(target, 'utf8')).replaceAll('\r\n', '\n')
  for (const [anchor, replacement, count] of systemValuePatches) {
    if (source.split(anchor).length !== count + 1) throw Error('Pinned System value anchor changed: ' + anchor.slice(0, 60))
    source = source.replaceAll(anchor, replacement)
  }
  await fs.writeFile(target, source)
}

async function stageSpeciesNames (original) {
  for (const [file, anchor, replacement, count] of speciesNamePatches) {
    const target = path.join(original, file)
    const source = (await fs.readFile(target, 'utf8')).replaceAll('\r\n', '\n')
    if (source.split(anchor).length !== count + 1) throw Error('Pinned species name anchor changed: ' + file)
    await fs.writeFile(target, source.replaceAll(anchor, replacement))
  }
}

// The original CopyOnClick copied to the clipboard of the device showing the
// page; on a paired display that is not the gaming PC (G4I item 7). It now
// asks the host to copy the text to the gaming PC's native clipboard and
// says so only when that succeeded; otherwise it copies on this display and
// says that instead.
const copyOnClick = `import { useRef } from 'react'
import notification from 'lib/notification'
import { sendEvent } from 'lib/socket'

export default function CopyOnClick ({ children, prepend, append }) {
  const selectableText = useRef()
  async function copyText () {
    const text = (selectableText.current?.textContent || '').trim()
    if (!text) return
    try {
      await sendEvent('copyGoSystem', { name: text })
      notification(() => <p><span className='text-primary'>Copied to the gaming PC</span><br /><span>{\`"\${text}"\`}</span></p>)
    } catch (error) {
      try {
        await navigator.clipboard.writeText(text)
        notification(() => <p><span className='text-primary'>Copied on this display only</span><br /><span>{error.message}</span></p>)
      } catch {
        notification(() => <p><span className='text-primary'>Copy failed</span><br /><span>{error.message}</span></p>)
      }
    }
  }
  return (
    <span className='selectable selectable-wrapper' onClick={copyText}>
      {prepend}
      <span ref={selectableText} className='selectable'>{children}</span>
      {append}
    </span>
  )
}
`

async function stageCopyOnClick (original) {
  const target = path.join(original, 'src/client/components/copy-on-click.js')
  const source = (await fs.readFile(target, 'utf8')).replaceAll('\r\n', '\n')
  if (!source.includes('navigator.clipboard.writeText(text)') || !source.includes('export default function CopyOnClick ({ children, prepend, append })')) throw Error('Pinned CopyOnClick changed')
  await fs.writeFile(target, copyOnClick)
}

async function stageG4I (original) {
  await stageInventory(original)
  await stageSocket(original)
  await stageEvidence(original)
  await stageSpeciesNames(original)
  await stageSystemValue(original)
  await stageCopyOnClick(original)
  await stageBioCards(original)
  await stageSettings(original)
  await stageControls(original)
  await stageTerminal(original)
}

module.exports = { stageG4I, bioCardStyle, settingsPatches, evidencePatches, socketPatches, speciesNameHelper, speciesNamePatches, systemValueHelper, systemValuePatches, copyOnClick }
