'use strict'
// Which files make one release, and whether a folder holds exactly those.
//
// The names follow from the version and the two platforms; they are never
// taken from what happens to lie in the folder. Every program needs exactly
// one matching subject in its platform's record. The source archives belong
// to no platform: the list of the whole assembly (SHA256SUMS), which also
// names both records, vouches for them. Nothing is written here.
const crypto = require('node:crypto')
const fs = require('node:fs')
const path = require('node:path')
const { validateIdentity } = require('../build/go-build-identity.cjs')
const { STYLE, versionPage, listPage, releasesIn } = require('./pages.cjs')

const VERSION = /^\d+\.\d+\.\d+(-rc\.[1-9][0-9]{0,3})?$/
const LIST = 'SHA256SUMS'
const PROGRAMS = {
  windows: ['-windows-amd64-setup.exe', '-windows-amd64-portable.zip', '-windows-amd64.update.zip'],
  linux: ['-linux-amd64-installer.tar.gz', '-linux-amd64-portable.tar.gz', '-linux-amd64.update.zip']
}
const SOURCES = ['-source.tar.gz', '-upstream-interface-source.tar.gz', '-dependencies-source.tar.gz']
// How the site presents each download.
const KINDS = [
  [/-windows-amd64-setup\.exe$/, 'Windows', 'Installer', 'For your Windows account, without administrator rights. Updates itself when you approve it.'],
  [/-windows-amd64-portable\.zip$/, 'Windows', 'Portable', 'Unpack and start eridion.exe. Does not update itself.'],
  [/-linux-amd64-installer\.tar\.gz$/, 'Linux', 'Installer', 'Unpack and run ./install.sh as yourself. Updates itself when you approve it.'],
  [/-linux-amd64-portable\.tar\.gz$/, 'Linux', 'Portable', 'Unpack and start eridion. Does not update itself.'],
  [/-upstream-interface-source\.tar\.gz$/, 'Source', 'Upstream interface', 'The pinned DAEDALUS Terminal interface that this version builds on.'],
  [/-dependencies-source\.tar\.gz$/, 'Source', 'Libraries', 'Source of the linked libraries.'],
  [/-source\.tar\.gz$/, 'Source', 'ERIDION', 'The complete source of this version (GPL-3.0).']
]
// What scripts/release/assemble.cjs can say about the Windows files.
const SIGNATURES = { unsigned: false, "signed by the maintainer's command": true }
const record = os => `provenance-${os}.json`
const sha256 = data => crypto.createHash('sha256').update(data).digest('hex')
const same = (a, b) => a.length === b.length && [...a].sort().every((v, i) => v === [...b].sort()[i])

// parseSums reads sha256sum's format: every line, every name once.
function parseSums (text, name = LIST) {
  const sums = new Map()
  for (const line of text.replace(/\r?\n$/, '').split(/\r?\n/)) {
    const m = /^([0-9a-f]{64}) [ *]([^/\\]+)$/.exec(line)
    if (!m || sums.has(m[2])) throw new Error(name + (m ? ' names a file twice: ' + m[2] : ' is not a list of checksums'))
    sums.set(m[2], m[1])
  }
  return sums
}

function readRecord (dir, os) {
  const fail = why => { throw new Error(`${record(os)}: ${why}`) }
  const p = JSON.parse(fs.readFileSync(path.join(dir, record(os)), 'utf8'))
  if (p.schema !== 'eridion-provenance/1') fail('unknown schema')
  try { validateIdentity(p.identity) } catch (e) { fail('invalid identity: ' + e.message) }
  if (p.identity.target.os !== os) fail(`the identity is for ${p.identity.target.os}, not ${os}`)
  if (!VERSION.test(p.version) || p.identity.version.split('+')[0] !== p.version) fail('the version is not that of the identity')
  if (p.source?.revision !== p.identity.revision) fail('the revision of the source is not that of the identity')
  if (p.updateTrust !== 'as embedded in this revision') fail('test builds are never offered')
  if (os === 'windows' ? !Object.hasOwn(SIGNATURES, p.authenticode) : p.authenticode !== 'not applicable') fail('it does not say whether the files are signed')
  const wanted = PROGRAMS[os].map(n => `eridion-${p.version}${n}`)
  if (!Array.isArray(p.subjects) || !same(p.subjects.map(s => String(s?.name)), wanted)) fail('the subjects have to be, once each: ' + wanted.join(', '))
  return p
}

