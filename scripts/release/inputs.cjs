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

const VERSION = /^\d+\.\d+\.\d+(-rc\.[1-9][0-9]{0,3})?$/
const LIST = 'SHA256SUMS'
const PROGRAMS = {
  windows: ['-windows-amd64-setup.exe', '-windows-amd64-portable.zip', '-windows-amd64.update.zip'],
  linux: ['-linux-amd64-installer.tar.gz', '-linux-amd64-portable.tar.gz', '-linux-amd64.update.zip']
}
const SOURCES = ['-source.tar.gz', '-upstream-interface-source.tar.gz', '-dependencies-source.tar.gz']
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
  if (typeof p.authenticode !== 'string') fail('it does not say whether the files are signed')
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

module.exports = { verify, parseSums, sha256, VERSION, LIST }
