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

// Web Locks of one origin: a lock is held until its window closes; a
// request waits for it (until its signal aborts) unless ifAvailable.
function lockManager () {
  const held = new Map()
  const waiting = []
  return {
    held,
    for (owner) {
      return {
        request (name, options, use) {
          if (!held.has(name)) {
            held.set(name, owner)
            use({ name })
            // Settles only when the page goes away (see gone).
            return new Promise((resolve, reject) => { (owner.requests ||= []).push(reject) })
          }
          if (options.ifAvailable) return Promise.resolve(use(null))
          return new Promise((resolve, reject) => {
            const entry = { name, owner, grant: () => { held.set(name, owner); use({ name }); resolve() } }
            waiting.push(entry)
            options.signal?.addEventListener('abort', () => {
              const at = waiting.indexOf(entry)
              if (at >= 0) waiting.splice(at, 1)
              reject(Object.assign(new Error('aborted'), { name: 'AbortError' }))
            })
          })
        },
        query () { return owner.gone ? Promise.reject(new Error('the page has gone')) : Promise.resolve({ held: [...held.keys()].map(name => ({ name })), pending: waiting.map(({ name }) => ({ name })) }) }
      }
    },
    gone (owner) {
      owner.gone = true
      for (const reject of owner.requests || []) reject(Object.assign(new Error('aborted'), { name: 'AbortError' }))
    },
    release (owner) {
      for (const [name, by] of held) {
        if (by !== owner) continue
        held.delete(name)
        const next = waiting.findIndex(w => w.name === name)
        if (next >= 0) waiting.splice(next, 1)[0].grant()
      }
    }
  }
}

function origin ({ locks = true } = {}) {
  const clock = { now: 1_000_000 }
  return { local: new Storage(), clock, locks: locks ? lockManager() : null }
}

const settle = async () => { for (let i = 0; i < 5; i++) await new Promise(resolve => setImmediate(resolve)) }

