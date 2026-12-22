// The Updates section (release preparation) in the rendered launcher, in
// every state, for the maintainer's visual approval: it is the first section
// of Settings › General, each action asks the host for exactly one thing,
// and nothing is asked without a press. The states are synthetic.
const assert = require('node:assert/strict')
const fs = require('node:fs/promises')
const path = require('node:path')
const { browser, delay, fixture, waitFor } = require('./g2d-visual.cjs')

const output = path.resolve('temp/g5a-updates-visual')
const OFFER = { version: '2.3.0', released: '2027-01-31', size: 83 * 1048576, notes: ['Synthetic note: route markers stay visible while the map is moved.', 'Synthetic note: fleet carrier fuel is shown in the header.', 'Synthetic note: several corrections for paired displays.'] }
const STATES = {
  'up-to-date': { checked: '2026-12-22T10:00:00Z' },
  checking: { phase: 'checking' },
  available: { phase: 'available', offer: OFFER, checked: '2026-12-22T10:00:00Z' },
  downloading: { phase: 'downloading', offer: OFFER, done: 34 * 1048576 },
  ready: { phase: 'ready', offer: OFFER, checked: '2026-12-22T10:00:00Z' },
  installing: { phase: 'installing', offer: OFFER },
  updated: { checked: '2026-12-22T10:00:00Z', result: { outcome: 'installed', version: '2.2.0-rc.1', from: '2.2.0-g4h', at: '2026-12-22T10:00:00Z' } },
  'rolled-back': { phase: 'available', offer: { ...OFFER, failed: true }, result: { outcome: 'rolled_back', version: '2.3.0', from: '2.2.0-rc.1', reason: 'The new version ended while starting.', at: '2026-12-22T10:00:00Z' } },
  offline: { error: { code: 'offline', text: 'The update server could not be reached.' }, checked: '2026-12-21T10:00:00Z' },
  untrusted: { error: { code: 'untrusted', text: 'The update information could not be verified and is not used.' } },
  'no-space': { phase: 'available', offer: OFFER, error: { code: 'storage', text: 'There is not enough free disk space for the update.' } },
  portable: { installed: false, phase: 'available', offer: OFFER },
  'not-set-up': { configured: false }
}

