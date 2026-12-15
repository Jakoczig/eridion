const test = require('node:test')
const assert = require('node:assert/strict')
const fs = require('node:fs')
const path = require('node:path')
const vm = require('node:vm')

// 14 December: the terminal motion rules (scripts/build/g4i/motion-state.js),
// independent of the browser. The browser suite (g4i-motion-visual.cjs)
// checks the rendered presentation.
const root = path.join(__dirname, '..', '..')
const source = fs.readFileSync(path.join(root, 'scripts/build/g4i/motion-state.js'), 'utf8')
const motion = vm.runInNewContext(source.replaceAll('export const ', 'const ').replaceAll('export function ', 'function ') +
  '\n({ CYCLE_MS, INITIALIZING_MS, WELCOME_MS, FADE_MS, pagePath, redirectStub, shouldTransition, welcomeName, startupState })')

test('the approved timing: one 1 s cycle, 2 s initializing, 1.5 s welcome', () => {
  assert.equal(motion.CYCLE_MS, 1000)
  assert.equal(motion.INITIALIZING_MS, 2000)
  assert.equal(motion.WELCOME_MS, 1500)
  // Line endings as checked out (CRLF on Windows) are normalised.
  const loader = fs.readFileSync(path.join(root, 'src/client/css/ui/loader.css'), 'utf8').replaceAll('\r\n', '\n')
  const css = fs.readFileSync(path.join(root, 'scripts/build/g4i/motion.css'), 'utf8').replaceAll('\r\n', '\n')
  // The transition lasts exactly one period of the emblem's animation.
  assert.match(loader, /\.eridion-loader__part \{\n {2}animation: loader__arrow-blink 1s infinite;/)
  // 15 December: the fade-in is CSS, the hold and fade-out follow the 1 s
  // cycle in the component (and wait for a page still preparing its data);
  // previously one 1 s CSS animation.
  assert.match(css, /animation: eridion-transition-in \.2s ease backwards;/)
  assert.match(css, /\.eridion-transition--out \{\n {2}opacity: 0;/)
  assert.match(fs.readFileSync(path.join(root, 'scripts/build/g4i/motion.js'), 'utf8'), /later\(finish, CYCLE_MS - FADE_OUT_MS\)/)
  assert.match(loader, /prefers-reduced-motion: reduce/)
  assert.match(css, /prefers-reduced-motion: reduce/)
  // The presentation never restyles the emblem itself.
  assert.doesNotMatch(css, /eridion-loader__part|fill:|stroke:/)
})

test('one transition per actual page change only', () => {
  const t = motion.shouldTransition
  assert.equal(t('/ship/status', '/ship/modules'), true)
  assert.equal(t('/ship/status', '/ship/status'), false, 'same page')
  assert.equal(t('/ship/status', '/ship/status?tab=2'), false, 'query only')
  assert.equal(t('/ship/status/', '/ship/status#x'), false, 'slash and hash')
  assert.equal(t('/', '/index'), false)
  assert.equal(t(null, '/ship/status'), false, 'first page')
  assert.equal(t('/ship/status', '/nav/galaxy', { startup: true }), false, 'during startup')
  assert.equal(t('/ship/status', '/nav/galaxy', { reducedMotion: true }), false, 'reduced motion')
  assert.equal(motion.pagePath('/exploration/system.html?x=1'), '/exploration/system')
  // A section button goes through its redirect stub (/nav, then /nav/map):
  // one page change, counted when /nav/map shows.
  assert.equal(t('/ship/status', '/nav'), false)
  assert.equal(t('/ship/status', '/nav/map'), true)
  assert.equal(motion.redirectStub('/'), true)
  assert.equal(motion.redirectStub('/eng/'), true)
  assert.equal(motion.redirectStub('/eng/blueprints'), false)
})

test('the startup presentation never shows a false success', () => {
  const s = motion.startupState
  const at = 1000
  // Initializing for at least 2 s, even when everything is ready.
  assert.equal(s({ now: at + 1999, startedAt: at, connected: true, prepared: true }).phase, 'initializing')
  // Connected but the initial data is not prepared: still initializing.
  assert.equal(s({ now: at + 5000, startedAt: at, connected: true, prepared: false }).phase, 'initializing')
  // Host unavailable: waiting, never success.
  for (const now of [at + 2000, at + 60000]) {
    assert.equal(s({ now, startedAt: at, connected: false, prepared: true }).phase, 'waiting')
  }
  // Success at 2 s, then the welcome for 1.5 s, then done.
  const success = s({ now: at + 2000, startedAt: at, connected: true, prepared: true })
  assert.equal(success.phase, 'success')
  assert.equal(success.successAt, at + 2000)
  assert.equal(s({ now: at + 3499, startedAt: at, connected: true, prepared: true, successAt: success.successAt }).phase, 'success')
  assert.equal(s({ now: at + 3500, startedAt: at, connected: true, prepared: true, successAt: success.successAt }).phase, 'done')
  // A connection lost during the welcome ends it; the terminal's own
  // disconnected loader takes over (no success without a connection).
  assert.equal(s({ now: at + 2100, startedAt: at, connected: false, prepared: true, successAt: success.successAt }).phase, 'done')
  // A pairing request ends it at once, whatever the state.
  assert.equal(s({ now: at + 10, startedAt: at, connected: false, prepared: false, pairing: true }).phase, 'done')
})

test('only a verified commander name is welcomed', () => {
  assert.equal(motion.welcomeName('Jack Stelee'), 'Jack Stelee')
  assert.equal(motion.welcomeName('  Fixture  '), 'Fixture')
  for (const bad of [undefined, null, '', '   ', 42, 'x'.repeat(65), 'Bad\nName']) {
    assert.equal(motion.welcomeName(bad), null)
  }
})

test('the startup and transitions reuse the loader emblem', () => {
  const component = fs.readFileSync(path.join(root, 'scripts/build/g4i/motion.js'), 'utf8')
  const loader = fs.readFileSync(path.join(root, 'src/client/components/loader.js'), 'utf8')
  assert.match(component, /import \{ EridionEmblem \} from 'components\/loader'/)
  assert.equal((component.match(/<EridionEmblem /g) || []).length, 2)
  assert.doesNotMatch(component, /<svg|<path|<circle/, 'no second emblem drawing')
  assert.match(loader, /export function EridionEmblem/)
  assert.match(loader, /<EridionEmblem \/>/)
  // The prototype's commander is never part of the product.
  assert.doesNotMatch(component, /Stelee/)
})
