// G4I, 12 December: the terminal presentation round, rendered on a main and
// a paired display. Commander overview (portrait, ranks, standing) at
// desktop, smaller and portrait sizes, Community Goals, and a review of the
// visible text of every canonical gameplay page. Game data is a fixture.
const assert = require('node:assert/strict')
const crypto = require('node:crypto')
const fs = require('node:fs/promises')
const net = require('node:net')
const os = require('node:os')
const path = require('node:path')
const zlib = require('node:zlib')
const { browser, delay, fixture, pairDisplay, waitFor } = require('./g2d-visual.cjs')

const routes = ['cmdr/overview', 'cmdr/session', 'cmdr/community-goals', 'cmdr/wing', 'ship/status', 'ship/modules', 'ship/stats', 'ship/fleet', 'ship/cargo', 'ship/inventory', 'ship/carrier',
  'nav/map', 'nav/list', 'nav/route', 'nav/galaxy', 'nav/neutron-plotter', 'exploration/system', 'exploration/biologicals', 'exploration/route', 'exploration/inventory', 'exploration/log',
  'trade/commodities', 'trade/routes', 'mining/status', 'mining/rings', 'mining/statistics', 'mining/log', 'missions/overview', 'missions/local-activity', 'missions/powerplay',
  'eng/blueprints', 'eng/engineers', 'eng/raw-materials', 'eng/manufactured-materials', 'eng/encoded-materials', 'eng/xeno-materials', 'eng/wishlist', 'eng/material-planner']

// Wording that belongs in diagnostics, not in a gameplay terminal.
const unwanted = [/evidence/i, /witnessed/i, /unverified/i, /\bverified\b/i, /snapshot/i, /provenance/i, /\bcache[ds]?\b/i, /projection/i, /reducer/i, /Focus Elite Dangerous/, /Presence is/i, /Rank evidence/i, /[0-9a-f]{20,}/, /\b[a-z]+_[a-z]+(?:_[a-z]+)*\b/]

// A plain PNG of one colour, for the commander portrait.
function png (rgb, size = 64) {
  const crcTable = Array.from({ length: 256 }, (_, n) => { let c = n; for (let k = 0; k < 8; k++) c = c & 1 ? 0xedb88320 ^ (c >>> 1) : c >>> 1; return c >>> 0 })
  const crc = buf => { let c = 0xffffffff; for (const b of buf) c = crcTable[(c ^ b) & 0xff] ^ (c >>> 8); return (c ^ 0xffffffff) >>> 0 }
  const chunk = (type, data) => { const out = Buffer.alloc(12 + data.length); out.writeUInt32BE(data.length, 0); out.write(type, 4); data.copy(out, 8); out.writeUInt32BE(crc(out.subarray(4, 8 + data.length)), 8 + data.length); return out }
  const header = Buffer.alloc(13); header.writeUInt32BE(size, 0); header.writeUInt32BE(size, 4); header[8] = 8; header[9] = 2
  const rows = Buffer.concat(Array.from({ length: size }, () => Buffer.concat([Buffer.from([0]), Buffer.concat(Array.from({ length: size }, () => Buffer.from(rgb)))])))
  return Buffer.concat([Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]), chunk('IHDR', header), chunk('IDAT', zlib.deflateSync(rows)), chunk('IEND', Buffer.alloc(0))])
}

