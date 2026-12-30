// The release hosting of CT 111 (deploy/ct111) with the real programs, on a
// disposable Linux computer (CI): systemd, nginx, the renewal service and
// the publishing procedure of docs/release/ct111.md, with the candidate's
// files and synthetic keys made for this run. A stand-in for the existing
// website shows that nothing of it changes. No server is contacted.
//
// Usage: node scripts/testing/hosting-e2e.cjs --tool PROGRAM --files DIR --out DIR
const assert = require('node:assert/strict')
const { execFileSync, spawn, spawnSync } = require('node:child_process')
const crypto = require('node:crypto')
const fs = require('node:fs')
const os = require('node:os')
const path = require('node:path')
const { site } = require('../release/site.cjs')
const { prepare } = require('../release/github.cjs')

if (process.env.CI !== 'true') throw new Error('This test installs services: run it only on a disposable computer')
const opt = name => path.resolve(process.argv[process.argv.indexOf('--' + name) + 1])
const tool = opt('tool'); const files = opt('files'); const out = opt('out'); fs.mkdirSync(out, { recursive: true })
const root = path.resolve(__dirname, '../..'); const work = fs.mkdtempSync(path.join(os.tmpdir(), 'eridion-hosting-'))
const report = { steps: [] }
const note = (step, facts = {}) => { report.steps.push({ step, ...facts }); console.log('✓ ' + step, Object.keys(facts).length ? JSON.stringify(facts) : '') }
const sudo = (...a) => execFileSync('sudo', a, { encoding: 'utf8', stdio: ['ignore', 'pipe', 'inherit'], maxBuffer: 1 << 28 })
const tried = (...a) => spawnSync('sudo', a, { encoding: 'utf8' }).status
const put = (file, text) => { const f = path.join(work, 'put'); fs.writeFileSync(f, text); sudo('install', '-D', '-m', '644', f, file) }
const BASE = '/srv/eridion-release'; const SITE = BASE + '/site'; const METADATA = SITE + '/updates/metadata'; const LOCK = SITE + '/.eridion-release-target'
const URL80 = 'http://127.0.0.1'
const get = async (p, options = {}, base = URL80) => { const r = await fetch(base + p, { redirect: 'manual', ...options }); return { status: r.status, headers: Object.fromEntries(r.headers), body: Buffer.from(await r.arrayBuffer()) } }
const stable = r => ({ status: r.status, body: r.body.toString('base64'), headers: Object.fromEntries(Object.entries(r.headers).filter(([k]) => !['date', 'connection', 'keep-alive'].includes(k))) })
const sha = b => crypto.createHash('sha256').update(b).digest('hex')
const versions = () => { const t = JSON.parse(sudo('cat', METADATA + '/timestamp.json')).signed; const s = JSON.parse(sudo('cat', `${METADATA}/${t.meta['snapshot.json'].version}.snapshot.json`)).signed; return { timestamp: t.version, snapshot: s.version, targets: s.meta['targets.json'].version } }
const alerts = () => sudo('journalctl', '-t', 'eridion-alert', '--no-pager', '-o', 'cat').split('\n').filter(l => /failed/.test(l)).length
const until = async (what, check) => { for (let i = 0; i < 60; i++) { if (await check()) return; await new Promise(resolve => setTimeout(resolve, 500)) } throw new Error('timed out: ' + what) }

