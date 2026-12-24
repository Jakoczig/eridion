const assert = require('node:assert/strict')
const fs = require('node:fs/promises')
const os = require('node:os')
const net = require('node:net')
const path = require('node:path')
const { browser, fixture, pairDisplay, waitFor, delay } = require('./g2d-visual.cjs')

async function freePort (address) {
  const listener = net.createServer()
  await new Promise((resolve, reject) => listener.once('error', reject).listen(0, address, resolve))
  const { port } = listener.address()
  await new Promise(resolve => listener.close(resolve))
  return port
}

async function main () {
  const output = path.resolve('temp/g4f-exploration-visual')
  await fs.mkdir(output, { recursive: true })
  process.env.ERIDION_VISUAL_G4F_EXPLORATION = '1'
  const host = await fixture('G2E', '', path.resolve('tests/testdata/g2e'))
  const mainBrowser = await browser(output)
  const lanBrowser = await browser(output)
  const report = { scope: 'Synthetic journals, real Chromium over loopback and LAN, mocked provider requests' }
  const main = mainBrowser.client
  const remote = lanBrowser.client
  const telemetry = new Map()
  for (const client of [main, remote]) {
    const traffic = { surveys: 0, surface: [] }
    telemetry.set(client, traffic)
    client.on(({ method, params }) => {
      if (method !== 'Network.webSocketFrameSent' && method !== 'Network.webSocketFrameReceived') return
      let frame
      try { frame = JSON.parse(params.response.payloadData) } catch { return }
      if (method === 'Network.webSocketFrameSent' && frame.name === 'getExplorationBiologicals') traffic.surveys++
      if (method === 'Network.webSocketFrameReceived' && frame.name === 'goBioSurfaceChanged' && frame.message?.player) traffic.surface.push(frame.message)
    })
  }
  function evaluate (client, expression) {
    return client.call('Runtime.evaluate', { expression, returnByValue: true, awaitPromise: true }).then(r => {
      if (r.exceptionDetails) throw Error(r.exceptionDetails.exception?.description || r.exceptionDetails.text)
      return r.result.value
    })
  }
  async function visit (client, origin, page) {
    await client.call('Page.navigate', { url: origin + page })
    await waitFor(() => evaluate(client, 'location.pathname===' + JSON.stringify(page) + ' && document.readyState === "complete"'))
  }
  const has = (client, text, time) => waitFor(() => evaluate(client, "(document.body?.innerText || '').toUpperCase().includes(" + JSON.stringify(text.toUpperCase()) + ')'), time)
  async function screenshot (client, name) {
    await evaluate(client, 'document.fonts.ready.then(()=>true)')
    const { data } = await client.call('Page.captureScreenshot', { format: 'png' })
    await fs.writeFile(path.join(output, name + '.png'), Buffer.from(data, 'base64'))
  }
  const send = command => host.child.stdin.write(command + '\n')
  const ownerRemote = (action, data = {}) => evaluate(main, "fetch('/owner/remote', {method:'POST',headers:{'Content-Type':'application/json','X-Eridion-Scope':'launcher'},body:JSON.stringify(" + JSON.stringify({ action, ...data }) + ")}).then(async r=>{if(!r.ok) throw Error('Remote setup '+r.status); return r.json()})")
  let lan
  try {
    for (const client of [main, remote]) {
      await client.call('Emulation.setDeviceMetricsOverride', { width: 1400, height: 900, deviceScaleFactor: 1, mobile: false })
      await client.call('Network.enable')
    }
    await visit(main, host.url, '/exploration/system')
    await has(main, 'Fixture Alpha')
    send('g4f-route')
    send('g4f-scan')
    await waitFor(() => evaluate(main, 'Array.from(document.querySelectorAll(".exploration-system__species-row")).some(row => /uncertain|plausible/i.test(row.innerText))'))
    await screenshot(main, 'unlanded-system-predictions')
    report.predictionsBeforeSurface = true
    await visit(main, host.url, '/ship/status')
    await delay(800)
    await visit(main, host.url, '/exploration/route')
    // G4I final refinement: the route summary line was removed; every stop
    // shows its own recorded body badge.
    await waitFor(() => evaluate(main, 'document.querySelectorAll(".exploration-route__table tbody tr :is(.exploration-route__body-status--complete, .exploration-route__body-status--partial)").length === 105'), 45000)
    await screenshot(main, 'enriched-105-system-route')
    report.routeSystems = 105

    const settings = await ownerRemote('status')
    assert.equal(settings.enabled, false)
    const addresses = Object.values(os.networkInterfaces()).flat().filter(x => x && x.family === 'IPv4' && !x.internal).map(x => x.address)
    const address = addresses.find(ip => settings.addresses.includes(ip))
    assert.ok(address, 'A private IPv4 interface is required for the LAN browser test')
    lan = (await ownerRemote('enable', { address, port: await freePort(address) })).url
    await pairDisplay(lanBrowser.client, lan, (await ownerRemote('pair')).code)
    await visit(remote, lan, '/exploration/system')
    await has(remote, 'Fixture Alpha')
    await waitFor(() => evaluate(remote, '!!document.querySelector(".exploration-system__species-row")'))
    assert.equal(await evaluate(remote, "fetch('/owner/remote',{method:'POST'}).then(r=>r.status)"), 403)
    report.lanWithoutPairing = true
    await screenshot(remote, 'lan-unlanded-system')

    send('g4f-surface-zero')
    const refresh = setInterval(() => send('g4f-surface-zero'), 700)
    try {
      await visit(remote, lan, '/exploration/biologicals')
      await visit(main, host.url, '/exploration/biologicals')
      await waitFor(() => evaluate(remote, `new Promise(resolve => {
        const ws = new WebSocket(location.origin.replace('http:', 'ws:') + '/?compat=g4a')
        const timer = setTimeout(() => { ws.close(); resolve(false) }, 1000)
        ws.onopen = () => ws.send(JSON.stringify({name:'getExplorationBiologicals', requestId:'g4f-surface-confirm', message:{}}))
        ws.onmessage = event => {
          const result = JSON.parse(event.data)
          if (result.requestId !== 'g4f-surface-confirm') return
          clearTimeout(timer)
          ws.close()
          resolve(result.message?.player?.lat === 0 && result.message?.player?.lon === 0 && result.message?.player?.heading === 90)
        }
      })`))
      // A stationary commander's Status is not rewritten after the sample:
      // stop the refresh so the established fix strictly precedes the Log
      // (sample positions need causal evidence, G4G final verification B2).
      clearInterval(refresh)
      await delay(100)
      send('g4f-organic-log')
      await has(remote, 'Fixture New Bacterium')
      await has(remote, 'Lat 0.0000° Lon 0.0000° Hdg 90°')
      await has(remote, 'Move 500 m to clear zone')
      await has(main, 'Move 500 m to clear zone')
    } finally { clearInterval(refresh) }
    // The sample's own reconcile reads (its progress, then its resolved
    // position) may still be queued on a slow host: wait until no survey read
    // has been sent for 600 ms before measuring the movement window.
    await delay(350)
    for (let settled = Date.now() + 10000, last = ''; Date.now() < settled;) {
      const counts = JSON.stringify([...telemetry.values()].map(view => view.surveys))
      if (counts === last) break
      last = counts
      await delay(600)
    }
    const previous = [...telemetry.values()].map(view => view.surveys)
    for (let i = 0; i < 3; i++) {
      if (i !== 0) {
        await delay(100)
        send('g4f-surface-zero')
        await Promise.all([main, remote].map(client => has(client, 'Lon 0.0000° Hdg 90°')))
      }
      await delay(100)
      send('g4f-surface-move')
      await Promise.all([main, remote].map(client => has(client, 'Lat 0.0000° Lon 0.0400° Hdg 90°')))
      await Promise.all([main, remote].map(client => has(client, '198 m beyond exclusion')))
    }
    assert.deepEqual([...telemetry.values()].map(view => view.surveys), previous, 'movement triggered a biological survey read')
    const mainSurface = telemetry.get(main).surface.at(-1)
    const remoteSurface = telemetry.get(remote).surface.at(-1)
    assert.deepEqual(mainSurface, remoteSurface, 'both displays must receive the same host calculation')
    assert.equal(mainSurface.bodyId, '31')
    assert.equal(mainSurface.systemAddress, '9007199254740993')
    assert.equal(mainSurface.organisms, undefined)
    assert.equal(mainSurface.predictions, undefined)
    await waitFor(() => evaluate(remote, '!!document.querySelector(".bio-radar__svg")'))
    await screenshot(remote, 'lan-biological-radar')
    report.pushTelemetry = { matchingDisplays: true, moves: 5, surveyReadsDuringMovement: 0 }
    report.realSurfaceRadar = { headingDegrees: 90, movementDegrees: 0.04, outsideExclusionM: 198 }
    const disconnected = await ownerRemote('disable')
    assert.equal(disconnected.enabled, false)
    await waitFor(async () => {
      try { await fetch(lan + '/'); return false } catch { return true }
    })
    report.disableClosedListener = true
    report.passed = true
  } finally {
    if (!report.passed) {
      report.failure = await evaluate(main, 'document.body?.innerText.slice(0,3500)').catch(() => null)
      report.lanFailure = await evaluate(remote, 'document.body?.innerText.slice(0,1500)').catch(() => null)
      if (report.lanFailure) console.error(report.lanFailure)
      await screenshot(main, 'correction-failure').catch(() => {})
    }
    await fs.writeFile(path.join(output, 'report.json'), JSON.stringify(report, null, 2))
    await lanBrowser.stop()
    await mainBrowser.stop()
    await host.stop()
  }
}

main().catch(err => { console.error(err); process.exitCode = 1 })
