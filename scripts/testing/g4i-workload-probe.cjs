#!/usr/bin/env node
// G4I realistic workload and fault-injection probe (synthetic data only).
// Usage: node scripts/testing/g4i-workload-probe.cjs <perf-host> <workdir> <chromium> <playwright-core> <label> [lowLatency=0|1] [seconds=240]
//
// A deterministic 50,000-event history (perf-journal-fixture.cjs), then a
// 200-stop route along which the commander jumps every 6 s, with scans and
// one Status write per second. The perf host runs with the production clock
// and spacing, and its mocked community provider answers route hops as
// recorded, unrecorded, incomplete, failed, rate limited or slowly
// (ERIDION_PERF_FAULTS). A main display and, when a private interface
// exists, a LAN display cycle System, Biologicals, Route and Data Inventory.
// Midway, the main display goes offline for 8 s. Records per-RPC latency,
// socket closes and reconnects, page readiness, frontend errors, requests
// still outstanding, host CPU, memory and goroutines, and a final goroutine
// dump (SIGQUIT).
'use strict'
/* global document, getComputedStyle, window */
const fs = require('node:fs')
const os = require('node:os')
const net = require('node:net')
const path = require('node:path')
const { spawn, execFileSync } = require('node:child_process')
const [host, work, chromiumPath, pw, label, lowLatency = '0', seconds = '240'] = process.argv.slice(2)
const { chromium } = require(pw)

// G4I, 12 December: a LAN display is paired once with a launcher code.
async function pairLAN (page, owner, lanURL) {
  const { code } = await owner.evaluate(async () => (await fetch('/owner/remote', { method: 'POST', headers: { 'Content-Type': 'application/json', 'X-Eridion-Scope': 'launcher' }, body: JSON.stringify({ action: 'pair' }) })).json())
  await require('./g2d-visual.cjs').pairPage(page, lanURL, code)
}
const delay = ms => new Promise(resolve => setTimeout(resolve, ms))
const second = (d = new Date()) => d.toISOString().replace(/\.\d{3}Z$/, 'Z')
const HOPS = 200
const hopName = i => 'Perf Route Hop ' + String(i).padStart(3, '0')
const hopAddress = i => 7100001 + i

function stage () {
  fs.rmSync(work, { recursive: true, force: true })
  const journal = path.join(work, 'journal')
  const profile = path.join(work, 'profile')
  fs.mkdirSync(profile, { recursive: true })
  execFileSync(process.execPath, [path.join(__dirname, 'perf-journal-fixture.cjs'), journal, '50000', '10000'])
  const files = fs.readdirSync(journal).filter(n => /^Journal\..*\.log$/.test(n)).sort()
  // Shift the history so that it ends ten minutes ago.
  const last = fs.readFileSync(path.join(journal, files.at(-1)), 'utf8').trimEnd().split('\n').at(-1)
  const offset = Date.now() - 600000 - Date.parse(JSON.parse(last).timestamp)
  for (const f of files) {
    const data = fs.readFileSync(path.join(journal, f), 'utf8').replace(/"timestamp":"([^"]+)"/g, (_, r) => `"timestamp":"${second(new Date(Date.parse(r) + offset))}"`)
    fs.writeFileSync(path.join(journal, f), data, { mode: 0o600 })
  }
  fs.writeFileSync(path.join(profile, 'community.json'), '{"enabled":true}', { mode: 0o600 })
  if (lowLatency === '1') fs.writeFileSync(path.join(profile, 'companion.json'), JSON.stringify({ restore: true, closeMode: 'tray', lowLatency: true, devices: [] }), { mode: 0o600 })
  return { journal, profile, file: path.join(journal, files.at(-1)) }
}
const append = (file, at, ...events) => fs.appendFileSync(file, events.map(e => JSON.stringify({ timestamp: at, ...e }) + '\n').join(''))
function privateAddress () {
  return Object.values(os.networkInterfaces()).flat().find(i => i && !i.internal && i.family === 'IPv4' && /^(10\.|192\.168\.|172\.(1[6-9]|2\d|3[01])\.)/.test(i.address))?.address
}
function freePort (h) { return new Promise((resolve, reject) => { const s = net.createServer(); s.once('error', reject); s.listen(0, h, () => { const p = s.address().port; s.close(() => resolve(p)) }) }) }
const ticks = pid => { const f = fs.readFileSync(`/proc/${pid}/stat`, 'utf8').split(') ')[1].split(' '); return Number(f[11]) + Number(f[12]) }
const rss = pid => Number(/VmRSS:\s+(\d+)/.exec(fs.readFileSync(`/proc/${pid}/status`, 'utf8'))[1]) / 1024

