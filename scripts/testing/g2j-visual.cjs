const fs = require('node:fs/promises')
const path = require('node:path')
const { fixture, browser, waitFor, delay, pageTextReady } = require('./g2d-visual.cjs')
const root = path.resolve(__dirname, '../..')
async function main () {
  const output = path.join(root, 'temp/g2j-visual'); await fs.mkdir(output, { recursive: true })
  const report = { scope: 'Synthetic private SQLite, owner controls and engineered evidence; no live API traffic', errors: [], blockedRequests: [], pages: [] }
  const b = await browser(output); const c = b.client; let host; let origin = ''
  const evaluate = async expression => { const r = await c.call('Runtime.evaluate', { expression, returnByValue: true, awaitPromise: true }); if (r.exceptionDetails) throw new Error(r.exceptionDetails.exception?.description || r.exceptionDetails.text); return r.result.value }
  c.on(e => { if (e.method === 'Runtime.exceptionThrown') report.errors.push(e.params.exceptionDetails.exception?.description || e.params.exceptionDetails.text); if (e.method === 'Fetch.requestPaused') { const p = e.params; const ok = p.request.url.startsWith(origin + '/') || p.request.url.startsWith('data:'); if (!ok) report.blockedRequests.push(p.request.url); c.call(ok ? 'Fetch.continueRequest' : 'Fetch.failRequest', ok ? { requestId: p.requestId } : { requestId: p.requestId, errorReason: 'BlockedByClient' }).catch(() => {}) } })
  await c.call('Fetch.enable', { patterns: [{ urlPattern: '*' }] }); await c.call('Performance.enable')
  const screenshot = async name => { const r = await c.call('Page.captureScreenshot', { format: 'png', captureBeyondViewport: false }); await fs.writeFile(path.join(output, name + '.png'), Buffer.from(r.data, 'base64')) }
  const navigate = async (url, text) => { await c.call('Page.navigate', { url: origin + url }); await waitFor(() => evaluate(pageTextReady(text))); await evaluate('document.fonts.ready.then(()=>true)'); await delay(200) }
  try {
    host = await fixture('G2E', '', path.join(root, 'tests/testdata/g2e')); origin = host.url
    // 13 December (maintainer): Advanced is a diagnostics and troubleshooting
    // page. Maintenance tools (data history, publication timing, astronomy
    // cache, built-in modules, detailed provider controls) were removed from
    // the launcher; the data, ledger and recovery stay. This loop previously
    // exercised the history workspace and the Never/Live/After sale timing.
    for (const [name, width, height] of [['desktop', 1366, 768], ['launcher', 680, 580]]) {
      await c.call('Emulation.setDeviceMetricsOverride', { width, height, deviceScaleFactor: 1, mobile: false })
      await navigate('/launcher', 'NATIVE COMPANION'); await evaluate('Array.from(document.querySelectorAll(".go-launcher-actions button")).find(b=>b.textContent==="Settings").click()'); await waitFor(() => evaluate('!!document.querySelector(".go-companion-settings")')); await evaluate('Array.from(document.querySelectorAll(".go-companion-settings>button")).find(b=>b.textContent==="Advanced").click()')
      // 22 December (maintainer): with verbose logging off only its switch is
      // shown; switching it on reveals the tools at once, and off hides them.
      const toggle = 'Array.from(document.querySelectorAll(".go-setting-row")).find(l=>l.textContent.trim()==="Verbose logging")?.querySelector("input")'
      const quiet = '(()=>{const s=document.querySelector("[aria-label=Diagnostics]");return !!s&&s.querySelectorAll("button,select,details,[role=list]").length===0&&s.querySelectorAll("input").length===1})()'
      await waitFor(() => evaluate('!!(' + toggle + ')'))
      if (!await evaluate(quiet)) throw new Error('Advanced shows more than the verbose logging switch')
      await screenshot('advanced-verbose-off-' + name)
      await evaluate(toggle + '.click()')
      await waitFor(() => evaluate('!!document.querySelector("[aria-label=Diagnostics]")&&Array.from(document.querySelectorAll("button")).some(b=>b.textContent==="Test all services")'))
      const advanced = await evaluate('(()=>{const t=document.body.innerText;const b=Array.from(document.querySelectorAll("button")).map(x=>x.textContent);return {maintenance:/Maintenance tools|Detailed provider controls|Exploration publication policy|After sale|Publication timing|Built-in modules|Astronomy cache/i.test(t)||!!document.querySelector(".go-maintenance,.go-data-history,.go-history-workspace,.go-data-providers"),actions:["Test all services","Copy diagnostics","Export sanitized log"].every(x=>b.includes(x)),timing:Array.from(document.querySelectorAll("option")).some(o=>o.value==="After sale"||o.value==="Never"),overflow:document.scrollingElement.scrollWidth-document.scrollingElement.clientWidth}})()')
      if (advanced.maintenance || advanced.timing) throw new Error('Maintenance tools or publication timing still rendered')
      if (!advanced.actions) throw new Error('Diagnostics actions missing')
      if (advanced.overflow > 2) throw new Error('Advanced overflows horizontally')
      await screenshot('advanced-' + name)
      await evaluate(toggle + '.click()')
      await waitFor(() => evaluate(quiet))
      report.pages.push({ name, width, height, overflow: advanced.overflow, maintenanceRemoved: true, timingRemoved: true, diagnostics: true })
    }
    // 15 December: Spansh targeting timings, below Verbose logging, only
    // while the host's verbose logging is on; the host refuses a gameplay
    // display and any call while verbose logging is off.
    await c.call('Emulation.setDeviceMetricsOverride', { width: 1366, height: 768, deviceScaleFactor: 1, mobile: false })
    await navigate('/launcher', 'NATIVE COMPANION'); await evaluate('Array.from(document.querySelectorAll(".go-launcher-actions button")).find(b=>b.textContent==="Settings").click()'); await waitFor(() => evaluate('!!document.querySelector(".go-companion-settings")')); await evaluate('Array.from(document.querySelectorAll(".go-companion-settings>button")).find(b=>b.textContent==="Advanced").click()')
    await waitFor(() => evaluate('!!document.querySelector("[aria-label=Diagnostics] input")'))
    const timings = '[aria-label="Spansh targeting timings"]'
    const verbose = 'Array.from(document.querySelectorAll(".go-setting-row")).find(l=>l.textContent.trim()==="Verbose logging").querySelector("input")'
    if (await evaluate(verbose + '.checked')) { await evaluate(verbose + '.click()'); await waitFor(() => evaluate('!' + verbose + '.checked')) }
    if (await evaluate('!!document.querySelector(\'' + timings + '\')')) throw new Error('Timings shown with verbose logging off')
    await evaluate(verbose + '.scrollIntoView({ block: "start" })')
    await screenshot('advanced-timings-hidden')
    const displayRefusal = await evaluate('new Promise(resolve=>{const w=new WebSocket(location.origin.replace("http:","ws:")+"/?compat=g4a");w.onopen=()=>w.send(JSON.stringify({requestId:"t",name:"getG4FTargetTiming",message:{}}));w.onmessage=e=>{const r=JSON.parse(e.data);if(r.requestId==="t"){w.close();resolve(r.error||"")}}})')
    if (!/Launcher only/.test(displayRefusal)) throw new Error('A gameplay display read the timings: ' + displayRefusal)
    await evaluate(verbose + '.click()')
    await waitFor(() => evaluate('document.querySelectorAll(\'' + timings + ' input[type=number]\').length===11'))
    const shown = await evaluate('(()=>{const s=document.querySelector(\'' + timings + '\');const v=n=>s.querySelector("input[name="+n+"]").value;return {groups:Array.from(s.querySelectorAll("legend")).map(l=>l.textContent),afterPaste:v("afterPaste"),press:v("press"),gap:v("gap"),enter:!!s.querySelector("input[name=enterHold],input[name=beforeEnter]"),belowVerbose:s.previousElementSibling?.classList.contains("go-setting-help")}})()')
    if (shown.groups.join('|') !== 'Key hold durations|Delays between inputs|Confirmation timeouts' || shown.afterPaste !== '1000' || shown.press !== '25' || shown.gap !== '40' || shown.enter || !shown.belowVerbose) throw new Error('Timings section: ' + JSON.stringify(shown))
    const setTiming = (name, value) => evaluate(`(()=>{const e=document.querySelector('${timings} input[name=${name}]');Object.getOwnPropertyDescriptor(HTMLInputElement.prototype,'value').set.call(e,${JSON.stringify(String(value))});e.dispatchEvent(new Event('input',{bubbles:true}))})()`)
    const timingButton = label => 'Array.from(document.querySelectorAll(\'' + timings + ' button\')).find(b=>b.textContent===' + JSON.stringify(label) + ')'
    const reveal = () => evaluate('document.querySelector(\'' + timings + '\').scrollIntoView({ block: "start" })')
    await setTiming('press', 300)
    await waitFor(() => evaluate(timingButton('Save') + '.disabled && !!document.querySelector(\'' + timings + ' [role=alert]\')'))
    await reveal()
    await screenshot('advanced-timings-invalid')
    await setTiming('press', 30)
    await waitFor(() => evaluate('!' + timingButton('Save') + '.disabled'))
    await evaluate(timingButton('Save') + '.click()')
    await waitFor(() => evaluate('document.querySelector(\'' + timings + ' [role=status]\')?.textContent.startsWith("Saved")'))
    await reveal()
    await screenshot('advanced-timings')
    await evaluate(timingButton('Restore defaults') + '.click()')
    await waitFor(() => evaluate('document.querySelector(\'' + timings + ' input[name=press]\').value==="25"'))
    await evaluate(verbose + '.click()')
    await waitFor(() => evaluate('!document.querySelector(\'' + timings + '\')'))
    report.targetTimings = { groups: shown.groups, hiddenWithoutVerbose: true, displayRefused: true, invalidRefused: true, saved: true, restored: true }
    await navigate('/ship/stats', 'Witnessed final engineering')
    await waitFor(() => evaluate('document.body.textContent.includes("effective-fitted-power-sum-v2")')).catch(async err => { report.failedStatistics = await evaluate('document.body.textContent'); throw err })
    if (await evaluate('document.body.innerText.includes("NaN")')) throw new Error('Native statistics contains NaN')
    await screenshot('native-effective-statistics')
    await c.call('HeapProfiler.collectGarbage')
    const metrics = Object.fromEntries((await c.call('Performance.getMetrics')).metrics.map(m => [m.name, m.value])); report.rendererHeapBytes = metrics.JSHeapUsedSize
    if (report.errors.length || report.blockedRequests.length) throw new Error('Runtime errors or unexpected network attempted')
    report.passed = true
  } finally { if (host) await host.stop(); await b.stop(); await fs.writeFile(path.join(output, 'report.json'), JSON.stringify(report, null, 2)) }
  console.log(JSON.stringify(report))
}
if (require.main === module) main().catch(e => { console.error(e); process.exitCode = 1 })
