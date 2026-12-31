// The Navigation Map and List as the canonical build stages them, run against
// a small stand-in for the native host (1.0.1, finding 4). React's hooks are
// replaced by the few lines below, so that the pages' own code decides.
const assert = require('node:assert/strict')
const { execFileSync } = require('node:child_process')
const fs = require('node:fs')
const Module = require('node:module')
const path = require('node:path')
const { test } = require('node:test')
const { transformSync } = require('next/dist/compiled/babel/core')
const { orbitalPage, routePlanPage, systemMapPanel } = require('../../scripts/build/g4c-view-patches.cjs')

const root = path.join(__dirname, '../..')
const pin = '06a69635623c5bfacff51785a33fbb5f09948c9d'
const pinned = file => execFileSync('git', ['show', pin + ':src/client/' + file], { cwd: root, encoding: 'utf8' }).replaceAll('\r\n', '\n')
const pages = {
  map: () => orbitalPage(pinned('pages/nav/map.js'), true),
  list: () => orbitalPage(pinned('pages/nav/list.js'), false),
  route: () => routePlanPage(pinned('pages/nav/route.js'))
}

function load (code, resolve) {
  const mod = new Module(path.join(root, 'staged.js'), module)
  mod.paths = module.paths
  mod.require = name => resolve(name) ?? require(name)
  mod._compile(transformSync(code, { babelrc: false, configFile: false, presets: [[require('next/dist/compiled/babel/preset-react'), { runtime: 'automatic' }]], plugins: [require('next/dist/compiled/babel/plugin-transform-modules-commonjs')] }).code, mod.id)
  return mod.exports
}

const body = (bodyId, name, more = {}) => ({ bodyId, name, ...more })

// The host answers from its own records. A reply describes the moment the
// question arrived; held replies are delivered later, as over a slow link.
function startHost () {
  const systems = {
    Alpha: { address: '1', objectsInSystem: [body('1', 'Alpha A'), body('2', 'Alpha A 1')] },
    Beta: { address: '2', objectsInSystem: [body('1', 'Beta A')] },
    Gamma: { address: '3', objectsInSystem: [body('1', 'Gamma A')] },
    Delta: { address: '4', objectsInSystem: [body('1', 'Delta A')] }
  }
  const host = {
    current: 'Alpha',
    systems,
    reads: [],
    held: null,
    offline: false,
    answer ({ name = host.current } = {}) {
      const known = Object.keys(systems).find(key => key.toLowerCase() === name.toLowerCase())
      if (!known) return { name, unknownSystem: true, objectsInSystem: [] }
      return structuredClone({ name: known, currentSystem: known === host.current, ...systems[known] })
    },
    send (name, message) {
      if (name === 'getNavRoute') return Promise.resolve({ route: [] })
      if (name !== 'getSystem') return Promise.resolve({})
      host.reads.push(message ?? {})
      if (host.offline) return Promise.reject(Error('Connection interrupted'))
      const reply = host.answer(message ?? undefined)
      if (!host.held) return Promise.resolve(reply)
      return new Promise((resolve, reject) => host.held.push({ message, deliver: () => resolve(reply), fail: () => reject(Error('Timed out')) }))
    },
    // Lookups that may reach a provider; everything else is a local read.
    lookups: () => host.reads.filter(({ name, useCache }) => useCache === false || (useCache === undefined && name)).length
  }
  return host
}

const settle = async () => { for (let i = 0; i < 5; i++) await new Promise(resolve => setImmediate(resolve)) }

