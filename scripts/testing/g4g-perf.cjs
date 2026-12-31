#!/usr/bin/env node
// Linux synthetic desktop-service and browser comparison. Run inside a namespace with no external network.
'use strict'
const assert = require('node:assert/strict')
const { spawn, execFileSync } = require('node:child_process')
const fs = require('node:fs')
const net = require('node:net')
const os = require('node:os')
const path = require('node:path')
const { setTimeout: delay } = require('node:timers/promises')
const { parseArgs } = require('node:util')

const { values: args } = parseArgs({
  options: {
    original: { type: 'string' },
    g4f: { type: 'string' },
    g4g: { type: 'string' },
    'g4g-compact': { type: 'string' },
    'g4g-bio': { type: 'string' },
    fixture: { type: 'string' },
    playwright: { type: 'string' },
    chromium: { type: 'string' },
    lan: { type: 'string' },
    out: { type: 'string' },
    repetitions: { type: 'string', default: '3' },
    seconds: { type: 'string', default: '20' },
    focus: { type: 'string', default: 'all' }
  }
})
const { chromium } = require(path.resolve(args.playwright))
const clockTicks = Number(execFileSync('getconf', ['CLK_TCK'], { encoding: 'utf8' }))
const homeSystem = 'Perf Surface System'
const bodyName = homeSystem + ' 1'
const baseAddress = 7100001
const bodyScan = {
  event: 'Scan',
  StarSystem: homeSystem,
  SystemAddress: baseAddress,
  BodyName: bodyName,
  BodyID: 1,
  ScanType: 'Detailed',
  PlanetClass: 'Rocky body',
  Radius: 1000000,
  Landable: true,
  AtmosphereType: 'carbonDioxide',
  SurfaceTemperature: 210,
  SurfaceGravity: 1.3,
  SurfacePressure: 5900
}
const stamp = () => new Date().toISOString()

function proc (pid) {
  try {
    const stat = fs.readFileSync(`/proc/${pid}/stat`, 'utf8')
    const fields = stat.slice(stat.lastIndexOf(')') + 2).split(' ')
    return { parent: Number(fields[1]), cpu: (Number(fields[11]) + Number(fields[12])) / clockTicks }
  } catch { return null }
}

function memory (pid) {
  try {
    const values = fs.readFileSync(`/proc/${pid}/smaps_rollup`, 'utf8')
    const kb = field => Number(values.match(new RegExp(`^${field}:\\s+(\\d+)`, 'm'))?.[1] || 0)
    return { privateKB: kb('Private_Clean') + kb('Private_Dirty'), pssKB: kb('Pss') }
  } catch { return { privateKB: 0, pssKB: 0 } }
}

function processTree (root) {
  const all = fs.readdirSync('/proc').filter(p => /^\d+$/.test(p)).map(Number)
  const stats = new Map(all.map(pid => [pid, proc(pid)]).filter(([, stat]) => stat))
  const members = new Set([root])
  for (let count = 0; count !== members.size;) {
    count = members.size
    for (const [pid, stat] of stats) if (members.has(stat.parent)) members.add(pid)
  }
  return [...members].flatMap(pid => {
    const stat = stats.get(pid)
    return stat ? [{ pid, cpu: stat.cpu, ...memory(pid) }] : []
  })
}

function record (host, browser) {
  return { host: processTree(host), browser: processTree(browser) }
}

function summarize (samples, elapsedMs) {
  const result = { elapsedMs: Math.round(elapsedMs) }
  assert.ok(samples.length > 1)
  for (const kind of ['host', 'browser']) {
    assert.ok(samples.every(sample => sample[kind].length), `missing ${kind} process tree`)
    const accumulated = new Map()
    for (const sample of samples) {
      for (const entry of sample[kind]) if (!accumulated.has(entry.pid)) accumulated.set(entry.pid, entry.cpu)
    }
    let cpu = 0
    for (const sample of samples.toReversed()) {
      for (const entry of sample[kind]) {
        if (!accumulated.has(entry.pid)) continue
        cpu += Math.max(0, entry.cpu - accumulated.get(entry.pid))
        accumulated.delete(entry.pid)
      }
    }
    const meanMB = field => +(samples.reduce((sum, sample) => sum + sample[kind].reduce((subtotal, entry) => subtotal + entry[field], 0), 0) / samples.length / 1024).toFixed(2)
    result[kind] = { cpuSeconds: +cpu.toFixed(2), privateMiB: meanMB('privateKB'), pssMiB: meanMB('pssKB') }
  }
  return result
}

