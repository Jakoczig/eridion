const assert = require('node:assert/strict')
const fs = require('node:fs/promises')
const path = require('node:path')
const { browser, delay, fixture, waitFor } = require('./g2d-visual.cjs')
const { tracer, contentCentre, analyse } = require('./emblem-trace.cjs')

// 14 December: the approved terminal motion in the canonical terminal on
// the main display (the paired display: g4g-lan-visual). Synthetic journal;
// the fixture commander is PRIVATE_SYNTHETIC. Only this suite opens the
// browser with motion; the other suites see the terminal without it.
const observer = `{
  window.g4iMotion = { phases: [], sockets: [], requests: [], delayMs: 0 }
  const note = () => {
    const phase = document.documentElement?.dataset.eridionStartup
    const last = window.g4iMotion.phases[window.g4iMotion.phases.length - 1]
    if (phase && (!last || last.phase !== phase)) window.g4iMotion.phases.push({ phase, t: performance.now() })
  }
  new MutationObserver(note).observe(document, { attributes: true, subtree: true, attributeFilter: ['data-eridion-startup'] })
  // A held host: the terminal's connections go to a closed port until the
  // suite releases it (host unavailable, then available again).
  const Real = window.WebSocket
  const Held = function (url, protocols) {
    const target = sessionStorage.getItem('g4i-motion-hold') === '1' ? 'ws://127.0.0.1:9/' : url
    const socket = protocols === undefined ? new Real(target) : new Real(target, protocols)
    window.g4iMotion.sockets.push(socket)
    // Deliberately delayed data preparation: incoming messages are held
    // for delayMs (in order) while the suite sets it.
    let handler = null
    Object.defineProperty(socket, 'onmessage', { configurable: true, get: () => handler, set: fn => { handler = fn } })
    socket.addEventListener('message', event => {
      const deliver = () => handler && handler.call(socket, event)
      const held = window.g4iMotion.delayMs || 0
      if (held) setTimeout(deliver, held); else deliver()
    })
    return socket
  }
  Held.prototype = Real.prototype
  Object.assign(Held, { CONNECTING: 0, OPEN: 1, CLOSING: 2, CLOSED: 3 })
  window.WebSocket = Held
  const send = Real.prototype.send
  Real.prototype.send = function (raw) { try { window.g4iMotion.requests.push(JSON.parse(raw).name) } catch {} return send.call(this, raw) }
}`

