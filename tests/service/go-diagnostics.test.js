const test = require('node:test')
const assert = require('node:assert/strict')
const { harness } = require('../helpers/go-panel-harness.cjs')

// 22 December (maintainer): Settings › Advanced shows only the verbose
// logging switch while it is off, and every diagnostic tool while it is on.
function view (verbose, more = {}) {
  return { logging: { verbose }, publication: { available: true }, native: { openFolder: true }, queue: [], services: [{ id: 'spansh', read: ['system'], readConsent: true }], recent: [{ time: '2026-12-22T10:00:00Z', level: 'warn', event: 'fixture', msg: 'Synthetic record' }], ...more }
}

test('verbose logging reveals and hides the diagnostic tools at once', async t => {
  let host = view(false); const calls = []
  const h = harness('go-diagnostics')
  t.after(() => h.unmount())
  h.props.sendEvent = async (name, message) => {
    calls.push([name, message])
    if (name === 'setGoVerboseLogging') host = view(message.enabled)
    if (name === 'getG4FTargetTiming') return { values: {}, defaults: {}, limits: [] }
    return structuredClone(host)
  }
  const settle = async () => { h.html(); await h.flush(); h.html(); await h.flush(); return h.html() }
  const toggle = async enabled => { h.elements('input').find(i => i.props.type === 'checkbox').props.onChange({ target: { checked: enabled } }); return settle() }
  let html = await settle()
  assert.match(html, /Verbose logging/)
  assert.doesNotMatch(html, /<button|<select|<details|role="list"|<h3|Spansh/, 'only the switch')
  html = await toggle(true)
  for (const tool of ['Test all services', 'Copy diagnostics', 'Export sanitized log', 'Open log folder', 'Spansh targeting timings', 'Diagnostic log (1 recent entries)', 'Synthetic record']) assert.ok(html.includes(tool), tool)
  html = await toggle(false)
  assert.doesNotMatch(html, /<button|<select|<details|Spansh/)
  assert.deepEqual(calls.filter(([n]) => !/^get/.test(n)), [['setGoVerboseLogging', { enabled: true }], ['setGoVerboseLogging', { enabled: false }]], 'hiding changes nothing else')
})

test('a log that cannot be written is reported without verbose logging', async t => {
  const h = harness('go-diagnostics')
  t.after(() => h.unmount())
  h.props.sendEvent = async () => view(false, { logging: { verbose: false, writeFailing: true } })
  h.html(); await h.flush()
  assert.match(h.html(), /role="alert">The log file cannot be written/)
})