function countFrames (page, onFrame) {
  const counts = { received: {}, sent: {} }
  page.on('websocket', ws => {
    for (const [event, dir] of [['framereceived', 'received'], ['framesent', 'sent']]) {
      ws.on(event, ({ payload }) => {
        let frame
        try { frame = JSON.parse(payload) } catch { frame = {} }
        const name = frame.name || 'unnamed'
        onFrame(frame, dir)
        const stats = counts[dir][name] ||= { frames: 0, bytes: 0 }
        stats.frames++
        stats.bytes += Buffer.byteLength(payload)
      })
    }
  })
  return counts
}

function frameDelta (before, after) {
  return Object.fromEntries(Object.entries(after).map(([dir, names]) => [dir, Object.fromEntries(
    Object.entries(names).flatMap(([name, stats]) => {
      const frames = stats.frames - (before[dir][name]?.frames || 0)
      return frames ? [[name, { frames, bytes: stats.bytes - (before[dir][name]?.bytes || 0) }]] : []
    })
  )]))
}

// Keep the full generated history inside the original's seven-day startup window.
function stageJournal (source, journal) {
  const files = fs.readdirSync(source).filter(name => /^Journal\..*\.log$/.test(name)).sort()
  assert.ok(files.length, 'synthetic fixture has no journal files')
  const last = fs.readFileSync(path.join(source, files.at(-1)), 'utf8').trimEnd().split('\n').at(-1)
  const offset = Date.now() - 600000 - Date.parse(JSON.parse(last).timestamp)
  fs.mkdirSync(journal)
  for (const file of files) {
    const data = fs.readFileSync(path.join(source, file), 'utf8')
    const rebased = data.replace(/"timestamp":"([^"]+)"/g, (_, raw) => `"timestamp":"${new Date(Date.parse(raw) + offset).toISOString()}"`)
    fs.writeFileSync(path.join(journal, file), rebased, { mode: 0o600 })
  }
  return path.join(journal, files.at(-1))
}

function append (file, ...events) {
  fs.appendFileSync(file, events.map(event => JSON.stringify({ timestamp: stamp(), ...event }) + '\n').join(''))
}

function writeStatus (journal, player = {}) {
  fs.writeFileSync(path.join(journal, 'Status.json'), JSON.stringify({
    timestamp: stamp(),
    event: 'Status',
    Flags: 2097152,
    Flags2: 1,
    BodyName: bodyName,
    PlanetRadius: 1000000,
    Latitude: 3,
    Longitude: 2,
    Heading: 90,
    ...player
  }))
}

function writeRoute (journal, length) {
  const route = Array.from({ length }, (_, i) => ({
    StarSystem: i ? `Perf Route Hop ${String(i).padStart(3, '0')}` : homeSystem,
    SystemAddress: baseAddress + i,
    StarPos: [i * 3, 0, i * 2],
    StarClass: 'G'
  }))
  fs.writeFileSync(path.join(journal, 'NavRoute.json'), JSON.stringify({ timestamp: stamp(), event: 'NavRoute', Route: route }))
  return route.at(-1).StarSystem
}

async function reservePort (address) {
  const listener = net.createServer()
  await new Promise((resolve, reject) => listener.once('error', reject).listen(0, address, resolve))
  const { port } = listener.address()
  await new Promise(resolve => listener.close(resolve))
  return port
}