async function open (page, host, query = {}) {
  const listeners = {}
  const socket = { connected: true, active: false, ready: true }
  const router = { isReady: true, query, pushed: 0, push (url) { router.pushed++; if (!url.pathname) router.query = JSON.parse(JSON.stringify(url.query)) } }
  const slots = []
  let at = 0
  let effects = []
  let drawing = false
  let stale = false
  let mounted = true
  let tree
  const slot = make => { if (slots.length === at) slots.push(make()); return slots[at++] }
  const changed = (before, after) => !before || !after || after.some((value, i) => !Object.is(value, before[i]))
  const react = {
    useState (initial) {
      const state = slot(() => ({ value: typeof initial === 'function' ? initial() : initial }))
      state.set ??= next => {
        const value = typeof next === 'function' ? next(state.value) : next
        if (Object.is(value, state.value)) return
        state.value = value
        draw()
      }
      return [state.value, state.set]
    },
    useRef: initial => slot(() => ({ current: initial })),
    useEffect (run, deps) {
      const effect = slot(() => ({}))
      if (changed(effect.deps, deps)) effects.push(() => { effect.stop?.(); effect.stop = run() })
      effect.deps = deps
    }
  }
  const component = name => ({ __esModule: true, default: Object.assign(() => null, { stub: name }) })
  const stubs = {
    react,
    'next/router': { useRouter: () => router },
    'lib/animate-table-effect': { __esModule: true, default: () => {} },
    'lib/socket': {
      useSocket: () => socket,
      sendEvent: host.send,
      eventListener (name, listener) {
        (listeners[name] ??= new Set()).add(listener)
        return () => listeners[name].delete(listener)
      }
    }
  }
  const resolve = name => {
    if (stubs[name]) return stubs[name]
    if (name === 'lib/system-view') return (stubs[name] = load(fs.readFileSync(path.join(root, 'scripts/build/system-view.js'), 'utf8'), resolve))
    if (name === 'lib/navigation-items') return (stubs[name] = load(pinned('lib/navigation-items.js'), () => undefined))
    if (name.startsWith('components/')) return (stubs[name] = component(name.split('/').pop()))
  }
  const Page = load(pages[page](), resolve).default
  function draw () {
    if (!mounted) return
    if (drawing) { stale = true; return }
    drawing = true
    do {
      stale = false
      at = 0
      effects = []
      tree = Page()
      for (const effect of effects) effect()
    } while (stale)
    drawing = false
  }
  const search = (name, node) => {
    if (Array.isArray(node)) return node.map(child => search(name, child)).find(Boolean)
    if (!node?.props) return undefined
    return node.type?.stub === name ? node.props : search(name, node.props.children)
  }
  const find = name => search(name, tree)
  const panel = () => find(page === 'map' ? 'navigation-system-map-panel' : 'navigation-list-panel')
  const display = {
    router,
    shown: () => panel().system?.name,
    system: () => panel().system,
    selected: () => find('navigation-inspector-panel').systemObject,
    select: object => panel().setSystemObject(object),
    rescan: () => panel().rescanSystem(),
    rescanning: () => panel().rescanInProgress,
    search: name => find('panel').search(name),
    exit: () => find('panel').exit,
    loading: () => find('layout').loader,
    tab: name => find('panel').navigation.find(item => item.name === name).url,
    async notice (name = 'g4aSurveyChanged') {
      for (const listener of [...listeners.syncMessage ?? []]) listener({ name })
      await settle()
    },
    async event (name, detail = {}) {
      for (const listener of [...listeners[name] ?? []]) listener(detail)
      await settle()
    },
    async connection (connected) {
      host.offline = !connected
      socket.connected = connected
      draw()
      await settle()
    },
    leave () { mounted = false; for (const { stop } of slots) stop?.() }
  }
  const before = globalThis.document
  globalThis.document = { querySelector: () => null }
  try { draw(); await settle() } finally { globalThis.document = before }
  return display
}

