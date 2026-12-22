const test = require('node:test')
const assert = require('node:assert/strict')
const { harness } = require('../helpers/go-panel-harness.cjs')
test('provider consent persists only after confirmation and write remains staged without categories', async () => {
  const previous = global.window
  const requests = []; let accept = false
  global.window = { confirm: () => accept }
  const h = harness('go-provider-settings', null, 'CompactProvider')
  h.props.value = { capability: { id: 'eddn', read: ['reference'], upload: ['travel'] }, config: { read: false, upload: false, categories: [] } }
  h.props.refresh = async () => {}
  h.props.sendEvent = async (name, data) => { requests.push({ name, data }) }
  try {
    h.html(); await h.elements('input')[0].props.onChange({ target: { checked: true } }); assert.equal(requests.length, 0)
    accept = true; await h.elements('input')[0].props.onChange({ target: { checked: true } }); assert.equal(requests[0].name, 'configureGoProvider'); assert.equal(requests[0].data.config.read, true)
    h.html(); await h.elements('input')[1].props.onChange({ target: { checked: true } }); h.html(); assert.equal(requests.length, 1)
    const category = h.elements('input').at(-1); assert.equal(category.props.checked, false)
    await category.props.onChange({ target: { checked: true } }); assert.equal(requests[1].data.config.upload, true); assert.deepEqual(requests[1].data.config.categories, ['travel'])
  } finally { h.unmount(); global.window = previous }
})
test('failed consent persistence retains unchecked persisted state and reports failure', async () => {
  const previous = global.window; global.window = { confirm: () => true }
  const h = harness('go-provider-settings', null, 'CompactProvider'); h.props.value = { capability: { id: 'spansh', read: ['system'], upload: [] }, config: {} }; h.props.refresh = async () => {}; h.props.sendEvent = async () => { throw Error('Storage unavailable') }
  try { h.html(); await h.elements('input')[0].props.onChange({ target: { checked: true } }); assert.match(h.html(), /Storage unavailable/); assert.equal(h.elements('input')[0].props.checked, false) } finally { h.unmount(); global.window = previous }
})
test('single-account settings always show the active verified card and only launcher offers portrait editing', async () => {
  for (const launcher of [false, true]) {
    const h = harness('go-accounts', () => ({ settings: { multiple: false }, cards: [{ fid: 'FIXTURE-A', name: 'Fixture A', shipType: 'Cobra', system: 'Sol', active: true }] }))
    h.props.launcher = launcher
    try { h.html(); await h.flush(); const html = h.html(); assert.match(html, /Fixture A/); assert.match(html, /Cobra/); assert.match(html, /Sol/); assert.equal(html.includes('Change portrait'), launcher); assert.doesNotMatch(html, /type="file"/) } finally { h.unmount() }
  }
})
test('settings opened during the journal import show the commander once it completes', async () => {
  let cards = []
  let reads = 0
  const h = harness('go-accounts', () => { reads++; return { settings: { multiple: false }, cards } })
  h.props.launcher = true
  const listeners = {}
  h.props.eventListener = (name, callback) => { listeners[name] = callback; return () => { delete listeners[name] } }
  const wait = () => new Promise(resolve => setTimeout(resolve, 260))
  try {
    h.html(); await h.flush(); assert.doesNotMatch(h.html(), /Fixture A/)
    listeners.journalSummaryChanged({ importInProgress: true, lastEventType: 'Scan', lastEventAt: 'a' }); await wait()
    cards = [{ fid: 'FIXTURE-A', name: 'Fixture A', active: true }]
    listeners.journalSummaryChanged({ importInProgress: false, lastEventType: 'Scan', lastEventAt: 'b' }); await wait(); await h.flush()
    assert.match(h.html(), /Fixture A/)
    // Play does not reload the settings page with every journal event.
    const settled = reads
    listeners.journalSummaryChanged({ importInProgress: false, lastEventType: 'FSDJump', lastEventAt: 'c' }); await wait()
    assert.equal(reads, settled)
  } finally { h.unmount() }
  assert.deepEqual(Object.keys(listeners), [])
})
test('launcher shows the default commander without a select step and asks once when ambiguous', async () => {
  const cards = [{ fid: 'FIXTURE-A', name: 'Fixture A', active: false, default: false }, { fid: 'FIXTURE-B', name: 'Fixture B', active: true, default: true }]
  let h = harness('go-accounts', () => ({ settings: { multiple: false, defaultFID: 'FIXTURE-B' }, cards, choiceRequired: false, defaultRequired: false }))
  h.props.cardsOnly = true
  try { h.html(); await h.flush(); const html = h.html(); assert.match(html, /aria-label="Default commander"/); assert.match(html, /Fixture B/); assert.doesNotMatch(html, /Fixture A/); assert.doesNotMatch(html, /<button|<article/) } finally { h.unmount() }
  const requests = []
  const ambiguous = { settings: { multiple: false }, cards: cards.map(c => ({ ...c, default: false })), choiceRequired: true, defaultRequired: true }
  h = harness('go-accounts', () => ambiguous)
  h.props.cardsOnly = true
  h.props.sendEvent = async (name, data) => { requests.push({ name, data }); return name === 'setGoAccounts' ? { settings: { multiple: false, defaultFID: data.default }, cards, choiceRequired: false, defaultRequired: false } : ambiguous }
  const previous = global.window; global.window = { dispatchEvent: () => {}, location: { assign: () => {} } }
  try {
    h.html(); await h.flush(); const html = h.html(); assert.match(html, /Choose default commander/); assert.match(html, /Fixture A/); assert.match(html, /Fixture B/)
    const choose = h.elements('button').find(b => b.props.children === 'Use as default'); await choose.props.onClick()
    const save = requests.find(r => r.name === 'setGoAccounts'); assert.deepEqual(save.data, { multiple: false, selected: '', default: 'FIXTURE-A' })
  } finally { h.unmount(); global.window = previous }
})
test('compact provider cards expose no requests or credential fields until expanded and are absent for viewers', async () => {
  const h = harness('go-provider-settings', () => [{ capability: { id: 'frontier', read: ['profile'], upload: [] }, config: {}, state: 'disabled' }])
  try {
    assert.equal(h.html(), '')
    h.props.role = 'owner'; h.html(); await h.flush()
    const html = h.html(); assert.match(html, /Frontier/); assert.doesNotMatch(html, /Read profile|Save consent|type="password"/)
    // 19 December (maintainer request): the separate EDSM lookups switch
    // merged into EDSM public reference (it previously added getGoCommunity
    // here), and the dots read the host's service round, which never starts
    // a check (getGoServiceRound).
    assert.ok(h.calls.every(n => n === 'getGoProviders' || n === 'getGoServiceRound'))
  } finally { h.unmount() }
})
test('launcher journal labels distinguish cached history from a running game', () => {
  const h = harness('go-launcher-status')
  try {
    const label = h.exports.journalLabel
    assert.equal(label({ sourceState: 'waiting_game', cached: true }), 'Waiting for game to start')
    assert.equal(label({ sourceState: 'live', cached: true }), 'Cached journal history')
    assert.equal(label({ sourceState: 'live', importInProgress: true }), 'Loading journal history')
    assert.equal(label({ sourceState: 'live' }), 'Journal connected')
    assert.match(label({ sourceState: 'permission_error' }), /permission/i)
  } finally { h.unmount() }
})
// 19 December (maintainer request): the dots follow the host's service
// round, not a comparison with the time the panel opened (providerHealth,
// whose test this replaces). A historical success is never shown as
// verified: only a check of this run is ("online").
test('service dots follow the authoritative service round', () => {
  const h = harness('go-launcher-status')
  try {
    const { serviceDot, serviceTooltip } = h.exports
    assert.equal(serviceDot(undefined), 'disabled')
    assert.equal(serviceDot({ state: 'disabled' }), 'disabled')
    assert.equal(serviceDot({ state: 'online' }), 'verified')
    for (const state of ['checking', 'deferred', 'rate_limited', 'waiting_session', 'unverified', 'uncertain']) assert.equal(serviceDot({ state }), 'pending', state)
    for (const state of ['unavailable', 'authentication_required', 'not_connected', 'delivery_failed']) assert.equal(serviceDot({ state }), 'error', state)
    assert.equal(serviceTooltip(undefined), 'Disabled')
    const at = '2026-12-19T12:34:00Z'
    const time = new Date(Date.parse(at)).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })
    assert.equal(serviceTooltip({ state: 'online', reason: 'Frontier account access works.', at }), 'Online · Frontier account access works. · Checked ' + time)
    assert.equal(serviceTooltip({ state: 'rate_limited', reason: 'Frontier asked ERIDION to wait.', detail: at, at: '2026-12-19T12:00:00Z' }), 'Rate limited · Frontier asked ERIDION to wait. · Next attempt ' + time)
    assert.equal(serviceTooltip({ state: 'not_connected', reason: 'Connect Frontier first.' }), 'Not connected · Connect Frontier first.')
  } finally { h.unmount() }
})
