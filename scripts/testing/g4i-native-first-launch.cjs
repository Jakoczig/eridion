// The first launch in the real Windows program (22 December, final polish):
// the distributed executable is started as Explorer starts it, on synthetic
// folders, and filmed from before its first window; the film itself shows
// when each star lights. It offers no debugging port, so a second build of
// the same source (tag nativeprobe) is asked what its page measures, in the
// same window. Checked here,
// because no browser suite can: no console window, the animation's start in
// the native window, centring at several display sizes and scales, reduced
// motion as Windows reports it, and the move of the web view's data into the
// profile over several starts. No account, service or game is involved.
//
// Usage (Windows): node scripts/testing/g4i-native-first-launch.cjs <executable> <nativeprobe build>
const assert = require('node:assert/strict')
const { execFileSync, spawn, spawnSync } = require('node:child_process')
const fs = require('node:fs')
const os = require('node:os')
const path = require('node:path')
const { browser, cdp, delay } = require('./g2d-visual.cjs')
const { record: film } = require('./g4i-first-run-visual.cjs')

const output = path.resolve('temp/g4i-native-first-launch')
const PORT = 9333
const report = { console: {}, films: [], runs: [], migration: [], notes: [] }

// peSubsystem reads the program's own header: 2 is a windowed program, 3 one
// with a console.
function peSubsystem (file) {
  const b = Buffer.alloc(4096); const f = fs.openSync(file, 'r'); fs.readSync(f, b, 0, 4096, 0); fs.closeSync(f)
  const pe = b.readUInt32LE(0x3c)
  assert.equal(b.toString('latin1', pe, pe + 4), 'PE\0\0')
  return b.readUInt16LE(pe + 24 + 68)
}

