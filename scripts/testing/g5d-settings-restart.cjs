// Display settings over real restarts of the real program (24 December,
// G5D). The program is started, two windows and a paired display are set up
// differently through the terminal's own controls, the process ends, and a
// new process reads everything back from disk: after quitting, after the
// process is killed, after all of its processes are killed at once, and
// after its files are replaced by another build. No browser suite could see
// the defect this guards against, because they all reopen pages of one
// running service. At the end, a long route in the same windows.
//
// It needs a build with the tag nativeprobe (never distributed), which lets
// the test work in the window's pages. The paired display runs in the
// installed browser. No account, service or game is involved.
//
// Usage: node scripts/testing/g5d-settings-restart.cjs PROGRAM [OTHER-BUILD]
//          [--no-browser]   without the paired display (a report says so)
const assert = require('node:assert/strict')
const { execFileSync, spawn, spawnSync } = require('node:child_process')
const fs = require('node:fs')
const os = require('node:os')
const path = require('node:path')
const WebSocket = require('ws')
const { browser, cdp, delay, pairDisplay } = require('./g2d-visual.cjs')

const WINDOWS = process.platform === 'win32'
const PORT = Number(process.env.ERIDION_RESTART_PORT || 9334)
const output = path.resolve(process.env.ERIDION_RESTART_OUTPUT || 'temp/g5d-settings-restart')
const report = { platform: process.platform, release: os.release(), steps: [], starts: [] }
const note = (step, facts = {}) => { report.steps.push({ step, ...facts }); console.log('✓ ' + step, Object.keys(facts).length ? JSON.stringify(facts) : '') }
async function until (what, check, limit = 15000) {
  let last
  for (const end = Date.now() + limit; Date.now() < end; await delay(100)) {
    try { const v = await check(); if (v) return v } catch (e) { last = e }
  }
  throw Error('timed out: ' + what + (last ? ' (' + last.message + ')' : ''))
}

const files = process.argv.slice(2).filter(a => !a.startsWith('--'))
const other = files[1] && path.resolve(files[1])
const paired = !process.argv.includes('--no-browser')
const work = fs.mkdtempSync(path.join(os.tmpdir(), 'eridion-restart-'))
const profile = path.join(work, 'profile'); const journals = path.join(work, 'journals'); const home = path.join(work, 'home')
// The CI's AppArmor profile for WebKit's sandbox names this place.
const exe = path.join(work, 'app', WINDOWS ? 'eridion.exe' : 'eridion')
const place = file => { fs.mkdirSync(path.dirname(exe), { recursive: true }); fs.rmSync(exe, { force: true, maxRetries: 20, retryDelay: 250 }); fs.copyFileSync(file, exe); fs.chmodSync(exe, 0o755) }
const env = { ...process.env, ERIDION_NATIVE_PROBE_PORT: String(PORT) }
if (!WINDOWS) Object.assign(env, { HOME: home, XDG_CONFIG_HOME: path.join(home, '.config'), XDG_DATA_HOME: path.join(home, '.local/share'), XDG_CACHE_HOME: path.join(home, '.cache') })

// ---- The windows' pages. On Windows the web view's debugging port, found
// again for every process; on Linux each page connects here after its load
// (go/internal/desktop/probe_on.go).
const linux = {}
let next = 0
function listen () {
  if (WINDOWS) return null
  const server = new WebSocket.Server({ host: '127.0.0.1', port: PORT })
  server.on('connection', socket => {
    socket.waiting = new Map()
    socket.on('error', () => {})
    socket.on('close', () => { for (const w of socket.waiting.values()) w.reject(Error('the page has gone')) })
    socket.on('message', raw => {
      const v = JSON.parse(raw)
      if (v.window) { linux[v.window] = socket; return }
      const w = socket.waiting.get(v.id); socket.waiting.delete(v.id)
      if (w) v.error ? w.reject(Error(v.error)) : w.resolve(v.value)
    })
  })
  return server
}
const inTime = (promise, what) => Promise.race([promise, delay(10000).then(() => { throw Error('no answer: ' + what) })])
class Window {
  constructor (name) { this.name = name }

