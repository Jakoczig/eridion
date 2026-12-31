// G4I, 13 December: the approved ERIDION emblem, rendered from the canonical
// assets. Launcher, main and paired terminal headers, the startup loader
// (its animation frames), the favicon and the manifest icons at small
// sizes. Served files must be the approved bytes; rendered pixels must keep
// the approved colours (no tint). Game data is a fixture.
const assert = require('node:assert/strict')
const crypto = require('node:crypto')
const fs = require('node:fs/promises')
const net = require('node:net')
const os = require('node:os')
const path = require('node:path')
const { browser, delay, fixture, pairDisplay, waitFor } = require('./g2d-visual.cjs')

const branding = path.resolve('resources/branding')
const colours = { wings: [0xfa, 0x96, 0x00], river: [0x8c, 0xcf, 0xe9], stars: [0xd9, 0xf6, 0xff] }

async function main () {
  const output = path.resolve('temp/g4i-branding-visual')
  await fs.rm(output, { recursive: true, force: true })
  await fs.mkdir(output, { recursive: true })
  process.env.ERIDION_VISUAL_ROOT = await fs.mkdtemp(path.join(os.tmpdir(), 'eridion-branding-'))
  const report = { scope: 'Canonical assets, fixture game data, main and paired browser', external: [], exceptions: [] }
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
    await display.client.call('Page.navigate', { url: origin + page })
    await wait(display, 'location.pathname===' + JSON.stringify(page) + ' && document.readyState === "complete"', 'page ' + page)
  }
  async function settle (display) {
    await wait(display, '!document.querySelector("#loader") || Number(getComputedStyle(document.querySelector("#loader")).opacity) < 0.05', 'loader hidden')
    await evaluate(display, 'document.fonts.ready.then(()=>true)')
    await delay(700)
  }
  // Crops are rendered at a higher scale, so the river's thin stroke and the
  // small stars cover whole pixels.
  async function shot (display, name, clip, scale = 1) {
    const { data } = await display.client.call('Page.captureScreenshot', { format: 'png', ...(clip ? { clip: { ...clip, scale } } : {}) })
    await fs.writeFile(path.join(output, name + '.png'), Buffer.from(data, 'base64'))
    return data
  }
  // Counts pixels of each approved colour in a captured PNG, by hue: the
  // loader is drawn at the original 75% opacity and its parts blink, so a
  // correct colour is often darker than its full value. A pixel counts for
  // the approved colour whose direction in RGB it matches (cosine >= 0.995,
  // which separates the river from the stars), if it is not near black.
  async function palette (display, data) {
    return evaluate(display, `(async () => {
      const img = new Image(); img.src = 'data:image/png;base64,${data}'; await img.decode()
      const c = document.createElement('canvas'); c.width = img.width; c.height = img.height
      const g = c.getContext('2d'); g.drawImage(img, 0, 0)
      const px = g.getImageData(0, 0, c.width, c.height).data
      const want = ${JSON.stringify(colours)}; const out = {}
      const unit = v => { const n = Math.hypot(...v); return v.map(x => x / n) }
      const targets = Object.entries(want).map(([k, v]) => [k, unit(v)])
      for (const [k] of targets) out[k] = 0
      for (let i = 0; i < px.length; i += 4) {
        if (Math.max(px[i], px[i + 1], px[i + 2]) < 64) continue
        const p = unit([px[i], px[i + 1], px[i + 2]])
        let best = null; let score = 0.995
        for (const [k, t] of targets) { const c = p[0] * t[0] + p[1] * t[1] + p[2] * t[2]; if (c >= score) { best = k; score = c } }
        if (best) out[best]++
      }
      return out
    })()`)
  }
  // The emblem image: the approved file, drawn without a filter or tint.
  async function emblem (display, selector, name) {
    await wait(display, `(() => { const i = document.querySelector(${JSON.stringify(selector)}); return i && i.complete && i.naturalWidth > 0 })()`, name + ' emblem loaded')
    const facts = await evaluate(display, `(() => {
      const i = document.querySelector(${JSON.stringify(selector)}); const s = getComputedStyle(i); const b = i.getBoundingClientRect()
      return { src: new URL(i.src).pathname, filter: s.filter, mix: s.mixBlendMode, opacity: s.opacity, box: { x: b.x, y: b.y, width: b.width, height: b.height }, glyphs: document.querySelectorAll('.daedalus-terminal-logo').length }
    })()`)
    assert.equal(facts.src, '/eridion-logo.svg', name)
    assert.equal(facts.filter, 'none', name + ' has no filter')
    assert.equal(facts.mix, 'normal', name + ' is not blended')
    assert.equal(facts.glyphs, 0, name + ' still shows the DAEDALUS glyph')
    assert.ok(facts.box.width >= 24 && Math.abs(facts.box.width - facts.box.height) < 1, name + ' size ' + JSON.stringify(facts.box))
    // The image box only, so neighbouring text is not counted.
    const clip = { x: facts.box.x, y: facts.box.y, width: facts.box.width, height: facts.box.height }
    const counts = await palette(display, await shot(display, name + '-emblem', clip, 4))
    assert.ok(counts.wings >= 200 && counts.stars >= 10 && counts.river >= 10, name + ' approved colours rendered: ' + JSON.stringify(counts))
    report[name] = { ...facts, colours: counts }
    if (name.endsWith('-terminal')) {
      // 13 December (second round): the emblem was placed too low and
      // crossed the header's bottom line. Its drawing (viewBox rows 174 to
      // 795) must be centred on the title text and stay compact.
      const place = await evaluate(display, `(() => {
        const h1 = document.querySelector('header h1')
        const text = Array.from(h1.childNodes).find(n => n.nodeType === 3 && n.textContent.includes('ERIDION'))
        const range = document.createRange(); range.selectNodeContents(text)
        const t = range.getBoundingClientRect()
        const b = document.querySelector(${JSON.stringify(selector)}).getBoundingClientRect()
        const top = b.y + 0.174 * b.height
        const bottom = b.y + 0.795 * b.height
        const header = document.querySelector('header').getBoundingClientRect()
        return { titleTop: t.top, titleBottom: t.bottom, top, bottom, headerTop: header.top, titleLeft: t.left, right: b.x + 0.93 * b.width }
      })()`)
      const titleCentre = (place.titleTop + place.titleBottom) / 2
      const centre = (place.top + place.bottom) / 2
      report[name].placement = place
      assert.ok(Math.abs(centre - titleCentre) <= 5, name + ' emblem not centred on the title: ' + JSON.stringify(place))
      assert.ok(place.top >= place.headerTop && place.bottom - place.top <= 2.6 * (place.titleBottom - place.titleTop), name + ' emblem outside the header band: ' + JSON.stringify(place))
      assert.ok(place.right < place.titleLeft, name + ' emblem overlaps the title: ' + JSON.stringify(place))
      await shot(display, name + '-header', { x: 0, y: 0, width: 420, height: 110 }, 2)
    }
  }
  const remote = (action, data = {}) => evaluate(owner, `fetch('/owner/remote', {
    method:'POST', headers:{'Content-Type':'application/json','X-Eridion-Scope':'launcher'},
    body:JSON.stringify(${JSON.stringify({ action, ...data })})
  }).then(async r=>{if(!r.ok) throw Error('Remote setup '+r.status); return r.json()})`)
  try {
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
      await display.client.call('Emulation.setDeviceMetricsOverride', { width: 1366, height: 860, deviceScaleFactor: 1, mobile: false })
      // 14 December: the emblem follows the reduced-motion preference, which
      // the Windows runner reports; the animation is checked without it.
      await display.client.call('Emulation.setEmulatedMedia', { features: [{ name: 'prefers-reduced-motion', value: 'no-preference' }] })
    }

    // Startup: the loader is the emblem, every part in its own colour.
    await visit(owner, host.url, '/ship/status')
    const loader = await evaluate(owner, `(() => {
      const parts = Array.from(document.querySelectorAll('#loader .eridion-loader__part'))
      return { parts: parts.length, arrows: document.querySelectorAll('.loader__arrow').length,
        paint: [...new Set(parts.map(p => { const s = getComputedStyle(p); return s.fill !== 'none' ? s.fill : s.stroke }))].sort(),
        animation: [...new Set(parts.map(p => getComputedStyle(p).animationName + ' ' + getComputedStyle(p).animationDuration + ' ' + getComputedStyle(p).animationIterationCount))],
        delays: parts.map(p => getComputedStyle(p).animationDelay) }
    })()`)
    assert.equal(loader.parts, 15, 'six wing feathers, the river, seven stars and Achernar')
    assert.equal(loader.arrows, 0, 'the triangle loader is gone')
    assert.deepEqual(loader.paint, ['rgb(140, 207, 233)', 'rgb(217, 246, 255)', 'rgb(250, 150, 0)'])
    assert.deepEqual(loader.animation, ['loader__arrow-blink 1s infinite'])
    assert.ok(new Set(loader.delays).size >= 10, 'staggered delays: ' + loader.delays)
    report.loader = loader
    await settle(owner)
    // Frames of the running animation, at the loader's own place and
    // opacity, on black as at startup (the page text would otherwise share
    // the crop).
    await evaluate(owner, '(() => { const b = document.createElement("div"); b.id = "branding-backdrop"; b.style.cssText = "position:fixed;inset:0;background:#000;z-index:2999"; document.body.append(b); document.querySelector("#loader").style.opacity = "0.75" })()')
    await delay(400)
    const box = await evaluate(owner, '(b => ({ x: b.x, y: b.y, width: b.width, height: b.height }))(document.querySelector("#loader svg").getBoundingClientRect())')
    const clip = { x: Math.max(0, box.x - 40), y: Math.max(0, box.y - 40), width: box.width + 80, height: box.height + 80 }
    report.loaderFrames = []
    for (const at of [0, 250, 500, 750]) {
      const opacities = await evaluate(owner, `(() => { for (const a of document.getAnimations()) if (a.animationName === 'loader__arrow-blink') { a.pause(); a.currentTime = ${at} } return Array.from(document.querySelectorAll('#loader .eridion-loader__part')).map(p => Number(getComputedStyle(p).opacity).toFixed(2)) })()`)
      await delay(150)
      const counts = await palette(owner, await shot(owner, 'loader-frame-' + at, clip, 2))
      report.loaderFrames.push({ at, opacities, colours: counts })
    }
    assert.ok(report.loaderFrames.some(f => f.colours.wings >= 400 && f.colours.river >= 20 && f.colours.stars >= 20), 'the loader shows the approved colours: ' + JSON.stringify(report.loaderFrames.map(f => f.colours)))
    assert.ok(new Set(report.loaderFrames.map(f => f.opacities.join())).size === 4, 'the loader animates')
    await evaluate(owner, 'for (const a of document.getAnimations()) a.play(); document.querySelector("#loader").style.opacity = "0"; document.getElementById("branding-backdrop").remove()')

    // Launcher (owner).
    await visit(owner, host.url, '/launcher')
    await wait(owner, '!!document.querySelector(".go-launcher h1 .go-emblem")', 'launcher heading')
    await delay(700)
    await emblem(owner, '.go-launcher h1 .go-emblem', 'launcher')
    await shot(owner, 'launcher')

    // Main terminal.
    await visit(owner, host.url, '/ship/status')
    await settle(owner)
    await emblem(owner, 'header img[src="/eridion-logo.svg"]', 'main-terminal')
    await shot(owner, 'main-terminal')

    // Paired terminal on the LAN address.
    const settings = await remote('status')
    const address = Object.values(os.networkInterfaces()).flat().find(item => item && !item.internal && settings.addresses.includes(item.address))?.address
    assert.ok(address, 'A private IPv4 interface is required for the paired display')
    const listener = net.createServer()
    await new Promise((resolve, reject) => listener.once('error', reject).listen(0, address, resolve))
    const { port } = listener.address()
    await new Promise(resolve => listener.close(resolve))
    if (settings.enabled) await remote('disable')
    lan = (await remote('enable', { address, port })).url
    origins.add(lan)
    await pairDisplay(viewer.client, lan, (await remote('pair')).code)
    await visit(viewer, lan, '/ship/status')
    await settle(viewer)
    await emblem(viewer, 'header img[src="/eridion-logo.svg"]', 'paired-terminal')
    await shot(viewer, 'paired-terminal')

    // Favicon and manifest icons: the approved bytes, on both origins.
    const hash = async file => crypto.createHash('sha256').update(await fs.readFile(file)).digest('hex')
    const expected = { '/eridion-logo.svg': await hash(path.join(branding, 'eridion-logo.svg')), '/favicon.ico': await hash(path.join(branding, 'eridion-app-icon.ico')) }
    for (const name of await fs.readdir(path.join(branding, 'icons'))) expected['/icons/' + name] = await hash(path.join(branding, 'icons', name))
    report.served = {}
    for (const [display, origin] of [[owner, host.url], [viewer, lan]]) {
      const served = await evaluate(display, `(async () => {
        // The bytes go back to Node: a LAN origin is not a secure context,
        // so the browser has no crypto.subtle there.
        const digest = async url => { const r = await fetch(url); if (!r.ok) throw Error(url + ' ' + r.status); const bytes = new Uint8Array(await r.arrayBuffer()); let bin = ''; for (const b of bytes) bin += String.fromCharCode(b); return [r.headers.get('content-type'), btoa(bin)] }
        const manifest = await (await fetch('/manifest.json')).json()
        const out = { links: Array.from(document.querySelectorAll('link[rel=icon], link[rel=manifest], link[rel=apple-touch-icon]')).map(l => l.rel + ' ' + l.getAttribute('href')), name: manifest.name, files: {} }
        for (const url of ${JSON.stringify(Object.keys(expected))}.concat(manifest.icons.map(i => i.src))) out.files[url] = await digest(url)
        return out
      })()`)
      for (const [url, entry] of Object.entries(served.files)) {
        entry[1] = crypto.createHash('sha256').update(Buffer.from(entry[1], 'base64')).digest('hex')
        assert.equal(entry[1], expected[url], origin + url)
      }
      assert.ok(served.links.includes('icon /favicon.ico') && served.links.includes('icon /eridion-logo.svg'), 'favicon links: ' + served.links)
      assert.equal(served.name, 'ERIDION Terminal')
      assert.match(served.files['/eridion-logo.svg'][0], /^image\/svg\+xml/)
      report.served[origin === host.url ? 'main' : 'paired'] = served
    }

    // Small icons as they appear: favicon sizes and manifest icons, on the
    // terminal's black and on white.
    await evaluate(owner, `(async () => {
      const sheet = document.createElement('div'); sheet.style.cssText = 'position:fixed;inset:0;z-index:2147483647;background:#000'; document.body.append(sheet)
      const row = (bg, label) => { const d = document.createElement('div'); d.style.cssText = 'display:flex;align-items:flex-end;gap:18px;padding:16px;background:' + bg; d.dataset.row = label; sheet.append(d); return d }
      for (const [bg, label] of [['#000', 'dark'], ['#fff', 'light']]) {
        const d = row(bg, label)
        for (const s of [16, 24, 32, 48, 64]) { const i = new Image(s, s); i.src = '/favicon.ico'; d.append(i) }
        for (const s of [16, 32, 64, 128]) { const i = new Image(s, s); i.src = '/eridion-logo.svg'; d.append(i) }
        for (const f of ['icon-192x192.png', 'icon-maskable.png']) { const i = new Image(96, 96); i.src = '/icons/' + f; d.append(i) }
      }
      await Promise.all(Array.from(sheet.querySelectorAll('img')).map(i => i.decode()))
      return true
    })()`)
    await delay(300)
    await shot(owner, 'small-icons', { x: 0, y: 0, width: 900, height: 330 })
    // Counted on the dark row only: white is too close to the stars' hue.
    const icons = await palette(owner, await shot(owner, 'small-icons-dark-row', { x: 0, y: 0, width: 900, height: 160 }))
    assert.ok(icons.wings >= 200 && icons.stars >= 10, 'small icons keep their colours: ' + JSON.stringify(icons))
    report.smallIcons = icons

    assert.deepEqual(report.external, [])
    assert.deepEqual(report.exceptions, [])
    report.passed = true
  } finally {
    await fs.writeFile(path.join(output, 'report.json'), JSON.stringify(report, null, 2))
    if (lan && owner) await remote('disable').catch(() => {})
    for (const display of [viewer, owner]) if (display) await display.stop().catch(() => {})
    if (host) await host.stop().catch(() => {})
  }
}

main().catch(error => { console.error(error); process.exitCode = 1 })