async function startHost (label, executable, directory) {
  const journal = path.join(directory, 'journal')
  const profile = path.join(directory, 'profile')
  const original = label === 'original'
  const port = original && await reservePort('127.0.0.1')
  const begin = performance.now()
  const child = original
    ? spawn(process.execPath, ['--require', path.join(__dirname, 'g4g-perf-original-edsm.cjs'), 'src/service/main.js', '--save-game-dir', journal, '--port', port], {
      cwd: executable, env: { ...process.env, HOME: profile, XDG_CONFIG_HOME: profile }, stdio: ['pipe', 'pipe', 'pipe']
    })
    : spawn(executable, ['-journal', journal, '-profile', profile], { stdio: ['pipe', 'pipe', 'pipe'] })
  let diagnostics = ''
  child.stderr.on('data', chunk => { diagnostics += chunk; diagnostics = diagnostics.slice(-12000) })
  child.stdout.on('data', chunk => { diagnostics += chunk; diagnostics = diagnostics.slice(-12000) })
  const exited = new Promise(resolve => child.once('exit', resolve))
  const stop = async () => {
    if (original) child.kill('SIGTERM'); else child.stdin.end('quit\n')
    const timeout = setTimeout(() => child.kill('SIGKILL'), 5000)
    await exited
    clearTimeout(timeout)
  }
  try {
    let url
    while (!url) {
      if (child.exitCode != null || performance.now() - begin > 10000) throw Error(`service startup failed\n${diagnostics}`)
      if (original && diagnostics.includes(`Listening on port ${port}`)) url = `http://127.0.0.1:${port}`
      if (!original) url = diagnostics.match(/PERF_HOST_URL=(http:\/\/[^\s]+)/)?.[1]
      if (!url) await delay(10)
    }
    return { begin, pid: child.pid, profile, url, port, stop, diagnostics: () => diagnostics }
  } catch (error) {
    await stop()
    throw error
  }
}

async function waitText (page, selector, text, timeout = 20000) {
  await page.waitForFunction(({ selector, text }) => [...document.querySelectorAll(selector)]
    .some(element => element.innerText.toLowerCase().includes(text.toLowerCase())), { selector, text }, { timeout, polling: 'raf' })
}

async function waitHeading (page, system) {
  await waitText(page, '.navigation-panel__route-heading', system)
}

async function openBrowser (browser, url, viewport) {
  const context = await browser.newContext({ viewport })
  const page = await context.newPage()
  let loaded = false
  const frames = countFrames(page, (frame, dir) => {
    if (dir === 'received' && ['getLoadingStatus', 'loadingProgress'].includes(frame.name) && frame.message?.loadingComplete) loaded = true
  })
  await page.goto(url, { waitUntil: 'domcontentloaded' })
  return { context, page, frames, loaded: () => loaded }
}

async function remote (local, address, action) {
  const data = action === 'enable' ? { action, address, port: await reservePort(address) } : { action }
  const response = await local.context.request.post(new URL('/owner/remote', local.page.url()).href, {
    data, headers: { Origin: new URL(local.page.url()).origin, 'X-Eridion-Scope': 'launcher' }
  })
  if (!response.ok()) throw Error(`remote listener ${action}: ${response.status()} ${await response.text()}`)
  return response.json()
}

async function launcherRPC (page, name, message) {
  return page.evaluate(({ name, message }) => new Promise((resolve, reject) => {
    const socket = new window.WebSocket(window.location.origin.replace('http:', 'ws:') + '/?scope=launcher')
    const timeout = setTimeout(() => { socket.close(); reject(Error('Launcher RPC timed out')) }, 5000)
    socket.onopen = () => socket.send(JSON.stringify({ requestId: 'perf', name, message }))
    socket.onmessage = event => {
      const response = JSON.parse(event.data)
      if (response.requestId !== 'perf') return
      clearTimeout(timeout)
      socket.close()
      if (response.error) reject(Error(response.error)); else resolve(response.message)
    }
  }), { name, message })
}

function requests (profile) {
  try { return fs.readFileSync(path.join(profile, 'mock-requests.jsonl'), 'utf8').trim().split('\n').filter(Boolean) } catch (error) {
    if (error.code === 'ENOENT') return []
    throw error
  }
}

async function allCommunityRows (page, original) {
  // G4I final refinement: both builds are measured by the per-stop badges
  // (the ERIDION summary line was removed).
  await page.waitForFunction(() => document.querySelectorAll('.exploration-route__table tbody tr .exploration-route__body-status--complete').length === 105, null, { timeout: original ? 25000 : 30000 })
}

