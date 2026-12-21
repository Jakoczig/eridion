const test = require('node:test')
const assert = require('node:assert/strict')
const { harness } = require('../helpers/go-panel-harness.cjs')

// 21 December (clean-installation physical test): the first-run setup screen.
const services = ['frontier', 'edsm', 'edsm-reference', 'edastro', 'spansh', 'elitebgs', 'canonn', 'raven', 'eddn', 'inara'].map(id => ({
  capability: { id, read: id === 'eddn' ? [] : ['x'], upload: ['edsm', 'edastro', 'eddn', 'inara'].includes(id) ? ['travel'] : [], gate: id === 'frontier' ? 'Frontier developer approval required' : '', documentation: 'https://example.invalid' },
  config: id === 'spansh' ? { read: true } : {},
  state: 'idle'
}))
const accounts = { settings: { multiple: false, defaultFID: 'SYNTHETIC-W' }, cards: [{ fid: 'SYNTHETIC-W', name: 'Fixture Writer', default: true, active: true }] }

function setupHarness (journal = { Directory: 'C:\\Users\\Fixture\\Saved Games\\Frontier Developments\\Elite Dangerous' }) {
  const sent = []
  global.window = { fetch: async () => ({ ok: true, json: async () => journal }), addEventListener () {}, removeEventListener () {}, dispatchEvent () {}, confirm: () => true, location: { assign () {} } }
  const h = harness('go-first-run', name => name === 'getGoAccounts' ? accounts : name === 'getGoProviders' ? services : name === 'completeGoSetup' ? { completed: true, tested: ['spansh'] } : {})
  const send = h.props.sendEvent
  h.props.sendEvent = async (name, message) => { sent.push([name, message]); return send(name, message) }
  h.props.role = 'owner'
  return { h, sent }
}

test('every service is listed with its purpose and stays as it is until the owner sets it up', async () => {
  const { h, sent } = setupHarness()
  try {
    h.props.setup = { completed: false, profile: 'existing', existingSettings: ['providers.json'] }
    h.html(); await h.flush(); await h.flush()
    const html = h.html()
    for (const name of ['Frontier', 'EDSM account', 'EDSM public reference', 'EDAstro', 'Spansh', 'EliteBGS', 'Canonn', 'Raven', 'EDDN', 'Inara']) assert.match(html, new RegExp('<span>' + name + '</span>'), name)
    assert.match(html, /Optional live community event distribution/)
    assert.match(html, /<span>Spansh<\/span><small>Read<\/small>/, 'an existing permission is shown as it is')
    assert.match(html, /<span>EDDN<\/span><small>Off<\/small>/)
    assert.match(html, /<span>Frontier<\/span><small>Not available yet<\/small>/)
    assert.match(html, /Settings from an earlier version or a partly reset profile were found/)
    assert.match(html, /Found: <code>C:\\Users\\Fixture/)
    assert.match(html, /<button disabled="">Finish setup<\/button>/, 'finishing waits for the confirmations')
    assert.ok(h.elements('button').filter(b => b.props.className === 'go-provider-heading').every(b => b.props.disabled), 'services wait for the commander')
    assert.deepEqual(sent.filter(([name]) => !['getGoAccounts', 'getGoProviders'].includes(name)), [], 'the setup changed nothing by itself')
  } finally { h.unmount(); delete global.window }
})

test('confirming the journal and the commander finishes the setup without enabling anything', async () => {
  const { h, sent } = setupHarness()
  let done = null
  try {
    h.props.setup = { completed: false, profile: 'new' }
    h.props.onDone = v => { done = v }
    h.html(); await h.flush(); await h.flush()
    h.elements('button').find(b => b.props.children === 'Use this folder').props.onClick()
    h.html()
    h.elements('button').find(b => b.props.children === 'Use Fixture Writer').props.onClick()
    const html = h.html()
    assert.match(html, /Fixture Writer confirmed/)
    assert.ok(h.elements('button').filter(b => b.props.className === 'go-provider-heading' && b.props.disabled).length === 0)
    const finish = h.elements('button').find(b => b.props.children === 'Finish setup')
    assert.ok(!finish.props.disabled)
    await finish.props.onClick()
    assert.deepEqual(sent.find(([name]) => name === 'completeGoSetup'), ['completeGoSetup', { journalConfirmed: true, commanderConfirmed: true }])
    assert.ok(!sent.some(([name]) => ['configureGoProvider', 'setGoProviderCredential', 'connectGoFrontier'].includes(name)))
    assert.deepEqual(done, { completed: true, tested: ['spansh'] })
  } finally { h.unmount(); delete global.window }
})

test('setup rules', () => {
  const { h } = setupHarness()
  try {
    const { selectedCommander, serviceSummary, canFinish } = h.exports
    assert.equal(selectedCommander({ ...accounts, defaultRequired: true }), null, 'a pending default choice is not a commander')
    assert.equal(selectedCommander({ settings: { multiple: true }, cards: [{ fid: 'A', active: true }], choiceRequired: true }), null)
    assert.equal(selectedCommander({ settings: { multiple: true }, cards: [{ fid: 'A', active: false }, { fid: 'B', active: true }] }).fid, 'B')
    assert.equal(serviceSummary({ capability: {}, config: { upload: true, categories: ['carrier_destination'] } }), 'Write: carrier destination')
    assert.equal(serviceSummary({ capability: {}, config: { read: true, paused: true } }), 'Off')
    assert.equal(canFinish({ journalFound: false, journalConfirmed: false, commanders: 0, commanderConfirmed: false }), true, 'nothing found yet: finish and choose later')
    assert.equal(canFinish({ journalFound: true, journalConfirmed: false, commanders: 0, commanderConfirmed: false }), false)
    assert.equal(canFinish({ journalFound: true, journalConfirmed: true, commanders: 1, commanderConfirmed: false }), false)
  } finally { h.unmount(); delete global.window }
})

test('the launcher shows the setup until the host records it, then the usual launcher', async () => {
  for (const [setup, expectLauncher] of [[{ completed: false, profile: 'new' }, false], [{ completed: true }, true]]) {
    const h = harness('go-companion', name => name === 'getGoSetup' ? setup : name === 'getGoLauncher' ? { config: { closeMode: 'tray' }, native: true } : {})
    h.props.role = 'owner'
    try {
      h.html(); await h.flush(); await h.flush()
      const html = h.html()
      assert.equal(/>Settings<\/button>/.test(html), expectLauncher, JSON.stringify(setup))
      assert.equal(/Open Dashboard/.test(html), expectLauncher)
      assert.match(html, /ERIDION<\/h1>/)
    } finally { h.unmount() }
  }
})
