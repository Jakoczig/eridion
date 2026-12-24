const test = require('node:test')
const assert = require('node:assert/strict')
const crypto = require('node:crypto')
const fs = require('node:fs')
const os = require('node:os')
const path = require('node:path')
const YAML = require('yaml')
const { numericOf, checkProgram, TEST_TRUST } = require('../../scripts/release/assemble.cjs')
const { bundled, npmPackages } = require('../../scripts/release/third-party-notices.cjs')
const { ready } = require('../../scripts/release/build.cjs')
const { site } = require('../../scripts/release/site.cjs')
const { publish, MARK } = require('../../scripts/release/publish.cjs')
const { validateIdentity } = require('../../scripts/build/go-build-identity.cjs')

const root = path.resolve(__dirname, '../..')
const REVISION = '0123456789abcdef0123456789abcdef01234567'
const temp = t => { const d = fs.mkdtempSync(path.join(os.tmpdir(), 'eridion-release-test-')); t.after(() => fs.rmSync(d, { recursive: true, force: true })); return d }
const read = f => fs.readFileSync(path.join(root, f), 'utf8')

function identity (os, milestone = 'rc.3') {
  return { schema: 'eridion-build-identity/1', product: 'ERIDION', version: `1.0.0-${milestone}+${REVISION.slice(0, 12)}`, baseVersion: '1.0.0', milestone, revision: REVISION, shortRevision: REVISION.slice(0, 12), sourceDate: '2026-12-22T00:00:00Z', target: { os, arch: 'amd64' }, executable: os === 'windows' ? 'eridion.exe' : 'eridion', artifact: `eridion-1.0.0-${milestone}-${REVISION.slice(0, 12)}-${os}-amd64`, ci: null }
}

// Changed on 23 December: the maintainer chose 1.0.0 as the first version.
// It has an identity now, but is built only when nothing is missing.
test('candidates and releases have an identity; a stable version waits for keys and the privacy notice', t => {
  validateIdentity(identity('linux'))
  const stable = identity('linux', 'release'); stable.version = `1.0.0+${REVISION.slice(0, 12)}`; stable.artifact = `eridion-1.0.0-${REVISION.slice(0, 12)}-linux-amd64`
  validateIdentity(stable); assert.equal(numericOf(stable), '1.0.0.0')
  for (const m of ['rc.0', 'rc', 'final', 'rc.10000', '']) assert.throws(() => validateIdentity(identity('linux', m)), /milestone/, m)
  const tree = temp(t); const put = (f, text) => { fs.mkdirSync(path.dirname(path.join(tree, f)), { recursive: true }); fs.writeFileSync(path.join(tree, f), text) }
  put('src/client/data/privacy-notice.json', JSON.stringify({ status: 'draft' })); assert.equal(ready(tree).length, 2)
  put('go/internal/update/trust/root.json', '{}'); assert.equal(ready(tree).length, 1)
  put('src/client/data/privacy-notice.json', JSON.stringify({ status: 'approved', sections: ['[[operator]]'] })); assert.equal(ready(tree).length, 1, 'an open question')
  put('src/client/data/privacy-notice.json', JSON.stringify({ status: 'approved' })); assert.deepEqual(ready(tree), [])
  assert.equal(numericOf(identity('windows')), '1.0.0.3')
})

test('a program with test trust, a debugging port or another identity is refused', { skip: process.platform === 'win32' }, t => {
  const dir = temp(t); const id = identity('linux')
  const program = (report, extra = '') => { const f = path.join(dir, 'program'); fs.writeFileSync(f, `#!/bin/sh\n# ${extra}\ncat <<'JSON'\n${JSON.stringify(report)}\nJSON\n`, { mode: 0o755 }); return f }
  const report = { ...id, vcs: { revision: REVISION, modified: false } }
  checkProgram(program(report), id, false)
  checkProgram(program(report, TEST_TRUST), id, true)
  assert.throws(() => checkProgram(program(report, TEST_TRUST), id, false), /trusts test keys/)
  assert.throws(() => checkProgram(program(report), id, true), /not a test build/)
  assert.throws(() => checkProgram(program(report, 'ERIDION_NATIVE_PROBE_PORT'), id, false), /debugging port/)
  assert.throws(() => checkProgram(program({ ...report, revision: 'f'.repeat(40) }), id, false), /another revision/)
  assert.throws(() => checkProgram(program({ ...report, vcs: { revision: REVISION, modified: true } }), id, false), /clean revision/)
})

test('every interface library and data source has its licence', () => {
  for (const c of [...npmPackages(), ...bundled()]) assert.ok(c.texts.length && c.texts.every(t => t.length > 20), c.title)
  for (const n of ['react', 'react-dom', 'next', 'react-hot-toast', 'scheduler', 'goober']) assert.ok(npmPackages().some(p => p.name === n), n)
})

