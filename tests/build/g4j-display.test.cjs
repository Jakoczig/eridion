const assert = require('node:assert/strict')
const path = require('node:path')
const { readFileSync } = require('node:fs')
const { test } = require('node:test')
const { transformSync } = require('next/dist/compiled/babel/core')
const { applyPatches } = require('../../scripts/build/g4j-display-stage.cjs')

// 16 December: per-display preferences. Each terminal window is loaded as
// its own module instance with its own window, sessionStorage and timers;
// windows of one origin share localStorage, as in a browser.
const source = path.join(__dirname, '../../scripts/build/g4j/display-prefs.js')
const code = transformSync(readFileSync(source, 'utf8'), {
  babelrc: false,
  configFile: false,
  plugins: [require('next/dist/compiled/babel/plugin-transform-modules-commonjs')]
}).code

class Storage {
  constructor () { this.map = new Map() }
  get length () { return this.map.size }
  key (i) { return [...this.map.keys()][i] ?? null }
  getItem (k) { return this.map.has(k) ? this.map.get(k) : null }
  setItem (k, v) { this.map.set(k, String(v)) }
  removeItem (k) { this.map.delete(k) }
}

function origin () {
  const clock = { now: 1_000_000 }
  return { local: new Storage(), clock }
}

// open starts a window (a fresh tab unless session is given, as on reload).
function open (site, { session = new Storage(), search = '' } = {}) {
  const listeners = {}
  const events = []
  const window = {
    localStorage: site.local,
    sessionStorage: session,
    location: { search },
    addEventListener (type, fn) { (listeners[type] ||= []).push(fn) },
    dispatchEvent (event) { events.push(event); for (const fn of listeners[event.type] || []) fn(event) }
  }
  class CustomEvent { constructor (type, init) { this.type = type; this.detail = init?.detail } }
  const timers = []
  const exports = {}
  const RealDate = Date
  const FakeDate = { now: () => site.clock.now }
  // eslint-disable-next-line no-new-func
  new Function('window', 'CustomEvent', 'setInterval', 'exports', 'Date', code)(window, CustomEvent, fn => timers.push(fn), exports, Object.assign(function () { return new RealDate() }, FakeDate))
  return {
    prefs: exports,
    session,
    events,
    beat: () => timers.forEach(fn => fn()),
    close: () => (listeners.pagehide || []).forEach(fn => fn({}))
  }
}

test('two windows of one origin are independent displays', () => {
  const site = origin()
  const a = open(site)
  const b = open(site)
  assert.equal(a.prefs.displayId(), '1')
  assert.equal(b.prefs.displayId(), '2')
  a.prefs.updatePrefs(p => ({ ...p, hiddenTabs: ['/trade', '/mining'], notifications: { master: false, fuel: true } }))
  b.prefs.updatePrefs(p => ({ ...p, hiddenTabs: ['/cmdr'] }))
  a.prefs.displayStorage.setItem('color-settings', 'A')
  b.prefs.displayStorage.setItem('color-settings', 'B')
  const again = open(site, { session: a.session }) // reload of window A
  assert.equal(again.prefs.displayId(), '1', 'a reload keeps the display')
  assert.deepEqual(again.prefs.readPrefs().hiddenTabs, ['/trade', '/mining'])
  assert.equal(again.prefs.readPrefs().notifications.master, false)
  assert.equal(again.prefs.displayStorage.getItem('color-settings'), 'A')
  assert.deepEqual(b.prefs.readPrefs().hiddenTabs, ['/cmdr'], 'one display never overwrites another')
  assert.equal(b.prefs.readPrefs().notifications.master, true)
  assert.equal(b.prefs.displayStorage.getItem('color-settings'), 'B')
  assert.ok(a.prefs.displayStorage.is(a.prefs.displayStorage.key('color-settings'), 'color-settings'))
  assert.ok(!b.prefs.displayStorage.is(a.prefs.displayStorage.key('color-settings'), 'color-settings'), 'storage events of another display are ignored')
})

test('preferences survive a browser close; a closed or stale slot is free again', () => {
  const site = origin()
  const a = open(site)
  const b = open(site)
  a.prefs.displayId(); b.prefs.displayId()
  a.prefs.updatePrefs(p => ({ ...p, hiddenTabs: ['/media'], lastPath: '/ship/status' }))
  b.prefs.updatePrefs(p => ({ ...p, hiddenTabs: ['/eng'] }))
  a.close(); b.close() // browser closed: the session storage is gone too
  const first = open(site)
  const second = open(site)
  assert.equal(first.prefs.displayId(), '1')
  assert.deepEqual(first.prefs.readPrefs().hiddenTabs, ['/media'])
  assert.equal(first.prefs.readPrefs().lastPath, '/ship/status')
  assert.equal(second.prefs.displayId(), '2')
  assert.deepEqual(second.prefs.readPrefs().hiddenTabs, ['/eng'])
  // A window that vanished without pagehide stops its heartbeat; after the
  // stale period its slot is free.
  const site2 = origin()
  const lost = open(site2)
  lost.prefs.displayId()
  site2.clock.now += 10_000
  assert.equal(open(site2).prefs.displayId(), '2', 'a live heartbeat keeps the slot')
  site2.clock.now += 20_000
  assert.equal(open(site2).prefs.displayId(), '1', 'a stale claim is free')
})