async function measureAstronomy (browser, label, executable, directory, journalFile, result) {
  const original = label === 'original'
  if (original) fs.writeFileSync(path.join(directory, 'profile', 'mock-astronomy'), '')
  const host = await startHost(label, executable, directory)
  let local
  try {
    local = await openBrowser(browser, host.url + '/cmdr/overview', { width: 1280, height: 800 })
    const deadline = performance.now() + 20000
    while (!local.loaded() && performance.now() < deadline) await delay(25)
    assert.ok(local.loaded(), 'journal import readiness was not observed on Commander overview')
    const journal = path.dirname(journalFile)
    append(journalFile, { event: 'FSDJump', StarSystem: homeSystem, SystemAddress: baseAddress, StarPos: [0, 0, 0] })
    writeRoute(journal, 105)
    append(journalFile, { event: 'NavRoute' })
    await delay(700)
    const workingSetBefore = memory(host.pid)
    const begin = performance.now()
    if (!original) await launcherRPC(local.page, 'setGoCommunityEnabled', { enabled: true })
    await local.page.goto(host.url + '/exploration/route', { waitUntil: 'domcontentloaded' })
    await allCommunityRows(local.page, original)
    result.mockRouteEnrichedMs = +(performance.now() - begin).toFixed(1)
    result.mockRouteHostMemory = { before: workingSetBefore, after: memory(host.pid) }
    const coldRequests = requests(host.profile)
    result.mockRouteRequests = coldRequests.length
    result.mockRouteUniqueSystems = new Set(coldRequests).size
    // The pinned service can keep the journal-backed current system in memory.
    assert.ok(result.mockRouteUniqueSystems >= (original ? 104 : 105))
    const warm = performance.now()
    await local.page.reload({ waitUntil: 'domcontentloaded' })
    await allCommunityRows(local.page, original)
    result.mockRouteWarmMs = +(performance.now() - warm).toFixed(1)
    result.mockRouteWarmRequests = requests(host.profile).length - coldRequests.length
  } catch (error) {
    result.mockRouteError = error.message.split('\n')[0]
    result.mockRouteRequests = requests(host.profile).length
    result.mockRouteVisible = await local?.page.locator('body').innerText({ timeout: 500 }).then(text => text.slice(0, 700)).catch(() => undefined)
  } finally {
    await local?.context.close()
    await host.stop()
  }
}

async function window (host, browser, views, duration, activity = () => {}) {
  const initialFrames = views.map(view => structuredClone(view.frames))
  const begin = performance.now()
  const samples = [record(host, browser)]
  for (let i = 0; i < duration * 4; i++) {
    await activity(i)
    await delay(Math.max(0, 250 * (i + 1) - (performance.now() - begin)))
    if ((i + 1) % 4 === 0) samples.push(record(host, browser))
  }
  return { ...summarize(samples, performance.now() - begin), websocket: views.map((view, i) => frameDelta(initialFrames[i], view.frames)) }
}

