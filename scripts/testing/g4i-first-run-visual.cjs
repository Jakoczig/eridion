// 21 December (clean-installation physical test): the first-run setup screen
// of a new profile in the rendered canonical launcher. It lists every
// external service with its purpose, fits a wide and a narrow launcher
// window, sends nothing to any service, and once finished leaves the usual
// launcher, also after a reload.
const assert = require('node:assert/strict')
const fs = require('node:fs/promises')
const path = require('node:path')
const { browser, fixture, waitFor } = require('./g2d-visual.cjs')

const services = ['Frontier', 'EDSM account', 'EDSM public reference', 'EDAstro', 'Spansh', 'EliteBGS', 'Canonn', 'Raven', 'EDDN', 'Inara']

async function main () {
  const output = path.resolve('temp/g4i-first-run-visual')
  await fs.mkdir(output, { recursive: true })
  const report = { scope: 'Canonical launcher, new synthetic profile, no network', external: [], exceptions: [], layouts: [] }
  let host, owner
  const evaluate = async expression => {
    const r = await owner.client.call('Runtime.evaluate', { expression, returnByValue: true, awaitPromise: true })
    if (r.exceptionDetails) throw Error(r.exceptionDetails.exception?.description || r.exceptionDetails.text)
    return r.result.value
  }
  const wait = async (expression, what) => {
    try { return await waitFor(() => evaluate(expression), 15000) } catch (error) { throw Error((what || expression) + ': ' + error.message) }
  }
  // Headings are upper-cased by the launcher's style, which innerText reflects.
  const has = value => wait('document.body?.innerText.toUpperCase().includes(' + JSON.stringify(value.toUpperCase()) + ')', 'text ' + value)
  const button = label => 'Array.from(document.querySelectorAll("button")).find(n=>n.textContent.trim()===' + JSON.stringify(label) + ')'
  const press = async label => {
    await wait('!!(' + button(label) + ') && !(' + button(label) + ').disabled', 'button ' + label)
    await evaluate('(' + button(label) + ').click()')
  }
  const shot = async name => {
    await evaluate('document.fonts.ready.then(()=>true)')
    const { data } = await owner.client.call('Page.captureScreenshot', { format: 'png' })
    await fs.writeFile(path.join(output, name + '.png'), Buffer.from(data, 'base64'))
  }
  const size = (width, height) => owner.client.call('Emulation.setDeviceMetricsOverride', { width, height, deviceScaleFactor: 1, mobile: false })
  const open = async () => {
    await owner.client.call('Page.navigate', { url: host.url + '/launcher' })
    await wait('document.readyState === "complete" && (!document.querySelector("#loader") || Number(getComputedStyle(document.querySelector("#loader")).opacity) < 0.05)', 'launcher')
  }
  try {
    host = await fixture('G2E', '', path.resolve('tests/testdata/g2e'), false, { firstRun: true })
    owner = await browser(output)
    owner.client.on(event => {
      if (event.method === 'Runtime.exceptionThrown') report.exceptions.push(event.params.exceptionDetails?.exception?.description || event.params.exceptionDetails?.text)
      if (event.method !== 'Fetch.requestPaused') return
      const { requestId, request } = event.params
      const local = request.url.startsWith(host.url + '/') || /^(data|blob):/.test(request.url)
      if (!local) report.external.push(new URL(request.url).host)
      owner.client.call(local ? 'Fetch.continueRequest' : 'Fetch.failRequest', local ? { requestId } : { requestId, errorReason: 'BlockedByClient' }).catch(() => {})
    })
    await owner.client.call('Runtime.enable')
    await owner.client.call('Fetch.enable', { patterns: [{ urlPattern: '*' }] })
    await size(1366, 860)
    await open()
    await has('Welcome to ERIDION')
    for (const name of services) await wait('Array.from(document.querySelectorAll(".go-first-run .go-provider-heading span")).some(n=>n.textContent===' + JSON.stringify(name) + ')', 'service ' + name)
    assert.equal(await evaluate('!!(' + button('Settings') + ')'), false, 'the usual launcher waits for the setup')
    assert.equal(await evaluate('(' + button('Finish setup') + ').disabled'), true, 'finishing waits for the confirmations')
    assert.deepEqual(await evaluate('Array.from(document.querySelectorAll(".go-first-run .go-provider-heading small")).map(n=>n.textContent).filter(t=>t!=="Off"&&t!=="Not available yet")'), [], 'a new profile allows no service')
    for (const [width, height, name] of [[1366, 860, 'first-run-wide'], [480, 800, 'first-run-narrow']]) {
      await size(width, height)
      await wait('document.querySelector(".go-first-run")?.getBoundingClientRect().width > 0')
      const layout = await evaluate('(()=>{const m=document.querySelector("main.go-launcher");return {width:' + width + ',scrollWidth:m.scrollWidth,clientWidth:m.clientWidth}})()')
      report.layouts.push(layout)
      assert.ok(layout.scrollWidth <= layout.clientWidth + 1, 'no horizontal scrolling at ' + width + ' px')
      await shot(name)
    }
    await size(1366, 860)
    await press('Use this folder')
    await wait('Array.from(document.querySelectorAll("button")).some(n=>/^Use /.test(n.textContent.trim()) && n.textContent.trim()!=="Use this folder" && !n.disabled)', 'commander')
    await evaluate('Array.from(document.querySelectorAll("button")).find(n=>/^Use /.test(n.textContent.trim()) && n.textContent.trim()!=="Use this folder").click()')
    await wait('!(' + button('Finish setup') + ').disabled', 'finish enabled')
    await shot('first-run-confirmed')
    await press('Finish setup')
    await has('Setup saved.')
    await wait('!!(' + button('Settings') + ')', 'usual launcher')
    await shot('first-run-finished')
    await open()
    await wait('!!(' + button('Settings') + ')', 'usual launcher after reload')
    assert.equal(await evaluate('document.body.innerText.toUpperCase().includes("WELCOME TO ERIDION")'), false)
    assert.deepEqual(report.external, [])
    assert.deepEqual(report.exceptions, [])
    report.passed = true
  } finally {
    if (!report.passed && owner) await shot('failure').catch(() => {})
    await fs.writeFile(path.join(output, 'report.json'), JSON.stringify(report, null, 2))
    if (owner) await owner.stop()
    if (host) await host.stop()
  }
}

main().catch(error => { console.error(error); process.exitCode = 1 })