async function main () {
  // ---- The existing website, with patterns that could catch new paths.
  for (const [f, text] of [['index.html', '<h1>home</h1>'], ['privacy.html', '<h1>privacy</h1>'], ['auth/frontier/callback/index.html', '<h1>return</h1>'], ['atlas/latest.json', '{"atlas":1}'], ['assets/portal.css', 'body{}'], ['releases/old.html', 'must not appear'], ['updates/old.json', '{}']]) put('/srv/old-site/' + f, text)
  put('/etc/nginx/sites-available/default', `server {
  listen 80 default_server; server_name _; root /srv/old-site; index index.html;
  add_header Content-Security-Policy "default-src 'none'" always;
  location /auth/ { add_header Cache-Control "no-store" always; }
  location /atlas/ { add_header Cache-Control "no-cache, max-age=0, must-revalidate" always; }
  location ~* \\.(html|json|css|zip|exe)$ { add_header X-Old-Pattern yes always; }
  #INCLUDE
}
`)
  sudo('nginx', '-t'); sudo('systemctl', 'restart', 'nginx')
  const OLD = ['/', '/privacy.html', '/auth/frontier/callback/?code=x&state=y', '/auth/frontier/callback/index.html', '/atlas/latest.json', '/assets/portal.css', '/nothing.html']
  const before = {}; for (const p of OLD) before[p] = stable(await get(p))

  // ---- Setup, twice, and the web server.
  const setup = path.join(root, 'deploy/ct111/setup.sh')
  sudo(setup, '--tool', tool); sudo(setup, '--tool', tool)
  sudo('install', '-m', '644', path.join(root, 'deploy/ct111/nginx/eridion-releases.conf'), '/etc/nginx/snippets/eridion-releases.conf')
  sudo('sed', '-i', 's|#INCLUDE|include /etc/nginx/snippets/eridion-releases.conf;|', '/etc/nginx/sites-available/default')
  sudo('install', '-m', '644', path.join(root, 'deploy/ct111/nginx/eridion-staging.conf'), '/etc/nginx/sites-enabled/eridion-staging.conf')
  put('/etc/nginx/eridion-staging.htpasswd', 'maintainer:' + execFileSync('openssl', ['passwd', '-6', 'synthetic'], { encoding: 'utf8' }))
  sudo('nginx', '-t'); sudo('systemctl', 'reload', 'nginx')
  await until('the new configuration', async () => (await get('/updates/old.json')).status === 404)
  assert.equal((await get('/releases/old.html')).status, 404)
  assert.equal(spawnSync('systemctl', ['is-enabled', 'eridion-renew.timer'], { encoding: 'utf8' }).stdout.trim(), 'disabled', 'setup must not start anything')
  note('set up beside the existing website; nothing is started')

  // ---- The ceremony with synthetic keys, on "the signing computer".
  const keys = path.join(work, 'keys'); fs.mkdirSync(keys); const prepared = path.join(work, 'updates')
  // The two renewal keys have passphrases of their own, as in production.
  const phrase = k => path.join(work, (['snapshot', 'timestamp'].includes(k) ? k : 'offline') + '.passphrase')
  for (const k of ['offline', 'snapshot', 'timestamp']) fs.writeFileSync(path.join(work, k + '.passphrase'), `synthetic ${k} passphrase\n`)
  const run = (...a) => execFileSync(tool, a, { encoding: 'utf8' }).trim()
  const pub = {}; for (const [k, role] of [['root-1', 'root'], ['root-2', 'root'], ['root-3', 'root'], ['targets', 'targets'], ['snapshot', 'snapshot'], ['timestamp', 'timestamp']]) pub[k] = run('key-new', '--role', role, '--out', path.join(keys, k), '--passphrase-file', phrase(k))
  const sign = (name, ...by) => { for (const k of by) run('sign', '--repository', prepared, '--file', name, '--key', path.join(keys, k), '--passphrase-file', phrase(k)) }
  sign(run('root-new', '--repository', prepared, '--role', `root=${pub['root-1']},${pub['root-2']},${pub['root-3']}:2`, ...['targets', 'snapshot', 'timestamp'].flatMap(r => ['--role', `${r}=${pub[r]}:1`])), 'root-1', 'root-3')
  run('root-check', '--file', path.join(prepared, 'metadata/1.root.json'))
  sudo('install', '-m', '644', path.join(prepared, 'metadata/1.root.json'), '/etc/eridion-release/root.json')
  const unlock = (forSnapshot, forTimestamp) => { for (const [k, file] of [['snapshot', forSnapshot], ['timestamp', forTimestamp]]) sudo('install', '-m', '600', file, `/etc/eridion-release/${k}.passphrase`) }
  for (const k of ['snapshot', 'timestamp']) sudo('install', '-m', '600', path.join(keys, k), `/etc/eridion-release/${k}.key`)
  unlock(phrase('snapshot'), phrase('timestamp'))
  const E = '/etc/eridion-release'; const byHand = (repository, ...a) => ['flock', '--timeout', '300', LOCK, '/usr/local/lib/eridion-release/eridion-release', 'renew', '--repository', repository, '--root', E + '/root.json', '--snapshot-key', E + '/snapshot.key', '--timestamp-key', E + '/timestamp.key', '--snapshot-passphrase-file', E + '/snapshot.passphrase', '--timestamp-passphrase-file', E + '/timestamp.passphrase', ...a]; const renew = (...a) => sudo(...byHand(...a))
  // The trial of ct111.md: both keys are opened, and nothing can be written.
  const trial = spawnSync('sudo', byHand(SITE + '/updates'), { encoding: 'utf8' }); assert.notEqual(trial.status, 0); assert.match(trial.stderr, /nothing is published yet/); assert.equal(sudo('ls', '-A', METADATA), '')

  // ---- Who can reach what.
  for (const f of ['snapshot.key', 'timestamp.key', 'snapshot.passphrase', 'timestamp.passphrase']) for (const user of ['www-data', 'eridion-renew']) assert.notEqual(tried('-u', user, 'cat', '/etc/eridion-release/' + f), 0, `${user} reads ${f}`)
  for (const dir of [SITE, SITE + '/releases', SITE + '/updates/targets', METADATA, BASE + '/staging', BASE + '/incoming']) assert.notEqual(tried('-u', 'www-data', 'touch', dir + '/x'), 0, 'the web server writes to ' + dir)
  for (const dir of [SITE, SITE + '/releases', SITE + '/updates/targets', BASE + '/staging', BASE + '/incoming']) assert.notEqual(tried('-u', 'eridion-renew', 'touch', dir + '/x'), 0, 'the renewal service writes to ' + dir)
  assert.notEqual(tried('-u', 'eridion-renew', 'ls', BASE + '/staging'), 0)
  note('the web server and the renewal service cannot read a key; only the metadata folder is writable, for the renewal service only')

  // ---- A release: prepared, looked at in staging, copied, accepted.
  const notes = path.join(root, 'docs/release/notes-candidate.md'); const date = '2026-12-23'
  const packages = fs.readdirSync(files).filter(n => n.endsWith('.update.zip')).map(n => path.join(files, n)); assert.equal(packages.length, 2)
  sign(run('targets', '--repository', prepared, '--released', date, '--notes', notes, ...packages.flatMap(p => ['--add', p])), 'targets')
  assert.ok(!fs.existsSync(path.join(prepared, 'metadata/timestamp.json')), 'the signing computer makes no timestamp')
  const publish = (...a) => sudo(process.execPath, path.join(root, 'scripts/release/publish.cjs'), ...a)
  const staged = path.join(work, 'staged'); const made = site({ files, notes, date, out: staged, staging: true }); publish('--site', staged, '--target', BASE + '/staging')
  const S = 'http://127.0.0.1:8089'; const login = { headers: { Authorization: 'Basic ' + Buffer.from('maintainer:synthetic').toString('base64') } }
  assert.equal((await get('/releases/', {}, S)).status, 401); const page = await get('/releases/', login, S); assert.equal(page.status, 200); assert.match(page.body.toString(), /Staging copy/)
  const lan = Object.values(os.networkInterfaces()).flat().find(i => i.family === 'IPv4' && !i.internal).address
  assert.equal((await get('/releases/', login, `http://${lan}:8089`)).status, 403, 'staging answers an address that is not listed'); assert.equal((await get('/releases/')).status, 404)
  note('staging needs a listed address and a password, and is not on the public site')

  const final = path.join(work, 'final'); site({ files, notes, date, out: final, repository: prepared })
  assert.equal(prepare({ site: final, version: made.version, out: path.join(out, 'github'), readme: path.join(root, 'README.md') }).assets.length, 11)
  assert.throws(() => publish('--site', staged, '--target', SITE, '--approve-production', made.version)); assert.throws(() => publish('--site', final, '--target', SITE))
  // As an interrupted publisher left it before 26 December: one file only.
  put(`${SITE}/releases/${made.version}/SHA256SUMS`, fs.readFileSync(path.join(final, 'releases', made.version, 'SHA256SUMS')))
  publish('--site', final, '--target', SITE, '--approve-production', made.version)
  const published = sudo('find', SITE, '-type', 'f', '-printf', '%P %s %T@\\n'); publish('--site', final, '--target', SITE, '--approve-production', made.version)
  assert.equal(sudo('find', SITE, '-type', 'f', '-printf', '%P %s %T@\\n'), published, 'publishing again changed a file')
  assert.equal(sudo('find', SITE, '-name', '.publishing-*'), '', 'private copies are left')
  note('an incomplete version was completed, and the same command again changed nothing')
  assert.equal((await get('/updates/metadata/timestamp.json')).status, 404, 'offered before the list was accepted')
  sudo('systemctl', 'start', 'eridion-renew.service'); assert.equal((await get('/updates/metadata/timestamp.json')).status, 404, 'a renewal published the first list')
  sudo('systemctl', 'start', 'eridion-accept@1.service'); assert.deepEqual(versions(), { timestamp: 1, snapshot: 1, targets: 1 })
  assert.match(sudo('/usr/local/lib/eridion-release/eridion-release', 'verify', '--repository', SITE + '/updates', '--root', '/etc/eridion-release/root.json'), new RegExp(made.version.replaceAll('.', '\\.') + ' windows/amd64'))
  note('published by copying, and offered only after the signed list was accepted', { version: made.version })

  // ---- What visitors and installations receive.
  const listed = (await get(`/releases/${made.version}/SHA256SUMS`)).body.toString().trim().split('\n').map(l => l.split('  '))
  assert.ok(listed.length >= 9); for (const [sum, name] of listed) { const r = await get(`/releases/${made.version}/${name}`); assert.equal(r.status, 200, name); assert.equal(sha(r.body), sum, name); assert.equal(r.headers['content-encoding'], undefined, name) }
  const index = await get('/releases/'); assert.match(index.headers['content-type'], /text\/html/); assert.match(index.headers['content-security-policy'], /default-src 'none'/); assert.ok(!index.headers['x-old-pattern'] && !index.headers['set-cookie']); assert.ok(!index.body.includes('Staging'))
  assert.match((await get('/releases/assets/Jura.ttf')).headers['content-type'], /font/)
  const list = JSON.parse(sudo('cat', METADATA + '/1.targets.json')).signed.targets; const [name, target] = Object.entries(list)[0]
  const packed = `/updates/targets/${path.posix.dirname(name)}/${target.hashes.sha256}.${path.posix.basename(name)}`
  const whole = await get(packed); assert.equal(sha(whole.body), target.hashes.sha256); assert.match(whole.headers['cache-control'], /immutable/)
  const part = await get(packed, { headers: { Range: `bytes=${whole.body.length - 1000}-` } }); assert.equal(part.status, 206); assert.equal(Buffer.compare(part.body, whole.body.subarray(-1000)), 0)
  assert.equal((await get('/updates/metadata/timestamp.json')).headers['cache-control'], 'no-store')
  const none = await get('/updates/metadata/2.root.json'); assert.equal(none.status, 404); assert.ok(!/immutable/.test(none.headers['cache-control']), 'a missing file would be remembered')
  for (const p of ['/updates/', '/updates/metadata/', '/releases/.eridion-release-target', '/updates/../.eridion-release-target', '/releases/..%2f..%2fincoming/']) assert.ok([400, 403, 404].includes((await get(p)).status), p)
  for (const method of ['POST', 'PUT', 'DELETE']) assert.ok([403, 405].includes((await get('/updates/metadata/timestamp.json', { method, body: method === 'DELETE' ? undefined : 'x' })).status), method)
  note('downloads, packages, ranges and missing files are served as installations need them', { files: listed.length })

  // ---- Renewal, and what it refuses.
  sudo('systemctl', 'start', 'eridion-renew.service'); sudo('systemctl', 'start', 'eridion-renew.service'); assert.deepEqual(versions(), { timestamp: 3, snapshot: 3, targets: 1 })
  assert.equal(alerts(), 0)

  // ---- A renewal and a publication at the same time.
  const state = () => spawnSync('systemctl', ['show', '--property=ActiveState', '--value', 'eridion-renew.service'], { encoding: 'utf8' }).stdout.trim()
  let start = versions()
  const holder = spawn('sudo', ['flock', LOCK, 'sh', '-c', 'echo held; exec cat'], { stdio: ['pipe', 'pipe', 'inherit'] }); await new Promise(resolve => holder.stdout.once('data', resolve))
  sudo('systemctl', 'start', '--no-block', 'eridion-renew.service'); await new Promise(resolve => setTimeout(resolve, 3000))
  assert.equal(state(), 'activating', 'the renewal did not wait'); assert.deepEqual(versions(), start)
  assert.throws(() => publish('--site', final, '--target', SITE, '--approve-production', made.version), 'published while the lock was held')
  holder.stdin.end(); await until('the waiting renewal', () => state() === 'inactive'); assert.deepEqual(versions(), { ...start, timestamp: start.timestamp + 1, snapshot: start.snapshot + 1 })
  // The site is prepared from a copy that was renewed elsewhere, and the
  // service starts immediately before the publisher's last renaming.
  start = versions(); const again = path.join(work, 'again'); sudo('cp', '-a', SITE, again); renew(again + '/updates')
  const hook = path.join(work, 'renew-before-the-last-step.cjs')
  fs.writeFileSync(hook, `const fs = require('node:fs'); const { execFileSync } = require('node:child_process'); const rename = fs.renameSync
fs.renameSync = (a, b) => { if (b === ${JSON.stringify(METADATA + '/timestamp.json')}) { execFileSync('systemctl', ['start', '--no-block', 'eridion-renew.service']); Atomics.wait(new Int32Array(new SharedArrayBuffer(4)), 0, 0, 3000); console.log('renewal started') } return rename(a, b) }`)
  assert.match(sudo(process.execPath, '--require', hook, path.join(root, 'scripts/release/publish.cjs'), '--site', again, '--target', SITE, '--approve-production', made.version), /renewal started/)
  await until('the renewal during a publication', () => state() === 'inactive')
  assert.deepEqual(versions(), { ...start, timestamp: start.timestamp + 2, snapshot: start.snapshot + 2 }, 'the publication and the renewal did not follow each other')
  sudo('/usr/local/lib/eridion-release/eridion-release', 'verify', '--repository', SITE + '/updates', '--root', E + '/root.json'); assert.equal(alerts(), 0)
  note('a renewal waits for the lock of the target, and one that starts during a publication continues from it', versions())

  sign(run('targets', '--repository', prepared, '--remove', made.version), 'targets'); const next = path.join(prepared, 'metadata/2.targets.json')
  const signed = fs.readFileSync(next); const forged = JSON.parse(signed); forged.signed.targets = { ...list }; forged.signed.targets[name].length++
  put(METADATA + '/2.targets.json', JSON.stringify(forged)); sudo('systemctl', 'start', 'eridion-renew.service'); assert.equal(versions().targets, 1, 'a renewal took a new list')
  assert.notEqual(tried('systemctl', 'start', 'eridion-accept@2.service'), 0, 'accepted a changed list'); assert.equal(versions().targets, 1)
  await until('the alert', () => alerts() === 1)
  put(METADATA + '/2.targets.json', signed); sudo('systemctl', 'start', 'eridion-accept@2.service'); assert.equal(versions().targets, 2)
  assert.notEqual(tried('systemctl', 'start', 'eridion-accept@1.service'), 0, 'went back to an older list'); await until('the alert', () => alerts() === 2)
  note('renewals keep the list; a changed and an older list are refused and reported; a withdrawal works', versions())

  // ---- Mistakes with the passphrases: both services fail, say why, raise
  // the alert and leave every published file as it is.
  const folder = () => sudo('sh', '-c', `cd ${METADATA} && find . -printf '%P %m %u %T@\\n' | sort && find . -type f -exec sha256sum {} + | sort`)
  const wrong = path.join(work, 'wrong.passphrase'); const empty = path.join(work, 'empty.passphrase'); fs.writeFileSync(wrong, 'synthetic wrong passphrase'); fs.writeFileSync(empty, '\n')
  const intact = folder(); const good = ['snapshot', 'timestamp'].map(phrase); const mistakes = {
    exchanged: [() => unlock(good[1], good[0]), /snapshot\.key: wrong passphrase/],
    'the snapshot\'s for both': [() => unlock(good[0], good[0]), /timestamp\.key: wrong passphrase/],
    'the timestamp\'s for both': [() => unlock(good[1], good[1]), /snapshot\.key: wrong passphrase/],
    'a wrong one': [() => unlock(good[0], wrong), /timestamp\.key: wrong passphrase/],
    'an empty file': [() => unlock(empty, good[1]), /passphrase file .* is empty/],
    'a missing file': [() => { unlock(...good); sudo('rm', E + '/timestamp.passphrase') }, /status=243\/CREDENTIALS/]
  }
  for (const [what, [make, reason]] of Object.entries(mistakes)) {
    make()
    for (const unit of ['eridion-renew.service', 'eridion-accept@3.service']) {
      const said = () => sudo('journalctl', '-u', unit, '--no-pager', '-o', 'cat').split('\n').filter(l => reason.test(l)).length
      tried('systemctl', 'reset-failed', 'eridion-*') // systemd allows few starts in a row
      const times = said(); const told = alerts()
      assert.notEqual(tried('systemctl', 'start', unit), 0, `${unit} accepted: ${what}`)
      await until(`${unit} says why: ${what}`, () => said() > times); await until(`the alert: ${what}`, () => alerts() === told + 1)
      assert.equal(folder(), intact, `${unit} changed what is published: ${what}`)
    }
  }
  assert.doesNotMatch(sudo('journalctl', '-u', 'eridion-*', '--no-pager', '-o', 'cat'), /synthetic \w+ passphrase/, 'a passphrase is in the journal')
  unlock(...good); tried('systemctl', 'reset-failed', 'eridion-*'); start = versions(); sudo('systemctl', 'start', 'eridion-renew.service'); assert.equal(versions().timestamp, start.timestamp + 1)
  note('each renewal key has its own passphrase; exchanged, wrong, empty and missing ones are reported and change nothing', { mistakes: Object.keys(mistakes) })

  // ---- Watching, and coming back from a copy.
  sudo('systemctl', 'start', 'eridion-check.service'); const found = alerts()
  const copy = path.join(work, 'backup.tar'); sudo('tar', '-C', SITE, '-cf', copy, 'updates')
  sudo('systemctl', 'start', 'eridion-renew.service'); const seen = versions()
  sudo('sh', '-c', `: > ${METADATA}/2.targets.json`); assert.notEqual(tried('systemctl', 'start', 'eridion-check.service'), 0); await until('the alert', () => alerts() === found + 1)
  assert.notEqual(tried('systemctl', 'start', 'eridion-renew.service'), 0, 'renewed a damaged repository')
  sudo('rm', '-r', METADATA); sudo('tar', '-C', SITE, '-xpf', copy, 'updates/metadata')
  renew(SITE + '/updates', '--beyond', String(seen.timestamp))
  assert.ok(versions().timestamp > seen.timestamp); sudo('systemctl', 'start', 'eridion-renew.service'); sudo('systemctl', 'start', 'eridion-check.service')
  note('damage is reported; a restored copy continues above the numbers installations have seen', versions())
  sudo('systemctl', 'enable', '--now', 'eridion-renew.timer', 'eridion-check.timer')
  report.timers = sudo('systemctl', 'list-timers', '--no-pager', 'eridion-*'); assert.match(report.timers, /eridion-renew\.timer/)
  report.exposure = Object.fromEntries(['eridion-renew', 'eridion-check'].map(u => [u, sudo('systemd-analyze', 'security', '--no-pager', u + '.service').trim().split('\n').pop()]))
  note('the timers run', report.exposure)

  // ---- The existing website, once more.
  for (const p of OLD) assert.deepEqual(stable(await get(p)), before[p], p)
  note('the existing pages, the Frontier return and the atlas answer exactly as before', { paths: OLD })
  report.passed = true
}
main().then(() => 0, e => { console.error(e); report.error = e.stack; report.journal = spawnSync('sudo', ['journalctl', '--no-pager', '-n', '80', '-u', 'eridion-*', '-u', 'nginx'], { encoding: 'utf8' }).stdout; console.error(report.journal); return 1 }).then(code => { fs.writeFileSync(path.join(out, 'report.json'), JSON.stringify(report, null, 2)); process.exit(code) })