function files (t, { version = '1.0.0-rc.3', trust = 'as embedded in this revision', revision = REVISION } = {}) {
  const dir = temp(t); const put = (n, text) => { fs.writeFileSync(path.join(dir, n), text); return { name: n, bytes: text.length, sha256: crypto.createHash('sha256').update(text).digest('hex') } }
  for (const [os, names] of [['windows', ['windows-amd64-setup.exe', 'windows-amd64-portable.zip']], ['linux', ['linux-amd64-installer.tar.gz', 'linux-amd64-portable.tar.gz']]]) {
    const subjects = names.map(n => put(`eridion-${version}-${n}`, n + version)); subjects.push(put(`eridion-${version}-${os}-amd64.update.zip`, 'package'))
    put(`provenance-${os}.json`, JSON.stringify({ version, identity: { ...identity(os), revision }, subjects, updateTrust: trust, authenticode: 'unsigned' }))
  }
  for (const n of ['source', 'upstream-interface-source', 'dependencies-source']) put(`eridion-${version}-${n}.tar.gz`, n)
  put('SHA256SUMS-linux', 'x'); put('notes.md', '- First <b>note</b>\n- Second')
  return dir
}

test('the site offers every file with its checksum, source and terms, and nothing for tests', t => {
  const out = temp(t); const from = files(t)
  const r = site({ files: from, notes: path.join(from, 'notes.md'), date: '2027-01-31', out, staging: true })
  assert.equal(r.files.length, 7)
  const page = fs.readFileSync(path.join(out, 'releases/1.0.0-rc.3/index.html'), 'utf8')
  for (const f of r.files) assert.ok(page.includes(f.name) && page.includes(f.sha256), f.name)
  assert.ok(page.includes('First &lt;b&gt;note&lt;/b&gt;') && page.includes('Staging copy') && page.includes('not signed by a publisher') && page.includes('/privacy.html') && page.includes('GNU General Public License') && page.includes('not affiliated'))
  assert.ok(page.indexOf('>Installer<') < page.indexOf('>Portable<'), 'the installer is offered first')
  assert.ok(!page.includes('.update.zip'), 'update packages belong to the signed repository')
  assert.doesNotMatch(page, /<script|https?:\/\/(?!eridion)/)
  assert.throws(() => site({ files: from, notes: path.join(from, 'notes.md'), date: '2027-01-31', out }), /already published/)
  const refused = (options, why) => { const f = files(t, options); assert.throws(() => site({ files: f, notes: path.join(f, 'notes.md'), date: '2027-01-31', out: temp(t) }), why) }
  refused({ trust: 'test repository only' }, /test builds/)
  const missing = files(t); fs.rmSync(path.join(missing, 'eridion-1.0.0-rc.3-source.tar.gz'))
  assert.throws(() => site({ files: missing, notes: path.join(missing, 'notes.md'), date: '2027-01-31', out: temp(t) }), /Source ERIDION file is missing/)
  const changed = files(t); fs.appendFileSync(path.join(changed, 'eridion-1.0.0-rc.3-windows-amd64-setup.exe'), 'x')
  assert.throws(() => site({ files: changed, notes: path.join(changed, 'notes.md'), date: '2027-01-31', out: temp(t) }), /not the file that was built/)
  const mixed = files(t); const p = path.join(mixed, 'provenance-linux.json'); const v = JSON.parse(fs.readFileSync(p)); v.identity.revision = 'f'.repeat(40); fs.writeFileSync(p, JSON.stringify(v))
  assert.throws(() => site({ files: mixed, notes: path.join(mixed, 'notes.md'), date: '2027-01-31', out: temp(t) }), /different releases/)
})