  async open () {
    if (!WINDOWS) return until('the ' + this.name + ' page', () => linux[this.name]?.readyState === 1, 60000)
    const target = await until('the ' + this.name + ' page', async () => (await (await fetch(`http://127.0.0.1:${PORT}/json`)).json()).find(t => t.type === 'page' && (this.name === 'launcher') === /\/launcher$/.test(t.url) && /^http:\/\/127/.test(t.url) && !taken.has(t.id)), 60000)
    taken.add(target.id)
    this.client = cdp(target.webSocketDebuggerUrl); this.client.socket.on('error', () => {}); await this.client.ready
    // The port lists a window with its address while it still shows
    // about:blank, whose origin is the text "null".
    await this.wait('/^http:/.test(location.origin)', 'its first page')
  }

  async evaluate (expression) {
    if (WINDOWS || this.client) return evaluateIn(this.client, expression)
    const socket = linux[this.name]
    if (socket?.readyState !== 1) throw Error('no page')
    return inTime(new Promise((resolve, reject) => { const id = ++next; socket.waiting.set(id, { resolve, reject }); socket.send(JSON.stringify({ id, expression })) }), expression.slice(0, 80))
  }

  wait (expression, what) { return until(this.name + ': ' + what, () => this.evaluate(expression)) }

  // A page of the terminal, complete and connected to the service.
  async visit (pathname) {
    await this.evaluate(`window.__left = true; setTimeout(() => { location.href = ${JSON.stringify(pathname)} }, 0); 1`)
    await this.shown(pathname)
  }

  shown (pathname) {
    return this.wait(`!window.__left && document.readyState === 'complete' && location.pathname === ${JSON.stringify(pathname)} && !!document.querySelector('#primaryNavigation button') && (!document.getElementById('loader') || Number(getComputedStyle(document.getElementById('loader')).opacity) < .05)`, 'page ' + pathname)
  }
}
async function evaluateIn (client, expression) {
  const r = await client.call('Runtime.evaluate', { expression, returnByValue: true, awaitPromise: true })
  if (r.exceptionDetails) throw Error(r.exceptionDetails.exception?.description || r.exceptionDetails.text)
  return r.result.value
}
const taken = new Set()

// ---- The program.
let child
async function start (name) {
  // Pages of the process before this one may still be listed for a moment.
  if (WINDOWS) for (const t of await fetch(`http://127.0.0.1:${PORT}/json`).then(r => r.json()).catch(() => [])) taken.add(t.id)
  for (const k of Object.keys(linux)) delete linux[k]
  const began = Date.now()
  child = spawn(exe, ['--data-dir', profile, '--journal-dir', journals], { env, detached: !WINDOWS, stdio: ['ignore', 'pipe', 'pipe'], cwd: work })
  const process_ = child; process_.output = ''
  for (const s of [child.stdout, child.stderr]) s.on('data', d => { process_.output += d })
  child.ended = new Promise(resolve => process_.once('exit', (code, signal) => resolve({ code, signal })))
  const launcher = new Window('launcher')
  await Promise.race([launcher.open(), child.ended.then(r => { throw Error(name + ': the program ended: ' + JSON.stringify(r) + ' ' + process_.output.slice(-2000)) })])
  const address = await launcher.wait('location.origin', 'its address')
  report.starts.push({ name, address, launcherAfter: Date.now() - began })
  return { launcher, address, service: await connect(address) }
}
async function dashboard (run) {
  await run.service.rpc('desktopAction', { action: 'dashboard' })
  const w = new Window('dashboard'); await w.open(); return w
}

// The launcher's requests, as in release-e2e.cjs.
async function connect (address) {
  const session = await fetch(address + '/auth/session', { method: 'POST', headers: { Origin: address } }); assert.ok(session.ok)
  const cookie = session.headers.get('set-cookie').split(';')[0]
  const socket = new WebSocket(address.replace('http', 'ws') + '/?scope=launcher', { headers: { Cookie: cookie }, origin: address })
  let epoch = 0; const waiting = new Map()
  socket.on('message', raw => {
    const v = JSON.parse(raw)
    if (v.name === 'accountEpoch') epoch = v.message.epoch
    const w = waiting.get(v.requestId); if (w) { waiting.delete(v.requestId); v.error ? w.reject(Error(v.error)) : w.resolve(v.message) }
  })
  socket.on('error', () => {})
  await until('the account state', () => epoch)
  const once = (name, message) => inTime(new Promise((resolve, reject) => { const requestId = 'r' + (++next); waiting.set(requestId, { resolve, reject }); socket.send(JSON.stringify({ requestId, name, epoch, message })) }), name)
  const rpc = async (name, message = {}) => { for (let i = 0; ; i++) { try { return await once(name, message) } catch (e) { if (i > 5 || !/Commander changed/.test(e.message)) throw e; await delay(300) } } }
  const remote = async (action, data = {}) => { const r = await fetch(address + '/owner/remote', { method: 'POST', headers: { Origin: address, Cookie: cookie, 'Content-Type': 'application/json', 'X-Eridion-Scope': 'launcher' }, body: JSON.stringify({ action, ...data }) }); const text = await r.text(); assert.ok(r.ok, action + ': ' + text); return JSON.parse(text) }
  return { rpc, remote, close: () => socket.terminate() }
}

