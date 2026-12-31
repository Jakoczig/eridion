// The Updates section (release preparation) in the rendered launcher, in
// every state, for the maintainer's visual approval: it is the first section
// of Settings › General, each action asks the host for exactly one thing,
// and nothing is asked without a press. The states are synthetic. The pages
// of the download site are shown too, with synthetic files.
const assert = require('node:assert/strict')
const crypto = require('node:crypto')
const fs = require('node:fs/promises')
const http = require('node:http')
const os = require('node:os')
const path = require('node:path')
const { browser, delay, fixture, waitFor } = require('./g2d-visual.cjs')

const { site } = require('../release/site.cjs')
const privacy = require('../release/privacy.cjs')
const output = path.resolve('temp/g5a-updates-visual')
const OFFER = { version: '1.1.0', released: '2027-01-31', size: 83 * 1048576, notes: ['Synthetic note: route markers stay visible while the map is moved.', 'Synthetic note: fleet carrier fuel is shown in the header.', 'Synthetic note: several corrections for paired displays.'] }
const STATES = {
  'up-to-date': { checked: '2026-12-22T10:00:00Z' },
  checking: { phase: 'checking' },
  available: { phase: 'available', offer: OFFER, checked: '2026-12-22T10:00:00Z' },
  downloading: { phase: 'downloading', offer: OFFER, done: 34 * 1048576 },
  ready: { phase: 'ready', offer: OFFER, checked: '2026-12-22T10:00:00Z' },
  installing: { phase: 'installing', offer: OFFER },
  updated: { checked: '2026-12-22T10:00:00Z', result: { outcome: 'installed', version: '1.0.0-rc.1', from: '1.0.0-g5b', at: '2026-12-22T10:00:00Z' } },
  'rolled-back': { phase: 'available', offer: { ...OFFER, failed: true }, result: { outcome: 'rolled_back', version: '1.1.0', from: '1.0.0-rc.1', reason: 'The new version ended while starting.', at: '2026-12-22T10:00:00Z' } },
  offline: { error: { code: 'offline', text: 'The update server could not be reached.' }, checked: '2026-12-21T10:00:00Z' },
  untrusted: { error: { code: 'untrusted', text: 'The update information could not be verified and is not used.' } },
  'no-space': { phase: 'available', offer: OFFER, error: { code: 'storage', text: 'There is not enough free disk space for the update.' } },
  portable: { installed: false, phase: 'available', offer: OFFER },
  'not-set-up': { configured: false }
}

// A staging copy of the download site with small synthetic files.
async function downloadSite () {
  const work = await fs.mkdtemp(path.join(os.tmpdir(), 'eridion-site-')); const files = path.join(work, 'files'); await fs.mkdir(files)
  const version = '1.0.0-rc.1'; const revision = '0'.repeat(40)
  const put = async n => { const name = `eridion-${version}-${n}`; const data = crypto.createHash('sha512').update(n).digest(); await fs.writeFile(path.join(files, name), data); return { name, bytes: data.length, sha256: crypto.createHash('sha256').update(data).digest('hex') } }
  for (const [system, names] of [['windows', ['windows-amd64-setup.exe', 'windows-amd64-portable.zip']], ['linux', ['linux-amd64-installer.tar.gz', 'linux-amd64-portable.tar.gz']]]) {
    const subjects = []; for (const n of names) subjects.push(await put(n))
    await fs.writeFile(path.join(files, `provenance-${system}.json`), JSON.stringify({ version, identity: { revision, target: { os: system } }, subjects, updateTrust: 'as embedded in this revision', authenticode: 'unsigned' }))
  }
  for (const n of ['source', 'upstream-interface-source', 'dependencies-source']) await put(n + '.tar.gz')
  const out = path.join(work, 'site'); site({ files, notes: path.resolve('docs/release/notes-candidate.md'), date: '2026-12-22', out, staging: true })
  // The privacy page in the frame of the existing website.
  await fs.mkdir(path.join(out, 'assets')); await fs.copyFile('tests/testdata/website/portal.css', path.join(out, 'assets/portal.css')); await fs.copyFile('resources/branding/eridion-logo.svg', path.join(out, 'assets/eridion-logo.svg'))
  await fs.writeFile(path.join(out, 'privacy.html'), privacy.page(privacy.read()))
  const types = { '.html': 'text/html', '.css': 'text/css', '.svg': 'image/svg+xml', '.ttf': 'font/ttf' }
  const server = http.createServer(async (request, response) => {
    let name = new URL(request.url, 'http://x').pathname; if (name.endsWith('/')) name += 'index.html'
    try { const data = await fs.readFile(path.join(out, path.posix.normalize(name))); response.writeHead(200, { 'Content-Type': types[path.extname(name)] || 'application/octet-stream' }); response.end(data) } catch { response.writeHead(404); response.end() }
  })
  await new Promise(resolve => server.listen(0, '127.0.0.1', resolve))
  return { url: 'http://127.0.0.1:' + server.address().port, version, stop: async () => { server.closeAllConnections(); server.close(); await fs.rm(work, { recursive: true, force: true }) } }
}

