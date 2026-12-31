const assert = require('node:assert/strict')
const { execFileSync } = require('node:child_process')
const { EventEmitter } = require('node:events')
const path = require('node:path')
const { readFileSync } = require('node:fs')
const Module = require('node:module')
const { test } = require('node:test')
const { transformSync } = require('next/dist/compiled/babel/core')
const { extendFlightSwitch } = require('../../scripts/build/g4e-flight-stage.cjs')

const work = path.join(__dirname, '../..')
const source = path.join(work, 'scripts/build/g4e-flight.js')
const mod = new Module(source, module)
mod._compile(transformSync(readFileSync(source, 'utf8'), {
  babelrc: false,
  configFile: false,
  plugins: [require('next/dist/compiled/babel/plugin-transform-modules-commonjs')]
}).code, source)
const { createFlightSwitch } = mod.exports

// G4I final refinement (maintainer specification on PR #43): one terminal
// state machine replaces the original socket rules and the earlier flight
// switch. These tests replace the previous expectations, which encoded the
// old behaviour (switch to System on arrival, map only via the flight
// context, actions only from /exploration pages).
const mapPath = '/nav/galaxy'
const route = '/exploration/route'
const system = '/exploration/system'
const bio = '/exploration/biologicals'
const on = (more = {}) => ({ autoSwitch: true, mapDuringFSD: false, restore: true, ...more })
const policy = { galaxyMap: true, localAtlas: true }
const frame = (mode, episode = 'e1', more = {}) => ({ navigation: { fresh: true, mode, episode: mode === 'idle' ? '' : episode, ...more }, policy })
const status = (flags, flags2 = 0) => ({ _changedFile: 'Status', Status: { Flags: flags, Flags2: flags2 } })
const HYPER = [131072 | 16777216, 524288]
const SUPERCRUISE_CHARGE = [131072 | 16777216, 0]
const TRANSIT = [1073741824 | 16777216, 0]
const IDLE = [16777216, 0]
const log = (event, more = {}) => ({ event, ...more })
const tick = () => new Promise(resolve => setImmediate(resolve))

function fixture (initial = '/ship/status', preferences = on(), lookupBio, visible) {
  const pushed = []
  const clock = { now: 50000 }
  const router = {
    asPath: initial,
    events: new EventEmitter(),
    push (next) {
      pushed.push(next)
      this.move(next)
      return Promise.resolve(true)
    },
    move (next) {
      this.events.emit('routeChangeStart', next)
      this.asPath = next
    }
  }
  const prefs = { ...preferences }
  const sw = createFlightSwitch(router, () => {}, () => {}, () => clock.now, () => prefs, { lookupBio, visible })
  sw.open()
  sw.event('gameStateChange', status(...IDLE))
  return { sw, router, pushed, clock, prefs }
}

test('Auto Switch on, map off: charge, jump and transit show Route; arrival stays; the first live Scan shows System', () => {
  const { sw, pushed, router } = fixture('/ship/status')
  sw.event('gameStateChange', status(...HYPER))
  assert.deepEqual(pushed, [route], 'hyperspace charging shows Route from any gameplay page')
  sw.accept(frame('charge'))
  sw.event('gameStateChange', status(...HYPER))
  assert.deepEqual(pushed, [route], 'repeated Status and the flight context do not navigate again')
  sw.event('newLogEntry', log('StartJump', { JumpType: 'Hyperspace' }))
  sw.event('gameStateChange', status(...TRANSIT))
  sw.accept(frame('jump'))
  assert.deepEqual(pushed, [route])
  sw.event('newLogEntry', log('FSDJump', { systemAddress: '42' }))
  sw.accept(frame('idle'))
  sw.event('gameStateChange', status(...IDLE))
  assert.equal(router.asPath, route, 'arrival stays on Route')
  sw.event('newLogEntry', log('FSSDiscoveryScan', { systemAddress: '42' }))
  sw.event('newLogEntry', log('Scan', { systemAddress: '41', scanType: 'AutoScan', bodyId: '0' }))
  assert.equal(router.asPath, route, 'a discovery scan or another system\'s Scan is not a body Scan of the arrival')
  sw.event('newLogEntry', log('Scan', { systemAddress: '42', scanType: 'AutoScan', bodyId: '0' }))
  assert.deepEqual(pushed, [route, system])
  sw.event('newLogEntry', log('Scan', { systemAddress: '42', scanType: 'Detailed', bodyId: '3' }))
  assert.deepEqual(pushed, [route, system], 'only the first Scan after arrival navigates')
})

