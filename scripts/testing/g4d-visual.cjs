const assert = require('node:assert/strict')
const fs = require('node:fs/promises')
const path = require('node:path')
const { browser, fixture, waitFor } = require('./g2d-visual.cjs')
const { pages } = require('../build/g4d-stage.cjs')

async function main () {
  const output = path.resolve('temp/g4d-visual')
  await fs.mkdir(output, { recursive: true })
  const bindings = path.join(output, 'Fixture Controls.binds')
  const itinerary = path.join(output, 'Fixture Neutron.csv')
  await fs.writeFile(bindings, '<Root PresetName="Fixture Controls"><LandingGearToggle><Primary Device="Keyboard" Key="Key_L" /></LandingGearToggle><ToggleCargoScoop><Primary Device="Keyboard" Key="Key_C" /></ToggleCargoScoop></Root>')
  await fs.writeFile(itinerary, 'System Name,Neutron,Refuel\nFixture Alpha,No,No\nFixture Beta,Yes,No\n')
  process.env.ERIDION_VISUAL_G4D = '1'
  const host = await fixture('G2E', '', path.resolve('tests/testdata/g2l'), false, { frontier: true })
  const b = await browser(output)
  const c = b.client
  const report = { pages: {}, errors: [], external: [] }
  let route
  async function evaluate (expression) {
    const result = await c.call('Runtime.evaluate', { expression, returnByValue: true, awaitPromise: true })
    if (result.exceptionDetails) throw Error(result.exceptionDetails.exception?.description || result.exceptionDetails.text)
    return result.result.value
  }
  const panel = 'document.querySelector("[data-g4d-route]")'
  const contains = async phrase => {
    try {
      await waitFor(() => evaluate(panel + '?.innerText.toUpperCase().includes(' + JSON.stringify(phrase.toUpperCase()) + ')'))
    } catch (error) {
      throw new Error('Expected ' + JSON.stringify(phrase) + ' on ' + route, { cause: error })
    }
  }
  const ready = () => waitFor(() => evaluate('document.getElementById("loader") && Number(getComputedStyle(document.getElementById("loader")).opacity) < 0.05'))
  const descendant = selector => panel + '?.querySelector(' + JSON.stringify(selector) + ')'
  async function enter (next, phrase) {
    route = next
    await c.call('Page.navigate', { url: host.url + '/' + route })
    await waitFor(() => evaluate(panel + '?.dataset.g4dRoute === ' + JSON.stringify('/' + route)))
    await ready()
    if (phrase) await contains(phrase)
  }
  async function shot (name) {
    if (name !== 'failure') await ready()
    await evaluate('document.fonts.ready.then(() => true)')
    const capture = await c.call('Page.captureScreenshot', { format: 'png', captureBeyondViewport: false })
    await fs.writeFile(path.join(output, name + '.png'), Buffer.from(capture.data, 'base64'))
  }
  async function record (evidence) {
    await shot(route.replace('/', '-'))
    report.pages[route] = evidence
  }
  function byText (selector, label) {
    return 'Array.from(' + panel + '.querySelectorAll(' + JSON.stringify(selector) + ')).find(node => node.textContent.trim().toLowerCase().startsWith(' + JSON.stringify(label.toLowerCase()) + '))'
  }
  async function click (selector, label) {
    const lookup = byText(selector, label)
    const point = await waitFor(() => evaluate('(() => { const node = ' + lookup + '; if (!node || node.disabled) return null; node.scrollIntoView({ block: "center" }); const box = node.getBoundingClientRect(); return { x: box.left + box.width / 2, y: box.top + box.height / 2 } })()'))
    await c.call('Input.dispatchMouseEvent', { type: 'mousePressed', button: 'left', clickCount: 1, ...point })
    await c.call('Input.dispatchMouseEvent', { type: 'mouseReleased', button: 'left', clickCount: 1, ...point })
  }
  async function select (label, value) {
    const node = '(' + byText('label', label) + ')?.querySelector("select")'
    await waitFor(() => evaluate(node + '?.querySelector(' + JSON.stringify('option[value="' + value + '"]') + ') != null'))
    await evaluate('(() => { const select = ' + node + '; select.value = ' + JSON.stringify(value) + '; select.dispatchEvent(new Event("change", { bubbles: true })) })()')
  }
  async function input (selector, value) {
    await fillInput(descendant(selector), value)
  }
  async function fillInput (node, value) {
    await waitFor(() => evaluate('!!(' + node + ')'))
    await evaluate('(() => { const input = ' + node + '; Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, "value").set.call(input, ' + JSON.stringify(value) + '); input.dispatchEvent(new Event("input", { bubbles: true })) })()')
  }
  async function attach (file) {
    const { root } = await c.call('DOM.getDocument')
    const { nodeId } = await c.call('DOM.querySelector', { nodeId: root.nodeId, selector: '[data-g4d-route] input[type=file]' })
    assert.ok(nodeId)
    await c.call('DOM.setFileInputFiles', { nodeId, files: [file] })
  }
  const rpc = (name, message = {}) => evaluate(`new Promise((resolve, reject) => {
    const ws = new WebSocket(location.origin.replace('http:', 'ws:') + '/?scope=launcher')
    const timer = setTimeout(() => { ws.close(); reject(Error('Fixture RPC timeout')) }, 5000)
    ws.onopen = () => ws.send(JSON.stringify({ requestId: 'g4d', name: ${JSON.stringify(name)}, message: ${JSON.stringify(message)} }))
    ws.onmessage = event => { const r = JSON.parse(event.data); if (r.requestId === 'g4d') { clearTimeout(timer); ws.close(); r.error ? reject(Error(r.error)) : resolve(r.message) } }
  })`)
  async function market (command) {
    const before = (await rpc('getJournalSummary')).eventsRead
    host.child.stdin.write(command + '\n')
    await waitFor(async () => (await rpc('getJournalSummary')).eventsRead >= before + 3)
    host.child.stdin.write('g4d-market-file\n')
  }
  const viewport = (width, height) => c.call('Emulation.setDeviceMetricsOverride', { width, height, deviceScaleFactor: 1, mobile: false })
  try {
    c.on(event => {
      if (event.method === 'Runtime.exceptionThrown') report.errors.push(event.params.exceptionDetails.exception?.description || event.params.exceptionDetails.text)
      if (event.method !== 'Fetch.requestPaused') return
      const { requestId, request } = event.params
      const local = request.url.startsWith(host.url + '/') || request.url.startsWith('data:')
      if (!local) report.external.push(request.url)
      c.call(local ? 'Fetch.continueRequest' : 'Fetch.failRequest', local ? { requestId } : { requestId, errorReason: 'BlockedByClient' }).catch(() => {})
    })
    await c.call('Fetch.enable', { patterns: [{ urlPattern: '*' }] })
    await c.call('Emulation.setFocusEmulationEnabled', { enabled: true })
    await viewport(1366, 860)

    await enter('cmdr/overview', 'PRIVATE_SYNTHETIC')
    // 12 December redesign: the section is now "Superpower standing".
    await contains('Superpower standing')
    await contains('Pilot ranks')
    await contains('Federation')
    await contains('30%')
    await contains('45%')
    await record('Resolved commander, pilot ranks and reputation view.')

    await enter('cmdr/session', '20 CR')
    await contains('250,060 CR')
    await record('Exact in-session purchase expenditure and gross sale receipts.')

    // 12 December (maintainer request): only running goals; the fixture
    // goal ended in January 2026. Refresh appears once Frontier reads are
    // allowed; its provenance line is gone. This previously expected the
    // goal, a disabled refresh button and the text "Frontier snapshot".
    // 19 December (maintainer request: tell unavailable data from a
    // confirmed absence): before any Frontier read the page says the global
    // goals are not checked; this previously expected "No active community
    // goals" here, which only a fresh check confirms (asserted after Refresh).
    await enter('cmdr/community-goals', 'Global goals not checked yet')
    const refresh = byText('button', 'Refresh')
    assert.equal(await evaluate('!!(' + refresh + ')'), false)
    await waitFor(async () => (await rpc('getGoAccounts')).settings?.defaultFID === 'SYNTHETIC-G2B')
    await rpc('configureGoProvider', { id: 'frontier', config: { read: true } })
    await rpc('readGoProvider', { id: 'frontier', kind: 'profile' })
    const membership = JSON.stringify((await rpc('getGoOperations', { kind: 'goals' })).goalMembership)
    host.child.stdin.write('frontier-tick\n')
    await click('button', 'Refresh')
    await contains('No active community goals')
    assert.equal(JSON.stringify((await rpc('getGoOperations', { kind: 'goals' })).goalMembership), membership)
    await record('Consent gates refresh. Mock Frontier data leaves journal membership intact.')

    await enter('cmdr/wing', 'PRIVATE_FIXTURE_WING')
    await select('Activity', 'crew')
    await contains('PRIVATE_FIXTURE_CREW')
    await record('Wing and crew selector displays witnessed names.')

    await enter('controls/button-pane', 'Find a control')
    await attach(bindings)
    await contains('Fixture Controls')
    await contains('Landing Gear Toggle')
    await input('input:not([type=file])', 'landing')
    await contains('Landing Gear Toggle')
    await waitFor(() => evaluate('!' + panel + '.innerText.includes("Toggle Cargo Scoop")'))
    await record('User-selected bindings parse and filter without a gameplay executor.')

    await enter('exploration/log', 'Fixture Alpha')
    await select('Log view', 'survey')
    await contains('Fixture Alpha 1')
    await record('Commander-scoped visit and survey modes show distinct evidence.')

    await enter('missions/overview', 'Active missions')
    await select('Mission list', 'recent')
    await contains('Completed')
    await record('Mission mode switches to actual completed journal outcomes.')

    await enter('missions/local-activity', 'Fixture Cooperative')
    await input('input:not([type=checkbox])', 'unknown faction')
    await click('button', 'Filter')
    await contains('No activity')
    await input('input:not([type=checkbox])', 'Fixture Cooperative')
    await click('button', 'Filter')
    await contains('Fixture Cooperative')
    await record('Private BGS faction filter changes observed results.')

    // G4I final refinement (maintainer specification): the Spansh page has
    // no CSV import or manual progress any more; saved plans show Planner,
    // From and To with Import and Delete. Two plans are imported through the
    // host, then the inactive one is imported (activated) and the other
    // deleted through the page.
    const csv = require('node:fs').readFileSync(itinerary).toString('base64')
    await rpc('importGoItinerary', { name: 'Fixture plan one', csvBase64: csv })
    await rpc('importGoItinerary', { name: 'Fixture plan two', csvBase64: csv })
    await enter('nav/neutron-plotter', 'Saved plans')
    const plans = () => rpc('getGoFieldView').then(view => view.plans || [])
    const inactive = (await plans()).find(plan => !plan.active)
    const press = label => evaluate('Array.from(document.querySelectorAll("button")).find(b => b.textContent.trim() === ' + JSON.stringify(label) + ' && !b.disabled)?.click()')
    // Until the page has read the list again, its old rows still offer Delete
    // for the plan that is now active, which the host refuses (30 December).
    // Wait for the other plan's button.
    await evaluate('window.__importedDelete = Array.from(document.querySelectorAll("button")).find(b => b.textContent.trim() === "Delete" && !b.disabled); true')
    await press('Import')
    await waitFor(async () => (await plans()).find(plan => plan.id === inactive.id)?.active === true)
    await waitFor(() => evaluate('window.__importedDelete.disabled && Array.from(document.querySelectorAll("button")).some(b => b.textContent.trim() === "Delete" && !b.disabled)'))
    await press('Delete')
    await waitFor(async () => (await plans()).length === 1)
    await record('Saved plans import and delete from the planner page.')

    await enter('ship/carrier', 'Fixture Owned Carrier')
    await contains('250 t')
    await contains('Carrier activity')
    await record('Owned carrier facts and history are drawn from the journal.')

    await enter('ship/fleet', 'Fixture Explorer')
    await click('button', 'Stored modules')
    await waitFor(() => evaluate(descendant('[aria-label="Stored modules"]') + '?.textContent.includes("Fixture Beta")'))
    await record('Resolved ownership shows exact ship data and selectable stored modules.')

    await enter('ship/stats', 'Jump, mass and capacity')
    await select('Inspect module', 'FrameShiftDrive')
    await waitFor(() => evaluate(descendant('.ship-panel__module-inspector') + '?.textContent.toLowerCase().includes("fsdoptimalmass")'))
    await record('Original inspector shows a final observed FSD attribute.')

    await enter('trade/commodities', 'Find quotes')
    await input('input', 'gold')
    await click('button', 'Find quotes')
    await market('g4d-buy-market')
    await contains('Fixture Buy Port')
    await market('g4d-sell-market')
    await contains('Fixture Sell Port')
    await contains('12 t')
    await contains('8 t')
    await record('Fresh journal sidecars update two exact stations with supply and demand.')

    await enter('trade/routes', 'Find quotes')
    await input('input:not([type=checkbox])', 'gold')
    await click('button', 'Find quotes')
    await contains('No current prices')
    await click('label', 'Large pads only')
    await select('Buy station', '9007199254740993')
    await select('Sell station', '9007199254740994')
    await contains('30 CR')
    // 12 December: the explanation is gone; unknown volume stays a dash.
    await waitFor(() => evaluate('Array.from(' + panel + '.querySelectorAll("dl div")).find(n=>n.querySelector("dt")?.textContent==="Tonnes")?.querySelector("dd").textContent === "—"'))
    await record('The large-pad filter and price comparison preserve unknown volume.')

    for (const [key, url, copy] of [
      ['fcoc', 'https://inara.cz/elite/squadron/7636/', 'Fleet Carrier Owners Club'],
      ['ptn', 'https://pilotstradenetwork.com/', 'Pilots Trade Network']
    ]) {
      await enter('trade/' + key, copy)
      const link = descendant('a[href=' + JSON.stringify(url) + ']')
      assert.equal(await evaluate(link + '?.target === "_blank" && ' + link + '.rel === "noopener noreferrer"'), true)
      await record('Exact public reference opens in a separate browsing context.')
    }

    await viewport(680, 580)
    await c.call('Emulation.setTouchEmulationEnabled', { enabled: true, maxTouchPoints: 1 })
    // 12 December (maintainer request): only running goals are listed and
    // the past-rewards section left the page. The fixture goal ended on
    // 8 January 2026, so it is not shown. This step previously expected the
    // goal and opened the past participation by touch.
    // 19 December: a Frontier check is fresh for five minutes; Refresh first
    // so the confirmed-absence line does not depend on the suite's pace.
    await enter('cmdr/community-goals', 'Refresh')
    await click('button', 'Refresh')
    await contains('No active community goals')
    assert.equal(await evaluate(panel + '.scrollWidth - ' + panel + '.clientWidth <= 2'), true)
    assert.equal(await evaluate('document.body.innerText.toUpperCase().includes("FIXTURE COMMUNITY GOAL")'), false)
    await shot('community-goals-compact')

    await rpc('setGoAccounts', { multiple: true, selected: 'SYNTHETIC-G2B' })
    await c.call('Page.navigate', { url: host.url + '/launcher' })
    const aCard = 'Array.from(document.querySelectorAll(".go-account-cards article")).find(card => card.innerText.includes("PRIVATE_SYNTHETIC"))'
    const bCard = 'Array.from(document.querySelectorAll(".go-account-cards article")).find(card => card.innerText.includes("Other Fixture Commander"))'
    await waitFor(() => evaluate('location.pathname === "/launcher" && !!(' + aCard + ')'))
    await evaluate('(' + aCard + ').querySelector("button").click()')
    await waitFor(async () => !(await rpc('getGoAccounts')).choiceRequired)
    host.child.stdin.write('accounts-other-session\n')
    await waitFor(async () => (await rpc('getGoAccounts')).cards.length === 2)
    assert.equal((await rpc('getGoCommanderOverview')).name, 'PRIVATE_SYNTHETIC')
    // Reopen the launcher to read its authoritative new card list.
    await c.call('Page.reload')
    await waitFor(() => evaluate('!!(' + bCard + ')'))
    await evaluate('(' + bCard + ').querySelector("button").click()')
    // A request in flight while the displayed commander switches is refused
    // as stale by design; poll again with a fresh request.
    await waitFor(async () => {
      try {
        return (await rpc('getGoCommanderOverview')).name === 'Other Fixture Commander'
      } catch (error) {
        if (/Commander changed/.test(String(error && error.message))) return false
        throw error
      }
    })
    await enter('cmdr/overview', 'Other Fixture Commander')
    assert.equal(await evaluate('!' + panel + '.innerText.includes("PRIVATE_SYNTHETIC")'), true)
    await enter('exploration/log', 'Other Account System')
    await select('Log view', 'survey')
    await contains('No entries')
    report.commanderIsolation = true
    assert.deepEqual(Object.keys(report.pages).sort(), [...pages].sort())
    assert.deepEqual(report.errors, [])
    assert.deepEqual(report.external, [])
    report.passed = true
  } finally {
    if (!report.passed) {
      report.failure = { route, text: await evaluate(panel + '?.innerText || document.body?.innerText').catch(() => '') }
      await shot('failure').catch(() => {})
    }
    await fs.writeFile(path.join(output, 'report.json'), JSON.stringify(report, null, 2))
    await Promise.allSettled([host.stop(), b.stop()])
  }
  console.log(JSON.stringify(report))
}

if (require.main === module) main().catch(error => { console.error(error); process.exitCode = 1 })
