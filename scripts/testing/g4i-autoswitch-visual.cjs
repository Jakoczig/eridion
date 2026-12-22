// G4I final refinement: canonical-frontend exploration auto-switch sequence
// on a main and a paired LAN display, each with its own preferences
// (synthetic journal and Status only; no game).
// Usage: node scripts/testing/g4i-autoswitch-visual.cjs <perf-host> <fixture-journal-dir> <workdir> <chromium> <playwright-core> <screenshot-dir>
const fs = require('node:fs')
const os = require('node:os')
const net = require('node:net')
const path = require('node:path')
const assert = require('node:assert/strict')
const { spawn } = require('node:child_process')
const [host, fixture, work, chromiumPath, pw, shots] = process.argv.slice(2)
const { chromium } = require(pw)

// G4I, 12 December: a LAN display is paired once with a launcher code.
async function pairLAN (page, owner, lanURL) {
  const { code } = await owner.evaluate(async () => (await fetch('/owner/remote', { method: 'POST', headers: { 'Content-Type': 'application/json', 'X-Eridion-Scope': 'launcher' }, body: JSON.stringify({ action: 'pair' }) })).json())
  await require('./g2d-visual.cjs').pairPage(page, lanURL, code)
}
const delay = ms => new Promise(resolve => setTimeout(resolve, ms))
const home = { name: 'Audit Switch Origin', address: 7200001 }
const target = { name: 'Audit Switch Target', address: 7200002 }
const MAIN = 16777216
const HYPER = { Flags: MAIN | 131072, Flags2: 524288 }
const SUPERCRUISE_CHARGE = { Flags: MAIN | 131072 | 16, Flags2: 0 }
const TRANSIT = { Flags: MAIN | 1073741824, Flags2: 0 }
const IDLE = { Flags: MAIN, Flags2: 0 }

function stage () {
  fs.rmSync(work, { recursive: true, force: true })
  const journal = path.join(work, 'journal')
  fs.mkdirSync(journal, { recursive: true })
  fs.mkdirSync(path.join(work, 'profile'), { recursive: true })
  const files = fs.readdirSync(fixture).filter(n => /^Journal\..*\.log$/.test(n)).sort()
  const last = fs.readFileSync(path.join(fixture, files.at(-1)), 'utf8').trimEnd().split('\n').at(-1)
  const offset = Date.now() - 600000 - Date.parse(JSON.parse(last).timestamp)
  for (const f of files) {
    const data = fs.readFileSync(path.join(fixture, f), 'utf8').replace(/"timestamp":"([^"]+)"/g, (_, r) => `"timestamp":"${new Date(Date.parse(r) + offset).toISOString()}"`)
    fs.writeFileSync(path.join(journal, f), data, { mode: 0o600 })
  }
  return { journal, file: path.join(journal, files.at(-1)) }
}
const stamp = () => new Date().toISOString()
const append = (file, ...events) => fs.appendFileSync(file, events.map(e => JSON.stringify({ timestamp: stamp(), ...e }) + '\n').join(''))
const status = (journal, s) => fs.writeFileSync(path.join(journal, 'Status.json'), JSON.stringify({ timestamp: stamp(), event: 'Status', Fuel: { FuelMain: 16, FuelReservoir: 0.5 }, Cargo: 0, GuiFocus: 0, ...s }))
function privateAddress () {
  return Object.values(os.networkInterfaces()).flat().find(i => i && !i.internal && i.family === 'IPv4' && /^(10\.|192\.168\.|172\.(1[6-9]|2\d|3[01])\.)/.test(i.address))?.address
}
function freePort (h) {
  return new Promise((resolve, reject) => { const s = net.createServer(); s.once('error', reject); s.listen(0, h, () => { const p = s.address().port; s.close(() => resolve(p)) }) })
}
// Changed on 16 December by maintainer requirement: terminal preferences
// are stored per display (lib/g4j-display-prefs.js), so the socket options
// are read and written under this display's key instead of the formerly
// shared 'daedalus-socket-options'.
const preferences = options => `if (window === window.top) localStorage.setItem(('eridion:display:' + (sessionStorage.getItem('eridion:display-slot') || '1') + ':daedalus-socket-options'), JSON.stringify(${JSON.stringify(options)}))`