let startedAt = Date.now()
async function main () {
  const { journal, profile, file } = stage()
  const stats = path.join(work, 'host-stats.jsonl')
  const env = { ...process.env, ERIDION_PERF_FAULTS: '1', ERIDION_PERF_REAL_CLOCK: '1', ERIDION_PERF_STATS: stats }
  const child = spawn(host, ['-journal', journal, '-profile', profile], { stdio: ['pipe', 'pipe', 'pipe'], env })
  let out = ''
  child.stdout.on('data', d => { out += d })
  child.stderr.on('data', d => { out += d })
  let url
  for (let i = 0; i < 3000 && !url; i++) { url = /PERF_HOST_URL=(\S+)/.exec(out)?.[1]; await delay(20) }
  if (!url) throw Error('host did not start: ' + out.slice(-2000))
  startedAt = Date.now() // request times are reported from host start
  const result = { label, lowLatency: lowLatency === '1', hops: HOPS }
  const browser = await chromium.launch({ executablePath: chromiumPath, headless: true })
  const displays = {}
  let lanURL
  try {
    const route = { timestamp: second(), event: 'NavRoute', Route: Array.from({ length: HOPS }, (_, i) => ({ StarSystem: hopName(i), SystemAddress: hopAddress(i), StarPos: [i * 20, 0, 0], StarClass: i % 3 ? 'K' : 'M' })) }
    append(file, second(), { event: 'FSDJump', StarSystem: hopName(0), SystemAddress: hopAddress(0), StarPos: [0, 0, 0], StarClass: 'M' })
    fs.writeFileSync(path.join(journal, 'NavRoute.json'), JSON.stringify(route))
    append(file, second(), { event: 'NavRoute' })
    const lanAddress = privateAddress()
    const pages = [['main', url]]
    const ctxMain = await browser.newContext({ locale: 'en-US' })
    const main = await ctxMain.newPage()
    await main.goto(url + '/exploration/route', { waitUntil: 'domcontentloaded' })
    if (lanAddress) {
      const port = await freePort(lanAddress)
      const enabled = await main.evaluate(async ({ address, port }) => {
        const r = await fetch('/owner/remote', { method: 'POST', headers: { 'Content-Type': 'application/json', 'X-Eridion-Scope': 'launcher' }, body: JSON.stringify({ action: 'enable', address, port }) })
        return r.ok ? r.json() : { error: r.status }
      }, { address: lanAddress, port })
      lanURL = enabled.url
      if (lanURL) pages.push(['lan', lanURL])
    }
    result.lan = !!lanURL
    for (const [name, base] of pages) {
      const page = name === 'main' ? main : await (await browser.newContext({ locale: 'en-US' })).newPage()
      if (name === 'lan') await pairLAN(page, main, base)
      const d = { page, base, rpc: {}, done: [], closes: [], opens: 0, errors: [], navigations: [] }
      displays[name] = d
      page.on('console', m => { if (m.type() === 'error') d.errors.push(m.text().slice(0, 200)) })
      page.on('pageerror', e => d.errors.push(String(e).slice(0, 200)))
      page.on('websocket', ws => {
        d.opens++
        ws.on('close', () => d.closes.push(Date.now()))
        ws.on('framesent', f => { try { const m = JSON.parse(f.payload); if (m.requestId) d.rpc[m.requestId] = { name: m.name, t: Date.now() } } catch {} })
        ws.on('framereceived', f => {
          try {
            const m = JSON.parse(f.payload)
            const sent = m.requestId && d.rpc[m.requestId]
            if (sent) { d.done.push({ name: sent.name, at: sent.t - startedAt, ms: Date.now() - sent.t, error: m.error ? String(m.error).slice(0, 80) : undefined, bytes: f.payload.length }); delete d.rpc[m.requestId] }
          } catch {}
        })
      })
      // Close codes as the page sees them (1006 = abnormal, no close frame).
      await page.addInitScript(() => {
        window.__wsCloses = []
        // A Proxy keeps the native constructor, prototype and constants.
        window.WebSocket = new Proxy(window.WebSocket, {
          construct (Target, args) {
            const ws = new Target(...args)
            ws.addEventListener('close', e => window.__wsCloses.push({ code: e.code, reason: e.reason, t: Date.now() }))
            return ws
          }
        })
      })
      if (name !== 'main') await page.goto(base + '/exploration/route', { waitUntil: 'domcontentloaded' })
      else await page.reload({ waitUntil: 'domcontentloaded' })
    }
    const cycle = ['/exploration/system', '/exploration/biologicals', '/exploration/route', '/exploration/inventory']
    const ready = async (d, target) => {
      const t0 = Date.now()
      // Client-side navigation, as a person clicks: the display keeps its
      // one terminal connection.
      const routed = await d.page.evaluate(t => { if (!window.next?.router) return false; window.next.router.push(t); return true }, target).catch(() => false)
      if (!routed) await d.page.goto(d.base + target, { waitUntil: 'domcontentloaded' }).catch(() => {})
      await delay(100)
      let state = 'loading'
      while (Date.now() - t0 < 15000) {
        state = await d.page.evaluate(() => {
          const loader = document.querySelector('#loader')
          if (loader && Number(getComputedStyle(loader).opacity) > 0.05) return 'loading'
          return /Failed to load|unavailable|error/i.test(document.body.innerText) ? 'error-shown' : 'ready'
        }).catch(() => 'navigating')
        if (state === 'ready' || state === 'error-shown') break
        await delay(150)
      }
      d.navigations.push({ target, state, ms: Date.now() - t0, at: t0 - startedAt })
    }
    const start = Date.now()
    const cpu0 = ticks(child.pid)
    let hop = 0

    const until = start + Number(seconds) * 1000
    const background = (async () => {
      let lastJump = 0
      while (Date.now() < until) {
        const now = second()
        fs.writeFileSync(path.join(journal, 'Status.json'), JSON.stringify({ timestamp: now, event: 'Status', Flags: 16777216 | 16, Flags2: 0, GuiFocus: 0, Fuel: { FuelMain: 20, FuelReservoir: 0.5 } }))
        if (Date.now() - lastJump >= 6000 && hop < HOPS - 1) {
          lastJump = Date.now()
          hop++
          append(file, now,
            { event: 'StartJump', JumpType: 'Hyperspace', StarSystem: hopName(hop), SystemAddress: hopAddress(hop), StarClass: 'K' },
            { event: 'FSDJump', StarSystem: hopName(hop), SystemAddress: hopAddress(hop), StarPos: [hop * 20, 0, 0], JumpDist: 20, FuelUsed: 1.2, FuelLevel: 20 },
            { event: 'FSSDiscoveryScan', Progress: 0.5, BodyCount: 6, NonBodyCount: 2, SystemName: hopName(hop), SystemAddress: hopAddress(hop) },
            ...[1, 2, 3].map(b => ({ event: 'Scan', ScanType: 'Detailed', BodyName: hopName(hop) + ' ' + b, BodyID: b, StarSystem: hopName(hop), SystemAddress: hopAddress(hop), DistanceFromArrivalLS: 100 * b, PlanetClass: 'Rocky body', Landable: true, MassEM: 0.1, Radius: 1500000, SurfaceGravity: 2, SurfaceTemperature: 170, WasDiscovered: false, WasMapped: false })))
        }
        await delay(1000)
      }
    })()
    const navigators = Object.values(displays).map(async (d, n) => {
      let i = n
      while (Date.now() < until) {
        await ready(d, cycle[i % cycle.length])
        i++
        await delay(1500)
      }
    })
    // Interrupt the main display's connection midway.
    const interruption = (async () => {
      await delay(Number(seconds) * 500)

      result.interruptionAt = Date.now() - start
      await ctxMain.setOffline(true)
      await delay(8000)
      await ctxMain.setOffline(false)
    })()
    // A real server-side close: LAN access is switched off and on again
    // (same address and port); the LAN display must reconnect and recover.
    const lanRestart = (async () => {
      if (!lanURL) return
      await delay(Number(seconds) * 750)
      result.lanRestartAt = Date.now() - startedAt
      const remote = action => main.evaluate(async ({ action, address, port }) => {
        const r = await fetch('/owner/remote', { method: 'POST', headers: { 'Content-Type': 'application/json', 'X-Eridion-Scope': 'launcher' }, body: JSON.stringify(action === 'enable' ? { action, address, port } : { action }) })
        return r.status
      }, { action, address: lanAddress, port: Number(new URL(lanURL).port) }).catch(e => String(e))
      result.lanRestart = [await remote('disable')]
      await delay(3000)
      result.lanRestart.push(await remote('enable'))
    })()
    const samples = []
    const sampler = (async () => {
      while (Date.now() < until) { samples.push(rss(child.pid)); await delay(2000) }
    })()
    await Promise.all([background, ...navigators, interruption, lanRestart, sampler])
    result.hopsJumped = hop
    result.cpuPercent = +((ticks(child.pid) - cpu0) / ((Date.now() - start) / 10)).toFixed(1)
    result.rssMiB = { max: +Math.max(...samples).toFixed(1), end: +samples.at(-1).toFixed(1) }

    await delay(3000)
    for (const [name, d] of Object.entries(displays)) {
      const byName = {}
      for (const r of d.done) {
        const b = byName[r.name] = byName[r.name] || { n: 0, ms: [], errors: 0, maxBytes: 0 }
        b.n++; b.ms.push(r.ms); if (r.error) b.errors++; b.maxBytes = Math.max(b.maxBytes, r.bytes)
      }
      const pct = (a, p) => a.length ? a.slice().sort((x, y) => x - y)[Math.min(a.length - 1, Math.floor(a.length * p))] : null
      const codes = await d.page.evaluate(() => window.__wsCloses || []).catch(() => [])
      result[name] = {
        socketCloseCodes: codes.map(c => c.code),
        socketsOpened: d.opens,
        socketsClosed: d.closes.length,
        outstandingRequests: Object.values(d.rpc).map(r => r.name),
        frontendErrors: d.errors.length,
        frontendErrorSamples: [...new Set(d.errors)].slice(0, 5),
        navigations: d.navigations.length,
        navigationsNotReady: d.navigations.filter(x => x.state !== 'ready').map(x => x.target + ' ' + x.state + ' ' + x.ms + 'ms'),
        navigationsAfterLanRestart: result.lanRestartAt ? d.navigations.filter(x => x.at > result.lanRestartAt + 8000).map(x => x.state) : [],
        navigationByPage: Object.fromEntries(cycle.map(t => [t, { n: d.navigations.filter(x => x.target === t).length, notReady: d.navigations.filter(x => x.target === t && x.state !== 'ready').length, maxMs: Math.max(0, ...d.navigations.filter(x => x.target === t).map(x => x.ms)) }])),
        navigationMs: { p50: pct(d.navigations.map(x => x.ms), 0.5), p95: pct(d.navigations.map(x => x.ms), 0.95), max: Math.max(0, ...d.navigations.map(x => x.ms)) },
        slowest: d.done.slice().sort((x, y) => y.ms - x.ms).slice(0, 5).map(r => r.name + ' ' + r.ms + 'ms at +' + Math.round(r.at / 1000) + 's'),
        rpc: Object.fromEntries(Object.entries(byName).sort().map(([k, b]) => [k, { n: b.n, p50: pct(b.ms, 0.5), p95: pct(b.ms, 0.95), max: Math.max(...b.ms), errors: b.errors, maxBytes: b.maxBytes }]))
      }
    }
    const hostStats = fs.existsSync(stats) ? fs.readFileSync(stats, 'utf8').trim().split('\n').map(l => JSON.parse(l)) : []
    result.goroutines = { max: Math.max(0, ...hostStats.map(s => s.goroutines)), end: hostStats.at(-1)?.goroutines }
    result.mockRequests = fs.existsSync(path.join(profile, 'mock-requests.jsonl')) ? fs.readFileSync(path.join(profile, 'mock-requests.jsonl'), 'utf8').trim().split('\n').length : 0
    const logs = path.join(profile, 'logs', 'eridion.log')
    if (fs.existsSync(logs)) {
      const text = fs.readFileSync(logs, 'utf8')
      result.routeReplacementLogs = (text.match(/Route stops replaced/g) || []).length
      result.routeProgressLogs = (text.match(/Route progress|route advanced/gi) || []).length
    }
  } finally {
    await browser.close()
    child.kill('SIGQUIT') // Go prints every goroutine's stack and exits
    await delay(1500)
    fs.writeFileSync(path.join(work, 'host-output.txt'), out)
    const dump = out.slice(out.indexOf('goroutine '))
    result.goroutineDumpCount = (dump.match(/^goroutine \d+/gm) || []).length
    console.log(JSON.stringify(result, null, 1))
  }
}
main().catch(e => { console.error(e); process.exitCode = 1 })
