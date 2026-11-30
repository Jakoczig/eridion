const mapRoute = '/nav/galaxy'
const arrivalWindow = 3000

const pathname = path => (path || '').split(/[?#]/, 1)[0]
const dashboard = path => /^\/(cmdr|controls|eng|exploration|media|mining|missions|nav|ship|trade)(\/|$)/.test(pathname(path))
const mapEnabled = policy => policy?.selected === true && policy.mapDuringFSD === true && (policy.galaxyMap !== false || policy.localAtlas !== false)
const flying = navigation => navigation?.fresh === true && !!navigation.episode && (navigation.mode === 'charge' || navigation.mode === 'jump')

// This is the Galaxy destination branch of the original socket auto-switch.
// One authoritative Go episode owns the branch across charge and hyperspace.
export function createFlightSwitch (router, publish, resetLegacy, now = Date.now) {
  let context = null
  let lease = null
  let pending = null
  let blocked = ''
  let suppressArrivalUntil = 0

  const currentPath = () => pending?.path || router.asPath
  const managed = navigation => flying(navigation) && (navigation.episode === lease?.episode || navigation.episode === blocked)
  const canReturn = () => !!lease?.previous && pathname(currentPath()) === mapRoute

  function go (path) {
    const intent = { path }
    pending = intent
    const settled = () => { if (pending === intent) pending = null }
    router.replace(path).then(settled, settled)
  }

  function onRouteChange (path) {
    if (path === pending?.path) return
    pending = null
    if (!lease || path === router.asPath) return
    blocked = lease.episode
    lease = null
  }

  function finish (restore) {
    if (!lease) return
    if (!restore && canReturn()) {
      lease.finished = true
      return
    }
    const previous = restore && canReturn() ? lease.previous : null
    lease = null
    if (previous) go(previous)
  }

  function accept (next) {
    const previous = context
    context = next
    const { navigation, policy } = next || {}
    const inFlight = flying(navigation)
    if (!inFlight && managed(previous?.navigation)) suppressArrivalUntil = now() + arrivalWindow
    if (!navigation?.fresh || !mapEnabled(policy)) {
      // Losing live context, authorization or renderers restores an owned
      // screen. Reconnecting during the same episode must not reopen it.
      if (lease) blocked = lease.episode
      finish(true)
    } else if (!inFlight) {
      finish(policy.restore !== false)
      blocked = ''
    } else if (navigation.episode !== blocked && navigation.episode !== lease?.episode && dashboard(currentPath())) {
      const previousPage = pathname(currentPath()) === mapRoute ? lease?.previous : currentPath()
      lease = { episode: navigation.episode, previous: previousPage, finished: false }
      resetLegacy()
      if (pathname(currentPath()) !== mapRoute) go(mapRoute)
    }
    publish(context)
  }

  function returnToPrevious () {
    if (!canReturn()) return
    blocked = lease.episode
    finish(true)
    publish(context)
  }

  function claims (name, message) {
    const inFlight = managed(context?.navigation)
    const wantsMap = mapEnabled(context?.policy)
    if (name === 'gameStateChange' && message?._changedFile === 'Status') return wantsMap || inFlight
    if (name !== 'newLogEntry') return false
    if (message?.event === 'StartJump' && message.JumpType === 'Hyperspace') return wantsMap || inFlight
    return (message?.event === 'FSDJump' || message?.event === 'Location') &&
      (inFlight || now() < suppressArrivalUntil)
  }

  return {
    getContext: () => context,
    accept,
    resetAccount: () => {
      if (context) accept(null)
      blocked = ''
      suppressArrivalUntil = 0
    },
    claims,
    inManagedFlight: () => managed(context?.navigation),
    open: () => router.events.on('routeChangeStart', onRouteChange),
    close: () => {
      router.events.off('routeChangeStart', onRouteChange)
      accept(null)
    },
    canReturn,
    returnToPrevious
  }
}