const ends = {
  async quit (run) {
    run.service.rpc('desktopAction', { action: 'quit' }).catch(() => {})
    const r = await inTime(child.ended, 'the program to end'); assert.equal(r.code, 0, child.output.slice(-2000))
  },
  // The program alone, as a crash of ERIDION itself.
  async kill () { child.kill('SIGKILL'); await child.ended },
  // With the web view's processes, as when the computer loses power.
  async killAll () {
    if (WINDOWS) spawnSync('taskkill', ['/F', '/T', '/PID', String(child.pid)])
    else process.kill(-child.pid, 'SIGKILL')
    await child.ended
  }
}

// ---- The terminal's own controls.
const header = label => `document.querySelector('header [data-tooltip^=${JSON.stringify(label)}]')`
const CONTROLS = {
  notifications: 'document.querySelector(\'header [aria-label="Notifications"]\')',
  landingPad: 'document.querySelector(\'header [aria-label="Landing pad overlay"]\')',
  autoSwitch: header('Auto-switch'),
  toolbar: 'document.querySelector("header .header__toolbar").nextElementSibling'
}
const typed = (selector, value) => `(() => { const n = document.querySelector(${JSON.stringify(selector)}); Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value').set.call(n, ${JSON.stringify(value)}); n.dispatchEvent(new Event('input', { bubbles: true })); return true })()`
const range = colour => `#${colour}ColorPicker ~ input[type=range]`

async function configure (page, want) {
  await page.visit('/ship/status')
  if (want.notifications === false) { await page.evaluate(CONTROLS.notifications + '.click()'); await page.wait(CONTROLS.notifications + '.getAttribute("aria-pressed") === "false"', 'notifications off') }
  if (want.landingPad === false) { await page.evaluate(CONTROLS.landingPad + '.click()'); await page.wait(CONTROLS.landingPad + '.getAttribute("aria-pressed") === "false"', 'landing pad off') }
  await page.evaluate(CONTROLS.autoSwitch + '.click()')
  await page.evaluate(header('Settings') + '.click()')
  await page.wait('getComputedStyle(document.querySelector(".modal-dialog")).visibility === "visible"', 'settings')
  const panel = async (index, there) => { await page.evaluate(`document.querySelectorAll(".modal-dialog__navigation button")[${index}].click()`); await page.wait(there, 'settings page ' + index) }
  await panel(0, '!!document.querySelector("[data-g4j-visible-tabs]")')
  for (const colour of ['primary', 'secondary']) {
    await page.evaluate(typed(`#${colour}ColorPicker`, want[colour][0])); await delay(50)
    await page.evaluate(typed(range(colour), String(want[colour][1]))); await delay(50)
  }
  for (const section of want.hidden) {
    const box = `document.querySelector('[data-g4j-visible-tabs] input[name="tab-${section.slice(1)}"]')`
    await page.evaluate(box + '.click()'); await page.wait('!' + box + '.checked', 'tab ' + section + ' hidden')
  }
  await panel(1, '!!document.querySelector("[data-g4j-notification-settings]")')
  for (const type of want.switchedOff) {
    const box = `document.querySelector("[data-g4j-notification-settings] input[name=notification-${type}]")`
    await page.evaluate(box + '.click()'); await page.wait('!' + box + '.checked', type + ' off')
  }
  await page.evaluate('[...document.querySelectorAll(".modal-dialog__footer button")].find(b => b.textContent.trim() === "Close").click()')
  await page.visit(want.last)
}

// A window is this display, and its place is confirmed (display-prefs.js).
const settled = (page, n) => page.wait(`sessionStorage.getItem('eridion:display-slot') === '${n}' && sessionStorage.getItem('eridion:display-moves') === '0' && navigator.locks.query().then(s => s.held.some(l => l.name === 'eridion-display-slot-${n}'))`, 'its own display ' + n)