async function main () {
  await fs.rm(output, { recursive: true, force: true }); await fs.mkdir(output, { recursive: true })
  const report = { states: [], asked: [], exceptions: [], external: [] }
  let host, owner; let lines = ''
  const evaluate = async expression => { const r = await owner.client.call('Runtime.evaluate', { expression, returnByValue: true, awaitPromise: true }); if (r.exceptionDetails) throw Error(r.exceptionDetails.exception?.description || r.exceptionDetails.text); return r.result.value }
  const wait = async (expression, what) => { try { return await waitFor(() => evaluate(expression), 20000) } catch (e) { throw Error(what + ': ' + e.message) } }
  const button = label => 'Array.from(document.querySelectorAll(".go-launcher button")).find(n=>n.textContent.trim()===' + JSON.stringify(label) + ')'
  const press = async label => { await wait('!!(' + button(label) + ') && !(' + button(label) + ').disabled', 'button ' + label); await evaluate('(' + button(label) + ').click()') }
  const set = async state => { const from = lines.length; host.child.stdin.write('updates ' + JSON.stringify(state) + '\n'); await waitFor(() => lines.slice(from).includes('UPDATES_SET')) }
  const asked = () => [...lines.matchAll(/UPDATES_ASKED (.+)/g)].map(m => m[1].trim())
  const shot = async name => { const { data } = await owner.client.call('Page.captureScreenshot', { format: 'png' }); await fs.writeFile(path.join(output, name + '.png'), Buffer.from(data, 'base64')) }
  const size = (width, height, scale = 1) => owner.client.call('Emulation.setDeviceMetricsOverride', { width, height, deviceScaleFactor: scale, mobile: false })
  const open = async () => { await owner.client.call('Page.navigate', { url: host.url + '/launcher' }); await wait('document.readyState==="complete" && !!document.querySelector(".go-launcher-actions")', 'launcher') }
  const section = '.go-updates'
  try {
    owner = await browser(output)
    host = await fixture('G2E', '', path.resolve('tests/testdata/g4i-physical'))
    host.child.stdout.on('data', d => { lines += d })
    owner.client.on(e => {
      if (e.method === 'Runtime.exceptionThrown') report.exceptions.push(e.params.exceptionDetails?.exception?.description || e.params.exceptionDetails?.text)
      if (e.method === 'Fetch.requestPaused') { const { requestId, request } = e.params; const local = request.url.startsWith(host.url + '/') || /^(data|blob):/.test(request.url); if (!local) report.external.push(request.url); owner.client.call(local ? 'Fetch.continueRequest' : 'Fetch.failRequest', local ? { requestId } : { requestId, errorReason: 'BlockedByClient' }).catch(() => {}) }
    })
    await owner.client.call('Runtime.enable'); await owner.client.call('Fetch.enable', { patterns: [{ urlPattern: '*' }] })
    for (const [name, state] of Object.entries(STATES)) {
      await set(state); await size(1100, 900, 2); await open()
      await press('Settings'); await press('General'); await wait('!!document.querySelector("' + section + '")', name)
      assert.equal(await evaluate('document.querySelector("#launcher-settings-content h3").nextElementSibling.matches("' + section + '")'), true, 'Updates is the first section of General')
      await evaluate('document.fonts.ready.then(()=>document.querySelector("' + section + '").scrollIntoView({block:"center"}))'); await delay(250)
      const facts = await evaluate('(()=>{const s=document.querySelector("' + section + '");return {status:s.querySelector("small")?.textContent||"",buttons:[...s.querySelectorAll("button")].map(b=>b.textContent),text:s.innerText,overflow:document.scrollingElement.scrollWidth-document.scrollingElement.clientWidth}})()')
      report.states.push({ name, ...facts }); assert.ok(facts.overflow <= 2, name + ' overflows')
      await shot(name)
      await size(520, 860); await delay(200); assert.ok(await evaluate('document.scrollingElement.scrollWidth-document.scrollingElement.clientWidth') <= 2, name + ' overflows in a narrow window'); await shot(name + '-narrow')
    }
    assert.deepEqual(asked(), [], 'something was asked for without a press')
    const texts = Object.fromEntries(report.states.map(s => [s.name, s.buttons]))
    assert.deepEqual(texts.available, ['Download update', 'Not now', 'Check for updates'])
    assert.deepEqual(texts.ready, ['Install and restart', 'Not now', 'Check for updates'])
    assert.deepEqual(texts.portable, ['Open download page', 'Not now', 'Check for updates'])
    assert.deepEqual(texts['not-set-up'], [])

    // ---- The first page's notice, and every action.
    await size(1100, 900, 2); await set(STATES.available); await open()
    await wait('document.querySelector(".go-update-notice")?.textContent.includes("2.3.0")', 'the notice'); await shot('launcher-notice')
    await press('View update'); await wait('!!document.querySelector("' + section + '")', 'Updates from the notice')
    await press('Download update'); await press('Not now'); await press('Check for updates')
    await set(STATES.ready); await wait('!!(' + button('Install and restart') + ')', 'ready'); await press('Install and restart')
    await wait('!!(' + button('Close and install now') + ')', 'the confirmation'); assert.ok(!asked().includes('install')); await evaluate('document.querySelector("' + section + '").scrollIntoView({block:"center"})'); await delay(200); await shot('ready-confirmation')
    await press('Close and install now')
    await evaluate('document.querySelector("' + section + ' input[type=checkbox]").click()')
    await waitFor(() => asked().length === 5)
    report.asked = asked(); assert.deepEqual(report.asked, ['download', 'postpone', 'check', 'install', 'automatic false'])
    assert.deepEqual(report.exceptions, []); assert.deepEqual(report.external, [])
    report.passed = true
  } finally {
    if (!report.passed && owner) await shot('failure').catch(() => {})
    await fs.writeFile(path.join(output, 'report.json'), JSON.stringify(report, null, 2))
    if (owner) await owner.stop(); if (host) await host.stop()
  }
}
main().catch(e => { console.error(e); process.exitCode = 1 })
