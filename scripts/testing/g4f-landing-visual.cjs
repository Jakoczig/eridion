const assert = require('node:assert/strict')
const fs = require('node:fs/promises')
const path = require('node:path')
const { browser, fixture, waitFor } = require('./g2d-visual.cjs')

async function main () {
  const output = path.resolve('temp/g4f-landing-visual')
  await fs.mkdir(output, { recursive: true })
  process.env.ERIDION_VISUAL_G4A = '1'
  process.env.ERIDION_VISUAL_G4F_LANDING = '1'
  const host = await fixture('G2E', '', path.resolve('tests/testdata/g2e'))
  const b = await browser(output)
  const c = b.client
  const report = { scope: 'Canonical original DAEDALUS with synthetic journals', variants: [], errors: [] }
  const evaluate = async expression => {
    const r = await c.call('Runtime.evaluate', { expression, returnByValue: true, awaitPromise: true })
    if (r.exceptionDetails) throw Error(r.exceptionDetails.exception?.description || r.exceptionDetails.text)
    return r.result.value
  }
  const screenshot = async name => {
    const pic = await c.call('Page.captureScreenshot', { format: 'png', captureBeyondViewport: false })
    await fs.writeFile(path.join(output, name + '.png'), Buffer.from(pic.data, 'base64'))
  }
  const overlay = 'document.querySelector("[data-landing-pad-layout]")'
  // 12 December (final round, maintainer request): the header button is
  // this display's LandingPad switch, enabled before any grant. This
  // previously checked that it stayed disabled until a grant existed.
  const headerButton = 'document.querySelector(\'[aria-label="Landing pad overlay"]\')'
  const active = (type, pad) => `${overlay}?.dataset.landingPadLayout === ${JSON.stringify(type)} && ${overlay}?.innerText.includes(${JSON.stringify('PAD ' + pad)})`
  const command = name => host.child.stdin.write('g4f-landing-' + name + '\n')
  try {
    c.on(event => {
      if (event.method === 'Runtime.exceptionThrown') report.errors.push(event.params.exceptionDetails.exception?.description || event.params.exceptionDetails.text)
    })
    await c.call('Emulation.setDeviceMetricsOverride', { width: 1366, height: 768, deviceScaleFactor: 1, mobile: false })
    await c.call('Page.addScriptToEvaluateOnNewDocument', {
      source: `{
      const paint = CanvasRenderingContext2D.prototype.fillText
      CanvasRenderingContext2D.prototype.fillText = function (text, x, y, ...rest) {
        if (this.fillStyle === '#000000' && this.canvas.parentElement?.closest('[data-landing-pad-layout]')) {
          this.canvas.dataset.highlightedPad = text
          this.canvas.dataset.highlightX = x / this.canvas.clientWidth
        }
        return paint.call(this, text, x, y, ...rest)
      }
    }`
    })
    await c.call('Page.navigate', { url: host.url + '/ship/status' })
    await waitFor(() => evaluate('document.getElementById("loader") && Number(getComputedStyle(document.getElementById("loader")).opacity) < .05'))
    await waitFor(() => evaluate(`${headerButton}?.disabled === false && ${headerButton}.getAttribute('aria-pressed') === 'true'`))
    // Changed on 16 December by maintainer requirement: Notifications returns
    // to the status bar as this display's master switch; COVAS audio stays out.
    assert.equal(await evaluate('[...document.querySelectorAll("header [data-tooltip]")].filter(b => b.offsetParent).map(b => b.dataset.tooltip).some(t => /COVAS/.test(t))'), false, 'COVAS audio is not in the status bar')
    assert.equal(await evaluate('[...document.querySelectorAll("header [data-tooltip]")].filter(b => b.offsetParent).some(b => b.dataset.tooltip === "Notifications" && b.getAttribute("aria-pressed") === "true")'), true, 'the Notifications master switch is in the status bar')
    // 13 December (physical acceptance): no host setting enables LandingPad
    // (the former setGoBuiltinModule call here hid that the default blocked
    // every grant). The physical Ray Gateway sequence: the request alone
    // shows nothing; the grant shows pad 10 at once and stays through the
    // docking computer's approach; Docked removes it.
    command('ray-requested')
    await new Promise(resolve => setTimeout(resolve, 600))
    assert.equal(await evaluate('!' + overlay), true, 'request alone: no overlay')
    command('ray')
    await waitFor(() => evaluate(active('starport', 10)))
    await waitFor(() => evaluate(`Number(getComputedStyle(${overlay}).opacity) > .99`))
    await screenshot('ray-gateway-granted')
    command('docking-computer')
    await new Promise(resolve => setTimeout(resolve, 600))
    assert.equal(await evaluate(active('starport', 10)), true, 'docking computer approach keeps the pad')
    command('kolmogorov')
    await waitFor(() => evaluate(active('starport', 40)))
    command('docked')
    await waitFor(() => evaluate('!' + overlay))
    await waitFor(() => evaluate(`${headerButton}.dataset.landingPadAssigned === 'false'`))
    report.physicalSequence = ['DockingRequested: no overlay', 'DockingGranted Ray Gateway: pad 10 at once', 'Music DockingComputer: pad 10 kept', 'DockingGranted Kolmogorov City: pad 40 replaces it', 'Docked: removed']
    // Off before the docking request: the grant is not shown on this display.
    await evaluate(`${headerButton}.click()`)
    await waitFor(() => evaluate(`${headerButton}.getAttribute('aria-pressed') === 'false'`))
    command('starport')
    await waitFor(() => evaluate(`${headerButton}.dataset.landingPadAssigned === 'true'`))
    await new Promise(resolve => setTimeout(resolve, 400))
    assert.equal(await evaluate('!' + overlay), true, 'off: no overlay')
    // On while the assignment lasts: it shows at once.
    await evaluate(`${headerButton}.click()`)
    await waitFor(() => evaluate(active('starport', 15)))
    command('cancel')
    await waitFor(() => evaluate('!' + overlay))
    for (const [variant, layout, pad] of [
      ['starport', 'starport', 15],
      ['fleet', 'fleet-carrier', 16],
      ['squadron', 'squadron-carrier', 29],
      ['colonisation', 'colonisation-ship', 14],
      ['outpost', 'unknown', 3],
      ['settlement', 'unknown', 2]
    ]) {
      command(variant)
      await waitFor(() => evaluate(active(layout, pad)))
      const info = await evaluate(`({diagram:${overlay}.querySelectorAll('canvas').length===2,unknown:${overlay}.innerText.includes('Docking layout unknown')})`)
      assert.equal(info.diagram, layout !== 'unknown')
      assert.equal(info.unknown, layout === 'unknown')
      await waitFor(() => evaluate(`Number(getComputedStyle(${overlay}).opacity) > .99`))
      if (info.diagram) {
        await waitFor(() => evaluate(`${overlay}?.querySelector('[data-highlighted-pad]')?.dataset.highlightedPad === ${JSON.stringify(String(pad))}`))
        info.highlightedPad = pad
        const x = await evaluate(`Number(${overlay}.querySelector('[data-highlighted-pad]').dataset.highlightX)`)
        if (layout === 'squadron-carrier') assert.ok(x < 0.3, 'Squadron pad 29 is in the second bay')
        if (layout === 'colonisation-ship') assert.ok(x < 0.5, 'Colonisation ship pad 14 is on the left')
      }
      await screenshot(variant)
      report.variants.push({ variant, layout, pad, ...info })
    }
    command('cancel')
    await waitFor(() => evaluate('!' + overlay))
    command('starport')
    await waitFor(() => evaluate(active('starport', 15)))
    await evaluate(`${overlay}.querySelector('button').click()`)
    await waitFor(() => evaluate('!' + overlay))
    await evaluate(`${headerButton}.click()`)
    await waitFor(() => evaluate(active('starport', 15)))
    // Off hides the current assignment; the setting survives a reload.
    await evaluate(`${headerButton}.click()`)
    await waitFor(() => evaluate('!' + overlay))
    await c.call('Page.reload', {})
    await waitFor(() => evaluate(`${headerButton}?.getAttribute('aria-pressed') === 'false' && ${headerButton}.dataset.landingPadAssigned === 'true'`))
    assert.equal(await evaluate('!' + overlay), true, 'off after reload')
    await evaluate(`${headerButton}.click()`)
    await waitFor(() => evaluate(active('starport', 15)))
    command('docked')
    await waitFor(() => evaluate('!' + overlay))
    await waitFor(() => evaluate(`${headerButton}.dataset.landingPadAssigned === 'false' && ${headerButton}.getAttribute('aria-pressed') === 'true'`))
    assert.deepEqual(report.errors, [])
    report.passed = true
  } finally {
    if (!report.passed) {
      report.failure = await evaluate('document.body?.innerText.slice(0,1200)').catch(() => null)
      await screenshot('failure').catch(() => {})
    }
    await fs.writeFile(path.join(output, 'report.json'), JSON.stringify(report, null, 2))
    await Promise.allSettled([host.stop(), b.stop()])
  }
  console.log(JSON.stringify(report))
}

if (require.main === module) main().catch(error => { console.error(error); process.exitCode = 1 })