test('supercruise charging is not a jump; a cancelled hyperspace charge returns to the previous page', () => {
  const { sw, pushed, router } = fixture('/ship/status')
  sw.event('gameStateChange', status(...SUPERCRUISE_CHARGE))
  sw.event('gameStateChange', status(...IDLE))
  assert.deepEqual(pushed, [])
  sw.event('gameStateChange', status(...HYPER))
  sw.accept(frame('charge'))
  sw.event('gameStateChange', status(...IDLE))
  sw.accept(frame('idle'))
  assert.deepEqual(pushed, [route, '/ship/status'])
  // A later charge opens a new episode.
  sw.accept(frame('charge', 'e2'))
  assert.equal(router.asPath, route)
})

test('a cancelled charge after a manual page change stays where the player went', () => {
  const { sw, pushed, router } = fixture('/ship/status')
  sw.accept(frame('charge'))
  router.move('/eng/engineers')
  sw.accept(frame('idle'))
  assert.deepEqual(pushed, [route])
  assert.equal(router.asPath, '/eng/engineers')
})

test('manual navigation is respected between distinct events', () => {
  const { sw, pushed, router } = fixture('/ship/status')
  sw.accept(frame('charge'))
  router.move('/cmdr/overview')
  sw.event('gameStateChange', status(...HYPER))
  assert.equal(router.asPath, '/cmdr/overview', 'a repeated charge update does not undo the player\'s choice')
  sw.event('newLogEntry', log('StartJump', { JumpType: 'Hyperspace' }))
  assert.equal(router.asPath, route, 'the jump start is a distinct event')
  sw.event('newLogEntry', log('FSDJump', { systemAddress: '7' }))
  router.move('/trade/commodities')
  sw.event('newLogEntry', log('Scan', { systemAddress: '7', scanType: 'AutoScan', bodyId: '0' }))
  assert.deepEqual(pushed, [route, route, system])
})

test('approach with biological signals shows Biologicals, later signals re-evaluate, leaving shows System', async () => {
  const { sw, router, pushed } = fixture('/exploration/system')
  sw.event('newLogEntry', log('ApproachBody', { systemAddress: '9', bodyId: '4', bioSignals: 0 }))
  await tick()
  assert.equal(router.asPath, '/exploration/system', 'a body without biological signals does not open Biologicals')
  sw.event('newLogEntry', log('LeaveBody', { systemAddress: '9', bodyId: '4' }))
  assert.deepEqual(pushed, [], 'leaving a body without biology does not navigate')
  sw.event('newLogEntry', log('ApproachBody', { systemAddress: '9', bodyId: '5', bioSignals: 3 }))
  await tick()
  assert.equal(router.asPath, bio)
  sw.event('newLogEntry', log('LeaveBody', { systemAddress: '9', bodyId: '5' }))
  assert.equal(router.asPath, system)
  // Signals reported after the approach.
  sw.event('newLogEntry', log('ApproachBody', { systemAddress: '9', bodyId: '6' }))
  await tick()
  sw.event('newLogEntry', log('SAASignalsFound', { systemAddress: '9', bodyId: '7', bioSignals: 2 }))
  assert.equal(router.asPath, system, 'signals of another body do not count')
  sw.event('newLogEntry', log('SAASignalsFound', { systemAddress: '9', bodyId: '6', bioSignals: 2 }))
  assert.equal(router.asPath, bio)
})

test('signal counts the journal lacks come from the System page data', async () => {
  const asked = []
  const { sw, router } = fixture('/ship/status', on(), async (s, b) => { asked.push([s, b]); return b === '8' })
  sw.event('newLogEntry', log('ApproachBody', { systemAddress: '9', bodyId: '8' }))
  await tick()
  assert.equal(router.asPath, bio)
  assert.deepEqual(asked, [['9', '8']])
})