async function main () {
  const shipped = path.resolve(process.argv[2]); const exe = path.resolve(process.argv[3])
  const work = fs.mkdtempSync(path.join(os.tmpdir(), 'eridion-native-'))
  fs.rmSync(output, { recursive: true, force: true }); fs.mkdirSync(output, { recursive: true })
  const probe = path.join(work, 'probe.exe')
  execFileSync(path.join(process.env.SystemRoot, 'Microsoft.NET/Framework64/v4.0.30319/csc.exe'), ['/nologo', '/platform:x64', '/r:System.Drawing.dll', '/out:' + probe, path.resolve('scripts/testing/native-probe.cs')], { stdio: 'inherit' })
  const ask = (...args) => { const r = spawnSync(probe, args.map(String), { encoding: 'utf8' }); report.notes.push(args.join(' ') + ' → ' + r.status + ': ' + (r.stdout + r.stderr).trim()); return r.status === 0 }
  const stopAll = async () => { spawnSync('taskkill', ['/F', '/T', '/IM', path.basename(shipped)]); spawnSync('taskkill', ['/F', '/T', '/IM', path.basename(exe)]); await delay(1500) }
  const journals = path.join(work, 'journals'); fs.mkdirSync(journals)

  // start films a launch and, meanwhile, reads the page through `inside`.
  const start = async (name, args, { env = {}, time = 4500, inside, program = exe }) => {
    const folder = path.join(work, 'frames-' + name)
    const child = spawn(probe, ['record', folder, String(time), program, ...args], { env: { ...process.env, ...env, ERIDION_NATIVE_PROBE_PORT: String(PORT) }, stdio: 'inherit' })
    const ended = new Promise(resolve => child.once('exit', resolve))
    const recorded = () => { fs.copyFileSync(path.join(folder, 'windows.txt'), path.join(output, name + '-windows.txt')); return JSON.parse(fs.readFileSync(path.join(folder, 'record.json'), 'utf8')) }
    if (!inside) { await ended; return { seen: recorded(), folder } }
    let page; let list = []
    for (const until = Date.now() + 30000; !page && Date.now() < until;) {
      list = await fetch(`http://127.0.0.1:${PORT}/json`).then(r => r.json()).catch(() => [])
      page = list.find(t => t.type === 'page' && /\/launcher$/.test(t.url))
      if (!page) await delay(40)
    }
    if (!page) {
      await ended
      const seen = recorded(); report.notes.push(name + ' windows ' + JSON.stringify(seen.windows) + ' pages ' + JSON.stringify(list))
      fs.copyFileSync(path.join(folder, fs.readdirSync(folder).filter(f => f.endsWith('.jpg')).sort().pop()), path.join(output, name + '-failed.jpg'))
      throw Error(name + ': the launcher page did not open')
    }
    const client = cdp(page.webSocketDebuggerUrl); await client.ready
    const evaluate = async expression => {
      const r = await client.call('Runtime.evaluate', { expression, returnByValue: true, awaitPromise: true })
      if (r.exceptionDetails) throw Error(r.exceptionDetails.exception?.description || r.exceptionDetails.text)
      return r.result.value
    }
    const value = await inside(evaluate)
    await ended
    return { value, seen: recorded(), folder, evaluate, client }
  }

  // Watches the welcome page from as early as possible until the emblem is
  // complete, then measures it.
  const WATCH = `(async()=>{
    const until=async(f,ms)=>{const end=performance.now()+ms;for(;;){const v=f();if(v)return v;if(performance.now()>end)return null;await new Promise(r=>setTimeout(r,15))}};
    const shell=await until(()=>document.querySelector('.efl-boot-shell'),15000);if(!shell)return {missing:true};
    const o=n=>Number(getComputedStyle(n).opacity);const list=[];
    const sample=()=>({at:Math.round(performance.now()),visible:document.visibilityState,held:!!document.querySelector('.efl-boot-held'),stars:[...document.querySelectorAll('.efl-boot-star')].map(o),reveal:[...document.querySelectorAll('.efl-boot-reveal')].map(o)});
    list.push(sample());
    await until(()=>{const s=sample();list.push(s);return !s.held&&s.reveal.length&&s.reveal.every(v=>v===1)&&s.stars.every(v=>v===1)},8000);
    await new Promise(r=>setTimeout(r,250));
    const box=s=>{const n=document.querySelector(s);if(!n)return null;const r=n.getBoundingClientRect();return [r.left,r.top,r.width,r.height].map(v=>Math.round(v*100)/100)};
    const art=[...document.querySelectorAll('.efl-boot-emblem path,.efl-boot-emblem circle')].map(n=>n.getBoundingClientRect());
    const l=Math.min(...art.map(r=>r.left)),t=Math.min(...art.map(r=>r.top)),r=Math.max(...art.map(r=>r.right)),b=Math.max(...art.map(r=>r.bottom));
    const wing=document.querySelector('.efl-boot-emblem g path');const w=wing.getBBox();let inside=null;
    for(let i=1;i<20&&!inside;i++)for(let j=1;j<20&&!inside;j++){const near=[[0,0],[12,0],[-12,0],[0,12],[0,-12]];const at=[w.x+w.width*i/20,w.y+w.height*j/20];if(near.every(([a,b])=>wing.isPointInFill(new DOMPoint(at[0]+a,at[1]+b)))){const p=new DOMPoint(...at).matrixTransform(wing.getScreenCTM());inside=[p.x,p.y]}}
    const points=[...[...document.querySelectorAll('.efl-boot-star')].map(n=>{const r=n.getBoundingClientRect();return [r.left+r.width/2,r.top+r.height/2]}),inside];
    const e=document.querySelector('.efl');
    return {samples:list,page:e.dataset.firstLaunch,reducedMotion:matchMedia('(prefers-reduced-motion: reduce)').matches,viewport:[innerWidth,innerHeight],scale:devicePixelRatio,scroll:[e.scrollWidth,e.clientWidth,e.scrollHeight,e.clientHeight],block:box('.efl-boot-block'),ring:box('.efl-boot-ring'),emblem:[l,t,r-l,b-t].map(v=>Math.round(v*100)/100),title:box('.efl-boot-title'),points}})()`
  const centre = b => [b[0] + b[2] / 2, b[1] + b[3] / 2]

  const encode = async (run, name) => {
    const names = fs.readdirSync(run.folder).filter(f => f.endsWith('.jpg')).sort()
    // From just before the program's first window, 30 ms apart.
    const first = run.seen.windows.find(w => w.own && w.width > 300)?.at ?? 0
    const times = run.seen.times; const frames = []
    for (let at = Math.max(times[0], first - 300), i = 0; at < times[times.length - 1] && frames.length < 200; at += 30) {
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

  // The distributed program's film, read at the places its test build
  // measured: when each star, the route and a wing light up.
  const fromFilm = (run, measured, name) => {
    const [x, y] = run.seen.geometry.client
    // Windows places a new window at a varying position, and at a fractional
    // scale Wails rounds its size there, so two starts can differ by one
    // physical pixel in size (seen on 22 December: 909 and 910). The place is
    // the same, and the points below lie well inside what they measure.
    const client = [run, measured].map(r => r.seen.geometry.client)
    assert.ok(client[0].every((v, i) => Math.abs(v - client[1][i]) <= (i < 2 ? 0 : 1)), name + ': both builds open the same window: ' + JSON.stringify(client))
    const points = measured.value.points.map(([px, py]) => [Math.round(x + px * measured.value.scale), Math.round(y + py * measured.value.scale)].join())
    const r = spawnSync(probe, ['pixels', run.folder, ...points], { encoding: 'utf8', maxBuffer: 1 << 26 })
    assert.equal(r.status, 0, r.stderr)
    const frames = JSON.parse(r.stdout)
    const shown = run.seen.windows.find(w => w.own && w.width > 300).at
    const lit = points.map((_, i) => { const n = frames.findIndex((f, at) => run.seen.times[at] > shown && Math.max(...f[i]) > 120); return n < 0 ? null : run.seen.times[n] })
    const facts = { name, windowAt: shown, stars: lit.slice(0, 8), wing: lit[8], windows: run.seen.windows, geometry: run.seen.geometry }
    report.films.push(facts)
    assert.ok(lit.every(v => v !== null), name + ': the film shows the whole emblem: ' + lit)
    assert.ok(lit.slice(1, 8).every((v, i) => v >= lit[i]), name + ': the film shows the stars in order: ' + lit)
    assert.ok(lit[7] - lit[0] > 800 && lit[8] >= lit[7], name + ': the film shows the ignition: ' + lit)
    assert.deepEqual(run.seen.windows.filter(w => /Console|CASCADIA/i.test(w.class)), [], name + ': no console window')
    return lit[0] - 450
  }

  const middle = (run, name) => { const all = fs.readdirSync(run.folder).filter(f => f.endsWith('.jpg')).sort(); fs.copyFileSync(path.join(run.folder, all[all.length >> 1]), path.join(output, name + '-measured.jpg')) }
  // Shows single frames of the film at chosen moments after the ignition.
  const stills = (run, begun, name) => {
    for (const after of [0, 550, 1000, 1450, 1720, 1800, 2300]) {
      const at = run.seen.times.findIndex(t => t >= begun + after)
      if (at >= 0) fs.copyFileSync(path.join(run.folder, 'frame-' + String(at).padStart(4, '0') + '.jpg'), path.join(output, `${name}-${String(after).padStart(4, '0')}ms.jpg`))
    }
  }

  const check = (run, name, { animated }) => {
    const v = run.value
    const summary = { name, screen: run.seen.screen, geometry: run.seen.geometry, windows: run.seen.windows, viewport: v.viewport, scale: v.scale, before: run.seen.before, reducedMotion: v.reducedMotion, scroll: v.scroll, block: v.block, ring: v.ring, emblem: v.emblem, samples: v.samples.length, first: v.samples[0], timeline: v.samples.filter((s, i) => i % 6 === 0) }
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
    const [left, top, width, height] = run.seen.geometry.window
    assert.ok(left >= -8 && top >= 0 && left + width <= run.seen.screen[0] + 8 && top + height <= run.seen.screen[1], name + ': the whole window is on the screen: ' + run.seen.geometry.window)
  }
  // The page's clock against the film's.
  // The page may still be opening when it is first asked.
  const watch = async evaluate => {
    let v
    for (let i = 0; !v; i++) {
      try { v = await evaluate(WATCH) } catch (error) {
        report.notes.push('page replaced while watching: ' + error.message)
        if (i >= 5 || !/context|navigated/i.test(error.message)) throw error
        await delay(20)
      }
    }
    assert.ok(!v.missing, 'the welcome page did not appear')
    return v
  }
  const quit = async run => { try { run.client.socket.close() } catch {} await stopAll() }

  try {
    // ---- The program itself.
    report.console.subsystem = peSubsystem(shipped)
    assert.equal(report.console.subsystem, 2, 'a windowed program')
    assert.ok(!fs.readFileSync(shipped).includes('ERIDION_NATIVE_PROBE_PORT'), 'the distributed program has no debugging port')
    const identity = JSON.parse(execFileSync(shipped, ['--build-info'], { encoding: 'utf8' }))
    report.console.buildInfo = identity.version
    const refused = spawnSync(shipped, ['--unknown'], { encoding: 'utf8' })
    assert.equal(refused.status, 1); assert.match(refused.stderr, /usage: eridion/)
    // In a console of its own, without redirection: the output is there.
    const [batch, reader, text] = ['terminal.cmd', 'terminal.ps1', 'terminal.txt'].map(n => path.join(work, n))
    fs.writeFileSync(batch, `@start /wait "" "${shipped}" --build-info\r\n@powershell -NoProfile -ExecutionPolicy Bypass -File "${reader}"\r\n`)
    fs.writeFileSync(reader, `$u=$Host.UI.RawUI; $w=$u.BufferSize.Width; $b=$u.GetBufferContents((New-Object System.Management.Automation.Host.Rectangle 0,0,($w-1),40)); $t=New-Object Text.StringBuilder; foreach($c in $b){[void]$t.Append($c.Character)}; [IO.File]::WriteAllText('${text}',$t.ToString())`)
    spawnSync('powershell.exe', ['-NoProfile', '-Command', `Start-Process cmd.exe -ArgumentList '/c','"${batch}"' -Wait`], { timeout: 60000, stdio: 'inherit' })
    report.console.terminal = fs.existsSync(text) ? fs.readFileSync(text, 'utf8').replace(/\s+/g, ' ').slice(0, 400) : 'not read'
    assert.match(report.console.terminal, /"product": ?"ERIDION"/, 'a command-line mode prints in the terminal it was started from')

    // ---- The welcome page at common display sizes and scales.
    assert.ok(ask('animations', 'on'), 'Windows animation effects on')
    const failures = report.failures = []
    const cases = [[1366, 768, 100], [1920, 1080, 100], [1920, 1080, 125], [1920, 1080, 150], [2560, 1440, 150]]
    for (const [width, height, scale] of cases) {
      const name = `welcome-${width}x${height}-${scale}`
      if (!ask('mode', width, height)) { report.notes.push(name + ' skipped: this display has no such mode'); continue }
      await delay(1500)
      const system = ask('scale', scale)
      await delay(1500)
      if (!system && scale !== 100) { report.notes.push(name + ' skipped: Windows refused this scale'); continue }
      try {
        const run = await start(name, ['--data-dir', path.join(work, name), '--journal-dir', journals], { inside: watch })
        await quit(run)
        middle(run, name)
        fs.copyFileSync(path.join(work, name, 'logs/eridion.log'), path.join(output, name + '-eridion.log'))
        const real = await start(name + '-film', ['--data-dir', path.join(work, name + '-film'), '--journal-dir', journals], { program: shipped })
        await stopAll()
        await encode(real, name)
        check(run, name, { animated: true })
        stills(real, fromFilm(real, run, name), name)
        const log = fs.readFileSync(path.join(work, name + '-film', 'logs/eridion.log'), 'utf8')
        assert.match(log, /"event":"launcher\.display"/, 'the log says how the page was shown')
        assert.equal(Math.round(run.value.scale * 100), scale, name + ': the web view has the display scale')
      } catch (error) { failures.push(name + ': ' + error.message) }
    }
    ask('scale', 100); ask('mode', 1366, 768); await delay(1500)
    assert.ok(report.runs.length >= 1, 'at least one display was tested')

    // ---- Animation effects off in Windows: complete at once, by design.
    assert.ok(ask('animations', 'off'))
    try {
      const still = await start('reduced', ['--data-dir', path.join(work, 'reduced'), '--journal-dir', journals], { inside: watch })
      await quit(still)
      check(still, 'reduced', { animated: false })
      assert.match(fs.readFileSync(path.join(work, 'reduced/logs/eridion.log'), 'utf8'), /"reducedMotion":true/)
    } catch (error) { failures.push('reduced: ' + error.message) }
    ask('animations', 'on')

    // ---- The web view's data moves into the profile, over several starts.
    // An earlier version's folders: its browser data beside the profile.
    const appData = path.join(work, 'AppData'); const profile = path.join(appData, 'eridion-go'); const old = path.join(appData, path.basename(exe))
    const seedAt = path.join(work, 'seed')
    const mark = async evaluate => {
      await watch(evaluate)
      await evaluate('document.cookie="eridion_fixture=kept; max-age=864000; path=/"')
      await delay(40000) // the browser writes its cookies every 30 s
    }
    const seed = await start('seed', ['--data-dir', seedAt, '--journal-dir', journals], { inside: mark })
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
      const run = await start('migration-' + name, ['--journal-dir', journals], { env: { APPDATA: appData }, time: 3000, inside: async e => { await watch(e).catch(() => {}); return e('document.cookie') }, ...options })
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
    assert.deepEqual(failures, [])
    report.passed = true
  } finally {
    fs.writeFileSync(path.join(output, 'report.json'), JSON.stringify(report, null, 2))
    await stopAll()
    ask('scale', 100)
  }
}

main().then(() => process.exit(0), error => { console.error(error); process.exit(1) })
