const assert = require('node:assert/strict')
const { waitFor } = require('./g2d-visual.cjs')

async function verifyFlightSwitch ({ host, c, evaluate, ready, screenshot, rpc, report }) {
  const goto = async (page, query = '') => {
    await c.call('Page.navigate', { url: host.url + page + query })
    await ready(page)
  }
  const phase = name => waitFor(async () => {
    const context = await evaluate('window.g4eCurrentFlight')
    return context?.navigation?.fresh && context.navigation.mode === name && context
  })
  const command = kind => host.child.stdin.write(kind + '\n')
  const launcher = await rpc('getGoLauncher', {})
  // G4I consolidated item 1: the terminal's own preferences decide (header
  // Auto Switch, Galaxy Map › Show map during FSD / Return after the jump).
  // The launcher keeps only renderer capabilities here; its old switching
  // rules are off, and a later phase turns them on to prove they are ignored.
  const config = { ...launcher.config, mapDuringFSD: false, galaxyMap: true, localAtlas: true, owner: false, allViewers: false, restore: false }
  const setPolicy = options => rpc('setGoCompanion', { ...config, ...options })
  // Changed on 16 December by maintainer requirement: terminal preferences
  // are stored per display (lib/g4j-display-prefs.js), so the socket options
  // are read and written under this display's key instead of the formerly
  // shared 'daedalus-socket-options'.
  const initialOptions = await evaluate('window.localStorage.getItem(("eridion:display:" + (sessionStorage.getItem("eridion:display-slot") || "1") + ":daedalus-socket-options"))')
  const { identifier } = await c.call('Page.addScriptToEvaluateOnNewDocument', {
    source: `if (location.origin === ${JSON.stringify(host.url)}) {
      const optionsKey = ("eridion:display:" + (sessionStorage.getItem("eridion:display-slot") || "1") + ":daedalus-socket-options")
      const options = JSON.parse(localStorage.getItem(optionsKey) || '{}')
      localStorage.setItem(optionsKey, JSON.stringify({ ...options, explorationAutoSwitch: true, galaxyMapDuringFSD: options.galaxyMapDuringFSD ?? true, galaxyMapRestore: options.galaxyMapRestore ?? true }))
      window.g4eFlightUrls = []
      for (const key of ['pushState', 'replaceState']) {
        const original = history[key].bind(history)
        history[key] = (state, title, url) => { window.g4eFlightUrls.push({key,url}); return original(state, title, url) }
      }
      window.addEventListener('socketEvent_goNavigationContextChanged', event => { window.g4eCurrentFlight = event.detail })
    }`
  })
  const originalPage = '/nav/map'
  const explorationPage = '/exploration/system'
  const previousQuery = '?system=fixture%20alpha'
  const map = '/nav/galaxy'
  const route = '/nav/route'
  // G4I final refinement: Return After Jump goes to the Exploration Route.
  const explorationRoute = '/exploration/route'
  const waitForRoute = length => waitFor(async () => {
    const navigation = await rpc('getGoNavigation', {})
    return (navigation.hops || []).length === length
  })
  const click = text => evaluate(`Array.from(document.querySelectorAll('button')).find(button => button.textContent.trim() === ${JSON.stringify(text)})?.click()`)
  const toggleMaster = () => evaluate('document.querySelector(\'button[data-tooltip="Auto-switch exploration pages"]\')?.click()')
  const storedOptions = () => evaluate('JSON.parse(localStorage.getItem(("eridion:display:" + (sessionStorage.getItem("eridion:display-slot") || "1") + ":daedalus-socket-options")) || "{}")')
  try {
    await setPolicy({})
    command('arrival')
    await waitFor(async () => (await rpc('getGoNavigationContext')).navigation.current?.name === 'Fixture Alpha')
    await goto(originalPage, previousQuery)
    const idle = await phase('idle')
    assert.deepEqual(Object.keys(idle.policy).sort(), ['galaxyMap', 'localAtlas'], 'the host publishes renderer capabilities only')
    assert.equal(idle.compact, true)
    assert.equal(idle.navigation.points, null)
    assert.equal(await evaluate('new URLSearchParams(location.search).get("system")'), 'fixture alpha', 'query was absent before charge')

    // Master switch off with the old launcher rules on: nothing navigates.
    await toggleMaster()
    await waitFor(async () => (await storedOptions()).explorationAutoSwitch === false)
    await setPolicy({ owner: true, allViewers: true, mapDuringFSD: true, charge: true, jump: true, restore: true })
    command('charge')
    await phase('charge')
    await new Promise(resolve => setTimeout(resolve, 1500))
    assert.equal(await evaluate('location.pathname'), originalPage, 'a charge navigated with Auto Switch off')
    command('jump')
    await phase('jump')
    command('arrival')
    await phase('idle')
    await new Promise(resolve => setTimeout(resolve, 1500))
    assert.equal(await evaluate('location.pathname'), originalPage, 'a jump or arrival navigated with Auto Switch off')
    await setPolicy({})
    await toggleMaster()
    await waitFor(async () => (await storedOptions()).explorationAutoSwitch === true)

    command('g4e-short-route')
    await waitFor(async () => (await rpc('getGoNavigation', {})).hops?.length > 1)
    const expectedRestoration = await evaluate('new URLSearchParams(location.search).get("system")')
    assert.equal(expectedRestoration, 'fixture alpha')
    command('charge')
    await phase('charge')
    await ready(map)
    await waitFor(() => evaluate('window.g4eCurrentFlight?.compact !== true && window.g4eCurrentFlight?.navigation?.galaxyRoute?.positions?.length > 1'))
    await screenshot('flight-charge-with-route')
    command('cancel-charge')
    await phase('idle')
    await ready(originalPage)
    await waitFor(() => evaluate('window.g4eCurrentFlight?.compact === true'))
    const restored = await evaluate('new URLSearchParams(location.search).get("system")')
    assert.equal(restored, expectedRestoration, JSON.stringify(await evaluate('window.g4eFlightUrls')))

    command('charge')
    const withRoute = await phase('charge')
    await ready(map)
    command('jump')
    assert.equal((await phase('jump')).navigation.episode, withRoute.navigation.episode)
    await ready(map)
    await screenshot('flight-hyperspace-with-route')
    command('arrival')
    await phase('idle')
    await ready(explorationRoute)

    command('clear-route')
    await waitForRoute(0)
    command('charge')
    const withoutRoute = await phase('charge')
    await ready(map)
    command('jump')
    const jumping = await phase('jump')
    assert.equal(jumping.navigation.episode, withoutRoute.navigation.episode)
    await ready(map)
    await screenshot('flight-hyperspace-without-route')
    command('arrival')
    await phase('idle')
    await ready(explorationRoute)

    command('charge')
    await phase('charge')
    await ready(map)
    await click('Route')
    await ready(route)
    // The player's choice holds until the next distinct event: the jump.
    await new Promise(resolve => setTimeout(resolve, 800))
    assert.equal(await evaluate('location.pathname'), route, 'a repeated charge update undid the manual page change')
    command('jump')
    await phase('jump')
    await ready(map)
    command('arrival')
    await phase('idle')
    await ready(explorationRoute)

    // Return After Jump off (a Terminal Settings preference, stored per display).
    await evaluate('(() => { const o = JSON.parse(localStorage.getItem(("eridion:display:" + (sessionStorage.getItem("eridion:display-slot") || "1") + ":daedalus-socket-options")) || "{}"); o.galaxyMapRestore = false; localStorage.setItem(("eridion:display:" + (sessionStorage.getItem("eridion:display-slot") || "1") + ":daedalus-socket-options"), JSON.stringify(o)) })()')
    await goto(route)
    command('jump')
    await phase('jump')
    await ready(map)
    command('arrival')
    await phase('idle')
    await ready(map)
    await click('Return to previous screen')
    await ready(route)

    command('cancel-charge')
    await waitFor(async () => (await rpc('getGoWorkspace')).parity?.status?.flags?.fsdCharging === false)
    await setPolicy({ galaxyMap: false, localAtlas: false })
    // 19 December (maintainer request): with the Galaxy Map off the display
    // leaves the map page (previously it stayed and showed "Map renderers
    // disabled") and Navigation no longer lists it; no atlas request is made.
    await c.call('Page.navigate', { url: host.url + map })
    await ready('/nav/map')
    await waitFor(() => evaluate('location.pathname === "/nav/map" && !Array.from(document.querySelectorAll("#secondaryNavigation button")).some(b => /Galaxy Map/i.test(b.textContent))'))
    assert.equal(await evaluate('window.g4e.calls.length'), 0)
    await goto(explorationPage)
    const disabled = await phase('idle')
    assert.equal(disabled.policy.galaxyMap, false)
    assert.equal(disabled.policy.localAtlas, false)
    command('charge')
    await phase('charge')
    // Map policy does not replace the established original fallback when both
    // renderers are disabled.
    await ready('/exploration/route')
    command('cancel-charge')
    await phase('idle')
    await ready(explorationPage)

    report.flight = {
      chargeWithPlottedRoute: true,
      hyperspaceAndArrivalWithPlottedRoute: true,
      cancelRestoresExactPageQuery: true,
      hyperspaceWithoutRoute: true,
      chargeAndJumpUseOneEpisode: true,
      arrivalRestores: true,
      manualNavigationRespectedUntilTheNextEvent: true,
      explicitReturnWhenAutoRestoreIsDisabled: true,
      autoSwitchOffIgnoresLauncherRules: true,
      hostPublishesCapabilitiesOnly: true,
      disabledMapLeavesThePageAndIssuesNoAtlasRequests: true,
      originalSwitchWithBothMapRenderersDisabled: true
    }
  } finally {
    await c.call('Page.removeScriptToEvaluateOnNewDocument', { identifier })
    await rpc('setGoCompanion', launcher.config)
    await evaluate(initialOptions === null
      ? 'window.localStorage.removeItem(("eridion:display:" + (sessionStorage.getItem("eridion:display-slot") || "1") + ":daedalus-socket-options"))'
      : `window.localStorage.setItem(("eridion:display:" + (sessionStorage.getItem("eridion:display-slot") || "1") + ":daedalus-socket-options"), ${JSON.stringify(initialOptions)})`)
  }
}

module.exports = { verifyFlightSwitch }
