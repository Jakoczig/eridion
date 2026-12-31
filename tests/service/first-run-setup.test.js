const test = require('node:test')
const assert = require('node:assert/strict')
const { harness } = require('../helpers/go-panel-harness.cjs')

// 22 December (approved concept): the first launch. A synthetic host answers
// the page's requests; nothing here contacts a service. (These tests replaced
// those of the 21 December setup page, by the maintainer's mandate.)
const CAPS = {
  frontier: [['profile'], []],
  edsm: [['flightlog'], ['travel', 'exploration', 'loadout', 'materials', 'ranks']],
  'edsm-reference': [['nearby'], []],
  edastro: [['system'], ['biology', 'carrier', 'carrier_destination']],
  eddn: [[], ['travel', 'exploration', 'commodities', 'shipyard', 'outfitting']],
  inara: [['profile'], ['travel', 'loadout']],
  spansh: [['system'], []],
  elitebgs: [['systems'], []],
  raven: [['system'], []],
  canonn: [['guardian'], []]
}
const ORDER = ['frontier', 'edsm', 'edsm-reference', 'edastro', 'eddn', 'inara', 'spansh', 'elitebgs', 'raven', 'canonn']
const ONE = { settings: { multiple: false, defaultFID: 'SYNTHETIC-W' }, cards: [{ fid: 'SYNTHETIC-W', name: 'Fixture Writer', default: true, active: true }] }
const VERIFIED = { game: 'verified', journal: 'verified', commanders: 'found' }

function rig (t, options = {}) {
  t.mock.timers.enable({ apis: ['setTimeout', 'Date'], now: 1e12 })
  const host = {
    checks: { ...VERIFIED },
    step: '',
    accounts: structuredClone(ONE),
    configs: {},
    proposals: [], // a used profile; new ones: NEW
    stored: {},
    gates: {},
    authorization: '',
    tests: {},
    testStatus: 'success',
    queue: [],
    controls: { supported: true, platform: 'windows', config: { enabled: false, preset: '', gearKey: '', mapKey: '' } },
    preview: { state: 'compatible', changes: [] },
    setup: null,
    completeError: '',
    done: null,
    journalReply: null,
    ...options
  }
  const sent = []
  const providers = () => ORDER.map(id => ({ capability: { id, read: CAPS[id][0], upload: CAPS[id][1], gate: host.gates[id] || '' }, config: host.configs[id] || {}, credentialStored: !!host.stored[id], authorization: id === 'frontier' ? host.authorization : undefined }))
  const answer = (name, message) => {
    switch (name) {
      case 'getGoSetup': return { completed: false, profile: 'new', step: host.step, proposals: [...host.proposals], checks: { ...host.checks } }
      case 'checkGoSetup': return { completed: false, checks: { ...host.checks } }
      case 'setGoSetupStep': if (message.decided) host.proposals = host.proposals.filter(id => 'service:' + id !== message.step); return { saved: true }
      case 'getGoAccounts': return structuredClone(host.accounts)
      case 'setGoAccounts': host.accounts.cards.forEach(c => { c.default = c.fid === message.default }); host.accounts.settings.defaultFID = message.default; host.accounts.defaultRequired = false; return structuredClone(host.accounts)
      case 'getGoProviders': return providers()
      case 'configureGoProvider': host.configs[message.id] = message.config; return providers()
      case 'setGoProviderCredential': host.stored[message.id] = true; return providers()
      case 'disconnectGoProvider': delete host.stored[message.id]; host.configs[message.id] = { paused: true }; return providers()
      case 'connectGoFrontier': if (host.connectError) throw new Error(host.connectError); host.authorization = 'pending'; return { started: true }
      case 'testGoService': host.tests[message.id] = { status: host.testStatus, at: 'T' + sent.length }; return { started: [message.id] }
      case 'getGoDiagnostics': return { services: Object.entries(host.tests).map(([id, lastTest]) => ({ id, lastTest })), queue: host.queue }
      case 'getG4FGameSettings': return structuredClone(host.controls)
      case 'setG4FGameSettings': host.controls.config = message; return structuredClone(host.controls)
      case 'previewG4FTargeting': return structuredClone(host.preview)
      case 'setupG4FTargeting': if (host.applyError) throw new Error(host.applyError); host.preview = { state: 'compatible', changes: [] }; return {}
      case 'completeGoSetup': if (host.completeError) throw new Error(host.completeError); return { completed: true, tested: [] }
      case 'chooseGoGameFolder': return host.locate()
      case 'chooseGoJournalFolder': return host.browse
    }
    return {}
  }
  global.window = { fetch: async (url, o) => host.journalReply(JSON.parse(o.body)), addEventListener () {}, removeEventListener () {}, dispatchEvent () {}, matchMedia: () => ({ matches: false }), requestAnimationFrame: f => f() }
  const h = harness('go-first-run')
  h.props.sendEvent = async (name, message) => { sent.push([name, message]); return answer(name, message) }
  h.props.setup = { completed: false }
  h.props.onDone = v => { host.done = v }
  const settle = async (ms = 0) => { h.html(); for (let i = 0; i < 6; i++) { await h.flush(); if (ms) t.mock.timers.tick(ms / 6); await h.flush() } return h.html() }
  const label = b => [].concat(b.props.children).filter(c => typeof c === 'string').join('')
  const button = name => h.elements('button').find(b => label(b) === name)
  const press = async (name, ms) => { const b = button(name); assert.ok(b, `no button "${name}" on ${where()}`); assert.ok(!b.props.disabled, `"${name}" is disabled on ${where()}`); b.props.onClick(); return settle(ms) }
  const where = () => /data-first-launch="([^"]+)"/.exec(h.html())[1]
  const choose = async (permission, value) => { const g = h.elements('div').find(d => d.props['aria-label'] === permission + ' permission'); g.props.children[value ? 1 : 0].props.onClick(); return settle() }
  t.after(() => { h.unmount(); delete global.window })
  return { h, host, sent, settle, press, button, where, choose, boot: async () => { await settle(6000); return settle(3000) }, names: () => sent.map(([n]) => n) }
}
// rig2 starts the launcher again on the same host.
const rig2 = (t, host) => { t.mock.timers.reset(); return rig(t, host) }
const changes = sent => sent.filter(([n]) => !/^get|^previewG4F|^setGoSetupStep$|^reportGoLauncherDisplay$/.test(n))

