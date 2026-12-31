// Publication that is interrupted, repeated, disturbed or started twice.
// Every folder is temporary and every file synthetic.
const test = require('node:test')
const assert = require('node:assert/strict')
const { spawn, spawnSync } = require('node:child_process')
const fs = require('node:fs')
const os = require('node:os')
const path = require('node:path')
const { site } = require('../../scripts/release/site.cjs')
const { publish, MARK } = require('../../scripts/release/publish.cjs')
const { releaseFiles, digest } = require('../helpers/release-fixture.cjs')

const PROGRAM = path.resolve(__dirname, '../../scripts/release/publish.cjs')
const LINUX = process.platform === 'linux' // the servers; elsewhere there is no flock
const OLD = '1.0.0-rc.1'; const NEW = '1.0.0-rc.2'
const temp = t => { const d = fs.mkdtempSync(path.join(os.tmpdir(), 'eridion-publish-')); t.after(() => fs.rmSync(d, { recursive: true, force: true })); return d }
const tree = dir => Object.fromEntries(fs.readdirSync(dir, { recursive: true, withFileTypes: true }).filter(e => e.isFile()).map(e => path.join(e.parentPath, e.name)).sort().map(f => [path.relative(dir, f).split(path.sep).join('/'), digest(fs.readFileSync(f))]))
const put = (dir, name, text) => { const f = path.join(dir, name); fs.mkdirSync(path.dirname(f), { recursive: true }); fs.writeFileSync(f, text) }

// A signed repository in form only: number n names the packages of its versions.
function repository (dir, n, versions) {
  for (const v of versions) put(dir, `targets/releases/${v}/${'a'.repeat(64)}.eridion-${v}.update.zip`, 'package ' + v)
  put(dir, 'metadata/1.root.json', 'root')
  put(dir, `metadata/${n}.targets.json`, JSON.stringify({ versions })); put(dir, `metadata/${n}.snapshot.json`, JSON.stringify({ targets: n }))
  put(dir, 'metadata/timestamp.json', JSON.stringify({ signed: { version: n } }))
  return dir
}

// The prepared site, first with the old version and then with both.
function prepare (t) {
  const first = temp(t); const both = temp(t); const repo = temp(t)
  const add = (out, version, date) => { const files = releaseFiles(temp(t), { version }); site({ files, notes: path.join(files, 'notes.md'), date, out, repository: repo }) }
  repository(repo, 1, [OLD]); add(first, OLD, '2027-01-01'); fs.cpSync(first, both, { recursive: true })
  repository(repo, 2, [OLD, NEW]); add(both, NEW, '2027-02-01')
  const target = (kind = 'production', from = first) => { const d = temp(t); fs.cpSync(from, d, { recursive: true }); fs.writeFileSync(path.join(d, MARK), kind + '\n'); return d }
  const empty = (kind = 'production') => { const d = temp(t); fs.writeFileSync(path.join(d, MARK), kind + '\n'); return d }
  return { first, both, target, empty }
}
const finished = (target, from) => { const { [MARK]: mark, ...rest } = tree(target); assert.ok(mark); assert.deepEqual(rest, tree(from)) }

// What visitors and installations may see at any moment: a version complete
// or not at all, nothing of the old version changed, and an update list only
// with everything it names.
function sound (target, { first, both }, step) {
  const now = tree(target); const old = tree(first); const next = tree(both)
  const served = Object.fromEntries(Object.entries(now).filter(([f]) => !f.startsWith('.')))
  for (const f of Object.keys(old)) assert.ok([old[f], next[f]].includes(served[f]), `${step}: ${f}`)
  for (const f of Object.keys(served)) assert.ok([old[f], next[f]].includes(served[f]), `${step}: ${f} is incomplete`)
  const has = prefix => Object.keys(next).filter(f => f.startsWith(prefix)); const version = has(`releases/${NEW}/`)
  if (version.some(f => served[f])) for (const f of version) assert.equal(served[f], next[f], `${step}: ${NEW} is visible without ${f}`)
  if (served['releases/index.html'] === next['releases/index.html']) for (const f of version) assert.equal(served[f], next[f], `${step}: listed without ${f}`)
  if (served['updates/metadata/timestamp.json'] === next['updates/metadata/timestamp.json']) assert.deepEqual(served, next, step + ': the timestamp was not last')
}