async function main () {
  fs.mkdirSync(shots, { recursive: true })
  const { journal, file } = stage()
  const child = spawn(host, ['-journal', journal, '-profile', path.join(work, 'profile')], { stdio: ['pipe', 'pipe', 'pipe'] })
  let out = ''
  child.stdout.on('data', d => { out += d })
  child.stderr.on('data', d => { out += d })
  let url
  for (let i = 0; i < 500 && !url; i++) { url = /PERF_HOST_URL=(\S+)/.exec(out)?.[1]; await delay(20) }
  if (!url) throw Error('host did not start: ' + out)
  const browser = await chromium.launch({ executablePath: chromiumPath, headless: true })
  const result = { lan: null, main: {}, paired: {} }
  let lanURL
  const mainCtx = await browser.newContext({ locale: 'en-US', viewport: { width: 1600, height: 900 } })
  // Old profile: the launcher's former switching rules are on; they must
  // not affect either terminal.
  await mainCtx.addInitScript(preferences({ explorationAutoSwitch: true, galaxyMapDuringFSD: false, galaxyMapRestore: true }))
  const main = await mainCtx.newPage()
  const at = page => page.evaluate(() => window.location.pathname)
  const waitPath = async (page, want, label) => {
    for (let i = 0; i < 150; i++) { if (await at(page) === want) return; await delay(50) }
    throw Error(label + ': expected ' + want + ', at ' + await at(page))
  }
  const stays = async (page, want, label) => { await delay(1200); assert.equal(await at(page), want, label) }
  try {
    append(file, { event: 'FSDJump', StarSystem: home.name, SystemAddress: home.address, StarPos: [0, 0, 0] })
    status(journal, IDLE)
    await main.goto(url + '/ship/status', { waitUntil: 'domcontentloaded' })
    await main.locator('body', { hasText: 'SHIP' }).first().waitFor({ timeout: 15000 })
    const lanAddress = privateAddress()
    let lan = null
    if (lanAddress) {
      const port = await freePort(lanAddress)
      const enabled = await main.evaluate(async ({ address, port }) => {
        const r = await fetch('/owner/remote', { method: 'POST', headers: { 'Content-Type': 'application/json', 'X-Eridion-Scope': 'launcher' }, body: JSON.stringify({ action: 'enable', address, port }) })
        return r.ok ? r.json() : { error: r.status }
      }, { address: lanAddress, port })
      lanURL = enabled.url
    }
    if (lanURL) {
      const lanCtx = await browser.newContext({ locale: 'en-US', viewport: { width: 960, height: 600 } })
      await lanCtx.addInitScript(preferences({ explorationAutoSwitch: false }))
      lan = await lanCtx.newPage()
      await pairLAN(lan, main, lanURL)
      await lan.goto(lanURL + '/cmdr/overview', { waitUntil: 'domcontentloaded' })
      await lan.locator('body', { hasText: 'COMMANDER' }).first().waitFor({ timeout: 15000 })
      result.lan = 'paired LAN display (private interface), Auto Switch off'
    }
    await delay(1500)

    // Supercruise charging is not a jump.
    status(journal, SUPERCRUISE_CHARGE)
    await stays(main, '/ship/status', 'supercruise charge navigated')
    status(journal, IDLE)
    await delay(400)
    // Hyperspace charge from a non-Exploration page, then cancel.
    status(journal, HYPER)
    await waitPath(main, '/exploration/route', 'hyperspace charge')
    status(journal, IDLE)
    await waitPath(main, '/ship/status', 'cancelled charge')
    result.main.cancel = 'charge showed Route from Ship; cancel returned to Ship'
    // A full jump.
    status(journal, HYPER)
    await waitPath(main, '/exploration/route', 'second charge')
    append(file, { event: 'StartJump', JumpType: 'Hyperspace', StarSystem: target.name, SystemAddress: target.address })
    status(journal, TRANSIT)
    await delay(500)
    append(file, { event: 'FSDJump', StarSystem: target.name, SystemAddress: target.address, StarPos: [10, 0, 0] })
    status(journal, IDLE)
    await stays(main, '/exploration/route', 'arrival left Route before a Scan')
    await main.screenshot({ path: path.join(shots, 'main-arrival-route.png') })
    append(file, { event: 'FSSDiscoveryScan', Progress: 0.2, BodyCount: 5, NonBodyCount: 0, SystemName: target.name, SystemAddress: target.address })
    await stays(main, '/exploration/route', 'a discovery scan opened System')
    append(file, { event: 'Scan', ScanType: 'AutoScan', BodyName: target.name, BodyID: 0, StarSystem: target.name, SystemAddress: target.address, DistanceFromArrivalLS: 0, StarType: 'K' })
    await waitPath(main, '/exploration/system', 'first Scan')
    result.main.jump = 'Route during charge and transit, Route on arrival, System on the first Scan'
    // Bodies.
    append(file, { event: 'Scan', ScanType: 'Detailed', BodyName: target.name + ' 3', BodyID: 3, StarSystem: target.name, SystemAddress: target.address, PlanetClass: 'Rocky body', Landable: true, AtmosphereType: 'Thin', SurfaceGravity: 1.2, SurfaceTemperature: 180, DistanceFromArrivalLS: 300 },
      { event: 'FSSBodySignals', BodyName: target.name + ' 3', BodyID: 3, SystemAddress: target.address, Signals: [{ Type: '$SAA_SignalType_Biological;', Type_Localised: 'Biological', Count: 2 }] })
    await delay(400)
    append(file, { event: 'ApproachBody', StarSystem: target.name, SystemAddress: target.address, Body: target.name + ' 4', BodyID: 4 })
    await stays(main, '/exploration/system', 'a body without biology opened Biologicals')
    append(file, { event: 'LeaveBody', StarSystem: target.name, SystemAddress: target.address, Body: target.name + ' 4', BodyID: 4 })
    append(file, { event: 'ApproachBody', StarSystem: target.name, SystemAddress: target.address, Body: target.name + ' 3', BodyID: 3 })
    await waitPath(main, '/exploration/biologicals', 'approach with biology')
    append(file, { event: 'LeaveBody', StarSystem: target.name, SystemAddress: target.address, Body: target.name + ' 3', BodyID: 3 })
    await waitPath(main, '/exploration/system', 'leave')
    result.main.bodies = 'no switch for a body without biology; Biologicals on approach with biology; System on leave'
    // Reconnect: a reload replays nothing.
    await main.goto(url + '/ship/status', { waitUntil: 'domcontentloaded' })
    await stays(main, '/ship/status', 'a reload replayed a transition')
    result.main.reconnect = 'reload replayed no transition'
    if (lan) {
      result.paired.autoSwitchOff = await at(lan) === '/cmdr/overview' ? 'no navigation with Auto Switch off' : 'NAVIGATED: ' + await at(lan)
      assert.equal(await at(lan), '/cmdr/overview', 'paired display with Auto Switch off navigated')
      // The paired display opts in with the map during FSD and no return.
      await lan.close()
      const lanCtx = await browser.newContext({ locale: 'en-US', viewport: { width: 960, height: 600 } })
      await lanCtx.addInitScript(preferences({ explorationAutoSwitch: true, galaxyMapDuringFSD: true, galaxyMapRestore: false }))
      lan = await lanCtx.newPage()
      await pairLAN(lan, main, lanURL)
      await lan.goto(lanURL + '/cmdr/overview', { waitUntil: 'domcontentloaded' })
      await lan.locator('body', { hasText: 'COMMANDER' }).first().waitFor({ timeout: 15000 })
      await delay(1200)
      status(journal, HYPER)
      await waitPath(lan, '/nav/galaxy', 'paired map during FSD')
      await waitPath(main, '/exploration/route', 'main Route during the same charge')
      append(file, { event: 'StartJump', JumpType: 'Hyperspace', StarSystem: home.name, SystemAddress: home.address })
      status(journal, TRANSIT)
      await delay(500)
      append(file, { event: 'FSDJump', StarSystem: home.name, SystemAddress: home.address, StarPos: [0, 0, 0] })
      status(journal, IDLE)
      await stays(lan, '/nav/galaxy', 'Return After Jump off left the map on arrival')
      await lan.screenshot({ path: path.join(shots, 'paired-arrival-map.png') })
      append(file, { event: 'Scan', ScanType: 'AutoScan', BodyName: home.name, BodyID: 0, StarSystem: home.name, SystemAddress: home.address, DistanceFromArrivalLS: 0, StarType: 'G' })
      await waitPath(lan, '/exploration/system', 'paired first Scan')
      await waitPath(main, '/exploration/system', 'main first Scan')
      result.paired.mapDuringFSD = 'Galaxy Map during charge and transit, stayed on arrival, System on the first Scan (main showed Route then System independently)'
    }
    // The header's own Auto-switch button is the master switch.
    const toggle = () => main.evaluate(() => document.querySelector('button[data-tooltip="Auto-switch exploration pages"]').click())
    await toggle()
    assert.equal(await main.evaluate(() => JSON.parse(window.localStorage.getItem('eridion:display:' + (window.sessionStorage.getItem('eridion:display-slot') || '1') + ':daedalus-socket-options')).explorationAutoSwitch), false)
    const before = await at(main)
    status(journal, HYPER)
    await stays(main, before, 'a charge navigated after the header switch was turned off')
    status(journal, IDLE)
    await delay(600)
    await toggle()
    status(journal, HYPER)
    await waitPath(main, '/exploration/route', 'charge after the header switch was turned on again')
    status(journal, IDLE)
    await waitPath(main, before, 'cancel after the header switch was turned on again')
    result.main.headerButton = 'header Auto-switch off: no navigation; on again: Route and back on cancel'
    // Terminal Settings: Navigation.
    await main.evaluate(() => document.querySelector('button[data-tooltip="Settings"]').click())
    await main.evaluate(() => document.querySelector('.modal-dialog__navigation .daedalus-terminal-route').closest('button').click())
    await main.locator('[data-g4i-navigation-settings]').waitFor({ timeout: 5000 })
    result.settings = await main.locator('[data-g4i-navigation-settings]').innerText()
    await delay(800)
    await main.screenshot({ path: path.join(shots, 'terminal-settings-navigation.png') })
  } finally {
    if (lanURL) await main.evaluate(async () => fetch('/owner/remote', { method: 'POST', headers: { 'Content-Type': 'application/json', 'X-Eridion-Scope': 'launcher' }, body: JSON.stringify({ action: 'disable' }) })).catch(() => {})
    await browser.close()
    child.stdin.end('quit\n')
    await delay(500)
  }
  result.passed = true
  console.log(JSON.stringify(result, null, 1))
}
main().catch(e => { console.error(e); process.exitCode = 1 })
