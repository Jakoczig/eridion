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
  const config = { ...launcher.config, mapDuringFSD: true, galaxyMap: true, localAtlas: true, owner: true, restore: true }
  const setPolicy = options => rpc('setGoCompanion', { ...config, ...options })
  const initialOptions = await evaluate('window.localStorage.getItem("daedalus-socket-options")')
  const { identifier } = await c.call('Page.addScriptToEvaluateOnNewDocument', {
    source: `if (location.origin === ${JSON.stringify(host.url)}) {
      const options = JSON.parse(localStorage.getItem('daedalus-socket-options') || '{}')
      localStorage.setItem('daedalus-socket-options', JSON.stringify({ ...options, explorationAutoSwitch: true }))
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
  const waitForRoute = length => waitFor(async () => {
    const navigation = await rpc('getGoNavigation', {})
    return (navigation.hops || []).length === length
  })
  const click = text => evaluate(`Array.from(document.querySelectorAll('button')).find(button => button.textContent.trim() === ${JSON.stringify(text)})?.click()`)
  try {
    await setPolicy({})
    command('arrival')
    await waitFor(async () => (await rpc('getGoNavigationContext')).navigation.current?.name === 'Fixture Alpha')
    await goto(originalPage, previousQuery)
    const idle = await phase('idle')
    assert.equal(idle.policy.mapDuringFSD, true)
    assert.equal(idle.compact, true)
    assert.equal(idle.navigation.points, null)
    assert.equal(await evaluate('new URLSearchParams(location.search).get("system")'), 'fixture alpha', 'query was absent before charge')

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
    await ready(originalPage)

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
    await ready(originalPage)

    command('charge')
    await phase('charge')
    await ready(map)
    await click('Route')
    await ready(route)
    command('jump')
    await phase('jump')
    await ready(route)
    command('arrival')
    await phase('idle')
    assert.equal(await evaluate('location.pathname'), route)

    await setPolicy({ restore: false })
    await waitFor(() => evaluate('window.g4eCurrentFlight?.policy?.restore === false'))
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
    await goto(map)
    await waitFor(() => evaluate('document.querySelector("[data-g4e-galaxy] .go-galaxy")?.innerText.includes("Map renderers disabled")'))
    assert.equal(await evaluate('window.g4e.calls.length'), 0)
    await goto(explorationPage)
    const disabled = await phase('idle')
    assert.equal(disabled.policy.galaxyMap, false)
    assert.equal(disabled.policy.localAtlas, false)
    // Wait for the original client to see a fresh arrival and complete its
    // cooldown. The navigation context can arrive before the legacy event.
    const cooldown = 'JSON.parse(sessionStorage.getItem("daedalus-autoswitch-state"))?.cooldown || 0'
    const previousCooldown = await evaluate(cooldown)
    command('arrival')
    await waitFor(() => evaluate('(' + cooldown + ') > ' + (previousCooldown || 0)))
    await waitFor(() => evaluate('Date.now() - (' + cooldown + ') >= 5000'))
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
      manualNavigationStaysAcrossJumpAndArrival: true,
      explicitReturnWhenAutoRestoreIsDisabled: true,
      disabledRenderersIssueNoAtlasRequests: true,
      originalSwitchWithBothMapRenderersDisabled: true
    }
  } finally {
    await c.call('Page.removeScriptToEvaluateOnNewDocument', { identifier })
    await rpc('setGoCompanion', launcher.config)
    await evaluate(initialOptions === null
      ? 'window.localStorage.removeItem("daedalus-socket-options")'
      : `window.localStorage.setItem("daedalus-socket-options", ${JSON.stringify(initialOptions)})`)
  }
}

module.exports = { verifyFlightSwitch }
