// What scripts/release/site.cjs accepts as the files of one release. Before
// 26 December it compared a file only if a record happened to name it: a
// foreign installer was offered under the version of the records.
const test = require('node:test')
const assert = require('node:assert/strict')
const fs = require('node:fs')
const os = require('node:os')
const path = require('node:path')
const { site } = require('../../scripts/release/site.cjs')
const { releaseFiles, seal, digest, identity } = require('../helpers/release-fixture.cjs')

const temp = t => { const d = fs.mkdtempSync(path.join(os.tmpdir(), 'eridion-inputs-')); t.after(() => fs.rmSync(d, { recursive: true, force: true })); return d }
const V = '1.0.0-rc.3'
const SETUP = `eridion-${V}-windows-amd64-setup.exe`
const make = (files, out) => site({ files, notes: path.join(files, 'notes.md'), date: '2027-01-31', out })
const record = (dir, system, change) => { const f = path.join(dir, `provenance-${system}.json`); const v = JSON.parse(fs.readFileSync(f, 'utf8')); fs.writeFileSync(f, JSON.stringify(change(v) || v)) }
const write = (dir, name, text) => fs.writeFileSync(path.join(dir, name), text)
const remove = (dir, name) => fs.rmSync(path.join(dir, name))

// Every case is refused, and leaves the output folder as it was.
function refused (t, why, change, { sealed = true, options } = {}) {
  const dir = releaseFiles(temp(t), options); change(dir); if (sealed) seal(dir)
  const out = temp(t); assert.throws(() => make(dir, out), why); assert.deepEqual(fs.readdirSync(out), [], 'something was written')
}

test('the complete files of one release are accepted, and only downloads are offered', t => {
  for (const version of [V, '1.0.0']) {
    const dir = releaseFiles(temp(t), { version }); const out = temp(t); const made = make(dir, out)
    assert.equal(made.files.length, 7)
    const folder = path.join(out, 'releases', version); const published = fs.readdirSync(folder)
    assert.ok(!published.some(n => n.includes('.update.zip')), 'an update package among the downloads')
    const sums = fs.readFileSync(path.join(folder, 'SHA256SUMS'), 'utf8').trim().split('\n').map(l => l.split('  '))
    assert.deepEqual(sums.map(s => s[1]).sort(), published.filter(n => !['SHA256SUMS', 'index.html', 'release.json'].includes(n)).sort())
    for (const [sum, name] of sums) assert.equal(digest(fs.readFileSync(path.join(folder, name))), sum, name)
    assert.deepEqual(fs.readdirSync(path.join(out, 'releases')).sort(), [version, 'assets', 'index.html'].sort(), 'nothing temporary is left')
  }
})

test('an installer of another version is refused, alone and beside the right one', t => {
  const old = 'eridion-0.9.9-windows-amd64-setup.exe'
  refused(t, /0\.9\.9/, d => { remove(d, SETUP); write(d, old, 'dummy') })
  refused(t, /0\.9\.9/, d => write(d, old, 'dummy'))
  refused(t, /setup\.exe/, d => remove(d, SETUP))
})

test('missing, extra and wrongly named files are refused', t => {
  for (const n of ['provenance-linux.json', `eridion-${V}-linux-amd64.update.zip`, `eridion-${V}-linux-amd64-portable.tar.gz`, `eridion-${V}-dependencies-source.tar.gz`]) refused(t, /missing|needed/, d => remove(d, n))
  for (const n of ['SHA256SUMS', 'SHA256SUMS-linux']) refused(t, /missing/, d => remove(d, n), { sealed: false })
  for (const n of ['readme.txt', '.hidden', `eridion-${V}-windows-arm64-setup.exe`, `eridion-${V}-windows-amd64-setup.exe.bak`, 'provenance-macos.json']) refused(t, /not a file of/, d => write(d, n, 'x'))
  refused(t, /not a regular file/, d => { remove(d, SETUP); fs.mkdirSync(path.join(d, SETUP)) }, { sealed: false })
})

