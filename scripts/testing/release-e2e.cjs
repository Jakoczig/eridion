// The whole life of an installation with the real programs, on a disposable
// computer (CI): a player of the accepted portable build installs ERIDION,
// updates it, meets every kind of bad update, and uninstalls it. The update
// repository is synthetic: its keys are made for this run by the release
// program and trusted only by test builds. The launcher is driven through
// its own requests, as its window makes them. No account, service or game is
// involved. See docs/release/verification.md.
//
// Usage: node scripts/testing/release-e2e.cjs --accepted PROGRAM
//          --development DIR --one DIR --two DIR --tools DIR --out DIR
//   development  release files of the approved 2.2.0 candidate
//   one, two   release files of two test builds (scripts/release/build.cjs)
//   tools      folder with their eridion-release program
const assert = require('node:assert/strict')
const { execFileSync, spawn, spawnSync } = require('node:child_process')
const crypto = require('node:crypto')
const fs = require('node:fs')
const http = require('node:http')
const os = require('node:os')
const path = require('node:path')
const WebSocket = require('ws')
const { version } = require('../../package.json')

if (process.env.CI !== 'true') throw new Error('This test uses the account\'s real program and settings folders: run it only on a disposable computer')
const WINDOWS = process.platform === 'win32'
const opt = name => { const i = process.argv.indexOf('--' + name); if (i < 0) throw new Error('--' + name); return path.resolve(process.argv[i + 1]) }
const out = opt('out'); fs.mkdirSync(out, { recursive: true })
const work = fs.mkdtempSync(path.join(os.tmpdir(), 'eridion-e2e-'))
const report = { platform: process.platform, release: os.release(), steps: [] }
const delay = ms => new Promise(resolve => setTimeout(resolve, ms))
const sha = file => crypto.createHash('sha256').update(fs.readFileSync(file)).digest('hex')
const note = (step, facts = {}) => { report.steps.push({ step, ...facts }); console.log('✓ ' + step, Object.keys(facts).length ? JSON.stringify(facts) : '') }
async function until (what, check, limit = 90000) {
  let last
  for (const end = Date.now() + limit; Date.now() < end; await delay(250)) {
    try { const v = await check(); if (v) return v } catch (e) { last = e }
  }
  throw new Error('timed out: ' + what + (last ? ' (' + last.message + ')' : ''))
}

// ---- The account. On Linux a home folder of its own; Windows asks the
// system for the folders, so there the test account's real ones are used.
const home = WINDOWS ? os.homedir() : path.join(work, 'home')
const env = { ...process.env }
if (!WINDOWS) { fs.mkdirSync(home); Object.assign(env, { HOME: home, XDG_CONFIG_HOME: path.join(home, '.config'), XDG_DATA_HOME: path.join(home, '.local/share'), XDG_CACHE_HOME: path.join(home, '.cache') }) }
const profile = WINDOWS ? path.join(process.env.APPDATA, 'eridion-go') : path.join(home, '.config/eridion-go')
const install = WINDOWS ? path.join(process.env.LOCALAPPDATA, 'Programs/ERIDION') : path.join(home, '.local/opt/eridion')
const program = path.join(install, 'app', WINDOWS ? 'eridion.exe' : 'eridion')
const launcher = path.join(install, WINDOWS ? 'ERIDION.exe' : 'eridion-launcher')
const journals = path.join(work, 'journals')
const file = (dir, suffix) => { const n = fs.readdirSync(dir).find(f => f.endsWith(suffix)); assert.ok(n, suffix + ' in ' + dir); return path.join(dir, n) }
const powershell = command => execFileSync('powershell.exe', ['-NoProfile', '-Command', command], { encoding: 'utf8' }).trim()

// ---- Processes and the launcher's requests.
function running (exe) {
  if (WINDOWS) return powershell(`Get-Process | Where-Object { $_.Path -eq '${exe}' } | ForEach-Object { $_.Id }`).split(/\s+/).filter(Boolean).map(Number)
  return fs.readdirSync('/proc').filter(n => /^\d+$/.test(n)).filter(n => { try { return fs.readlinkSync('/proc/' + n + '/exe').replace(/ \(deleted\)$/, '') === exe } catch { return false } }).map(Number)
}
function ports (pid) {
  if (WINDOWS) return powershell(`Get-NetTCPConnection -State Listen -OwningProcess ${pid} -LocalAddress 127.0.0.1 -ErrorAction SilentlyContinue | ForEach-Object { $_.LocalPort }`).split(/\s+/).filter(Boolean).map(Number)
  return execFileSync('ss', ['-ltnpH'], { encoding: 'utf8' }).split('\n').filter(l => l.includes('pid=' + pid + ',')).map(l => /127\.0\.0\.1:(\d+)/.exec(l)).filter(Boolean).map(m => Number(m[1]))
}
// Several times: a program can be starting another one just now.
const stopAll = () => { for (let i = 0; i < 3; i++) for (const exe of [launcher, program, accepted]) for (const pid of running(exe)) { try { process.kill(pid, 'SIGKILL') } catch {} } }

