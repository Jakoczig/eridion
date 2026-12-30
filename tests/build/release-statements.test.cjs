// What ERIDION says about itself in public has to be the same everywhere: the
// maintainer's decisions of 26 December on automatic route plotting, the
// pictures of the game, the domain and the privacy notice.
const test = require('node:test')
const assert = require('node:assert/strict')
const fs = require('node:fs')
const os = require('node:os')
const path = require('node:path')
const { site } = require('../../scripts/release/site.cjs')
const { prepare } = require('../../scripts/release/github.cjs')
const { ready } = require('../../scripts/release/build.cjs')
const privacy = require('../../scripts/release/privacy.cjs')
const { releaseFiles, digest } = require('../helpers/release-fixture.cjs')

const root = path.resolve(__dirname, '../..')
const read = f => fs.readFileSync(path.join(root, f), 'utf8')
const plain = text => text.replace(/<[^>]*>/g, ' ').replace(/[*`]/g, '').replaceAll('’', "'").replaceAll('&#39;', "'").replace(/\s+/g, ' ')
const temp = t => { const d = fs.mkdtempSync(path.join(os.tmpdir(), 'eridion-statements-')); t.after(() => fs.rmSync(d, { recursive: true, force: true })); return d }
const NOTICE = 'resources/installer/notice.txt'
const AUTOMATION = "Frontier's rules restrict automation in the game, and turning auto-routing on is your own decision."
const LIMIT = 'does not fly your ship or start hyperspace jumps.'
const PICTURES = 'ERIDION uses imagery from Elite Dangerous, which is copyright Frontier Developments plc.'
const RELATION = /not affiliated with or endorsed by Frontier Developments/
// Nobody may read an approval into these texts.
const CLAIM = /(approved|authori[sz]ed|permitted|licensed|endorsed) by Frontier|with the permission of Frontier|permission of Frontier/i
const claims = text => plain(text).replace(new RegExp(RELATION, 'g'), '').match(CLAIM)

test('first launch, installers, read-me files, README and release notes say the same about auto-routing', () => {
  for (const f of ['src/client/components/go-first-run.js', NOTICE, 'resources/release/README-installed.txt', 'resources/release/README-portable.txt', 'README.md', 'docs/release/notes-1.0.0.md']) {
    const text = plain(read(f)); assert.ok(text.includes(AUTOMATION), f); assert.ok(text.includes(LIMIT), f)
    assert.doesNotMatch(text, /not settled|not approved for public release/i, f); assert.equal(claims(text), null, f)
  }
  for (const line of read('docs/release/notes-1.0.0.md').trim().split('\n')) assert.ok(line.replace(/^- /, '').length <= 240, line)
  assert.ok(read('docs/release/notes-1.0.0.md').trim().split('\n').length <= 12)
  // The feature stays off until the player turns it on.
  assert.match(plain(read('README.md')), /auto-routing\)\. It is off/)
})

test('both installers show the notice: Windows on a page of its own, Linux before anything is written', () => {
  const nsi = read('resources/installer/windows/eridion.nsi')
  const page = nsi.search(/!insertmacro MUI_PAGE_LICENSE "\$\{NOTICE\}"/); assert.ok(page > nsi.indexOf('!insertmacro MUI_PAGE_WELCOME') && page < nsi.indexOf('!insertmacro MUI_PAGE_INSTFILES'))
  assert.match(read('scripts/release/assemble.cjs'), /NOTICE: notice/)
  assert.match(read('scripts/release/assemble.cjs'), /'resources\/installer\/notice\.txt'\), path\.join\(installer, 'notice\.txt'\)/)
  const sh = read('resources/installer/linux/install.sh'); const shown = sh.indexOf('cat "$here/notice.txt"')
  assert.ok(shown > 0 && shown < sh.indexOf('mkdir -p') && shown > sh.indexOf('This system can run ERIDION.'))
})

test('the pictures keep their attribution, and nobody is said to have approved anything', t => {
  for (const f of [NOTICE, 'README.md', 'src/client/components/go-credits.js', 'scripts/release/privacy.cjs']) assert.ok(plain(read(f)).includes(PICTURES), f)
  for (const f of [NOTICE, 'README.md', 'scripts/release/privacy.cjs', 'scripts/release/pages.cjs', 'resources/release/README-installed.txt', 'resources/release/README-portable.txt']) { assert.match(plain(read(f)), RELATION, f); assert.equal(claims(read(f)), null, f) }
  assert.match(plain(read(NOTICE)), /not covered by the GNU General Public License/)
})

test('the release at GitHub offers exactly the files of the prepared site, and says the same', t => {
  const files = releaseFiles(temp(t), { version: '1.0.0' }); const out = temp(t); const made = temp(t)
  site({ files, notes: path.join(files, 'notes.md'), date: '2027-01-31', out })
  const r = prepare({ site: out, version: '1.0.0', out: made, readme: path.join(root, 'README.md') })
  const at = path.join(out, 'releases/1.0.0'); assert.deepEqual(r.assets, fs.readdirSync(at).filter(n => n !== 'index.html').sort()); assert.equal(r.assets.length, 11)
  const body = fs.readFileSync(path.join(made, 'release.md'), 'utf8'); const readme = fs.readFileSync(path.join(made, 'README.md'), 'utf8')
  const release = JSON.parse(fs.readFileSync(path.join(at, 'release.json'), 'utf8'))
  for (const f of release.files) { assert.ok(body.includes(f.sha256) && body.includes(`https://github.com/Jakoczig/eridion/releases/download/v1.0.0/${f.name})`), f.name) }
  for (const f of release.files.filter(f => f.group !== 'Source')) assert.ok(readme.includes(`https://github.com/Jakoczig/eridion/releases/download/v1.0.0/${f.name})`), f.name)
  for (const text of [body, readme]) { assert.ok(plain(text).includes(AUTOMATION) && plain(text).includes(LIMIT) && plain(text).includes(PICTURES)); assert.match(plain(text), /not signed by a publisher/); assert.match(text, /https:\/\/eridion\.org\/releases\/1\.0\.0\//); assert.doesNotMatch(text, /\/actions\/|releases\/latest|No version has been published/); assert.equal(claims(text), null) }
  assert.ok(body.includes(release.revision) && /THIRD-PARTY-NOTICES\.txt/.test(body))
  // Only the marked part of the README changes.
  const outside = text => text.replace(/<!-- downloads -->[\s\S]*<!-- \/downloads -->/, ''); assert.equal(outside(readme), outside(read('README.md')))
  fs.appendFileSync(path.join(at, 'eridion-1.0.0-source.tar.gz'), 'x'); assert.throws(() => prepare({ site: out, version: '1.0.0', out: temp(t) }), /SHA256SUMS/)
  const staged = temp(t); site({ files, notes: path.join(files, 'notes.md'), date: '2027-01-31', out: staged, staging: true }); assert.throws(() => prepare({ site: staged, version: '1.0.0', out: temp(t) }), /staging/)
})

// Independent review, 26 December: an entry missing from release.json was only
// missing from the generated texts. Each case is a prepared site in which one
// record was changed; "sealed" cases have a matching SHA256SUMS again.
test('the texts are made only from the exact files, records and manifest of one release', async t => {
  const V = '1.0.0'; const setup = `eridion-${V}-windows-amd64-setup.exe`
  const files = releaseFiles(temp(t), { version: V }); const good = temp(t); site({ files, notes: path.join(files, 'notes.md'), date: '2027-01-31', out: good })
  const attempt = (t, change) => { const dir = temp(t); fs.cpSync(good, dir, { recursive: true }); const at = path.join(dir, 'releases', V); change(at); const out = path.join(temp(t), 'made'); return { out, run: () => prepare({ site: dir, version: V, out, readme: path.join(root, 'README.md') }) } }
  const json = (at, name, edit) => { const f = path.join(at, name); const v = JSON.parse(fs.readFileSync(f, 'utf8')); edit(v); fs.writeFileSync(f, JSON.stringify(v, null, 2) + '\n') }
  const manifest = edit => at => json(at, 'release.json', edit)
  const seal = at => fs.writeFileSync(path.join(at, 'SHA256SUMS'), fs.readdirSync(at).filter(n => !['index.html', 'release.json', 'SHA256SUMS'].includes(n)).sort().map(n => `${digest(fs.readFileSync(path.join(at, n)))}  ${n}\n`).join(''))
  const record = (os, edit) => at => { json(at, `provenance-${os}.json`, edit); seal(at) }
  const text = (name, edit) => at => fs.writeFileSync(path.join(at, name), edit(fs.readFileSync(path.join(at, name), 'utf8')))
  const entry = (r, n = setup) => r.files.find(f => f.name === n)
  const rebuilt = at => { fs.writeFileSync(path.join(at, setup), 'another build'); seal(at); json(at, 'release.json', r => Object.assign(entry(r), { bytes: 13, sha256: digest('another build') })) }

  assert.doesNotThrow(attempt(t, () => {}).run)
  for (const [name, why, change] of [
    ['no Windows installer in the manifest', /release\.json/, manifest(r => { r.files = r.files.filter(f => f.name !== setup) })],
    ['no files in the manifest', /release\.json/, manifest(r => { r.files = [] })],
    ['a file twice in the manifest', /release\.json/, manifest(r => { r.files.push({ ...entry(r) }) })],
    ['one file in the place of another', /release\.json/, manifest(r => { r.files[r.files.indexOf(entry(r))] = { ...r.files.at(-1) } })],
    ['an update package in the manifest', /release\.json/, manifest(r => { r.files.push({ ...entry(r), name: `eridion-${V}-windows-amd64.update.zip` }) })],
    ['a group that no list shows', /release\.json/, manifest(r => { entry(r).group = 'Other' })],
    ['a wrong kind', /release\.json/, manifest(r => { entry(r).kind = 'Portable' })],
    ['a wrong size', /release\.json.*size|size.*release\.json/, manifest(r => { entry(r).bytes++ })],
    ['a wrong checksum', /release\.json/, manifest(r => { entry(r).sha256 = '0'.repeat(64) })],
    ['another revision', /revision/, manifest(r => { r.revision = 'c'.repeat(40) })],
    ['no revision', /revision/, manifest(r => { delete r.revision })],
    ['another version', /version/, manifest(r => { r.version = '0.9.0' })],
    ['signed, but the record says unsigned', /sign/, manifest(r => { r.authenticode = true })],
    ['unsigned, but the record says signed', /sign/, record('windows', p => { p.authenticode = 'signed by the maintainer\'s command' })],
    ['no word on the signature', /sign/, manifest(r => { delete r.authenticode })],
    ['an unknown word on the signature', /sign/, record('windows', p => { p.authenticode = 'signed?' })],
    ['one record of a build', /release\.json/, manifest(r => { r.records.pop() })],
    ['a record twice', /release\.json/, manifest(r => { r.records[1] = r.records[0] })],
    ['a key twice', /release\.json/, text('release.json', s => s.replace('  "files": [', '  "files": [],\n  "files": ['))],
    ['an unknown key', /release\.json/, manifest(r => { r.extra = 1 })],
    ['no notes', /release\.json/, manifest(r => { r.notes = [] })],
    ['no date', /release\.json/, manifest(r => { r.date = 'soon' })],
    ['a line missing from the list', /SHA256SUMS/, text('SHA256SUMS', s => s.split('\n').filter(l => !l.endsWith(setup)).join('\n'))],
    ['a line twice in the list', /SHA256SUMS/, text('SHA256SUMS', s => s + s.split('\n')[0] + '\n')],
    ['a file that is missing', /missing/, at => fs.rmSync(path.join(at, setup))],
    ['a file missing everywhere', /missing/, at => { fs.rmSync(path.join(at, setup)); seal(at); json(at, 'release.json', r => { r.files = r.files.filter(f => f.name !== setup) }) }],
    ['a file too many', /notes\.txt/, at => { fs.writeFileSync(path.join(at, 'notes.txt'), 'x'); seal(at) }],
    ['a folder', /more/, at => fs.mkdirSync(path.join(at, 'more'))],
    ['a file that was not built by the recorded build', /not the file that was built/, rebuilt],
    ['a build of another revision', /revision/, record('linux', p => { p.source.revision = p.identity.revision = 'd'.repeat(40); p.identity.shortRevision = 'd'.repeat(12); p.identity.version = `${V}+${'d'.repeat(12)}`; p.identity.artifact = `eridion-${V}-${'d'.repeat(12)}-linux-amd64` })],
    ['a test build', /test builds/, record('windows', p => { p.updateTrust = 'synthetic' })],
    ['a page without the installer', /index\.html/, text('index.html', s => s.replaceAll(setup, 'other.exe'))],
    // Independent review, 30 December: the page only had to contain every
    // name and every checksum somewhere, so these were accepted.
    ['another program offered as well', /index\.html/, text('index.html', s => s.replace('</main>', '<a href="https://example.invalid/unapproved.exe">Download</a></main>'))],
    ['the checksums of two files exchanged', /index\.html/, text('index.html', s => { const [a, b] = [...s.matchAll(/SHA-256 ([0-9a-f]{64})/g)].map(m => m[1]); return s.replace(a, '?').replace(b, a).replace('?', b) })],
    ['two links exchanged', /index\.html/, text('index.html', s => { const [a, b] = [...s.matchAll(/href="(eridion-[^"]+)"/g)].map(m => m[0]); return s.replace(a, '?').replace(b, a).replace('?', b) })],
    ['a link to another place with the right text', /index\.html/, text('index.html', s => s.replace(`href="${setup}"`, `href="https://example.invalid/${setup}" title='href="${setup}"'`))],
    ['a hidden right checksum beside a wrong one', /index\.html/, text('index.html', s => s.replace(/<small>SHA-256 ([0-9a-f]{64})/, `<small hidden>$1</small><small>SHA-256 ${'0'.repeat(64)}`))],
    ['another statement about the signature', /index\.html/, text('index.html', s => s.replace('are not signed by a publisher', 'are signed by a publisher'))],
    ['a space more', /index\.html/, text('index.html', s => s + ' ')],
    ['a note that is not in the manifest', /index\.html/, manifest(r => { r.notes.push('Another note') })],
    ['another program in the list of releases', /releases\/index\.html/, at => text('../index.html', s => s.replace('</ul>', '<li><a href="https://example.invalid/unapproved.exe">Download</a></li></ul>'))(at)],
    ['no list of releases', /releases\/index\.html/, at => fs.rmSync(path.join(at, '../index.html'))]
  ]) {
    await t.test(name, t => { const a = attempt(t, change); assert.throws(a.run, why); assert.equal(fs.existsSync(a.out), false, 'texts were written') })
  }
})

test('the only e-mail address in public texts is the approved one for privacy', () => {
  assert.equal(privacy.PRIVACY_CONTACT, 'privacy@eridion.org')
  const page = privacy.page(privacy.read()); assert.ok(page.includes('<a href="mailto:privacy@eridion.org">privacy@eridion.org</a>'))
  const texts = ['README.md', NOTICE, 'src/client/data/privacy-notice.json', 'src/client/components/go-privacy.js', 'src/client/components/go-credits.js', 'scripts/release/site.cjs', 'scripts/release/pages.cjs', 'scripts/release/github.cjs', ...fs.readdirSync(path.join(root, 'resources/release')).filter(f => f.endsWith('.txt')).map(f => 'resources/release/' + f), ...fs.readdirSync(path.join(root, 'docs/release')).filter(f => f.endsWith('.md')).map(f => 'docs/release/' + f)].map(f => [f, read(f)])
  for (const [name, text] of [...texts, ['the page', page]]) {
    // community@frontier.co.uk is Frontier's own, in the record of a decision.
    for (const [address] of text.matchAll(/[\w.+-]+@[\w-]+(\.[\w-]+)*\.[a-z]{2,}/gi)) assert.ok(address === privacy.PRIVACY_CONTACT || (address === 'community@frontier.co.uk' && name.endsWith('decisions-o3-o7.md')) || /\.(service|timer)$/.test(address), `${name}: an address that is not approved`)
    for (const [, to] of text.matchAll(/mailto:([^"'\s)]*)/g)) if (!to.startsWith('$')) assert.ok(to === privacy.PRIVACY_CONTACT || name.startsWith('docs/'), name)
  }
})

test('the README offers nothing before there is a release', () => {
  const text = read('README.md'); assert.match(text, /<!-- downloads -->[\s\S]*No version has been published yet[\s\S]*<!-- \/downloads -->/)
  assert.doesNotMatch(text, /releases\/download\/|\/actions\/runs/)
})

test('the privacy notice names what is confirmed, and only an approved one without open points allows a stable build', () => {
  const notice = privacy.read(); const text = JSON.stringify(notice)
  assert.match(text, /Gergő Jakóczi/); assert.match(text, /https:\/\/github\.com\/Jakoczig\b/); assert.ok(text.includes(privacy.PRIVACY_CONTACT))
  assert.match(text, /naih\.hu\/about-the-authority\/how-to-make-a-complaint/); assert.match(text, /Article 6\(1\)\(f\) of the GDPR/); assert.match(text, /do not promise that an entry is deleted on a certain day/); assert.match(text, /The proxy logs errors/)
  // What is shown has no gap; an open point is listed beside it and blocks a stable build.
  assert.doesNotMatch(JSON.stringify(notice.sections), /\[\[/)
  assert.match(text, /issues there are public/i)
  assert.doesNotMatch(text, /no logs|logs? nothing|all logs/i)
  if (notice.status !== 'approved') { assert.ok(privacy.questions(notice).length > 0); assert.ok(ready().some(m => /privacy notice/.test(m))) } else assert.deepEqual(privacy.questions(notice), [])
})

// 30 December: the approval is for one text. Whoever changes a word of it
// needs a new one, and a new checksum in the record.
test('the maintainer approved exactly this privacy notice, and the record claims no more than that', () => {
  const notice = privacy.read(); const record = plain(read('docs/release/privacy.md'))
  assert.equal(notice.status, 'approved'); assert.equal(notice.updated, '2026-12-30'); assert.deepEqual(notice.open, [])
  assert.ok(!ready().some(m => /privacy notice/.test(m)), 'a stable build is still blocked')
  const { title, summary, sections } = notice; const text = digest(JSON.stringify({ title, summary, sections }))
  assert.ok(record.includes(text), 'the approved text has the SHA-256 ' + text)
  assert.match(record, /approved on 30 December 2026/i); assert.match(record, /no legal exemption is claimed/i)
})