test('an interrupted copy leaves no version, and the same approval completes it', t => {
  const p = prepare(t); const target = p.target(); const rename = fs.renameSync; const copy = fs.copyFileSync
  for (const [name, original] of [['copyFileSync', copy], ['renameSync', rename]]) {
    for (let at = 1; ; at++) {
      const fresh = p.target(); let n = 0
      const mock = t.mock.method(fs, name, (...a) => { if (++n === at) throw Object.assign(new Error('ENOSPC: no space left on device'), { code: 'ENOSPC' }); return original(...a) })
      let failed = false
      try { publish({ site: p.both, target: fresh, approve: NEW }) } catch (e) { assert.match(e.message, /ENOSPC/); failed = true }
      mock.mock.restore()
      if (!failed) { assert.ok(at > 5, name + ' was interrupted'); break }
      sound(fresh, p, `${name} ${at}`)
      publish({ site: p.both, target: fresh, approve: NEW }); finished(fresh, p.both)
    }
  }
  publish({ site: p.both, target, approve: NEW }); finished(target, p.both)
})

test('a copy that differs from its source is not published', t => {
  const p = prepare(t); const target = p.target(); const before = tree(target); const copy = fs.copyFileSync
  const mock = t.mock.method(fs, 'copyFileSync', (a, b, ...c) => { copy(a, b, ...c); if (String(a).endsWith('setup.exe')) fs.truncateSync(b, 3) })
  assert.throws(() => publish({ site: p.both, target, approve: NEW }), /copy/); mock.mock.restore()
  assert.deepEqual(tree(target), before)
})

test('a publisher that is killed at any step can be started again', { skip: !LINUX }, async t => {
  const p = prepare(t); const hook = path.join(temp(t), 'kill.cjs')
  // Ends the process without any clean-up just before or after one step.
  fs.writeFileSync(hook, `const fs = require('node:fs'); let n = 0; const at = Number(process.env.KILL_AT)
const die = () => { if (++n === at) { process.kill(process.pid, 'SIGKILL'); for (;;); } }
for (const name of ['mkdirSync', 'mkdtempSync', 'copyFileSync', 'renameSync', 'rmSync']) { const f = fs[name]; fs[name] = (...a) => { die(); const r = f(...a); die(); return r } }`)
  const run = at => new Promise(resolve => spawn(process.execPath, ['--require', hook, PROGRAM, '--site', p.both, '--target', at.target, '--approve-production', NEW], { env: { ...process.env, KILL_AT: String(at.step) }, stdio: 'ignore' }).on('close', (code, signal) => resolve({ code, signal })))
  let done = false; let killed = 0
  for (let step = 1; !done; step += 8) {
    await Promise.all(Array.from({ length: 8 }, async (_, i) => {
      const at = { step: step + i, target: p.target() }; const r = await run(at)
      if (!r.signal) { assert.equal(r.code, 0); done = true } else { killed++; sound(at.target, p, 'killed at ' + at.step); publish({ site: p.both, target: at.target, approve: NEW }) }
      finished(at.target, p.both)
    }))
  }
  assert.ok(killed > 20, 'steps: ' + killed)
})

test('publishing the same again changes nothing, and still needs the approval', t => {
  const p = prepare(t); const target = p.target(); publish({ site: p.both, target, approve: NEW })
  assert.deepEqual(publish({ site: p.both, target, approve: NEW }).added, []); finished(target, p.both)
  for (const approve of [undefined, '9.9.9']) assert.throws(() => publish({ site: p.both, target, approve }), /approve-production/)
  // An older site would take the newer version off the list.
  assert.throws(() => publish({ site: p.first, target, approve: OLD }), new RegExp(NEW)); finished(target, p.both)
})

test('what an earlier publisher left half done is completed only if it is the same', t => {
  const p = prepare(t); const folder = target => path.join(target, 'releases', NEW)
  const partial = change => { const target = p.target(); fs.mkdirSync(folder(target)); change(folder(target)); return target }
  const from = name => path.join(p.both, 'releases', NEW, name); const SETUP = `eridion-${NEW}-windows-amd64-setup.exe`
  for (const change of [() => {}, d => fs.copyFileSync(from('SHA256SUMS'), path.join(d, 'SHA256SUMS')), d => { fs.copyFileSync(from('SHA256SUMS'), path.join(d, 'SHA256SUMS')); fs.writeFileSync(path.join(d, '.publishing-' + SETUP), 'hal') }]) {
    const target = partial(change)
    assert.throws(() => publish({ site: p.both, target }), /approve-production/)
    publish({ site: p.both, target, approve: NEW }); finished(target, p.both)
  }
  for (const change of [d => fs.writeFileSync(path.join(d, SETUP), 'other'), d => fs.writeFileSync(path.join(d, 'unknown.txt'), 'x')]) {
    const target = partial(change); const before = tree(target)
    assert.throws(() => publish({ site: p.both, target, approve: NEW }), /already published with other content[\s\S]*To repair/); assert.deepEqual(tree(target), before)
  }
  const target = p.target(); fs.writeFileSync(folder(target), 'a file'); assert.throws(() => publish({ site: p.both, target, approve: NEW }), /not a folder/)
})