async function connect (exe) {
  const url = await until('the service of ' + path.basename(exe), async () => {
    for (const pid of running(exe)) for (const port of ports(pid)) { const r = await fetch(`http://127.0.0.1:${port}/auth/session`, { method: 'POST', headers: { Origin: `http://127.0.0.1:${port}` } }); if (r.ok) return { address: `http://127.0.0.1:${port}`, cookie: r.headers.get('set-cookie').split(';')[0], pid } }
  })
  const socket = new WebSocket(url.address.replace('http', 'ws') + '/?scope=launcher', { headers: { Cookie: url.cookie }, origin: url.address })
  let epoch = 0; let next = 0; const waiting = new Map()
  socket.on('message', raw => {
    const v = JSON.parse(raw)
    if (v.name === 'accountEpoch') epoch = v.message.epoch
    const w = waiting.get(v.requestId); if (w) { waiting.delete(v.requestId); v.error ? w.reject(new Error(v.error)) : w.resolve(v.message) }
  })
  socket.on('error', () => {})
  await new Promise((resolve, reject) => { socket.once('open', resolve); socket.once('error', reject) })
  await until('the account state', () => epoch)
  const rpc = async (name, message = {}) => {
    for (let i = 0; ; i++) {
      try {
        return await new Promise((resolve, reject) => {
          const requestId = 'e2e-' + (++next); waiting.set(requestId, { resolve, reject })
          socket.send(JSON.stringify({ requestId, name, epoch, message })); setTimeout(() => { if (waiting.delete(requestId)) reject(new Error(name + ': no answer')) }, 20000)
        })
      } catch (e) { if (i > 5 || !/Commander changed/.test(e.message)) throw e; await delay(300) }
    }
  }
  const remote = async (action, data = {}) => { const r = await fetch(url.address + '/owner/remote', { method: 'POST', headers: { Origin: url.address, Cookie: url.cookie, 'Content-Type': 'application/json', 'X-Eridion-Scope': 'launcher' }, body: JSON.stringify({ action, ...data }) }); const text = await r.text(); assert.ok(r.ok, action + ': ' + text); return JSON.parse(text) }
  return { ...url, rpc, remote, close: () => socket.close() }
}
const quit = async (c, exe) => { await c.rpc('desktopAction', { action: 'quit' }).catch(() => {}); c.close(); await until('ERIDION to end', () => running(exe).length === 0, 30000) }
const start = (exe, args = []) => { const p = spawn(exe, args, { env, detached: true, stdio: 'ignore', cwd: work }); p.on('error', e => { throw e }); p.unref() }
const args = ['--journal-dir', journals]
const accepted = opt('accepted')

