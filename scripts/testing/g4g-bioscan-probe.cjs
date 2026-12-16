// G4G audit-correction BioScan probe (main + LAN display, synthetic data).
// Usage: node scripts/testing/g4g-bioscan-probe.cjs <perf-host> <fixture-journal-dir> <workdir> <chromium> <playwright-core> <label>
// Measures: ten movement updates (latency, positions shown, full survey reads),
// a 10 s stationary hold, and off-surface page entry, on both displays.
const fs = require('node:fs')
const os = require('node:os')
const net = require('node:net')
const path = require('node:path')
const { spawn } = require('node:child_process')
const [host, fixture, work, chromiumPath, pw, label] = process.argv.slice(2)
const { chromium } = require(pw)

// G4I, 12 December: a LAN display is paired once with a launcher code.
async function pairLAN (page, owner, lanURL) {
  const { code } = await owner.evaluate(async () => (await fetch('/owner/remote', { method: 'POST', headers: { 'Content-Type': 'application/json', 'X-Eridion-Scope': 'launcher' }, body: JSON.stringify({ action: 'pair' }) })).json())
  await require('./g2d-visual.cjs').pairPage(page, lanURL, code)
}
const delay = ms => new Promise(resolve => setTimeout(resolve, ms))
const stamp = () => new Date().toISOString()
const homeSystem = 'Audit Surface System'
const bodyName = homeSystem + ' 1'
const address = 7100001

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
const append = (file, ...events) => fs.appendFileSync(file, events.map(e => JSON.stringify({ timestamp: stamp(), ...e }) + '\n').join(''))
const status = (journal, p = {}) => fs.writeFileSync(path.join(journal, 'Status.json'), JSON.stringify({ timestamp: stamp(), event: 'Status', Flags: 2097152, Flags2: 1, BodyName: bodyName, PlanetRadius: 1000000, Latitude: 3, Longitude: 2, Heading: 90, ...p }))
function privateAddress () {
  return Object.values(os.networkInterfaces()).flat().find(i => i && !i.internal && i.family === 'IPv4' && /^(10\.|192\.168\.|172\.(1[6-9]|2\d|3[01])\.)/.test(i.address))?.address
}
function freePort (host) {
  return new Promise((resolve, reject) => { const s = net.createServer(); s.once('error', reject); s.listen(0, host, () => { const p = s.address().port; s.close(() => resolve(p)) }) })
}
function watch (page, sent) {
  page.on('websocket', ws => ws.on('framesent', f => { try { const m = JSON.parse(f.payload); sent.push({ t: Date.now(), name: m.name }) } catch {} }))
}
const median = values => { const v = values.filter(x => x != null).sort((a, b) => a - b); return v.length ? v[Math.floor((v.length - 1) / 2)] : null }