// verify: notes is the only other file that may lie in the folder.
function verify (dir, notes) {
  const entries = fs.readdirSync(dir, { withFileTypes: true }).filter(e => !notes || path.resolve(dir, e.name) !== path.resolve(notes))
  const present = new Set(entries.map(e => e.name))
  for (const os of Object.keys(PROGRAMS)) if (!present.has(record(os))) throw new Error('both platforms are needed; missing: ' + record(os))
  for (const e of entries) if (!e.isFile()) throw new Error(e.name + ' is not a regular file')
  const records = Object.keys(PROGRAMS).map(os => readRecord(dir, os)); const [first, second] = records
  if (first.version !== second.version || first.identity.revision !== second.identity.revision) throw new Error('the two platforms are of different releases')

  const version = first.version; const sources = SOURCES.map(n => `eridion-${version}${n}`)
  const names = [...records.flatMap(p => p.subjects.map(s => s.name)), ...sources, ...Object.keys(PROGRAMS).flatMap(os => [record(os), `${LIST}-${os}`])]
  const extra = [...present].filter(n => n !== LIST && !names.includes(n)); const missing = [...names, LIST].filter(n => !present.has(n))
  if (extra.length) throw new Error(`not a file of ERIDION ${version}: ${extra.join(', ')}`)
  if (missing.length) throw new Error(`missing for ERIDION ${version}: ${missing.join(', ')}`)

  const sums = new Map(names.map(n => [n, { bytes: fs.statSync(path.join(dir, n)).size, sha256: sha256(fs.readFileSync(path.join(dir, n))) }]))
  for (const s of records.flatMap(p => p.subjects)) if (sums.get(s.name).sha256 !== s.sha256 || sums.get(s.name).bytes !== s.bytes) throw new Error(s.name + ' is not the file that was built')
  const check = (list, wanted) => {
    const listed = parseSums(fs.readFileSync(path.join(dir, list), 'utf8'), list)
    if (!same([...listed.keys()], wanted)) throw new Error(`${list} does not name exactly the files of ERIDION ${version}`)
    for (const [n, sum] of listed) if (sums.get(n).sha256 !== sum) throw new Error(`${n} is not the file that ${list} names`)
  }
  for (const p of records) { const os = p.identity.target.os; check(`${LIST}-${os}`, [...p.subjects.map(s => s.name), record(os)]) }
  check(LIST, names)
  return { version, revision: first.identity.revision, windows: first, records: Object.keys(PROGRAMS).map(record).sort(), downloads: [...names.slice(0, 6).filter(n => !n.endsWith('.update.zip')), ...sources].sort(), sums }
}