// ---- The synthetic update repository.
const tools = path.join(opt('tools'), 'eridion-release' + (WINDOWS ? '.exe' : ''))
const repository = path.join(work, 'repository'); const keys = path.join(work, 'keys')
const tool = (...a) => execFileSync(tools, a, { encoding: 'utf8' }).trim()
const secret = path.join(work, 'passphrase'); let publicKeys
const sign = (name, ...holders) => { for (const k of holders) tool('sign', '--repository', repository, '--file', name, '--key', path.join(keys, k), '--passphrase-file', secret) }
const refresh = () => tool('refresh', '--repository', repository, '--snapshot-key', path.join(keys, 'snapshot'), '--timestamp-key', path.join(keys, 'timestamp'), '--passphrase-file', secret)
function createRepository () {
  fs.mkdirSync(keys); fs.writeFileSync(secret, 'synthetic test passphrase')
  publicKeys = {}
  // Three root holders of whom two sign, as in production.
  for (const [name, role] of [['root-a', 'root'], ['root-b', 'root'], ['root-c', 'root'], ['targets', 'targets'], ['snapshot', 'snapshot'], ['timestamp', 'timestamp']]) publicKeys[name] = tool('key-new', '--role', role, '--out', path.join(keys, name), '--passphrase-file', secret)
  const root = tool('root-new', '--repository', repository, '--role', `root=${publicKeys['root-a']},${publicKeys['root-b']},${publicKeys['root-c']}:2`, ...['targets', 'snapshot', 'timestamp'].flatMap(r => ['--role', `${r}=${publicKeys[r]}:1`]))
  sign(root, 'root-a', 'root-c')
  const file = path.join(repository, 'metadata', root)
  tool('root-check', '--file', file)
  return file
}
const notes = path.join(work, 'notes.txt'); fs.writeFileSync(notes, '- Synthetic release for the update test\n')
function publish (change) {
  sign(tool('targets', '--repository', repository, '--released', '2026-12-22', '--notes', notes, ...change), 'targets'); refresh()
}
let answer = null; let seen = []
const server = http.createServer((req, res) => {
  seen.push(req.url)
  if (answer && answer(req, res)) return
  const f = path.join(repository, decodeURIComponent(req.url.replace(/^\/updates\//, '')))
  if (!f.startsWith(repository) || !fs.existsSync(f)) { res.writeHead(404); return res.end() }
  const size = fs.statSync(f).size; const from = Number(/^bytes=(\d+)-/.exec(req.headers.range || '')?.[1] || 0)
  res.writeHead(from ? 206 : 200, { 'Content-Length': size - from, ...(from ? { 'Content-Range': `bytes ${from}-${size - 1}/${size}` } : {}) })
  fs.createReadStream(f, { start: from }).on('error', () => res.destroy()).pipe(res)
})
const isPackage = req => req.url.endsWith('.update.zip')

// The application folder inside a release's update package.
function applicationFolder (folder, name) {
  const to = path.join(work, name); fs.mkdirSync(to)
  if (WINDOWS) powershell(`Copy-Item '${file(folder, '.update.zip')}' '${to}.zip'; Expand-Archive '${to}.zip' '${to}' -Force`)
  else {
    execFileSync('python3', ['-I', '-c', 'import sys,zipfile; zipfile.ZipFile(sys.argv[1]).extractall(sys.argv[2])', file(folder, '.update.zip'), to])
    for (const n of ['eridion', 'launcher/eridion-launcher']) fs.chmodSync(path.join(to, n), 0o755)
  }
  return to
}

// A release whose application cannot start: the release program in its
// place, which refuses ERIDION's options and ends with an error.
function brokenRelease (folder, version) {
  const extracted = applicationFolder(folder, 'broken-' + version)
  fs.rmSync(path.join(extracted, 'MANIFEST.json'))
  fs.copyFileSync(tools, path.join(extracted, path.basename(program)))
  const identity = JSON.parse(fs.readFileSync(path.join(extracted, 'BUILD-IDENTITY.json'))); identity.version = version + '+' + identity.shortRevision
  fs.writeFileSync(path.join(extracted, 'BUILD-IDENTITY.json'), JSON.stringify(identity))
  const zip = path.join(work, version + '.update.zip')
  tool('pack', '--folder', extracted, '--version', version, '--revision', identity.revision, '--os', WINDOWS ? 'windows' : 'linux', '--out', zip)
  return zip
}

const versionOf = dir => JSON.parse(fs.readFileSync(path.join(install, dir, 'MANIFEST.json'), 'utf8')).version
const settled = s => !['checking', 'downloading', 'installing'].includes(s.phase)
const act = async (c, name) => { await c.rpc(name); return until(name, async () => { const s = await c.rpc('getGoUpdates'); return settled(s) && s }, 120000) }
const setup = (folder, ...more) => WINDOWS
  ? spawnSync(file(folder, '-setup.exe'), ['/S', ...more], { env, encoding: 'utf8' }).status
  : spawnSync(path.join(unpackInstaller(folder), 'install.sh'), more, { env, encoding: 'utf8', stdio: ['ignore', 'pipe', 'inherit'] }).status
const unpacked = new Map()
function unpackInstaller (folder) {
  if (!unpacked.has(folder)) { const to = fs.mkdtempSync(path.join(work, 'installer-')); execFileSync('tar', ['-xzf', file(folder, '-installer.tar.gz'), '-C', to]); unpacked.set(folder, path.join(to, fs.readdirSync(to)[0])) }
  return unpacked.get(folder)
}

// What must survive everything: compared as files where they may not change,
// and through the launcher where the program rewrites them.
const KEEP = ['accounts-v1.json', 'provider-vault.bin', 'game-installation.json', 'setup.json', 'tls.json', 'webview2-fixture']
let kept, device
// The address of the installed program from its first start on: the web view
// finds the displays' settings only under it (webapp/local_port.go).
let address
async function verifyPlayer (c, step, killed = false) {
  const facts = {}
  if (address) assert.equal(c.address, address, step + ': the address changed, and the display settings with it')
  for (const n of KEEP) if (kept[n]) { assert.equal(sha(path.join(profile, n)), kept[n], step + ': ' + n + ' changed'); facts.unchanged = (facts.unchanged || 0) + 1 }
  assert.equal(fs.readFileSync(path.join(profile, 'galaxy-atlas-v2/e2e.bin'), 'utf8'), 'atlas', step + ': atlas data')
  const l = await c.rpc('getGoLauncher'); assert.equal(l.config.closeMode, 'quit', step + ': settings')
  await until(step + ': the journals', async () => { const j = await c.rpc('getJournalSummary'); return j && !j.importInProgress && (facts.commander = (await c.rpc('getGoAccounts')).cards?.[0]?.name) })
  assert.equal(facts.commander, 'Fixture Writer', step + ': commander')
  const p = await c.rpc('getGoProviders'); const edsm = p.find(v => v.capability.id === 'edsm')
  if (kept['provider-vault.bin']) assert.equal(edsm.credentialStored, true, step + ': the stored key')
  assert.equal(p.find(v => v.capability.id === 'spansh').config.read, false, step + ': permissions')
  if (device) {
    let r = await c.remote('status')
    if (killed && !r.enabled) { // after an unexpected end the player enables them again (accepted behaviour)
      assert.match(r.notice, /ended unexpectedly/); r = await c.remote('enable', { address: r.address, port: r.port }); facts.displaysEnabledAgain = true
    } else r = await until(step + ': remote displays', async () => { const s = await c.remote('status'); return s.enabled && s })
    const reply = await fetch(r.url + '/auth/session', { method: 'POST', headers: { Origin: r.url, Cookie: device } })
    assert.ok(reply.ok, step + ': the paired display must pair again')
    const socket = new WebSocket(r.url.replace('http', 'ws') + '/', { headers: { Cookie: device }, origin: r.url })
    const refusal = await new Promise((resolve, reject) => { let id; socket.on('message', m => { const v = JSON.parse(m); if (v.name === 'accountEpoch' && !id) { id = 'x'; socket.send(JSON.stringify({ requestId: id, name: 'installGoUpdate', epoch: v.message.epoch, message: {} })) } if (v.requestId === 'x') resolve(v.error || 'allowed') }); socket.on('error', reject); setTimeout(() => reject(new Error('display: no answer')), 15000) })
    socket.close(); assert.match(refusal, /Launcher only|launcher|not available|Unsupported/i, step + ': a paired display reached the updater')
    facts.pairedDisplay = 'connected, refused: ' + refusal
  }
  return facts
}
// The updater's outcome once the new process runs.
async function restarted (version, step) {
  const c = await until(step, async () => { if (versionOf('app') !== version || !running(program).length) return null; const c = await connect(program); return c }, 240000)
  await until(step + ': transaction', () => !fs.existsSync(path.join(install, 'update/transaction.json')), 120000)
  const s = await c.rpc('getGoUpdates'); assert.equal(s.version.split('+')[0], version, step)
  return [c, s]
}

async function main () {
  const one = opt('one'); const two = opt('two'); const development = opt('development')
  const v1 = JSON.parse(fs.readFileSync(file(one, 'provenance-' + (WINDOWS ? 'windows' : 'linux') + '.json'))).version
  const v2 = JSON.parse(fs.readFileSync(file(two, 'provenance-' + (WINDOWS ? 'windows' : 'linux') + '.json'))).version
  env.ERIDION_UPDATE_TEST_ROOT = createRepository()
  await new Promise(resolve => server.listen(0, '127.0.0.1', resolve))
  env.ERIDION_UPDATE_TEST_URL = `http://127.0.0.1:${server.address().port}/updates/`
  sign(tool('targets', '--repository', repository), 'targets'); refresh()

  // ---- A player of the accepted portable build.
  assert.ok(!fs.existsSync(profile), 'a profile exists: not a disposable account')
  fs.mkdirSync(journals)
  fs.writeFileSync(path.join(journals, 'Journal.2026-12-16T100000.01.log'), ['{"timestamp":"2026-12-16T10:00:00Z","event":"Fileheader","part":1,"gameversion":"4.5.0.1","build":"r337574/r0 "}', '{"timestamp":"2026-12-16T10:00:01Z","event":"LoadGame","FID":"SYNTHETIC-W","Commander":"Fixture Writer","Odyssey":true}', '{"timestamp":"2026-12-16T10:00:05Z","event":"Location","StarSystem":"Fixture Alpha","SystemAddress":1,"StarPos":[0,0,0]}', '{"timestamp":"2026-12-16T11:00:00Z","event":"Shutdown"}', ''].join('\n'))
  const game = path.join(WINDOWS ? path.join(process.env.LOCALAPPDATA, 'Frontier_Developments') : path.join(home, '.local/share/Steam/steamapps/common/Elite Dangerous'), 'Products/elite-dangerous-odyssey-64')
  fs.mkdirSync(game, { recursive: true }); fs.writeFileSync(path.join(game, 'EliteDangerous64.exe'), 'synthetic')
  start(accepted, args)
  let c = await connect(accepted)
  await until('the first launch checks', async () => { const s = await c.rpc('getGoSetup'); return s.checks.game === 'verified' && s.checks.journal === 'verified' && s.checks.commanders === 'found' })
  await c.rpc('setGoSetupGalaxy', { enabled: false }); await c.rpc('completeGoSetup')
  const settings = (await c.rpc('getGoLauncher')).config
  await c.rpc('setGoCompanion', { ...settings, closeMode: 'quit' })
  await c.rpc('setGoProviderCredential', { id: 'edsm', credential: { apiKey: 'SYNTHETIC-E2E-KEY', commander: 'Fixture Writer' } }).catch(e => { report.vault = 'not tested: ' + e.message })
  await c.remote('enable', { address: Object.values(os.networkInterfaces()).flat().find(i => i.family === 'IPv4' && !i.internal && /^(10|192\.168|172\.(1[6-9]|2\d|3[01]))\./.test(i.address)).address, port: 34567 })
  const lan = await c.remote('status'); const { code } = await c.remote('pair')
  const paired = await fetch(lan.url + '/auth/pair', { method: 'POST', headers: { Origin: lan.url, 'Content-Type': 'application/json' }, body: JSON.stringify({ code, name: 'e2e' }) })
  assert.ok(paired.ok, 'pairing: ' + paired.status); device = paired.headers.get('set-cookie').split(';')[0]
  fs.mkdirSync(path.join(profile, 'galaxy-atlas-v2'), { recursive: true }); fs.writeFileSync(path.join(profile, 'galaxy-atlas-v2/e2e.bin'), 'atlas')
  note('the accepted portable build has a set-up profile', { revision: JSON.parse(execFileSync(accepted, ['--build-info'], { encoding: 'utf8' })).vcs.revision, vault: report.vault || 'a synthetic key is stored', lan: lan.url })

  // ---- Installation over the portable build.
  assert.equal(setup(one), 3, 'installing while ERIDION runs must be refused'); assert.ok(!fs.existsSync(program))
  note('the installer refuses while the portable build runs')
  await quit(c, accepted)
  kept = Object.fromEntries(KEEP.filter(n => fs.existsSync(path.join(profile, n))).map(n => [n, sha(path.join(profile, n))]))
  if (!WINDOWS && process.env.ERIDION_E2E_APPARMOR) { // Ubuntu: what install.sh tells the administrator to do
    const sudo = (...a) => execFileSync('sudo', a, { stdio: 'inherit' })
    sudo('install', '-m', '644', path.join(unpackInstaller(one), 'eridion.apparmor'), '/etc/apparmor.d/eridion'); sudo('sed', '-i', `s|@PROGRAM@|${program}|`, '/etc/apparmor.d/eridion'); sudo('apparmor_parser', '-r', '/etc/apparmor.d/eridion')
  }

  // ---- The approved development candidate 2.2.0, whose inherited number is
  // higher, is installed over it and then replaced by ERIDION's own version.
  const v0 = JSON.parse(fs.readFileSync(file(development, 'provenance-' + (WINDOWS ? 'windows' : 'linux') + '.json'))).version
  assert.match(v0, /^2\.2\.0-rc\./); assert.ok(v1.startsWith(version + '-rc.') && version.startsWith('1.'), v1)
  assert.equal(setup(development), 0); assert.equal(versionOf('app'), v0)
  start(launcher, args); c = await connect(program); const old220 = await verifyPlayer(c, 'the development candidate')
  assert.equal(setup(one), 3, 'replacing it while it runs must be refused'); await quit(c, program)
  if (!WINDOWS) { // without a terminal the script asks for the option
    assert.equal(setup(one), 6); assert.equal(versionOf('app'), v0, 'replaced without an answer')
    assert.equal(setup(one, '--replace-development'), 0)
  } else assert.equal(setup(one), 0)
  assert.deepEqual([versionOf('app'), versionOf('app.previous')], [v1, v0])
  start(launcher, args); c = await connect(program); const own100 = await verifyPlayer(c, 'after the change of numbers'); address = c.address; await quit(c, program)
  assert.deepEqual(own100, old220); note('a 2.2.0 development build is replaced by version 1 with the same profile', { from: v0, to: v1, ...own100 })
  const before = fs.readdirSync(profile).sort()
  assert.equal(setup(one), 0); assert.equal(versionOf('app'), v1)
  assert.deepEqual(fs.readdirSync(profile).sort(), before, 'the installer touched the profile')
  assert.match(execFileSync(launcher, ['--verify'], { env, encoding: 'utf8' }), /all files are as released/)
  const registered = () => powershell("(Get-ItemProperty 'HKCU:\\Software\\Microsoft\\Windows\\CurrentVersion\\Uninstall\\ERIDION').DisplayVersion")
  const menu = WINDOWS ? path.join(process.env.APPDATA, 'Microsoft/Windows/Start Menu/Programs/ERIDION.lnk') : path.join(home, '.local/share/applications/eridion.desktop')
  assert.ok(fs.existsSync(menu), 'menu entry')
  if (WINDOWS) assert.equal(registered(), v1)
  else { assert.equal(fs.readlinkSync(path.join(home, '.local/bin/eridion')), launcher); if (spawnSync('desktop-file-validate', [menu]).status !== null) execFileSync('desktop-file-validate', [menu]) }
  note('installed for this account only', { version: v1, folder: install, keptFiles: Object.keys(kept) })

  // ---- The first start, and the automatic check that changes nothing.
  seen = []
  start(launcher, args); c = await connect(program)
  note('the installed version uses the same profile', await verifyPlayer(c, 'after the installation'))
  let s = await until('the automatic check', async () => { const s = await c.rpc('getGoUpdates'); return s.checked && s })
  assert.deepEqual([s.phase, s.installed, s.configured, s.automatic, s.offer], ['idle', true, true, true, undefined])
  publish(['--add', file(two, '.update.zip')])
  s = await act(c, 'checkGoUpdates')
  assert.deepEqual([s.phase, s.offer.version, s.offer.notes], ['available', v2, ['Synthetic release for the update test']])
  await delay(3000); assert.equal((await c.rpc('getGoUpdates')).phase, 'available'); assert.ok(!seen.some(u => u.includes('/targets/')), 'downloaded without a request')
  note('the new version is found and not downloaded', { version: v2, bytes: s.offer.size })

  // ---- Interrupted, tampered and finally complete downloads.
  let cut = 0
  answer = (req, res) => { if (!isPackage(req) || cut++) return false; const f = path.join(repository, req.url.replace(/^\/updates\//, '')); const size = fs.statSync(f).size; res.writeHead(200, { 'Content-Length': size }); fs.createReadStream(f, { end: Math.floor(size / 3) }).on('end', () => res.destroy()).pipe(res, { end: false }); return true }
  s = await act(c, 'downloadGoUpdate'); assert.deepEqual([s.phase, s.error.code], ['available', 'offline'])
  assert.ok(await c.rpc('getJournalSummary'), 'gameplay data after a failed download')
  const ranges = []
  answer = (req, res) => { if (!isPackage(req)) return false; ranges.push(req.headers.range); const f = path.join(repository, req.url.replace(/^\/updates\//, '')); const data = fs.readFileSync(f); const from = Number(/^bytes=(\d+)-/.exec(req.headers.range || '')?.[1] || 0); data[data.length - 1000] ^= 1; res.writeHead(from ? 206 : 200, { 'Content-Length': data.length - from, 'Content-Range': `bytes ${from}-${data.length - 1}/${data.length}` }); res.end(data.subarray(from)); return true }
  s = await act(c, 'downloadGoUpdate'); assert.deepEqual([s.phase, s.error.code], ['available', 'untrusted']); assert.match(ranges[0], /^bytes=\d{6,}-/, 'continued')
  assert.deepEqual(fs.readdirSync(path.join(install, 'update')).filter(n => /package|part/.test(n)), [], 'a tampered package was kept')
  answer = null
  note('an interrupted download continues; a tampered package is refused and deleted', { continuedAt: ranges[0] })
  s = await act(c, 'downloadGoUpdate'); assert.equal(s.phase, 'ready', JSON.stringify(s.error))

  // ---- The update.
  const old = c.pid; await c.rpc('installGoUpdate'); c.close()
  ;[c, s] = await restarted(v2, 'the update'); assert.notEqual(c.pid, old)
  assert.deepEqual([s.result.outcome, s.result.version, versionOf('app.previous')], ['installed', v2, v1])
  if (WINDOWS) await until('the registered version', () => registered() === v2)
  note('updated and restarted', { ...await verifyPlayer(c, 'after the update'), previousKept: v1 })
  await c.rpc('dismissGoUpdateResult')

  // ---- A version that does not start.
  const number = Number(/rc\.(\d+)/.exec(v2)[1]); const broken = v2.replace(/\d+$/, String(number + 1))
  publish(['--add', brokenRelease(two, broken)])
  s = await act(c, 'checkGoUpdates'); assert.equal(s.offer.version, broken)
  s = await act(c, 'downloadGoUpdate'); assert.equal(s.phase, 'ready', JSON.stringify(s.error))
  await c.rpc('installGoUpdate'); c.close()
  await until('the rollback', () => fs.existsSync(path.join(install, 'update/result.json')) && JSON.parse(fs.readFileSync(path.join(install, 'update/result.json'))).outcome === 'rolled_back', 240000)
  ;[c, s] = await restarted(v2, 'after the rollback'); assert.equal(s.result.outcome, 'rolled_back')
  note('a version that does not start is replaced by the previous one', { ...await verifyPlayer(c, 'after the rollback'), reason: s.result.reason })
  s = await act(c, 'checkGoUpdates'); assert.deepEqual([s.phase, s.offer.failed], ['available', true])
  publish(['--remove', broken])

  // ---- Repositories that must not be believed.
  const metadata = path.join(repository, 'metadata'); const good = path.join(work, 'good'); fs.cpSync(metadata, good, { recursive: true })
  const restore = () => { fs.rmSync(metadata, { recursive: true }); fs.cpSync(good, metadata, { recursive: true }) }
  s = await act(c, 'checkGoUpdates'); assert.deepEqual([s.phase, s.error], ['idle', undefined], 'a withdrawn version')
  const first = path.join(work, 'first'); fs.mkdirSync(first)
  const bad = {
    'invalid signature': ['untrusted', () => { const f = path.join(metadata, 'timestamp.json'); const v = JSON.parse(fs.readFileSync(f)); v.signed.version += 5; fs.writeFileSync(f, JSON.stringify(v)) }],
    'replayed metadata': ['untrusted', () => { const f = path.join(metadata, 'timestamp.json'); const v = JSON.parse(fs.readFileSync(f)); fs.copyFileSync(path.join(replayed, 'timestamp.json'), f); assert.ok(JSON.parse(fs.readFileSync(f)).signed.version < v.signed.version) }],
    'not a repository': ['untrusted', () => fs.writeFileSync(path.join(metadata, 'timestamp.json'), '<html></html>')],
    'server error': ['repository', () => { answer = (req, res) => { res.writeHead(500); res.end(); return true } }],
    offline: ['offline', () => { answer = (req, res) => { res.destroy(); return true } }]
  }
  const replayed = path.join(work, 'replayed'); fs.cpSync(metadata, replayed, { recursive: true }); refresh(); fs.rmSync(good, { recursive: true }); fs.cpSync(metadata, good, { recursive: true })
  await act(c, 'checkGoUpdates')
  for (const [name, [code, change]] of Object.entries(bad)) {
    change(); s = await act(c, 'checkGoUpdates'); assert.deepEqual([s.error?.code, s.offer], [code, undefined], name)
    assert.ok(await c.rpc('getJournalSummary'), name + ': gameplay data'); answer = null; restore()
    note('refused: ' + name, { text: s.error.text })
  }
  // Older and foreign releases are signed correctly and still not offered.
  s = await act(c, 'checkGoUpdates'); assert.deepEqual([s.phase, s.offer, s.error], ['idle', undefined, undefined]); note('the installed and older versions are not offered')
  await quit(c, program)

  // ---- Killed at any moment of the installation (the first version again).
  assert.equal(setup(one), 4, 'the installer must not replace a newer version silently')
  assert.equal(versionOf('app'), v2); note('an older installer does not replace a newer version by itself')
  const payload = applicationFolder(one, 'payload-one')
  const lower = () => execFileSync(path.join(payload, 'launcher', path.basename(launcher)), ['--install-from', payload, '--to', install, '--allow-older'], { env, stdio: 'inherit' })
  const kills = []
  for (const wait of [0, 400, 900, 1600, 2600, 4000]) {
    lower(); assert.equal(versionOf('app'), v1)
    start(launcher, args); c = await connect(program)
    s = await act(c, 'checkGoUpdates'); if (s.phase !== 'ready') s = await act(c, 'downloadGoUpdate'); assert.equal(s.phase, 'ready', JSON.stringify(s.error))
    await c.rpc('installGoUpdate'); c.close()
    await until('the application to end', () => !running(program).length || versionOf('app') === v2, 60000).catch(() => {})
    await delay(wait); stopAll(); await delay(500)
    const state = fs.existsSync(path.join(install, 'update/transaction.json')) ? JSON.parse(fs.readFileSync(path.join(install, 'update/transaction.json'))).state : 'none'
    start(launcher, args); c = await until('a start after the kill', () => running(program).length && connect(program), 120000)
    await until('the transaction to end', () => !fs.existsSync(path.join(install, 'update/transaction.json')), 120000)
    execFileSync(launcher, ['--verify'], { env })
    await verifyPlayer(c, 'after a kill at ' + wait, true)
    kills.push({ wait, state, version: versionOf('app') }); await quit(c, program)
  }
  assert.ok(kills.every(k => [v1, v2].includes(k.version))); note('killed during the installation: one complete version starts every time', { kills })

  // ---- Too little space (Linux: a small volume of its own).
  if (!WINDOWS && process.env.ERIDION_E2E_VOLUME) {
    const small = process.env.ERIDION_E2E_VOLUME; const root = path.join(small, 'eridion')
    lower(); execFileSync(path.join(payload, 'launcher/eridion-launcher'), ['--install-from', payload, '--to', root], { env, stdio: 'inherit' })
    start(path.join(root, 'eridion-launcher'), args); const exe = path.join(root, 'app/eridion'); c = await connect(exe)
    await act(c, 'checkGoUpdates'); s = await act(c, 'downloadGoUpdate'); assert.equal(s.error.code, 'storage')
    assert.ok(await c.rpc('getJournalSummary')); note('too little space is reported and changes nothing', { text: s.error.text }); await quit(c, exe)
    execFileSync(path.join(root, 'eridion-launcher'), ['--uninstall'], { env, stdio: 'inherit' }); assert.equal(setup(one, '--allow-older'), 0)
  }

  // ---- Repair and removal.
  if (versionOf('app') !== v1) lower()
  fs.appendFileSync(path.join(install, 'app/README.txt'), 'damage'); assert.notEqual(spawnSync(launcher, ['--verify'], { env }).status, 0)
  assert.equal(setup(one), 0); assert.match(execFileSync(launcher, ['--verify'], { env, encoding: 'utf8' }), /all files are as released/); note('installing again repairs the files')
  assert.equal(setup(two), 0); assert.equal(versionOf('app'), v2); note('a newer installer upgrades', { version: v2 })
  start(launcher, args); c = await connect(program)
  const uninstall = () => WINDOWS ? spawnSync(path.join(install, 'uninstall.exe'), ['/S', '_?=' + install], { env }).status : spawnSync(launcher, ['--uninstall'], { env, encoding: 'utf8' }).status
  assert.equal(uninstall(), 3, 'uninstalling while ERIDION runs must be refused'); assert.ok(fs.existsSync(program))
  note('before removal', await verifyPlayer(c, 'before the removal')); await quit(c, program)
  const all = fs.readdirSync(profile).sort(); assert.equal(uninstall(), 0)
  assert.ok(!fs.existsSync(program) && !fs.existsSync(launcher) && !fs.existsSync(menu)); if (WINDOWS) assert.equal(powershell("Test-Path 'HKCU:\\Software\\Microsoft\\Windows\\CurrentVersion\\Uninstall\\ERIDION'"), 'False')
  assert.deepEqual(fs.readdirSync(profile).sort(), all, 'player data was removed'); for (const n of Object.keys(kept)) assert.equal(sha(path.join(profile, n)), kept[n])
  note('uninstalled; settings and data are kept', { files: all.length })
  note('the same address, and with it the display settings, from the first start to the last', { address })
  // And the accepted portable build still opens the profile.
  address = null // it chooses another one at every start
  start(accepted, args); c = await connect(accepted); note('the accepted portable build still works with the profile', await verifyPlayer(c, 'portable again')); await quit(c, accepted)
  report.passed = true
}

main().then(() => 0, error => { console.error(error); report.error = error.stack; return 1 }).then(code => {
  try { stopAll() } catch {}
  for (const [from, to] of [[path.join(install, 'update/launcher.log'), 'launcher.log'], [path.join(install, 'update/transaction.json'), 'transaction.json'], [path.join(profile, 'logs/eridion.log'), 'eridion.log']]) if (fs.existsSync(from)) fs.copyFileSync(from, path.join(out, to))
  fs.writeFileSync(path.join(out, 'report.json'), JSON.stringify(report, null, 2))
  process.exit(code)
})
