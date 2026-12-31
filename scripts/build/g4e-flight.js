const mapRoute = '/nav/galaxy'
const routePage = '/exploration/route'
const systemPage = '/exploration/system'
const bioPage = '/exploration/biologicals'

const FSD_CHARGING = 131072
const FSD_JUMP = 1073741824
const HYPERDRIVE_CHARGING = 524288

const pathname = path => (path || '').split(/[?#]/, 1)[0]
// Gameplay pages; the launcher and anything else are never navigated.
const dashboard = path => pathname(path) === '/' || /^\/(cmdr|controls|eng|exploration|media|mining|missions|nav|ship|trade)(\/|$)/.test(pathname(path))
const flying = navigation => navigation?.fresh === true && !!navigation.episode && (navigation.mode === 'charge' || navigation.mode === 'jump')
const positive = n => Number.isFinite(n) && n > 0

// G4I final refinement: the terminal's single exploration auto-switch.
// The header's Auto-switch exploration pages control is the master switch;
// Show map during FSD and Return after the jump (Terminal Settings) are this
// display's subordinate preferences. The host contributes facts only: the
// live journal transitions (with system, body, scan type and biological
// signal counts) and the fresh flight episode. Each distinct gameplay event
// navigates at most once; between events the player's own navigation wins.
//
//   hyperspace charge, jump start, transit -> Route (or Galaxy Map)
//   arrival                                -> stay (Route; or Route/Map)
//   first live body Scan of the new system -> System
//   approach a body with biological signals -> Biologicals
//   biological signals found while there   -> Biologicals
//   leave that body                        -> System
const defaultPreferences = () => ({ autoSwitch: false, mapDuringFSD: false, restore: true })
// 19 December: the map opens only while the host offers the Galaxy Map
// (Enable Galaxy Map); the detailed local atlas alone no longer counts.
export const mapEnabled = (policy, preferences) => preferences?.autoSwitch === true && preferences.mapDuringFSD === true &&
  policy?.galaxyMap !== false

export function createFlightSwitch (router, publish, resetLegacy, now = Date.now, preferences = defaultPreferences, options = {}) {
  let context = null
  let pending = null
  // jump: the current hyperspace episode (key, stages already navigated,
  // the page shown before it, whether the map owns the screen).
  let jump = null
  let arrived = null // system address awaiting its first live body Scan
  let approached = null // { system, body, bio, switched }
  let lastStatus = null
  let accountGeneration = 0

  const currentPath = () => pending?.path || router.asPath
  const enabled = () => preferences().autoSwitch === true

  function go (path) {
    if (!dashboard(currentPath()) || pathname(currentPath()) === pathname(path)) return false
    // 16 December: a section this display hides is never opened
    // automatically; the display stays on its current page.
    if (options.visible && !options.visible(pathname(path))) return false
    const intent = { path }
    pending = intent
    const settled = () => { if (pending === intent) pending = null }
    router.push(path).then(settled, settled)
    return true
  }

  function onRouteChange (path) {
    if (path === pending?.path) return
    pending = null
    // A manual page change during the episode leaves the map (if any) to
    // the player; the next distinct event may navigate again.
    if (jump && path !== router.asPath) jump.manual = true
  }

  // One navigation per distinct stage of a hyperspace episode. The flight
  // context, the journal and Status report the same episode; whichever
  // arrives first opens it. A new episode starts after an arrival or a
  // cancellation, or when an open one made no progress for two minutes.
  function jumpStage (stage) {
    if (!enabled()) return
    if (!jump || jump.arrived || now() - jump.at > 120000) {
      jump = { at: now(), stages: new Set(), previous: currentPath(), map: false, manual: false, arrived: false }
      arrived = null
      approached = null
      resetLegacy()
    }
    jump.at = now()
    if (jump.stages.has(stage)) return
    jump.stages.add(stage)
    const map = mapEnabled(context?.policy, preferences())
    jump.map = map
    if (go(map ? mapRoute : routePage)) jump.manual = false
  }

  function cancelled () {
    if (!jump || jump.arrived) return
    const owned = !jump.manual && pathname(currentPath()) === (jump.map ? mapRoute : routePage)
    const previous = jump.previous
    jump = null
    if (enabled() && owned && previous) go(previous)
  }

  function arrival (system) {
    if (!jump) jump = { at: now(), stages: new Set(), previous: null, map: false, manual: false }
    jump.arrived = true
    arrived = system || null
    approached = null
    if (!enabled()) return
    const wanted = preferences()
    if (jump.map && !jump.manual && wanted.restore !== false && pathname(currentPath()) === mapRoute) go(routePage)
  }

  async function approach (t) {
    approached = { system: t.systemAddress, body: t.bodyId, bio: positive(t.bioSignals), switched: false }
    const entry = approached
    if (!entry.bio && options.lookupBio && entry.body) {
      // Signal counts the journal lacks may be known from a recorded
      // provider entry for this system (the System page's own data).
      const generation = accountGeneration
      try { entry.bio = await options.lookupBio(entry.system, entry.body) === true } catch { entry.bio = false }
      if (generation !== accountGeneration || approached !== entry) return
    }
    if (entry.bio && enabled() && !entry.switched) entry.switched = go(bioPage) || pathname(currentPath()) === bioPage
  }

  function journal (t) {
    switch (t?.event) {
      case 'StartJump':
        if (t.JumpType === 'Hyperspace') jumpStage('start')
        return
      case 'FSDJump':
        arrival(t.systemAddress)
        return
      case 'Location':
        // A login or respawn location is not an arrival.
        jump = null
        arrived = null
        approached = null
        return
      case 'Scan':
        if (arrived && t.systemAddress === arrived && t.scanType && t.bodyId !== undefined) {
          arrived = null
          jump = null
          if (enabled()) go(systemPage)
        }
        return
      case 'ApproachBody':
        approach(t)
        return
      case 'SAASignalsFound':
      case 'FSSBodySignals':
        if (approached && !approached.switched && t.bodyId === approached.body && t.systemAddress === approached.system && positive(t.bioSignals)) {
          approached.bio = true
          if (enabled()) approached.switched = go(bioPage) || pathname(currentPath()) === bioPage
        }
        return
      case 'LeaveBody': {
        const entry = approached
        approached = null
        if (entry?.switched && enabled()) go(systemPage)
      }
    }
  }

  // Status is a fallback for the journal and the flight context: only its
  // transitions count, never a repeated identical update.
  function status (s) {
    const flags = Number(s?.Flags) || 0
    const flags2 = Number(s?.Flags2) || 0
    const hyperCharging = (flags & FSD_CHARGING) !== 0 && (flags2 & HYPERDRIVE_CHARGING) !== 0
    const transit = (flags & FSD_JUMP) !== 0
    const before = lastStatus
    lastStatus = { hyperCharging, transit }
    if (!before) return
    if (hyperCharging && !before.hyperCharging) jumpStage('charge')
    if (transit && !before.transit) jumpStage('transit')
    // A charge that ends without a jump was cancelled.
    if (before.hyperCharging && !hyperCharging && !transit && jump && !jump.stages.has('transit') && !jump.stages.has('start')) cancelled()
  }

  function accept (next) {
    const previous = context
    context = next
    const navigation = next?.navigation
    if (flying(navigation)) {
      jumpStage(navigation.mode === 'jump' ? 'transit' : 'charge')
    } else if (navigation?.fresh && flying(previous?.navigation) && previous.navigation.mode === 'charge' && jump && !jump.arrived && !jump.stages.has('transit') && !jump.stages.has('start')) {
      cancelled()
    }
    publish(context)
  }

  function event (name, message) {
    if (name === 'newLogEntry') journal(message)
    else if (name === 'gameStateChange' && message?._changedFile === 'Status') status(message.Status)
  }

  const canReturn = () => !!jump?.map && !!jump.previous && pathname(currentPath()) === mapRoute

  return {
    getContext: () => context,
    accept,
    event,
    // A terminal preference changed. Turning the master switch off ends any
    // automatic episode; it never navigates by itself.
    refresh: () => {
      if (!enabled()) { jump = null; arrived = null; approached = null }
      if (context) publish(context)
    },
    resetAccount: () => {
      accountGeneration++
      context = null
      jump = null
      arrived = null
      approached = null
      lastStatus = null
    },
    inManagedFlight: () => !!jump && !jump.arrived,
    open: () => router.events.on('routeChangeStart', onRouteChange),
    close: () => {
      router.events.off('routeChangeStart', onRouteChange)
      context = null
      lastStatus = null
      publish(null)
    },
    canReturn,
    returnToPrevious: () => {
      if (!canReturn()) return
      const previous = jump.previous
      jump.manual = true
      go(previous)
    }
  }
}