test('the welcome page shows the real checks, plays the ignition once and waits for it', async t => {
  const r = rig(t, { checks: { game: 'checking', journal: 'checking', commanders: 'reading' } })
  let html = await r.settle(1000)
  assert.match(html, /Welcome to<\/span><strong>Eridion<\/strong>Terminal/)
  // Seven stars and the eighth, in river order; route and wings are one class.
  assert.deepEqual([...html.matchAll(/--ignite-delay:(\d+)ms/g)].map(m => Number(m[1])), [450, 600, 750, 900, 1050, 1200, 1350, 1500])
  assert.equal((html.match(/efl-boot-reveal/g) || []).length, 2)
  assert.match(html, /Elite Dangerous installation<\/span><span class="efl-result">Checking/)
  assert.doesNotMatch(html, /Journal files/)
  await r.settle(60000)
  assert.equal(r.where(), 'boot', 'a slow check is never taken for a result')
  r.host.checks = { game: 'verified', journal: 'verified', commanders: 'reading' }
  html = await r.settle(3000)
  assert.match(html, /Journal files<\/span><span class="efl-result">Detected/)
  assert.match(html, /Commander<\/span><span class="efl-result">Reading journals/)
  r.host.checks = { ...VERIFIED }
  await r.settle(3000)
  assert.equal(r.where(), 'portrait', 'one commander is adopted; no journal confirmation')
  assert.deepEqual(changes(r.sent), [], 'nothing was changed by looking')
})

test('fast checks still leave time for the emblem', async t => {
  const r = rig(t)
  await r.settle(1800)
  assert.equal(r.where(), 'boot')
  await r.settle(3000)
  assert.equal(r.where(), 'portrait')
})

