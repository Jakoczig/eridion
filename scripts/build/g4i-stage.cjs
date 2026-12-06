const fs = require('node:fs/promises')
const path = require('node:path')
const { radarStyle } = require('./g4g-bio-surface.cjs')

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

// The terminal Settings dialog offers Theme only (G4I). In the canonical Go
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
    }
  ]`],
  ['src/client/components/settings.js', `        {activeSettingsPanel === 'Sounds' && <SoundSettings visible={visible} />}
        {activeSettingsPanel === 'Exploration' && <ExplorationSettings visible={visible} />}
        {activeSettingsPanel === 'Integrations' && <IntegrationsSettings visible={visible} />}
`, ''],
  ['src/client/components/settings.js', `          <button className='float-right' onClick={toggleVisible}>
            Close`, `          <span className='text-muted' style={{ lineHeight: '2.5rem' }}>Provider settings are in the ERIDION launcher on the host computer.</span>
          <button className='float-right' onClick={toggleVisible}>
            Close`]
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
// (the button pane is an authorized canonical route). The Ship › Status
// switches for ship lights and night vision run through the host's native
// game control and keep showing the game's Status flags.
async function stageControls (original) {
  const client = path.join(original, 'src/client')
  const nav = path.join(client, 'components/primary-navigation.js')
  const navSource = (await fs.readFile(nav, 'utf8')).replaceAll('\r\n', '\n')
  const entry = "  { name: 'Media', abbr: 'Media', path: '/media' },\n  { name: 'Controls', abbr: 'Ctrl', path: '/controls' }\n"
  if (navSource.split(entry).length !== 2) throw Error('Pinned primary navigation changed')
  await fs.writeFile(nav, navSource.replace(entry, "  { name: 'Media', abbr: 'Media', path: '/media' }\n"))
  await fs.copyFile(path.join(__dirname, 'g4i/native-toggles.js'), path.join(client, 'components/g4i-native-toggles.js'))
  const instrumentation = path.join(client, 'components/panels/ship/ship-status/ship-instrumentation.js')
  let source = (await fs.readFile(instrumentation, 'utf8')).replaceAll('\r\n', '\n')
  const switches = '<table className={`ship-panel__switches table--layout ' + '$' + "{!ship.onBoard ? 'text-muted' : ''}`}>"
  const anchors = [
    ["import { useEffect, useRef } from 'react'\n", "import { useEffect, useRef } from 'react'\nimport { useNativeShipToggles } from 'components/g4i-native-toggles'\n"],
    ['  const scaledContent = useRef()\n', '  const scaledContent = useRef()\n  const native = useNativeShipToggles()\n'],
    [switches, switches.slice(0, -1) + " style={{ pointerEvents: 'auto' }}>"],
    ["                    onChange={() => toggleSwitch('lights')}\n                    disabled\n", "                    onChange={() => native.run('shipLights.toggle')}\n                    disabled={!native.can('shipLights.toggle')}\n"],
    ["                    onChange={() => toggleSwitch('nightVision')}\n                    disabled\n", "                    onChange={() => native.run('nightVision.toggle')}\n                    disabled={!native.can('nightVision.toggle')}\n"],
    ['          </tbody>\n        </table>\n\n        <table className={`ship-panel__ship-stats visible-medium', "          </tbody>\n        </table>\n        {native.message && <p className='text-primary text-center' role='status' style={{ margin: '.5rem 0 0' }}>{native.message}</p>}\n\n        <table className={`ship-panel__ship-stats visible-medium"]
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

async function stageG4I (original) {
  await stageInventory(original)
  await stageSocket(original)
  await stageEvidence(original)
  await stageBioCards(original)
  await stageSettings(original)
  await stageControls(original)
}

module.exports = { stageG4I, bioCardStyle, settingsPatches, evidencePatches, socketPatches }