async function measure (label, executable, rep, lan) {
  const original = label === 'original'
  const duration = Number(args.seconds)
  const directory = fs.mkdtempSync(path.join(os.tmpdir(), `g4g-perf-${label}-`))
  const journal = path.join(directory, 'journal')
  const journalFile = stageJournal(args.fixture, journal)
  fs.mkdirSync(path.join(directory, 'profile'), { mode: 0o700 })
  append(journalFile, { event: 'Location', StarSystem: homeSystem, SystemAddress: baseAddress, StarPos: [0, 0, 0], Body: bodyName, BodyID: 1 },
    bodyScan,
    { event: 'ApproachBody', StarSystem: homeSystem, SystemAddress: baseAddress, Body: bodyName, BodyID: 1 })
  writeStatus(journal)
  writeRoute(journal, 2)
  const result = { label, rep, startedAt: stamp() }
  let browserServer, browser, host, local, lanView
  try {
    browserServer = await chromium.launchServer({ executablePath: args.chromium, args: ['--no-sandbox', '--disable-background-timer-throttling', '--disable-renderer-backgrounding'] })
    browser = await chromium.connect(browserServer.wsEndpoint())
    const browserRoot = browserServer.process().pid
    if (args.focus === 'astronomy') {
      writeRoute(journal, 105)
      await measureAstronomy(browser, label, executable, directory, journalFile, result)
      return result
    }
    for (const mode of ['cold', 'warm']) {
      host = await startHost(label, executable, directory)
      local = await openBrowser(browser, host.url + '/nav/route', { width: 1280, height: 800 })
      await waitHeading(local.page, homeSystem)
      result[mode + 'StartupMs'] = +(performance.now() - host.begin).toFixed(1)
      result[mode + 'Host'] = processTree(host.pid)
      if (mode === 'cold') {
        await local.context.close()
        await host.stop()
        host = null
      }
    }
    await delay(2500)
    if (args.focus !== 'dual') result.idle = await window(host.pid, browserRoot, [local], duration)
    result.journalToVisibleMs = []
    for (let i = 0; i < 12; i++) {
      const target = `Perf Live Jump ${i} End`
      const begin = performance.now()
      append(journalFile, { event: 'FSDJump', StarSystem: target, SystemAddress: baseAddress + 200 + i, StarPos: [i + 2, 0, 0] })
      await waitHeading(local.page, target)
      result.journalToVisibleMs.push(+(performance.now() - begin).toFixed(1))
      await delay(150 + (i * 83) % 230)
    }
    const lanURL = original ? `http://${lan}:${host.port}` : (await remote(local, lan, 'enable')).url
    lanView = await openBrowser(browser, lanURL + '/nav/route', { width: 1024, height: 768 })
    if (!original) {
      // G4I, 12 December: the LAN display is paired once with a launcher code.
      await require('./g2d-visual.cjs').pairPage(lanView.page, lanURL, (await remote(local, lan, 'pair')).code)
      await lanView.page.goto(lanURL + '/nav/route', { waitUntil: 'domcontentloaded' })
    }
    await waitHeading(lanView.page, 'Perf Live Jump 11 End')
    const samples = []
    result.mainPlusRemote = await window(host.pid, browserRoot, [local, lanView], duration, async i => {
      if (i % 8 !== 0) return
      const target = `Perf Dual Jump ${i} End`
      const begin = performance.now()
      append(journalFile, { event: 'FSDJump', StarSystem: target, SystemAddress: baseAddress + 400 + i, StarPos: [i + 4, 0, 0] })
      samples.push(Promise.all([local, lanView].map(async view => {
        await waitHeading(view.page, target)
        return +(performance.now() - begin).toFixed(1)
      })))
    })
    result.dualJournalToVisibleMs = await Promise.all(samples)
    if (!original) {
      assert.equal((await remote(local, lan, 'disable')).enabled, false)
      await assert.rejects(() => fetch(lanURL))
      result.lanDisabledListener = true
    }
    await lanView.context.close()
    lanView = null
    if (args.focus === 'dual') return result

    append(journalFile, { event: 'FSDJump', StarSystem: homeSystem, SystemAddress: baseAddress, StarPos: [0, 0, 0] })
    await waitHeading(local.page, homeSystem)
    const routeBegin = performance.now()
    const end = writeRoute(journal, 105)
    // Notify both implementations of the exact route-file change.
    append(journalFile, { event: 'NavRoute' })
    try {
      await local.page.goto(host.url + '/exploration/route', { waitUntil: 'domcontentloaded' })
      await waitText(local.page, 'tr', end)
      result.offlineRouteLastRowMs = +(performance.now() - routeBegin).toFixed(1)
    } catch (error) { result.offlineRouteError = error.message.split('\n')[0] }

    append(journalFile, bodyScan, { event: 'ApproachBody', StarSystem: homeSystem, SystemAddress: baseAddress, Body: bodyName, BodyID: 1 })
    writeStatus(journal)
    const refreshStatus = setInterval(() => writeStatus(journal), 750)
    try {
      await local.page.goto(host.url + '/exploration/biologicals', { waitUntil: 'domcontentloaded' })
      await delay(1200)
      append(journalFile, {
        event: 'ScanOrganic',
        ScanType: 'Log',
        SystemAddress: baseAddress,
        Body: 1,
        Genus: '$Codex_Ent_Bacterial_Genus_Name;',
        Genus_Localised: 'Bacterium',
        Species: '$Codex_Ent_Bacterial_01_Name;',
        Species_Localised: 'Bacterium Aurasus',
        Variant: '$Codex_Ent_Bacterial_01_A_Name;'
      })
      await waitText(local.page, 'body', 'Bacterium Aurasus')
      await local.page.locator('.bio-radar__svg').waitFor({ timeout: 10000 })
      clearInterval(refreshStatus)
      const movement = []
      result.bio = await window(host.pid, browserRoot, [local], duration, i => {
        if (i % 4 !== 0) return
        const begin = performance.now()
        const longitude = 2.001 + i * 0.0001
        writeStatus(journal, { Longitude: longitude, Heading: 45 + i % 45 })
        const target = `Lon ${longitude.toFixed(4)}°`
        movement.push(waitText(local.page, 'body', target, 3000).then(() => +(performance.now() - begin).toFixed(1)).catch(() => null))
      })
      result.bioPositionToVisibleMs = await Promise.all(movement)
    } catch (error) {
      result.bioError = error.message.split('\n')[0]
      result.bioVisible = (await local.page.locator('body').innerText()).slice(0, 700)
    } finally { clearInterval(refreshStatus) }

    if (!original) {
      try {
        const begin = performance.now()
        await local.page.goto(host.url + '/nav/galaxy', { waitUntil: 'domcontentloaded' })
        const projection = local.page.locator('[data-projection=xz]')
        await projection.waitFor({ timeout: 10000 })
        result.galaxyProjectionMs = +(performance.now() - begin).toFixed(1)
        const frames = []
        result.galaxy = await window(host.pid, browserRoot, [local], duration, async i => {
          if (i % 2 !== 0) return
          await local.page.getByRole('button', { name: i % 4 === 0 ? 'Galaxy zoom in' : 'Galaxy zoom out' }).click()
          frames.push(await local.page.evaluate(() => new Promise(resolve => {
            const start = performance.now()
            window.requestAnimationFrame(() => window.requestAnimationFrame(() => resolve(Math.round(performance.now() - start))))
          })))
        })
        result.galaxyNextFramePairMs = frames
      } catch (error) { result.galaxyError = error.message.split('\n')[0] }
    }
    if (args.focus === 'all') {
      await local.context.close()
      await host.stop()
      host = null
      await measureAstronomy(browser, label, executable, directory, journalFile, result)
    }
    return result
  } catch (error) {
    const visible = await local?.page.locator('body').innerText({ timeout: 500 }).catch(() => '')
    throw Error(`${label} repetition ${rep}: ${error.message}\nVisible: ${visible?.slice(0, 1500)}\n${host?.diagnostics() || ''}`)
  } finally {
    await browser?.close()
    await browserServer?.close()
    await host?.stop()
    fs.rmSync(directory, { recursive: true, force: true })
  }
}

