const assert = require('node:assert/strict')
const fs = require('node:fs/promises')
const path = require('node:path')
const { browser, delay, fixture, waitFor } = require('./g2d-visual.cjs')

async function main () {
  const output = path.resolve('temp/g4f-visual')
  await fs.mkdir(output, { recursive: true })
  process.env.ERIDION_VISUAL_G4F = '1'
  const host = await fixture('G2E', '', path.resolve('tests/testdata/g2l'))
  const b = await browser(output)
  const c = b.client
  const report = { scope: 'Synthetic canonical display, fixed provider transport, no native input', errors: [], external: [] }
  const evalValue = async expression => {
    const r = await c.call('Runtime.evaluate', { expression, returnByValue: true, awaitPromise: true })
    if (r.exceptionDetails) throw Error(r.exceptionDetails.exception?.description || r.exceptionDetails.text)
    return r.result.value
  }
  const wait = expression => waitFor(() => evalValue(expression))
  const has = text => wait('document.body?.innerText.toUpperCase().includes(' + JSON.stringify(text.toUpperCase()) + ')')
  const byText = (selector, label) => 'Array.from(document.querySelectorAll(' + JSON.stringify(selector) + ')).find(n=>n.textContent.trim().startsWith(' + JSON.stringify(label) + '))'
  const button = label => byText('button', label)
  const tally = byText('details > summary[aria-disabled=false]', 'Local activity tally')
  async function press (node) {
    await wait('!!(' + node + ') && !(' + node + ').disabled')
    await evalValue('(' + node + ').click()')
  }
  async function input (label, value) {
    const sel = '(' + byText('label', label) + ')?.querySelector("input")'
    await wait('!!(' + sel + ')')
    await evalValue('(() => {const node=' + sel + ';Object.getOwnPropertyDescriptor(HTMLInputElement.prototype,"value").set.call(node,' + JSON.stringify(value) + ');node.dispatchEvent(new Event("input",{bubbles:true}))})()')
  }
  const ready = page => wait('location.pathname===' + JSON.stringify(page) + '&&(!document.querySelector("#loader")||Number(getComputedStyle(document.querySelector("#loader")).opacity)<0.05)')
  const visit = async page => { await c.call('Page.navigate', { url: host.url + page }); await ready(page) }
  async function shot (name) {
    await evalValue('document.fonts.ready.then(()=>true)')
    const r = await c.call('Page.captureScreenshot', { format: 'png', captureBeyondViewport: false })
    await fs.writeFile(path.join(output, name + '.png'), Buffer.from(r.data, 'base64'))
  }
  const rpc = (name, message = {}) => evalValue(`new Promise((resolve,reject)=>{
    const w=new WebSocket(location.origin.replace('http:','ws:')+'/?scope=launcher')
    const timer=setTimeout(()=>{w.close();reject(Error('Fixture RPC timeout'))},5000)
    w.onopen=()=>w.send(JSON.stringify({requestId:'g4f',name:${JSON.stringify(name)},message:${JSON.stringify(message)}}))
    w.onmessage=e=>{const r=JSON.parse(e.data);if(r.requestId==='g4f'){clearTimeout(timer);w.close();r.error?reject(Error(r.error)):resolve(r.message)}}
  })`)
  const metrics = () => c.call('Performance.getMetrics').then(v => Object.fromEntries(v.metrics.map(m => [m.name, m.value])))
  async function sample (label) {
    const first = await metrics()
    await delay(1100)
    const last = await metrics()
    report[label] = { heapBytes: last.JSHeapUsedSize, busyPercent: 100 * (last.TaskDuration - first.TaskDuration) / (last.Timestamp - first.Timestamp), sampleSeconds: last.Timestamp - first.Timestamp }
  }
  try {
    c.on(e => {
      if (e.method === 'Runtime.exceptionThrown') report.errors.push(e.params.exceptionDetails.exception?.description || e.params.exceptionDetails.text)
      if (e.method !== 'Fetch.requestPaused') return
      const { requestId, request } = e.params
      const local = request.url.startsWith(host.url + '/') || request.url.startsWith('data:') || request.url.startsWith('blob:')
      if (!local) report.external.push(request.url)
      c.call(local ? 'Fetch.continueRequest' : 'Fetch.failRequest', local ? { requestId } : { requestId, errorReason: 'BlockedByClient' }).catch(() => {})
    })
    await c.call('Fetch.enable', { patterns: [{ urlPattern: '*' }] })
    await c.call('Emulation.setDeviceMetricsOverride', { width: 1366, height: 860, deviceScaleFactor: 1, mobile: false })
    await visit('/nav/neutron-plotter')
    await has('Enable Spansh in the launcher')
    assert.equal(await evalValue(button('Calculate') + '.disabled'), true)
    await waitFor(async () => (await rpc('getGoAccounts')).settings?.defaultFID === 'SYNTHETIC-G2B')
    await rpc('configureGoProvider', { id: 'spansh', config: { read: true } })
    await press(button('Use current system'))
    await press(button('Use game destination'))
    assert.equal(await evalValue('Array.from(document.querySelectorAll("input")).some(node => node.value === "Fixture Beta")'), true)
    await input('Destination', 'Fixture Gamma')
    // 13 December: the planner uses the ship's current jump range, never the
    // reported maximum (this previously pressed "Use reported maximum"). The
    // fixture's live Status and loadout give a current range, so Calculate
    // is ready with the field empty; a typed range is a manual override and
    // "Use current range" returns to the current range.
    const currentRange = 'Number(document.querySelector("[data-current-range]")?.dataset.currentRange)'
    await wait(currentRange + ' >= 10 && document.body.innerText.includes("Current range ")')
    await wait('!' + button('Calculate') + '.disabled')
    await input('Jump range (LY)', '45')
    await wait('document.body.innerText.includes("Manual range")')
    await press(button('Use current range'))
    await wait(currentRange + ' >= 10 && !document.body.innerText.includes("Manual range")')
    await wait('!' + button('Calculate') + '.disabled')
    await input('Jump range (LY)', '45')
    await sample('readySample')
    // G4I final refinement: Calculate alone expresses the intent to use
    // Spansh (the consent checkbox was removed by maintainer specification).
    await press(button('Calculate'))
    const calculatedAt = Date.now()
    await wait('!!document.querySelector("[aria-label=\\"Reviewed Spansh result\\"]")')
    await shot('spansh-completed')
    await press(button('Import and follow'))
    await ready('/nav/route')
    await has('Next planned stop')
    await has('Fixture Gamma')
    assert.equal(await evalValue('document.body.innerText.includes("Game NavRoute destination")'), false)
    // 16 December: the permanent "No auto-targeting … Fuel/range safety
    // remains unknown." notice is gone, after Import and follow too.
    assert.equal(await evalValue('/No auto-targeting|native clipboard|Fuel\\/range safety/.test(document.body.innerText)'), false, 'obsolete itinerary notice')
    await shot('active-itinerary')
    await sample('importedSample')
    await visit('/nav/galaxy')
    await has('Planned itinerary')
    await wait('!!document.querySelector("[data-route-leg=planned]") && !!document.querySelector("[data-route-leg=upcoming]")')
    await shot('galaxy-route-evidence')
    // The active route: Route to next stop with Auto-target (host-owned) and
    // the itinerary table; the suspend and copy buttons were removed. 13
    // December: Auto-target needs the launcher's Spansh auto-targeting
    // setup, which this fixture (no native game input) cannot have, so it
    // is shown unavailable (this previously switched Auto copy on and off;
    // the switch itself is exercised by the g4i physical suite).
    await visit('/nav/route')
    await has('Route to next stop')
    assert.equal(await evalValue('document.body.innerText.includes("Suspend itinerary")'), false)
    assert.equal(await evalValue('(' + byText('label', 'Auto-target') + ')?.title'), 'Automatically plots the next Spansh waypoint after arrival.')
    assert.equal(await evalValue('(' + byText('label', 'Auto-target') + ')?.querySelector("input").disabled'), true, 'Auto-target without setup')
    await wait('Number(getComputedStyle(document.getElementById("loader") || document.body).opacity) < 0.05 || !document.getElementById("loader")')
    await delay(600)
    await shot('active-itinerary-controls')
    // 12 December (final round): Remove route stops following the
    // itinerary (Auto-target with it); the saved plan and the Spansh
    // calculation stay, and the plan resumes at its progress.
    const active = (await rpc('getGoFieldView')).plan
    await press(button('Remove route'))
    await waitFor(async () => !(await rpc('getGoFieldView')).plan)
    await wait('!document.body.innerText.includes("Route to next stop")')
    await shot('itinerary-removed')
    const saved = await rpc('getGoItinerary', { id: active.id })
    assert.equal(saved.active, false)
    assert.equal(saved.stops?.length || saved.waypoints?.length, active.total || saved.stops?.length || saved.waypoints?.length)
    assert.equal((await rpc('getGoSpanshPlan')).state, 'completed', 'the Spansh calculation stays')
    await visit('/nav/galaxy')
    await delay(800)
    assert.equal(await evalValue('!!document.querySelector("[data-route-leg=planned]")'), false, 'the map no longer shows the removed route')
    await rpc('setGoRouteLifecycle', { id: active.id, revision: saved.revision, action: 'activate', acknowledge: true })
    await visit('/nav/route')
    await has('Route to next stop')
    assert.equal((await rpc('getGoFieldView')).autoCopy, false, 'a resumed route starts with Auto-target off')
    report.removeRoute = true
    report.spansh = true

    // 14 December: Spansh does not know the destination ("Could not find
    // finishing system"). The known system nearest it is offered as
    // "Finish at …", never substituted; choosing it keeps the original as
    // the plan's intended destination, which is not sent to Spansh.
    // 16 December (maintainer request): the one-minute calculation spacing is
    // removed, so this no longer waits 61 s after the previous calculation;
    // one press of "Start from …" or "Finish at …" accepts the suggestion and
    // recalculates at once with the same range, planner and multiplier (no
    // second Calculate). Both endpoints unknown: Spansh names the start
    // first (Fixture Alpha, nearest known Fixture Delta), then the
    // destination; each is accepted in turn.
    // The game's arrival at Fixture Alpha gives its journal coordinates
    // (the replayed Location has none), from which the nearest known
    // system is found, as in a running game.
    host.child.stdin.write('arrival\n')
    await waitFor(async () => {
      try {
        await rpc('findGoSpanshOrigin', { origin: 'Fixture Alpha' })
        return true
      } catch (error) {
        return !/trustworthy position/.test(error.message)
      }
    })
    await visit('/nav/neutron-plotter')
    // A value typed while the page still settles can be reset by its first
    // render: each field is entered until it holds.
    const settle = async (label, value) => waitFor(async () => {
      await input(label, value)
      await delay(400)
      return evalValue('(' + byText('label', label) + ')?.querySelector("input")?.value === ' + JSON.stringify(value))
    })
    await settle('Origin', 'Fixture Alpha')
    await settle('Destination', 'Fixture Beta')
    await settle('Jump range (LY)', '45')
    await evalValue('(() => { window.g4fPlannerRequests = []; const send = WebSocket.prototype.send; WebSocket.prototype.send = function (raw) { try { const q = JSON.parse(raw); if (q?.name === "startGoSpanshPlan") window.g4fPlannerRequests.push(q.message) } catch {} return send.call(this, raw) }; return true })()')
    await press(button('Calculate'))
    await wait('document.body.innerText.includes("Spansh does not know Fixture Alpha")')
    report.recalculationAfterMs = Date.now() - calculatedAt
    const start = byText('button', 'Start from Fixture Delta')
    await wait('!!(' + start + ')')
    assert.match(await evalValue('(' + start + ').textContent'), /Start from Fixture Delta · 2\.1 LY/)
    assert.equal(await evalValue('Array.from(document.querySelectorAll("input")).some(node => node.value === "Fixture Delta")'), false, 'nothing substituted before the choice')
    await shot('spansh-unknown-origin')
    await press(start)
    await waitFor(() => evalValue('window.g4fPlannerRequests.length === 2'))
    await wait('Array.from(document.querySelectorAll("input")).some(node => node.value === "Fixture Delta")')
    const fromNearest = await evalValue('window.g4fPlannerRequests[1]')
    assert.equal(fromNearest.origin, 'Fixture Delta')
    assert.equal(fromNearest.destination, 'Fixture Beta')
    assert.equal(fromNearest.intendedDestination, undefined)
    assert.equal(fromNearest.range, 45, 'the manual range is kept')
    await wait('document.body.innerText.includes("Spansh does not know Fixture Beta")')
    const finish = byText('button', 'Finish at Fixture Gamma')
    await wait('!!(' + finish + ')')
    assert.match(await evalValue('(' + finish + ').textContent'), /Finish at Fixture Gamma · 9\.3 LY/)
    assert.equal(await evalValue('!!(' + start + ')'), false, 'the accepted start suggestion is discarded')
    assert.equal(await evalValue('Array.from(document.querySelectorAll("input")).some(node => node.value === "Fixture Gamma")'), false, 'nothing substituted before the choice')
    await shot('spansh-unknown-destination')
    await press(finish)
    await waitFor(() => evalValue('window.g4fPlannerRequests.length === 3'))
    await wait('Array.from(document.querySelectorAll("input")).some(node => node.value === "Fixture Gamma")')
    const replacement = await evalValue('window.g4fPlannerRequests[2]')
    assert.equal(replacement.origin, 'Fixture Delta')
    assert.equal(replacement.destination, 'Fixture Gamma')
    assert.equal(replacement.intendedDestination, 'Fixture Beta')
    assert.equal(replacement.range, 45, 'the manual range is kept')
    assert.equal(replacement.mode, 'neutron')
    assert.equal(replacement.superchargeMultiplier, fromNearest.superchargeMultiplier, 'the multiplier is kept')
    await waitFor(async () => { const plan = await rpc('getGoSpanshPlan'); return plan.state === 'completed' && plan.destination === 'Fixture Gamma' && plan.intendedDestination === 'Fixture Beta' })
    assert.equal(await evalValue('!!(' + finish + ')'), false, 'the accepted suggestion is discarded')
    await delay(1500)
    assert.equal(await evalValue('window.g4fPlannerRequests.length'), 3, 'one press, one calculation')
    report.unknownOrigin = true
    report.unknownDestination = true

    await visit('/missions/local-activity')
    await has('Fixture Cooperative')
    await has('UTC day')
    await shot('private-bgs')
    // 12 December (maintainer request): the collapsed "Local activity
    // tally" left Missions and Powerplay; the Local Activity page above
    // keeps the activity. These steps previously opened it on both pages.
    await visit('/missions/overview')
    await has('Active missions')
    await delay(800)
    assert.equal(await evalValue('!!(' + tally + ')'), false)
    await visit('/missions/powerplay')
    await has('Powerplay')
    await delay(800)
    assert.equal(await evalValue('!!(' + tally + ')'), false)
    await shot('contextual-powerplay')
    report.contextualActivity = true

    await visit('/controls/button-pane')
    await has('Game actions')
    assert.equal((await rpc('getG4FGameControls')).supported, false)
    assert.equal(await evalValue('!!(' + button('Toggle landing gear') + ')'), false)
    await shot('button-pane-unavailable')
    report.manualControlFallback = true
    assert.deepEqual(report.errors, [])
    assert.deepEqual(report.external, [])
    report.passed = true
  } finally {
    if (!report.passed) {
      report.failure = await evalValue('({url:location.pathname,text:document.body?.innerText.slice(0,4000)})').catch(() => null)
      if (report.failure) console.error(JSON.stringify(report.failure))
      await shot('failure').catch(() => {})
    }
    await fs.writeFile(path.join(output, 'report.json'), JSON.stringify(report, null, 2))
    await Promise.allSettled([host.stop(), b.stop()])
  }
}

if (require.main === module) main().catch(error => { console.error(error); process.exitCode = 1 })
