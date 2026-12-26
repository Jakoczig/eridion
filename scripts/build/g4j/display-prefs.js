// Per-display preferences (16 December).
//
// Every terminal (the main terminal and each paired display) keeps its own
// presentation preferences: theme colours and contrast, visible tabs, the
// notification switches, the LandingPad switch, automatic exploration
// switching with the Galaxy Map during FSD, the last page and each tab's
// remembered subpage. They persist across refresh, browser close and host
// or ERIDION restarts: this storage belongs to the page's address, which the
// host therefore keeps the same (webapp/local_port.go; until 24 December the
// main terminal's changed at every start, and its settings with it).
//
// Displays on one device share the origin's localStorage, so each display
// has an identity and its own namespace (17 December, review correction):
//   - A named display: ?display=<name> in the address. The name is kept for
//     the window (sessionStorage) and written back into the address after
//     every navigation, so internal and automatic navigation, reloads and a
//     bookmark keep it. This is the deterministic way to give a particular
//     screen its own settings. ?display= (empty) returns the window to an
//     automatic slot.
//   - Otherwise an automatic numbered slot: the lowest slot no other open
//     window of this origin holds. A slot is held with a Web Lock for the
//     page's lifetime (released when the window closes, whatever its timers
//     do); a heartbeat claim in localStorage is only the hint used to choose
//     before the lock is confirmed, and the fallback where Web Locks are
//     missing. A program that ended unexpectedly leaves claims behind, but
//     no locks: a window that had to pass over such a slot returns to it. A
//     window that finds its slot held by another (a duplicated
//     tab, or two windows started together) moves to a free slot and
//     reloads. Slots follow the order in which windows are opened: they do
//     not identify a physical screen, so windows reopened in another order
//     exchange their settings. When every slot is taken, the window uses a
//     temporary display kept for this window only, never another's.
// The first use of a display copies the preferences saved before displays
// had their own namespace, so nothing set earlier is lost.
//
// Only presentation lives here. Host-owned credentials, publication
// consent, game input permission and every other security-sensitive
// setting stay on the host; nothing here is sent to it.

const ROOT = 'eridion:display:'
const CLAIM = 'eridion:display-claim:'
const SLOT = 'eridion:display-slot'
const TAB = 'eridion:display-tab'
const SINCE = 'eridion:display-since'
const NAME = 'eridion:display-name'
const MOVES = 'eridion:display-moves'
const START = 'eridion:display-start'
const START_PAGE = '/nav/route' // where the desktop terminal window opens
const LOCK = 'eridion-display-slot-'
const HEARTBEAT_MS = 5000
// Background tabs may run their timers only once a minute: a claim is
// stale only well after that.
const STALE_MS = 90000
// A reloaded window's previous document may still hold its lock for a
// moment: the slot is given up only when another window keeps it longer.
const LOCK_WAIT_MS = 3000
const MAX_SLOTS = 32
const PREFS = 'prefs'
export const PREFS_EVENT = 'eridion:display-prefs'

// Keys saved before displays had their own namespace; copied once into a
// new display. ('notifications' in the socket options is the retired
// notification stream and is not carried over.)
const LEGACY_LOCAL = ['color-settings', 'daedalus-socket-options', 'eridion-landing-pad-overlay']
const LEGACY_PAGE_PREFIX = 'daedalus:lastPage:'

const DEFAULTS = Object.freeze({
  version: 1,
  notifications: Object.freeze({ master: true, fuel: true, low: true, critical: true }),
  hiddenTabs: Object.freeze([]),
  fuelDismissed: '',
  lowDismissed: '',
  criticalDismissed: '',
  lastPath: '',
  pages: Object.freeze({})
})