test('published files are never changed, and an incomplete site is refused', t => {
  const p = prepare(t); const target = p.target(); const before = tree(target)
  const changed = change => { const d = temp(t); fs.cpSync(p.both, d, { recursive: true }); change(d); return d }
  const refused = (change, why) => { assert.throws(() => publish({ site: changed(change), target, approve: NEW }), why); assert.deepEqual(tree(target), before) }
  refused(d => put(d, `releases/${OLD}/SHA256SUMS`, 'x'), /already published with other content/)
  refused(d => put(d, 'updates/metadata/1.targets.json', 'x'), /already published with other content/)
  refused(d => fs.rmSync(path.join(d, `releases/${NEW}/release.json`)), /release\.json/)
  refused(d => fs.rmSync(path.join(d, `releases/${NEW}/eridion-${NEW}-source.tar.gz`)), /missing for .*source\.tar\.gz/)
  refused(d => put(d, `releases/${NEW}/eridion-${NEW}-source.tar.gz`, 'x'), /SHA256SUMS/)
  refused(d => put(d, `releases/${NEW}/extra.exe`, 'x'), /not a file of .*extra\.exe/)
  // An entry that is missing from the manifest, or there twice, was accepted.
  const manifest = edit => d => { const f = path.join(d, `releases/${NEW}/release.json`); const r = JSON.parse(fs.readFileSync(f, 'utf8')); edit(r); fs.writeFileSync(f, JSON.stringify(r, null, 2) + '\n') }
  refused(manifest(r => { r.files = r.files.filter(f => !f.name.endsWith('setup.exe')) }), /release\.json/)
  refused(manifest(r => { r.files.push(r.files[0]) }), /release\.json/)
  refused(d => put(d, 'releases/.preparing-x/file', 'x'), /hidden/)
  refused(d => put(d, 'updates/metadata/timestamp.json', JSON.stringify({ signed: { version: 0 } })), /newer update metadata/)
  refused(d => put(d, 'updates/metadata/timestamp.json', JSON.stringify({ signed: { version: 1 }, other: true })), /timestamp/)
  refused(d => fs.rmSync(path.join(d, 'releases', OLD), { recursive: true }), new RegExp(OLD))
})

// Independent review, 30 December: a page with a foreign link or exchanged
// checksums was published, because both only had to occur somewhere in it.
test('only pages that follow from the manifest are published', t => {
  const p = prepare(t); const target = p.target(); const before = tree(target)
  const refused = (name, change, to = target) => {
    const site = temp(t); fs.cpSync(p.both, site, { recursive: true }); const f = path.join(site, name); fs.writeFileSync(f, change(fs.existsSync(f) ? fs.readFileSync(f, 'utf8') : ''))
    const old = tree(to); assert.throws(() => publish({ site, target: to, approve: NEW }), new RegExp(path.posix.basename(name).replace('.', '\\.')), name); assert.deepEqual(tree(to), old)
  }
  const link = s => s.replace('</main>', '<a href="/releases/unapproved.exe">Download</a></main>')
  const exchanged = s => { const [a, b] = [...s.matchAll(/SHA-256 ([0-9a-f]{64})/g)].map(m => m[1]); return s.replace(a, '?').replace(b, a).replace('?', b) }
  for (const page of [`releases/${NEW}/index.html`, `releases/${OLD}/index.html`]) for (const change of [link, exchanged]) { refused(page, change); refused(page, change, p.empty('staging')) }
  refused('releases/index.html', link); refused('releases/index.html', s => s.replaceAll(NEW, '9.9.9'))
  refused('releases/other.html', () => '<a href="x.exe">x</a>'); refused('releases/assets/style.css', s => s + 'small{display:none}')
  assert.deepEqual(tree(target), before); publish({ site: p.both, target, approve: NEW }); finished(target, p.both)
})

