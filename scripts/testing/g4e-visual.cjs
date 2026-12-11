const assert = require('node:assert/strict')
const fs = require('node:fs/promises')
const path = require('node:path')
const { browser, delay, fixture, waitFor } = require('./g2d-visual.cjs')
const { verifyFlightSwitch } = require('./g4e-flight.cjs')

const root = path.resolve(__dirname, '../..')
const axes = ['xz', 'xy', 'yz']
const map = 'document.querySelector("[data-g4e-galaxy] .go-galaxy")'
const metrics = client => client.call('Performance.getMetrics').then(r => Object.fromEntries(r.metrics.map(m => [m.name, m.value])))
const close = (a, b, epsilon = 1) => Math.abs(a - b) <= epsilon

// Only the atlas query responses and their loopback PNGs are substituted.
// The canonical export, journal, route, consent, search and flight use the Go host.
function syntheticAtlas () {
  window.g4e = { coverage: false, calls: [], receivedBytes: 0 }
  const send = window.WebSocket.prototype.send
  window.WebSocket.prototype.send = function (raw) {
    let request
    try { request = JSON.parse(raw) } catch { return send.call(this, raw) }
    if (!['getGoAtlasView', 'getGoSpatialView'].includes(request?.name)) return send.call(this, raw)
    window.g4e.calls.push(request)
    if (!window.g4e.coverage) return send.call(this, raw)
    const from = request.message
    let message
    if (request.name === 'getGoSpatialView') {
      const inside = from.low.every((low, i) => low >= -350 && from.high[i] <= 350)
      const xyz = Array.from({ length: 320 }, (_, i) => [((i * 47) % 180) - 90, ((i * 13) % 80) - 40, ((i * 67) % 180) - 90])
      const points = inside ? xyz.filter(point => point.every((v, i) => v >= from.low[i] && v < from.high[i])) : []
      message = { complete: inside, pending: false, points, notice: inside ? '' : 'Synthetic coverage unavailable for this volume' }
    } else {
      const span = from.frame.x[1] - from.frame.x[0]
      const level = span < 1200 ? 7 : 0
      const extents = Object.fromEntries('xyz'.split('').map(axis => {
        const [low, high] = from.frame[axis]
        return [axis, [low, low + (high - low) * (axis === 'y' ? Math.max(1, 2 ** level / 4) : 2 ** level)]]
      }))
      const tiles = ['xz', 'xy', 'yz'].map(axes => ({
        axes, level, sourceLevel: level, x: 0, y: 0, sourceX: 0, sourceY: 0, url: '/atlas/assets/aaaaaaaaaaaaaaaaaaaaaaaa/tiles/' + axes + '/' + level + '/0-0.png'
      }))
      message = { installed: true, pending: false, missing: 0, extents, tiles }
    }
    const data = JSON.stringify({ requestId: request.requestId, name: request.name, message })
    window.g4e.receivedBytes += new TextEncoder().encode(data).length
    queueMicrotask(() => this.onmessage?.({ data }))
  }
}