test('Show Map During FSD: the map replaces Route; Return After Jump decides the arrival', () => {
  for (const restore of [true, false]) {
    const { sw, router, pushed } = fixture('/ship/status', on({ mapDuringFSD: true, restore }))
    sw.accept(frame('charge'))
    assert.equal(router.asPath, mapPath)
    sw.event('newLogEntry', log('StartJump', { JumpType: 'Hyperspace' }))
    sw.event('newLogEntry', log('FSDJump', { systemAddress: '5' }))
    assert.equal(router.asPath, restore ? route : mapPath)
    sw.event('newLogEntry', log('Scan', { systemAddress: '5', scanType: 'AutoScan', bodyId: '0' }))
    assert.equal(router.asPath, system, 'the next exploration change leaves the map')
    assert.deepEqual(pushed, restore ? [mapPath, route, system] : [mapPath, system])
  }
  const disabled = fixture('/ship/status', on({ mapDuringFSD: true }))
  disabled.sw.accept({ ...frame('charge'), policy: { galaxyMap: false, localAtlas: false } })
  assert.equal(disabled.router.asPath, route, 'without map renderers the Route page is used')
  // 19 December (maintainer request): with Enable Galaxy Map off the map
  // never opens, even when the detailed local atlas flag is still set.
  const off = fixture('/ship/status', on({ mapDuringFSD: true }))
  off.sw.accept({ ...frame('charge'), policy: { galaxyMap: false, localAtlas: true } })
  assert.equal(off.router.asPath, route, 'the Galaxy Map is off')
})

// 19 December: the availability helper used by Navigation, the galaxy page
// and Terminal Settings (lib/g4j-galaxy).
test('Galaxy Map availability follows the host policy and recognises its subpage', () => {
  const file = path.join(work, 'scripts/build/g4j/galaxy.js')
  const galaxy = new Module(file, module)
  galaxy.require = name => name === 'lib/socket' ? { eventListener: () => () => {}, getFlightNavigationContext: () => null } : name === 'react' ? { useEffect () {}, useState: v => [v, () => {}] } : require(name)
  galaxy._compile(transformSync(readFileSync(file, 'utf8'), { babelrc: false, configFile: false, plugins: [require('next/dist/compiled/babel/plugin-transform-modules-commonjs')] }).code, file)
  const { galaxyAvailable, isGalaxyItem } = galaxy.exports
  assert.equal(galaxyAvailable(null), true, 'unknown until the first context: nothing hidden on a guess')
  assert.equal(galaxyAvailable({ policy: { galaxyMap: true } }), true)
  assert.equal(galaxyAvailable({ policy: { galaxyMap: false, localAtlas: true } }), false)
  assert.equal(isGalaxyItem({ url: '/nav/galaxy' }), true)
  assert.equal(isGalaxyItem({ url: { pathname: '/nav/galaxy', query: {} } }), true)
  assert.equal(isGalaxyItem({ url: { pathname: '/nav/map' } }), false)
  assert.equal(isGalaxyItem({ type: 'SEARCH' }), false)
})

// 16 December: a section this display hides is never opened automatically;
// the display stays on its current page. Visible sections still switch.
test('hidden sections: automatic switching stays on the current page', () => {
  const hiddenSections = ['/exploration', '/nav']
  const visible = path => !hiddenSections.includes('/' + path.split('/')[1])
  const { sw, router, pushed } = fixture('/ship/status', on({ mapDuringFSD: true }), undefined, visible)
  sw.event('gameStateChange', status(...HYPER))
  sw.accept(frame('charge'))
  sw.event('newLogEntry', log('StartJump', { JumpType: 'Hyperspace' }))
  sw.event('newLogEntry', log('FSDJump', { systemAddress: '7' }))
  sw.event('newLogEntry', log('Scan', { systemAddress: '7', scanType: 'AutoScan', bodyId: '0' }))
  assert.deepEqual(pushed, [], 'neither the map, Route nor System is opened while hidden')
  assert.equal(router.asPath, '/ship/status')
  // Exploration visible again, Navigation still hidden: Route instead of the map.
  hiddenSections.splice(0, 1)
  sw.accept(frame('charge', 'e2'))
  assert.equal(router.asPath, '/ship/status', 'the map stays closed while Navigation is hidden')
  const second = fixture('/ship/status', on({ mapDuringFSD: false }), undefined, path => !path.startsWith('/nav'))
  second.sw.event('gameStateChange', status(...HYPER))
  assert.deepEqual(second.pushed, [route], 'a visible section still switches')
})

