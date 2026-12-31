// The first launch (22 December, the maintainer's approved concept) in the
// rendered canonical launcher, on a synthetic profile and a simulated
// installation: every page at 1366 × 768 and in a narrow window, the boot
// animation's order, reduced motion, the keyboard, and the pages' measured
// typography, colours and layout against docs/design/first-launch/concept.html.
// No service, store or map server is contacted.
const assert = require('node:assert/strict')
const fs = require('node:fs/promises')
const path = require('node:path')
const { pathToFileURL } = require('node:url')
const { browser, delay, fixture, waitFor } = require('./g2d-visual.cjs')

const output = path.resolve('temp/g4i-first-run-visual')
const WIDE = [1366, 768]; const NARROW = [480, 860]
const SERVICES = ['frontier', 'edsm', 'edsm-reference', 'edastro', 'eddn', 'inara', 'spansh', 'elitebgs', 'raven', 'canonn']

async function main () {
  await fs.rm(output, { recursive: true, force: true })
  await fs.mkdir(output, { recursive: true })
  const report = { scope: 'Canonical launcher, synthetic profile, simulated installation and services', external: [], exceptions: [], requests: [], layouts: [], pages: [], ignition: [], fidelity: [], deviations: [] }
  let host, owner; let lines = ''; let shots = 0
  const evaluate = async expression => {
    const r = await owner.client.call('Runtime.evaluate', { expression, returnByValue: true, awaitPromise: true })
    if (r.exceptionDetails) throw Error(r.exceptionDetails.exception?.description || r.exceptionDetails.text)
    return r.result.value
  }
  const wait = async (expression, what) => {
    try { return await waitFor(() => evaluate(expression), 20000) } catch (error) { throw Error((what || expression) + ': ' + error.message) }
  }
  const page = name => wait('document.querySelector(".efl")?.dataset.firstLaunch===' + JSON.stringify(name), 'page ' + name)
  const has = value => wait('document.querySelector(".efl")?.innerText.toUpperCase().includes(' + JSON.stringify(value.toUpperCase()) + ')', 'text ' + value)
  const button = label => 'Array.from(document.querySelectorAll(".efl button")).find(n=>n.textContent.trim()===' + JSON.stringify(label) + ')'
  const press = async label => {
    await wait('!!(' + button(label) + ') && !(' + button(label) + ').disabled', 'button ' + label)
    await evaluate('(' + button(label) + ').click()')
  }
  const allow = async (name, value = 'Allow') => evaluate(`Array.from(document.querySelectorAll('.efl [aria-label="${name} permission"] button')).find(b=>b.textContent==='${value}').click()`)
  // decline leaves a service off: a new profile's page starts preselected
  // (22 December, final polish), which allows nothing by itself.
  const decline = async id => {
    await page('service:' + id)
    for (const name of ['Read', 'Write']) if (await evaluate(`!!document.querySelector('.efl [aria-label="${name} permission"]')`)) await allow(name, 'Off')
    await press('Continue →')
  }
  const type = async (id, value) => evaluate(`(()=>{const i=document.getElementById('${id}');Object.getOwnPropertyDescriptor(HTMLInputElement.prototype,'value').set.call(i,${JSON.stringify(value)});i.dispatchEvent(new Event('input',{bubbles:true}))})()`)
  const setup = async command => { const from = lines.length; host.child.stdin.write('setup ' + command + '\n'); await waitFor(() => lines.slice(from).includes('SETUP_DONE ' + command)) }
  const size = ([width, height], scale = 1) => owner.client.call('Emulation.setDeviceMetricsOverride', { width, height, deviceScaleFactor: scale, mobile: false })
  const capture = async (name, options = {}) => {
    const { data } = await owner.client.call('Page.captureScreenshot', { format: 'png', ...options })
    if (name) await fs.writeFile(path.join(output, name + '.png'), Buffer.from(data, 'base64'))
    return data
  }
  // Every page in both windows: no sideways scrolling, and all of the page
  // can be reached.
  const shot = async (name, { narrow = true } = {}) => {
    await evaluate('document.fonts.ready.then(()=>true)')
    const id = String(++shots).padStart(2, '0') + '-' + name
    for (const [suffix, box] of narrow ? [['', WIDE], ['-narrow', NARROW]] : [['', WIDE]]) {
      await size(box)
      await delay(500) // the page's entrance and the redrawn background
      const layout = await evaluate('(()=>{const e=document.querySelector(\'.efl\');const out=[...e.querySelectorAll(\'h1,p,button,input,.efl-terminal-frame,li,small,strong\')].filter(n=>{const r=n.getBoundingClientRect();return r.width>0&&(r.left<-1||r.right>innerWidth+1)}).map(n=>n.tagName+\':\'+n.textContent.slice(0,40));return {scrollWidth:e.scrollWidth,clientWidth:e.clientWidth,out,zoom:e.offsetWidth/e.getBoundingClientRect().width}})()')
      report.layouts.push({ page: id, width: box[0], ...layout })
      assert.ok(layout.scrollWidth <= layout.clientWidth + 1, `${id}: sideways scrolling at ${box[0]} px`)
      assert.deepEqual(layout.out, [], `${id}: content outside the window at ${box[0]} px`)
      // The whole page, also where it is taller than the window.
      // The concept has more room from 780 px of height, so measure again.
      for (let height = box[1], i = 0; i < 4; i++) {
        const full = Math.ceil(await evaluate('document.querySelector(".efl").scrollHeight'))
        if (full <= height) break
        height = full
        await size([box[0], height])
        await delay(250)
      }
      await capture(id + suffix)
    }
    await size(WIDE)
    report.pages.push(id)
  }
  const open = async () => {
    await owner.client.call('Page.navigate', { url: host.url + '/launcher' })
    await wait('document.readyState==="complete" && !!document.querySelector(".efl, .go-launcher")', 'launcher')
  }
  const start = async (env = {}) => {
    for (const [k, v] of Object.entries({ ERIDION_FIRST_RUN_JOURNALS: '', ERIDION_FIRST_RUN_CONTROLS: '', ...env })) process.env[k] = v
    if (host) await host.stop()
    lines = ''
    host = await fixture('G2E', '', path.resolve('tests/testdata/g4i-physical'), false, { firstRun: true })
    host.child.stdout.on('data', data => { lines += data; for (const m of String(data).matchAll(/SETUP_REQUEST (\S+)/g)) report.requests.push(m[1]) })
  }
  const motion = value => owner.client.call('Emulation.setEmulatedMedia', { features: [{ name: 'prefers-reduced-motion', value }] })

  try {
    owner = await browser(output, { motion: true })
    owner.client.on(event => {
      if (event.method === 'Runtime.exceptionThrown') report.exceptions.push(event.params.exceptionDetails?.exception?.description || event.params.exceptionDetails?.text)
      if (event.method !== 'Fetch.requestPaused') return
      const { requestId, request } = event.params
      const local = request.url.startsWith(host.url + '/') || /^(data|blob|file):/.test(request.url)
      if (!local) report.external.push(new URL(request.url).host)
      owner.client.call(local ? 'Fetch.continueRequest' : 'Fetch.failRequest', local ? { requestId } : { requestId, errorReason: 'BlockedByClient' }).catch(() => {})
    })
    await owner.client.call('Runtime.enable')
    await owner.client.call('Fetch.enable', { patterns: [{ urlPattern: '*' }] })
    await motion('no-preference')
    await size(WIDE)

    // ---- The welcome page and its animation (the check is still running).
    await start({ ERIDION_FIRST_RUN_JOURNALS: 'none' })
    await open()
    await page('boot')
    // The CSS animations are stopped and moved through their own timeline,
    // so every frame of the recording is exact.
    await wait('!document.querySelector(".efl-boot-held")', 'the page is visible')
    const seek = at => evaluate(`(()=>{const list=document.getAnimations().filter(a=>a.effect?.target?.closest?.('.efl'));for(const a of list){a.pause();a.currentTime=${at}}
      const o=n=>Number(getComputedStyle(n).opacity);return {stars:[...document.querySelectorAll('.efl-boot-star')].map(o),reveal:[...document.querySelectorAll('.efl-boot-reveal')].map(o)}})()`)
    await size([760, 760])
    const frames = []
    for (let at = 0; at <= 2400; at += 40) {
      const state = await seek(at)
      report.ignition.push({ at, ...state })
      state.stars.forEach((v, i) => {
        const ignites = 450 + 150 * i
        if (at <= ignites) assert.equal(v, 0, `star ${i + 1} is dark at ${at} ms`)
        if (at >= ignites + 170) assert.equal(v, 1, `star ${i + 1} is lit at ${at} ms`)
      })
      assert.equal(state.reveal.length, 2, 'the route, and both wings')
      assert.equal(state.reveal[0], state.reveal[1], `route and wings appear together at ${at} ms`)
      if (at <= 1700) assert.deepEqual(state.reveal, [0, 0], `no route or wing before the last star has finished (${at} ms)`)
      if (at >= 1930) assert.deepEqual(state.reveal, [1, 1])
      frames.push(await capture())
    }
    const emblem = await evaluate('(()=>{const s=document.querySelector(\'.efl-boot-emblem\');return {paths:[...s.querySelectorAll(\'path\')].map(p=>p.getAttribute(\'d\')),route:s.querySelector(\'polyline\').getAttribute(\'points\'),stars:[...s.querySelectorAll(\'circle\')].map(c=>[\'cx\',\'cy\',\'r\'].map(k=>c.getAttribute(k)).join()),colours:[...new Set([...s.querySelectorAll(\'[fill],[stroke]\')].flatMap(n=>[n.getAttribute(\'fill\'),n.getAttribute(\'stroke\')]).filter(v=>/^#/.test(v||\'\')))].sort(),filter:[...s.querySelectorAll(\'.efl-boot-star,.efl-boot-reveal\')].map(n=>getComputedStyle(n).filter)}})()')
    const master = await fs.readFile('resources/branding/eridion-logo.svg', 'utf8')
    for (const d of emblem.paths) assert.ok(master.includes('d="' + d + '"'), 'approved geometry')
    assert.ok(master.includes('points="' + emblem.route + '"'))
    assert.equal(emblem.stars.length, 7)
    assert.deepEqual(emblem.colours, ['#8CCFE9', '#D9F6FF', '#FA9600'])
    // An ended animation may report its neutral filter instead of "none".
    const neutral = f => f === 'none' || (/^brightness\(1\) drop-shadow\(rgba\(\d+, \d+, \d+, 0\) 0px 0px 0px\)$/.test(f))
    report.emblemFilters = [...new Set(emblem.filter)]
    assert.ok(emblem.filter.every(neutral), 'no lasting glow or tint: ' + report.emblemFilters.join(' | '))
    for (const at of [0, 600, 1160, 1680, 1800, 2400]) { await seek(at); await capture('boot-frame-' + String(at).padStart(4, '0')) }
    await fs.writeFile(path.join(output, 'boot-animation.webm'), await record(frames, evaluate))
    await open() // plays for real again
    await page('boot')
    await has('Checking')
    // The composition is centred and complete in the window, at usual sizes
    // without scrolling, and stays where it is while the checks change.
    await wait('Number(getComputedStyle(document.querySelector(".efl-boot-reveal")).opacity)===1', 'the ignition')
    await delay(600)
    const centred = () => evaluate('(()=>{const m=s=>{const r=document.querySelector(s).getBoundingClientRect();return [r.left+r.width/2,r.top+r.height/2]};const l=[...document.querySelectorAll(".efl-boot-emblem path,.efl-boot-emblem circle")].map(n=>n.getBoundingClientRect());const e=document.querySelector(".efl");return {x:m(".efl-boot-block")[0]-innerWidth/2,checks:m(".efl-boot-checks")[0]-innerWidth/2,rings:m(".efl-boot-ring")[0]-innerWidth/2,y:m(".efl-boot-block")[1]-innerHeight/2,ring:m(".efl-boot-ring"),emblem:[(Math.min(...l.map(r=>r.left))+Math.max(...l.map(r=>r.right)))/2,(Math.min(...l.map(r=>r.top))+Math.max(...l.map(r=>r.bottom)))/2],title:document.querySelector(".efl-boot-title").getBoundingClientRect().top,scrolls:e.scrollHeight>e.clientHeight}})()')
    report.centring = []
    for (const box of [WIDE, NARROW, [1920, 1040], [1392, 743], [1264, 641], [1008, 561], [640, 420]]) {
      await size(box); await delay(150)
      const v = await centred(); report.centring.push({ box, ...v })
      const at = box.join(' × ')
      assert.ok([v.x, v.checks, v.rings].every(x => Math.abs(x) <= 1), at + ': centred across')
      assert.ok(Math.abs(v.emblem[0] - v.ring[0]) <= 1.5 && Math.abs(v.emblem[1] - v.ring[1]) <= 2.5, at + ': the emblem is centred in its ring')
      assert.equal(v.scrolls, box[1] < 480, at + ': scrolls only where the window is too low')
      if (!v.scrolls) assert.ok(Math.abs(v.y) <= 1.5, at + ': centred down')
    }
    await size(WIDE)
    await shot('welcome-checking')

    // ---- Reduced motion: complete at once.
    await motion('reduce')
    await open()
    await page('boot')
    assert.deepEqual(await evaluate('[...document.querySelectorAll(\'.efl-boot-star,.efl-boot-reveal\')].map(n=>Number(getComputedStyle(n).opacity))'), Array(10).fill(1), 'the emblem is complete without the ignition')
    await shot('welcome-reduced-motion', { narrow: false })
    await motion('no-preference')

    // ---- Discovery.
    await setup('game failed')
    await has('Check failed')
    await delay(2800) // the emblem of this visit
    await shot('welcome-check-failed')
    await setup('game not_found')
    await press('Check again')
    await page('no-game')
    await shot('game-not-found')
    await press('Not installed')
    await page('not-installed')
    assert.deepEqual(await evaluate('[...document.querySelectorAll(".efl button")].map(b=>b.textContent)'), ['Close'])
    await shot('game-not-installed')
    // Located by hand: a wrong folder is explained, the right one continues.
    await open()
    await page('no-game')
    await setup('folder empty')
    await press('Locate game')
    await has('was not found in this folder')
    await shot('game-wrong-folder')
    await setup('game verified')
    await setup('install')
    await press('Locate game')
    await page('no-journal')
    await shot('journal-question')
    await press('No')
    await shot('journal-run-game')
    await open()
    await page('no-journal')
    await press('Yes')
    await page('journal')
    await shot('journal-folder')
    await setup('folder empty')
    await press('Browse…')
    await has('no Elite Dangerous journal files')
    await shot('journal-folder-invalid')
    await setup('folder journals-found')
    await setup('journal {"timestamp":"2026-12-16T10:00:00Z","event":"Fileheader","part":1,"gameversion":"4.5.0.1","build":"r1 "}')
    await press('Browse…')
    await wait('document.getElementById("efl-journal").value.endsWith("journals-found") && !document.querySelector(".efl-field-error")', 'the found folder')
    await press('Continue →')
    await page('no-commander')
    await shot('commander-not-found')
    for (const [fid, name, system] of [['SYNTHETIC-A', 'Fixture Pilot', 'Fixture Alpha'], ['SYNTHETIC-B', 'Fixture Navigator', 'Fixture Beta']]) {
      // Both in one write would be read together; two sessions of one log.
      await setup(`journal {"timestamp":"2026-12-16T10:01:00Z","event":"LoadGame","FID":"${fid}","Commander":"${name}","Odyssey":true}`)
      await setup(`journal {"timestamp":"2026-12-16T10:01:01Z","event":"Location","StarSystem":"${system}","SystemAddress":1,"StarPos":[0,0,0]}`)
    }
    await setup('journal {"timestamp":"2026-12-16T11:00:00Z","event":"Shutdown"}')
    await wait('fetch("/").then(()=>true)')
    await press('Check again')
    await page('commander')
    await shot('commander-choice')
    await evaluate('[...document.querySelectorAll(".efl-commanders button")].find(b=>b.textContent.includes("Fixture Pilot")).click()')
    await press('Continue →')
    await page('portrait')
    await shot('commander-portrait')
    await press('Choose picture')
    await wait('!!document.querySelector(".efl-portrait-frame img")', 'the chosen picture')
    await shot('commander-portrait-chosen')
    await press('Remove picture')
    await wait('!document.querySelector(".efl-portrait-frame img")', 'no picture again')

    // ---- The keyboard: visible focus, and Enter continues.
    for (let i = 0; i < 12 && await evaluate('document.activeElement?.textContent') !== 'Skip'; i++) {
      for (const kind of ['rawKeyDown', 'keyUp']) await owner.client.call('Input.dispatchKeyEvent', { type: kind, key: 'Tab', code: 'Tab', windowsVirtualKeyCode: 9 })
    }
    assert.equal(await evaluate('document.activeElement.textContent'), 'Skip')
    assert.match(await evaluate('(()=>{const s=getComputedStyle(document.activeElement);return s.outlineStyle+" "+s.outlineWidth+" "+s.outlineColor})()'), /^solid 2px rgb\(140, 207, 233\)$/)
    await owner.client.call('Input.dispatchKeyEvent', { type: 'keyDown', key: 'Enter', code: 'Enter', windowsVirtualKeyCode: 13, text: '\r' })
    await owner.client.call('Input.dispatchKeyEvent', { type: 'keyUp', key: 'Enter', code: 'Enter', windowsVirtualKeyCode: 13 })
    await page('services')
    await shot('services-introduction')

    // ---- Every service of a new profile: preselected, and off once declined.
    await press('Continue →')
    report.requests.length = 0
    for (const id of SERVICES) {
      await page('service:' + id)
      assert.equal(await evaluate('document.querySelectorAll(".efl-sel-off,.efl-chip:not(.efl-selected)").length'), 0, id + ' is preselected')
      assert.ok(await evaluate('document.querySelectorAll(".efl-sel-on").length') > 0)
      await shot('service-' + id)
      // An account service can be passed without credentials.
      if (id === 'frontier' || id === 'inara') await press('Skip service')
      else await decline(id)
    }
    await page('routing')
    assert.deepEqual(report.requests, [], 'declined services are not contacted')
    await shot('routing-spansh-off')

    // ---- Accounts. Back returns to a service without losing the others,
    // and shows the player's own answer, not the proposal.
    for (let i = SERVICES.length - 1; i >= 0; i--) {
      await press('← Back'); await page('service:' + SERVICES[i])
      assert.equal(await evaluate('document.querySelectorAll(".efl-sel-on,.efl-chip.efl-selected,.efl input").length'), 0, SERVICES[i] + ' stays off')
    }
    await allow('Read')
    await press('Connect Frontier ↗')
    await has('Waiting for your sign-in')
    await shot('service-frontier-waiting')
    await setup('signin decline')
    await has('Connection could not be authorized')
    await shot('service-authentication-unsuccessful')
    await press('Try again')
    await has('Waiting for your sign-in')
    await setup('signin accept')
    await has('Account connected')
    await shot('service-frontier-connected')
    await press('Continue →')
    await page('service:edsm')
    await setup('service www.edsm.net refuse')
    await allow('Read')
    await allow('Write')
    await press('Travel'); await press('Exploration')
    await wait('!!document.getElementById("efl-key")', 'credential fields')
    await shot('service-edsm-credentials')
    await type('efl-key', 'SYNTHETIC-WRONG-KEY')
    await press('Save')
    await has('did not accept this key')
    assert.equal(await evaluate('document.getElementById("efl-key").value'), 'SYNTHETIC-WRONG-KEY', 'kept for correction')
    assert.equal(await evaluate('document.getElementById("efl-key").type'), 'password')
    assert.equal(await evaluate('JSON.stringify([Object.entries(localStorage),Object.entries(sessionStorage)]).includes("SYNTHETIC-WRONG-KEY")'), false, 'never in browser storage')
    await shot('service-edsm-key-refused')
    await allow('Read', 'Off'); await allow('Write', 'Off')
    await press('Continue →')
    await page('service:edsm-reference'); await press('Continue →')
    await page('service:edastro')
    await allow('Write')
    await press('Biology')
    await shot('service-edastro-write')
    await press('Continue →')
    await page('service:eddn')
    await allow('Write')
    assert.deepEqual(await evaluate('[...document.querySelectorAll(".efl-chip")].map(b=>b.textContent)'), ['Travel', 'Exploration', 'Commodities', 'Shipyard', 'Outfitting'])
    await allow('Write', 'Off')
    await press('Continue →')
    await page('service:inara')
    await setup('service inara.cz offline')
    await allow('Read')
    await type('efl-key', 'SYNTHETIC-KEY')
    await press('Save')
    await has('This service is currently unavailable')
    await shot('service-unavailable')
    await press('Skip service')
    for (const id of ['spansh', 'elitebgs', 'raven', 'canonn']) { await page('service:' + id); await press('Continue →') }
    await page('routing')

    // ---- Routing and the key bindings.
    await press('Allow Spansh Read')
    await wait('!(' + button('Set up auto-routing') + ').disabled', 'Spansh allowed')
    await shot('routing')
    await press('Set up auto-routing')
    await page('bindings')
    await shot('bindings-prepare')
    await setup('running on')
    await press('Check bindings')
    await has('Close Elite Dangerous before applying')
    await shot('bindings-game-running')
    await setup('running off')
    await press('Check again')
    await wait('document.querySelectorAll(".efl-changes li").length>0', 'the exact changes')
    report.bindingChanges = await evaluate('[...document.querySelectorAll(".efl-changes li")].map(l=>l.textContent)')
    await shot('bindings-review')
    await setup('bindings KeyboardMouseOnly.binds') // edited after the preview
    await press('Apply binding changes')
    await has('The changes could not be saved')
    await shot('bindings-unsuccessful')
    await press('Try again')
    await wait('document.querySelectorAll(".efl-changes li").length>0', 'the new preview')
    await press('Apply binding changes')
    await has('Bindings ready')
    assert.equal(await evaluate('(' + button('Continue →') + ').disabled'), true, 'game input is not granted silently')
    await shot('bindings-ready')
    await allow('Game input')
    await shot('bindings-input-allowed', { narrow: false })
    await press('Continue →')

    // ---- Interrupted: the same page again, nothing granted meanwhile.
    await page('galaxy')
    await open()
    await page('galaxy')
    await shot('galaxy-map')
    await press('Enable Galaxy Map')
    await page('finish')
    assert.equal(await evaluate('/choices are saved/i.test(document.querySelector(".efl").innerText)'), false)
    await wait('document.querySelector(".efl-summary").innerText.toUpperCase().includes("READY")', 'auto-routing ready')
    report.summary = await evaluate('document.querySelector(".efl-summary").innerText')
    await shot('summary')
    await press('Finish setup →')
    await page('complete')
    await has('Your choices are saved')
    await delay(450)
    await capture(String(++shots).padStart(2, '0') + '-complete')
    await wait('!!document.querySelector(".go-launcher .go-launcher-actions")', 'the usual launcher')
    await delay(500)
    await capture(String(++shots).padStart(2, '0') + '-launcher')
    await open()
    await wait('!!document.querySelector(".go-launcher .go-launcher-actions")', 'the usual launcher after a reload')
    assert.equal(await evaluate('!!document.querySelector(".efl")'), false)
    // The settings name a connection of unknown type and offer the override.
    await setup('cost unknown')
    const plain = label => 'Array.from(document.querySelectorAll(".go-launcher button")).find(n=>n.textContent.trim()===' + JSON.stringify(label) + ')'
    await evaluate(plain('Settings') + '.click()')
    await wait('!!' + plain('Galaxy Map')); await evaluate(plain('Galaxy Map') + '.click()')
    await wait('!!document.querySelector("[data-map-connection=unknown]")', 'the unknown connection')
    await delay(500)
    await capture(String(++shots).padStart(2, '0') + '-settings-connection-unknown')
    const allowed = new Set(['auth.frontierstore.net/token', 'companion.orerve.net/profile', 'www.edsm.net/api-logs-v1/get-logs', 'inara.cz/inapi/v1/'])
    const other = [...new Set(report.requests)].filter(r => !allowed.has(r) && !/^(spansh\.co\.uk|companion\.orerve\.net)\//.test(r))
    assert.deepEqual(other, [], 'only services allowed on their page were contacted')

    // ---- A platform without game input (Linux), and one commander.
    await start({ ERIDION_FIRST_RUN_CONTROLS: 'none' })
    await setup('game verified')
    await open()
    await page('portrait')
    await press('Skip'); await press('Continue →')
    for (const id of SERVICES) await decline(id)
    await has('Auto-routing unavailable')
    await shot('routing-unavailable')

    // ---- The approved concept beside it.
    await fidelity({ start, setup, open, page, press, decline, evaluate, owner, report, wait, size })

    assert.deepEqual(report.external, [])
    assert.deepEqual(report.exceptions, [])
    report.passed = true
  } finally {
    if (!report.passed && owner) await capture('failure').catch(() => {})
    await fs.writeFile(path.join(output, 'report.json'), JSON.stringify(report, null, 2))
    if (owner) await owner.stop()
    if (host) await host.stop()
  }
}

// record turns the frames into a short film at their own speed (25 frames
// per second), in the page itself: no extra program is needed.
async function record (frames, evaluate, { type = 'png', interval = 40 } = {}) {
  await evaluate('window.eflFrames=[]')
  for (const f of frames) await evaluate('window.eflFrames.push(' + JSON.stringify(f) + ').toString()')
  const data = await evaluate(`(async()=>{
    const images=await Promise.all(window.eflFrames.map(f=>new Promise((resolve,reject)=>{const i=new Image();i.onload=()=>resolve(i);i.onerror=reject;i.src='data:image/${type};base64,'+f})));
    const c=document.createElement('canvas');c.width=images[0].width;c.height=images[0].height;const x=c.getContext('2d');x.drawImage(images[0],0,0);
    const r=new MediaRecorder(c.captureStream(25),{mimeType:'video/webm',videoBitsPerSecond:4000000});const parts=[];r.ondataavailable=e=>parts.push(e.data);
    const ended=new Promise(resolve=>{r.onstop=resolve});r.start();const began=performance.now();
    await new Promise(resolve=>{const draw=()=>{const n=Math.min(images.length-1,Math.floor((performance.now()-began)/${interval}));x.drawImage(images[n],0,0);if(performance.now()-began>images.length*${interval}+900)resolve();else setTimeout(draw,8)};draw()});
    r.stop();await ended;const b=new Uint8Array(await new Blob(parts).arrayBuffer());let s='';for(let i=0;i<b.length;i+=32768)s+=String.fromCharCode(...b.subarray(i,i+32768));delete window.eflFrames;return btoa(s)})()`)
  return Buffer.from(data, 'base64')
}

// fidelity compares the same elements of the concept and the application on
// the same page and window: typography, colours and boxes must be equal.
async function fidelity ({ start, setup, open, page, press, decline, evaluate, owner, report, wait, size }) {
  const parts = ['.header', '.brand', '.brand img', '.brand span', '.header-right', '.shell', '.footer', '.progress-item.active span', '.progress-item.active i', '.eyebrow', 'h1', '.lead', '.terminal-frame', '.portrait-frame', '.btn.primary', '.btn.ghost', '.btn.subtle', '.service-index .dash.current', '.permission', '.perm-title', '.perm-text', '.choice', '.choice button', '.notice', '.flow-line', '.symbol', '.map-panel', '.map-label', '.route-track', '.route-node.target i', '.emblem-wrap', '.boot-emblem', '.boot-ring', '.boot-title', '.boot-title strong', '.boot-title span', '.boot-line', '.boot-meter']
  const styles = ['font-size', 'font-weight', 'letter-spacing', 'line-height', 'color', 'background-color', 'border-top-color', 'border-top-width', 'text-transform', 'clip-path', 'padding-top', 'padding-left', 'box-shadow', 'text-shadow']
  const measure = prefix => evaluate(`(()=>{const p=${JSON.stringify(prefix)};const root=p?document.querySelector('.efl'):document;const out={};
    for(const s of ${JSON.stringify(parts)}){const q=p?s.replace(/\\.([a-z])/g,'.efl-$1'):s;const n=root.querySelector(q);if(!n){out[s]=null;continue}
    const r=n.getBoundingClientRect();const c=getComputedStyle(n);out[s]={text:n.textContent.trim(),box:[r.left,r.top,r.width,r.height].map(v=>Math.round(v*10)/10),style:Object.fromEntries(${JSON.stringify(styles)}.map(k=>[k,c.getPropertyValue(k)]))}}return out})()`)
  const concept = {}
  const pages = [['boot', 'boot'], ['portrait', 'portrait'], ['services', 'services'], ['service:0', 'service:frontier'], ['service:1', 'service:edsm'], ['service:3', 'service:edastro'], ['routing', 'routing'], ['galaxy', 'galaxy']]
  const source = await fs.readFile('docs/design/first-launch/concept.html', 'utf8')
  assert.ok(source.includes('ERIDION — First launch concept'))
  // Without scrollbars on both sides: the application's is thinner.
  const settle = () => evaluate('if(!document.getElementById("bare")){const s=document.createElement("style");s.id="bare";s.textContent="*{scrollbar-width:none!important}";document.head.append(s)};document.fonts.ready.then(()=>new Promise(r=>setTimeout(()=>{for(const a of document.getAnimations()){try{a.finish()}catch{a.pause();a.currentTime=0}}r(true)},700)))')
  for (const box of [WIDE, NARROW]) {
    await size(box)
    await owner.client.call('Page.navigate', { url: pathToFileURL(path.resolve('docs/design/first-launch/concept.html')).href })
    await wait('document.readyState==="complete" && typeof reset==="function"', 'the concept')
    await evaluate('document.querySelector("#demoToggle").style.display="none"')
    for (const [id] of pages) {
      // The maintainer's later decision (final polish): new profiles start
      // with everything preselected; the concept drew them off.
      const all = 'for(const s of services){const c=state.services[s.id];c.read=!!s.read;c.write=!!s.write;c.cats=(s.cats||[]).map(([id])=>id)};'
      if (id === 'boot') await evaluate('clearTimeout(timer);reset();clearTimeout(timer);true')
      else await evaluate(`clearTimeout(timer);el('jump').value=${JSON.stringify(id)};el('jumpBtn').onclick();${all}render();history.push({screen:'services',service:0});render();true`)
      await settle()
      concept[box[0] + id] = await measure('')
      const { data } = await owner.client.call('Page.captureScreenshot', { format: 'png' })
      await fs.writeFile(path.join(output, `concept-${id.replace(':', '-')}-${box[0]}.png`), Buffer.from(data, 'base64'))
    }
  }
  await start({})
  await size(WIDE)
  await open()
  const both = async (id, target) => {
    await page(target)
    for (const box of [WIDE, NARROW]) {
      await size(box)
      await settle()
      const ours = await measure('efl-'); const theirs = concept[box[0] + id]
      for (const part of parts) {
        const a = theirs[part]; const b = ours[part]
        if (!a || !b) { if (!!a !== !!b) report.fidelity.push({ page: target, width: box[0], part, only: a ? 'concept' : 'application' }); continue }
        for (const k of styles) if (a.style[k] !== b.style[k]) report.deviations.push({ page: target, width: box[0], part, property: k, concept: a.style[k], application: b.style[k] })
        // Position follows the length of real texts (the commander's name,
        // the added sentences); the size of an unchanged element does not.
        const resized = [2, 3].some(i => Math.abs(a.box[i] - b.box[i]) > 1.5)
        const moved = a.box.some((v, i) => Math.abs(v - b.box[i]) > 1.5)
        if (moved) (a.text === b.text && resized && !['.shell', '.terminal-frame'].includes(part) ? report.deviations : report.fidelity).push({ page: target, width: box[0], part, property: 'box', concept: a.box, application: b.box, sameText: a.text === b.text })
      }
      const { data } = await owner.client.call('Page.captureScreenshot', { format: 'png' })
      await fs.writeFile(path.join(output, `application-${target.replace(':', '-')}-${box[0]}.png`), Buffer.from(data, 'base64'))
    }
    await size(WIDE)
  }
  await wait('!document.querySelector(".efl-boot-held")', 'the page is visible')
  await both('boot', 'boot')
  await setup('game verified')
  await both('portrait', 'portrait')
  await press('Skip')
  await both('services', 'services')
  await press('Continue →')
  for (const id of SERVICES) {
    await page('service:' + id)
    const i = { frontier: 'service:0', edsm: 'service:1', edastro: 'service:3' }[id]
    if (i) await both(i, 'service:' + id)
    if (id === 'spansh') await press('Continue →')
    else await decline(id)
  }
  await wait('!!document.querySelector(".efl-route-panel") && !(' + 'Array.from(document.querySelectorAll(".efl button")).find(n=>n.textContent==="Set up auto-routing")' + ')?.disabled', 'routing')
  await both('routing', 'routing')
  await press('Not now')
  await both('galaxy', 'galaxy')
  assert.deepEqual(report.deviations, [], 'the application follows the approved concept')
}

if (require.main === module) main().catch(error => { console.error(error); process.exitCode = 1 })
module.exports = { record }
