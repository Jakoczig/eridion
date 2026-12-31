// ERIDION terminal motion (14 December 2026, maintainer-approved concept):
// the rules of the startup presentation and the page transition, without
// any browser or React dependency, so they are tested directly
// (tests/build/g4i-motion.test.cjs). Staged as lib/g4i-motion-state.js.

// One period of the approved emblem animation (loader.css, 1 s).
export const CYCLE_MS = 1000
// Startup: at least INITIALIZING_MS of INITIALIZING, then WELCOME_MS of
// SUCCESS and the welcome, then FADE_MS to the terminal.
export const INITIALIZING_MS = 2000
export const WELCOME_MS = 1500
export const FADE_MS = 250

// pagePath is the page a URL shows: its path without query, hash or a
// trailing slash ("/" for the index). Query changes are not page changes.
export function pagePath (url) {
  let path = String(url || '').split('#')[0].split('?')[0]
  if (!path.startsWith('/')) path = '/' + path
  path = path.replace(/\/index$/, '/').replace(/\.html$/, '')
  if (path.length > 1) path = path.replace(/\/+$/, '')
  return path || '/'
}

// redirectStub: the index and the section roots (/nav, /ship, ...) render
// nothing and at once replace themselves with the section's first page, so
// passing through one is not a page change of its own.
export function redirectStub (url) {
  const path = pagePath(url)
  return path === '/' || /^\/[^/]+$/.test(path)
}

// shouldTransition: one transition for each actual page change; none for
// the first page, a redirect stub, the same page again, during the startup
// presentation or with reduced motion. previous is the last page shown
// (never a stub).
export function shouldTransition (previous, next, { startup = false, reducedMotion = false } = {}) {
  if (startup || reducedMotion || !previous || !next || redirectStub(next)) return false
  return pagePath(previous) !== pagePath(next)
}

// welcomeName accepts only a verified commander name from the host's
// projection; anything else gives the neutral state (null).
export function welcomeName (name) {
  if (typeof name !== 'string') return null
  const trimmed = name.trim()
  // eslint-disable-next-line no-control-regex
  if (!trimmed || trimmed.length > 64 || /[\u0000-\u001f\u007f]/.test(trimmed)) return null
  return trimmed
}

// startupState is the presentation at time now. successAt is the time
// SUCCESS was first shown (0 before). SUCCESS needs an authenticated
// connection and the initial data (prepared) after the minimum
// INITIALIZING time; it is never shown while the host is unavailable, and
// a connection lost during the welcome ends the presentation (the terminal's
// own disconnected loader takes over). A pairing request ends it at once.
export function startupState ({ now, startedAt, connected, prepared, successAt = 0, pairing = false }) {
  if (pairing) return { phase: 'done', successAt }
  if (successAt) {
    if (!connected || now - successAt >= WELCOME_MS) return { phase: 'done', successAt }
    return { phase: 'success', successAt }
  }
  const elapsed = now - startedAt
  if (connected && prepared && elapsed >= INITIALIZING_MS) return { phase: 'success', successAt: now }
  if (!connected && elapsed >= INITIALIZING_MS) return { phase: 'waiting', successAt: 0 }
  return { phase: 'initializing', successAt: 0 }
}