test('Auto Switch off: no event navigates; turning it off mid-flight ends the episode', async () => {
  const off = fixture('/ship/status', on({ autoSwitch: false, mapDuringFSD: true }))
  off.sw.event('gameStateChange', status(...HYPER))
  off.sw.accept(frame('charge'))
  off.sw.event('newLogEntry', log('StartJump', { JumpType: 'Hyperspace' }))
  off.sw.accept(frame('jump'))
  off.sw.event('newLogEntry', log('FSDJump', { systemAddress: '1' }))
  off.sw.event('newLogEntry', log('Scan', { systemAddress: '1', scanType: 'AutoScan', bodyId: '0' }))
  off.sw.event('newLogEntry', log('ApproachBody', { systemAddress: '1', bodyId: '2', bioSignals: 4 }))
  await tick()
  off.sw.event('newLogEntry', log('LeaveBody', { systemAddress: '1', bodyId: '2' }))
  assert.deepEqual(off.pushed, [])
  const mid = fixture('/ship/status')
  mid.sw.accept(frame('charge'))
  mid.prefs.autoSwitch = false
  mid.sw.refresh()
  mid.sw.event('newLogEntry', log('FSDJump', { systemAddress: '3' }))
  mid.sw.event('newLogEntry', log('Scan', { systemAddress: '3', scanType: 'AutoScan', bodyId: '0' }))
  assert.deepEqual(mid.pushed, [route])
})

test('a login Location, a reconnect and a new commander never navigate or replay', () => {
  const { sw, pushed } = fixture('/ship/status')
  sw.event('newLogEntry', log('Location', { systemAddress: '2' }))
  sw.event('newLogEntry', log('Scan', { systemAddress: '2', scanType: 'AutoScan', bodyId: '0' }))
  assert.deepEqual(pushed, [], 'a Scan without a witnessed arrival does not navigate')
  sw.accept(frame('jump'))
  sw.resetAccount()
  sw.event('newLogEntry', log('Scan', { systemAddress: '2', scanType: 'AutoScan', bodyId: '0' }))
  sw.close()
  sw.open()
  sw.event('gameStateChange', status(...TRANSIT))
  assert.deepEqual(pushed, [route], 'the first Status after a reconnect is a baseline, not a transition')
})

test('the launcher and unknown pages are never navigated', () => {
  const { sw, pushed } = fixture('/launcher')
  sw.accept(frame('charge'))
  assert.deepEqual(pushed, [])
})

test('the pinned socket staging replaces the original rules with the state machine', () => {
  const original = execFileSync('git', ['show', '06a69635623c5bfacff51785a33fbb5f09948c9d:src/client/lib/socket.js'], { cwd: work, encoding: 'utf8' })
  const staged = extendFlightSwitch(original)
  assert.ok(!staged.includes("Router.push('/exploration"), 'no original rule navigates')
  assert.ok(!staged.includes("path.startsWith('/exploration')"), 'the /exploration-only restriction is gone')
  assert.equal(staged.match(/galaxyFlight\.event\(name, message\)/g).length, 1)
  assert.ok(staged.includes("'audioEnabled', 'galaxyMapDuringFSD', 'galaxyMapRestore']"))
  assert.ok(staged.includes('autoSwitch: socketOptions.explorationAutoSwitch === true'))
  assert.ok(staged.includes('galaxyFlight.refresh()'))
  assert.ok(staged.includes("sendEvent('getGoNavigationContext', { flightOnly: compact }"))
  assert.ok(staged.includes("sendEvent('getExplorationSystem'"))
})

test('the socket staging accepts a CRLF checkout', () => {
  const original = execFileSync('git', ['show', '06a69635623c5bfacff51785a33fbb5f09948c9d:src/client/lib/socket.js'], { cwd: work, encoding: 'utf8' })
  const crlf = extendFlightSwitch(original.replaceAll('\r\n', '\n').replaceAll('\n', '\r\n'))
  assert.equal(crlf, extendFlightSwitch(original))
})
