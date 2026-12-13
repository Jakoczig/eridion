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
      await waitFor(() => evaluate('!!document.querySelector("[aria-label=Diagnostics]")&&Array.from(document.querySelectorAll("button")).some(b=>b.textContent==="Test all services")'))
      const advanced = await evaluate('(()=>{const t=document.body.innerText;const b=Array.from(document.querySelectorAll("button")).map(x=>x.textContent);return {maintenance:/Maintenance tools|Detailed provider controls|Exploration publication policy|After sale|Publication timing|Built-in modules|Astronomy cache/i.test(t)||!!document.querySelector(".go-maintenance,.go-data-history,.go-history-workspace,.go-data-providers"),actions:["Test all services","Copy diagnostics","Export sanitized log"].every(x=>b.includes(x)),timing:Array.from(document.querySelectorAll("option")).some(o=>o.value==="After sale"||o.value==="Never"),overflow:document.scrollingElement.scrollWidth-document.scrollingElement.clientWidth}})()')
      if (advanced.maintenance || advanced.timing) throw new Error('Maintenance tools or publication timing still rendered')
      if (!advanced.actions) throw new Error('Diagnostics actions missing')
      if (advanced.overflow > 2) throw new Error('Advanced overflows horizontally')
      await screenshot('advanced-' + name)
      report.pages.push({ name, width, height, overflow: advanced.overflow, maintenanceRemoved: true, timingRemoved: true, diagnostics: true })
    }
    await c.call('Emulation.setDeviceMetricsOverride', { width: 1366, height: 768, deviceScaleFactor: 1, mobile: false })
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