// The text of the pages may change between two versions of ERIDION. What was
// published before that stays as it is, and does not stop the next version.
test('a page that is already published stays valid, but only as it was published', t => {
  const p = prepare(t); const page = `releases/${OLD}/index.html`; const earlier = s => s.replace('<h2>About</h2>', '<h2>About ERIDION</h2>')
  const edit = (dir, change) => fs.writeFileSync(path.join(dir, page), change(fs.readFileSync(path.join(dir, page), 'utf8')))
  const target = p.target(); edit(target, earlier); const site = temp(t); fs.cpSync(p.both, site, { recursive: true }); edit(site, earlier)
  publish({ site, target, approve: NEW }); finished(target, site)
  // Neither the published page nor the one that the manifest gives.
  const other = p.target(); edit(other, earlier); const before = tree(other); edit(site, s => s.replace('Download</a>', 'Get</a>'))
  assert.throws(() => publish({ site, target: other, approve: NEW }), /index\.html/); assert.deepEqual(tree(other), before)
  // A page that was not published yet has no such excuse, also when its version is there in part.
  edit(site, () => fs.readFileSync(path.join(p.both, page), 'utf8')); const fresh = path.join(site, `releases/${NEW}/index.html`); fs.writeFileSync(fresh, earlier(fs.readFileSync(fresh, 'utf8')))
  const part = p.target(); fs.mkdirSync(path.join(part, 'releases', NEW)); fs.copyFileSync(fresh, path.join(part, `releases/${NEW}/index.html`))
  assert.throws(() => publish({ site, target: part, approve: NEW }), /index\.html/)
})

test('the list of releases names every version, also when the target has an older one', t => {
  const p = prepare(t); const list = 'releases/index.html'; const folder = 'releases/' + NEW
  const old = temp(t); fs.cpSync(p.both, old, { recursive: true }); fs.copyFileSync(path.join(p.first, list), path.join(old, list)); assert.ok(!fs.readFileSync(path.join(old, list), 'utf8').includes(NEW))
  for (const kind of ['production', 'staging']) {
    for (const [name, interrupted] of [
      ['a new publication', () => {}],
      ['resumed with a part of the version', d => { fs.mkdirSync(path.join(d, folder)); fs.copyFileSync(path.join(p.both, folder, 'SHA256SUMS'), path.join(d, folder, 'SHA256SUMS')) }],
      ['resumed between the version and the list', d => fs.cpSync(path.join(p.both, folder), path.join(d, folder), { recursive: true })]
    ]) {
      const target = p.target(kind); interrupted(target); const before = tree(target)
      assert.throws(() => publish({ site: old, target, approve: NEW }), /releases\/index\.html is not exactly/, `${kind}, ${name}`); assert.deepEqual(tree(target), before, name)
      publish({ site: p.both, target, approve: NEW }); finished(target, p.both)
    }
  }
})

test('packages come before the metadata, pages after the version, and the timestamp last', t => {
  const p = prepare(t); const target = p.target(); const order = []; const rename = fs.renameSync
  t.mock.method(fs, 'renameSync', (a, b) => { rename(a, b); order.push(path.relative(target, b).split(path.sep).join('/')) })
  publish({ site: p.both, target, approve: NEW })
  const at = f => { const i = order.findIndex(o => o.startsWith(f)); assert.notEqual(i, -1, f); return i }
  assert.ok(at('updates/targets/') < at('updates/metadata/2.targets.json')); assert.ok(at('updates/metadata/2.targets.json') < at('updates/metadata/2.snapshot.json'))
  assert.ok(at(`releases/${NEW}`) < at('releases/index.html')); assert.equal(order.at(-1), 'updates/metadata/timestamp.json')
})

test('two publishers do not disturb each other', { skip: !LINUX }, async t => {
  const p = prepare(t); const run = target => new Promise(resolve => { let text = ''; const c = spawn(process.execPath, [PROGRAM, '--site', p.both, '--target', target, '--approve-production', NEW]); c.stderr.on('data', d => { text += d }); c.on('close', code => resolve({ code, text })) })
  for (let i = 0; i < 4; i++) {
    const target = p.target(); const results = await Promise.all([run(target), run(target), run(target)])
    assert.ok(results.some(r => r.code === 0)); for (const r of results) if (r.code !== 0) assert.match(r.text, /Another publication is running/)
    finished(target, p.both)
  }
  // While somebody holds the lock nothing happens; it ends with its holder.
  const target = p.target(); const before = tree(target)
  const holder = spawn('flock', [path.join(target, MARK), 'sh', '-c', 'echo held; exec cat'], { stdio: ['pipe', 'pipe', 'inherit'] }); await new Promise(resolve => holder.stdout.once('data', resolve))
  assert.throws(() => publish({ site: p.both, target, approve: NEW }), /Another publication is running/); assert.deepEqual(tree(target), before)
  holder.stdin.end(); await new Promise(resolve => holder.once('close', resolve))
  publish({ site: p.both, target, approve: NEW }); finished(target, p.both)
})

