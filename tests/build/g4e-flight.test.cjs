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
const policy = { mapDuringFSD: true, galaxyMap: true, localAtlas: true, selected: true, restore: true }
const flightFrame = (mode, options = {}) => ({
  navigation: { fresh: true, mode, episode: mode === 'idle' ? '' : 'first', ...options.navigation },
  policy: { ...policy, ...options.policy }
})
const status = { _changedFile: 'Status' }
const hyperspace = { event: 'StartJump', JumpType: 'Hyperspace' }
const arrived = { event: 'FSDJump' }

function fixture (initial = previous) {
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
  const controller = createFlightSwitch(router, message => frames.push(message), () => { calls.reset++ }, () => clock.now)
  controller.open()
  return { controller, router, next, frames, clock, calls }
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
  const { controller, router, next } = fixture('/ship/status')
  controller.accept(flightFrame('charge'))
  router.move('/exploration/system')
  controller.accept(flightFrame('jump'))
  assert.equal(controller.inManagedFlight(), true)
  controller.accept(flightFrame('idle'))
  assert.deepEqual(next, [mapPath])
  assert.equal(router.asPath, '/exploration/system')

  const noRestore = { policy: { restore: false }, navigation: { episode: 'second' } }
  controller.accept(flightFrame('jump', noRestore))
  controller.accept(flightFrame('idle', { policy: { restore: false } }))
  assert.equal(router.asPath, mapPath)
  assert.equal(controller.canReturn(), true)
  controller.returnToPrevious()
  assert.equal(router.asPath, '/exploration/system')
  assert.equal(controller.canReturn(), false)
})

test('renderer settings, per-display policy, verified context, and a dashboard route are independently required', () => {
  const off = [
    { policy: { selected: false } },
    { policy: { mapDuringFSD: false } },
    { policy: { galaxyMap: false, localAtlas: false } }
  ]
  for (const options of off) {
    const { controller, next } = fixture()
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
