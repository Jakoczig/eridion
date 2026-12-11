// G4I consolidated corrections, items 4-6: BioScan radar states on the
// canonical frontend (synthetic data only).
// Usage: node scripts/testing/g4i-radar-visual.cjs <perf-host> <fixture-journal-dir> <workdir> <chromium> <playwright-core> <label> <screenshot-dir>
// Drives the physical sequence seen on body 67: an estimated Log (same game
// second as a stationary fix received first), then two Samples located by
// strictly earlier fixes, then Analyse. For every state and viewport it
// records the radar box, the drawn zones, the trail and the legend text, and
// writes a screenshot.
const fs = require('node:fs')
const os = require('node:os')
const net = require('node:net')
const path = require('node:path')
const { spawn } = require('node:child_process')
const [host, fixture, work, chromiumPath, pw, label, shots] = process.argv.slice(2)
const { chromium } = require(pw)

// G4I, 12 December: a LAN display is paired once with a launcher code.
async function pairLAN (page, owner, lanURL) {
  const { code } = await owner.evaluate(async () => (await fetch('/owner/remote', { method: 'POST', headers: { 'Content-Type': 'application/json', 'X-Eridion-Scope': 'launcher' }, body: JSON.stringify({ action: 'pair' }) })).json())
  await require('./g2d-visual.cjs').pairPage(page, lanURL, code)
}
const delay = ms => new Promise(resolve => setTimeout(resolve, ms))
const homeSystem = 'Audit Surface System'
const bodyName = homeSystem + ' 1'
const address = 7100001
const organism = {
  SystemAddress: address,
  Body: 1,
  Genus: '$Codex_Ent_Bacterial_Genus_Name;',
  Genus_Localised: 'Bacterium',
  Species: '$Codex_Ent_Bacterial_01_Name;',
  Species_Localised: 'Bacterium Aurasus',
  Variant: '$Codex_Ent_Bacterial_01_A_Name;',
  Variant_Localised: 'Bacterium Aurasus - Teal'
}
const viewports = { wide: { width: 1600, height: 900 }, paired: { width: 960, height: 600 } }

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
// Game timestamps have whole seconds.
const second = ms => new Date(Math.floor(ms / 1000) * 1000).toISOString().replace('.000Z', 'Z')
const append = (file, at, ...events) => fs.appendFileSync(file, events.map(e => JSON.stringify({ timestamp: second(at), ...e }) + '\n').join(''))
const status = (journal, at, p = {}) => fs.writeFileSync(path.join(journal, 'Status.json'), JSON.stringify({ timestamp: second(at), event: 'Status', Flags: 2097152, Flags2: 1, BodyName: bodyName, PlanetRadius: 1000000, Latitude: 3, Longitude: 2, Heading: 90, ...p }))
function privateAddress () {
  return Object.values(os.networkInterfaces()).flat().find(i => i && !i.internal && i.family === 'IPv4' && /^(10\.|192\.168\.|172\.(1[6-9]|2\d|3[01])\.)/.test(i.address))?.address
}
function freePort (host) {
  return new Promise((resolve, reject) => { const s = net.createServer(); s.once('error', reject); s.listen(0, host, () => { const p = s.address().port; s.close(() => resolve(p)) }) })
}
// Waits until the wall clock is early in a fresh second and returns it.
async function freshSecond () {
  while (Date.now() % 1000 > 150) await delay(10)
  return Date.now()
}

