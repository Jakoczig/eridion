// The first launch in the real Windows program (22 December, final polish):
// the packaged executable is started as Explorer starts it, on synthetic
// folders, and filmed from before its first window. Its own web view is then
// asked, through WebView2's debugging port, what it shows. Checked here,
// because no browser suite can: no console window, the animation's start in
// the native window, centring at several display sizes and scales, reduced
// motion as Windows reports it, and the move of the web view's data into the
// profile over several starts. No account, service or game is involved.
//
// Usage (Windows): node scripts/testing/g4i-native-first-launch.cjs <executable>
const assert = require('node:assert/strict')
const { execFileSync, spawn, spawnSync } = require('node:child_process')
const fs = require('node:fs')
const os = require('node:os')
const path = require('node:path')
const { browser, cdp, delay } = require('./g2d-visual.cjs')
const { record: film } = require('./g4i-first-run-visual.cjs')

const output = path.resolve('temp/g4i-native-first-launch')
const PORT = 9333
const report = { console: {}, runs: [], migration: [], notes: [] }

// peSubsystem reads the program's own header: 2 is a windowed program, 3 one
// with a console.
function peSubsystem (file) {
  const b = Buffer.alloc(4096); const f = fs.openSync(file, 'r'); fs.readSync(f, b, 0, 4096, 0); fs.closeSync(f)
  const pe = b.readUInt32LE(0x3c)
  assert.equal(b.toString('latin1', pe, pe + 4), 'PE\0\0')
  return b.readUInt16LE(pe + 24 + 68)
}