const OPTIONS = 'daedalus-socket-options'
// What is stored for this display (all of it), and what the page shows.
const STATE = `(() => {
  const slot = sessionStorage.getItem('eridion:display-slot')
  const own = 'eridion:display:' + slot + ':'
  const stored = {}
  for (let i = 0; i < localStorage.length; i++) { const k = localStorage.key(i); if (k.startsWith(own)) stored[k.slice(own.length)] = localStorage.getItem(k) }
  const style = getComputedStyle(document.documentElement)
  const colour = n => [...['r', 'g', 'b'].map(c => Number(style.getPropertyValue('--color-' + n + '-' + c))), Number(style.getPropertyValue('--color-' + n + '-dark-modifier'))]
  const { lastPath, pages, ...prefs } = JSON.parse(stored.prefs)
  stored.prefs = prefs
  return { slot, stored, page: location.pathname, lastPath,
    shown: { primary: colour('primary'), secondary: colour('secondary'),
      tabs: [...document.querySelectorAll('#primaryNavigation button')].map(b => b.dataset.section),
      notifications: ${CONTROLS.notifications}.getAttribute('aria-pressed'), landingPad: ${CONTROLS.landingPad}.getAttribute('aria-pressed'),
      autoSwitch: !${CONTROLS.autoSwitch}.querySelector('i').classList.contains('text-muted') } }
})()`
// What decides a window's display, for a failure's report.
const SLOTS = `(async () => {
  const locks = navigator.locks ? await navigator.locks.query() : null; const claims = {}; const prefs = {}
  for (let i = 0; i < localStorage.length; i++) { const k = localStorage.key(i); if (/^eridion:display:.*:(prefs|daedalus-socket-options)$/.test(k)) prefs[k] = localStorage.getItem(k) }
  for (let i = 0; i < localStorage.length; i++) { const k = localStorage.key(i); if (k.startsWith('eridion:display-claim:')) claims[k.slice(22)] = { ...JSON.parse(localStorage.getItem(k)), age: Date.now() - JSON.parse(localStorage.getItem(k)).at } }
  return { page: location.pathname, slot: sessionStorage.getItem('eridion:display-slot'), tab: sessionStorage.getItem('eridion:display-tab'), moves: sessionStorage.getItem('eridion:display-moves'), secure: isSecureContext, held: locks?.held.map(l => l.name), pending: locks?.pending.map(l => l.name), claims, prefs, start: sessionStorage.getItem('eridion:display-start'), router: window.next?.router && { path: window.next.router.asPath, ready: window.next.router.isReady }, navigation: performance.getEntriesByType('navigation')[0]?.type, history: history.length, loaded: performance.getEntriesByType('resource').filter(r => /pages/.test(r.name)).map(r => [r.name.split('/').slice(-2).join('/'), Math.round(r.startTime), Math.round(r.responseEnd)]), prefetch: [...document.querySelectorAll('link[rel=prefetch],script[src*=pages]')].map(n => (n.src || n.href).split('/').slice(-2).join('/')) }
})()`
const SHARED = '({ toolbar: localStorage.getItem("daedalus-toolbar-open"), sort: localStorage.getItem("daedalus-exploration-sort"), methods: localStorage.getItem("daedalus_collection_methods") })'
const EVERY_TAB = ['/cmdr', '/ship', '/nav', '/exploration', '/trade', '/mining', '/missions', '/eng', '/media']

const WANT = {
  launcher: { primary: ['#3264c8', 90], secondary: ['#14b478', 70], hidden: ['/trade', '/media'], switchedOff: ['low'], notifications: false, landingPad: true, last: '/ship/cargo' },
  dashboard: { primary: ['#c81e5a', 140], secondary: ['#fadc28', 60], hidden: ['/mining', '/missions', '/cmdr'], switchedOff: ['critical', 'fuel'], notifications: true, landingPad: false, last: '/eng/engineers' },
  paired: { primary: ['#8c28fa', 40], secondary: ['#28c8fa', 200], hidden: ['/eng'], switchedOff: ['fuel'], notifications: false, landingPad: false, last: '/nav/map' }
}
const rgb = ([hex, modifier]) => [1, 3, 5].map(i => parseInt(hex.slice(i, i + 2), 16)).concat(modifier)