test('a missing game can be located or ends the setup; a failed check is not an empty result', async t => {
  const r = rig(t, { checks: { game: 'failed', journal: 'checking', commanders: 'none' } })
  let html = await r.boot()
  assert.equal(r.where(), 'boot')
  assert.match(html, /Check failed/)
  assert.ok(r.button('Check again') && r.button('Locate game'))
  r.host.checks.game = 'not_found'
  await r.press('Check again', 6000)
  html = r.h.html()
  assert.match(html, /Elite Dangerous could not be located automatically\./)
  r.host.locate = () => { throw new Error('Elite Dangerous was not found in this folder') }
  html = await r.press('Locate game')
  assert.match(html, /was not found in this folder/)
  assert.equal(r.where(), 'no-game')
  html = await r.press('Not installed')
  assert.match(html, /Please install Elite Dangerous, then start ERIDION again\./)
  assert.deepEqual(r.h.elements('button').map(b => b.props.children), ['Close'], 'only Close')
  await r.press('Close')
  assert.deepEqual(r.sent.find(([n]) => n === 'desktopAction'), ['desktopAction', { action: 'quit' }])
  assert.ok(!r.names().includes('completeGoSetup'))
})

test('locating the game continues with the checks', async t => {
  const r = rig(t, { checks: { game: 'not_found', journal: 'checking', commanders: 'none' } })
  await r.boot()
  r.host.locate = () => { r.host.checks = { ...VERIFIED }; return { checks: { game: 'checking', journal: 'checking', commanders: 'reading' } } }
  const html = await r.press('Locate game')
  assert.equal(r.where(), 'boot')
  assert.match(html, /efl-still/, 'the ignition is not repeated')
  await r.settle(3000)
  assert.equal(r.where(), 'portrait')
})

test('without a journal, a game that never ran ends the setup', async t => {
  const r = rig(t, { checks: { game: 'verified', journal: 'not_found', commanders: 'none' } })
  let html = await r.boot()
  assert.match(html, /Have you run Elite Dangerous at least once\?/)
  html = await r.press('No')
  assert.match(html, /Run Elite Dangerous once\./)
  assert.deepEqual(r.h.elements('button').map(x => x.props.children), ['Close'])
})

test('a journal folder is validated by the host and can be corrected', async t => {
  let html
  const q = rig(t, { checks: { game: 'verified', journal: 'not_found', commanders: 'none' } })
  await q.boot()
  await q.press('Yes')
  assert.ok(q.button('Continue →').props.disabled)
  q.host.browse = { directory: 'C:\\Wrong', error: 'This folder has no Elite Dangerous journal files.' }
  html = await q.press('Browse…')
  assert.match(html, /value="C:\\Wrong"/)
  assert.match(html, /no Elite Dangerous journal files/)
  q.host.journalReply = body => { assert.deepEqual(body, { directory: 'C:\\Wrong', action: 'selectDir' }); return { ok: false, status: 400, headers: { get: () => 'application/json' }, json: async () => ({ error: 'This folder has no Elite Dangerous journal files.' }) } }
  html = await q.press('Continue →')
  assert.equal(q.where(), 'journal')
  assert.match(html, /role="alert">This folder has no Elite Dangerous journal files/)
  q.host.browse = { directory: 'C:\\Right', valid: true }
  await q.press('Browse…')
  q.host.journalReply = () => { q.host.checks = { game: 'verified', journal: 'verified', commanders: 'none' }; return { ok: true, status: 200, json: async () => ({}) } }
  await q.press('Continue →', 6000)
  html = q.h.html()
  assert.match(html, /Run Elite Dangerous and enter the game with your commander\./)
  q.host.checks = { ...VERIFIED }
  await q.press('Check again', 6000)
  assert.equal(q.where(), 'portrait')
})