async function main () {
  const exe = path.resolve(process.argv[2])
  const work = fs.mkdtempSync(path.join(os.tmpdir(), 'eridion-native-'))
  fs.rmSync(output, { recursive: true, force: true }); fs.mkdirSync(output, { recursive: true })
  const probe = path.join(work, 'probe.exe')
  execFileSync(path.join(process.env.SystemRoot, 'Microsoft.NET/Framework64/v4.0.30319/csc.exe'), ['/nologo', '/platform:x64', '/r:System.Drawing.dll', '/out:' + probe, path.resolve('scripts/testing/native-probe.cs')], { stdio: 'inherit' })
  const ask = (...args) => { const r = spawnSync(probe, args.map(String), { encoding: 'utf8' }); report.notes.push(args.join(' ') + ' → ' + r.status + ': ' + (r.stdout + r.stderr).trim()); return r.status === 0 }
  const stopAll = async () => { spawnSync('taskkill', ['/F', '/T', '/IM', path.basename(exe)]); await delay(1500) }
  const journals = path.join(work, 'journals'); fs.mkdirSync(journals)

  // start films a launch and, meanwhile, reads the page through `inside`.
  const start = async (name, args, { env = {}, time = 7000, inside }) => {
    const folder = path.join(work, 'frames-' + name)
    const child = spawn(probe, ['record', folder, String(time), exe, ...args], { env: { ...process.env, ...env, WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS: `--remote-debugging-port=${PORT} --remote-allow-origins=*` }, stdio: 'inherit' })
    const ended = new Promise(resolve => child.once('exit', resolve))
    let page
    for (const until = Date.now() + 30000; !page && Date.now() < until;) {
      const list = await fetch(`http://127.0.0.1:${PORT}/json`).then(r => r.json()).catch(() => [])
      page = list.find(t => t.type === 'page' && /\/launcher$/.test(t.url))
      if (!page) await delay(40)
    }
    assert.ok(page, name + ': the launcher page did not open')
    const client = cdp(page.webSocketDebuggerUrl); await client.ready
    const evaluate = async expression => {
      const r = await client.call('Runtime.evaluate', { expression, returnByValue: true, awaitPromise: true })
      if (r.exceptionDetails) throw Error(r.exceptionDetails.exception?.description || r.exceptionDetails.text)
      return r.result.value
    }
    const value = await inside(evaluate)
    await ended
    const seen = JSON.parse(fs.readFileSync(path.join(folder, 'record.json'), 'utf8'))
    return { value, seen, folder, evaluate, client }
  }

  // Watches the welcome page from as early as possible until the emblem is
  // complete, then measures it.
  const WATCH = `(async()=>{
    const until=async(f,ms)=>{const end=performance.now()+ms;for(;;){const v=f();if(v)return v;if(performance.now()>end)return null;await new Promise(r=>setTimeout(r,15))}};
    const shell=await until(()=>document.querySelector('.efl-boot-shell'),15000);if(!shell)return {missing:true};
    const o=n=>Number(getComputedStyle(n).opacity);const list=[];
    const sample=()=>({at:Math.round(performance.now()),visible:document.visibilityState,held:!!document.querySelector('.efl-boot-held'),stars:[...document.querySelectorAll('.efl-boot-star')].map(o),reveal:[...document.querySelectorAll('.efl-boot-reveal')].map(o)});
    list.push(sample());
    await until(()=>{const s=sample();list.push(s);return s.reveal.length&&s.reveal.every(v=>v===1)&&s.stars.every(v=>v===1)},8000);
    await new Promise(r=>setTimeout(r,250));
    const box=s=>{const n=document.querySelector(s);if(!n)return null;const r=n.getBoundingClientRect();return [r.left,r.top,r.width,r.height].map(v=>Math.round(v*100)/100)};
    const art=[...document.querySelectorAll('.efl-boot-emblem path,.efl-boot-emblem circle')].map(n=>n.getBoundingClientRect());
    const l=Math.min(...art.map(r=>r.left)),t=Math.min(...art.map(r=>r.top)),r=Math.max(...art.map(r=>r.right)),b=Math.max(...art.map(r=>r.bottom));
    const e=document.querySelector('.efl');
    return {samples:list,page:e.dataset.firstLaunch,reducedMotion:matchMedia('(prefers-reduced-motion: reduce)').matches,viewport:[innerWidth,innerHeight],scale:devicePixelRatio,scroll:[e.scrollWidth,e.clientWidth,e.scrollHeight,e.clientHeight],block:box('.efl-boot-block'),ring:box('.efl-boot-ring'),emblem:[l,t,r-l,b-t].map(v=>Math.round(v*100)/100),title:box('.efl-boot-title')}})()`
  const centre = b => [b[0] + b[2] / 2, b[1] + b[3] / 2]

  const encode = async (run, name) => {
    const names = fs.readdirSync(run.folder).filter(f => f.endsWith('.jpg')).sort()
    // From just before the program's first window, 30 ms apart.
    const first = run.seen.windows.find(w => w.own && w.width > 300)?.at ?? 0
    const times = run.seen.times; const frames = []
    for (let at = Math.max(0, first - 300), i = 0; at < times[times.length - 1] && frames.length < 200; at += 30) {
      while (i + 1 < times.length && times[i + 1] <= at) i++
      frames.push(fs.readFileSync(path.join(run.folder, names[i])).toString('base64'))
    }
    const tool = await browser(output)
    try {
      const evaluate = async expression => { const r = await tool.client.call('Runtime.evaluate', { expression, returnByValue: true, awaitPromise: true }, 120000); if (r.exceptionDetails) throw Error(r.exceptionDetails.exception?.description || r.exceptionDetails.text); return r.result.value }
      fs.writeFileSync(path.join(output, name + '.webm'), await film(frames, evaluate, { type: 'jpeg', interval: 30 }))
    } finally { await tool.stop() }
    return first
  }

  // Shows single frames of the film at chosen moments after the ignition.
  const stills = (run, name) => {
    const begun = run.value.samples.find(s => !s.held)
    const offset = run.value.origin + (begun?.at ?? 0) - run.seen.epoch
    for (const after of [0, 550, 1000, 1450, 1720, 1800, 2300]) {
      const at = run.seen.times.findIndex(t => t >= offset + after)
      if (at >= 0) fs.copyFileSync(path.join(run.folder, 'frame-' + String(at).padStart(4, '0') + '.jpg'), path.join(output, `${name}-${String(after).padStart(4, '0')}ms.jpg`))
    }
  }

  const check = (run, name, { animated }) => {
    const v = run.value
    const summary = { name, screen: run.seen.screen, geometry: run.seen.geometry, windows: run.seen.windows, viewport: v.viewport, scale: v.scale, reducedMotion: v.reducedMotion, scroll: v.scroll, block: v.block, ring: v.ring, emblem: v.emblem, samples: v.samples.length, first: v.samples[0], timeline: v.samples.filter((s, i) => i % 6 === 0) }
    report.runs.push(summary)
    assert.equal(v.page, 'boot', name + ': still on the welcome page')
    assert.equal(v.reducedMotion, !animated, name + ': the web view follows the Windows animation setting')
    if (animated) {
      assert.ok(v.samples[0].stars.every(o => o === 0) && v.samples[0].reveal.every(o => o === 0), name + ': dark when the page opens')
      for (const s of v.samples) {
        assert.ok(s.stars.every((o, i) => i === 0 || o === 0 || s.stars[i - 1] > 0), name + ': the stars ignite in order')
        assert.equal(s.reveal[0], s.reveal[1], name + ': route and wings together')
        if (s.reveal[0] > 0) assert.ok(s.stars.every(o => o === 1), name + ': after the last star')
      }
      const lit = i => v.samples.find(s => s.stars[i] > 0)?.at
      summary.ignition = v.samples[0].stars.map((_, i) => lit(i))
      assert.ok(summary.ignition[7] - summary.ignition[0] > 800, name + ': one after another, not at once')
    } else assert.ok(v.samples.filter(s => s.visible === 'visible').every(s => s.stars.every(o => o === 1)), name + ': complete at once')
    const [x, y] = centre(v.block); const [rx, ry] = centre(v.ring); const [ex, ey] = centre(v.emblem)
    summary.offset = { composition: [x - v.viewport[0] / 2, y - v.viewport[1] / 2], emblemInRing: [ex - rx, ey - ry] }
    assert.ok(Math.abs(summary.offset.composition[0]) <= 1 && Math.abs(summary.offset.composition[1]) <= 1.5, name + ': the composition is centred: ' + summary.offset.composition)
    assert.ok(Math.abs(summary.offset.emblemInRing[0]) <= 1.5 && Math.abs(summary.offset.emblemInRing[1]) <= 2.5, name + ': the emblem is centred in its ring: ' + summary.offset.emblemInRing)
    assert.ok(v.scroll[0] <= v.scroll[1] && v.scroll[2] <= v.scroll[3], name + ': nothing to scroll: ' + v.scroll)
    const foreign = run.seen.windows.filter(w => /Console|CASCADIA/i.test(w.class))
    assert.deepEqual(foreign, [], name + ': no console window')
  }
  // The page's clock against the film's.
  const watch = async evaluate => { const v = await evaluate(WATCH); assert.ok(!v.missing, 'the welcome page did not appear'); return { ...v, origin: await evaluate('performance.timeOrigin') } }
  const quit = async run => { try { run.client.socket.close() } catch {} await stopAll() }

  try {
    // ---- The program itself.
    report.console.subsystem = peSubsystem(exe)
    assert.equal(report.console.subsystem, 2, 'a windowed program')
    const identity = JSON.parse(execFileSync(exe, ['--build-info'], { encoding: 'utf8' }))
    report.console.buildInfo = identity.version
    const refused = spawnSync(exe, ['--unknown'], { encoding: 'utf8' })
    assert.equal(refused.status, 1); assert.match(refused.stderr, /usage: eridion/)
    // In a console of its own, without redirection: the output is there.
    const shown = spawnSync('powershell.exe', ['-NoProfile', '-Command', `$p = Start-Process cmd.exe -ArgumentList '/c start /wait "" "${exe}" --build-info & powershell -NoProfile -Command "$r=$Host.UI.RawUI; $b=$r.GetBufferContents((New-Object Management.Automation.Host.Rectangle 0,0,100,30)); -join($b|%%{$_.Character}) | Out-File -Encoding ascii ''${path.join(work, 'console.txt')}''"' -PassThru -Wait; $p.ExitCode`], { encoding: 'utf8', timeout: 60000 })
    report.console.terminal = fs.existsSync(path.join(work, 'console.txt')) ? fs.readFileSync(path.join(work, 'console.txt'), 'utf8').replace(/\s+/g, ' ').slice(0, 300) : 'not read: ' + (shown.stderr || '').slice(0, 300)

    // ---- The welcome page at common display sizes and scales.
    assert.ok(ask('animations', 'on'), 'Windows animation effects on')
    const cases = [[1366, 768, 100], [1920, 1080, 100], [1920, 1080, 125], [1920, 1080, 150], [2560, 1440, 150]]
    for (const [width, height, scale] of cases) {
      const name = `welcome-${width}x${height}-${scale}`
      if (!ask('mode', width, height)) { report.notes.push(name + ' skipped: this display has no such mode'); continue }
      await delay(1500)
      const system = ask('scale', scale)
      await delay(1500)
      if (!system && scale !== 100) { report.notes.push(name + ' skipped: Windows refused this scale'); continue }
      const run = await start(name, ['--data-dir', path.join(work, name), '--journal-dir', journals], { inside: watch })
      await quit(run)
      stills(run, name)
      run.film = await encode(run, name)
      check(run, name, { animated: true })
      const log = fs.readFileSync(path.join(work, name, 'logs/eridion.log'), 'utf8')
      assert.match(log, /"event":"launcher\.display"/, 'the log says how the page was shown')
      assert.equal(Math.round(run.value.scale * 100), scale, name + ': the web view has the display scale')
    }
    ask('scale', 100); ask('mode', 1366, 768); await delay(1500)
    assert.ok(report.runs.length >= 1, 'at least one display was tested')

    // ---- Animation effects off in Windows: complete at once, by design.
    assert.ok(ask('animations', 'off'))
    const still = await start('reduced', ['--data-dir', path.join(work, 'reduced'), '--journal-dir', journals], { inside: watch })
    await quit(still)
    check(still, 'reduced', { animated: false })
    assert.match(fs.readFileSync(path.join(work, 'reduced/logs/eridion.log'), 'utf8'), /"reducedMotion":true/)
    ask('animations', 'on')

    // ---- The web view's data moves into the profile, over several starts.
    // An earlier version's folders: its browser data beside the profile.
    const appData = path.join(work, 'AppData'); const profile = path.join(appData, 'eridion-go'); const old = path.join(appData, path.basename(exe))
    const seedAt = path.join(work, 'seed')
    const seed = await start('seed', ['--data-dir', seedAt, '--journal-dir', journals], { inside: async e => { await watch(e); await e('document.cookie="eridion_fixture=kept; max-age=864000; path=/";localStorage.setItem("fixture","kept")'); await delay(500) } })
    await quit(seed)
    fs.mkdirSync(profile, { recursive: true })
    fs.renameSync(path.join(seedAt, 'webview2'), old)
    // Settings of an existing player: they stay byte for byte.
    const kept = { 'avatar-fixture.png': Buffer.from('portrait'), 'providers-fixture.json': Buffer.from('consent') }
    for (const [name, raw] of Object.entries(kept)) fs.writeFileSync(path.join(profile, name), raw)
    fs.mkdirSync(path.join(profile, 'galaxy-atlas-v2')); fs.writeFileSync(path.join(profile, 'galaxy-atlas-v2/fixture.bin'), 'atlas')
    // Interrupted before: half a copy is lying about.
    fs.mkdirSync(path.join(profile, '.webview2-migrating/EBWebView/Default'), { recursive: true }); fs.writeFileSync(path.join(profile, '.webview2-migrating/EBWebView/Default/Preferences'), 'half')
    const state = () => { try { return JSON.parse(fs.readFileSync(path.join(profile, 'webview2-migration.json'), 'utf8')).state } catch { return 'none' } }
    const step = async (name, options = {}) => {
      const run = await start('migration-' + name, ['--journal-dir', journals], { env: { APPDATA: appData }, time: 6000, inside: async e => { await watch(e).catch(() => {}); return e('document.cookie') }, ...options })
      await quit(run)
      const facts = { name, cookie: run.value, state: state(), oldFolder: fs.existsSync(old), staging: fs.existsSync(path.join(profile, '.webview2-migrating')), roots: fs.readdirSync(appData) }
      report.migration.push(facts)
      for (const [file, raw] of Object.entries(kept)) assert.ok(fs.readFileSync(path.join(profile, file)).equals(raw), file + ' unchanged')
      assert.equal(fs.readFileSync(path.join(profile, 'galaxy-atlas-v2/fixture.bin'), 'utf8'), 'atlas')
      return facts
    }
    const first = await step('first-start')
    assert.match(first.cookie, /eridion_fixture=kept/, 'the browser data came along')
    assert.deepEqual([first.state, first.oldFolder, first.staging], ['confirmed', true, false], 'the old folder stays until the copy has been used')
    const second = await step('restart')
    assert.match(second.cookie, /eridion_fixture=kept/)
    assert.deepEqual([second.state, second.oldFolder, second.roots], ['cleaned', false, ['eridion-go']], 'one folder remains')
    const third = await step('later')
    assert.match(third.cookie, /eridion_fixture=kept/)
    assert.deepEqual([third.state, third.roots], ['cleaned', ['eridion-go']])
    fs.copyFileSync(path.join(profile, 'logs/eridion.log'), path.join(output, 'migration-eridion.log'))
    report.passed = true
  } finally {
    fs.writeFileSync(path.join(output, 'report.json'), JSON.stringify(report, null, 2))
    await stopAll()
    ask('scale', 100)
  }
}

main().then(() => process.exit(0), error => { console.error(error); process.exit(1) })
