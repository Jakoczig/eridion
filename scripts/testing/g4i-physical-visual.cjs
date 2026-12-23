// The maintainer's 11 December findings in the rendered canonical terminal,
// on a main and a paired display: Spansh import and restart, repeated ship
// controls, Route to next stop, biological evidence and value sorting, and
// Key Controls in the launcher. The game, its Status and Spansh are
// simulated: this proves the software, not the game.
const assert = require('node:assert/strict')
const fs = require('node:fs/promises')
const net = require('node:net')
const os = require('node:os')
const path = require('node:path')
const { browser, delay, fixture, pairDisplay, waitFor } = require('./g2d-visual.cjs')

const controls = [['Ship lights', 1 << 8], ['Night vision', 1 << 28], ['Cargo Hatch', 1 << 9], ['Landing gear', 1 << 2], ['Hard points', 1 << 6]]

async function main () {
  const output = path.resolve('temp/g4i-physical-visual')
  await fs.mkdir(output, { recursive: true })
  const root = await fs.mkdtemp(path.join(os.tmpdir(), 'eridion-physical-'))
  process.env.ERIDION_VISUAL_ROOT = root
  const report = { scope: 'Canonical assets, simulated game and Spansh, main and paired browser', external: [], exceptions: [] }
  let host, owner, viewer, lan
  const origins = new Set() // every address this run's hosts had
  const evaluate = async (display, expression) => {
    const r = await display.client.call('Runtime.evaluate', { expression, returnByValue: true, awaitPromise: true })
    if (r.exceptionDetails) throw Error(r.exceptionDetails.exception?.description || r.exceptionDetails.text)
    return r.result.value
  }
  const wait = async (display, expression, what) => {
    try { return await waitFor(() => evaluate(display, expression), 15000) } catch (error) { throw Error((what || expression) + ': ' + error.message) }
  }
  const has = (display, value) => wait(display, 'document.body?.innerText.toUpperCase().includes(' + JSON.stringify(value.toUpperCase()) + ')', 'text ' + value)
  const button = (label, scope = 'document') => 'Array.from(' + scope + '.querySelectorAll("button")).find(n=>n.textContent.trim()===' + JSON.stringify(label) + ')'
  async function press (display, label, scope) {
    const node = button(label, scope)
    await wait(display, '!!(' + node + ') && !(' + node + ').disabled && (' + node + ').getAttribute("aria-disabled")!=="true"', 'button ' + label)
    await evaluate(display, '(' + node + ').click()')
  }
  async function visit (display, origin, page) {
    await display.client.call('Page.navigate', { url: origin + page })
    await wait(display, 'location.pathname===' + JSON.stringify(page) + ' && document.readyState === "complete" && (!document.querySelector("#loader") || Number(getComputedStyle(document.querySelector("#loader")).opacity) < 0.05)', 'page ' + page)
    if (page === '/launcher') await wait(display, 'document.querySelector(".go-launcher")?.textContent.includes("SERVICE READY")', 'connected launcher') // it is replaced once while it connects
  }
  async function shot (display, name) {
    await evaluate(display, 'document.fonts.ready.then(()=>true)')
    const { data } = await display.client.call('Page.captureScreenshot', { format: 'png' })
    await fs.writeFile(path.join(output, name + '.png'), Buffer.from(data, 'base64'))
  }
  const rpc = (name, message = {}, scope = 'launcher') => evaluate(owner, `new Promise((resolve,reject)=>{
    const socket=new WebSocket(location.origin.replace('http:','ws:')+'/?compat=g4a&scope=' + ${JSON.stringify(scope)})
    const timer=setTimeout(()=>{socket.close();reject(Error('Fixture RPC timeout'))},5000)
    socket.onopen=()=>socket.send(JSON.stringify({requestId:'x',name:${JSON.stringify(name)},message:${JSON.stringify(message)}}))
    socket.onmessage=event=>{const r=JSON.parse(event.data);if(r.requestId==='x'){clearTimeout(timer);socket.close();r.error?reject(Error(r.error)):resolve(r.message)}}
  })`)
  const remote = (action, data = {}) => evaluate(owner, `fetch('/owner/remote', {
    method:'POST', headers:{'Content-Type':'application/json','X-Eridion-Scope':'launcher'},
    body:JSON.stringify(${JSON.stringify({ action, ...data })})
  }).then(async r=>{if(!r.ok) throw Error('Remote setup '+r.status); return r.json()})`)
  const game = line => host.child.stdin.write(line + '\n')
  let lines = []
  const simulated = async () => {
    lines = []
    game('report')
    return JSON.parse(await waitFor(() => lines.join('').match(/PHYSICAL (\{.*\})/)?.[1]))
  }
  async function start () {
    host = await fixture('G2E', '', path.resolve('tests/testdata/g4i-physical'))
    origins.add(host.url)
    host.child.stdout.on('data', data => { lines.push(String(data)) })
    await visit(owner, host.url, '/ship/status')
    // A restored session counts as running once the game writes again.
    game('journal {"timestamp":"@now","event":"Music","MusicTrack":"Exploration"}')
    const settings = await remote('status')
    const address = Object.values(os.networkInterfaces()).flat().find(item => item && !item.internal && settings.addresses.includes(item.address))?.address
    assert.ok(address, 'A private IPv4 interface is required for the paired display')
    const listener = net.createServer()
    await new Promise((resolve, reject) => listener.once('error', reject).listen(0, address, resolve))
    const { port } = listener.address()
    await new Promise(resolve => listener.close(resolve))
    // The paired display stays enabled in the profile; the port is new.
    if (settings.enabled) await remote('disable')
    lan = `http://${address}:${port}`
    origins.add(lan)
    assert.equal((await remote('enable', { address, port })).url, lan)
    // Paired once; the pairing survives the restart below.
    if (!paired) await pairDisplay(viewer.client, lan, (await remote('pair')).code)
    paired = true
  }
  let paired = false
  try {
    owner = await browser(output)
    viewer = await browser(output)
    for (const display of [owner, viewer]) {
      display.client.on(event => {
        if (event.method === 'Runtime.exceptionThrown') report.exceptions.push(event.params.exceptionDetails?.exception?.description || event.params.exceptionDetails?.text)
        if (event.method !== 'Fetch.requestPaused') return
        const { requestId, request } = event.params
        const local = [...origins].some(origin => request.url.startsWith(origin + '/')) || /^(data|blob):/.test(request.url)
        if (!local) report.external.push(new URL(request.url).host)
        display.client.call(local ? 'Fetch.continueRequest' : 'Fetch.failRequest', local ? { requestId } : { requestId, errorReason: 'BlockedByClient' }).catch(() => {})
      })
      await display.client.call('Runtime.enable')
      await display.client.call('Fetch.enable', { patterns: [{ urlPattern: '*' }] })
      await display.client.call('Emulation.setDeviceMetricsOverride', { width: 1366, height: 860, deviceScaleFactor: 1, mobile: false })
    }
    await start()

    // Key Controls: in General, following the game's own preset.
    await visit(owner, host.url, '/launcher')
    await press(owner, 'Settings')
    await press(owner, 'General')
    await has(owner, 'Key Controls')
    await wait(owner, 'document.querySelector("[aria-label=\\"Key Controls\\"]")?.innerText.includes("Automatic · Custom.4.2")', 'detected preset')
    const rows = await evaluate(owner, 'Array.from(document.querySelectorAll("[aria-label=\\"Key Controls\\"] label")).slice(2).map(l=>l.firstChild.textContent.trim()+"="+l.querySelector("select").selectedOptions[0].textContent)')
    assert.deepEqual(rows, ['Ship lights=Automatic · Insert', 'Night vision=Automatic · N', 'Landing gear=Automatic · L', 'Cargo scoop=Automatic · Home', 'Hardpoints=Automatic · U', 'Galaxy Map=Automatic · F8'])
    await evaluate(owner, 'document.querySelector("[aria-label=\\"Key Controls\\"] input[type=checkbox]").click()')
    await waitFor(async () => (await rpc('getG4FGameControls')).enabled === true)
    await evaluate(owner, 'document.querySelector("[aria-label=\\"Key Controls\\"]").scrollIntoView()')
    await shot(owner, 'launcher-key-controls')
    await press(owner, 'Advanced')
    // 13 December (maintainer): Advanced is diagnostics only (this
    // previously found Maintenance tools here). 22 December (maintainer):
    // its tools appear with verbose logging.
    await has(owner, 'Verbose logging')
    assert.equal(await evaluate(owner, 'document.body.innerText.toUpperCase().includes("TEST ALL SERVICES")'), false, 'only the switch while verbose logging is off')
    await evaluate(owner, 'document.querySelector("[aria-label=Diagnostics] input[type=checkbox]").click()')
    await has(owner, 'Test all services')
    assert.equal(await evaluate(owner, 'document.body.innerText.includes("Maintenance tools")'), false, 'Maintenance tools removed')
    assert.equal(await evaluate(owner, 'document.body.textContent.includes("Key Controls")'), false, 'the old location is gone')

    // Spansh: calculate, import and follow.
    await rpc('configureGoProvider', { id: 'spansh', config: { read: true } })
    const planner = async (display, origin) => { await visit(display, origin, '/nav/neutron-plotter'); await has(display, 'Calculate a Spansh itinerary') }
    await planner(owner, host.url)
    await press(owner, 'Use current system')
    for (const [label, value] of [['Destination', 'Fixture Goal'], ['Jump range', '45']]) {
      await evaluate(owner, '(() => {const node=Array.from(document.querySelectorAll("label")).find(n=>n.textContent.trim().startsWith(' + JSON.stringify(label) + ')).querySelector("input");Object.getOwnPropertyDescriptor(HTMLInputElement.prototype,"value").set.call(node,' + JSON.stringify(value) + ');node.dispatchEvent(new Event("input",{bubbles:true}))})()')
    }
    await press(owner, 'Calculate')
    await wait(owner, '!!(' + button('Import and follow') + ')', 'calculated result')
    await shot(owner, 'planner-result')
    await evaluate(owner, '(() => {const b=' + button('Import and follow') + ';b.click();b.click()})()')
    await wait(owner, 'location.pathname==="/nav/route"', 'route page after import')
    for (const [display, origin] of [[owner, host.url], [viewer, lan]]) {
      await visit(display, origin, '/nav/route')
      for (const value of ['Active itinerary', 'Next planned stop', 'Fixture Waypoint', 'Fixture Goal']) await has(display, value)
    }
    const plans = async () => (await rpc('getGoFieldView')).plans
    assert.equal((await plans()).length, 1, 'a double click imports once')

    // A second itinerary replaces it only because the player imports one.
    await rpc('importGoItinerary', { name: 'Another route', csv: 'System Name\nFixture Elsewhere\n' }, 'gameplay')
    await has(owner, 'Fixture Elsewhere')

    // ERIDION restarts with the same profile.
    await host.stop()
    await start()
    await planner(owner, host.url)
    await press(owner, 'Import and follow')
    await wait(owner, 'location.pathname==="/nav/route"', 'route page after import in a later session')
    await has(owner, 'Fixture Waypoint')
    await visit(viewer, lan, '/nav/route')
    await has(viewer, 'Fixture Waypoint')
    assert.equal((await plans()).length, 2, 'following an earlier calculation makes no copy')
    // Saved plans, from the paired display.
    await planner(viewer, lan)
    const saved = name => '(Array.from(document.querySelectorAll("[aria-label=\\"Saved plans\\"] tbody tr")).find(n=>n.innerText.toUpperCase().includes(' + JSON.stringify(name.toUpperCase()) + '))||document.createElement("p"))'
    await press(viewer, 'Import', saved('Fixture Elsewhere'))
    await waitFor(async () => (await plans()).find(p => p.name === 'Another route')?.active)
    await press(viewer, 'Import', saved('Fixture Goal'))
    await waitFor(async () => (await plans()).find(p => p.to === 'Fixture Goal')?.active)
    const followed = (await plans()).find(p => p.active)
    assert.equal(followed.lifecycle, 'in_progress')
    assert.equal(followed.completed, 1, 'the progress is kept')

    // Route to next stop (13 December, maintainer specification; it
    // previously copied the name and opened the map). Before the launcher
    // setup it is greyed out, says "Set up in launcher first." on both
    // displays and sends nothing; Auto-target cannot be switched on.
    await visit(owner, host.url, '/nav/route')
    await visit(viewer, lan, '/nav/route')
    const routeButton = button('Route to next stop')
    const autoTarget = '(Array.from(document.querySelectorAll("label")).find(n=>n.textContent.trim()==="Auto-target"))'
    const beforeSetup = await simulated()
    for (const display of [owner, viewer]) {
      await wait(display, '(' + routeButton + ')?.getAttribute("data-route-state")==="unavailable"', 'greyed out before setup')
      assert.equal(await evaluate(display, '(' + routeButton + ').getAttribute("aria-disabled")'), 'true')
      assert.equal(await evaluate(display, autoTarget + '.title'), 'Automatically plots the next Spansh waypoint after arrival.')
      assert.equal(await evaluate(display, autoTarget + '.querySelector("input").disabled'), true, 'Auto-target before setup')
      await evaluate(display, '(' + routeButton + ').click()')
      await has(display, 'Set up in launcher first.')
    }
    await shot(owner, 'route-next-stop-before-setup')
    assert.equal(await evaluate(owner, 'document.body.innerText.includes("Auto copy")'), false, 'the old label is gone')
    await delay(500)
    assert.equal((await simulated()).taps, beforeSetup.taps, 'nothing sent before setup')
    assert.equal((await simulated()).copied, beforeSetup.copied, 'nothing copied before setup')

    // The owner's launcher setup (the synthetic presets of the fixture).
    await visit(owner, host.url, '/launcher')
    await press(owner, 'Settings')
    await press(owner, 'General')
    await has(owner, 'Set up Spansh auto-targeting')
    await evaluate(owner, 'window.confirm = () => true')
    await press(owner, 'Set up Spansh auto-targeting')
    await wait(owner, 'document.querySelector("[aria-label=\\"Spansh auto-targeting\\"]")?.dataset.targetingReady==="true"', 'targeting set up')
    await has(owner, 'Restore my bindings')
    await evaluate(owner, 'document.querySelector("[aria-label=\\"Spansh auto-targeting\\"]").scrollIntoView()')
    await shot(owner, 'launcher-targeting-setup')

    // The full sequence, from the paired display; the game plots a
    // two-system route whose last system is the waypoint.
    game('keys reset')
    game('onplot [{"StarSystem":"Fixture Survey","SystemAddress":9007199254749001,"StarPos":[10,20,30],"StarClass":"M"},{"StarSystem":"Fixture Waypoint","SystemAddress":9007199254749002,"StarPos":[18,25,32],"StarClass":"K"}]')
    await visit(owner, host.url, '/nav/route')
    await wait(viewer, '(' + routeButton + ')?.getAttribute("data-route-state")==="ready"', 'ready after setup')
    await evaluate(viewer, '(' + routeButton + ').click()')
    const done = await waitFor(async () => { const g = await simulated(); return g.keys?.length === 18 && g.gui === 0 && g }, 30000)
    // 17 December binding repair (maintainer request): UI navigation is on
    // the arrow keys; the same sequence previously pressed the camera keys
    // W, S and D that the earlier setup had put on UI navigation.
    assert.deepEqual(done.keys, ['Key_F8', 'Key_UpArrow', 'Key_Space', 'Delete', 'Ctrl+V', 'Key_DownArrow', 'Key_Space', 'Key_E', 'Key_RightArrow', 'Key_DownArrow', 'Key_DownArrow', 'Key_DownArrow', 'Key_DownArrow', 'Key_DownArrow', 'Key_DownArrow', 'Key_DownArrow', 'Key_Space', 'Key_F8'])
    assert.equal(done.copied, 'Fixture Waypoint')
    assert.equal(done.pasted, 'Fixture Waypoint')
    await has(owner, 'Fixture Waypoint')
    await shot(viewer, 'route-next-stop-targeted')
    // The route now ends at the waypoint: another click sends nothing.
    const taps = (await simulated()).taps
    await wait(owner, '(' + routeButton + ')?.getAttribute("data-route-state")==="ready"', 'ready again')
    await evaluate(owner, '(' + routeButton + ').click()')
    await delay(1200)
    assert.equal((await simulated()).taps, taps, 'a route already plotted gets no input')
    // Auto-target can be switched on now, and off again.
    await wait(owner, autoTarget + '.querySelector("input").disabled===false', 'Auto-target available after setup')
    await evaluate(owner, autoTarget + '.querySelector("input").click()')
    await wait(owner, autoTarget + '.querySelector("input").checked', 'Auto-target on')
    await wait(viewer, autoTarget + '.querySelector("input").checked', 'shared with the paired display')
    await evaluate(viewer, autoTarget + '.querySelector("input").click()')
    await wait(owner, '!' + autoTarget + '.querySelector("input").checked', 'Auto-target off')
    await shot(owner, 'route-next-stop')

    // Ship controls: no page change between clicks.
    const toggle = label => '(Array.from(document.querySelectorAll(".ship-panel__switches label")).find(n=>n.textContent.trim().toUpperCase()===' + JSON.stringify(label.toUpperCase()) + ')?.querySelector("input"))'
    async function cycle (display, label, bit, times) {
      for (let i = 0; i < times; i++) {
        const was = ((await simulated()).flags & bit) !== 0
        await wait(display, '(' + toggle(label) + ')?.getAttribute("aria-disabled")==="false"', label + ' click ' + (i + 1))
        await evaluate(display, toggle(label) + '.click()')
        await wait(display, toggle(label) + '.checked===' + !was, label + ' shows the new state after click ' + (i + 1))
        assert.equal(((await simulated()).flags & bit) !== 0, !was)
      }
    }
    await visit(owner, host.url, '/ship/status')
    await visit(viewer, lan, '/ship/status')
    for (const [label, bit] of controls) await cycle(owner, label, bit, label === 'Ship lights' ? 20 : 4)
    for (const [label, bit] of controls) await cycle(viewer, label, bit, label === 'Night vision' ? 20 : 2)
    await wait(owner, '!' + toggle('Night vision') + '.checked', 'the main display follows the paired one')
    await shot(owner, 'ship-controls')
    // 12 December: no text under the switches for routine states. Another
    // window has focus: the switch waits quietly, then the key is sent.
    const status = 'document.querySelector(".ship-panel__switches + p[role=status]")?.textContent || ""'
    game('away on')
    await evaluate(owner, toggle('Ship lights') + '.click()')
    await delay(700)
    assert.equal(await evaluate(owner, status), '', 'no focus message')
    const waiting = (await simulated()).taps
    game('away off')
    await wait(owner, toggle('Ship lights') + '.checked', 'lights after focus')
    assert.equal((await simulated()).taps, waiting + 1)
    // The game ignores the key: one message, no repeat, and the next click works.
    game('silent on')
    await wait(owner, toggle('Ship lights') + '.getAttribute("aria-disabled")==="false"')
    await evaluate(owner, toggle('Ship lights') + '.click()')
    await waitFor(async () => (await simulated()).taps === waiting + 2)
    await delay(4500)
    assert.equal(await evaluate(owner, status), '', 'no outcome message')
    assert.equal((await simulated()).taps, waiting + 2, 'not repeated')
    game('silent off')
    await cycle(owner, 'Ship lights', 1 << 8, 1)
    // Supercruise: gear, hatch and hardpoints explain themselves; lights work.
    game('supercruise')
    await wait(owner, toggle('Landing gear') + '.parentElement.querySelector(".checkbox__control").title==="Not available in supercruise"')
    assert.equal(await evaluate(owner, toggle('Landing gear') + '.getAttribute("aria-disabled")'), 'true')
    await shot(owner, 'ship-controls-supercruise')
    await evaluate(owner, toggle('Landing gear') + '.click()')
    // 12 December (final round, maintainer request): no message beneath the
    // buttons; the reason stays in the tooltip (checked above). This
    // previously expected the text on the page after the click.
    await delay(600)
    assert.equal(await evaluate(owner, status), '', 'no message beneath the controls')
    assert.equal(await evaluate(owner, toggle('Landing gear') + '.parentElement.querySelector(".checkbox__control").title'), 'Not available in supercruise')
    await cycle(owner, 'Ship lights', 1 << 8, 2)
    game('supercruise')

    // Exploration value: cartography plus the biological estimate.
    const order = display => evaluate(display, 'Array.from(document.querySelectorAll(".exploration-system__body-row td:first-child")).map(n=>n.innerText.trim())')
    const header = 'Array.from(document.querySelectorAll("th")).find(n=>n.innerText.trim().toUpperCase().startsWith("VALUE"))'
    const sorted = async () => {
      const { bodies } = await rpc('getExplorationSystem', {}, 'gameplay')
      return bodies
    }
    for (const [display, origin] of [[owner, host.url], [viewer, lan]]) {
      await visit(display, origin, '/exploration/system')
      await wait(display, 'document.querySelectorAll(".exploration-system__body-row").length===5')
      await evaluate(display, header + '.click()')
      await wait(display, header + '.innerText.includes("▲")')
      const ascending = await order(display)
      await evaluate(display, header + '.click()')
      await wait(display, header + '.innerText.includes("▼")')
      const descending = await order(display)
      const ties = ['4', '7'] // the same estimate, so either order is right
      const strict = names => names.filter(name => !ties.includes(name))
      assert.deepEqual(strict(descending).reverse(), strict(ascending), 'both directions')
      report.before = descending
      const at = name => descending.indexOf(name)
      assert.ok(at('2') < at('3'), 'high biology outranks higher cartography: ' + descending)
      assert.ok(at('4') < at('3') && at('7') < at('3'), 'unknown signals keep a possible value: ' + descending)
    }
    await has(owner, 'Possible bio')
    await shot(owner, 'system-value-before')
    const before = Object.fromEntries((await sorted()).map(b => [b.name, b]))
    // After the restart: false is still false, not unknown.
    for (const name of ['2', '4', '7']) assert.equal(before['Fixture Survey ' + name].isTerraformable, false, name)
    assert.equal(before['Fixture Survey 4'].bioSignals, null)
    assert.equal(before['Fixture Survey 4'].bioPotential.conditional, true)
    assert.ok(before['Fixture Survey 2'].bioPotential.sortValue > 0 && !before['Fixture Survey 2'].bioPotential.conditional)
    // The surface scan of both real bodies: mining locations, no biology.
    for (const [id, name, count] of [[7, 'Fixture Survey 4', 18], [11, 'Fixture Survey 7', 21]]) {
      game(`journal {"timestamp":"@now","event":"SAAScanComplete","BodyName":"${name}","SystemAddress":9007199254749001,"BodyID":${id},"ProbesUsed":5,"EfficiencyTarget":6}`)
      game(`journal {"timestamp":"@now","event":"SAASignalsFound","BodyName":"${name}","SystemAddress":9007199254749001,"BodyID":${id},"Signals":[{"Type":"$PlanetaryMiningLocation_Name;","Type_Localised":"Planetary Mining Location","Count":${count}}],"Genuses":[]}`)
    }
    for (const display of [owner, viewer]) {
      await waitFor(async () => { const now = await order(display); return now.indexOf('3') < now.indexOf('4') && now.indexOf('3') < now.indexOf('7') })
      const now = await order(display)
      report.after = now
      assert.ok(now.indexOf('2') < now.indexOf('3'), String(now))
    }
    assert.equal(await evaluate(owner, 'document.body.innerText.includes("Possible bio")'), false)
    const after = Object.fromEntries((await sorted()).map(b => [b.name, b]))
    for (const name of ['Fixture Survey 4', 'Fixture Survey 7']) {
      assert.equal(after[name].bioSignals, 0)
      assert.equal(after[name].bioPotential, undefined)
      assert.equal(after[name].speciesDetail, undefined)
    }
    await shot(owner, 'system-value-after')

    assert.deepEqual(report.external, [])
    assert.deepEqual(report.exceptions, [])
    report.passed = true
  } finally {
    const failed = report.passed ? [] : [[owner, 'main'], [viewer, 'paired']]
    for (const [display, name] of failed) {
      if (!display) continue
      report[name + 'Failure'] = await evaluate(display, 'location.pathname + "\\n" + document.body?.innerText.slice(0,1800)').catch(() => null)
      await shot(display, 'failure-' + name).catch(() => {})
    }
    await fs.writeFile(path.join(output, 'report.json'), JSON.stringify(report, null, 2))
    await Promise.allSettled([host?.stop(), owner?.stop(), viewer?.stop()])
    await fs.rm(root, { recursive: true, force: true }).catch(() => {})
  }
  console.log(JSON.stringify(report))
}

if (require.main === module) main().catch(error => { console.error(error); process.exitCode = 1 })
