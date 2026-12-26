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
const { releaseFiles } = require('../helpers/release-fixture.cjs')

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
  for (const f of [NOTICE, 'README.md', 'scripts/release/privacy.cjs', 'scripts/release/site.cjs', 'resources/release/README-installed.txt', 'resources/release/README-portable.txt']) { assert.match(plain(read(f)), RELATION, f); assert.equal(claims(read(f)), null, f) }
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

test('the README offers nothing before there is a release', () => {
  const text = read('README.md'); assert.match(text, /<!-- downloads -->[\s\S]*No version has been published yet[\s\S]*<!-- \/downloads -->/)
  assert.doesNotMatch(text, /releases\/download\/|\/actions\/runs/)
})

test('the privacy notice names what is confirmed, keeps the rest open and blocks a stable build', () => {
  const notice = privacy.read(); const text = JSON.stringify(notice)
  assert.match(text, /Gergő Jakóczi/); assert.match(text, /https:\/\/github\.com\/Jakoczig\b/); assert.doesNotMatch(text, /[\w.+-]+@[\w-]+\.\w+/, 'an e-mail address')
  assert.match(text, /issues there are public/i)
  assert.doesNotMatch(text, /no logs|logs? nothing|all logs/i)
  if (notice.status !== 'approved') { assert.ok(privacy.questions(notice).length > 0); assert.ok(ready().some(m => /privacy notice/.test(m))) } else assert.deepEqual(privacy.questions(notice), [])
})
