const assert = require('node:assert/strict')
const fs = require('node:fs/promises')
const path = require('node:path')
const { browser, cdp, delay, fixture, waitFor } = require('./g2d-visual.cjs')

// 16 December: per-display Terminal Notifications with the insufficient-fuel
// warning, the status bar Notifications button, and Visible tabs, on the
// canonical terminal with synthetic journals and Status only. Two terminal
// windows of one browser profile (shared localStorage) are configured
// independently.
async function main () {
  const output = path.resolve('temp/g4j-display-visual')
  await fs.mkdir(output, { recursive: true })
  process.env.ERIDION_VISUAL_G4A = '1'
  process.env.ERIDION_VISUAL_G4F_LANDING = '1'
  process.env.ERIDION_VISUAL_G4J = '1'
  const host = await fixture('G2E', '', path.resolve('tests/testdata/g2e'))
  const b = await browser(output)
  const report = { scope: 'Canonical terminal, synthetic journal and Status; two windows of one browser profile', errors: [], steps: [] }
  const command = name => host.child.stdin.write(name + '\n')
  const pages = []

  async function attach (client) {
    const page = { client }
    client.on(event => {
      if (event.method === 'Runtime.exceptionThrown') report.errors.push(event.params.exceptionDetails.exception?.description || event.params.exceptionDetails.text)
    })
    page.evaluate = async expression => {
      const r = await client.call('Runtime.evaluate', { expression, returnByValue: true, awaitPromise: true })
      if (r.exceptionDetails) throw Error(r.exceptionDetails.exception?.description || r.exceptionDetails.text)
      return r.result.value
    }
    page.wait = (expression, what, timeout = 15000) => waitFor(() => page.evaluate(expression).catch(() => false), timeout).catch(async error => {
      report.timeout = {
        what,
        page: await page.evaluate('({ href: location.href, tabs: document.querySelectorAll("#primaryNavigation button").length, loader: document.getElementById("loader") ? getComputedStyle(document.getElementById("loader")).opacity : null, readyState: document.readyState, text: document.body?.innerText.slice(0, 300) })').catch(e => e.message)
      }
      await page.shot('failure-timeout').catch(() => {})
      throw Error('Timed out: ' + what + ' (' + error.message + ')')
    })
    // Two windows share the browser: the one acted on is brought to the
    // front, since a background tab pauses its CSS transitions.
    page.front = () => client.call('Page.bringToFront').catch(() => {})
    page.shot = async name => {
      await page.front()
      const pic = await client.call('Page.captureScreenshot', { format: 'png', captureBeyondViewport: false })
      await fs.writeFile(path.join(output, name + '.png'), Buffer.from(pic.data, 'base64'))
    }
    page.size = (width, height, mobile = false) => client.call('Emulation.setDeviceMetricsOverride', { width, height, deviceScaleFactor: 1, mobile })
    page.visit = async (pathname, expect = pathname) => {
      await page.front()
      await client.call('Page.navigate', { url: host.url + pathname })
      await page.wait(`location.pathname.startsWith(${JSON.stringify(expect)}) && document.readyState === 'complete' && !!document.querySelector('#primaryNavigation') && (!document.getElementById('loader') || Number(getComputedStyle(document.getElementById('loader')).opacity) < .05)`, 'page ' + pathname)
      await delay(300)
    }
    pages.push(page)
    return page
  }

  // A further window of the same browser profile.
  async function open () {
    const target = await (await fetch(`http://127.0.0.1:${b.port}/json/new?about:blank`, { method: 'PUT' })).json()
    const client = cdp(target.webSocketDebuggerUrl)
    await client.ready
    await client.call('Page.enable')
    await client.call('Page.addScriptToEvaluateOnNewDocument', { source: 'window.ERIDION_AUTOMATION_NO_MOTION = true' })
    await client.call('Runtime.enable')
    const page = await attach(client)
    page.id = target.id
    return page
  }
  async function close (page) {
    await page.evaluate('location.href = "about:blank"').catch(() => {})
    await delay(300)
    await fetch(`http://127.0.0.1:${b.port}/json/close/${page.id}`).catch(() => {})
    page.client.socket.close()
    pages.splice(pages.indexOf(page), 1)
  }

  const fuel = 'document.querySelector(".g4j-fuel")'
  const notificationsButton = 'document.querySelector(\'header [aria-label="Notifications"]\')'
  const navButtons = 'Array.from(document.querySelectorAll("#primaryNavigation button"))'
  const navNames = navButtons + '.map(b => b.dataset.section)'
  // A display RPC from the page's origin (the page's own session).
  const pageRpc = (page, name) => page.evaluate(`new Promise(resolve => { const w = new WebSocket(location.origin.replace('http:', 'ws:') + '/?compat=g4a'); const t = setTimeout(() => resolve(null), 5000); w.onopen = () => w.send(JSON.stringify({ requestId: 'r', name: ${JSON.stringify(name)}, message: {} })); w.onmessage = e => { const r = JSON.parse(e.data); if (r.requestId === 'r') { clearTimeout(t); w.close(); resolve(r.message ?? null) } } })`)
  // Ship › Status as shown: the current jump range and the fuel figure.
  const shipShown = page => page.evaluate('({ range: Number(document.querySelector("[data-current-jump-range]")?.dataset.currentJumpRange), fuel: (document.querySelector(".ship-panel")?.textContent.match(/Fuel [0-9.]+\\/[0-9.]+ T/) || [])[0] })')
  const step = name => report.steps.push(name)
  const settingsPanel = async (page, index) => {
    await page.front()
    if (!await page.evaluate('getComputedStyle(document.querySelector(".modal-dialog")).visibility === "visible"')) {
      await page.evaluate('document.querySelector(\'header [data-tooltip="Settings"]\').click()')
      await page.wait('getComputedStyle(document.querySelector(".modal-dialog")).visibility === "visible"', 'settings open')
    }
    await page.evaluate(`document.querySelectorAll(".modal-dialog__navigation button")[${index}].click()`)
    await delay(200)
  }
  const closeSettings = page => page.evaluate('Array.from(document.querySelectorAll(".modal-dialog__footer button")).find(b => b.textContent.trim() === "Close").click()')
  const tabBox = (page, section) => `document.querySelector('[data-g4j-visible-tabs] input[name="tab${section.replaceAll('/', '-')}"]')`
  // Hiding the current tab navigates; the next change waits until that
  // navigation has settled (the current section is a visible tab again). A
  // click lost during a page transition is repeated once and recorded.
  const setTab = async (page, section, on) => {
    const box = tabBox(page, section)
    const settled = '!!document.querySelector("#primaryNavigation button.button--active") || !location.pathname.match(/^\\/(cmdr|ship|nav|exploration|trade|mining|missions|eng|media)(\\/|$)/)'
    await page.wait(settled, 'navigation settled before ' + section)
    if (await page.evaluate(box + '.checked') !== on) await page.evaluate(box + '.click()')
    const done = await waitFor(() => page.evaluate(box + '.checked === ' + on).catch(() => false), 3000).catch(() => false)
    if (!done) {
      ;(report.repeatedClicks ||= []).push(section)
      if (await page.evaluate(box + '.checked') !== on) await page.evaluate(box + '.click()')
    }
    await page.wait(box + '.checked === ' + on, 'tab ' + section + ' ' + on)
    await page.wait(settled, 'navigation settled after ' + section)
  }

  try {
    const a = await attach(b.client)
    await a.client.call('Page.addScriptToEvaluateOnNewDocument', { source: 'window.ERIDION_AUTOMATION_NO_MOTION = true' })
    await a.size(1366, 768)
    await a.visit('/ship/status')
    assert.equal(await a.evaluate('sessionStorage.getItem("eridion:display-slot")'), '1')

    // The status bar Notifications button is back, on by default; COVAS
    // audio stays out of the status bar.
    await a.wait(`${notificationsButton}?.offsetParent && ${notificationsButton}.getAttribute('aria-pressed') === 'true'`, 'notifications button')
    assert.equal(await a.evaluate('[...document.querySelectorAll("header [data-tooltip]")].filter(b => b.offsetParent).some(b => /COVAS/.test(b.dataset.tooltip))'), false, 'COVAS audio is not in the status bar')
    step('notifications button restored')

    // Enough fuel, with and without cargo: no warning.
    command('g4j-fuel-16.4-7')
    await delay(2500)
    assert.equal(await a.evaluate('!' + fuel), true, 'no warning with enough fuel')
    command('g4j-fuel-16.4-60')
    await delay(2500)
    assert.equal(await a.evaluate('!' + fuel), true, 'cargo alone never warns')
    step('no false warning with cargo')

    // 17 December: the fuel reserve warnings (main tank share of the fitted
    // 32 t tank). 8 t is 25 %: the low reserve warning, nothing else.
    const kind = `${fuel}?.dataset.fuelKind`
    const reserveShown = () => a.evaluate(`(() => { const s = ${fuel}; return { kind: s.dataset.fuelKind, title: s.querySelector('h1').textContent, percent: s.querySelector('.g4j-fuel__percent')?.textContent, tonnes: s.querySelector('[data-fuel-tonnes]')?.textContent, hint: s.querySelector('.g4j-fuel__hint').textContent, extra: s.querySelector('.g4j-fuel__extra')?.textContent || '', border: getComputedStyle(s).borderTopColor, gauge: s.querySelector('.g4j-fuel__tank span')?.style.width } })()`)
    command('g4j-fuel-8-7')
    await a.wait(`${kind} === 'low'`, 'the 25 % warning')
    report.reserveLow = await reserveShown()
    assert.deepEqual([report.reserveLow.title.toUpperCase(), report.reserveLow.percent, report.reserveLow.tonnes, report.reserveLow.hint, report.reserveLow.extra, report.reserveLow.gauge], ['LOW FUEL RESERVES', '25%', '8.00 / 32.00 t', 'Refuel at the next opportunity.', '', '25%'])
    await delay(800)
    await a.shot('fuel-reserve-25')
    // 2 t is 6 %: the critical warning first, in the danger colour, with the
    // insufficient-fuel condition named.
    command('g4j-fuel-2-7')
    await a.wait(`${kind} === 'critical'`, 'the 10 % warning')
    report.reserveCritical = await reserveShown()
    assert.deepEqual([report.reserveCritical.title.toUpperCase(), report.reserveCritical.percent, report.reserveCritical.tonnes, report.reserveCritical.hint, report.reserveCritical.extra], ['CRITICAL FUEL', '6%', '2.00 / 32.00 t', 'Refuel as soon as possible.', 'Insufficient fuel for a full jump.'])
    assert.equal(report.reserveCritical.border, 'rgb(252, 72, 72)', 'the danger colour')
    await delay(800)
    await a.shot('fuel-reserve-10')
    step('fuel reserve warnings')

    // 4 t is 12.5 %: the critical warning has ended (its margin is two
    // points); insufficient fuel for a full jump (5 t) comes before 25 %.
    command('g4j-fuel-4-7')
    await a.wait(`${kind} === 'jump'`, 'fuel warning').catch(async error => {
      report.diagnostics = {
        marker: await a.evaluate('(() => { const m = document.querySelector("[data-fuel-warning-state]"); return m ? { state: m.dataset.fuelWarningState, reason: m.dataset.fuelWarningReason } : null })()').catch(e => e.message),
        host: await a.evaluate('new Promise(resolve => { const w = new WebSocket(location.origin.replace("http:", "ws:") + "/?compat=g4a"); const t = setTimeout(() => resolve("timeout"), 5000); w.onopen = () => w.send(JSON.stringify({ requestId: "d", name: "getGoFuelWarning", message: {} })); w.onmessage = e => { const r = JSON.parse(e.data); if (r.requestId === "d") { clearTimeout(t); w.close(); resolve(r) } } })').catch(e => e.message)
      }
      await a.shot('failure-fuel-warning')
      throw error
    })
    const shown = await a.evaluate(`(() => { const s = ${fuel}; const r = s.getBoundingClientRect(); const header = document.querySelector('header').getBoundingClientRect(); const nav = document.querySelector('#primaryNavigation button:not([disabled])').getBoundingClientRect(); const hit = document.elementFromPoint(nav.left + nav.width / 2, nav.top + nav.height / 2); return {
      title: s.querySelector('h1').textContent, current: Number(s.querySelector('[data-fuel-current]').dataset.fuelCurrent), full: Number(s.querySelector('[data-fuel-full]').dataset.fuelFull),
      share: Number(s.querySelector('[data-fuel-share]').dataset.fuelShare), tonnes: s.querySelector('[data-fuel-tonnes]')?.textContent, hint: s.querySelector('.g4j-fuel__hint').textContent,
      layerTop: s.parentElement.getBoundingClientRect().top, headerBottom: header.bottom, navUsable: !!hit?.closest('#primaryNavigation'), episode: s.dataset.fuelEpisode, inViewport: r.top >= 0 && r.bottom <= innerHeight } })()`)
    assert.equal(shown.title.toUpperCase(), 'INSUFFICIENT FUEL')
    assert.ok(shown.current > 0 && shown.current < shown.full, 'available range below the range with sufficient fuel: ' + JSON.stringify(shown))
    assert.ok(Math.abs(shown.share - shown.current / shown.full * 100) < 0.2, 'the bar is the ratio of the two ranges')
    assert.equal(shown.tonnes, '4.00 / 5.00 t')
    assert.equal(shown.hint, 'Refuel to restore full jump capability.')
    assert.ok(shown.layerTop >= shown.headerBottom - 1 && shown.navUsable && shown.inViewport, 'the header and navigation stay usable: ' + JSON.stringify(shown))
    report.fuel = shown
    await delay(800) // the warning's arrival animation (0.22 s) has ended
    await a.shot('fuel-warning')
    step('fuel warning shown')

    // 17 December (review correction): Ship › Status shows the same live
    // evidence as the warning: its fuel and current jump range follow each
    // Status together.
    await a.wait(`Number(document.querySelector('[data-current-jump-range]')?.dataset.currentJumpRange) === ${shown.current}`, 'Ship Status range equals the warning\'s')
    report.shipWhileLow = await shipShown(a)
    assert.match(report.shipWhileLow.fuel || '', /Fuel 4\/32/, 'fuel shown with the range: ' + JSON.stringify(report.shipWhileLow))
    step('Ship Status consistent with the warning')

    // Status updates during the condition keep it without reopening it.
    command('g4j-fuel-4.2-7')
    await a.wait(`${fuel}?.querySelector('[data-fuel-tonnes]')?.textContent.startsWith('4.20')`, 'updated values')
    assert.equal(await a.evaluate(fuel + '.dataset.fuelEpisode'), shown.episode)

    // LandingPad has priority: the fuel warning waits and returns afterwards.
    command('g4f-landing-ray')
    await a.wait('!!document.querySelector("[data-landing-pad-layout]")', 'landing pad')
    assert.equal(await a.evaluate('!' + fuel), true, 'the fuel warning never covers LandingPad')
    await delay(1500) // the LandingPad overlay has faded in
    await a.shot('fuel-warning-landing-pad-priority')
    await a.evaluate('Array.from(document.querySelectorAll("[data-landing-pad-layout] button")).find(b => b.textContent.trim() === "Dismiss").click()')
    await a.wait('!document.querySelector("[data-landing-pad-layout]") && !!' + fuel, 'fuel warning after LandingPad')
    command('g4f-landing-cancel')
    step('LandingPad priority')

    // Dismiss: not reopened by further Status updates, nor after a reload;
    // the 25 % warning active at the same time is not stacked after it.
    await a.evaluate(fuel + '.querySelector(".g4j-fuel__dismiss").click()')
    await a.wait('!' + fuel, 'dismissed')
    command('g4j-fuel-4.4-7')
    await delay(2500)
    assert.equal(await a.evaluate('!' + fuel), true, 'a Status update does not reopen a dismissed warning')
    await a.visit('/ship/status')
    await delay(1500)
    assert.equal(await a.evaluate('!' + fuel), true, 'a reload keeps the dismissal for this occurrence')
    step('dismiss persists')

    // Refuel clears; low again re-arms.
    command('g4j-fuel-32-7')
    await delay(2500)
    // Refuelled: Ship Status and Spansh's current range agree (Spansh's is
    // rounded down to 0.01 LY).
    await a.wait('/Fuel 32\\/32/.test(document.querySelector(".ship-panel")?.textContent || "")', 'refuelled fuel shown')
    const refuelled = await shipShown(a)
    const plan = await pageRpc(a, 'getGoSpanshPlan')
    report.refuelled = { ship: refuelled, spansh: plan?.currentRange }
    assert.ok(Number.isFinite(refuelled.range) && plan?.currentRange <= refuelled.range && refuelled.range - plan.currentRange < 0.011, 'Ship Status and Spansh: ' + JSON.stringify(report.refuelled))
    assert.ok(refuelled.range < shown.full, 'a full tank is heavier than the fuel for one jump')
    step('Ship Status consistent with Spansh after refuelling')

    // 1.0.2: a neutron star's charge multiplies the shown range once and is
    // named beside it; Spansh still receives the ordinary range; the range
    // returns to normal when the jump arrives.
    const jumpRange = () => a.evaluate('(() => { const v = document.querySelector("[data-current-jump-range]"); return { range: Number(v.dataset.currentJumpRange), text: v.textContent, charge: v.dataset.jumpCharge, label: v.previousElementSibling.textContent, title: v.title } })()')
    const before = await jumpRange()
    assert.deepEqual([before.charge, before.label.toUpperCase(), before.range], ['', 'JUMP RANGE', refuelled.range])
    command('g4j-charge')
    await a.wait('document.querySelector("[data-current-jump-range]")?.dataset.jumpCharge === "neutron"', 'the charged jump range')
    const supercharged = await jumpRange()
    const chargedPlan = await pageRpc(a, 'getGoSpanshPlan')
    report.supercharged = { before, charged: supercharged, spansh: chargedPlan?.currentRange }
    assert.ok(Math.abs(supercharged.range - before.range * 4) < 0.05, 'four times the ordinary range: ' + JSON.stringify(report.supercharged))
    assert.equal(supercharged.text.trim(), supercharged.range.toFixed(2) + ' Ly')
    assert.equal(supercharged.label.toUpperCase(), 'JUMP RANGE ×4')
    assert.ok(supercharged.title.includes('at a neutron star') && supercharged.title.includes('Without the charge ' + before.range.toFixed(2) + ' Ly'), supercharged.title)
    assert.equal(chargedPlan?.currentRange, plan.currentRange, 'Spansh receives the ordinary range')
    await a.shot('ship-status-supercharged')
    command('arrival')
    await a.wait('document.querySelector("[data-current-jump-range]")?.dataset.jumpCharge === ""', 'the charge is used by the jump')
    assert.deepEqual(await jumpRange(), before, 'the ordinary range after the jump')
    step('supercharged jump range')

    // 17 December: Ship › Status shows the ship's own name and identifier,
    // no Total mass or Fuel reservoir, and the verified HUD mode, live.
    const shipPage = await a.evaluate('({ heading: document.querySelector("[data-ship-heading]")?.textContent, sub: document.querySelector("[data-ship-subheading]")?.textContent.replace(/\\s+/g, " ").trim(), removed: /Total mass|Fuel reservoir/i.test(document.querySelector(".ship-panel")?.textContent || ""), unknown: /^Unknown/.test(document.querySelector("[data-ship-heading]")?.textContent || ""), mode: document.querySelector("[data-targeting-mode]")?.dataset.targetingMode, cells: Array.from(document.querySelectorAll(".ship-panel__ship-stats tbody tr")).map(r => r.children.length) })')
    report.shipPage = shipPage
    assert.deepEqual([shipPage.heading, shipPage.sub, shipPage.removed, shipPage.unknown, shipPage.mode], ['PRIVATE_CUSTOM_NAME', 'PRIVATE_IDENT Asp Explorer', false, false, 'combat'])
    command('g4j-fuel-32-7-analysis')
    await a.wait('document.querySelector("[data-targeting-mode]")?.dataset.targetingMode === "analysis"', 'Analysis mode')
    await delay(500)
    await a.shot('ship-status')
    command('g4j-fuel-32-7')
    await a.wait('document.querySelector("[data-targeting-mode]")?.dataset.targetingMode === "combat"', 'Combat mode')
    step('Ship Status name, indicators and targeting mode')
    command('g4j-fuel-4.5-7')
    await a.wait(`${kind} === 'jump'`, 're-armed warning')
    assert.notEqual(await a.evaluate(fuel + '.dataset.fuelEpisode'), shown.episode)
    step('refuel and re-arm')

    // In the SRV the warning is suppressed; back in the ship it returns.
    command('g4j-srv')
    await a.wait('!' + fuel, 'SRV suppresses')
    command('g4j-fuel-4.5-7')
    await a.wait('!!' + fuel, 'back in the ship')
    step('SRV suppression')

    // The Notifications button is the master switch: off hides, on shows.
    await a.evaluate(notificationsButton + '.click()')
    await a.wait(`!${fuel} && ${notificationsButton}.getAttribute('aria-pressed') === 'false'`, 'master off')
    await a.shot('notifications-off-header')
    await a.evaluate(notificationsButton + '.click()')
    await a.wait('!!' + fuel, 'master on re-evaluates')
    step('master switch')

    // Terminal Settings › Notifications: three independent fuel types.
    await settingsPanel(a, 1)
    await a.wait('!!document.querySelector("[data-g4j-notification-settings]")', 'notifications page')
    assert.equal(await a.evaluate('!' + fuel), true, 'the warning waits while Settings is open')
    const box = name => 'document.querySelector("[data-g4j-notification-settings] input[name=notification-' + name + ']")'
    assert.deepEqual(await a.evaluate(`[${box('low')}.checked, ${box('critical')}.checked, ${box('fuel')}.checked]`), [true, true, true])
    assert.match(await a.evaluate('document.querySelector("[data-g4j-notification-settings]").innerText'), /Low fuel reserve — 25%[\s\S]*Critical fuel reserve — 10%[\s\S]*Insufficient fuel for a full jump/)
    await a.shot('notifications-settings')
    await a.evaluate(box('fuel') + '.click()')
    await closeSettings(a)
    await a.wait(`${kind} === 'low'`, 'with insufficient fuel switched off, the 25 % warning shows')
    await settingsPanel(a, 1)
    await a.evaluate(box('low') + '.click()')
    await closeSettings(a)
    await delay(800)
    assert.equal(await a.evaluate('!' + fuel), true, 'the fuel notifications switched off on this display')
    step('notification preference')

    // A second window of the same browser profile is its own display.
    const c = await open()
    await c.size(1366, 768)
    await c.visit('/ship/status')
    assert.equal(await c.evaluate('sessionStorage.getItem("eridion:display-slot")'), '2')
    await c.wait('!!' + fuel, 'the second display shows the warning (its own preferences)')
    assert.equal(await c.evaluate(navButtons + '.length'), 9)
    step('second display independent')

    // Visible tabs (Theme page) on the first display.
    await settingsPanel(a, 0)
    await a.wait('!!document.querySelector("[data-g4j-visible-tabs]")', 'visible tabs')
    const theme = await a.evaluate('(() => { const panel = document.querySelector("[data-g4j-visible-tabs]").closest(".modal-dialog__panel"); const colours = panel.querySelectorAll("input[type=color]"); return { afterColours: !!(colours[1].compareDocumentPosition(document.querySelector("[data-g4j-visible-tabs]")) & Node.DOCUMENT_POSITION_FOLLOWING), boxes: document.querySelectorAll("[data-g4j-visible-tabs] input").length } })()')
    assert.deepEqual(theme, { afterColours: true, boxes: 9 })
    for (const section of ['/trade', '/mining', '/missions', '/media']) await setTab(a, section, false)
    await a.wait(navButtons + '.length === 5', 'five tabs')
    await a.evaluate('document.querySelector("[data-g4j-visible-tabs]").scrollIntoView({ block: "center" })')
    await a.shot('visible-tabs-settings')
    await closeSettings(a)
    await delay(300)
    const layout = await a.evaluate(`(() => { const r = ${navButtons}.map(b => b.getBoundingClientRect()); const nav = document.querySelector('#primaryNavigation').getBoundingClientRect(); return { names: ${navNames}, widths: r.map(x => Math.round(x.width)), span: Math.round(r[r.length - 1].right - r[0].left), nav: Math.round(nav.width) } })()`)
    assert.deepEqual(layout.names, ['/cmdr', '/ship', '/nav', '/exploration', '/eng'], 'original order kept')
    assert.ok(Math.max(...layout.widths) - Math.min(...layout.widths) <= 2 && layout.span >= layout.nav - 2, 'remaining tabs share the width: ' + JSON.stringify(layout))
    await a.shot('customised-navigation')
    assert.equal(await c.evaluate(navButtons + '.length'), 9, 'the other display is unchanged')
    step('visible tabs layout')

    // Keyboard navigation counts visible tabs only.
    await a.evaluate('document.body.dispatchEvent(new KeyboardEvent("keydown", { key: "5", bubbles: true }))')
    await a.wait('location.pathname.startsWith("/eng")', 'key 5 opens the fifth visible tab')
    await a.evaluate('document.body.dispatchEvent(new KeyboardEvent("keydown", { key: "ArrowLeft", bubbles: true }))')
    await a.wait('location.pathname.startsWith("/exploration")', 'ArrowLeft opens the previous visible tab')
    await a.evaluate('document.body.dispatchEvent(new KeyboardEvent("keydown", { key: "ArrowRight", bubbles: true }))')
    await a.wait('location.pathname.startsWith("/eng")', 'ArrowRight')
    await a.evaluate('document.body.dispatchEvent(new KeyboardEvent("keydown", { key: "7", bubbles: true }))')
    await delay(500)
    assert.ok(await a.evaluate('location.pathname.startsWith("/eng")'), 'a missing tab number does nothing')
    step('keyboard navigation')

    // Hiding the active tab opens the first visible tab; a page reached in
    // a hidden section returns to the page shown before.
    await a.visit('/ship/status')
    await settingsPanel(a, 0)
    await setTab(a, '/ship', false)
    await closeSettings(a)
    await a.wait('location.pathname.startsWith("/cmdr")', 'first visible tab after hiding the active one')
    await a.visit('/nav/route')
    await a.evaluate('window.next.router.push("/trade/commodities").catch(() => {})')
    await delay(2000)
    await a.wait('location.pathname.startsWith("/nav/route")', 'stays on the page before a hidden section')
    step('hidden active tab')

    // The final visible tab cannot be hidden; Show all restores every tab.
    await settingsPanel(a, 0)
    for (const section of ['/cmdr', '/nav', '/exploration']) await setTab(a, section, false)
    assert.equal(await a.evaluate(tabBox(a, '/eng') + '.disabled'), true, 'the last visible tab stays')
    assert.equal(await a.evaluate(navButtons + '.length'), 1)
    await a.evaluate('Array.from(document.querySelectorAll("[data-g4j-visible-tabs] button")).find(b => b.textContent === "Show all").click()')
    await a.wait(navButtons + '.length === 9', 'show all')
    for (const section of ['/trade', '/mining', '/missions', '/media', '/eng']) await setTab(a, section, false)
    await closeSettings(a)
    step('last tab and show all')

    // Narrow touch display: four tabs use their full names and fit.
    await a.size(390, 844, true)
    await a.client.call('Emulation.setTouchEmulationEnabled', { enabled: true })
    await a.visit('/nav/route')
    const narrow = await a.evaluate(`({ full: ${navButtons}.every(b => getComputedStyle(b.querySelector('.hidden-small')).display !== 'none'), overflow: document.querySelector('#primaryNavigation').scrollWidth > document.querySelector('#primaryNavigation').clientWidth + 1, clipped: ${navButtons}.some(b => b.scrollWidth > b.clientWidth + 1) })`)
    assert.deepEqual(narrow, { full: true, overflow: false, clipped: false })
    await a.shot('customised-navigation-narrow')
    await a.size(1366, 768)
    await a.client.call('Emulation.setTouchEmulationEnabled', { enabled: false })
    step('narrow touch')

    // Second display: its own tabs, set separately.
    await settingsPanel(c, 0)
    await setTab(c, '/cmdr', false)
    await closeSettings(c)
    await c.wait(navButtons + '.length === 8', 'second display tabs')

    // Both windows closed and reopened: each display gets its own back.
    await a.visit('/exploration/system')
    const lastA = await a.evaluate('location.pathname')
    await close(c)
    await a.client.call('Page.navigate', { url: 'about:blank' })
    await delay(500)
    const a2 = await open()
    await a2.size(1366, 768)
    await a2.visit('/', '/')
    await a2.wait(`location.pathname === ${JSON.stringify(lastA)}`, 'the last page restored at the root')
    const c2 = await open()
    await c2.size(1366, 768)
    await c2.visit('/ship/status')
    const restored = {}
    for (const page of [a2, c2]) restored[await page.evaluate('sessionStorage.getItem("eridion:display-slot")')] = await page.evaluate(navNames)
    assert.deepEqual(restored['1'], ['/cmdr', '/ship', '/nav', '/exploration'], 'display 1 keeps its tabs')
    assert.equal(restored['2']?.length, 8, 'display 2 keeps its own tabs')
    assert.ok(!restored['2'].includes('/cmdr'))
    report.restored = restored
    step('persistence after reopening')

    // Damaged saved preferences recover to defaults.
    await a2.evaluate('localStorage.setItem("eridion:display:" + sessionStorage.getItem("eridion:display-slot") + ":prefs", "{damaged")')
    await a2.visit('/ship/status')
    assert.equal(await a2.evaluate(navButtons + '.length'), 9, 'damaged preferences show every tab')
    step('invalid preferences recovered')

    // 17 December (review correction): a named display keeps its identity
    // through navigation (which drops the query), reloads and reopening.
    const named = await open()
    await named.size(1366, 768)
    await named.visit('/ship/status?display=Bridge', '/ship/status')
    await settingsPanel(named, 0)
    await setTab(named, '/media', false)
    await closeSettings(named)
    await named.evaluate('Array.from(document.querySelectorAll("#primaryNavigation button")).find(b => b.dataset.section === "/nav").click()')
    await named.wait('location.pathname.startsWith("/nav") && new URLSearchParams(location.search).get("display") === "bridge"', 'the name stays in the address after navigation')
    await named.visit('/eng', '/eng') // an address without the name, in the same window
    await named.wait('new URLSearchParams(location.search).get("display") === "bridge"', 'the name restored after a reload without it')
    assert.equal(await named.evaluate(navButtons + '.length'), 8, 'the named display keeps its tabs')
    await close(named)
    const reopened = await open()
    await reopened.size(1366, 768)
    await reopened.visit('/ship/status?display=bridge', '/ship/status')
    assert.equal(await reopened.evaluate(navButtons + '.length'), 8, 'reopened from its address: the same display')
    assert.equal(await reopened.evaluate('sessionStorage.getItem("eridion:display-slot")'), null, 'a named display holds no slot')
    assert.equal(await a2.evaluate(navButtons + '.length'), 9, 'the numbered display is unchanged')
    step('named display persistence')

    // 19 December (maintainer report): Navigation › Route. The stop list
    // and its summary follow the measured header, content edges and summary
    // in every case; the original fixed offsets (top 11rem, left 5rem,
    // bottom 4.5rem) are reproduced on the same page for the before image.
    // A full tank, so no fuel notification covers the page.
    command('g4j-fuel-32-0')
    const route = await open()
    const geometry = `(() => {
      const list = document.querySelector('[data-g4j-route-list]')
      const summary = document.querySelector('[data-g4j-route-summary]')
      if (!list || !summary) return null
      const hr = list.previousElementSibling
      const box = e => { const r = e.getBoundingClientRect(); return { top: r.top, bottom: r.bottom, left: r.left, right: r.right } }
      const rows = list.querySelectorAll('tbody tr')
      const heading = document.querySelector('.navigation-panel__route-heading')
      let covered = false
      if (heading) { const h = heading.getBoundingClientRect(); const at = document.elementFromPoint(h.left + 4, h.top + h.height / 2); covered = !!at && list.contains(at) }
      return { mode: list.dataset.g4jRouteList, hr: hr && hr.tagName === 'HR' ? box(hr) : null, list: box(list), summary: box(summary), rows: rows.length, last: rows.length ? box(rows[rows.length - 1]) : null, scroll: list.scrollHeight > list.clientHeight, pageOverflow: document.documentElement.scrollWidth - innerWidth, covered }
    })()`
    const checkRoute = async (label, stops) => {
      await route.wait('document.querySelectorAll("[data-g4j-route-list] tbody tr").length === ' + stops, label + ': ' + stops + ' stops shown')
      await delay(200)
      const g = await route.evaluate(geometry)
      assert.ok(g && g.hr, label + ': layout measured')
      assert.ok(g.list.top >= g.hr.bottom - 1, label + ': the list starts below the header ' + JSON.stringify(g))
      assert.ok(g.list.left >= g.hr.left - 1 && g.list.right <= g.hr.right + 1, label + ': the list stays within the content edges')
      assert.ok(g.pageOverflow <= 1, label + ': no horizontal page scroll')
      assert.equal(g.covered, false, label + ': the header heading is not covered')
      if (g.mode === 'fitted') {
        assert.ok(g.list.bottom <= g.summary.top + 1, label + ': the list ends above the summary')
        await route.evaluate('(() => { const l = document.querySelector("[data-g4j-route-list]"); l.scrollTop = l.scrollHeight })()')
        await delay(100)
        const end = await route.evaluate(geometry)
        assert.ok(end.last.bottom <= end.list.bottom + 1, label + ': the last stop can be scrolled into view')
      } else {
        assert.ok(g.summary.top >= g.list.bottom - 1, label + ': in the page flow the summary follows the list')
      }
      report.route = report.route || []
      report.route.push({ label, mode: g.mode, header: Math.round(g.hr.bottom), listTop: Math.round(g.list.top) })
    }
    await route.size(1366, 768)
    await route.visit('/nav/route')
    await route.wait('!document.querySelector(".g4j-fuel")', 'no fuel notification over the Route page')
    const sizes = [[1366, 768, false], [1024, 600, false], [768, 1024, false], [480, 800, true], [360, 640, true], [1366, 420, false]]
    for (const [stops, length] of [[2, 13], [40, 24], [12, 72], [1, 13]]) {
      // The page reads the route when it opens.
      command('g4j-route-' + stops + '-' + length)
      await route.size(1366, 768)
      await waitFor(async () => {
        await route.visit('/nav/route')
        return route.evaluate('document.querySelectorAll("[data-g4j-route-list] tbody tr").length === ' + stops)
      }, 20000)
      for (const [width, height, mobile] of sizes) {
        await route.size(width, height, mobile)
        await checkRoute(stops + ' stops, ' + length + '-character names, ' + width + '×' + height, stops)
      }
      if (stops === 12) {
        await route.size(1366, 768)
        await delay(300)
        await route.shot('route-after')
        const fixed = await route.evaluate(`(() => {
          const list = document.querySelector('[data-g4j-route-list]')
          list.setAttribute('style', 'position: fixed; top: 11rem; bottom: 4.5rem; left: 5rem; right: 1rem')
          document.querySelector('[data-g4j-route-summary]').setAttribute('style', 'height: 2.75rem; font-size: 1.5rem; position: fixed; bottom: .8rem; left: 5rem; right: 1rem; margin-bottom: .5rem')
          return { list: list.getBoundingClientRect().top, header: list.previousElementSibling.getBoundingClientRect().bottom }
        })()`)
        await delay(200)
        await route.shot('route-before')
        report.routeBefore = fixed
        assert.ok(fixed.list < fixed.header, 'the original fixed offsets put the list over the header ' + JSON.stringify(fixed))
        await route.visit('/nav/route')
      }
    }
    await close(route)
    step('route layout')

    assert.deepEqual(report.errors, [])
    report.passed = true
  } finally {
    await fs.writeFile(path.join(output, 'verification.json'), JSON.stringify(report, null, 2))
    for (const page of pages.slice(1)) page.client.socket.close()
    await host.stop()
    await b.stop()
  }
  console.log(JSON.stringify(report))
}

main().catch(error => { console.error(error); process.exitCode = 1 })
