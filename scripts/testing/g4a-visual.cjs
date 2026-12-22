const fs = require('node:fs/promises')
const path = require('node:path')
const { browser, fixture, waitFor } = require('./g2d-visual.cjs')

async function main () {
  const output = path.resolve('temp/g4a-visual')
  await fs.mkdir(output, { recursive: true })
  process.env.ERIDION_VISUAL_G4A = '1'
  const host = await fixture('G2E', '', path.resolve('tests/testdata/g2e'))
  const b = await browser(output)
  const c = b.client
  const report = { errors: [], attemptedExternal: [] }
  const evalValue = async expression => (await c.call('Runtime.evaluate', { expression, returnByValue: true })).result.value
  async function screenshot (name) {
    const capture = await c.call('Page.captureScreenshot', { format: 'png', captureBeyondViewport: false })
    await fs.writeFile(path.join(output, name + '.png'), Buffer.from(capture.data, 'base64'))
  }
  try {
    c.on(ev => {
      if (ev.method === 'Runtime.exceptionThrown') report.errors.push(ev.params.exceptionDetails.exception?.description || ev.params.exceptionDetails.text)
      if (ev.method === 'Runtime.consoleAPICalled' && ev.params.type === 'error') {
        report.errors.push(ev.params.args.map(arg => arg.description || arg.value).join(' '))
      }
      if (ev.method !== 'Fetch.requestPaused') return
      const { requestId, request } = ev.params
      const local = request.url.startsWith(host.url + '/') || request.url.startsWith('data:')
      if (!local) report.attemptedExternal.push(new URL(request.url).hostname)
      c.call(local ? 'Fetch.continueRequest' : 'Fetch.failRequest', local ? { requestId } : { requestId, errorReason: 'BlockedByClient' }).catch(() => {})
    })
    await c.call('Fetch.enable', { patterns: [{ urlPattern: '*' }] })
    await c.call('Emulation.setFocusEmulationEnabled', { enabled: true })
    await c.call('Emulation.setDeviceMetricsOverride', { width: 1366, height: 768, deviceScaleFactor: 1, mobile: false })
    // Changed on 16 December by maintainer requirement: terminal preferences
    // are stored per display (lib/g4j-display-prefs.js), so the socket options
    // are read and written under this display's key instead of the formerly
    // shared 'daedalus-socket-options'.
    await c.call('Page.addScriptToEvaluateOnNewDocument', {
      source: 'if (window === window.top && location.origin === ' + JSON.stringify(host.url) + ") localStorage.setItem(('eridion:display:' + (sessionStorage.getItem('eridion:display-slot') || '1') + ':daedalus-socket-options'), JSON.stringify({ explorationAutoSwitch: true }))"
    })
    await c.call('Page.navigate', { url: host.url + '/ship/modules' })
    await waitFor(() => evalValue('!!document.querySelector("[data-module-slot=FrameShiftDrive]")'))
    await evalValue('document.querySelector("[data-module-slot=FrameShiftDrive]").blur(); document.querySelector("[data-module-slot=FrameShiftDrive]").focus()')
    await waitFor(() => evalValue('document.querySelector(".ship-panel__module-inspector")?.textContent.toUpperCase().includes("FSDOPTIMALMASS")'))
    await screenshot('ship-modules')
    report.originalModuleInspector = true
    await c.call('Page.navigate', { url: host.url + '/exploration/system' })
    await waitFor(() => evalValue('document.body.innerText.toUpperCase().includes("FIXTURE ALPHA") && document.body.innerText.toUpperCase().includes("ICY")'))
    await screenshot('exploration-system')
    report.originalSystemSurvey = true
    await c.call('Page.navigate', { url: host.url + '/exploration/biologicals' })
    await waitFor(() => evalValue('document.body.innerText.toUpperCase().includes("BIOLOGICAL SCANNER")'))
    await screenshot('exploration-biologicals')
    await waitFor(() => evalValue('Date.now() - (JSON.parse(sessionStorage.getItem("daedalus-autoswitch-state"))?.cooldown ?? 0) >= 5000'))
    host.child.stdin.write('charge\n')
    await waitFor(() => evalValue('location.pathname === "/exploration/route"'))
    report.originalChargeSwitch = true
    await waitFor(() => evalValue('document.querySelector(".exploration-route__table")?.textContent.toUpperCase().includes("FIXTURE BETA")'))
    await screenshot('exploration-route')
    report.originalChargeDestinationReady = true
    report.chargeDestination = await evalValue('document.body.innerText')
    // G4I final refinement (maintainer specification): a cancelled charge
    // returns to the page shown before it; arrival stays on Route and the
    // arrival star's first Scan opens System.
    host.child.stdin.write('cancel-charge\n')
    await waitFor(() => evalValue('location.pathname === "/exploration/biologicals"'))
    report.originalChargeCancellation = true
    host.child.stdin.write('charge\n')
    await waitFor(() => evalValue('location.pathname === "/exploration/route"'))
    host.child.stdin.write('arrival\n')
    await new Promise(resolve => setTimeout(resolve, 1500))
    if (await evalValue('location.pathname') !== '/exploration/route') throw new Error('Arrival left the Route page before the first Scan')
    host.child.stdin.write('arrival-scan\n')
    await waitFor(() => evalValue('location.pathname === "/exploration/system" && document.body.innerText.toUpperCase().includes("FIXTURE ALPHA")'))
    report.originalArrivalSwitch = true
    host.child.stdin.write('empty-system\n')
    await waitFor(() => evalValue('document.body.innerText.toUpperCase().includes("FIXTURE EMPTY")'))
    host.child.stdin.write('arrival\n')
    await waitFor(() => evalValue('document.body.innerText.toUpperCase().includes("FIXTURE ALPHA")'))
    report.originalLiveSurvey = true
    host.child.stdin.write('approach-body\n')
    await waitFor(() => evalValue('location.pathname === "/exploration/biologicals"'))
    report.originalApproachSwitch = true
    const surface = setInterval(() => host.child.stdin.write('bio-surface\n'), 400)
    try {
      await waitFor(() => evalValue('document.body.innerText.toUpperCase().includes("FIXTURE TUSSOCK")'))
      await screenshot('exploration-biologicals-progress')
      report.originalBioObservations = true
    } finally {
      clearInterval(surface)
    }
    host.child.stdin.write('leave-body\n')
    await waitFor(() => evalValue('location.pathname === "/exploration/system"'))
    report.originalLeaveSwitch = true
    await c.call('Page.navigate', { url: host.url + '/eng/raw-materials' })
    await waitFor(() => evalValue('Array.from(document.querySelectorAll("tr")).some(row => row.querySelector("h4")?.textContent.trim().toUpperCase() === "IRON" && row.querySelector("progress")?.value === 20)'))
    await screenshot('engineering-materials')
    report.originalEngineeringInventory = true
    host.child.stdin.write('collect-iron\n')
    await waitFor(() => evalValue('Array.from(document.querySelectorAll("tr")).some(row => row.querySelector("h4")?.textContent.trim().toUpperCase() === "IRON" && row.querySelector("progress")?.value === 22)'))
    report.originalEngineeringLiveInventory = true
    await c.call('Page.navigate', { url: host.url + '/eng/blueprints' })
    const blueprint = 'Array.from(document.querySelectorAll("tr[tabindex]")).find(row => row.innerText.toUpperCase().includes("LONG RANGE"))'
    await waitFor(() => evalValue('!!(' + blueprint + ')'))
    const point = await evalValue('(() => { const row = (' + blueprint + '); row.scrollIntoView({ block: "center" }); const bounds = row.getBoundingClientRect(); return { x: bounds.left + bounds.width / 2, y: bounds.top + bounds.height / 2 } })()')
    await c.call('Input.dispatchMouseEvent', { type: 'mousePressed', button: 'left', clickCount: 1, ...point })
    await c.call('Input.dispatchMouseEvent', { type: 'mouseReleased', button: 'left', clickCount: 1, ...point })
    await waitFor(() => evalValue('new URLSearchParams(location.search).has("symbol")'))
    await screenshot('engineering-blueprint')
    report.originalBlueprintSelection = true
    await c.call('Page.navigate', { url: host.url + '/eng/wishlist' })
    const button = name => 'Array.from(document.querySelectorAll("button")).find(button => button.textContent.trim().toLowerCase() === ' + JSON.stringify(name) + ' && !button.disabled)'
    await waitFor(() => evalValue('!!(' + button('+ add blueprint') + ') && !document.body.innerText.includes("NO ACTIVE SHIP")'))
    await evalValue('(' + button('+ add blueprint') + ').click()')
    await waitFor(() => evalValue('!!document.querySelector("input[placeholder^=Search]")'))
    await evalValue('(() => { const input = document.querySelector("input[placeholder^=Search]"); Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, "value").set.call(input, "long range"); input.dispatchEvent(new Event("input", { bubbles: true })) })()')
    const candidate = 'Array.from(document.querySelectorAll("tr[tabindex]")).find(node => node.querySelector("h4")?.textContent.trim().toUpperCase() === "LONG RANGE FSD")'
    await waitFor(() => evalValue('!!(' + candidate + ')'))
    await evalValue('(' + candidate + ').click()')
    await waitFor(() => evalValue('!!(' + button('add to wishlist') + ')'))
    await evalValue('(' + button('add to wishlist') + ').click()')
    await waitFor(() => evalValue('!(' + button('add to wishlist') + ') && document.body.innerText.toUpperCase().includes("LONG RANGE")'))
    await waitFor(async () => {
      const result = await c.call('Runtime.evaluate', {
        expression: `new Promise(resolve => {
          const url = new URL('/?compat=g4a', location.href)
          url.protocol = 'ws:'
          const conn = new WebSocket(url)
          conn.onopen = () => conn.send(JSON.stringify({ requestId: 'wishlist-smoke', name: 'getEngineeringWishlist' }))
          conn.onmessage = event => {
            const frame = JSON.parse(event.data)
            if (frame.requestId === 'wishlist-smoke') {
              conn.close()
              resolve(Object.entries(frame.message?.data ?? {}).some(([key, value]) => key.startsWith('daedalus_engineering_wishlist_') && value.length > 0))
            }
          }
          conn.onerror = () => resolve(false)
          setTimeout(() => { conn.close(); resolve(false) }, 1000)
        })`,
        awaitPromise: true,
        returnByValue: true
      })
      return result.result.value
    })
    await c.call('Page.reload')
    await waitFor(() => evalValue('document.body.innerText.toUpperCase().includes("LONG RANGE")'))
    await screenshot('engineering-wishlist')
    report.originalWishlistEditing = true
    await c.call('Page.navigate', { url: host.url + '/eng/material-planner' })
    await waitFor(() => evalValue('document.body.innerText.toUpperCase().includes("MATERIAL COLLECTION PLANNER") && document.body.innerText.toUpperCase().includes("ATYPICAL DISRUPTED WAKE ECHOES") && document.body.innerText.toUpperCase().includes("FELICITY FARSEER")'))
    await screenshot('engineering-material-planner')
    report.originalMaterialPlanner = true
    await c.call('Page.navigate', { url: host.url + '/nav/map' })
    const body = 'g[tabindex][data-system-object-name="Fixture Alpha 1"]'
    await waitFor(() => evalValue('!!document.querySelector(' + JSON.stringify(body) + ')'))
    await evalValue('(() => {const body = document.querySelector(' + JSON.stringify(body) + '); body.focus(); body.dispatchEvent(new FocusEvent("focusin", { bubbles: true }))})()')
    await waitFor(() => evalValue('document.querySelector(".navigation-panel__inspector-heading")?.textContent.toUpperCase().includes("FIXTURE ALPHA 1")'))
    await screenshot('navigation-orbit-selected')
    report.originalOrbitSelection = true
    await c.call('Page.navigate', { url: host.url + '/mining/log' })
    await waitFor(() => evalValue('document.body.innerText.toUpperCase().includes("NO ASTEROIDS PROSPECTED")'))
    host.child.stdin.write('prospect-platinum\n')
    await waitFor(() => evalValue('document.body.innerText.toUpperCase().includes("ASTEROID LOG") && document.body.innerText.toUpperCase().includes("PLATINUM")'))
    await evalValue('(' + button('good only') + ').click()')
    await waitFor(() => evalValue('Array.from(document.querySelectorAll("tr.table__row--highlighted")).some(row => row.textContent.toUpperCase().includes("PLATINUM"))'))
    await screenshot('mining-log')
    report.originalMiningLogFilter = true
    await c.call('Page.navigate', { url: host.url + '/mining/rings' })
    await waitFor(() => evalValue('document.body.innerText.toUpperCase().includes("FIXTURE ALPHA 1 RING")'))
    const ringStart = performance.now()
    host.child.stdin.write('survey-ring\n')
    await waitFor(() => evalValue('document.body.innerText.toUpperCase().includes("PLATINUM ×2")'))
    report.ringEventToVisibleMs = Math.round(performance.now() - ringStart)
    await screenshot('mining-hotspots')
    report.originalMiningHotspots = true
    const inventoryStart = performance.now()
    await c.call('Page.navigate', { url: host.url + '/exploration/inventory' })
    await waitFor(() => evalValue('!!document.querySelector(".exploration-inventory__system-header")'))
    report.inventoryNavigationToVisibleMs = Math.round(performance.now() - inventoryStart)
    await evalValue('document.querySelector(".exploration-inventory__system-header").click()')
    await waitFor(() => evalValue('!!document.querySelector(".exploration-inventory__body-row")'))
    const saleStart = performance.now()
    host.child.stdin.write('sell-exploration\n')
    await waitFor(() => evalValue('!!document.querySelector(".exploration-inventory__body-row .exploration-inventory__sold-badge")'))
    report.saleEventToVisibleMs = Math.round(performance.now() - saleStart)
    await screenshot('exploration-inventory-sale')
    report.originalExplorationSale = true
    await c.call('Page.navigate', { url: host.url + '/media/galnet' })
    await waitFor(() => evalValue('document.querySelector(".galnet-panel__article")?.textContent.includes("Fixture Galnet Bulletin")'))
    await evalValue('document.querySelector(".galnet-panel__article").click()')
    await waitFor(() => evalValue('document.querySelector(".galnet-panel__reader-body")?.textContent.includes("Synthetic Galnet article")'))
    await screenshot('media-galnet')
    report.originalGalnetReader = true
    if (await evalValue('!!document.querySelector(\'a[href="/media/video"]\')')) throw Error('Removed Video navigation entry still exists')
    const video = await fetch(host.url + '/media/video')
    if (video.ok) throw Error('Removed Video route is still served')
    report.videoRouteRemoved = true
    await c.call('Page.navigate', { url: host.url + '/controls/log' })
    await waitFor(() => evalValue('location.pathname === "/controls/log" && document.querySelector("tr[tabindex]")?.textContent.includes("Sell Exploration Data")'))
    await screenshot('controls-log')
    report.scopedControlsLog = true
    report.pages = []
    for (const route of ['/ship/status', '/nav/map', '/eng/wishlist', '/ship/fleet', '/controls/keybinds']) {
      await c.call('Page.navigate', { url: host.url + route })
      await waitFor(() => evalValue('location.pathname === ' + JSON.stringify(route) + ' && document.readyState === "complete" && document.body.innerText.length > 40'))
      if (route === '/ship/status') {
        // 13 December (third round): the current jump range replaces the
        // theoretical "Max jump dist"; unknown evidence shows "-" with a reason.
        await waitFor(() => evalValue('!!document.querySelector("[data-current-jump-range]")'))
        report.shipJumpRange = await evalValue('(() => { const v = document.querySelector("[data-current-jump-range]"); return { label: v.previousElementSibling?.textContent.trim(), value: v.textContent.trim(), title: v.title, old: /max jump dist/i.test(document.body.innerText) } })()')
        if (!/^jump range$/i.test(report.shipJumpRange.label) || report.shipJumpRange.old) throw Error('Ship Status jump range label: ' + JSON.stringify(report.shipJumpRange))
        if (!/^(\d+\.\d{2}|-) Ly$/i.test(report.shipJumpRange.value) || !report.shipJumpRange.title) throw Error('Ship Status jump range value: ' + JSON.stringify(report.shipJumpRange))
      }
      await screenshot(route.slice(1).replace('/', '-'))
      report.pages.push({ route, evidence: 'Rendered shell', text: await evalValue('document.body.innerText.slice(0, 650)') })
    }
  } finally {
    report.lastPage = await evalValue('({ path: location.pathname, focus: document.activeElement?.outerHTML.slice(0,160), inspector: document.querySelector(".ship-panel__module-inspector")?.textContent, text: document.body?.innerText.slice(0, 700) })').catch(() => null)
    await host.stop()
    await b.stop()
    await fs.writeFile(path.join(output, 'report.json'), JSON.stringify(report, null, 2))
  }
}
main().catch(err => { console.error(err); process.exitCode = 1 })