async function main () {
  await fs.rm(output, { recursive: true, force: true }); await fs.mkdir(output, { recursive: true })
  const report = { states: [], asked: [], exceptions: [], external: [] }
  let host, owner, downloads; let lines = ''
  const evaluate = async expression => { const r = await owner.client.call('Runtime.evaluate', { expression, returnByValue: true, awaitPromise: true }); if (r.exceptionDetails) throw Error(r.exceptionDetails.exception?.description || r.exceptionDetails.text); return r.result.value }
  const wait = async (expression, what) => { try { return await waitFor(() => evaluate(expression), 20000) } catch (e) { throw Error(what + ': ' + e.message) } }
  const button = label => 'Array.from(document.querySelectorAll(".go-launcher button")).find(n=>n.textContent.trim()===' + JSON.stringify(label) + ')'
  const press = async label => { await wait('!!(' + button(label) + ') && !(' + button(label) + ').disabled', 'button ' + label); await evaluate('(' + button(label) + ').click()') }
  const set = async state => { const from = lines.length; host.child.stdin.write('updates ' + JSON.stringify(state) + '\n'); await waitFor(() => lines.slice(from).includes('UPDATES_SET')) }
  const asked = () => [...lines.matchAll(/UPDATES_ASKED (.+)/g)].map(m => m[1].trim())
  const shot = async name => { const { data } = await owner.client.call('Page.captureScreenshot', { format: 'png' }); await fs.writeFile(path.join(output, name + '.png'), Buffer.from(data, 'base64')) }
  const size = (width, height, scale = 1) => owner.client.call('Emulation.setDeviceMetricsOverride', { width, height, deviceScaleFactor: scale, mobile: false })
  // Before the host answers, the launcher is shown for a moment and then
  // replaced; only the connected one can be pressed.
  const open = async () => { await owner.client.call('Page.navigate', { url: host.url + '/launcher' }); await wait('document.readyState==="complete" && document.querySelector(".go-launcher")?.textContent.includes("SERVICE READY")', 'launcher') }
  const section = '.go-updates'
  try {
    owner = await browser(output)
    host = await fixture('G2E', '', path.resolve('tests/testdata/g4i-physical'))
    host.child.stdout.on('data', d => { lines += d })
    owner.client.on(e => {
      if (e.method === 'Runtime.exceptionThrown') report.exceptions.push(e.params.exceptionDetails?.exception?.description || e.params.exceptionDetails?.text)
      if (e.method === 'Fetch.requestPaused') { const { requestId, request } = e.params; const local = [host, downloads].some(s => s && request.url.startsWith(s.url + '/')) || /^(data|blob):/.test(request.url); if (!local) report.external.push(request.url); owner.client.call(local ? 'Fetch.continueRequest' : 'Fetch.failRequest', local ? { requestId } : { requestId, errorReason: 'BlockedByClient' }).catch(() => {}) }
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
    await wait('document.querySelector(".go-update-notice")?.textContent.includes("1.1.0")', 'the notice'); await shot('launcher-notice')
    await press('View update'); await wait('!!document.querySelector("' + section + '")', 'Updates from the notice')
    await press('Download update'); await press('Not now'); await press('Check for updates')
    await set(STATES.ready); await wait('!!(' + button('Install and restart') + ')', 'ready'); await press('Install and restart')
    await wait('!!(' + button('Close and install now') + ')', 'the confirmation'); assert.ok(!asked().includes('install')); await evaluate('document.querySelector("' + section + '").scrollIntoView({block:"center"})'); await delay(200); await shot('ready-confirmation')
    await press('Close and install now')
    await evaluate('document.querySelector("' + section + ' input[type=checkbox]").click()')
    await waitFor(() => asked().length === 5)
    report.asked = asked(); assert.deepEqual(report.asked, ['download', 'postpone', 'check', 'install', 'automatic false'])

    // ---- The privacy notice in the launcher.
    await open(); await press('Settings'); await press('Privacy'); await wait('document.querySelectorAll(".go-privacy article").length>=8', 'the privacy notice')
    await evaluate('document.querySelector(".go-privacy").scrollIntoView()'); await delay(200); await shot('launcher-privacy')
    await size(520, 860); await delay(200); assert.ok(await evaluate('document.scrollingElement.scrollWidth-document.scrollingElement.clientWidth') <= 2, 'the privacy notice overflows'); await shot('launcher-privacy-narrow')

    // ---- The download pages and the privacy page.
    downloads = await downloadSite()
    for (const [name, address] of [['site-downloads', '/releases/'], ['site-version', '/releases/' + downloads.version + '/'], ['site-privacy', '/privacy.html']]) {
      for (const [suffix, width, scale] of [['', 1100, 2], ['-narrow', 400, 1]]) {
        await size(width, 900, scale); await owner.client.call('Page.navigate', { url: downloads.url + address }); await wait('document.readyState==="complete" && !!document.querySelector("h1") && location.pathname===' + JSON.stringify(address), name)
        await evaluate('document.fonts.ready.then(()=>1)'); assert.ok(await evaluate('[...document.images].every(i=>i.naturalWidth>0)' + (name === 'site-privacy' ? '' : ' && document.fonts.check("500 17px Jura")')), name + ' lacks a picture or the font')
        assert.ok(await evaluate('document.scrollingElement.scrollWidth-document.scrollingElement.clientWidth') <= 2, name + suffix + ' overflows')
        await size(width, await evaluate('document.documentElement.scrollHeight'), scale); await delay(200); await shot(name + suffix)
      }
    }
    assert.deepEqual(report.exceptions, []); assert.deepEqual(report.external, [])
    report.passed = true
  } finally {
    if (!report.passed && owner) await shot('failure').catch(() => {})
    await fs.writeFile(path.join(output, 'report.json'), JSON.stringify(report, null, 2))
    if (owner) await owner.stop(); if (host) await host.stop(); if (downloads) await downloads.stop()
  }
}
main().catch(e => { console.error(e); process.exitCode = 1 })
