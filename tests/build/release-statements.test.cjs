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
const { UNPUBLISHED_README, releaseFiles, digest } = require('../helpers/release-fixture.cjs')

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
  // The feature stays off until the player turns it on.
  assert.match(plain(read('README.md')), /auto-routing\)\. It is off/)
})

test('every version has release notes of the length that the program can show, also the one in preparation', () => {
  const notes = fs.readdirSync(path.join(root, 'docs/release')).filter(name => /^notes-.*\.md$/.test(name))
  for (const version of ['1.0.0', require('../../package.json').version]) assert.ok(notes.includes(`notes-${version}.md`), version)
  for (const name of notes) {
    const lines = read('docs/release/' + name).trim().split('\n')
    assert.ok(lines.length <= 12, name)
    for (const line of lines) { assert.match(line, /^- \S/, name); assert.ok(line.slice(2).length <= 240, line) }
    assert.equal(claims(lines.join('\n')), null, name)
  }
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

// ---- What the README offers. The published version is named here by hand, in
// the pull request that lists it: a README cannot approve its own links.
const PUBLISHED = '1.0.1'
const REPOSITORY = 'https://github.com/Jakoczig/eridion'
// What GitHub shows as a link or can hide one in, and what leads to a file.
const LINK = /[[\]<>]|:\/\/|www\.|&#?\w+;/i
const OFFER = /releases\/(download|latest|tag)|\/actions\/|nightly\.link|eridion\.org\/(releases|updates)|\.(exe|msi|msix|zip|7z|tgz|gz|xz|deb|rpm|appimage)\b|\[[^\]]*download[^\]]*\]\s*[([:]|:\/\/[^\s)]*download/i

function downloads (readme) {
  assert.deepEqual(readme.match(/<!-- \/?downloads -->/g), ['<!-- downloads -->', '<!-- /downloads -->'], 'one marked list of downloads')
  const [before, list, after] = readme.split(/<!-- \/?downloads -->/)
  assert.doesNotMatch(before + after, OFFER, 'a download outside the list')
  return list
}

function offersNothing (readme) {
  const list = downloads(readme)
  assert.match(list, /No version has been published yet/, 'the list says that nothing is published')
  assert.doesNotMatch(list, OFFER, 'a download before the release')
}

// Every approved entry is there once, with its name, its address and what it
// is; without them nothing is left that is a link or names another version.
function offersOnly (version, readme) {
  let rest = downloads(readme)
  const entry = (what, end) => { const name = `eridion-${version}-${end}`; return `| ${what} | [${name}](${REPOSITORY}/releases/download/v${version}/${name}) |` }
  for (const approved of [
    entry('Windows, installer', 'windows-amd64-setup.exe'), entry('Windows, portable', 'windows-amd64-portable.zip'),
    entry('Linux, installer', 'linux-amd64-installer.tar.gz'), entry('Linux, portable', 'linux-amd64-portable.tar.gz'),
    `are at https://eridion.org/releases/${version}/. [All files, source archives and release notes](${REPOSITORY}/releases/tag/v${version}).`
  ]) {
    assert.equal(rest.split(approved).length, 2, 'not there exactly once: ' + approved)
    rest = rest.replace(approved, ' ')
  }
  assert.doesNotMatch(rest, LINK, 'a link that is not approved'); assert.doesNotMatch(rest, OFFER, 'a file that is not approved')
  assert.ok(rest.includes(`**ERIDION ${version}** (`), 'the heading names the version')
  assert.deepEqual(rest.match(/\d+\.\d+\.\d+[\w.+-]*/g), [version], 'another version'); assert.doesNotMatch(rest, /No version has been published/)
}

test('the README offers exactly the files of the published release', () => offersOnly(PUBLISHED, read('README.md')))

test('the README offers nothing before there is a release, and the release puts exactly its files there', async t => {
  offersNothing(UNPUBLISHED_README)
  assert.throws(() => offersOnly(PUBLISHED, UNPUBLISHED_README), /not there exactly once/)
  assert.throws(() => offersNothing(read('README.md')), /nothing is published/)
  for (const [name, link] of [['a release', `${REPOSITORY}/releases/download/v1.0.0/eridion-1.0.0-windows-amd64-setup.exe`], ['the latest release', `${REPOSITORY}/releases/latest`], ['a workflow run', `${REPOSITORY}/actions/runs/1`]]) {
    await t.test(name, () => { for (const mark of ['<!-- /downloads -->', '## What it does']) assert.throws(() => offersNothing(UNPUBLISHED_README.replace(mark, `[File](${link})\n${mark}`)), /a download (before the release|outside the list)/) })
  }
  const files = releaseFiles(temp(t), { version: '1.0.0' }); const out = temp(t); const made = temp(t); const readme = path.join(temp(t), 'README.md')
  site({ files, notes: path.join(files, 'notes.md'), date: '2027-01-31', out }); fs.writeFileSync(readme, UNPUBLISHED_README)
  prepare({ site: out, version: '1.0.0', out: made, readme }); offersOnly('1.0.0', fs.readFileSync(path.join(made, 'README.md'), 'utf8'))
})

test('a README with any other download is refused', async t => {
  const good = read('README.md'); const V = PUBLISHED; const at = `${REPOSITORY}/releases/download/v${V}/`
  const setup = `eridion-${V}-windows-amd64-setup.exe`; const portable = `eridion-${V}-windows-amd64-portable.zip`; const link = `[${setup}](${at}${setup})`
  const ANOTHER = '99.0.0' // never the published version, so that the next release changes one line
  const to = address => s => s.replace(`(${at}${setup})`, `(${address})`)
  const listed = text => s => s.replace('<!-- /downloads -->', text + '\n<!-- /downloads -->')
  const elsewhere = text => s => s.replace('## What it does', text + '\n\n## What it does')
  const ONCE = /not there exactly once/; const OTHER = /a link that is not approved/; const OUTSIDE = /a download outside the list/
  for (const [name, why, change] of [
    ['another version everywhere', ONCE, s => s.replaceAll(V, ANOTHER)],
    ['another version in one address', ONCE, to(`${REPOSITORY}/releases/download/v0.9.0/${setup}`)],
    ['a candidate', ONCE, to(`${REPOSITORY}/releases/download/v${V}-rc.1/${setup}`)],
    ['another version in the name of a file', ONCE, s => s.replace(`[${setup}]`, `[${setup.replace(V, ANOTHER)}]`)],
    ['another version in the heading', /the heading names the version/, s => s.replace(`**ERIDION ${V}**`, `**ERIDION ${ANOTHER}**`)],
    ['another version in the text', /another version/, listed(`ERIDION ${ANOTHER} is out.`)],
    ['whatever is the latest', ONCE, to(`${REPOSITORY}/releases/latest/download/${setup}`)],
    ['another host', ONCE, to(`https://example.invalid/${setup}`)],
    ['a host that looks like GitHub', ONCE, to(at.replace('github.com', 'github.com.example.invalid') + setup)],
    ['another owner at GitHub', ONCE, to(at.replace('Jakoczig', 'someone') + setup)],
    ['no encryption', ONCE, to(at.replace('https:', 'http:') + setup)],
    ['another page for all files', ONCE, s => s.replace('https://eridion.org/releases/', 'https://eridion.org.example.invalid/releases/')],
    ['another page of the release', ONCE, s => s.replace(`${REPOSITORY}/releases/tag/`, 'https://example.invalid/releases/tag/')],
    ['the artifact of a workflow run', ONCE, to(`${REPOSITORY}/actions/runs/52952472137/artifacts/1`)],
    ['the artifact of a workflow run as well', OTHER, listed(`[Test build](${REPOSITORY}/actions/runs/52952472137)`)],
    ['the address of another file', ONCE, to(at + portable)],
    ['a file under the wrong description', ONCE, s => s.replace('| Windows, installer |', '| Linux, installer |')],
    ['a file that is missing', ONCE, s => s.split('\n').filter(l => !l.includes(setup)).join('\n')],
    ['a file twice', ONCE, listed(`| Windows, installer | ${link} |`)],
    ['the file of an update', OTHER, listed(`| Windows, update | [eridion-${V}-windows-amd64.update.zip](${at}eridion-${V}-windows-amd64.update.zip) | 1.0 MiB |`)],
    ['an approved address under another name', OTHER, listed(`[Mirror](${at}${setup})`)],
    ['another link as HTML', OTHER, listed('<a href="//example.invalid/setup">Setup</a>')],
    ['another link by reference', OTHER, listed('[Setup][1]')],
    ['another bare address', OTHER, listed('See ftp://example.invalid/setup')],
    ['another address without a scheme', OTHER, listed('See www.example.invalid')],
    ['a file that is only named', /a file that is not approved/, listed('Then start eridion-setup.exe.')],
    ['a release outside the list', OUTSIDE, elsewhere(link)],
    ['a workflow run outside the list', OUTSIDE, elsewhere(`[Test build](${REPOSITORY}/actions/runs/1)`)],
    ['a program outside the list', OUTSIDE, elsewhere('[Setup](https://example.invalid/setup.exe)')],
    ['a download outside the list by its name', OUTSIDE, elsewhere('[Download ERIDION](https://example.invalid/)')],
    ['a second list', /one marked list/, s => s + '\n<!-- downloads -->\n<!-- /downloads -->\n'],
    ['no list', /one marked list/, s => s.replace('<!-- downloads -->', '')]
  ]) await t.test(name, () => { const bad = change(good); assert.notEqual(bad, good); assert.throws(() => offersOnly(V, bad), why) })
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