const browser = () => typeof window !== 'undefined'
function local () { try { return window.localStorage } catch { return null } }
function session () { try { return window.sessionStorage } catch { return null } }
const random = () => Math.random().toString(36).slice(2, 10) + Date.now().toString(36)
const sectionPath = path => '/' + String(path || '').split(/[?#]/, 1)[0].split('/')[1]?.toLowerCase()
const validPath = path => typeof path === 'string' && path.length <= 200 && /^\/[a-z0-9-]+(\/[a-z0-9-[\]]+)*$/.test(path)
const displayName = value => String(value || '').toLowerCase().replace(/[^a-z0-9-]/g, '').slice(0, 32)
const slotNumber = value => /^[1-9][0-9]?$/.test(value || '') && Number(value) <= MAX_SLOTS

let identity = null
let named = ''
let temporary = false
let tab = null

function get (store, key) { try { return store ? store.getItem(key) : null } catch { return null } }
function set (store, key, value) { try { if (store) store.setItem(key, value) } catch {} }

function readClaim (store, slot) {
  try {
    const claim = JSON.parse(store.getItem(CLAIM + slot))
    return claim && typeof claim.tab === 'string' && Number.isFinite(claim.at) ? claim : null
  } catch { return null }
}

// The display name chosen for this window, from the address or, when a
// navigation dropped it, from the window's session.
function chooseName () {
  const own = session()
  let param = null
  try { param = new URLSearchParams(window.location.search).get('display') } catch {}
  if (param !== null) {
    const name = displayName(param)
    try { if (name) own.setItem(NAME, name); else own.removeItem(NAME) } catch {}
    return name
  }
  return displayName(get(own, NAME))
}

// moveTo takes another slot (or a temporary display) and reloads, so that
// every part of the page uses the new identity from the start. A window
// that keeps colliding stops moving and uses a temporary display. A page
// moves once, and not at all when it goes away: its lock request is aborted
// then (WebKitGTK, also one granted long ago), which says nothing about the
// slot, and `window` is already the window's next page, which would be moved.
let moving = false
let leaving = false
if (browser()) {
  window.addEventListener('pagehide', () => { leaving = true })
  window.addEventListener('pageshow', () => { leaving = false })
}
function moveTo (slot) {
  if (moving || leaving) return
  moving = true
  const store = local()
  const own = session()
  const moves = Number(get(own, MOVES)) || 0
  if (moves >= 3 && slot !== 'temp') slot = 'temp'
  set(own, MOVES, String(moves + 1))
  set(own, TAB, random()) // a duplicated tab becomes a window of its own
  set(own, SLOT, slot)
  if (slot !== 'temp') set(store, CLAIM + slot, JSON.stringify({ tab: get(own, TAB), at: Date.now(), since: Date.now() }))
  try { window.location.reload() } catch {}
}

// With Web Locks, the slot is confirmed by holding its lock. A lock that
// another window still holds after LOCK_WAIT_MS (a duplicated tab, or a
// window started at the same moment) sends this window to a free slot.
function confirmSlot (slot) {
  const locks = window.navigator?.locks
  if (!locks || typeof locks.request !== 'function') return
  const relocate = () => locks.query().then(state => {
    const held = new Set((state?.held || []).map(entry => entry.name))
    for (let n = 1; n <= MAX_SLOTS; n++) {
      if (!held.has(LOCK + n) && String(n) !== slot) return moveTo(String(n))
    }
    moveTo('temp')
  }).catch(() => moveTo('temp'))
  let options = { ifAvailable: true }
  try {
    const controller = new AbortController()
    window.setTimeout(() => controller.abort(), LOCK_WAIT_MS)
    options = { signal: controller.signal }
  } catch {}
  locks.request(LOCK + slot, options, lock => {
    if (lock) {
      set(session(), MOVES, '0')
      return new Promise(() => {}) // held for the page's lifetime
    }
    return relocate()
  }).catch(error => { if (error?.name === 'AbortError') relocate() })
}

// returnSlot moves to the lowest passed-over slot that no window holds or
// waits for: its claim was left behind by a program that ended unexpectedly,
// and its settings are this display's.
function returnSlot (slot) {
  const opened = justOpened()
  const locks = window.navigator?.locks
  if (slot === '1' || !locks || typeof locks.query !== 'function') return
  locks.query().then(state => {
    const taken = new Set([...(state?.held || []), ...(state?.pending || [])].map(entry => entry.name))
    for (let n = 1; n < Number(slot); n++) {
      if (taken.has(LOCK + n)) continue
      if (opened) set(session(), START, '1')
      return moveTo(String(n))
    }
  }).catch(() => {})
}

function claimSlot () {
  const store = local()
  const own = session()
  tab = get(own, TAB) || random()
  set(own, TAB, tab)
  if (!store) return '1'
  if (get(own, SLOT) === 'temp') {
    temporary = true
    return 'temp-' + tab
  }
  const since = Number(get(own, SINCE)) || Date.now()
  set(own, SINCE, String(since))
  const free = slot => {
    const claim = readClaim(store, slot)
    return !claim || claim.tab === tab || Date.now() - claim.at > STALE_MS
  }
  let slot = get(own, SLOT)
  let chosen = false
  if (!slotNumber(slot) || !free(slot)) {
    chosen = true
    slot = ''
    for (let n = 1; n <= MAX_SLOTS; n++) {
      if (free(String(n))) { slot = String(n); break }
    }
  }
  if (!slot) {
    temporary = true // every slot is taken: never share another's
    set(own, SLOT, 'temp')
    return 'temp-' + tab
  }
  const renew = () => set(store, CLAIM + slot, JSON.stringify({ tab, at: Date.now(), since }))
  renew()
  set(own, SLOT, slot)
  setInterval(() => {
    // Without Web Locks: if a live claim of an older window holds the slot
    // (for example after this window's timers were throttled), this window
    // yields; an older window keeps its slot.
    const claim = readClaim(store, slot)
    if (claim && claim.tab !== tab && Date.now() - claim.at <= STALE_MS && Number(claim.since) < since && !window.navigator?.locks) {
      for (let n = 1; n <= MAX_SLOTS; n++) {
        if (String(n) !== slot && free(String(n))) return moveTo(String(n))
      }
      return moveTo('temp')
    }
    renew()
  }, HEARTBEAT_MS)
  window.addEventListener('pagehide', () => {
    try { if (readClaim(store, slot)?.tab === tab) store.removeItem(CLAIM + slot) } catch {}
  })
  window.addEventListener('pageshow', renew)
  confirmSlot(slot)
  if (chosen) returnSlot(slot)
  return slot
}

// displayId names this display ('1', '2', …, 'name-<name>', or
// 'temp-<window>').
export function displayId () {
  if (identity) return identity
  if (!browser()) return 'server'
  named = chooseName()
  identity = named ? 'name-' + named : claimSlot()
  if (!temporary) migrate()
  return identity
}

// keepNamedAddress writes a named display's ?display=<name> back into the
// address after a navigation that dropped it (the router keeps its own
// state; only the visible address and its history entry change).
export function keepNamedAddress () {
  if (!browser() || !displayId() || !named) return
  try {
    const url = new URL(window.location.href)
    if (url.searchParams.get('display') === named) return
    url.searchParams.set('display', named)
    const as = url.pathname + url.search + url.hash
    const state = window.history.state && typeof window.history.state === 'object' ? { ...window.history.state, as } : window.history.state
    window.history.replaceState(state, '', as)
  } catch {}
}

const store = () => temporary ? session() : local()
const scoped = key => ROOT + displayId() + ':' + key

// displayStorage: this display's own key-value store, used in place of the
// shared localStorage keys of the original terminal.
export const displayStorage = {
  key: scoped,
  getItem (key) { const k = scoped(key); try { return store()?.getItem(k) ?? null } catch { return null } },
  setItem (key, value) { const k = scoped(key); try { store()?.setItem(k, String(value)) } catch {} },
  removeItem (key) { const k = scoped(key); try { store()?.removeItem(k) } catch {} },
  // Whether a storage event concerns this display's key.
  is (eventKey, key) { return eventKey === scoped(key) }
}

function migrate () {
  const store = local()
  if (!store) return
  try {
    if (store.getItem(scoped(PREFS)) !== null) return
    for (const key of LEGACY_LOCAL) {
      const value = store.getItem(key)
      if (value !== null && store.getItem(scoped(key)) === null) store.setItem(scoped(key), value)
    }
    const pages = {}
    const own = session()
    for (let i = 0; i < (own ? own.length : 0); i++) {
      const key = own.key(i)
      if (key && key.startsWith(LEGACY_PAGE_PREFIX)) {
        const section = key.slice(LEGACY_PAGE_PREFIX.length)
        const page = own.getItem(key)
        if (validPath(section) && validPath(page) && sectionPath(page) === section) pages[section] = page
      }
    }
    store.setItem(scoped(PREFS), JSON.stringify({ ...DEFAULTS, pages }))
  } catch {}
}

// validate returns a complete preference object; anything unreadable or out
// of shape falls back to its default, field by field.
export function validate (raw) {
  const v = raw && typeof raw === 'object' ? raw : {}
  const n = v.notifications && typeof v.notifications === 'object' ? v.notifications : {}
  const hidden = Array.isArray(v.hiddenTabs) ? [...new Set(v.hiddenTabs.filter(p => validPath(p) && sectionPath(p) === p))].slice(0, 32) : []
  const pages = {}
  if (v.pages && typeof v.pages === 'object') {
    for (const [section, page] of Object.entries(v.pages).slice(0, 32)) {
      if (validPath(section) && validPath(page) && sectionPath(page) === section) pages[section] = page
    }
  }
  const episode = value => typeof value === 'string' && value.length <= 64 ? value : ''
  return {
    version: 1,
    // 17 December: the fuel reserve warnings (low 25 %, critical 10 %) are
    // on unless this display switched them off; earlier saved switches keep
    // their values.
    notifications: { master: n.master !== false, fuel: n.fuel !== false, low: n.low !== false, critical: n.critical !== false },
    hiddenTabs: hidden,
    fuelDismissed: episode(v.fuelDismissed),
    lowDismissed: episode(v.lowDismissed),
    criticalDismissed: episode(v.criticalDismissed),
    lastPath: validPath(v.lastPath) ? v.lastPath : '',
    pages
  }
}

let cached = null
export function readPrefs () {
  if (!browser()) return validate(DEFAULTS)
  if (cached) return cached
  let raw = null
  try { raw = JSON.parse(displayStorage.getItem(PREFS)) } catch {}
  cached = validate(raw)
  return cached
}

export function updatePrefs (change) {
  const next = validate(change(readPrefs()))
  cached = next
  displayStorage.setItem(PREFS, JSON.stringify(next))
  try { window.dispatchEvent(new CustomEvent(PREFS_EVENT, { detail: next })) } catch {}
  return next
}

if (browser()) {
  window.addEventListener('storage', event => {
    if (event.key && displayStorage.is(event.key, PREFS)) {
      cached = null
      try { window.dispatchEvent(new CustomEvent(PREFS_EVENT, { detail: readPrefs() })) } catch {}
    }
  })
}

// The last page. The desktop terminal window always opens on START_PAGE and
// goes on to this display's last page. A reload can come in between (the
// return to its display above, or the wishlist's when the journal has told
// the ship), so the window remembers that it is still on its way, and the
// page it only passes through is not taken for the last one.
function justOpened () {
  try { return window.history.length === 1 && !document.referrer && performance.getEntriesByType('navigation')[0]?.type === 'navigate' } catch { return false }
}

// pageToRestore: the page a just opened window goes on to, or ''.
export function pageToRestore (path, known) {
  if (!browser() || moving) return ''
  const own = session()
  const { lastPath } = readPrefs()
  if (path === START_PAGE && (get(own, START) === '1' || justOpened()) && lastPath && lastPath !== path && known(lastPath) && !sectionHidden(lastPath)) {
    set(own, START, '1')
    return lastPath
  }
  try { own.removeItem(START) } catch {}
  return ''
}

// passingThrough: this page is only on the way there. Any other page ends
// the way, whoever opened it.
export function passingThrough (path) {
  if (!browser()) return false
  if (moving) return true
  const own = session()
  if (get(own, START) !== '1') return false
  if (path === START_PAGE) return true
  try { own.removeItem(START) } catch {}
  return false
}

// goToLastPage takes a just opened window to its last page. A route change
// can be cancelled by another one while the terminal starts, so it is asked
// for again until the window has left START_PAGE, by itself or by its user.
export function goToLastPage (router, known) {
  const last = pageToRestore(router.pathname, known)
  let left = last ? 5 : 0
  const go = () => {
    if (left-- <= 0 || !passingThrough(window.location.pathname)) return
    Promise.resolve(router.replace(last)).catch(() => {})
    window.setTimeout(go, 2000)
  }
  go()
}

// Section visibility. The sections themselves come from the primary
// navigation's registry; here only the hidden ones are known.
export const sectionOf = sectionPath
export function sectionHidden (path, prefs = readPrefs()) {
  return prefs.hiddenTabs.includes(sectionPath(path))
}