// The settings a display must have: through the program's own validation,
// not only byte for byte.
function check (name, state, step) {
  const want = WANT[name]
  assert.deepEqual(state.shown.primary, rgb(want.primary), step + ': ' + name + ' primary colour')
  assert.deepEqual(state.shown.secondary, rgb(want.secondary), step + ': ' + name + ' secondary colour')
  assert.deepEqual(state.shown.tabs, EVERY_TAB.filter(t => !want.hidden.includes(t)), step + ': ' + name + ' visible tabs')
  assert.equal(state.shown.notifications, String(want.notifications), step + ': ' + name + ' notifications')
  assert.equal(state.shown.landingPad, String(want.landingPad), step + ': ' + name + ' landing pad')
  for (const type of ['low', 'critical', 'fuel']) assert.equal(state.stored.prefs.notifications[type], !want.switchedOff.includes(type), step + ': ' + name + ' notification ' + type)
  assert.equal(state.stored.prefs.notifications.master, want.notifications)
  assert.equal(state.lastPath, want.last, step + ': ' + name + ' last page')
}

// Physical testing (25 December): with 202 systems plotted in the game and an
// imported route followed, the Route page stopped the whole window, also
// after a restart. The tabs only changed the address, and the log was silent.
const section = name => `document.querySelector('#primaryNavigation button[data-section="${name}"]')`
async function longRoute (run, dash) {
  const iso = back => new Date(Date.now() - back * 1000).toISOString().replace(/\.\d+Z/, 'Z')
  const system = i => i ? 'Fixture Sector AB-C d' + i : 'Fixture Alpha'
  const systems = 202; const plotted = iso(10)
  const position = { StarSystem: system(0), SystemAddress: 1000, StarPos: [0, 0, 0] }
  fs.writeFileSync(path.join(journals, 'NavRoute.json'), JSON.stringify({ timestamp: plotted, event: 'NavRoute', Route: Array.from({ length: systems }, (_, i) => ({ StarSystem: system(i), SystemAddress: 1000 + i, StarPos: [i * 50, 0, 0], StarClass: 'K' })) }))
  fs.writeFileSync(path.join(journals, 'Journal.' + iso(0).slice(0, 19).replaceAll(':', '') + '.01.log'), [{ timestamp: iso(60), event: 'Fileheader', part: 1, gameversion: '4.5.0.1', build: 'r337574/r0 ' }, { timestamp: iso(59), event: 'LoadGame', FID: 'SYNTHETIC-W', Commander: 'Fixture Writer', Odyssey: true }, { timestamp: iso(58), event: 'Location', ...position }, { timestamp: plotted, event: 'NavRoute' }].map(e => JSON.stringify(e) + '\n').join(''))
  const rows = 'document.querySelectorAll("[data-g4j-route-list] tbody tr")'
  const whole = `(() => { const r = ${rows}; return r.length === ${systems} && r[1].innerText.includes('50 Ly') && r[${systems - 1}].innerText.replace(/\\D/g, '').endsWith('10050') })()`
  await until('the plotted route', async () => (await run.service.rpc('getGoNavigation')).hops.length === systems)
  await dash.visit('/nav/route'); await dash.wait(whole, 'every distance of the long route')
  // Followed as after a Spansh import: every fourth system.
  const stops = Array.from({ length: 47 }, (_, i) => `${system(i * 4)},${i * 200},${(46 - i) * 200},No,${i && 4}\n`)
  await run.service.rpc('importGoItinerary', { name: 'Spansh · Fixture', csv: 'System Name,Distance To Arrival,Distance Remaining,Neutron Star,Jumps\n' + stops.join('') })
  await dash.visit('/ship/status'); await dash.visit('/nav/route')
  await dash.wait('document.body.innerText.includes("Spansh · Fixture") || document.body.innerText.includes("SPANSH · FIXTURE")', 'the followed route')
  assert.equal(await dash.evaluate('!!document.querySelector("[data-page-failed]") || /application error/i.test(document.body.innerText)'), false, 'the Route page draws')
  await dash.evaluate(section('/ship') + '.click()'); await dash.shown('/ship/status')

  // Any page that fails: the tabs keep working and the log names the error.
  await dash.evaluate('window.__format = Number.prototype.toLocaleString; Number.prototype.toLocaleString = () => { throw Error("Fixture page failure") }; window.next.router.push("/nav/route"); 1')
  await dash.wait('!!document.querySelector("[data-page-failed]")', 'the failed page\'s message')
  await dash.evaluate('Number.prototype.toLocaleString = window.__format; ' + section('/ship') + '.click()')
  await dash.shown('/ship/status'); assert.equal(await dash.evaluate('!!document.querySelector("[data-page-failed]")'), false, 'another tab opens')
  const log = path.join(profile, 'logs/eridion.log')
  await until('the page\'s error in the log', () => fs.readFileSync(log, 'utf8').split('\n').some(l => l.includes('Display reported a frontend error') && l.includes('Fixture page failure')))
  note('a long game route, a followed route and a failed page', { systems, stops: stops.length })
}