test('every distributed program has exactly one matching record', t => {
  const wrong = subject => { subject.sha256 = 'f'.repeat(64) }
  refused(t, /not the file that was built/, d => write(d, SETUP, 'changed'))
  refused(t, /not the file that was built/, d => record(d, 'windows', v => wrong(v.subjects[2])))
  refused(t, /not the file that was built/, d => record(d, 'windows', v => wrong(v.subjects[0])))
  refused(t, /not the file that was built/, d => record(d, 'windows', v => { v.subjects[2].bytes++ }))
  refused(t, /subjects/, d => record(d, 'windows', v => { v.subjects.push({ ...v.subjects[2] }) }))
  refused(t, /subjects/, d => record(d, 'windows', v => { v.subjects[1] = { ...v.subjects[2] } }))
  refused(t, /subjects/, d => record(d, 'windows', v => { v.subjects.pop() }))
  refused(t, /subjects/, d => record(d, 'windows', v => { v.subjects[2].name = '../' + SETUP }))
  refused(t, /subjects/, d => { const linux = JSON.parse(fs.readFileSync(path.join(d, 'provenance-linux.json'))); record(d, 'windows', v => { v.subjects.push(linux.subjects[0]) }) })
})

test('swapped, repeated and mixed platform records are refused', t => {
  const file = (d, s) => path.join(d, `provenance-${s}.json`)
  refused(t, /windows/, d => { fs.renameSync(file(d, 'windows'), file(d, 'x')); fs.renameSync(file(d, 'linux'), file(d, 'windows')); fs.renameSync(file(d, 'x'), file(d, 'linux')) })
  refused(t, /linux/, d => fs.copyFileSync(file(d, 'windows'), file(d, 'linux')))
  refused(t, /different releases/, d => record(d, 'linux', v => { v.identity = identity('linux', V, 'f'.repeat(40)); v.source.revision = 'f'.repeat(40) }))
  refused(t, /version/, d => record(d, 'linux', v => { v.version = '1.0.0-rc.2' }))
  refused(t, /revision/, d => record(d, 'linux', v => { v.source.revision = 'f'.repeat(40) }))
  refused(t, /identity/, d => record(d, 'linux', v => { v.identity.target.arch = 'arm64' }))
  refused(t, /schema/, d => record(d, 'linux', v => { v.schema = 'other/1' }))
})

test('programs that trust the test repository are refused, on either platform', t => {
  refused(t, /test builds/, () => {}, { options: { trust: 'test repository only' } })
  for (const s of ['windows', 'linux']) {
    refused(t, /test builds/, d => record(d, s, v => { v.updateTrust = 'test repository only' }))
    refused(t, /test builds/, d => record(d, s, v => { delete v.updateTrust }))
  }
})

test('source archives, which no platform record names, are checked against the list of the assembly', t => {
  const source = `eridion-${V}-source.tar.gz`
  refused(t, /SHA256SUMS/, d => write(d, source, 'another source'), { sealed: false })
  refused(t, /SHA256SUMS/, d => record(d, 'linux', v => ({ ...v, note: 'of another assembly' })), { sealed: false })
  const list = change => d => { const f = path.join(d, 'SHA256SUMS'); fs.writeFileSync(f, change(fs.readFileSync(f, 'utf8'))) }
  refused(t, /SHA256SUMS/, list(s => s.split('\n').filter(l => !l.endsWith(source)).join('\n')), { sealed: false })
  refused(t, /SHA256SUMS/, list(s => s + s.split('\n')[0] + '\n'), { sealed: false })
  refused(t, /SHA256SUMS/, list(s => s + 'f'.repeat(64) + '  other.txt\n'), { sealed: false })
  refused(t, /SHA256SUMS/, list(() => 'x'), { sealed: false })
  refused(t, /SHA256SUMS-linux/, d => { write(d, 'SHA256SUMS-linux', 'x'); const f = path.join(d, 'SHA256SUMS'); fs.writeFileSync(f, fs.readFileSync(f, 'utf8').replace(/^\S+( {2}SHA256SUMS-linux)$/m, digest('x') + '$1')) }, { sealed: false })
})