for (const page of ['map', 'list']) {
  test(page + ': a carrier arrival moves a display that follows the commander', async () => {
    const host = startHost()
    const display = await open(page, host)
    assert.equal(display.shown(), 'Alpha')
    display.select(display.system().objectsInSystem[1])
    // The host tells its displays that navigation changed; there is no
    // FSDJump or Location entry when a carrier takes a docked ship along.
    host.current = 'Beta'
    await display.notice()
    assert.equal(display.shown(), 'Beta')
    assert.equal(display.selected() ?? null, null, 'a body of the former system stays selected')
    assert.ok(!display.exit(), 'there is nothing to leave while following')
    assert.equal(host.lookups(), 0)
  })

  test(page + ': scans, mapping and completion appear without a reload', async () => {
    const host = startHost()
    const display = await open(page, host)
    display.select(display.system().objectsInSystem[1])
    host.systems.Alpha.objectsInSystem[1].mapped = true
    host.systems.Alpha.objectsInSystem.push(body('3', 'Alpha A 2'))
    host.systems.Alpha.scanPercentComplete = 100
    await display.notice()
    assert.equal(display.system().objectsInSystem.length, 3)
    assert.equal(display.system().scanPercentComplete, 100)
    assert.equal(display.selected()?.mapped, true, 'the inspector shows the former record')
    assert.equal(host.lookups(), 0)
  })

  test(page + ': an automatic lookup of the host appears without a reload', async () => {
    const host = startHost()
    const display = await open(page, host)
    host.systems.Alpha.objectsInSystem.push(body('4', 'Alpha B'))
    await display.notice('g4cRouteEnriched')
    assert.equal(display.system().objectsInSystem.length, 3)
    assert.equal(host.lookups(), 0)
  })

  test(page + ': other notices cause no read', async () => {
    const host = startHost()
    const display = await open(page, host)
    const reads = host.reads.length
    await display.notice('g4bMaterialsChanged')
    assert.equal(host.reads.length, reads)
  })

  test(page + ': a system under inspection stays while the commander travels', async () => {
    const host = startHost()
    const display = await open(page, host, { system: 'gamma' })
    assert.equal(display.shown(), 'Gamma')
    assert.ok(display.exit(), 'there is no way back to the current system')
    host.current = 'Beta'
    await display.notice()
    await display.event('newLogEntry', { event: 'FSDJump' })
    assert.equal(display.shown(), 'Gamma')
    await display.exit()()
    await settle()
    assert.equal(display.shown(), 'Beta')
    assert.ok(!display.exit())
    host.current = 'Alpha'
    await display.notice()
    assert.equal(display.shown(), 'Alpha')
    assert.equal(host.lookups(), 0)
  })

  test(page + ': arriving in the inspected system is following from then on', async () => {
    const host = startHost()
    const display = await open(page, host, { system: 'beta' })
    host.current = 'Beta'
    await display.notice()
    assert.equal(display.shown(), 'Beta')
    assert.ok(!display.exit())
    host.current = 'Gamma'
    await display.notice()
    assert.equal(display.shown(), 'Gamma')
  })

  test(page + ': a page opened again follows, or inspects, as the last one did', async () => {
    const host = startHost()
    const first = await open(page, host)
    assert.equal(first.router.query.system, 'alpha')
    const { query } = first.tab(page === 'map' ? 'List' : 'Map')
    first.leave()
    host.current = 'Beta'
    assert.equal((await open(page, host, query)).shown(), 'Beta')

    const inspecting = await open(page, host, { system: 'gamma' })
    const inspected = inspecting.tab(page === 'map' ? 'List' : 'Map').query
    inspecting.leave()
    host.current = 'Delta'
    assert.equal((await open(page, host, inspected)).shown(), 'Gamma')
  })

  test(page + ': many notices during one read cause one further read', async () => {
    const host = startHost()
    const display = await open(page, host)
    const reads = host.reads.length
    host.held = []
    for (const [i, current] of ['Beta', 'Gamma', 'Delta'].entries()) {
      host.current = current
      host.systems.Delta.scanPercentComplete = i
      await display.notice()
    }
    assert.equal(host.reads.length, reads + 1)
    // The first answer was written before the later arrivals.
    host.held.shift().deliver()
    await settle()
    assert.equal(host.reads.length, reads + 2)
    host.held.shift().deliver()
    await settle()
    assert.equal(display.shown(), 'Delta')
    assert.equal(display.system().scanPercentComplete, 2)
    assert.equal(host.held.length, 0)
  })

  test(page + ': a delayed answer never brings an older system back', async () => {
    const host = startHost()
    const display = await open(page, host, { system: 'gamma' })
    host.held = []
    const searches = [display.search('delta'), display.search('beta')]
    await settle()
    const [older, newer] = host.held.splice(0)
    newer.deliver()
    await settle()
    assert.equal(display.shown(), 'Beta')
    older.deliver()
    await settle()
    assert.equal(display.shown(), 'Beta')
    // Leaving wins over a search and a read that are still on their way.
    const last = display.search('gamma')
    await display.notice()
    const waiting = host.held.splice(0)
    host.held = null
    await display.exit()()
    await settle()
    assert.equal(display.shown(), 'Alpha')
    for (const { deliver } of waiting) deliver()
    await Promise.all([...searches, last])
    await settle()
    assert.equal(display.shown(), 'Alpha')
    assert.ok(!display.exit())
  })

  test(page + ': a lost connection keeps the view and the next one refreshes it', async () => {
    const host = startHost()
    const display = await open(page, host, { system: 'gamma' })
    await display.search('beta')
    await settle()
    // The router may not have taken over the new address yet.
    display.router.query = { system: 'gamma' }
    await display.connection(false)
    await display.notice()
    assert.equal(display.shown(), 'Beta')
    host.systems.Beta.objectsInSystem.push(body('2', 'Beta A 1'))
    await display.connection(true)
    assert.equal(display.shown(), 'Beta', 'the address the page was opened with came back')
    assert.equal(display.system().objectsInSystem.length, 2)
  })

  test(page + ': only a search or a rescan may ask a provider', async () => {
    const host = startHost()
    const display = await open(page, host)
    for (const event of ['Location', 'FSDJump', 'Scan', 'FSSDiscoveryScan', 'FSSAllBodiesFound', 'SAASignalsFound', 'FSSBodySignals']) await display.event('newLogEntry', { event })
    await display.notice()
    await display.event('g4cSystemChanged', { name: 'Alpha' })
    await display.event('goCommunityChanged')
    assert.equal(host.lookups(), 0)
    await display.search('beta')
    assert.equal(host.lookups(), 1)
  })

  test(page + ': withdrawn consent is shown and the inspection kept', async () => {
    const host = startHost()
    const display = await open(page, host, { system: 'gamma' })
    const { Gamma } = host.systems
    delete host.systems.Gamma
    await display.event('goCommunityChanged')
    assert.equal(display.system().unknownSystem, true)
    host.systems.Gamma = Gamma
    await display.event('goCommunityChanged')
    assert.equal(display.shown(), 'Gamma')
    assert.ok(display.exit())
  })

  test(page + ': a link to a body selects it, and an unknown body does not block the page', async () => {
    const host = startHost()
    const display = await open(page, host, { system: 'alpha', selected: 'alpha a 1' })
    assert.equal(display.loading(), false)
    assert.equal(display.selected()?.bodyId, '2')
    assert.equal(display.router.query.selected, 'alpha a 1')
    const other = await open(page, host, { system: 'alpha', selected: 'alpha z' })
    assert.equal(other.loading(), false)
    assert.equal(other.shown(), 'Alpha')
  })

  test(page + ': a refresh that changes neither system nor selection leaves the address alone', async () => {
    const host = startHost()
    const display = await open(page, host)
    const { pushed } = display.router
    host.systems.Alpha.objectsInSystem.push(body('3', 'Alpha A 2'))
    await display.notice()
    assert.equal(display.router.pushed, pushed)
  })

  test(page + ': a page that was left shows and reads nothing', async () => {
    const host = startHost()
    const display = await open(page, host)
    display.leave()
    const reads = host.reads.length
    await display.notice()
    await display.event('g4cSystemChanged', { name: 'Alpha' })
    assert.equal(host.reads.length, reads)
  })
}

