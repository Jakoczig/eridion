const assert = require('node:assert/strict')
const fs = require('node:fs/promises')
const os = require('node:os')
const net = require('node:net')
const path = require('node:path')
const { browser, fixture, pairDisplay, waitFor } = require('./g2d-visual.cjs')
const { tracer, contentCentre, analyse } = require('./emblem-trace.cjs')

async function freePort (address) {
  const listener = net.createServer()
  await new Promise((resolve, reject) => listener.once('error', reject).listen(0, address, resolve))
  const { port } = listener.address()
  await new Promise(resolve => listener.close(resolve))
  return port
}

async function main () {
  const output = path.resolve('temp/g4g-lan-visual')
  await fs.mkdir(output, { recursive: true })
  process.env.ERIDION_VISUAL_G4F = '1'
  process.env.ERIDION_VISUAL_G4G_LAN = '1'
  let host, owner, viewer, lan
  const report = { scope: 'Canonical assets, one host and two Chromium instances on the same machine, synthetic journal and mocked Spansh' }
  const evaluate = async (display, expression) => {
    const response = await display.client.call('Runtime.evaluate', { expression, returnByValue: true, awaitPromise: true })
    if (response.exceptionDetails) throw Error(response.exceptionDetails.exception?.description || response.exceptionDetails.text)
    return response.result.value
  }
  const wait = (display, expression) => waitFor(() => evaluate(display, expression))
  const rpc = (display, name, message = {}, scope = 'gameplay') => evaluate(display, `new Promise((resolve,reject)=>{
    const socket=new WebSocket(location.origin.replace('http:','ws:')+'/?compat=g4a&scope=' + ${JSON.stringify(scope)})
    const timer=setTimeout(()=>{socket.close();reject(Error('Fixture RPC timeout'))},5000)
    socket.onopen=()=>socket.send(JSON.stringify({requestId:'g4g',name:${JSON.stringify(name)},message:${JSON.stringify(message)}}))
    socket.onmessage=event=>{const r=JSON.parse(event.data);if(r.requestId==='g4g'){clearTimeout(timer);socket.close();resolve(r)}}
  })`)
  async function allowed (display, name, message, scope) {
    const result = await rpc(display, name, message, scope)
    assert.equal(result.error, undefined, name)
    return result.message
  }
  async function visit (display, origin, page) {
    await display.client.call('Page.navigate', { url: origin + page })
    await wait(display, 'location.pathname===' + JSON.stringify(page) + ' && document.readyState === "complete" && (!document.querySelector("#loader") || Number(getComputedStyle(document.querySelector("#loader")).opacity) < 0.05)')
  }
  async function shot (display, name) {
    await evaluate(display, 'document.fonts.ready.then(()=>true)')
    const { data } = await display.client.call('Page.captureScreenshot', { format: 'png' })
    await fs.writeFile(path.join(output, name + '.png'), Buffer.from(data, 'base64'))
  }
  const remoteSettings = (action, data = {}) => evaluate(owner, `fetch('/owner/remote', {
    method:'POST', headers:{'Content-Type':'application/json','X-Eridion-Scope':'launcher'},
    body:JSON.stringify(${JSON.stringify({ action, ...data })})
  }).then(async r=>{if(!r.ok) throw Error('Remote setup '+r.status); return r.json()})`)
  try {
    host = await fixture('G2E', '', path.resolve('tests/testdata/g2l'), false, { executable: process.env.G4G_LAN_FIXTURE })
    owner = await browser(output)
    viewer = await browser(output)
    for (const display of [owner, viewer]) {
      display.client.on(event => {
        if (event.method !== 'Fetch.requestPaused') return
        const { requestId, request } = event.params
        const fixtureURL = [host.url, lan].some(origin => origin && request.url.startsWith(origin + '/')) || /^(data|blob):/.test(request.url)
        display.client.call(fixtureURL ? 'Fetch.continueRequest' : 'Fetch.failRequest', fixtureURL ? { requestId } : { requestId, errorReason: 'BlockedByClient' }).catch(() => {})
      })
      await display.client.call('Fetch.enable', { patterns: [{ urlPattern: '*' }] })
      await display.client.call('Emulation.setDeviceMetricsOverride', { width: 1366, height: 860, deviceScaleFactor: 1, mobile: false })
    }
    await visit(owner, host.url, '/ship/status')
    const settings = await remoteSettings('status')
    assert.equal(settings.enabled, false)
    const address = Object.values(os.networkInterfaces()).flat().find(item => item && !item.internal && settings.addresses.includes(item.address))?.address
    assert.ok(address, 'A private IPv4 interface is required for the LAN fixture')
    lan = (await remoteSettings('enable', { address, port: await freePort(address) })).url
    await pairDisplay(viewer.client, lan, (await remoteSettings('pair')).code)
    await visit(viewer, lan, '/ship/status')

    // 13 December (physical acceptance): LandingPad has no host setting;
    // this suite formerly enabled it here. Neither display can set it.
    assert.match((await rpc(owner, 'setGoBuiltinModule', { id: 'landing-pad', enabled: true, acknowledge: true }, 'launcher')).error, /no host setting/i)
    assert.match((await rpc(viewer, 'setGoBuiltinModule', { id: 'landing-pad', enabled: false, acknowledge: true }, 'launcher')).error, /launcher only/i)
    host.child.stdin.write('g4f-landing-starport\n')
    const dock = 'document.querySelector(\'[data-landing-pad-layout="starport"]\')?.innerText.includes(\'PAD 15\')'
    await Promise.all([wait(owner, dock), wait(viewer, dock)])
    await shot(viewer, 'same-assigned-pad')
    // 12 December (final round): the header button is each display's own
    // LandingPad switch. Off on the main display hides the assignment there
    // only; the paired display keeps showing it.
    const padButton = 'document.querySelector(\'header [aria-label="Landing pad overlay"]\')'
    await evaluate(owner, padButton + '.click()')
    await wait(owner, "!document.querySelector('[data-landing-pad-layout]') && " + padButton + ".getAttribute('aria-pressed') === 'false'")
    await new Promise(resolve => setTimeout(resolve, 400))
    assert.equal(await evaluate(viewer, dock), true, 'the paired display keeps its assignment')
    await evaluate(owner, padButton + '.click()')
    await wait(owner, dock)
    host.child.stdin.write('g4f-landing-cancel\n')
    const cleared = "!document.querySelector('[data-landing-pad-layout]')"
    await Promise.all([wait(owner, cleared), wait(viewer, cleared)])
    // The physical Kolmogorov City sequence on both displays: pad 40 through
    // the docking computer's approach, removed on Docked.
    host.child.stdin.write('g4f-landing-kolmogorov\n')
    const pad40 = 'document.querySelector(\'[data-landing-pad-layout="starport"]\')?.innerText.includes(\'PAD 40\')'
    await Promise.all([wait(owner, pad40), wait(viewer, pad40)])
    host.child.stdin.write('g4f-landing-docking-computer\n')
    await new Promise(resolve => setTimeout(resolve, 600))
    assert.equal(await evaluate(viewer, pad40), true, 'the approach keeps the pad on the paired display')
    await shot(viewer, 'kolmogorov-approach')
    host.child.stdin.write('g4f-landing-docked\n')
    await Promise.all([wait(owner, cleared), wait(viewer, cleared)])
    report.docking = 'Both displays rendered and cleared the same live pad assignment; each display switches its own overlay'

    await visit(owner, host.url, '/nav/route')
    await visit(viewer, lan, '/nav/route')
    const currentRoute = await allowed(owner, 'getNavRoute')
    assert.ok(JSON.stringify(currentRoute).includes('Fixture Beta'))
    assert.deepEqual(await allowed(viewer, 'getNavRoute'), currentRoute)
    report.gameRoute = 'The two displays received the same witnessed game route'

    await allowed(owner, 'importGoItinerary', { name: 'Private fixture itinerary', csv: 'System,Distance\nFixture Alpha,0\nFixture Beta,15\n' })
    await allowed(owner, 'configureGoProvider', { id: 'spansh', config: { read: true } }, 'launcher')
    await visit(viewer, lan, '/nav/neutron-plotter')
    await waitFor(async () => (await allowed(viewer, 'getGoSpanshPlan')).available)
    await allowed(viewer, 'startGoSpanshPlan', {
      mode: 'neutron',
      origin: 'Fixture Alpha',
      destination: 'Fixture Gamma',
      range: 45,
      efficiency: 60,
      superchargeMultiplier: 4,
      acknowledge: true
    })
    const completed = await waitFor(async () => {
      const job = await allowed(viewer, 'getGoSpanshPlan')
      if (job.state === 'failed') throw Error(job.error)
      return job.state === 'completed' && job
    })
    await wait(viewer, "!!document.querySelector('[aria-label=\"Reviewed Spansh result\"]')")
    await shot(viewer, 'spansh-preview')
    const result = await allowed(viewer, 'activateGoSpanshPlan', { id: completed.id, name: 'Fixture LAN plan', acknowledge: true })
    assert.equal(result.plan.name, 'Fixture LAN plan')
    // G4I consolidated item 8 (maintainer mandate, PR #43): itinerary
    // management from a paired display needs the saved-plan list, as on the
    // main display. This used to assert that LAN received no list.
    assert.ok(Array.isArray(result.plans) && result.plans.some(plan => plan.name === 'Private fixture itinerary'), 'LAN itinerary management lacks the saved plans')
    await visit(owner, host.url, '/nav/route')
    await visit(viewer, lan, '/nav/route')
    // G4I final refinement: the active route ends at Target (no NavRoute row).
    const active = 'document.body?.innerText.includes(\'Fixture Gamma\') && document.body?.innerText.includes(\'Next planned stop\')'
    await Promise.all([wait(owner, active), wait(viewer, active)])
    await shot(viewer, 'active-itinerary')
    report.planning = 'LAN submitted, reviewed, and activated a mocked Spansh itinerary. Both displays rendered it beside the game route.'

    // 14 December: the startup presentation on a paired display, in its
    // own browser with the terminal motion (the other displays run
    // without it). An unpaired display shows the pairing prompt, never
    // hidden by the presentation; the freshly paired document shows
    // INITIALIZING, then SUCCESS and the verified commander, once.
    const motion = await browser(output, { motion: true })
    try {
      await motion.client.call('Emulation.setDeviceMetricsOverride', { width: 1366, height: 860, deviceScaleFactor: 1, mobile: false })
      // The Windows runner reports reduced motion, which the terminal follows
      // (no transition); the motion is checked without it.
      await motion.client.call('Emulation.setEmulatedMedia', { features: [{ name: 'prefers-reduced-motion', value: 'no-preference' }] })
      const code = (await remoteSettings('pair')).code
      await motion.client.call('Page.navigate', { url: lan + '/ship/status' })
      await wait(motion, '!!document.querySelector("[aria-labelledby=g4i-pairing-title] input")')
      await wait(motion, '!document.querySelector(".eridion-startup") || document.querySelector(".eridion-startup--done") !== null')
      const prompt = 'document.elementFromPoint(innerWidth / 2, document.querySelector("[aria-labelledby=g4i-pairing-title]").getBoundingClientRect().top + 5)?.closest("[role=dialog]") !== null'
      await wait(motion, '!document.querySelector(".eridion-startup") && ' + prompt)
      await pairDisplay(motion.client, lan, code)
      await wait(motion, '["initializing", "success"].includes(document.documentElement.dataset.eridionStartup)')
      await wait(motion, 'document.documentElement.dataset.eridionStartup === "success"')
      assert.match(await evaluate(motion, 'document.querySelector(".eridion-startup__greeting").innerText'), /Welcome back, Commander[\s\S]*PRIVATE_SYNTHETIC/i)
      await shot(motion, 'paired-startup-success')
      await wait(motion, 'document.documentElement.dataset.eridionStartup === "gone" && !document.querySelector(".eridion-startup")')
      await shot(motion, 'paired-after-startup')
      // 15 December: the emblem stays in one place, at one size, while the
      // paired display enters Engineering and Navigation (frame by frame).
      report.pairedPositions = []
      for (const [size, width, height, mobile] of [['laptop', 1366, 860, false], ['compact', 680, 580, true]]) {
        await motion.client.call('Emulation.setDeviceMetricsOverride', { width, height, deviceScaleFactor: 1, mobile })
        for (const [label, tab] of [['Engineering', 8], ['Navigation', 3]]) {
          await wait(motion, '!document.querySelector(".eridion-transition") && (!document.getElementById("loader") || Number(getComputedStyle(document.getElementById("loader")).opacity) < 0.05)')
          const trace = await evaluate(motion, '(' + tracer + ')(() => document.querySelector(\'#primaryNavigation button[data-primary-navigation="' + tab + '"]\').click(), 1800)')
          await wait(motion, '!document.querySelector(".eridion-transition")')
          const { summary, failures } = analyse(trace, await evaluate(motion, contentCentre))
          report.pairedPositions.push({ size, label, ...summary, failures })
          assert.deepEqual(failures, [], 'paired ' + size + ' ' + label + ': ' + failures.join('; '))
        }
      }
      report.pairedStartup = 'A freshly paired display showed the startup presentation and welcomed the verified commander; the pairing prompt was never hidden'
    } finally {
      await motion.stop()
    }

    await evaluate(viewer, `new Promise((resolve,reject)=>{
      window.fixtureLANSocket=new WebSocket(location.origin.replace('http:','ws:')+'/?compat=g4a')
      window.fixtureLANSocket.onopen=resolve
      window.fixtureLANSocket.onerror=reject
    })`)
    assert.equal((await remoteSettings('disable')).enabled, false)
    await wait(viewer, 'window.fixtureLANSocket?.readyState === WebSocket.CLOSED')
    report.disable = 'The launcher closed an open LAN WebSocket'
    report.passed = true
  } finally {
    if (!report.passed && viewer) {
      report.viewerFailure = await evaluate(viewer, 'document.body?.innerText.slice(0,2000)').catch(() => null)
      await shot(viewer, 'failure').catch(() => {})
    }
    await fs.writeFile(path.join(output, 'report.json'), JSON.stringify(report, null, 2))
    await Promise.allSettled([host?.stop(), owner?.stop(), viewer?.stop()])
  }
  console.log(JSON.stringify(report))
}

if (require.main === module) main().catch(error => { console.error(error); process.exitCode = 1 })
