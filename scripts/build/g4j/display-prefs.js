// Per-display preferences (16 December).
//
// Every terminal (the main terminal and each paired display) keeps its own
// presentation preferences: theme colours and contrast, visible tabs, the
// notification switches, the LandingPad switch, automatic exploration
// switching with the Galaxy Map during FSD, the last page and each tab's
// remembered subpage. They persist across refresh, browser close and host
// or ERIDION restarts.
//
// Displays on one device share the origin's localStorage, so each display
// has a stable identity and its own namespace:
//   - an explicit ?display=<name> in the address (for a bookmark or a
//     shortcut that should always be the same display), otherwise
//   - the lowest display slot no other open window on this origin holds.
//     A window keeps its slot across reloads (sessionStorage) and announces
//     it with a heartbeat; a slot whose holder closed is free again, so the
//     same windows reopened get the same preferences back.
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
const HEARTBEAT_MS = 5000
const STALE_MS = 15000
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
  notifications: Object.freeze({ master: true, fuel: true }),
  hiddenTabs: Object.freeze([]),
  fuelDismissed: '',
  lastPath: '',
  pages: Object.freeze({})
})

const browser = () => typeof window !== 'undefined'
function local () { try { return window.localStorage } catch { return null } }
function session () { try { return window.sessionStorage } catch { return null } }
const random = () => Math.random().toString(36).slice(2, 10) + Date.now().toString(36)
const sectionPath = path => '/' + String(path || '').split(/[?#]/, 1)[0].split('/')[1]?.toLowerCase()
const validPath = path => typeof path === 'string' && path.length <= 200 && /^\/[a-z0-9-]+(\/[a-z0-9-[\]]+)*$/.test(path)

let identity = null
let tab = null

function readClaim (store, slot) {
  try {
    const claim = JSON.parse(store.getItem(CLAIM + slot))
    return claim && typeof claim.tab === 'string' && Number.isFinite(claim.at) ? claim : null
  } catch { return null }
}

function claimSlot () {
  const store = local()
  const own = session()
  tab = (own && own.getItem(TAB)) || random()
  try { own && own.setItem(TAB, tab) } catch {}
  if (!store) return '1'
  const free = slot => {
    const claim = readClaim(store, slot)
    return !claim || claim.tab === tab || Date.now() - claim.at > STALE_MS
  }
  let slot = own && own.getItem(SLOT)
  if (!/^[1-9][0-9]?$/.test(slot || '') || !free(slot)) {
    slot = '1'
    for (let n = 1; n <= MAX_SLOTS; n++) {
      if (free(String(n))) { slot = String(n); break }
    }
  }
  const renew = () => { try { store.setItem(CLAIM + slot, JSON.stringify({ tab, at: Date.now() })) } catch {} }
  renew()
  try { own && own.setItem(SLOT, slot) } catch {}
  setInterval(renew, HEARTBEAT_MS)
  window.addEventListener('pagehide', () => {
    try { if (readClaim(store, slot)?.tab === tab) store.removeItem(CLAIM + slot) } catch {}
  })
  window.addEventListener('pageshow', renew)
  return slot
}

// displayId names this display ('1', '2', … or 'name-<name>').
export function displayId () {
  if (identity) return identity
  if (!browser()) return 'server'
  let named = ''
  try { named = new URLSearchParams(window.location.search).get('display') || '' } catch {}
  named = named.toLowerCase().replace(/[^a-z0-9-]/g, '').slice(0, 32)
  identity = named ? 'name-' + named : claimSlot()
  migrate()
  return identity
}

const scoped = key => ROOT + displayId() + ':' + key

// displayStorage: this display's own key-value store, used in place of the
// shared localStorage keys of the original terminal.
export const displayStorage = {
  key: scoped,
  getItem (key) { try { return local()?.getItem(scoped(key)) ?? null } catch { return null } },
  setItem (key, value) { try { local()?.setItem(scoped(key), String(value)) } catch {} },
  removeItem (key) { try { local()?.removeItem(scoped(key)) } catch {} },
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
  return {
    version: 1,
    notifications: { master: n.master !== false, fuel: n.fuel !== false },
    hiddenTabs: hidden,
    fuelDismissed: typeof v.fuelDismissed === 'string' && v.fuelDismissed.length <= 64 ? v.fuelDismissed : '',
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

// Section visibility. The sections themselves come from the primary
// navigation's registry; here only the hidden ones are known.
export const sectionOf = sectionPath
export function sectionHidden (path, prefs = readPrefs()) {
  return prefs.hiddenTabs.includes(sectionPath(path))
}
