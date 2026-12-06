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

const mapPath = '/nav/galaxy'
const previous = '/exploration/system?system=Fixture%20Alpha'
// G4I consolidated item 1 (maintainer mandate, PR #43): automatic navigation
// is decided by the terminal's own preferences, no longer by the host
// policy. The host policy carries renderer capabilities only; the inputs
// these tests used to vary in the policy (selected, mapDuringFSD, restore)
// are now this display's preferences. The expected navigation is unchanged.
const policy = { galaxyMap: true, localAtlas: true }
const enabled = () => ({ autoSwitch: true, mapDuringFSD: true, restore: true })
const flightFrame = (mode, options = {}) => ({
  navigation: { fresh: true, mode, episode: mode === 'idle' ? '' : 'first', ...options.navigation },
  policy: { ...policy, ...options.policy }
})
const status = { _changedFile: 'Status' }
const hyperspace = { event: 'StartJump', JumpType: 'Hyperspace' }
const arrived = { event: 'FSDJump' }

function fixture (initial = previous, preferences = enabled()) {
  const next = []
  const frames = []
  const clock = { now: 50000 }
  const calls = { reset: 0 }
  const router = {
    asPath: initial,
    events: new EventEmitter(),
    replace (nextPath) {
      next.push(nextPath)
      this.move(nextPath)
      return Promise.resolve(true)
    },
    move (nextPath) {
      this.events.emit('routeChangeStart', nextPath)
      this.asPath = nextPath
    }
  }
  const controller = createFlightSwitch(router, message => frames.push(message), () => { calls.reset++ }, () => clock.now, () => preferences)
  controller.open()
  return { controller, router, next, frames, clock, calls, preferences }
}

test('the canonical socket owns one map episode through charge, hyperspace, and arrival without needing a route', () => {
  const { controller, router, next, frames, clock, calls } = fixture()
  controller.accept(flightFrame('idle'))
  assert.equal(controller.claims('gameStateChange', status), true)
  assert.equal(controller.claims('newLogEntry', hyperspace), true)
  assert.equal(controller.claims('newLogEntry', arrived), false)
  const charge = flightFrame('charge', { navigation: { current: { name: 'Fixture' }, points: [] } })
  controller.accept(charge)
  assert.equal(controller.getContext(), charge)
  assert.equal(controller.canReturn(), true)
  assert.equal(controller.inManagedFlight(), true)
  controller.accept(flightFrame('jump'))
  controller.accept(flightFrame('jump', { navigation: { points: [{ name: 'New Route' }] } }))
  assert.deepEqual(next, [mapPath])
  assert.equal(calls.reset, 1)
  assert.equal(router.asPath, mapPath)
  controller.accept(flightFrame('idle'))
  assert.deepEqual(next, [mapPath, previous])
  assert.equal(controller.claims('newLogEntry', arrived), true)
  clock.now += 3001
  assert.equal(controller.claims('newLogEntry', arrived), false)
  assert.equal(controller.claims('newLogEntry', { event: 'ApproachBody' }), false)
  assert.equal(controller.inManagedFlight(), false)
  assert.equal(controller.canReturn(), false)
  assert.equal(frames.length, 5)
})

test('charge cancellation restores the original screen and journal-first hyperspace can open a later episode with a plotted route', () => {
  const { controller, next } = fixture('/nav/route')
  controller.accept(flightFrame('charge'))
  controller.accept(flightFrame('idle'))
  controller.accept(flightFrame('jump', { navigation: { episode: 'second', points: [{ name: 'A' }, { name: 'B' }] } }))
  controller.accept(flightFrame('idle'))
  assert.deepEqual(next, [mapPath, '/nav/route', mapPath, '/nav/route'])
})

test('manual navigation wins throughout the managed episode and an explicit return survives disabled automatic restoration', () => {
  const { controller, router, next, preferences } = fixture('/ship/status')
  controller.accept(flightFrame('charge'))
  router.move('/exploration/system')
  controller.accept(flightFrame('jump'))
  assert.equal(controller.inManagedFlight(), true)
  controller.accept(flightFrame('idle'))
  assert.deepEqual(next, [mapPath])
  assert.equal(router.asPath, '/exploration/system')

  preferences.restore = false
  controller.accept(flightFrame('jump', { navigation: { episode: 'second' } }))
  controller.accept(flightFrame('idle'))
  assert.equal(router.asPath, mapPath)
  assert.equal(controller.canReturn(), true)
  controller.returnToPrevious()
  assert.equal(router.asPath, '/exploration/system')
  assert.equal(controller.canReturn(), false)
})

test('renderer settings, terminal preferences, verified context, and a dashboard route are independently required', () => {
  const off = [
    [{ ...enabled(), autoSwitch: false }, {}],
    [{ ...enabled(), mapDuringFSD: false }, {}],
    [enabled(), { policy: { galaxyMap: false, localAtlas: false } }]
  ]
  for (const [preferences, options] of off) {
    const { controller, next } = fixture(previous, preferences)
    controller.accept(flightFrame('charge', options))
    assert.deepEqual(next, [])
    assert.equal(controller.claims('gameStateChange', status), false)
    assert.equal(controller.claims('newLogEntry', hyperspace), false)
  }
  const stale = fixture()
  stale.controller.accept(flightFrame('charge', { navigation: { fresh: false } }))
  assert.deepEqual(stale.next, [])
  const launcher = fixture('/launcher')
  launcher.controller.accept(flightFrame('jump'))
  assert.deepEqual(launcher.next, [])
  const localOnly = fixture()
  localOnly.controller.accept(flightFrame('charge', { policy: { galaxyMap: false } }))
  assert.deepEqual(localOnly.next, [mapPath])
  localOnly.controller.accept(flightFrame('jump', { policy: { galaxyMap: false, localAtlas: false } }))
  assert.deepEqual(localOnly.next, [mapPath, previous])
})