async function main () {
  const { journal, file } = stage()
  const child = spawn(host, ['-journal', journal, '-profile', path.join(work, 'profile')], { stdio: ['pipe', 'pipe', 'pipe'] })
  let out = ''
  child.stdout.on('data', d => { out += d })
  child.stderr.on('data', d => { out += d })
  let url
  for (let i = 0; i < 500 && !url; i++) { url = /PERF_HOST_URL=(\S+)/.exec(out)?.[1]; await delay(20) }
  if (!url) throw Error('host did not start: ' + out)
  const browser = await chromium.launch({ executablePath: chromiumPath, headless: true })
  const result = { label, lan: null }
  let lanURL
  const mainCtx = await browser.newContext({ locale: 'en-US' })
  const main = await mainCtx.newPage()
  const sent = { main: [], lan: [] }
  watch(main, sent.main)
  try {
    append(file, { event: 'FSDJump', StarSystem: homeSystem, SystemAddress: address, StarPos: [0, 0, 0] })
    await main.goto(url + '/exploration/system', { waitUntil: 'domcontentloaded' })
    await main.locator('body', { hasText: homeSystem }).waitFor({ timeout: 15000 })
    append(file, { event: 'Scan', StarSystem: homeSystem, SystemAddress: address, BodyName: bodyName, BodyID: 1, ScanType: 'Detailed', PlanetClass: 'Rocky body', Radius: 1000000, Landable: true, AtmosphereType: 'carbonDioxide', SurfaceTemperature: 210, SurfaceGravity: 1.3, SurfacePressure: 5900 },
      { event: 'ApproachBody', StarSystem: homeSystem, SystemAddress: address, Body: bodyName, BodyID: 1 })
    await delay(300)
    status(journal)
    const pages = { main }
    const lanAddress = privateAddress()
    if (lanAddress) {
      const port = await freePort(lanAddress)
      const enabled = await main.evaluate(async ({ address, port }) => {
        const r = await fetch('/owner/remote', { method: 'POST', headers: { 'Content-Type': 'application/json', 'X-Eridion-Scope': 'launcher' }, body: JSON.stringify({ action: 'enable', address, port }) })
        return r.ok ? r.json() : { error: r.status }
      }, { address: lanAddress, port })
      lanURL = enabled.url
      if (lanURL) {
        const lan = await (await browser.newContext({ locale: 'en-US' })).newPage()
        await pairLAN(lan, main, lanURL)
        watch(lan, sent.lan)
        pages.lan = lan
        result.lan = 'enabled on private interface (synthetic data)'
      }
    }
    await main.goto(url + '/exploration/biologicals', { waitUntil: 'domcontentloaded' })
    if (pages.lan) await pages.lan.goto(lanURL + '/exploration/biologicals', { waitUntil: 'domcontentloaded' })
    await delay(1200)
    append(file, { event: 'ScanOrganic', ScanType: 'Log', SystemAddress: address, Body: 1, Genus: '$Codex_Ent_Bacterial_Genus_Name;', Genus_Localised: 'Bacterium', Species: '$Codex_Ent_Bacterial_01_Name;', Species_Localised: 'Bacterium Aurasus', Variant: '$Codex_Ent_Bacterial_01_A_Name;', Variant_Localised: 'Bacterium Aurasus - Teal' })
    for (const page of Object.values(pages)) await page.locator('body', { hasText: 'Bacterium Aurasus' }).waitFor({ timeout: 15000 })
    // Ensure the radar is visible before measuring (old builds expire it).
    status(journal, { Longitude: 2.0005 })
    for (const page of Object.values(pages)) await page.locator('.bio-radar__svg').waitFor({ timeout: 10000 })

    // 1. Ten movement updates, one second apart.
    const t0 = Date.now()
    const movement = Object.fromEntries(Object.keys(pages).map(k => [k, []]))
    for (let i = 0; i < 10; i++) {
      const lon = 2.001 + i * 0.0004
      const begin = Date.now()
      status(journal, { Longitude: lon, Heading: 45 + i })
      const target = `Lon ${lon.toFixed(4)}°`
      await Promise.all(Object.entries(pages).map(async ([k, page]) => {
        movement[k].push(await page.locator('body', { hasText: target }).waitFor({ timeout: 3000 }).then(() => Date.now() - begin).catch(() => null))
      }))
      await delay(Math.max(0, 1000 - (Date.now() - begin)))
    }
    result.movement = Object.fromEntries(Object.entries(movement).map(([k, v]) => [k, {
      latencyMs: v,
      medianMs: median(v),
      shown: v.filter(x => x != null).length,
      of: v.length,
      fullSurveyReads: sent[k].filter(s => s.name === 'getExplorationBiologicals' && s.t >= t0).length
    }]))

    // 2. Stationary: no Status write for 10 s.
    const hold = Object.fromEntries(Object.keys(pages).map(k => [k, []]))
    for (let i = 0; i < 10; i++) {
      await delay(1000)
      for (const [k, page] of Object.entries(pages)) hold[k].push(await page.locator('.bio-radar__svg').count() > 0)
    }
    result.stationary10s = Object.fromEntries(Object.entries(hold).map(([k, v]) => [k, { radarVisiblePerSecond: v, allVisible: v.every(Boolean) }]))
    result.sameFrameText = await Promise.all(Object.values(pages).map(p => p.locator('.bio-tracker__player-info').innerText().catch(() => null)))

    // 3. Off-surface page entry (supercruise, no body).
    status(journal, { Flags: 16777240, Flags2: 0, BodyName: undefined, Latitude: undefined, Longitude: undefined, PlanetRadius: undefined, Heading: undefined })
    await delay(500)
    const off = {}
    for (const [k, page] of Object.entries(pages)) {
      await page.reload({ waitUntil: 'domcontentloaded' })
      await delay(4000)
      off[k] = {
        loaderOpacity: await page.evaluate(() => { const l = document.querySelector('#loader'); return l ? Number(window.getComputedStyle(l).opacity) : null }),
        emptyStateShown: (await page.locator('body').innerText()).includes('Land on a body with biological signals')
      }
    }
    result.offSurfaceEntry = off
  } finally {
    if (lanURL) await main.evaluate(async () => fetch('/owner/remote', { method: 'POST', headers: { 'Content-Type': 'application/json', 'X-Eridion-Scope': 'launcher' }, body: JSON.stringify({ action: 'disable' }) })).catch(() => {})
    await browser.close()
    child.stdin.end('quit\n')
    await delay(500)
  }
  console.log(JSON.stringify(result, null, 1))
}
main().catch(e => { console.error(e); process.exitCode = 1 })