// open starts a window (a fresh tab unless session is given, as on reload).
function open (site, { session = new Storage(), search = '', path = '/ship/status', load = session.length ? 'reload' : 'navigate' } = {}) {
  const listeners = {}
  const events = []
  const owner = {}
  const reloads = []
  const history = {
    length: load === 'navigate' ? 1 : 2,
    state: { as: path + search, url: path, __N: true },
    replaced: [],
    replaceState (state, title, url) { this.state = state; this.replaced.push(url); window.location.search = new URL(url, 'http://h').search; window.location.href = 'http://h' + url }
  }
  const window = {
    localStorage: site.local,
    sessionStorage: session,
    location: { search, pathname: path, href: 'http://h' + path + search, reload: () => reloads.push(session.getItem('eridion:display-slot')) },
    history,
    navigator: site.locks ? { locks: site.locks.for(owner) } : {},
    // The lock wait elapses at once unless the test releases the lock first.
    setTimeout: fn => setImmediate(fn),
    addEventListener (type, fn) { (listeners[type] ||= []).push(fn) },
    dispatchEvent (event) { events.push(event); for (const fn of listeners[event.type] || []) fn(event) }
  }
  class CustomEvent { constructor (type, init) { this.type = type; this.detail = init?.detail } }
  const timers = []
  const exports = {}
  const RealDate = Date
  const FakeDate = { now: () => site.clock.now }
  // eslint-disable-next-line no-new-func
  new Function('window', 'CustomEvent', 'setInterval', 'exports', 'Date', 'document', 'performance', code)(window, CustomEvent, fn => timers.push(fn), exports, Object.assign(function () { return new RealDate() }, FakeDate), { referrer: '' }, { getEntriesByType: () => [{ type: load }] })
  return {
    prefs: exports,
    session,
    events,
    reloads,
    window,
    // Navigation within the page: the router drops the query.
    navigate (to) { window.location.search = ''; window.location.href = 'http://h' + to; history.state = { as: to, url: to, __N: true } },
    beat: () => timers.forEach(fn => fn()),
    close: () => { (listeners.pagehide || []).forEach(fn => fn({})); site.locks?.release(owner) },
    // A reload as WebKitGTK does it: the page is hidden, its locks are
    // released, and all of its requests are rejected.
    goAway: () => { (listeners.pagehide || []).forEach(fn => fn({})); site.locks?.release(owner); site.locks?.gone(owner) },
    // A reload: the document goes away without its window closing.
    unload: () => site.locks?.release(owner)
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
  // stale period its slot is free. Changed on 17 December (review
  // correction): the stale period is 90 s instead of 15 s, because a
  // background tab may run its timers only once a minute.
  const site2 = origin({ locks: false })
  const lost = open(site2)
  lost.prefs.displayId()
  site2.clock.now += 60_000
  assert.equal(open(site2).prefs.displayId(), '2', 'a heartbeat a throttled minute old keeps the slot')
  site2.clock.now += 40_000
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
  // 17 December: with the fuel reserve switches and dismissals.
  assert.deepEqual(broken.prefs.readPrefs(), { version: 1, notifications: { master: true, fuel: true, low: true, critical: true }, hiddenTabs: [], fuelDismissed: '', lowDismissed: '', criticalDismissed: '', lastPath: '', pages: {} })
  const v = a.prefs.validate({
    notifications: { master: 'no', fuel: false },
    hiddenTabs: ['/trade', '/trade', '/nav/route', 'javascript:x', 7, '/Media'],
    fuelDismissed: 'x'.repeat(100),
    lastPath: 'https://example.invalid/',
    pages: { '/nav': '/nav/map', '/ship': '/nav/map', '/x': 5 }
  })
  assert.deepEqual(v, { version: 1, notifications: { master: true, fuel: false, low: true, critical: true }, hiddenTabs: ['/trade'], fuelDismissed: '', lowDismissed: '', criticalDismissed: '', lastPath: '', pages: { '/nav': '/nav/map' } })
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

// 17 December (review correction): a named display keeps its identity when
// navigation drops ?display=, through reloads, and when reopened from its
// address; the name is written back into the address.
test('a named display survives navigation, reloads and reopening', () => {
  const site = origin()
  const left = open(site, { search: '?display=Left-Screen', path: '/nav/route' })
  assert.equal(left.prefs.displayId(), 'name-left-screen')
  left.prefs.updatePrefs(p => ({ ...p, hiddenTabs: ['/media'] }))
  // The router navigates without the query; the address is restored.
  left.navigate('/ship/status')
  left.prefs.keepNamedAddress()
  assert.equal(left.window.history.replaced.at(-1), '/ship/status?display=left-screen')
  assert.equal(left.window.history.state.as, '/ship/status?display=left-screen', 'the router state follows')
  assert.equal(left.window.history.state.__N, true, 'the router keeps its own state')
  // A reload where the address lost the name keeps the named display.
  const reloaded = open(site, { session: left.session, path: '/ship/status' })
  assert.equal(reloaded.prefs.displayId(), 'name-left-screen')
  assert.deepEqual(reloaded.prefs.readPrefs().hiddenTabs, ['/media'])
  // Reopened from its address in a new window: the same display.
  left.close()
  const reopened = open(site, { search: '?display=left-screen' })
  assert.equal(reopened.prefs.displayId(), 'name-left-screen')
  assert.deepEqual(reopened.prefs.readPrefs().hiddenTabs, ['/media'])
  // A named display holds no automatic slot; an empty name returns the
  // window to automatic slots.
  assert.equal(open(site).prefs.displayId(), '1')
  const cleared = open(site, { session: reopened.session, search: '?display=' })
  assert.equal(cleared.prefs.displayId(), '2')
  cleared.prefs.keepNamedAddress()
  assert.equal(cleared.window.history.replaced.length, 0, 'an automatic display does not touch the address')
})

test('windows started together or duplicated never share a slot', async () => {
  const site = origin()
  const a = open(site)
  assert.equal(a.prefs.displayId(), '1')
  await settle()
  assert.deepEqual([...site.locks.held.keys()], ['eridion-display-slot-1'])
  // Started together: b chose before a's claim was visible.
  site.local.removeItem('eridion:display-claim:1')
  const b = open(site)
  assert.equal(b.prefs.displayId(), '1', 'the provisional choice collides')
  await settle()
  assert.deepEqual(b.reloads, ['2'], 'the lock decides: b moves to slot 2 and reloads')
  const b2 = open(site, { session: b.session })
  assert.equal(b2.prefs.displayId(), '2')
  await settle()
  assert.equal(b2.reloads.length, 0)
  // A duplicated tab copies the session (slot and window token).
  a.beat() // a's heartbeat has renewed its claim
  const copy = new Storage()
  for (const [k, v] of a.session.map) copy.setItem(k, v)
  const dup = open(site, { session: copy })
  assert.equal(dup.prefs.displayId(), '1')
  await settle()
  assert.deepEqual(dup.reloads, ['3'])
  assert.notEqual(copy.getItem('eridion:display-tab'), a.session.getItem('eridion:display-tab'), 'the copy becomes a window of its own')
  const dup2 = open(site, { session: copy })
  assert.equal(dup2.prefs.displayId(), '3')
  // The windows keep separate settings.
  a.prefs.updatePrefs(p => ({ ...p, hiddenTabs: ['/trade'] }))
  assert.deepEqual(dup2.prefs.readPrefs().hiddenTabs, [])
})

test('without Web Locks, a window whose timers were throttled keeps its slot', () => {
  const site = origin({ locks: false })
  const old = open(site)
  assert.equal(old.prefs.displayId(), '1')
  site.clock.now += 100_000 // a background tab whose heartbeat stalled
  const newer = open(site)
  assert.equal(newer.prefs.displayId(), '1', 'the stale claim looked free')
  site.clock.now += 1000
  old.beat() // the older window renews its claim
  newer.beat() // the newer window sees an older, live owner and yields
  assert.deepEqual(newer.reloads, ['2'])
  assert.equal(old.reloads.length, 0)
  assert.equal(open(site, { session: newer.session }).prefs.displayId(), '2')
})

test('when every slot is taken a window gets a temporary display, never another\'s', () => {
  const site = origin()
  for (let n = 1; n <= 32; n++) site.local.setItem('eridion:display-claim:' + n, JSON.stringify({ tab: 't' + n, at: site.clock.now, since: 1 }))
  site.local.setItem('eridion:display:1:prefs', JSON.stringify({ hiddenTabs: ['/cmdr'] }))
  const extra = open(site)
  assert.match(extra.prefs.displayId(), /^temp-/)
  extra.prefs.updatePrefs(p => ({ ...p, hiddenTabs: ['/media'] }))
  assert.equal(site.local.getItem('eridion:display:1:prefs'), JSON.stringify({ hiddenTabs: ['/cmdr'] }), 'slot 1 is untouched')
  assert.ok(![...site.local.map.keys()].some(k => k.startsWith('eridion:display:temp-')), 'nothing temporary is kept on the device')
  assert.deepEqual(open(site, { session: extra.session }).prefs.readPrefs().hiddenTabs, ['/media'], 'kept for this window across a reload')
})

test('a window that keeps colliding stops moving', async () => {
  const site = origin()
  const holder = open(site)
  holder.prefs.displayId()
  await settle()
  const session = new Storage()
  session.setItem('eridion:display-moves', '3')
  session.setItem('eridion:display-slot', '1')
  session.setItem('eridion:display-tab', holder.session.getItem('eridion:display-tab'))
  const looping = open(site, { session })
  looping.prefs.displayId()
  await settle()
  assert.deepEqual(looping.reloads, ['temp'])
})

// A reload: the new document may ask for its slot's lock while the old one
// still holds it for a moment; it waits and keeps its slot.
test('a reloaded window keeps its slot while the old document lets go', async () => {
  const site = origin()
  const a = open(site)
  assert.equal(a.prefs.displayId(), '1')
  await settle()
  a.prefs.updatePrefs(p => ({ ...p, hiddenTabs: ['/media'] }))
  const reloaded = open(site, { session: a.session })
  assert.equal(reloaded.prefs.displayId(), '1')
  a.unload() // the old document releases its lock before the wait ends
  await settle()
  assert.deepEqual(reloaded.reloads, [], 'no move')
  assert.equal(site.locks.held.get('eridion-display-slot-1') !== undefined, true)
  assert.deepEqual(reloaded.prefs.readPrefs().hiddenTabs, ['/media'])
})

// 17 December: the fuel warnings' choice and dismissal (lib/g4j-fuel-choice).
const choiceCode = transformSync(readFileSync(path.join(__dirname, '../../scripts/build/g4j/fuel-choice.js'), 'utf8'), {
  babelrc: false,
  configFile: false,
  plugins: [require('next/dist/compiled/babel/plugin-transform-modules-commonjs')]
}).code
const choice = (() => { const exports = {}; new Function('exports', choiceCode)(exports); return exports })() // eslint-disable-line no-new-func

test('one fuel warning at a time: critical, then insufficient fuel, then 25 %', () => {
  const prefs = (more = {}) => ({ notifications: { master: true, fuel: true, low: true, critical: true, ...more.notifications }, fuelDismissed: '', lowDismissed: '', criticalDismissed: '', ...more, ...(more.notifications ? { notifications: { master: true, fuel: true, low: true, critical: true, ...more.notifications } } : {}) })
  const reserve = (low, critical) => ({ percent: critical ? 9 : 20, mainFuelT: critical ? 2.9 : 6.4, capacityT: 32, lowEpisode: low ? 'L1' : '', criticalEpisode: critical ? 'C1' : '' })
  const jump = { state: 'active', episode: 'J1', currentRangeLY: 20, fullRangeLY: 30 }
  const all = { ...jump, reserve: reserve(true, true) }
  assert.equal(choice.chooseFuelWarning(all, prefs()), 'critical')
  assert.equal(choice.chooseFuelWarning({ ...jump, reserve: reserve(true, false) }, prefs()), 'jump', 'insufficient fuel before the 25 % warning')
  assert.equal(choice.chooseFuelWarning({ state: 'clear', reserve: reserve(true, false) }, prefs()), 'low')
  assert.equal(choice.chooseFuelWarning({ state: 'unavailable', reserve: reserve(true, true) }, prefs()), 'critical', 'the reserve does not need the range calculation')
  assert.equal(choice.chooseFuelWarning(all, prefs({ notifications: { master: false } })), null)
  assert.equal(choice.chooseFuelWarning(all, prefs({ notifications: { critical: false } })), 'jump', 'each type has its own switch')
  assert.equal(choice.chooseFuelWarning({ state: 'clear', reserve: { ...reserve(true, false), capacityT: 0 } }, prefs()), null, 'no capacity, no warning')
  // Dismissing the 25 % warning never suppresses the 10 % one.
  let p = choice.dismissFuelWarning('low', { state: 'clear', reserve: reserve(true, false) }, prefs())
  assert.equal(p.lowDismissed, 'L1')
  assert.equal(choice.chooseFuelWarning({ state: 'clear', reserve: reserve(true, true) }, p), 'critical')
  // Dismissing the critical warning also dismisses the lower ones active now
  // (no stacking); a new occurrence of any of them shows.
  p = choice.dismissFuelWarning('critical', all, prefs())
  assert.deepEqual([p.criticalDismissed, p.fuelDismissed, p.lowDismissed], ['C1', 'J1', 'L1'])
  assert.equal(choice.chooseFuelWarning(all, p), null)
  assert.equal(choice.chooseFuelWarning({ ...all, episode: 'J2' }, p), 'jump', 're-armed')
  // Dismissing insufficient fuel keeps the critical warning's own state.
  p = choice.dismissFuelWarning('jump', { ...jump, reserve: reserve(true, false) }, prefs())
  assert.deepEqual([p.criticalDismissed, p.fuelDismissed, p.lowDismissed], ['', 'J1', 'L1'])
})

test('fuel reserve switches default on and keep earlier saved notification settings', () => {
  const site = origin()
  const a = open(site)
  assert.deepEqual(a.prefs.readPrefs().notifications, { master: true, fuel: true, low: true, critical: true })
  site.local.setItem(a.prefs.displayStorage.key('prefs'), JSON.stringify({ notifications: { master: false, fuel: false } }))
  const b = open(site, { session: a.session })
  assert.deepEqual(b.prefs.readPrefs().notifications, { master: false, fuel: false, low: true, critical: true })
  b.prefs.updatePrefs(p => ({ ...p, notifications: { ...p.notifications, low: false }, lowDismissed: 'x-low-1', criticalDismissed: 'x'.repeat(65) }))
  const c = open(site, { session: a.session })
  assert.equal(c.prefs.readPrefs().notifications.low, false)
  assert.equal(c.prefs.readPrefs().lowDismissed, 'x-low-1')
  assert.equal(c.prefs.readPrefs().criticalDismissed, '', 'an invalid dismissal is dropped')
  // Named displays keep their own.
  const named = open(site, { search: '?display=helm' })
  assert.equal(named.prefs.readPrefs().notifications.low, true)
})

// 1.0.2: Ship › Status shows the range of the next jump, a charge included,
// and says so (lib/g4j-jump-range); the host calculates every number.
test('the jump range names the charge it includes', () => {
  const code = transformSync(readFileSync(path.join(__dirname, '../../scripts/build/g4j/jump-range.js'), 'utf8'), {
    babelrc: false,
    configFile: false,
    plugins: [require('next/dist/compiled/babel/plugin-transform-modules-commonjs')]
  }).code
  const range = (() => { const exports = {}; new Function('exports', code)(exports); return exports })() // eslint-disable-line no-new-func
  const shown = ship => [range.jumpChargeLabel(ship), range.jumpRangeTitle(ship)]
  const ordinary = 'Current range with this fuel and cargo, without supercharge'
  assert.deepEqual(shown({ currentJumpRange: 46.3 }), ['', ordinary])
  assert.deepEqual(shown({ currentJumpRange: 46.3, jumpCharge: '', jumpChargeMultiplier: 0, ordinaryJumpRange: null }), ['', ordinary])
  assert.deepEqual(shown({ currentJumpRange: 185.2, jumpCharge: 'neutron', jumpChargeMultiplier: 4, ordinaryJumpRange: 46.3 }), ['×4', 'Range of the next jump with this fuel and cargo, supercharged ×4 at a neutron star. Without the charge 46.30 Ly'])
  assert.deepEqual(shown({ currentJumpRange: 69.45, jumpCharge: 'white_dwarf', jumpChargeMultiplier: 1.5, ordinaryJumpRange: 46.3 }), ['×1.5', 'Range of the next jump with this fuel and cargo, supercharged ×1.5 at a white dwarf. Without the charge 46.30 Ly'])
  assert.deepEqual(shown({ currentJumpRange: 92.6, jumpCharge: 'premium', jumpChargeMultiplier: 2, ordinaryJumpRange: 46.3 }), ['×2', 'Range of the next jump with this fuel and cargo, with a premium FSD injection (×2). Without the charge 46.30 Ly'])
  assert.deepEqual(shown({ currentJumpRange: 46.3, jumpCharge: 'unknown' }), ['', ordinary + '. The charge of the frame shift drive is unknown'], 'an unknown charge is never counted')
  assert.deepEqual(shown({ currentJumpRange: null, currentJumpRangeNote: 'Only while you fly your ship' }), ['', 'Only while you fly your ship'])
  assert.deepEqual(shown({ currentJumpRange: null }), ['', 'Unavailable'])
})

// 19 December (maintainer report): the Route list follows the measured
// header separator, content edges and summary (lib/g4j-route-layout), and
// falls back to the page flow when too little height is left.
const routeCode = transformSync(readFileSync(path.join(__dirname, '../../scripts/build/g4j/route-layout.js'), 'utf8'), {
  babelrc: false,
  configFile: false,
  plugins: [require('next/dist/compiled/babel/plugin-transform-modules-commonjs')]
}).code
const routeLayout = (() => { const exports = {}; new Function('exports', 'require', routeCode)(exports, () => ({ useEffect () {}, useRef: v => ({ current: v }), useState: v => [v, () => {}] })); return exports })() // eslint-disable-line no-new-func

test('the Route list fits between the measured header and summary in every case', () => {
  const box = more => routeLayout.routeBox({ separatorBottom: 176, contentLeft: 80, contentRight: 1350, viewportHeight: 768, summaryHeight: 44, summaryGap: 20.8, ...more })
  // Unscaled: the list spans from the separator to the summary's top.
  assert.deepEqual(box().list, { position: 'fixed', top: '176px', left: '80px', width: '1270px', height: '527.2px' })
  assert.deepEqual(box().summary, { position: 'fixed', top: '703.2px', left: '80px', width: '1270px' })
  // A taller header (planned route, wrapped names): the list starts below it.
  assert.equal(box({ separatorBottom: 312 }).list.top, '312px')
  // A scaled and offset containing block (CI: zoom on a container): style
  // pixels are rendered pixels minus the origin, divided by the scale.
  const scaled = box({ separatorBottom: 313, contentLeft: 64, contentRight: 1353, origin: [0, 0], scale: [1.285, 1.285] }).list
  assert.equal(scaled.top, Math.round(313 / 1.285 * 100) / 100 + 'px')
  assert.equal(box({ contentLeft: 64, origin: [31.4, 0], scale: [1, 1] }).list.left, '32.6px')
  // Too little height for a usable list: page flow, the panel scrolls.
  const tight = box({ separatorBottom: 650 })
  assert.equal(tight.flow, true)
  assert.deepEqual(tight.list, { position: 'static' })
  assert.deepEqual(tight.summary, { position: 'static' })
  assert.equal(box({ separatorBottom: 768 - 20.8 - 44 - routeLayout.ROUTE_MIN_LIST }).flow, false, 'exactly the minimum stays fitted')
})

// G5D: a process that ends unexpectedly runs no pagehide. Its claims stay in
// the storage for STALE_MS; its locks do not.
async function crashed (site) {
  const a = open(site)
  const b = open(site)
  await settle()
  a.prefs.updatePrefs(p => ({ ...p, hiddenTabs: ['/trade'], notifications: { master: false }, lastPath: '/eng/engineers' }))
  a.prefs.displayStorage.setItem('color-settings', 'A')
  b.prefs.updatePrefs(p => ({ ...p, hiddenTabs: ['/cmdr'] }))
  b.prefs.displayStorage.setItem('color-settings', 'B')
  a.unload()
  b.unload()
  await settle()
  site.clock.now += 2000 // started again at once
}

test('after an unexpected end each display has its settings again at once', async () => {
  const site = origin()
  await crashed(site)
  // The first window finds both claims, sees that nobody holds the slots,
  // and takes the first display back.
  let a = open(site)
  a.prefs.displayId()
  await settle()
  assert.deepEqual(a.reloads, ['1'])
  a.close()
  a = open(site, { session: a.session })
  assert.equal(a.prefs.displayId(), '1')
  assert.deepEqual(a.prefs.readPrefs().hiddenTabs, ['/trade'])
  assert.equal(a.prefs.readPrefs().notifications.master, false)
  assert.equal(a.prefs.displayStorage.getItem('color-settings'), 'A')
  assert.equal(a.prefs.pageToRestore('/nav/route', () => true), '/eng/engineers', 'still a window just opened')
  await settle()
  assert.deepEqual(a.reloads, [], 'it stays there')
  // The second window: the first display is in use, the second is not.
  let b = open(site)
  b.prefs.displayId()
  await settle()
  assert.deepEqual(b.reloads, ['2'])
  b.close()
  b = open(site, { session: b.session })
  assert.equal(b.prefs.displayId(), '2')
  assert.deepEqual(b.prefs.readPrefs().hiddenTabs, ['/cmdr'])
  assert.equal(b.prefs.displayStorage.getItem('color-settings'), 'B')
  await settle()
  assert.deepEqual([a.reloads, b.reloads], [[], []])
})

test('windows started together after an unexpected end settle on both displays', async () => {
  const site = origin()
  await crashed(site)
  let windows = [open(site), open(site)]
  for (const w of windows) w.prefs.displayId()
  for (let round = 0; round < 8; round++) {
    await settle()
    windows = windows.map(w => {
      if (!w.reloads.length) return w
      w.close()
      const again = open(site, { session: w.session })
      again.prefs.displayId()
      return again
    })
  }
  assert.deepEqual(windows.map(w => w.reloads.length), [0, 0], 'nobody moves any more')
  assert.deepEqual(windows.map(w => w.prefs.displayId()).sort(), ['1', '2'])
})

test('a display in use is never taken back by another window', async () => {
  const site = origin()
  const a = open(site)
  const b = open(site)
  a.prefs.displayId()
  await settle()
  b.prefs.displayId()
  await settle()
  assert.deepEqual([a.reloads, b.reloads], [[], []])
  assert.deepEqual([a.prefs.displayId(), b.prefs.displayId()], ['1', '2'])
})

// Found with the native Linux window: a page that is being reloaded has its
// outstanding lock request aborted and its queries refused.
test('a window that is moving does not change its mind while it closes', async () => {
  const site = origin()
  await crashed(site)
  const real = site.locks.for({})
  let abort; let closing = false
  site.locks.for = () => ({
    request: () => new Promise((resolve, reject) => { abort = () => reject(Object.assign(new Error('aborted'), { name: 'AbortError' })) }),
    query: () => closing ? Promise.reject(new Error('the document is not active')) : real.query()
  })
  const a = open(site)
  a.prefs.displayId()
  await settle()
  assert.deepEqual(a.reloads, ['1'])
  closing = true
  abort()
  await settle()
  assert.deepEqual(a.reloads, ['1'], 'no second move')
  assert.equal(a.session.getItem('eridion:display-slot'), '1')
})

// Found with the native window: the page reloads when the journal tells the
// ship, often before the terminal has gone on to the last page.
// 26 December: WebKitGTK rejects the lock request of a page that goes away,
// also one granted long ago. By then `window` is the next page of the same
// window, so the old page moved that one to a temporary display.
for (const age of ['just opened', 'long open']) {
  test('a page that goes away does not move the window it was in: ' + age, async () => {
    const site = origin()
    assert.equal(open(site).prefs.displayId(), '1')
    const session = new Storage()
    const page = open(site, { session })
    assert.equal(page.prefs.displayId(), '2')
    page.prefs.updatePrefs(p => ({ ...p, hiddenTabs: ['/trade'] }))
    if (age === 'long open') await settle() // its own wait for the lock is over
    page.goAway(); await settle()
    assert.deepEqual([session.getItem('eridion:display-slot'), page.reloads], ['2', []])
    const next = open(site, { session }); await settle()
    assert.equal(next.prefs.displayId(), '2', 'a reload keeps the display')
    assert.deepEqual(next.prefs.readPrefs().hiddenTabs, ['/trade'], 'and its settings')
    assert.deepEqual(next.reloads, [])
  })
}

test('a reload on the way to the last page does not lose it', () => {
  const site = origin()
  const every = () => true
  const first = open(site)
  first.prefs.updatePrefs(p => ({ ...p, lastPath: '/eng/engineers' }))
  first.close()
  let w = open(site, { path: '/nav/route' })
  assert.equal(w.prefs.pageToRestore('/nav/route', every), '/eng/engineers')
  assert.equal(w.prefs.passingThrough('/nav/route'), true, 'the start page is not remembered')
  w.close()
  w = open(site, { session: w.session, path: '/nav/route' })
  assert.equal(w.prefs.pageToRestore('/nav/route', every), '/eng/engineers', 'it goes on after the reload')
  assert.equal(w.prefs.passingThrough('/eng/engineers'), false, 'arrived')
  // From then on Route is a page like any other, also after a reload.
  assert.equal(w.prefs.passingThrough('/nav/route'), false)
  w.close()
  w = open(site, { session: w.session, path: '/nav/route' })
  assert.equal(w.prefs.pageToRestore('/nav/route', every), '')
  assert.equal(w.prefs.passingThrough('/nav/route'), false)
  // Nothing to go on to: a hidden or unknown section, or no last page.
  w.close()
  for (const change of [p => ({ ...p, hiddenTabs: ['/eng'] }), p => ({ ...p, hiddenTabs: [], lastPath: '' })]) {
    w = open(site, { path: '/nav/route' })
    w.prefs.updatePrefs(change)
    assert.equal(w.prefs.pageToRestore('/nav/route', every), '')
    assert.equal(w.prefs.passingThrough('/nav/route'), false)
    w.close()
  }
})

// Seen once in some thirty starts of the native window on a busy computer.
test('a lost attempt to open the last page is repeated, and only until the window has left', async () => {
  for (const [lost, leaves, tries] of [[2, '/eng/engineers', 3], [0, '/eng/engineers', 1], [Infinity, '', 5]]) {
    const site = origin()
    const first = open(site)
    first.prefs.updatePrefs(p => ({ ...p, lastPath: '/eng/engineers' }))
    first.close()
    const w = open(site, { path: '/nav/route' })
    const asked = []
    w.prefs.goToLastPage({
      pathname: '/nav/route',
      replace (to) {
        asked.push(to)
        if (asked.length <= lost) return Promise.reject(new Error('Cancel rendering route'))
        w.window.location.pathname = to
        return Promise.resolve(true)
      }
    }, () => true)
    for (let i = 0; i < 4; i++) await settle()
    assert.equal(asked.length, tries)
    if (leaves) assert.equal(w.window.location.pathname, leaves)
    assert.equal(w.prefs.readPrefs().lastPath, '/eng/engineers')
  }
})

test('without Web Locks a claim is still respected until it is stale', async () => {
  const site = origin({ locks: false })
  await crashed(site)
  const early = open(site)
  assert.equal(early.prefs.displayId(), '3')
  await settle()
  assert.deepEqual(early.reloads, [])
  early.close()
  site.clock.now += 91000
  assert.equal(open(site).prefs.displayId(), '1')
})