async function main () {
  const output = path.resolve('temp/g4i-presentation-visual')
  await fs.rm(output, { recursive: true, force: true })
  await fs.mkdir(output, { recursive: true })
  const root = await fs.mkdtemp(path.join(os.tmpdir(), 'eridion-presentation-'))
  process.env.ERIDION_VISUAL_ROOT = root
  const avatar = path.join(root, 'profile', 'avatar-' + crypto.createHash('sha256').update('SYNTHETIC-G2B').digest('hex') + '.png')
  const report = { scope: 'Canonical assets, fixture game data, main and paired browser', external: [], exceptions: [], wording: {} }
  let host, owner, viewer, lan
  const origins = new Set()
  const evaluate = async (display, expression) => {
    const r = await display.client.call('Runtime.evaluate', { expression, returnByValue: true, awaitPromise: true })
    if (r.exceptionDetails) throw Error(r.exceptionDetails.exception?.description || r.exceptionDetails.text)
    return r.result.value
  }
  const wait = async (display, expression, what) => {
    try { return await waitFor(() => evaluate(display, expression), 20000) } catch (error) { throw Error((what || expression) + ': ' + error.message) }
  }
  async function visit (display, origin, page) {
    await display.client.call('Page.navigate', { url: origin + '/' + page })
    await wait(display, 'location.pathname==="/' + page + '" && document.readyState === "complete" && (!document.querySelector("#loader") || Number(getComputedStyle(document.querySelector("#loader")).opacity) < 0.05)', 'page ' + page)
    await delay(900)
  }
  async function size (display, width, height, mobile = false) {
    await display.client.call('Emulation.setDeviceMetricsOverride', { width, height, deviceScaleFactor: 1, mobile })
    await display.client.call('Emulation.setTouchEmulationEnabled', { enabled: mobile })
  }
  async function shot (display, name) {
    await evaluate(display, 'document.fonts.ready.then(()=>true)')
    const { data } = await display.client.call('Page.captureScreenshot', { format: 'png' })
    await fs.writeFile(path.join(output, name + '.png'), Buffer.from(data, 'base64'))
  }
  const remote = (action, data = {}) => evaluate(owner, `fetch('/owner/remote', {
    method:'POST', headers:{'Content-Type':'application/json','X-Eridion-Scope':'launcher'},
    body:JSON.stringify(${JSON.stringify({ action, ...data })})
  }).then(async r=>{if(!r.ok) throw Error('Remote setup '+r.status); return r.json()})`)
  try {
    await fs.mkdir(path.dirname(avatar), { recursive: true, mode: 0o700 })
    await fs.writeFile(avatar, png([40, 120, 200]), { mode: 0o600 })
    owner = await browser(output)
    viewer = await browser(output)
    host = await fixture('G2E', '', path.resolve('tests/testdata/g4i-physical'))
    origins.add(host.url)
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
      await size(display, 1366, 860)
    }
    await visit(owner, host.url, 'ship/status')
    // The game is running: the session is live and the Status is current.
    host.child.stdin.write('journal {"timestamp":"@now","event":"Music","MusicTrack":"NoTrack"}\n')
    host.child.stdin.write('supercruise\n')
    host.child.stdin.write('supercruise\n')
    const settings = await remote('status')
    const address = Object.values(os.networkInterfaces()).flat().find(item => item && !item.internal && settings.addresses.includes(item.address))?.address
    assert.ok(address, 'A private IPv4 interface is required for the paired display')
    const listener = net.createServer()
    await new Promise((resolve, reject) => listener.once('error', reject).listen(0, address, resolve))
    const { port } = listener.address()
    await new Promise(resolve => listener.close(resolve))
    lan = (await remote('enable', { address, port })).url
    origins.add(lan)
    // An unpaired display shows only the pairing prompt.
    await viewer.client.call('Page.navigate', { url: lan + '/cmdr/overview' })
    await wait(viewer, '!!document.querySelector("[aria-labelledby=g4i-pairing-title]")', 'pairing prompt')
    await shot(viewer, 'paired-display-pairing')
    await pairDisplay(viewer.client, lan, (await remote('pair')).code)

    // Commander overview, both displays, three sizes.
    const commander = async display => {
      await wait(display, 'document.querySelector("[aria-label=Commander] img")?.complete && document.body.innerText.includes("Geneticist")', 'commander overview')
      const facts = await evaluate(display, `(() => {
        const img = document.querySelector('[aria-label=Commander] img')
        const box = img.getBoundingClientRect()
        const panel = document.querySelector('[data-g4d-route]')
        const tiles = Array.from(document.querySelectorAll('[aria-label="Pilot ranks"] article')).map(a => a.innerText.replace(/\\s+/g, ' ').trim())
        const clipped = Array.from(document.querySelectorAll('[aria-label="Pilot ranks"] article, [aria-label=Commander] *')).filter(n => n.scrollWidth > n.clientWidth + 1 && getComputedStyle(n).overflow !== 'visible').length
        return { text: document.body.innerText, src: img.src.slice(0, 64), square: Math.abs(box.width - box.height) < 2, width: box.width, tiles, overflow: document.scrollingElement.scrollWidth > document.scrollingElement.clientWidth + 1 || panel.scrollWidth > panel.clientWidth + 1, clipped }
      })()`)
      assert.ok(facts.square, 'portrait keeps its aspect ratio')
      assert.equal(facts.overflow, false, 'no horizontal overflow')
      assert.equal(facts.clipped, 0, 'nothing clipped')
      for (const value of ['Fixture Pilot', 'In game', 'Pathfinder', 'Caspian Explorer', 'Fixture Survey', '1,284,560,000', 'Clean', 'FIXTURE WING', 'Expert', 'Tycoon', 'Elite', 'Geneticist', 'Mostly Defenceless', 'Helpless', 'Rear Admiral', 'Baron', 'Alliance', 'Fixture Power']) {
        assert.ok(facts.text.includes(value) || facts.text.toUpperCase().includes(value.toUpperCase()), value + ' on the Commander page')
      }
      assert.ok(!/evidence/i.test(facts.text), 'no Evidence column')
      assert.ok(facts.tiles.some(t => t.includes('62%')) && facts.tiles.length === 6, 'six rank tiles with progress: ' + facts.tiles)
      return facts
    }
    for (const [display, origin, name] of [[owner, host.url, 'main'], [viewer, lan, 'paired']]) {
      await visit(display, origin, 'cmdr/overview')
      for (const [width, height, label, mobile] of [[1366, 860, 'desktop'], [1024, 700, 'small'], [430, 932, 'portrait', true]]) {
        await size(display, width, height, mobile)
        await delay(500)
        report[name + '-' + label] = (({ width, src }) => ({ portraitWidth: Math.round(width), portrait: src.startsWith('data:image/png') }))(await commander(display))
        await shot(display, 'commander-' + name + '-' + label)
      }
      await size(display, 1366, 860)
    }
    // A new portrait in the launcher reaches both displays.
    const first = await evaluate(owner, 'document.querySelector("[aria-label=Commander] img").src')
    await fs.writeFile(avatar, png([200, 90, 30]), { mode: 0o600 })
    for (const display of [owner, viewer]) await wait(display, 'document.querySelector("[aria-label=Commander] img").src !== ' + JSON.stringify(first), 'new portrait')
    assert.equal(await evaluate(owner, 'document.querySelector("[aria-label=Commander] img").src'), await evaluate(viewer, 'document.querySelector("[aria-label=Commander] img").src'))

    // Community Goals: the running goal, not the ended one.
    for (const [display, origin] of [[owner, host.url], [viewer, lan]]) {
      await visit(display, origin, 'cmdr/community-goals')
      await wait(display, 'document.body.innerText.toUpperCase().includes("FIXTURE RUNNING GOAL")', 'running goal')
      assert.equal(await evaluate(display, 'document.body.innerText.toUpperCase().includes("FIXTURE ENDED GOAL")'), false, 'an ended goal is shown')
    }
    await shot(owner, 'community-goals')

    // 12 December (final round): Engineering › Engineers shows the
    // journal's roster (restored from before LoadGame, rank progress in
    // percent), and the status bar keeps LandingPad but not COVAS audio.
    // Both displays. Changed on 16 December by maintainer requirement: the
    // Notifications button returns as each display's notification master
    // switch (this expected it to be absent).
    for (const [display, origin, name] of [[owner, host.url, 'main'], [viewer, lan, 'paired']]) {
      await visit(display, origin, 'eng/engineers')
      await wait(display, 'document.body.innerText.toUpperCase().includes("ELVIRA MARTUUK")', 'engineers listed')
      const groups = await evaluate(display, `(() => {
        const text = document.body.innerText.toUpperCase()
        const names = ['UNLOCKED ENGINEERS', 'KNOWN / INVITED ENGINEERS', 'LOCKED ENGINEERS', 'PROGRESS NOT REPORTED', 'LOCKED OR NOT REPORTED']
        const at = names.map(n => [n, text.indexOf('\\n' + n + '\\n')]).filter(([, i]) => i >= 0).sort((a, b) => a[1] - b[1])
        const out = {}
        at.forEach(([n, i], k) => { out[n] = text.slice(i + n.length + 2, k + 1 < at.length ? at[k + 1][1] : undefined) })
        return out
      })()`)
      const unlocked = groups['UNLOCKED ENGINEERS'] || ''
      assert.ok(/ELVIRA MARTUUK/i.test(unlocked) && /RANK 2/i.test(unlocked) && /LEI CHEUNG/i.test(unlocked) && /FELICITY FARSEER/i.test(unlocked), name + ' unlocked engineers: ' + unlocked.slice(0, 200))
      assert.ok(/RAM TAH/i.test(groups['KNOWN / INVITED ENGINEERS'] || '') && /LIZ RYDER/i.test(groups['KNOWN / INVITED ENGINEERS'] || ''), name + ' invited and known engineers')
      assert.ok(groups['LOCKED ENGINEERS'] !== undefined, name + ' locked engineers heading')
      if (name === 'main') await shot(display, 'eng-engineers')
      const bar = await evaluate(display, `(() => {
        const tips = Array.from(document.querySelectorAll('header [data-tooltip]')).filter(b => b.offsetParent).map(b => b.dataset.tooltip)
        const pad = document.querySelector('header [aria-label="Landing pad overlay"]')
        return { tips, pad: pad && !pad.disabled && pad.offsetParent !== null }
      })()`)
      assert.ok(!bar.tips.some(t => /COVAS/.test(t)) && bar.tips.includes('Notifications'), name + ' status bar: ' + bar.tips)
      assert.ok(bar.pad, name + ' LandingPad button is shown and enabled')
    }

    // Every page: visible text on both displays.
    for (const [display, origin, name] of [[owner, host.url, 'main'], [viewer, lan, 'paired']]) {
      for (const page of routes) {
        await visit(display, origin, page)
        const text = await evaluate(display, 'Array.from(document.querySelectorAll("main, [class*=layout__main], body")).at(-1).innerText')
        const hits = []
        for (const pattern of unwanted) {
          for (const line of text.split('\n')) if (pattern.test(line)) hits.push(line.trim().slice(0, 120))
        }
        // Game data is not wording: the commodity "Financial Projections".
        const wording = [...new Set(hits)].filter(line => !/Financial Projections/.test(line))
        if (wording.length) report.wording[name + ' /' + page] = wording
        if (name === 'main' && ['ship/status', 'ship/modules', 'ship/stats', 'nav/route', 'nav/galaxy', 'eng/raw-materials', 'eng/wishlist', 'missions/overview', 'cmdr/session', 'cmdr/wing'].includes(page)) await shot(display, page.replace('/', '-'))
      }
    }
    assert.deepEqual(report.wording, {}, 'technical wording on gameplay pages')
    assert.deepEqual(report.external, [])
    assert.deepEqual(report.exceptions, [])
    report.passed = true
  } finally {
    if (!report.passed) {
      for (const [display, name] of [[owner, 'main'], [viewer, 'paired']]) {
        if (!display) continue
        report[name + 'Failure'] = await evaluate(display, 'location.pathname + "\\n" + document.body?.innerText.slice(0,1500)').catch(() => null)
        await shot(display, 'failure-' + name).catch(() => {})
      }
    }
    await fs.writeFile(path.join(output, 'report.json'), JSON.stringify(report, null, 2))
    await Promise.allSettled([host?.stop(), owner?.stop(), viewer?.stop()])
    await fs.rm(root, { recursive: true, force: true }).catch(() => {})
  }
  console.log(JSON.stringify({ passed: report.passed, wording: Object.keys(report.wording).length }))
}

if (require.main === module) main().catch(error => { console.error(error); process.exitCode = 1 })