// verifyPrepared: folder is releases/VERSION of a prepared site, and holds
// exactly the files of that version. Its four descriptions (the manifest
// release.json, SHA256SUMS, both records and the page) have to name the same
// files, once each, with the same sizes, checksums, revision and signature.
// The page has to be the one that the manifest gives. published is the folder
// of this version where it is already public: an earlier ERIDION may have
// written its page in other words, so the page that is there is right as well.
// Returns the manifest and the names of the files for the release at GitHub.
function verifyPrepared (folder, version, published) {
  if (!VERSION.test(version)) throw new Error(version + ' is not a version')
  const read = n => fs.readFileSync(path.join(folder, n), 'utf8')
  const entries = fs.readdirSync(folder, { withFileTypes: true }); const odd = entries.find(e => !e.isFile()); if (odd) throw new Error(odd.name + ' is not a regular file')
  const present = entries.map(e => e.name); const records = Object.keys(PROGRAMS).map(record).sort()
  const downloads = [...Object.values(PROGRAMS).flat().filter(n => !n.endsWith('.update.zip')), ...SOURCES].map(n => `eridion-${version}${n}`)
  const assets = [...downloads, ...records, LIST, 'release.json'].sort(); const all = [...assets, 'index.html']
  const missing = all.filter(n => !present.includes(n)); if (missing.length) throw new Error(`missing for ERIDION ${version}: ${missing.join(', ')}`)
  const extra = present.filter(n => !all.includes(n)); if (extra.length) throw new Error(`not a file of ERIDION ${version}: ${extra.join(', ')}`)

  const listed = parseSums(read(LIST)); if (!same([...listed.keys()], [...downloads, ...records])) throw new Error(`${LIST} does not name exactly the files of ERIDION ${version}`)
  const files = new Map([...listed.keys()].map(n => { const data = fs.readFileSync(path.join(folder, n)); return [n, { bytes: data.length, sha256: sha256(data) }] }))
  for (const [n, sum] of listed) if (files.get(n).sha256 !== sum) throw new Error(`${n} is not the file that ${LIST} names`)

  const builds = Object.keys(PROGRAMS).map(os => readRecord(folder, os)); const revision = builds[0].identity.revision
  if (builds.some(p => p.version !== version)) throw new Error('the records of the builds are of another version')
  if (builds.some(p => p.identity.revision !== revision)) throw new Error('the records of the two builds name different revisions')
  for (const s of builds.flatMap(p => p.subjects)) if (files.has(s.name) && (files.get(s.name).sha256 !== s.sha256 || files.get(s.name).bytes !== s.bytes)) throw new Error(s.name + ' is not the file that was built')

  const fail = why => { throw new Error('release.json: ' + why) }
  const text = read('release.json'); const release = JSON.parse(text)
  // Also finds a key that is there twice, of which a reader sees only one.
  if (JSON.stringify(release, null, 2) + '\n' !== text) fail('it is not written as site.cjs writes it')
  if (release.version !== version) fail('it is of another version')
  if (release.revision !== revision) fail('its revision is not that of the builds')
  if (release.authenticode !== SIGNATURES[builds.find(p => p.identity.target.os === 'windows').authenticode]) fail('it does not say what the record of the Windows build says about the publisher signature')
  if (!same(Object.keys(release), ['version', 'date', 'revision', 'notes', 'authenticode', 'records', 'files'])) fail('it has other entries than site.cjs writes')
  if (!/^\d{4}-\d{2}-\d{2}$/.test(release.date)) fail('it has no date')
  if (!Array.isArray(release.notes) || !release.notes.length || release.notes.some(n => typeof n !== 'string' || !n)) fail('it has no notes')
  if (!Array.isArray(release.records) || !same(release.records, records)) fail('it has to name both records of the builds, once each')
  if (!Array.isArray(release.files) || !same(release.files.map(f => String(f?.name)), downloads)) fail(`it has to name exactly the ${downloads.length} downloads of ERIDION ${version}, once each`)
  for (const f of release.files) {
    const [, group, kind] = KINDS.find(([p]) => p.test(f.name)); const file = files.get(f.name)
    if (!same(Object.keys(f), ['name', 'group', 'kind', 'text', 'bytes', 'sha256']) || f.group !== group || f.kind !== kind || typeof f.text !== 'string' || !f.text) fail(`it describes ${f.name} as something else`)
    if (f.bytes !== file.bytes) fail(`the size of ${f.name} is wrong`)
    if (f.sha256 !== file.sha256) fail(`the checksum of ${f.name} is wrong`)
  }
  exact(folder, 'index.html', [versionPage(release), versionPage(release, true)], published)
  return { release, assets }
}

// The file has to be one of these texts, or what is published under its name.
function exact (dir, name, texts, published) {
  const file = path.join(dir, name); if (!fs.existsSync(file)) throw new Error(name + ' is missing')
  const text = fs.readFileSync(file); const there = published && path.join(published, name)
  if (!texts.some(t => text.equals(Buffer.from(t))) && !(there && fs.existsSync(there) && text.equals(fs.readFileSync(there)))) throw new Error(name + ' is not exactly what site.cjs makes for it')
}

// verifyPages: the list of releases follows from the manifests of the site,
// and there is no page beside it and those of the versions. published is the
// folder of the public site, if there is one; only its style stays valid.
function verifyPages (site, published) {
  const all = releasesIn(site)
  exact(site, 'releases/index.html', [listPage(all), listPage(all, true)]) // never the published one: it would hide a new version
  exact(site, 'releases/assets/style.css', [STYLE], published)
  const known = ['releases/index.html', ...all.map(r => `releases/${r.version}/index.html`)]
  const other = fs.readdirSync(site, { recursive: true }).map(n => n.split(path.sep).join('/')).find(n => /\.html?$/i.test(n) && !known.includes(n))
  if (other) throw new Error(other + ' is not a page that site.cjs makes')
}

module.exports = { verify, verifyPrepared, verifyPages, parseSums, sha256, KINDS, SIGNATURES, VERSION, LIST }