async function main () {
  fs.rmSync(output, { recursive: true, force: true })
  for (const dir of [output, journals, home]) fs.mkdirSync(dir, { recursive: true })
  fs.writeFileSync(path.join(journals, 'Journal.2026-12-16T100000.01.log'), ['{"timestamp":"2026-12-16T10:00:00Z","event":"Fileheader","part":1,"gameversion":"4.5.0.1","build":"r337574/r0 "}', '{"timestamp":"2026-12-16T10:00:01Z","event":"LoadGame","FID":"SYNTHETIC-W","Commander":"Fixture Writer","Odyssey":true}', '{"timestamp":"2026-12-16T10:00:05Z","event":"Location","StarSystem":"Fixture Alpha","SystemAddress":1,"StarPos":[0,0,0]}', '{"timestamp":"2026-12-16T11:00:00Z","event":"Shutdown"}', ''].join('\n'))
  place(path.resolve(files[0]))
  const server = listen(); let screen, display, lan, run, dash
  try {
    // ---- Set up differently on each display.
    run = await start('first start'); const address = run.address
    dash = await dashboard(run)
    // Two windows that start at the same moment can both choose the first
    // display; the later one moves by itself after three seconds and reloads.
    // What is set before that belongs to the other display, so each window
    // has to hold its own first.
    await settled(dash, 1)
    await run.launcher.visit('/ship/status'); await settled(run.launcher, 2); await run.launcher.shown('/ship/status')
    await configure(run.launcher, WANT.launcher)
    await configure(dash, WANT.dashboard)
    await dash.evaluate(CONTROLS.toolbar + '.click()')
    await dash.evaluate(`localStorage.setItem('daedalus-exploration-sort', ${JSON.stringify(JSON.stringify({ key: 'name', asc: false }))}); localStorage.setItem('daedalus_collection_methods', ${JSON.stringify(JSON.stringify({ raw: { srv_surface: false } }))})`)
    if (paired) {
      const where = Object.values(os.networkInterfaces()).flat().find(i => i.family === 'IPv4' && !i.internal && /^(10|192\.168|172\.(1[6-9]|2\d|3[01]))\./.test(i.address)).address
      await run.service.remote('enable', { address: where, port: 34568 })
      lan = await run.service.remote('status'); const { code } = await run.service.remote('pair')
      screen = await browser(output); display = new Window('paired'); display.client = screen.client
      await pairDisplay(screen.client, lan.url, code)
      await configure(display, WANT.paired)
    }
    const kept = { launcher: await run.launcher.evaluate(STATE), dashboard: await dash.evaluate(STATE) }
    if (display) kept.paired = await display.evaluate(STATE)
    const shared = await dash.evaluate(SHARED)
    for (const name of Object.keys(kept)) check(name, kept[name], 'as set')
    // The launcher's own page is no display; its window becomes the second
    // one when it shows the terminal.
    assert.deepEqual([kept.dashboard.slot, kept.launcher.slot], ['1', '2'], 'two displays')
    assert.equal(kept.dashboard.stored[OPTIONS] !== undefined, true, 'automatic switching is stored')
    assert.equal(shared.toolbar, 'true')
    report.kept = kept; report.shared = shared
    note('set up through the terminal\'s own controls', { address, displays: Object.keys(kept) })

    // ---- A reload, as after a wishlist change: twice, young and old pages.
    for (const wait of [0, 3500]) {
      await delay(wait)
      for (const [name, page] of Object.entries({ launcher: run.launcher, dashboard: dash, paired: display })) {
        if (!page) continue
        await page.evaluate('window.__left = true; setTimeout(() => location.reload(), 0); 1')
        await page.shown(WANT[name].last)
        if (page !== display) await settled(page, kept[name].slot)
        assert.deepEqual(await page.evaluate(STATE), kept[name], 'after a reload: ' + name)
      }
    }
    note('kept over reloads')

    // ---- A new process each time.
    const again = async (step, crashed) => {
      run = await start(step)
      assert.equal(run.address, address, step + ': the address changed, and with it every setting')
      // Each window is the display it was, also right after a crash (the
      // page moves there by itself), and the dashboard returns to its last
      // page.
      const slot = n => `sessionStorage.getItem('eridion:display-slot') === '${n}'`
      dash = await dashboard(run)
      await dash.wait(slot(1), step + ': the first display'); await dash.shown(WANT.dashboard.last)
      const now = { dashboard: await dash.evaluate(STATE) }
      await run.launcher.visit(WANT.launcher.last)
      await run.launcher.wait(slot(2), step + ': the second display'); await run.launcher.shown(WANT.launcher.last)
      now.launcher = await run.launcher.evaluate(STATE)
      if (display) {
        // After an unexpected end the player enables them again (accepted).
        const s = await run.service.remote('status')
        if (crashed && !s.enabled) await run.service.remote('enable', { address: s.address, port: s.port })
        await until(step + ': the remote displays', async () => (await run.service.remote('status')).enabled)
        await display.visit(WANT.paired.last); now.paired = await display.evaluate(STATE)
      }
      for (const name of Object.keys(kept)) {
        check(name, now[name], step)
        assert.deepEqual([now[name].slot, now[name].stored, now[name].shown], [kept[name].slot, kept[name].stored, kept[name].shown], step + ': ' + name)
      }
      assert.deepEqual(await dash.evaluate(SHARED), shared, step + ': settings shared by the windows')
      note(step, { address: run.address, compared: Object.keys(now) })
    }
    // The browser stores a change within seconds; the first end comes well
    // after, the second right after a further change.
    await delay(1000); await ends.quit(run)
    await again('after quitting')
    await ends.kill(run)
    await again('after the process was killed', true)

    // A change made just before the end.
    WANT.dashboard.secondary = ['#28fa50', 60]; WANT.launcher.primary = ['#64a0f0', 90]
    for (const [name, page, colour] of [['dashboard', dash, 'secondary'], ['launcher', run.launcher, 'primary']]) {
      await page.evaluate(header('Settings') + '.click()')
      await page.wait(`!!document.querySelector('#${colour}ColorPicker') && getComputedStyle(document.querySelector(".modal-dialog")).visibility === "visible"`, 'theme page')
      await page.evaluate(typed(`#${colour}ColorPicker`, WANT[name][colour][0])); await delay(50)
      kept[name] = await page.evaluate(STATE); check(name, kept[name], 'changed')
    }
    await ends.quit(run)
    await again('after a change and quitting at once')

    await ends.killAll(run)
    await again('after all of its processes were killed at once', true)

    // Another version in its place, as the updater leaves it.
    if (other) {
      const built = file => JSON.parse(execFileSync(file, ['--build-info'], { encoding: 'utf8' })).version
      const versions = [built(exe), built(other)]; assert.notEqual(...versions)
      await ends.quit(run); place(other)
      await again('after an update to another version', false)
      note('updated', { from: versions[0], to: built(exe) })
    }
    await longRoute(run, dash)
    await ends.quit(run)
  } catch (error) {
    report.failure = { error: error.message }
    for (const w of [dash, run?.launcher]) if (w) report.failure[w.name] = await w.evaluate(SLOTS).catch(e => e.message)
    console.error(JSON.stringify(report.failure, null, 1))
    throw error
  } finally {
    if (child && child.exitCode === null && child.signalCode === null) { await ends.killAll().catch(() => {}) }
    if (screen) await screen.stop().catch(() => {})
    server?.close()
    const log = path.join(profile, 'logs/eridion.log'); if (fs.existsSync(log)) fs.copyFileSync(log, path.join(output, 'eridion.log'))
    fs.writeFileSync(path.join(output, 'verification.json'), JSON.stringify(report, null, 2))
    // The web view's processes end a moment after the program.
    try { fs.rmSync(work, { recursive: true, force: true, maxRetries: 20, retryDelay: 250 }) } catch (e) { console.log('left behind: ' + work + ' (' + e.code + ')') }
  }
}

main().then(() => { console.log('Display settings survive restarts'); process.exit(0) }, error => { console.error(error); process.exit(1) })