test('an explicit display name is a stable identity', () => {
  const site = origin()
  const named = open(site, { search: '?display=Cockpit_Left' })
  assert.equal(named.prefs.displayId(), 'name-cockpitleft')
  named.prefs.updatePrefs(p => ({ ...p, hiddenTabs: ['/trade'] }))
  assert.deepEqual(open(site, { search: '?display=cockpitleft' }).prefs.readPrefs().hiddenTabs, ['/trade'])
  assert.equal(open(site).prefs.displayId(), '1', 'a named display holds no slot')
})

test('preferences saved before displays had their own namespace are migrated once', () => {
  const site = origin()
  site.local.setItem('color-settings', '{"version":"2.2.0"}')
  site.local.setItem('daedalus-socket-options', '{"explorationAutoSwitch":true,"notifications":true}')
  site.local.setItem('eridion-landing-pad-overlay', 'off')
  const session = new Storage()
  session.setItem('daedalus:lastPage:/nav', '/nav/route')
  session.setItem('daedalus:lastPage:/ship', '/cmdr/status') // inconsistent: ignored
  const a = open(site, { session })
  assert.equal(a.prefs.displayId(), '1')
  assert.equal(a.prefs.displayStorage.getItem('color-settings'), '{"version":"2.2.0"}')
  assert.equal(a.prefs.displayStorage.getItem('eridion-landing-pad-overlay'), 'off')
  assert.match(a.prefs.displayStorage.getItem('daedalus-socket-options'), /explorationAutoSwitch/)
  assert.deepEqual(a.prefs.readPrefs().pages, { '/nav': '/nav/route' })
  assert.equal(a.prefs.readPrefs().notifications.master, true, 'the retired notification stream setting is not the new switch')
  // Later changes to the old shared keys are not copied again.
  a.prefs.displayStorage.setItem('eridion-landing-pad-overlay', 'on')
  site.local.setItem('eridion-landing-pad-overlay', 'off')
  assert.equal(open(site, { session: a.session }).prefs.displayStorage.getItem('eridion-landing-pad-overlay'), 'on')
  // A second display starts from the same saved preferences.
  assert.equal(open(site).prefs.displayStorage.getItem('color-settings'), '{"version":"2.2.0"}')
})

test('invalid saved preferences recover field by field', () => {
  const site = origin()
  const a = open(site)
  a.prefs.displayId()
  site.local.setItem(a.prefs.displayStorage.key('prefs'), '{not json')
  const broken = open(site, { session: a.session })
  assert.deepEqual(broken.prefs.readPrefs(), { version: 1, notifications: { master: true, fuel: true }, hiddenTabs: [], fuelDismissed: '', lastPath: '', pages: {} })
  const v = a.prefs.validate({
    notifications: { master: 'no', fuel: false },
    hiddenTabs: ['/trade', '/trade', '/nav/route', 'javascript:x', 7, '/Media'],
    fuelDismissed: 'x'.repeat(100),
    lastPath: 'https://example.invalid/',
    pages: { '/nav': '/nav/map', '/ship': '/nav/map', '/x': 5 }
  })
  assert.deepEqual(v, { version: 1, notifications: { master: true, fuel: false }, hiddenTabs: ['/trade'], fuelDismissed: '', lastPath: '', pages: { '/nav': '/nav/map' } })
  assert.equal(a.prefs.sectionHidden('/trade/market', { ...v }), true)
  assert.equal(a.prefs.sectionHidden('/nav/route', { ...v }), false)
})

test('a preference change is announced to the page', () => {
  const site = origin()
  const a = open(site)
  a.prefs.updatePrefs(p => ({ ...p, fuelDismissed: 'abc-1' }))
  const event = a.events.find(e => e.type === a.prefs.PREFS_EVENT)
  assert.equal(event.detail.fuelDismissed, 'abc-1')
})

test('the G4J stage refuses a changed anchor instead of guessing', () => {
  assert.throws(() => applyPatches('components/header.js', 'nothing here', [['missing anchor', 'x']]), /Pinned G4J anchor changed/)
  assert.equal(applyPatches('a.css', 'body{}', [[{ append: true }, null]], '\n.x{}'), 'body{}\n.x{}')
})