// The services that sign new dates, with the commands their units really
// run: only the folders of the server and the signing program are replaced.
const UNITS = path.resolve(__dirname, '../../deploy/ct111/systemd'); const SERVER = '/srv/eridion-release/site'
const writers = fs.readdirSync(UNITS).filter(n => / renew /.test(fs.readFileSync(path.join(UNITS, n), 'utf8')))
function service (unit, target, runtime, program) {
  const command = /^ExecStart=(.*)$/m.exec(fs.readFileSync(path.join(UNITS, unit), 'utf8'))[1]
  const words = command.split(' ').map(w => w.replace('/usr/local/lib/eridion-release/eridion-release', program).replace(SERVER, target).replace('/run/eridion-release', runtime).replace(/\$\{CREDENTIALS_DIRECTORY\}/, runtime).replace('%i', '2'))
  assert.ok(!words.some(w => /^\/(srv|run)\//.test(w)), words.join(' ')); return words
}

test('a renewal or acceptance during a publication is never undone', { skip: !LINUX }, async t => {
  const p = prepare(t); assert.deepEqual(writers.sort(), ['eridion-accept@.service', 'eridion-renew.service'])
  for (const unit of writers) {
    const target = p.target(); const runtime = temp(t); const log = path.join(runtime, 'log'); const program = path.join(runtime, 'renew'); const stamp = path.join(target, 'updates/metadata/timestamp.json')
    // Two numbers higher than what is published, as after two renewals: 3 before the publication's 2.
    fs.writeFileSync(program, `#!${process.execPath}
const fs = require('node:fs'); const f = process.argv[process.argv.indexOf('--repository') + 1] + '/metadata/timestamp.json'
const version = JSON.parse(fs.readFileSync(f, 'utf8')).signed.version + 2
fs.writeFileSync(f + '.new', JSON.stringify({ signed: { version } })); fs.renameSync(f + '.new', f); fs.appendFileSync(${JSON.stringify(log)}, version + '\\n')`, { mode: 0o755 })
    const [command, ...args] = service(unit, target, runtime, program); let ended; const rename = fs.renameSync
    // It starts immediately before the publisher's last step and has a second to do its work.
    const mock = t.mock.method(fs, 'renameSync', (a, b) => {
      if (b === stamp) { const c = spawn(command, args, { stdio: ['ignore', 'inherit', 'inherit'] }); ended = new Promise(resolve => c.once('close', resolve)); Atomics.wait(new Int32Array(new SharedArrayBuffer(4)), 0, 0, 1000) }
      return rename(a, b)
    })
    publish({ site: p.both, target, approve: NEW }); mock.mock.restore()
    assert.equal(await ended, 0, unit); const written = Number(fs.readFileSync(log, 'utf8')); const now = JSON.parse(fs.readFileSync(stamp, 'utf8')).signed.version
    assert.ok(now >= written, `${unit}: publication reported success and replaced version ${written} with ${now}`); assert.equal(now, 4, unit + ' continues from what was published')
  }
})

test('a publication does not start while a service writes', { skip: !LINUX }, async t => {
  const p = prepare(t)
  for (const unit of writers) {
    const target = p.target(); const runtime = temp(t); const program = path.join(runtime, 'renew'); fs.writeFileSync(program, '#!/bin/sh\necho started; exec cat\n', { mode: 0o755 }); const before = tree(target)
    const [command, ...args] = service(unit, target, runtime, program)
    const c = spawn(command, args, { stdio: ['pipe', 'pipe', 'inherit'] }); const ended = new Promise(resolve => c.once('close', resolve)); await new Promise(resolve => c.stdout.once('data', resolve))
    try { assert.throws(() => publish({ site: p.both, target, approve: NEW }), /renewal/, unit); assert.deepEqual(tree(target), before) } finally { c.stdin.end(); await ended }
    publish({ site: p.both, target, approve: NEW }); finished(target, p.both)
  }
})

test('newer update metadata from a program without the lock stops the publication', t => {
  const p = prepare(t); const target = p.target(); const stamp = path.join(target, 'updates/metadata/timestamp.json'); const newer = JSON.stringify({ signed: { version: 3 } }); const rename = fs.renameSync
  const mock = t.mock.method(fs, 'renameSync', (a, b) => { rename(a, b); if (b === path.join(target, 'releases/index.html')) fs.writeFileSync(stamp, newer) })
  assert.throws(() => publish({ site: p.both, target, approve: NEW }), /timestamp\.json was not replaced/); mock.mock.restore()
  assert.equal(fs.readFileSync(stamp, 'utf8'), newer); assert.ok(!fs.readdirSync(target).some(n => n.startsWith('.publishing-')))
})

// Maintainer decision of 30 December: the two renewal keys have different
// passphrases. A unit loads exactly what its command names.
test('each renewal key has its own passphrase in both services', () => {
  assert.equal(writers.length, 2)
  for (const n of writers) {
    const text = fs.readFileSync(path.join(UNITS, n), 'utf8'); const command = /^ExecStart=(.*)$/m.exec(text)[1]
    const loaded = [...text.matchAll(/^LoadCredential=([^:\n]+):(.+)$/gm)]
    for (const [, name, file] of loaded) assert.equal(file, '/etc/eridion-release/' + name, n)
    assert.deepEqual([...command.matchAll(/(--[a-z-]+) \$\{CREDENTIALS_DIRECTORY\}\/(\S+)/g)].map(m => m.slice(1)), [['--root', 'root.json'], ['--snapshot-key', 'snapshot.key'], ['--timestamp-key', 'timestamp.key'], ['--snapshot-passphrase-file', 'snapshot.passphrase'], ['--timestamp-passphrase-file', 'timestamp.passphrase']], n)
    assert.deepEqual(loaded.map(m => m[1]), ['root.json', 'snapshot.key', 'timestamp.key', 'snapshot.passphrase', 'timestamp.passphrase'], n)
    assert.doesNotMatch(command, / --passphrase-file /, n)
  }
})

test('every described renewal takes the lock of the target', () => {
  const lock = `${SERVER}/${MARK}`
  for (const n of writers) { const text = fs.readFileSync(path.join(UNITS, n), 'utf8'); assert.match(text, new RegExp(`^ExecStart=/usr/bin/flock --timeout \\d+ ${lock.replaceAll('.', '\\.')} `, 'm'), n); assert.doesNotMatch(text, /\/run\//, n) }
  // By hand the same command as in the service, with the files where they lie.
  const command = /^ExecStart=\/usr\/bin\/(.*)$/m.exec(fs.readFileSync(path.join(UNITS, 'eridion-renew.service'), 'utf8'))[1].replace(/\$\{CREDENTIALS_DIRECTORY\}/g, '$E')
  const docs = path.resolve(__dirname, '../../docs/release'); let found = 0
  for (const n of fs.readdirSync(docs).filter(n => n.endsWith('.md'))) for (const line of fs.readFileSync(path.join(docs, n), 'utf8').split(/\r?\n/)) if (/^\S.*eridion-release renew --/.test(line)) { found++; assert.ok(line.startsWith(`flock --timeout 300 ${lock} `), `${n}: ${line}`); assert.ok(line === command || line.startsWith(command + ' '), `${n}: ${line}`) }
  assert.equal(found, 2)
})

test('staging needs no approval and stays apart from production', t => {
  const p = prepare(t); const staging = p.empty('staging'); assert.deepEqual(publish({ site: p.both, target: staging }).added.sort(), [OLD, NEW]); finished(staging, p.both)
  const review = temp(t); fs.cpSync(path.join(p.first, 'releases'), path.join(review, 'releases'), { recursive: true }); publish({ site: review, target: staging }) // a smaller review copy is allowed there
  const empty = p.empty(); assert.throws(() => publish({ site: p.both, target: empty, approve: NEW }), /one new version/); assert.deepEqual(Object.keys(tree(empty)), [MARK])
  const r = spawnSync(process.execPath, [PROGRAM, '--site', p.first, '--target', empty, '--approve-production', OLD], { encoding: 'utf8' }); assert.equal(r.status, 0, r.stderr); finished(empty, p.first)
})