async function main () {
  const output = path.resolve('temp/g4i-motion-visual')
  await fs.mkdir(output, { recursive: true })
  process.env.ERIDION_VISUAL_G4A = '1'
  process.env.ERIDION_VISUAL_G4F_LANDING = '1'
  const host = await fixture('G2E', '', path.resolve('tests/testdata/g2e'))
  const b = await browser(output, { motion: true })
  const c = b.client
  const report = { scope: 'Canonical terminal, main display, synthetic journal', external: [], errors: [], startup: {}, transitions: {}, layouts: [] }
  const evaluate = async expression => {
    const r = await c.call('Runtime.evaluate', { expression, returnByValue: true, awaitPromise: true })
    if (r.exceptionDetails) throw Error(r.exceptionDetails.exception?.description || r.exceptionDetails.text)
    return r.result.value
  }
  const wait = (expression, timeout) => waitFor(() => evaluate(expression), timeout)
  const shot = async name => {
    await evaluate('document.fonts.ready.then(() => true)')
    const { data } = await c.call('Page.captureScreenshot', { format: 'png' })
    await fs.writeFile(path.join(output, name + '.png'), Buffer.from(data, 'base64'))
  }
  const phase = 'document.documentElement.dataset.eridionStartup'
  const transitions = 'Number(document.documentElement.dataset.eridionTransitions || 0)'
  const overlays = 'document.querySelectorAll(".eridion-transition").length'
  const startupGone = () => wait(phase + ' === "gone" && !document.querySelector(".eridion-startup")', 30000)
  const push = route => evaluate('window.next.router.push(' + JSON.stringify(route) + ').then(() => true)')
  try {
    c.on(event => {
      if (event.method === 'Runtime.exceptionThrown') report.errors.push(event.params.exceptionDetails.exception?.description || event.params.exceptionDetails.text)
      if (event.method === 'Fetch.requestPaused') {
        const { requestId, request } = event.params
        const local = request.url.startsWith(host.url + '/') || /^(data|blob):/.test(request.url)
        if (!local) report.external.push(request.url)
        c.call(local ? 'Fetch.continueRequest' : 'Fetch.failRequest', local ? { requestId } : { requestId, errorReason: 'BlockedByClient' }).catch(() => {})
      }
    })
    await c.call('Fetch.enable', { patterns: [{ urlPattern: '*' }] })
    await c.call('Page.addScriptToEvaluateOnNewDocument', { source: observer })
    await c.call('Emulation.setDeviceMetricsOverride', { width: 1366, height: 768, deviceScaleFactor: 1, mobile: false })
    // The runner's own preference (the Windows runner reports reduced
    // motion) is replaced: motion everywhere except step 9.
    const motionPreference = value => c.call('Emulation.setEmulatedMedia', { features: [{ name: 'prefers-reduced-motion', value }] })
    await motionPreference('no-preference')

    // 1. A freshly loaded terminal document: INITIALIZING for at least 2 s
    // with the header and content hidden, then SUCCESS with the verified
    // commander for 1.5 s, then the terminal.
    await c.call('Page.navigate', { url: host.url + '/ship/status' })
    await wait('!!document.querySelector(".eridion-startup .eridion-loader")')
    assert.equal(await evaluate('document.querySelector(".eridion-startup__status").textContent'), 'Initializing')
    assert.equal(await evaluate('document.querySelector(".eridion-startup__title").innerText.replace(/\\s+/g, " ").trim()'), 'ERIDION TERMINAL')
    const covered = await evaluate('(() => { const header = document.querySelector("header"); if (!header) return true; const r = header.getBoundingClientRect(); const top = document.elementFromPoint(r.left + r.width / 2, r.top + Math.min(r.height, 60) / 2); return !!top?.closest(".eridion-startup") })()')
    assert.equal(covered, true, 'the header is hidden during the startup presentation')
    assert.equal(await evaluate('getComputedStyle(document.querySelector(".eridion-startup .eridion-loader__part")).animationName'), 'loader__arrow-blink', 'the existing emblem animation')
    await shot('startup-initializing')
    await wait(phase + ' === "success"', 15000)
    assert.equal(await evaluate('document.querySelector(".eridion-startup__status").textContent'), 'Success')
    const greeting = await evaluate('document.querySelector(".eridion-startup__greeting").innerText')
    assert.match(greeting, /Welcome back, Commander/)
    assert.match(greeting, /PRIVATE_SYNTHETIC/i)
    assert.equal(await evaluate('getComputedStyle(document.querySelector(".eridion-startup .eridion-loader__part")).animationName'), 'none', 'illuminated, not blinking')
    await shot('startup-success')
    await startupGone()
    const phases = await evaluate('window.g4iMotion.phases')
    const at = name => phases.find(p => p.phase === name)?.t
    report.startup.phases = phases
    assert.ok(at('success') >= 2000, 'SUCCESS before the minimum: ' + JSON.stringify(phases))
    assert.ok(at('done') - at('success') >= 1400, 'welcome shorter than 1.5 s: ' + JSON.stringify(phases))
    assert.equal(await evaluate('!!document.querySelector("header") && getComputedStyle(document.querySelector("header")).visibility !== "hidden"'), true)
    await shot('terminal-after-startup')

    // 2. Manual navigation: one cycle over the new page content; the header
    // and navigation stay visible and usable; it never takes input.
    const before = await evaluate(transitions)
    await evaluate('document.querySelector("#primaryNavigation button[data-primary-navigation=\'3\']").click()')
    await wait(overlays + ' === 1')
    const geometry = await evaluate('(() => { const o = document.querySelector(".eridion-transition").getBoundingClientRect(); const m = document.querySelector(".layout__main")?.getBoundingClientRect(); const n = document.querySelector("#primaryNavigation")?.getBoundingClientRect(); return { top: o.top, mainTop: m?.top, navBottom: n?.bottom, pointer: getComputedStyle(document.querySelector(".eridion-transition")).pointerEvents } })()')
    report.transitions.geometry = geometry
    assert.ok(geometry.top >= geometry.navBottom - 1, 'the navigation stays visible: ' + JSON.stringify(geometry))
    assert.equal(geometry.pointer, 'none')
    await delay(350)
    await shot('transition-manual')
    await wait(overlays + ' === 0', 3000)
    await delay(1200)
    assert.equal(await evaluate(transitions), before + 1, 'exactly one transition per page change')
    report.transitions.manual = true

    // 3. The same page again: no transition.
    const samePage = await evaluate(transitions)
    await push(await evaluate('location.pathname'))
    await delay(600)
    assert.equal(await evaluate(transitions), samePage)
    assert.equal(await evaluate(overlays), 0)

    // 4. Automatic page changes (the Galaxy Map flight switch and the
    // exploration switch use the same router): one transition each.
    const auto = await evaluate(transitions)
    await push('/nav/galaxy')
    await wait(overlays + ' === 1')
    await delay(300)
    await shot('transition-galaxy-map')
    await wait(overlays + ' === 0', 3000)
    assert.equal(await evaluate(transitions), auto + 1)
    report.transitions.automatic = true

    // 5. Rapid changes: the newest replaces the running cycle; never two
    // overlays, nothing queued, gone one cycle after the last change.
    const rapid = await evaluate(transitions)
    const most = await evaluate(`(async () => {
      let most = 0
      const sample = setInterval(() => { most = Math.max(most, document.querySelectorAll('.eridion-transition').length) }, 10)
      for (const route of ['/ship/status', '/ship/modules', '/nav/route']) { await window.next.router.push(route); await new Promise(r => setTimeout(r, 120)) }
      const last = performance.now()
      while (document.querySelector('.eridion-transition') && performance.now() - last < 3000) await new Promise(r => setTimeout(r, 20))
      clearInterval(sample)
      return { most, cleared: performance.now() - last }
    })()`)
    report.transitions.rapid = most
    assert.equal(most.most, 1, 'one overlay at a time')
    assert.ok(most.cleared <= 1300, 'gone one cycle after the last change: ' + most.cleared)
    assert.equal(await evaluate(transitions), rapid + 3)

    // 6. LandingPad assistance is never covered by a transition.
    host.child.stdin.write('g4f-landing-starport\n')
    await wait('!!document.querySelector("[data-landing-pad-layout]")')
    await push('/ship/modules')
    await wait(overlays + ' === 1')
    const landing = await evaluate('(() => { const r = document.querySelector("[data-landing-pad-layout]").getBoundingClientRect(); const top = document.elementFromPoint(r.left + r.width / 2, r.top + r.height / 2); return !!top?.closest("[data-landing-pad-layout]") })()')
    assert.equal(landing, true, 'the LandingPad assistance stays on top')
    await shot('transition-under-landing-pad')
    host.child.stdin.write('g4f-landing-cancel\n')
    await wait('!document.querySelector("[data-landing-pad-layout]")')
    await wait(overlays + ' === 0', 3000)

    // 7. A transient reconnect never replays the startup presentation.
    await evaluate('window.g4iMotion.sockets.forEach(s => s.close())')
    await delay(7000)
    assert.equal(await evaluate('!!document.querySelector(".eridion-startup")'), false)
    assert.equal(await evaluate(phase), 'gone')
    report.startup.reconnectReplayed = false

    // 8. Host unavailable: the looping emblem and "Waiting for host", never
    // SUCCESS; once the host answers, SUCCESS and the welcome.
    await evaluate('sessionStorage.setItem("g4i-motion-hold", "1")')
    await c.call('Page.reload', {})
    await wait(phase + ' === "waiting"', 15000)
    await delay(2500)
    assert.equal(await evaluate(phase), 'waiting')
    assert.equal(await evaluate('document.querySelector(".eridion-startup__status").textContent'), 'Waiting for host')
    assert.equal(await evaluate('document.querySelector(".eridion-startup__greeting").innerText.trim()'), '', 'no welcome without the host')
    await shot('startup-waiting-for-host')
    const released = await evaluate('(sessionStorage.removeItem("g4i-motion-hold"), performance.now())')
    await wait(phase + ' === "success"', 20000)
    assert.ok((await evaluate('window.g4iMotion.phases')).find(p => p.phase === 'success').t > released, 'SUCCESS only after the host answered')
    assert.match(await evaluate('document.querySelector(".eridion-startup__greeting").innerText'), /PRIVATE_SYNTHETIC/i)
    await startupGone()
    report.startup.unavailableHost = true

    // 9. Reduced motion: still emblem, no transition.
    await motionPreference('reduce')
    await c.call('Page.reload', {})
    await wait('!!document.querySelector(".eridion-startup .eridion-loader__part")')
    assert.equal(await evaluate('getComputedStyle(document.querySelector(".eridion-startup .eridion-loader__part")).animationName'), 'none')
    await startupGone()
    const reduced = await evaluate(transitions)
    await push('/ship/status')
    await delay(600)
    assert.equal(await evaluate(transitions), reduced)
    assert.equal(await evaluate(overlays), 0)
    await motionPreference('no-preference')
    report.reducedMotion = true

    // 10. Display sizes, including small touch displays: the presentation
    // fits without scrolling, and the transition stays over the content.
    for (const [name, width, height, mobile] of [['desktop', 1920, 1080, false], ['laptop', 1366, 768, false], ['touch', 820, 1180, true], ['compact', 680, 580, true], ['phone', 390, 760, true]]) {
      await c.call('Emulation.setDeviceMetricsOverride', { width, height, deviceScaleFactor: 1, mobile })
      await c.call('Page.reload', {})
      await wait(phase + ' === "success"', 15000)
      const fit = await evaluate('(() => { const r = document.querySelector(".eridion-startup__content").getBoundingClientRect(); const e = document.querySelector(".eridion-startup__emblem").getBoundingClientRect(); return { inside: r.top >= 0 && r.left >= 0 && r.right <= innerWidth + 1 && r.bottom <= innerHeight + 1, emblem: Math.round(e.width), overflowX: document.documentElement.scrollWidth > innerWidth + 1 } })()')
      report.layouts.push({ name, width, height, ...fit })
      assert.equal(fit.inside, true, name + ': ' + JSON.stringify(fit))
      assert.equal(fit.overflowX, false, name)
      await shot('startup-' + name)
      await startupGone()
      await push((await evaluate('location.pathname')) === '/ship/modules' ? '/nav/route' : '/ship/modules')
      await wait(overlays + ' === 1')
      await delay(300)
      await shot('transition-' + name)
      await wait(overlays + ' === 0', 3000)
    }

    // 11. 15 December (physical finding): entering Engineering or Navigation
    // from another tab showed the emblem higher, then lower. The emblem's
    // rendered rectangle is measured on every frame: one emblem, at the
    // centre of the content area, one size, at least one cycle, and no gap
    // while a page needs more loading time. First visits pass through the
    // section stubs (/eng, /nav); remembered subpages go directly.
    report.positions = []
    const settled = () => wait('!document.querySelector(".eridion-transition") && (!document.getElementById("loader") || Number(getComputedStyle(document.getElementById("loader")).opacity) < 0.05)', 15000)
    const tab = n => 'document.querySelector(\'#primaryNavigation button[data-primary-navigation="' + n + '"]\').click()'
    const trace = async (label, n, held = 0) => {
      await settled()
      await evaluate('window.g4iMotion.delayMs = ' + held)
      const result = await evaluate('(' + tracer + ')(() => ' + tab(n) + ', ' + (held + 1800) + ')')
      await evaluate('window.g4iMotion.delayMs = 0')
      await settled()
      const { summary, failures } = analyse(result, await evaluate(contentCentre))
      report.positions.push({ label, held, path: await evaluate('location.pathname'), ...summary, failures, frames: result.frames })
      return failures
    }
    const failures = []
    for (const [size, width, height, mobile] of [['laptop', 1366, 768, false], ['touch', 820, 1180, true], ['compact', 680, 580, true]]) {
      await c.call('Emulation.setDeviceMetricsOverride', { width, height, deviceScaleFactor: 1, mobile })
      // Changed on 16 December by maintainer requirement: remembered subpages
      // are kept per display in its preferences (formerly sessionStorage),
      // so they are cleared there; the storage event refreshes the page's copy.
      await evaluate('(() => { const k = "eridion:display:" + (sessionStorage.getItem("eridion:display-slot") || "1") + ":prefs"; const p = JSON.parse(localStorage.getItem(k) || "{}"); p.pages = {}; localStorage.setItem(k, JSON.stringify(p)); window.dispatchEvent(new StorageEvent("storage", { key: k })) })()')
      await push('/ship/status')
      failures.push(...(await trace(size + ' Engineering from Ship, first visit', 8)).map(f => size + ' Engineering first: ' + f))
      failures.push(...(await trace(size + ' Navigation from Engineering, first visit', 3)).map(f => size + ' Navigation first: ' + f))
      if (size !== 'laptop') continue
      await push('/eng/engineers')
      failures.push(...(await trace(size + ' Navigation, remembered subpage', 3)).map(f => size + ' Navigation remembered: ' + f))
      failures.push(...(await trace(size + ' Engineering, remembered subpage', 8)).map(f => size + ' Engineering remembered: ' + f))
      failures.push(...(await trace(size + ' Navigation, delayed data', 3, 1500)).map(f => size + ' Navigation delayed: ' + f))
      failures.push(...(await trace(size + ' Engineering, delayed data', 8, 1500)).map(f => size + ' Engineering delayed: ' + f))
    }
    report.positionFailures = failures
    assert.deepEqual(failures, [], 'the emblem moved, doubled or resized during a page change')

    // The motion adds no network request: everything stays on the host.
    assert.deepEqual(report.external, [])
    assert.deepEqual(report.errors, [])
    report.passed = true
  } finally {
    if (!report.passed) {
      report.failure = await evaluate('({ url: location.pathname, phase: document.documentElement.dataset.eridionStartup, phases: window.g4iMotion?.phases, text: document.body?.innerText.slice(0, 1500) })').catch(() => null)
      await shot('failure').catch(() => {})
    }
    await fs.writeFile(path.join(output, 'report.json'), JSON.stringify(report, null, 2))
    await Promise.allSettled([host.stop(), b.stop()])
  }
  console.log(JSON.stringify({ passed: report.passed, startup: report.startup, transitions: report.transitions, layouts: report.layouts }))
}

if (require.main === module) main().catch(error => { console.error(error); process.exitCode = 1 })