async function main () {
  assert.ok(['all', 'profile', 'dual', 'astronomy'].includes(args.focus), 'unknown focus')
  const virtualLinks = JSON.parse(execFileSync('ip', ['-j', '-d', 'link', 'show'], { encoding: 'utf8' }))
  assert.ok(virtualLinks.every(link => link.ifname === 'lo' || link.linkinfo?.info_kind === 'dummy'), 'synthetic namespace must use isolated dummy interfaces')
  const interfaces = Object.values(os.networkInterfaces()).flat().filter(iface => !iface.internal && iface.family === 'IPv4')
  assert.ok(interfaces.length === 1 && interfaces[0].address === args.lan, 'Run inside the private synthetic network namespace described in the report')
  assert.equal(execFileSync('ip', ['route', 'show', 'default'], { encoding: 'utf8' }).trim(), '', 'namespace must have no IPv4 default route')
  assert.equal(execFileSync('ip', ['-6', 'route', 'show', 'default'], { encoding: 'utf8' }).trim(), '', 'namespace must have no IPv6 default route')
  const builds = ['original', 'g4f', 'g4g', 'g4g-compact', 'g4g-bio'].filter(label => args[label])
  assert.ok(builds.length)
  for (let rep = 1; rep <= Number(args.repetitions); rep++) {
    for (const label of rep % 2 ? builds : [...builds].reverse()) {
      const result = await measure(label, path.resolve(args[label]), rep, args.lan)
      fs.appendFileSync(args.out, JSON.stringify(result) + '\n')
      console.log(`${label} repetition ${rep} completed`)
    }
  }
}

main().catch(error => { console.error(error); process.exitCode = 1 })