async function measure (page) {
  return page.evaluate(() => {
    const box = el => { if (!el) return null; const r = el.getBoundingClientRect(); return { w: Math.round(r.width), h: Math.round(r.height) } }
    const svg = document.querySelector('.bio-radar__svg')
    const all = svg ? [...svg.querySelectorAll('circle')] : []
    return {
      radar: box(svg),
      legendHeight: box(document.querySelector('.bio-radar__legend'))?.h ?? null,
      legend: document.querySelector('.bio-radar__legend')?.innerText.replace(/\s+/g, ' ').trim() ?? null,
      // Zones: original-sized exclusion circles (radius above 6 px).
      zones: all.filter(c => Number(c.getAttribute('r')) > 6 && /^rgba\((60, 255|255, 60)/.test(c.getAttribute('fill') || '')).length,
      approximateZones: svg ? svg.querySelectorAll('.bio-radar__zone--approx').length : 0,
      confirmedZones: svg ? svg.querySelectorAll('.bio-radar__zone--confirmed').length : 0,
      estimatedMarkers: svg ? svg.querySelectorAll('.bio-radar__estimated').length : 0,
      trail: !!svg?.querySelector('.bio-radar__track'),
      distanceText: document.querySelector('.bio-list__distance')?.innerText ?? null,
      guidance: document.querySelector('.bio-list__guidance')?.innerText ?? null,
      clearClaimed: /Clear —/.test(document.body.innerText)
    }
  })
}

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
  const result = { label, lan: null, states: {} }
  let lanURL
  const pages = {}
  pages.wide = await (await browser.newContext({ locale: 'en-US', viewport: viewports.wide })).newPage()
  try {
    append(file, Date.now(), { event: 'FSDJump', StarSystem: homeSystem, SystemAddress: address, StarPos: [0, 0, 0] })
    await pages.wide.goto(url + '/exploration/system', { waitUntil: 'domcontentloaded' })
    await pages.wide.locator('body', { hasText: homeSystem }).waitFor({ timeout: 15000 })
    append(file, Date.now(), { event: 'Scan', StarSystem: homeSystem, SystemAddress: address, BodyName: bodyName, BodyID: 1, ScanType: 'Detailed', PlanetClass: 'Rocky body', Radius: 1000000, Landable: true, AtmosphereType: 'carbonDioxide', SurfaceTemperature: 210, SurfaceGravity: 1.3, SurfacePressure: 5900 },
      { event: 'ApproachBody', StarSystem: homeSystem, SystemAddress: address, Body: bodyName, BodyID: 1 },
      { event: 'Touchdown', StarSystem: homeSystem, SystemAddress: address, Body: bodyName, BodyID: 1, Latitude: 3, Longitude: 2, PlayerControlled: true },
      { event: 'Disembark', StarSystem: homeSystem, SystemAddress: address, Body: bodyName, BodyID: 1, SRV: false, OnPlanet: true })
    await delay(300)
    status(journal, Date.now())
    // The paired viewport runs on a LAN display when a private interface
    // exists; otherwise on a second main-display context.
    const lanAddress = privateAddress()
    if (lanAddress) {
      const port = await freePort(lanAddress)
      const enabled = await pages.wide.evaluate(async ({ address, port }) => {
        const r = await fetch('/owner/remote', { method: 'POST', headers: { 'Content-Type': 'application/json', 'X-Eridion-Scope': 'launcher' }, body: JSON.stringify({ action: 'enable', address, port }) })
        return r.ok ? r.json() : { error: r.status }
      }, { address: lanAddress, port })
      lanURL = enabled.url
    }
    pages.paired = await (await browser.newContext({ locale: 'en-US', viewport: viewports.paired })).newPage()
    if (lanURL) await pairLAN(pages.paired, pages.wide, lanURL)
    result.lan = lanURL ? 'paired viewport on a LAN display (private interface)' : 'paired viewport on a second main-display context'
    await pages.wide.goto(url + '/exploration/biologicals', { waitUntil: 'domcontentloaded' })
    await pages.paired.goto((lanURL || url) + '/exploration/biologicals', { waitUntil: 'domcontentloaded' })
    for (const page of Object.values(pages)) await page.locator('.bio-radar__svg, .bio-tracker__radar-empty, .bio-tracker__empty').first().waitFor({ timeout: 15000 })

    const capture = async state => {
      await delay(900)
      result.states[state] = {}
      for (const [k, page] of Object.entries(pages)) {
        result.states[state][k] = await measure(page)
        await page.screenshot({ path: path.join(shots, `${label}-${state}-${k}.png`) })
      }
    }

    // Idle on the surface: radar without samples.
    let t = await freshSecond()
    status(journal, t, { Longitude: 2.0 })
    await delay(1100)
    await capture('idle')

    // 1. Log in the same game second as a stationary fix received first.
    t = await freshSecond()
    status(journal, t, { Longitude: 2.001 })
    await delay(1000)
    t = await freshSecond()
    status(journal, t, { Longitude: 2.001 })
    await delay(250)
    append(file, t, { event: 'ScanOrganic', ScanType: 'Log', ...organism })
    for (const page of Object.values(pages)) await page.locator('body', { hasText: 'Aurasus' }).first().waitFor({ timeout: 15000 })
    // Walk away (about 87 m per step) so the trail is visible.
    for (let i = 1; i <= 4; i++) { await delay(400); status(journal, Date.now(), { Longitude: 2.001 + i * 0.005 }) }
    await capture('first-sample')

    // 2. and 3. Samples located by a strictly earlier fix.
    for (const [state, lon] of [['second-sample', 2.05], ['third-sample', 2.1]]) {
      t = await freshSecond()
      status(journal, t, { Longitude: lon })
      await delay(1100)
      append(file, Date.now(), { event: 'ScanOrganic', ScanType: 'Sample', ...organism })
      await delay(600)
      for (let i = 1; i <= 3; i++) { await delay(400); status(journal, Date.now(), { Longitude: lon + i * 0.004 }) }
      await capture(state)
    }

    // Completion.
    append(file, Date.now(), { event: 'ScanOrganic', ScanType: 'Analyse', ...organism })
    await delay(600)
    status(journal, Date.now(), { Longitude: 2.13 })
    await delay(4500)
    await capture('complete')
  } finally {
    if (lanURL) await pages.wide.evaluate(async () => fetch('/owner/remote', { method: 'POST', headers: { 'Content-Type': 'application/json', 'X-Eridion-Scope': 'launcher' }, body: JSON.stringify({ action: 'disable' }) })).catch(() => {})
    await browser.close()
    child.stdin.end('quit\n')
    await delay(500)
  }
  console.log(JSON.stringify(result, null, 1))
}
main().catch(e => { console.error(e); process.exitCode = 1 })