test('map: a rescan shows the newest record and always ends', async () => {
  const host = startHost()
  const display = await open('map', host)
  host.held = []
  let rescan = display.rescan()
  await settle()
  assert.equal(display.rescanning(), true)
  assert.equal(host.lookups(), 1)
  const lookup = host.held.shift()
  host.held = null
  // A scan arrives after the provider's answer was written.
  host.systems.Alpha.objectsInSystem.push(body('3', 'Alpha A 2'))
  lookup.deliver()
  await rescan
  await settle()
  assert.equal(display.system().objectsInSystem.length, 3)
  assert.equal(display.rescanning(), false)

  host.held = []
  rescan = display.rescan()
  await settle()
  host.held.shift().fail()
  host.held = null
  await rescan
  await settle()
  assert.equal(display.rescanning(), false)
  assert.equal(display.shown(), 'Alpha')
})

test('route: the Map tab follows after the Route page saw the commander move', async () => {
  const host = startHost()
  const route = await open('route', host)
  const { query } = route.tab('Map')
  route.leave()
  host.current = 'Beta'
  assert.equal((await open('map', host, query)).shown(), 'Beta')
  // An inspected system stays one.
  const inspected = await open('route', host, { system: 'gamma' })
  assert.equal((await open('map', host, inspected.tab('Map').query)).shown(), 'Gamma')
})

test('the map names the journal, not EDSM, as the source of its scan progress', () => {
  const panel = systemMapPanel(pinned('components/panels/nav/navigation-system-map-panel.js'))
  assert.match(panel, /SCAN \{system\?\.scanPercentComplete\}%/)
  assert.doesNotMatch(panel, /EDSM \{/)
})

test('the canonical build stages the shared view with all pages that use it', () => {
  const preview = fs.readFileSync(path.join(root, 'scripts/build/g4a-preview.cjs'), 'utf8')
  assert.match(preview, /copyFile\(path\.join\(__dirname, 'system-view\.js'\), path\.join\(path\.dirname\(socket\), 'system-view\.js'\)\)/)
  for (const [file, patch] of [['pages/nav/map.js', 'source => orbitalPage(source, true)'], ['pages/nav/list.js', 'source => orbitalPage(source, false)'], ['pages/nav/route.js', 'routePlanPage'], ['components/panels/nav/navigation-system-map-panel.js', 'systemMapPanel']]) {
    assert.ok(preview.includes(`['${file}', ${patch}]`), file)
  }
})