test('disconnect clears the shared context and blocks reopening that episode, a new account clears the block', () => {
  const { controller, next, router } = fixture()
  controller.accept(flightFrame('jump'))
  controller.close()
  assert.equal(controller.getContext(), null)
  assert.equal(router.events.listenerCount('routeChangeStart'), 0)
  controller.open()
  controller.accept(flightFrame('jump'))
  assert.deepEqual(next, [mapPath, previous])
  controller.resetAccount()
  controller.accept(flightFrame('jump'))
  assert.deepEqual(next, [mapPath, previous, mapPath])
})

test('the pinned socket staging preserves the old hooks and adds one authenticated, pushed navigation context', () => {
  const original = execFileSync('git', ['show', '06a69635623c5bfacff51785a33fbb5f09948c9d:src/client/lib/socket.js'], { cwd: work, encoding: 'utf8' })
  const staged = extendFlightSwitch(original)
  for (const destination of ['/exploration/route', '/exploration/system', '/exploration/biologicals']) {
    assert.ok(staged.includes(`Router.push('${destination}')`))
  }
  assert.equal(staged.match(/sendEvent\('getGoNavigationContext'/g).length, 1)
  assert.ok(staged.includes('getFlightAccountEpoch: () => flightAccountEpoch'))
  assert.ok(staged.includes('if (!galaxyFlight.claims(name, message))'))
  assert.ok(staged.includes("if (name === 'goNavigationContextChanged') {"))
  assert.ok(staged.includes('flightOnly === (message.compact === true)'))
  assert.ok(staged.includes("sendEvent('getGoNavigationContext', { flightOnly: compact }"))
  assert.ok(staged.includes("Router.events.on('routeChangeComplete', refreshFlightContext)"))
  assert.ok(staged.includes("Router.events.off('routeChangeComplete', refreshFlightContext)"))
})

// G4I consolidated item 1: the terminal's master switch decides.
test('host rules never navigate a terminal whose Auto Switch is off, and switching it off restores at once', () => {
  // Old launcher rules arriving in a context are ignored.
  const legacyRules = { policy: { selected: true, mapDuringFSD: true, charge: true, jump: true, restore: true } }
  const off = fixture(previous, { autoSwitch: false, mapDuringFSD: true, restore: true })
  for (const mode of ['charge', 'jump', 'idle']) off.controller.accept(flightFrame(mode, legacyRules))
  assert.deepEqual(off.next, [])
  for (const message of [hyperspace, arrived, { event: 'Location' }, { event: 'ApproachBody' }, { event: 'Touchdown' }, { event: 'ScanOrganic' }]) {
    assert.equal(off.controller.claims('newLogEntry', message), false, message.event)
  }
  assert.equal(off.controller.claims('gameStateChange', status), false)

  // Auto Switch on, map off: the original exploration rules keep the events.
  const original = fixture(previous, { autoSwitch: true, mapDuringFSD: false, restore: true })
  original.controller.accept(flightFrame('charge'))
  assert.deepEqual(original.next, [])
  assert.equal(original.controller.claims('newLogEntry', hyperspace), false)

  // Both on: the map opens; turning the master off mid-flight restores and
  // the same episode is not reopened when it is turned on again.
  const both = fixture()
  both.controller.accept(flightFrame('charge'))
  assert.deepEqual(both.next, [mapPath])
  both.preferences.autoSwitch = false
  both.controller.refresh()
  assert.deepEqual(both.next, [mapPath, previous])
  both.preferences.autoSwitch = true
  both.controller.refresh()
  both.controller.accept(flightFrame('jump'))
  assert.deepEqual(both.next, [mapPath, previous])
  both.controller.accept(flightFrame('idle'))
  both.controller.accept(flightFrame('charge', { navigation: { episode: 'second' } }))
  assert.deepEqual(both.next, [mapPath, previous, mapPath])
})

test('the staged socket stores the FSD map preferences per display beside the master switch', () => {
  const original = execFileSync('git', ['show', '06a69635623c5bfacff51785a33fbb5f09948c9d:src/client/lib/socket.js'], { cwd: work, encoding: 'utf8' })
  const staged = extendFlightSwitch(original)
  assert.ok(staged.includes("'audioEnabled', 'galaxyMapDuringFSD', 'galaxyMapRestore']"))
  assert.ok(staged.includes('autoSwitch: socketOptions.explorationAutoSwitch === true'))
  assert.ok(staged.includes('mapDuringFSD: socketOptions.galaxyMapDuringFSD === true'))
  assert.ok(staged.includes('galaxyFlight.refresh()'))
  // The original exploration rules stay behind the same master switch.
  assert.ok(staged.includes("if (socketOptions.explorationAutoSwitch && name === 'gameStateChange' && message?._changedFile === 'Status') {"))
  assert.ok(!/policy\?\.(selected|mapDuringFSD|restore|charge|jump)/.test(staged))
})

test('the socket staging accepts a CRLF checkout', () => {
  const original = execFileSync('git', ['show', '06a69635623c5bfacff51785a33fbb5f09948c9d:src/client/lib/socket.js'], { cwd: work, encoding: 'utf8' })
  const crlf = extendFlightSwitch(original.replaceAll('\r\n', '\n').replaceAll('\n', '\r\n'))
  assert.equal(crlf, extendFlightSwitch(original))
})