test('several commanders: one is chosen explicitly and multi-commander mode stays off', async t => {
  const accounts = { settings: { multiple: false, defaultFID: '' }, defaultRequired: true, cards: [{ fid: 'A', name: 'Alpha', active: true }, { fid: 'B', name: 'Beta' }] }
  const r = rig(t, { accounts })
  await r.boot()
  assert.equal(r.where(), 'commander')
  assert.ok(r.button('Continue →').props.disabled, 'the latest commander is not chosen silently')
  const cards = () => r.h.elements('button').filter(b => 'aria-pressed' in b.props)
  assert.deepEqual(cards().map(b => b.props['aria-pressed']), [false, false])
  cards()[1].props.onClick(); await r.settle()
  await r.press('Continue →')
  assert.deepEqual(r.sent.find(([n]) => n === 'setGoAccounts'), ['setGoAccounts', { multiple: false, selected: '', default: 'B' }])
  assert.equal(r.where(), 'portrait')
  await r.press('← Back')
  assert.equal(r.where(), 'commander')
})

test('on a used profile services start off; declining everything sends no permission, key or service request', async t => {
  const r = rig(t)
  await r.boot()
  await r.press('Skip')
  let html = await r.press('Continue →')
  const seen = []
  for (const id of ORDER) {
    assert.equal(r.where(), 'service:' + id)
    seen.push(/efl-service-name">([^<]+)/.exec(html)[1])
    assert.doesNotMatch(html, /efl-sel-on|efl-selected/, id + ' starts off')
    assert.equal(/Read permission/.test(html), CAPS[id][0].length > 0)
    assert.equal(/Write permission/.test(html), CAPS[id][1].length > 0)
    assert.doesNotMatch(html, /type="password"|Connect Frontier/, 'no credentials without a permission')
    html = await r.press('Continue →')
  }
  assert.deepEqual(seen, ['Frontier', 'EDSM account', 'EDSM public reference', 'EDAstro', 'EDDN', 'Inara', 'Spansh', 'EliteBGS', 'Raven', 'Canonn'])
  assert.equal(r.where(), 'routing')
  assert.match(html, /Spansh Read is off\./)
  assert.ok(r.button('Set up auto-routing').props.disabled)
  await r.press('Not now')
  html = await r.press('Not now')
  assert.deepEqual(changes(r.sent), [['setGoSetupGalaxy', { enabled: false }]])
  assert.match(html, /External services<\/small><strong>0 enabled/)
  assert.doesNotMatch(html, /choices are saved/)
  r.host.completeError = 'The setup could not be saved. Your settings are kept; try again.'
  html = await r.press('Finish setup →')
  assert.equal(r.where(), 'finish')
  assert.match(html, /could not be saved/)
  assert.doesNotMatch(html, /choices are saved/)
  r.host.completeError = ''
  html = await r.press('Finish setup →')
  assert.match(html, /Your choices are saved\./)
  assert.equal(r.host.done, null)
  await r.settle(4000)
  assert.deepEqual(r.host.done, { completed: true, tested: [] })
})

// 22 December (final polish): a new profile's proposals.
test('a new profile proposes everything supported and allows it only on Continue', async t => {
  const r = rig(t, { proposals: [...ORDER] })
  await r.boot()
  let html = await r.press('Skip')
  assert.match(html, /Every available permission is preselected\. A service is allowed only when you continue from its page\./)
  html = await r.press('Continue →')
  assert.equal(r.where(), 'service:frontier')
  assert.match(html, /efl-sel-on/)
  assert.match(html, /Connect Frontier/)
  assert.ok(r.button('Continue →').props.disabled, 'an account is needed')
  assert.deepEqual(changes(r.sent), [], 'showing a proposal allows nothing')
  await r.press('Skip service')
  assert.deepEqual(r.sent.filter(([, m]) => m?.decided).pop(), ['setGoSetupStep', { step: 'service:frontier', decided: true }])
  assert.equal(r.where(), 'service:edsm')
  assert.match(r.h.html(), /type="password"/)
  await r.choose('Read', false)
  html = await r.choose('Write', false)
  assert.doesNotMatch(html, /type="password"/)
  await r.press('Continue →')
  assert.deepEqual(changes(r.sent), [], 'neither a skip nor an opt-out sends anything')
  for (const id of ORDER.slice(2)) {
    html = r.h.html()
    assert.equal(r.where(), 'service:' + id)
    assert.equal((html.match(/efl-sel-on/g) || []).length, (CAPS[id][0].length ? 1 : 0) + (CAPS[id][1].length ? 1 : 0), id + ' is preselected')
    assert.equal((html.match(/efl-chip efl-selected/g) || []).length, CAPS[id][1].length)
    await r.press(id === 'inara' ? 'Skip service' : 'Continue →')
  }
  const saved = Object.fromEntries(changes(r.sent).map(([n, m]) => { assert.equal(n, 'configureGoProvider'); return [m.id, m.config] }))
  assert.deepEqual(Object.keys(saved), ['edsm-reference', 'edastro', 'eddn', 'spansh', 'elitebgs', 'raven', 'canonn'])
  assert.deepEqual(saved.eddn, { paused: false, read: false, upload: true, categories: CAPS.eddn[1] })
  assert.deepEqual(saved.edastro, { paused: false, read: true, upload: true, categories: CAPS.edastro[1] })
  assert.equal(r.where(), 'routing')
  assert.ok(!r.button('Set up auto-routing').props.disabled)
  assert.equal(r.host.controls.config.enabled, false, 'auto-routing and game input are not proposed')
})

test('an opt-out is remembered, also after an interruption', async t => {
  const r = rig(t, { proposals: [...ORDER], step: 'service:eddn' })
  await r.boot()
  await r.choose('Write', false)
  await r.press('Continue →')
  let html = await r.press('← Back')
  assert.doesNotMatch(html, /efl-sel-on|efl-selected/)
  assert.ok(!r.host.proposals.includes('eddn'))
  // Started again: the host no longer proposes it, but the next one it does.
  const q = rig2(t, r.host)
  html = await q.boot()
  assert.equal(q.where(), 'service:eddn')
  assert.doesNotMatch(html, /efl-sel-on|efl-selected/)
  await q.press('Continue →')
  assert.match(q.h.html(), /efl-sel-on/)
})

test('checking a key allows only Read until the player continues', async t => {
  const r = rig(t, { proposals: [...ORDER], step: 'service:inara' })
  await r.boot()
  r.h.elements('input').find(i => i.props.id === 'efl-key').props.onChange({ target: { value: 'SYNTHETIC' } }); await r.settle()
  r.h.elements('form')[0].props.onSubmit({ preventDefault () {} })
  const html = await r.settle(3000)
  assert.match(html, /Credentials accepted/)
  assert.deepEqual([r.host.configs.inara.read, r.host.configs.inara.upload, r.host.configs.inara.categories], [true, false, []])
  assert.equal((html.match(/efl-chip efl-selected/g) || []).length, CAPS.inara[1].length, 'the page keeps its selection')
  await r.press('Continue →')
  assert.deepEqual(r.host.configs.inara, { paused: false, read: true, upload: true, categories: CAPS.inara[1] })
})

test('skipping a proposed service after a refused key leaves nothing behind', async t => {
  const r = rig(t, { proposals: [...ORDER], step: 'service:edsm', testStatus: 'auth_rejected' })
  await r.boot()
  r.h.elements('input').find(i => i.props.id === 'efl-key').props.onChange({ target: { value: 'SYNTHETIC' } }); await r.settle()
  r.h.elements('form')[0].props.onSubmit({ preventDefault () {} })
  assert.match(await r.settle(3000), /did not accept this key/)
  await r.press('Skip service')
  assert.deepEqual([r.host.configs.edsm, r.host.stored.edsm, r.host.proposals.includes('edsm')], [{}, undefined, false])
})

test('the welcome animation waits until the window shows the page', t => {
  t.mock.timers.enable({ apis: ['setTimeout'] })
  const { whenVisible } = harness('go-first-run').exports
  const frames = []; let listener; let shown = 0
  const document = { visibilityState: 'hidden', addEventListener: (n, f) => { listener = f }, removeEventListener: () => { listener = null } }
  const env = { document, frame: f => frames.push(f) }
  const paint = () => frames.splice(0).forEach(f => f())
  whenVisible(() => shown++, env)
  t.mock.timers.tick(5000)
  assert.equal(shown + frames.length, 0, 'a hidden web view is waited for')
  document.visibilityState = 'visible'; listener()
  paint(); t.mock.timers.tick(1000)
  assert.equal(shown, 0, 'one frame is not enough')
  paint(); t.mock.timers.tick(100)
  document.visibilityState = 'hidden'; listener()
  t.mock.timers.tick(1000)
  assert.equal(shown, 0, 'hidden again: start over')
  document.visibilityState = 'visible'; listener()
  paint(); paint(); t.mock.timers.tick(250)
  assert.equal(shown, 1)
  assert.equal(listener, null)
  t.mock.timers.tick(60000)
  assert.equal(shown, 1, 'once')
  document.visibilityState = 'hidden'
  whenVisible(() => shown++, env)
  t.mock.timers.tick(10000)
  assert.equal(shown, 2, 'a web view that never reports itself does not hold up the setup')
})

test('Write needs a chosen category; the permission is saved once, on Continue', async t => {
  const r = rig(t, { step: 'service:eddn' })
  await r.boot()
  assert.equal(r.where(), 'service:eddn', 'an interrupted setup continues on its page')
  let html = await r.choose('Write', true)
  for (const c of ['Travel', 'Exploration', 'Commodities', 'Shipyard', 'Outfitting']) assert.match(html, new RegExp('aria-pressed="false" class="efl-chip">' + c))
  assert.ok(r.button('Continue →').props.disabled)
  await r.press('Exploration')
  assert.deepEqual(changes(r.sent), [])
  html = await r.press('Continue →')
  assert.deepEqual(changes(r.sent), [['configureGoProvider', { id: 'eddn', config: { paused: false, read: false, upload: true, categories: ['exploration'] } }]])
  await r.press('← Back')
  assert.match(r.h.html(), /aria-pressed="true" class="efl-chip efl-selected">Exploration/)
  await r.press('Continue →')
  assert.equal(changes(r.sent).length, 1, 'unchanged: no second request')
})

test('existing permissions are shown and kept', async t => {
  const config = { read: true, upload: true, categories: ['travel'], commanderHash: 'x' }
  const r = rig(t, { step: 'service:edsm', configs: { edsm: config }, stored: { edsm: true } })
  const html = await r.boot()
  assert.match(html, /Credentials saved/)
  assert.match(html, /aria-pressed="true" class="efl-chip efl-selected">Travel/)
  await r.press('Continue →')
  assert.deepEqual(changes(r.sent), [])
  assert.equal(r.host.configs.edsm, config)
})

test('a refused API key is explained inline and stays for correction; Skip does not keep it', async t => {
  const r = rig(t, { step: 'service:edsm', testStatus: 'auth_rejected' })
  await r.boot()
  await r.choose('Read', true)
  assert.ok(r.button('Continue →').props.disabled, 'an account is needed')
  const type = async (id, value) => { r.h.elements('input').find(i => i.props.id === id).props.onChange({ target: { value } }); await r.settle() }
  assert.equal(r.h.elements('input').find(i => i.props.id === 'efl-account').props.value, 'Fixture Writer')
  await type('efl-key', 'SYNTHETIC-WRONG')
  r.h.elements('form')[0].props.onSubmit({ preventDefault () {} })
  let html = await r.settle(3000)
  assert.deepEqual(changes(r.sent).map(([n]) => n), ['setGoProviderCredential', 'configureGoProvider', 'testGoService'])
  assert.match(html, />EDSM did not accept this key/)
  assert.equal(r.h.elements('input').find(i => i.props.id === 'efl-key').props.value, 'SYNTHETIC-WRONG')
  assert.match(html, /type="password"/)
  assert.ok(r.button('Continue →').props.disabled)
  r.host.testStatus = 'success'
  await type('efl-key', 'SYNTHETIC-RIGHT')
  r.h.elements('form')[0].props.onSubmit({ preventDefault () {} })
  html = await r.settle(3000)
  assert.match(html, /Credentials accepted/)
  assert.doesNotMatch(html, /SYNTHETIC-RIGHT/)
  await r.press('Continue →')
  await r.press('← Back')
  assert.doesNotMatch(r.h.html(), /SYNTHETIC/, 'the key left memory with the page')
})

test('a service that cannot be reached offers Try again and Skip', async t => {
  const r = rig(t, { step: 'service:inara', testStatus: 'network_unavailable' })
  await r.boot()
  await r.choose('Read', true)
  r.h.elements('input').find(i => i.props.id === 'efl-key').props.onChange({ target: { value: 'SYNTHETIC' } }); await r.settle()
  r.h.elements('form')[0].props.onSubmit({ preventDefault () {} })
  const html = await r.settle(3000)
  assert.match(html, /This service is currently unavailable\. You can configure it later in Settings\./)
  assert.ok(r.button('Try again'))
  await r.press('Skip service')
  assert.equal(r.where(), 'service:spansh')
  assert.deepEqual(r.host.configs.inara, {}, 'off, as before')
  assert.ok(!r.host.stored.inara)
})

test('a gated service is not configured', async t => {
  const r = rig(t, { step: 'service:frontier', gates: { frontier: 'approval required' } })
  assert.match(await r.boot(), /currently unavailable/)
  assert.ok(!r.button('Continue →'))
  await r.press('Skip service')
  assert.equal(r.where(), 'service:edsm')
  assert.ok(!r.names().includes('connectGoFrontier'))
})

test('Frontier sign-in: declined, tried again, connected', async t => {
  const r = rig(t, { step: 'service:frontier' })
  await r.boot()
  await r.choose('Read', true)
  let html = await r.press('Connect Frontier ↗')
  assert.match(html, /Waiting for your sign-in in the browser/)
  assert.ok(r.button('Continue →').props.disabled)
  r.host.authorization = 'declined'
  html = await r.settle(4000)
  assert.match(html, /Connection could not be authorized\. Please try again\./)
  await r.press('Try again')
  r.host.authorization = 'connected'; r.host.stored.frontier = true
  html = await r.settle(4000)
  assert.match(html, /Account connected/)
  await r.press('Continue →')
  assert.equal(r.where(), 'service:edsm')
  assert.equal(r.host.configs.frontier.read, true)
})

test('auto-routing: exact changes, applied by their digest, and an explicit input permission', async t => {
  const preview = { state: 'changes', preset: 'Custom', digest: 'abc', running: true, changes: [{ control: 'UI Panel Up', slot: 'Secondary', before: '', after: 'up arrow' }, { control: 'UI Panel Left', slot: 'Primary', before: 'A', after: 'Left arrow' }] }
  const r = rig(t, { step: 'routing', preview })
  await r.boot()
  await r.press('Allow Spansh Read')
  assert.equal(r.host.configs.spansh.read, true)
  await r.press('Set up auto-routing')
  let html = await r.press('Check bindings')
  assert.match(html, /Close Elite Dangerous before applying binding changes\./)
  preview.running = false; r.host.preview = preview
  html = await r.press('Check again')
  assert.match(html, /UI Panel Up <small>Secondary<\/small><\/span><strong><s>Empty →<\/s>Up arrow/)
  assert.match(html, /UI Panel Left <small>Primary<\/small><\/span><strong><s>A →<\/s>Left arrow/)
  assert.ok(!r.names().includes('setupG4FTargeting'))
  r.host.applyError = 'disk full'
  html = await r.press('Apply binding changes')
  assert.match(html, /The changes could not be saved\./)
  r.host.applyError = ''
  await r.press('Try again')
  html = await r.press('Apply binding changes')
  assert.deepEqual(r.sent.filter(([n]) => n === 'setupG4FTargeting').pop()[1], { acknowledge: true, preview: 'abc' })
  assert.match(html, /Also enables ERIDION’s other ship controls: ship lights, night vision, landing gear, cargo scoop and hardpoints\./)
  assert.ok(r.button('Continue →').props.disabled, 'never granted silently')
  assert.ok(!r.names().includes('setG4FGameSettings'))
  await r.choose('Game input', true)
  await r.press('Continue →')
  assert.equal(r.host.controls.config.enabled, true)
  await r.press('Enable Galaxy Map')
  assert.match(r.h.html(), /Auto-routing<\/small><strong>Ready/)
  assert.ok(!r.names().includes('setGoAutoCopy'), 'each route is still switched on by the player')
})

test('auto-routing: a conflict changes nothing; continuing without it grants nothing', async t => {
  const r = rig(t, { step: 'routing', configs: { spansh: { read: true } }, preview: { state: 'conflict', note: 'the up arrow key is already Galaxy Map camera pitch up', changes: [] } })
  await r.boot()
  await r.press('Set up auto-routing')
  const html = await r.press('Check bindings')
  assert.match(html, /Resolve a key conflict\./)
  assert.match(html, /already Galaxy Map camera pitch up/)
  await r.press('Continue without auto-routing')
  assert.equal(r.where(), 'galaxy')
  assert.deepEqual(changes(r.sent), [])
})

test('auto-routing is unavailable on Linux', async t => {
  const r = rig(t, { step: 'routing', controls: { supported: false, platform: 'linux', config: { enabled: false } } })
  const html = await r.boot()
  assert.match(html, /Auto-routing unavailable/)
  assert.match(html, /Automatic route plotting is not currently supported on this platform\. You can still plan routes with Spansh\./)
  assert.ok(!r.button('Set up auto-routing'))
  await r.press('Continue')
  assert.equal(r.where(), 'galaxy')
})

test('setup rules', t => {
  const { exports: x, unmount } = harness('go-first-run')
  t.after(unmount)
  assert.equal(x.afterChecks({ game: 'verified', journal: 'verified', commanders: 'reading' }, ONE), '', 'no commander from an unfinished scan')
  assert.equal(x.afterChecks({ game: 'not_found', journal: 'verified', commanders: 'found' }, ONE), 'no-game', 'journals do not prove an installation')
  assert.equal(x.selectedCommander({ ...ONE, defaultRequired: true }), null)
  const services = ORDER.map(id => ({ id }))
  assert.equal(x.resumeAt('galaxy', 'no-commander', services), 'no-commander', 'the checks come first')
  assert.equal(x.resumeAt('bindings', 'portrait', services), 'routing')
  assert.equal(x.resumeAt('service:gone', 'portrait', services), 'portrait')
  assert.equal(x.previous('service:edsm', { services }), 'service:frontier')
  assert.equal(x.previous('portrait', { services, several: false }), '')
  assert.deepEqual(x.draftOf({ read: true, upload: true, paused: true, categories: ['travel'] }), { read: false, upload: false, categories: [] })
  assert.equal(x.serviceReady('edsm', { read: false, upload: true, categories: ['travel'] }, { connected: true, rejected: true }), false)
  assert.equal(x.keyCheck('rate_limited'), 'saved')
})

test('the launcher shows the first launch until the host records it, then the usual launcher', async () => {
  for (const [setup, expectLauncher] of [[{ completed: false, profile: 'new' }, false], [{ completed: true }, true]]) {
    const h = harness('go-companion', name => name === 'getGoSetup' ? setup : name === 'getGoLauncher' ? { config: { closeMode: 'tray' }, native: true } : {})
    h.props.role = 'owner'
    try {
      assert.equal(h.html(), '', 'nothing flashes before the host answered')
      await h.flush(); await h.flush()
      const html = h.html()
      assert.equal(/>Settings<\/button>/.test(html), expectLauncher, JSON.stringify(setup))
      assert.equal(/Open Dashboard/.test(html), expectLauncher)
    } finally { h.unmount() }
  }
})