async function main () {
  const output = path.join(root, 'temp/g4e-visual')
  await fs.mkdir(output, { recursive: true })
  await fs.rm(path.join(output, 'failure.png'), { force: true })
  process.env.ERIDION_VISUAL_G4E = '1'
  const host = await fixture('G2E', '', path.join(root, 'tests/testdata/g2g'))
  const b = await browser(output)
  const c = b.client
  const { tile } = JSON.parse(await fs.readFile(path.join(root, 'go/internal/atlas/testdata/publisher-fixture.json'), 'utf8'))
  const report = { scene: 'Synthetic canonical browser fixture', layouts: [], errors: [], external: [], densityImageRequests: 0, httpEncodedBytes: 0, websocketPayloadBytes: 0 }
  const evaluate = async expression => {
    const r = await c.call('Runtime.evaluate', { expression, returnByValue: true, awaitPromise: true })
    if (r.exceptionDetails) throw Error(r.exceptionDetails.exception?.description || r.exceptionDetails.text)
    return r.result.value
  }
  async function until (test, label) {
    try { return await waitFor(typeof test === 'string' ? () => evaluate(test) : test) } catch (error) {
      const at = await evaluate('location.pathname + location.search').catch(() => '?')
      throw new Error('Expected ' + label + ' (at ' + at + ')', { cause: error })
    }
  }
  const ready = route => until('location.pathname === ' + JSON.stringify(route) + ' && document.getElementById("loader") && Number(getComputedStyle(document.getElementById("loader")).opacity) < 0.05', 'ready original page ' + route)
  async function goto (route) { await c.call('Page.navigate', { url: host.url + route }); await ready(route) }
  async function screenshot (name) {
    await evaluate('document.fonts.ready.then(() => true)')
    const r = await c.call('Page.captureScreenshot', { format: 'png', captureBeyondViewport: false })
    await fs.writeFile(path.join(output, name + '.png'), Buffer.from(r.data, 'base64'))
  }
  const rpc = (name, message = {}) => evaluate(`new Promise((resolve,reject)=>{
    const ws=new WebSocket(location.origin.replace('http:','ws:')+'/?scope=launcher&compat=g4a')
    const timeout=setTimeout(()=>{ws.close();reject(Error('Launcher fixture RPC timeout'))},5000)
    ws.onopen=()=>ws.send(JSON.stringify({requestId:'g4e-fixture',name:${JSON.stringify(name)},message:${JSON.stringify(message)}}))
    ws.onmessage=event=>{const r=JSON.parse(event.data);if(r.requestId==='g4e-fixture'){clearTimeout(timeout);ws.close();r.error?reject(Error(r.error)):resolve(r.message)}}
  })`)
  const getButton = text => 'Array.from(' + map + '.querySelectorAll("button")).find(b=>b.textContent.trim()===' + JSON.stringify(text) + ')'
  const clicked = async selector => {
    const button = 'document.querySelector(' + JSON.stringify(selector) + ')'
    await until(button + ' && !(' + button + ').disabled', 'enabled ' + selector)
    await evaluate(button + '.click()')
  }
  const click = async text => {
    const button = getButton(text)
    await until('!!(' + button + ') && !(' + button + ').disabled', 'enabled ' + text)
    await evaluate('(' + button + ').click()')
  }
  const mode = next => until(map + '?.dataset.mode === ' + JSON.stringify(next), next + ' map')
  const includes = copy => until(map + '?.innerText.toLowerCase().includes(' + JSON.stringify(copy.toLowerCase()) + ')', copy)
  const viewport = (width, height, dpr = 1) => c.call('Emulation.setDeviceMetricsOverride', { width, height, deviceScaleFactor: dpr, mobile: false })
  const geometry = () => evaluate(`(()=>{
    const area = document.querySelector('.go-galaxy-area')
    const rect = n => { const r=n.getBoundingClientRect(); return {left:r.left,top:r.top,width:r.width,height:r.height,right:r.right,bottom:r.bottom} }
    const panels = Object.fromEntries(${JSON.stringify(axes)}.map(axis=>[axis,rect(document.querySelector('[data-projection='+axis+']'))]))
    const xz = document.querySelector('[data-projection=xz]')
    const marks = Array.from(document.querySelectorAll('[data-marker=current]')).map(n=>({axis:n.dataset.axes,xy:n.dataset.position.split(',').map(Number),size:rect(n.querySelector('circle'))}))
    const headings = ['header','.secondary-navigation','.go-galaxy-sidebar h2'].map(n=>document.querySelector(n)).every(n=>n&&rect(n).width>0&&rect(n).height>0)
    const controls = [...document.querySelectorAll('.go-galaxy-sidebar button')].map(rect)
    return {area:rect(area),panels,marks,controls,headings,matrix:[xz.getScreenCTM().a,xz.getScreenCTM().d],screen:[innerWidth,innerHeight]}
  })()`)
  function check (g) {
    const { xz, xy, yz } = g.panels
    assert.ok(g.headings && g.controls.every(c => c.height >= 43), JSON.stringify({ headings: g.headings, heights: g.controls.map(c => c.height) }))
    assert.ok(xz.width > 190 && xz.width >= 0.9 * Math.min(g.area.height, g.area.width) - 2)
    assert.ok(close(xz.width, xz.height) && close(xz.width, xy.width) && close(xz.height, yz.height) && close(xy.height, yz.width))
    assert.ok(Object.values(g.panels).every(r => r.left >= 0 && r.top >= 0 && r.right <= g.screen[0] + 1 && r.bottom <= g.screen[1] + 1))
    assert.ok(close(g.matrix[0], g.matrix[1], 0.005))
  }
  function sameBoxes (a, b) {
    for (const axis of axes) {
      for (const dimension of ['left', 'top', 'width', 'height']) {
        assert.ok(close(a.panels[axis][dimension], b.panels[axis][dimension]), axis + ' ' + dimension + ' changed')
      }
    }
  }
  function markers (g) {
    const m = Object.fromEntries(g.marks.map(row => [row.axis, row.xy]))
    assert.deepEqual(Object.keys(m).sort(), [...axes].sort())
    assert.ok(close(m.xz[0], m.xy[0], 0.000001) && close(m.xz[1], m.yz[1], 0.000001) && close(m.xy[1], 1 - m.yz[0], 0.000001))
    const square = g.marks.find(row => row.axis === 'xz').size
    assert.ok(close(square.width, square.height, 0.005))
    return m.xz
  }
  async function route (command, destination) {
    host.child.stdin.write(command + '\n')
    await until(async () => (await rpc('getGoNavigationContext')).navigation.galaxyRoute?.destination.name === destination, destination + ' verified route')
  }
  async function idle (label) {
    await delay(350)
    const start = await metrics(c)
    const reads = await evaluate('window.g4e.calls.length')
    const paints = () => evaluate('Array.from(document.querySelectorAll("canvas[data-paints]")).map(canvas=>Number(canvas.dataset.paints))')
    const startPaints = await paints()
    await delay(1250)
    const end = await metrics(c)
    assert.equal(await evaluate('window.g4e.calls.length'), reads)
    assert.deepEqual(await paints(), startPaints)
    report[label] = {
      heapBytes: end.JSHeapUsedSize,
      mainThreadBusyPercent: 100 * (end.TaskDuration - start.TaskDuration) / (end.Timestamp - start.Timestamp),
      recordedAtlasReads: reads,
      atlasReadsDuringSample: 0,
      paintsDuringSample: 0,
      canvas: await evaluate('Array.from(document.querySelectorAll(".go-galaxy canvas")).map(c=>({width:c.width,height:c.height,positions:Number(c.dataset.positions)||0,mode:c.dataset.mode||""}))')
    }
    assert.ok(report[label].canvas.every(canvas => canvas.width <= 2048 && canvas.height <= 2048 && canvas.positions <= 80000))
  }

  try {
    c.on(event => {
      if (event.method === 'Runtime.exceptionThrown') report.errors.push(event.params.exceptionDetails.exception?.description || event.params.exceptionDetails.text)
      if (event.method === 'Network.webSocketFrameReceived') report.websocketPayloadBytes += Buffer.byteLength(event.params.response.payloadData)
      if (event.method === 'Network.loadingFinished') report.httpEncodedBytes += event.params.encodedDataLength
      if (event.method !== 'Fetch.requestPaused') return
      const { requestId, request } = event.params
      if (request.url.startsWith(host.url + '/atlas/assets/aaaaaaaaaaaaaaaaaaaaaaaa/')) {
        report.densityImageRequests++
        c.call('Fetch.fulfillRequest', { requestId, responseCode: 200, responseHeaders: [{ name: 'Content-Type', value: 'image/png' }], body: tile }).catch(() => {})
        return
      }
      const local = request.url.startsWith(host.url + '/') || request.url.startsWith('data:')
      if (!local) report.external.push(request.url)
      c.call(local ? 'Fetch.continueRequest' : 'Fetch.failRequest', local ? { requestId } : { requestId, errorReason: 'BlockedByClient' }).catch(() => {})
    })
    await c.call('Network.enable')
    await c.call('Fetch.enable', { patterns: [{ urlPattern: '*' }] })
    await c.call('Emulation.setFocusEmulationEnabled', { enabled: true })
    await c.call('Page.addScriptToEvaluateOnNewDocument', { source: '(' + syntheticAtlas.toString() + ')()' })
    await viewport(1600, 900)
    await goto('/nav/map')
    const navigation = 'Array.from(document.querySelectorAll(".secondary-navigation button")).find(b=>b.textContent.trim()==="Galaxy Map")'
    await until('!!(' + navigation + ')', 'Galaxy Map in original Navigation')
    await evaluate('(' + navigation + ').click()')
    await ready('/nav/galaxy')
    await until('document.querySelectorAll("[data-marker=current]").length === 3', 'known current XYZ')
    await includes('local detail unavailable')
    // 12 December (maintainer request): the map has no search form; this
    // previously expected one input and one button.
    assert.equal(await evaluate(map + '.querySelectorAll("form").length'), 0)

    const coverageStart = performance.now()
    await evaluate('window.g4e.coverage = true; window.dispatchEvent(new Event("eridion-atlas-changed"))')
    await mode('local')
    const initial = await geometry()
    check(initial); markers(initial)
    await until('!!document.querySelector(".go-galaxy-xz canvas[data-paints]")', 'first Local paint')
    report.syntheticCoverageToLocalPaintMs = performance.now() - coverageStart
    assert.ok(await evaluate('!!document.querySelector("[data-route-leg=upcoming]")'))
    await screenshot('local-16x9')
    await idle('localIdle')

    // 12 December (maintainer request): the map has no search of its own;
    // Navigation Search, as on the other Navigation pages, is visible and
    // usable beside it. This step previously searched inside the map.
    assert.equal(await evaluate('!!document.querySelector(\'[aria-label="Galaxy system search"]\')'), false)
    await until('(() => { const b = document.getElementById("secondary-navigation__search-toggle"); if (!b || b.disabled) return false; const r = b.getBoundingClientRect(); const top = document.elementFromPoint(r.x + r.width / 2, r.y + r.height / 2); return r.width > 0 && (top === b || b.contains(top)) })()', 'Navigation Search visible on top')

    await click('Galaxy')
    await mode('galaxy')
    await until('!!document.querySelector(' + JSON.stringify('[data-source-level="7"]') + ')', 'Fine density')
    sameBoxes(initial, await geometry())
    await screenshot('galaxy-fine-16x9')
    await idle('galaxyIdle')
    await click('Local')
    await mode('local')
    for (const axis of 'XYZ') {
      const count = await evaluate('window.g4e.calls.length')
      await clicked('[aria-label="Increase ' + axis + ' extent"]')
      await until('window.g4e.calls.length > ' + count + ' && ' + map + '?.dataset.mode === "local"', axis + ' slice ready')
      const after = await geometry()
      sameBoxes(initial, after)
      assert.deepEqual(markers(after), markers(initial))
    }
    await clicked('[aria-label="Galaxy zoom in"]')
    await mode('local')
    sameBoxes(initial, await geometry())
    await screenshot('local-near-zoom-16x9')

    await route('g4e-long-route', 'Fixture Far')
    await mode('local')
    sameBoxes(initial, await geometry())
    await click('Fit Route')
    await mode('galaxy')
    await until('!!document.querySelector(' + JSON.stringify('[data-source-level="0"]') + ')', 'wide density')
    assert.ok(await evaluate('document.querySelector("[data-marker=destination]")?.getAttribute("aria-label").includes("Fixture Far")'))
    sameBoxes(initial, await geometry())
    await screenshot('galaxy-long-route-16x9')

    await route('g4e-short-route', 'Fixture Gamma')
    await mode('local')
    host.child.stdin.write('g4e-beta\n')
    await until('document.querySelector("[data-marker=current]")?.getAttribute("aria-label").includes("Fixture Beta")', 'journal arrival at Beta')
    await until('!!document.querySelector("[data-route-leg=completed] polyline[stroke-dasharray]") && !!document.querySelector("[data-route-leg=upcoming]")', 'completed and upcoming route styles')
    sameBoxes(initial, await geometry())
    await screenshot('local-arrival-16x9')

    for (const [name, w, h, dpr] of [['portrait', 820, 1180, 2], ['compact', 680, 580, 1]]) {
      await viewport(w, h, dpr)
      await until(async () => { const g = await geometry(); return g.screen[0] === w && g.panels.xz.width <= Math.min(g.area.height, g.area.width) }, name + ' resized')
      const baseline = await geometry()
      check(baseline)
      await c.call('Emulation.setTouchEmulationEnabled', { enabled: true, maxTouchPoints: 1 })
      const rect = await evaluate('(() => {const r=(' + getButton('Galaxy') + ').getBoundingClientRect();return {x:r.left+r.width/2,y:r.top+r.height/2}})()')
      await c.call('Input.dispatchTouchEvent', { type: 'touchStart', touchPoints: [rect] })
      await c.call('Input.dispatchTouchEvent', { type: 'touchEnd', touchPoints: [] })
      await mode('galaxy')
      sameBoxes(baseline, await geometry())
      await screenshot('galaxy-' + name)
      await click('Local')
      await mode('local')
      sameBoxes(baseline, await geometry())
      await screenshot('local-' + name)
      report.layouts.push({ name, ...baseline })
    }
    report.layouts.unshift({ name: '16x9', ...initial })

    await viewport(1600, 900)
    await c.call('Emulation.setTouchEmulationEnabled', { enabled: false })
    host.child.stdin.write('clear-route\n')
    await until(async () => !(await rpc('getGoNavigationContext')).navigation.galaxyRoute, 'cleared route')
    host.child.stdin.write('empty-system\n')
    await includes('No coordinates reported')
    assert.equal(await evaluate('document.querySelectorAll("[data-marker=current], [data-route-leg]").length'), 0)
    await screenshot('unknown-position')
    report.syntheticAtlasResponseBytes = await evaluate('window.g4e.receivedBytes')
    await verifyFlightSwitch({ host, c, evaluate, ready, screenshot, rpc, report })
    assert.deepEqual(report.errors, [])
    assert.deepEqual(report.external, [])
    assert.ok(report.densityImageRequests > 0)
    report.passed = true
  } finally {
    if (!report.passed) {
      report.failure = await evaluate('({route:location.pathname,text:document.body?.innerText,g4e:window.g4e})').catch(() => null)
      await screenshot('failure').catch(() => {})
    }
    await fs.writeFile(path.join(output, 'report.json'), JSON.stringify(report, null, 2))
    await Promise.allSettled([host.stop(), b.stop()])
  }
  console.log(JSON.stringify(report))
}

if (require.main === module) main().catch(error => { console.error(error); process.exitCode = 1 })