test('publication needs a marked target, never changes a published file and ends with the timestamp', t => {
  const from = files(t); const prepared = temp(t); const target = temp(t)
  const options = { files: from, notes: path.join(from, 'notes.md'), date: '2027-01-31', out: prepared }
  const repository = temp(t); fs.mkdirSync(path.join(repository, 'metadata')); const stamp = v => fs.writeFileSync(path.join(repository, 'metadata/timestamp.json'), JSON.stringify({ signed: { version: v } })); stamp(2); fs.writeFileSync(path.join(repository, 'metadata/1.root.json'), 'root')
  site({ ...options, repository })
  assert.throws(() => publish({ site: prepared, target }), /not marked/)
  fs.writeFileSync(path.join(target, MARK), 'production\n')
  assert.throws(() => publish({ site: prepared, target }), /approve-production/)
  assert.throws(() => publish({ site: prepared, target, approve: '9.9.9' }), /approve-production/)
  assert.deepEqual(fs.readdirSync(target), [MARK], 'nothing was written')
  const order = []; const rename = fs.renameSync; t.mock.method(fs, 'renameSync', (a, b) => { order.push(path.relative(target, b)); return rename(a, b) })
  assert.deepEqual(publish({ site: prepared, target, approve: '1.0.0-rc.3' }).added, ['1.0.0-rc.3'])
  assert.equal(order.at(-1), path.join('updates', 'metadata', 'timestamp.json'))
  assert.ok(order.findIndex(f => f.endsWith('.html')) > order.findLastIndex(f => f.endsWith('.tar.gz')), 'pages after the files they offer')
  fs.writeFileSync(path.join(target, MARK), 'staging')
  publish({ site: prepared, target }) // again: no change
  fs.writeFileSync(path.join(prepared, 'updates/metadata/timestamp.json'), JSON.stringify({ signed: { version: 1 } }))
  assert.throws(() => publish({ site: prepared, target }), /newer update metadata/)
  fs.writeFileSync(path.join(prepared, 'releases/1.0.0-rc.3/eridion-1.0.0-rc.3-windows-amd64-setup.exe'), 'other')
  assert.throws(() => publish({ site: prepared, target }), /already published with other content/)
  const staged = temp(t); const production = temp(t); fs.writeFileSync(path.join(production, MARK), 'production')
  const f = files(t); site({ files: f, notes: path.join(f, 'notes.md'), date: '2027-01-31', out: staged, staging: true })
  assert.throws(() => publish({ site: staged, target: production, approve: '1.0.0-rc.3' }), /staging copy/)
})

test('no workflow can sign, publish or be started by a merge; releases need a full commit', () => {
  const names = fs.readdirSync(path.join(root, '.github/workflows'))
  assert.ok(!names.includes('release.yml'), 'the inherited workflow that published a release')
  for (const name of names) {
    const text = read('.github/workflows/' + name)
    // 23 December: read-only rights, and every action at a fixed revision.
    const flow = YAML.parse(text); assert.deepEqual(flow.permissions, { contents: 'read' }, name + ' names its rights')
    for (const [, action] of text.matchAll(/^\s*(?:- )?uses: (\S+)/gm)) assert.ok(action.startsWith('./') || /@[0-9a-f]{40}$/.test(action), `${name}: ${action}`)
    for (const line of text.split('\n').filter(l => /npm ci/.test(l))) assert.match(line, /--ignore-scripts/, name)
    assert.doesNotMatch(text, /contents: write|id-token: write|packages: write|action-gh-release|gh release|secrets\.|ERIDION_SIGN_COMMAND|--approve-production|npm publish/, name)
  }
  const flow = YAML.parse(read('.github/workflows/release-candidate.yml'))
  assert.deepEqual(Object.keys(flow.on).sort(), ['pull_request', 'workflow_dispatch'])
  assert.deepEqual(flow.permissions, { contents: 'read' })
  assert.equal(flow.on.workflow_dispatch.inputs.commit.required, true)
  assert.match(flow.jobs.request.steps[0].run, /\[0-9a-f\]\{40\}/)
  const build = YAML.parse(read('.github/workflows/release-build.yml'))
  assert.deepEqual([Object.keys(build.on), build.permissions], [['workflow_call'], { contents: 'read' }])
  assert.equal(build.jobs.platform.steps[0].with['persist-credentials'], false)
})

test('nothing of the inherited product is left in the installers', () => {
  const walk = d => fs.readdirSync(d, { withFileTypes: true }).flatMap(e => e.isDirectory() ? walk(path.join(d, e.name)) : [path.join(d, e.name)])
  for (const f of [...walk(path.join(root, 'resources/installer')), ...walk(path.join(root, 'resources/release'))]) if (/\.(nsi|sh|txt|svg|apparmor)$/.test(f)) assert.doesNotMatch(fs.readFileSync(f, 'utf8'), /daedalus/i, f)
  const nsi = read('resources/installer/windows/eridion.nsi')
  assert.match(nsi, /RequestExecutionLevel user/); assert.doesNotMatch(nsi, /HKLM"|WriteRegStr HKLM|PROGRAMFILES/)
  // Player data is deleted only by the unselected section, after a question.
  const deletions = nsi.split('\n').filter(l => /RMDir \/r .*eridion-go/.test(l)); assert.equal(deletions.length, 1)
  const section = nsi.slice(nsi.indexOf('Section /o "un.Delete my settings and data"')); assert.ok(section.includes(deletions[0]) && section.includes('MB_DEFBUTTON2') && section.includes('/SD IDNO'))
})
