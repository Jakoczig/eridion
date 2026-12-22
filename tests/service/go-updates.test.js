const test = require('node:test')
const assert = require('node:assert/strict')
const { harness } = require('../helpers/go-panel-harness.cjs')

// Launcher › Settings › General › Updates. The host keeps the rules; the
// page shows its state and never starts a download or an installation.
const OFFER = { version: '1.1.0', released: '2027-01-31', size: 40 * 1048576, notes: ['Synthetic change'], postponed: false, failed: false }
const base = { version: '1.0.0-rc.1+0123456789ab', installed: true, configured: true, automatic: true, phase: 'idle' }

function rig (t, state) {
  const calls = []; let host = { ...base, ...state }
  const h = harness('go-updates')
  t.after(() => h.unmount())
  h.props.sendEvent = async (name, message) => {
    calls.push([name, message])
    if (h.fail && name !== 'getGoUpdates') throw new Error(h.fail)
    if (name === 'setGoUpdates') host.automatic = message.automatic
    return structuredClone(host)
  }
  const settle = async () => { h.html(); await h.flush(); return h.html() }
  const press = async label => { const b = h.elements('button').find(b => b.props.children === label); assert.ok(b, 'no button ' + label); b.props.onClick(); return settle() }
  return { h, settle, press, set: s => { host = { ...base, ...s } }, actions: () => calls.filter(([n]) => n !== 'getGoUpdates'), labels: () => h.elements('button').map(b => b.props.children) }
}

test('up to date: the version, the check and the automatic check', async t => {
  const r = rig(t, { checked: '2026-12-22T10:00:00Z' })
  const html = await r.settle()
  assert.match(html, /<h3>Updates<\/h3><small>Up to date/)
  assert.match(html, /Installed version<\/span><strong title="2\.2\.0-rc\.1\+0123456789ab">2\.2\.0-rc\.1</)
  assert.deepEqual(r.labels(), ['Check for updates'])
  assert.match(html, /never downloads or installs one without your approval/)
  const box = r.h.elements('input')[0]
  assert.equal(box.props.checked, true)
  box.props.onChange({ target: { checked: false } })
  await r.settle()
  assert.deepEqual(r.actions(), [['setGoUpdates', { automatic: false }]])
})

test('an available version is shown and only downloaded on request', async t => {
  const r = rig(t, { phase: 'available', offer: OFFER, checked: '2026-12-22T10:00:00Z' })
  const html = await r.settle()
  for (const text of ['Update available', '1.1.0', '40.00 MiB', 'What is new', 'Synthetic change']) assert.ok(html.includes(text), text)
  assert.deepEqual(r.labels(), ['Download update', 'Not now', 'Check for updates'])
  assert.deepEqual(r.actions(), [], 'nothing starts by itself')
  r.set({ phase: 'downloading', offer: OFFER, done: 10 * 1048576 })
  const progress = await r.press('Download update')
  assert.deepEqual(r.actions(), [['downloadGoUpdate', {}]])
  assert.match(progress, /<progress max="100" value="25"/)
  assert.match(progress, /10\.00 MiB of 40\.00 MiB/)
  assert.deepEqual(r.labels(), ['Cancel'])
})

test('installing needs a second, informed confirmation', async t => {
  const r = rig(t, { phase: 'ready', offer: OFFER })
  await r.settle()
  let html = await r.press('Install and restart')
  assert.deepEqual(r.actions(), [])
  assert.match(html, /will close and start again/)
  html = await r.press('Cancel')
  assert.doesNotMatch(html, /will close and start again/)
  await r.press('Install and restart')
  await r.press('Close and install now')
  assert.deepEqual(r.actions(), [['installGoUpdate', {}]])
})

test('errors, a portable copy, a failed version and a build without a source', async t => {
  const r = rig(t, { phase: 'available', offer: { ...OFFER, failed: true }, error: { code: 'storage', text: 'There is not enough free disk space for the update.' } })
  let html = await r.settle()
  assert.match(html, /role="alert">There is not enough free disk space/)
  assert.match(html, /did not start on this computer before/)
  r.h.fail = 'This game session is being shared. Stop sharing or end the session first.'
  assert.match(await r.press('Not now'), /role="alert">This game session is being shared/)
  const portable = rig(t, { installed: false, phase: 'available', offer: OFFER })
  html = await portable.settle()
  assert.deepEqual(portable.labels(), ['Open download page', 'Not now', 'Check for updates'])
  assert.match(html, /This is a portable copy/)
  const none = rig(t, { configured: false })
  html = await none.settle()
  assert.deepEqual(none.labels(), [])
  assert.match(html, /no update source/)
  assert.doesNotMatch(html, /type="checkbox"/)
})

test('how the last update ended', async t => {
  const r = rig(t, { result: { outcome: 'rolled_back', version: '1.1.0', from: '1.0.0', reason: 'The new version ended while starting.' } })
  assert.match(await r.settle(), /Version 2\.3\.0 was not kept: The new version ended while starting\. The previous version runs again\./)
  await r.press('OK')
  assert.deepEqual(r.actions(), [['dismissGoUpdateResult', {}]])
})

test('the first page names a new version until it is postponed', async t => {
  let state = { ...base, phase: 'available', offer: OFFER }
  const h = harness('go-updates', undefined, 'UpdateNotice')
  t.after(() => h.unmount())
  let opened = 0
  h.props.onOpen = () => opened++
  h.props.sendEvent = async () => structuredClone(state)
  h.html(); await h.flush()
  assert.match(h.html(), /ERIDION 2\.3\.0 is available/)
  h.elements('button')[0].props.onClick()
  assert.equal(opened, 1)
  state = { ...state, offer: { ...OFFER, postponed: true } }
  const later = harness('go-updates', undefined, 'UpdateNotice')
  t.after(() => later.unmount())
  later.props.sendEvent = h.props.sendEvent
  later.html(); await later.flush()
  assert.equal(later.html(), '')
})
