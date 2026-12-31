const fs = require('node:fs/promises')
const path = require('node:path')

function extendFlightSwitch (source) {
  // Windows checkouts use CRLF; the anchors below span lines (G4I).
  source = source.replaceAll('\r\n', '\n')
  const replace = (needle, replacement) => {
    if (source.split(needle).length !== 2) throw Error('Pinned socket flight hook changed: ' + needle)
    source = source.replace(needle, replacement)
  }
  // G4I item 1: this display's own preferences decide automatic navigation.
  // Auto Switch Exploration Pages (header) is the master switch; Show Map
  // During FSD and Return after the jump are stored beside it, per display.
  replace(`  landingPadEnabled: false,\n  _autoSwitchJumping: false,`, `  landingPadEnabled: false,\n  galaxyMapDuringFSD: false,\n  galaxyMapRestore: true,\n  _autoSwitchJumping: false,`)
  replace(`const PERSISTED_OPTIONS = ['notifications', 'explorationAutoSwitch', 'landingPadEnabled', 'audioEnabled']`,
    `const PERSISTED_OPTIONS = ['notifications', 'explorationAutoSwitch', 'landingPadEnabled', 'audioEnabled', 'galaxyMapDuringFSD', 'galaxyMapRestore']\nconst FLIGHT_OPTIONS = ['explorationAutoSwitch', 'galaxyMapDuringFSD', 'galaxyMapRestore']`)
  replace(`      if (typeof saved.audioEnabled === 'boolean') socketOptions.audioEnabled = saved.audioEnabled\n`,
    `      if (typeof saved.audioEnabled === 'boolean') socketOptions.audioEnabled = saved.audioEnabled\n      if (typeof saved.galaxyMapDuringFSD === 'boolean') socketOptions.galaxyMapDuringFSD = saved.galaxyMapDuringFSD\n      if (typeof saved.galaxyMapRestore === 'boolean') socketOptions.galaxyMapRestore = saved.galaxyMapRestore\n`)
  replace(`function setSocketOption (key, value) {\n  socketOptions[key] = value\n`,
    `function setSocketOption (key, value) {\n  socketOptions[key] = value\n  if (FLIGHT_OPTIONS.includes(key) && typeof window !== 'undefined') {\n    galaxyFlight.refresh()\n    window.dispatchEvent(new CustomEvent('socketEvent_socketOptionChanged', { detail: { key, value } }))\n  }\n`)
  replace('let socket = null', `const galaxyFlight = createFlightSwitch(Router, message => {
  window.dispatchEvent(new CustomEvent('socketEvent_goNavigationContextChanged', { detail: message }))
}, () => {
  socketOptions._autoSwitchJumping = false
  socketOptions._autoSwitchCooldown = 0
  persistAutoSwitchState()
}, Date.now, () => ({
  autoSwitch: socketOptions.explorationAutoSwitch === true,
  mapDuringFSD: socketOptions.galaxyMapDuringFSD === true,
  restore: socketOptions.galaxyMapRestore !== false
}), {
  // Whether the approached body has biological signals the journal did not
  // report but the System page knows (a recorded provider entry).
  lookupBio: async (system, body) => {
    const view = await sendEvent('getExplorationSystem', {}, 8000)
    const row = (view?.bodies || []).find(b => String(b.bodyId) === String(body))
    return Number(row?.bioSignals) > 0
  }
})

let flightAccountEpoch = null
let flightOnly

function refreshFlightContext (path) {
  const compact = (path || '').split(/[?#]/, 1)[0] !== '/nav/galaxy'
  if (flightOnly === compact) return
  flightOnly = compact
  const connection = socket
  const previousContext = galaxyFlight.getContext()
  sendEvent('getGoNavigationContext', { flightOnly: compact }, 5000).then(value => {
    if (socket === connection && flightOnly === compact && galaxyFlight.getContext() === previousContext) galaxyFlight.accept(value)
  }).catch(() => {
    if (socket === connection && flightOnly === compact) flightOnly = undefined
  })
}

let socket = null`)
  const dispatch = 'window.dispatchEvent(new CustomEvent(`socketEvent_' + '$' + '{name}`, { detail: message }))'
  replace(dispatch, `if (name === 'accountEpoch' && message?.epoch !== flightAccountEpoch) {
        flightAccountEpoch = message?.epoch ?? null
        galaxyFlight.resetAccount()
      }
      if (name === 'goNavigationContextChanged') {
        if (flightOnly === undefined || flightOnly === (message.compact === true)) galaxyFlight.accept(message)
      } else ${dispatch}`)
  // G4I final refinement: the original rules (Status, StartJump, arrival,
  // approach/leave, each acting only on /exploration pages) are replaced by
  // the single terminal state machine in g4e-flight.js.
  const rulesStart = source.indexOf('      // ── Auto-switch logic ──')
  const rulesEnd = source.indexOf("    }\n    socketDebugMessage('Message received from socket server'", rulesStart)
  if (rulesStart < 0 || rulesEnd < 0 || source.indexOf('      // ── Auto-switch logic ──', rulesStart + 1) >= 0) throw Error('Pinned socket auto-switch rules changed')
  source = source.slice(0, rulesStart) + `      // ── Auto-switch logic ── (G4I: one terminal state machine)
      try { galaxyFlight.event(name, message) } catch (e) { console.log('AUTO_SWITCH_ERROR', e) }
` + source.slice(rulesEnd)
  replace('    // While connection remains open', `    galaxyFlight.open()
    Router.events.on('routeChangeComplete', refreshFlightContext)
    refreshFlightContext(Router.asPath)

    // While connection remains open`)
  replace('  socket.onclose = (e) => {', `  socket.onclose = (e) => {
    Router.events.off('routeChangeComplete', refreshFlightContext)
    flightOnly = undefined
    galaxyFlight.close()`)
  replace('module.exports = {', `module.exports = {
  getFlightNavigationContext: galaxyFlight.getContext,
  getFlightAccountEpoch: () => flightAccountEpoch,
  canReturnFromFlightMap: galaxyFlight.canReturn,
  returnFromFlightMap: galaxyFlight.returnToPrevious,`)
  return "import { createFlightSwitch } from './g4e-flight'\n" + source
}

async function stageFlightSwitch (socket) {
  await fs.copyFile(path.join(__dirname, 'g4e-flight.js'), path.join(path.dirname(socket), 'g4e-flight.js'))
  await fs.writeFile(socket, extendFlightSwitch(await fs.readFile(socket, 'utf8')))
}

module.exports = { extendFlightSwitch, stageFlightSwitch }
