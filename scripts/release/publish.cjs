'use strict'
// Copies a prepared site into the folder a web server serves, in the order
// that never shows a visitor or an installation half a release:
//
//   1. everything new is copied into a private folder of the target and
//      compared with its source; nothing is visible yet
//   2. packages, then numbered metadata, file by file
//   3. a new version (releases/VERSION), as a whole, by renaming its folder
//   4. pages, the list of versions last
//   5. updates/metadata/timestamp.json, by renaming it into place
//
// After an interruption at any point the same command, with the same
// approval, does what is left. A version folder that an earlier publisher
// left incomplete is replaced if everything in it is the same; otherwise the
// message says what to look at. Published files are never changed.
//
// The target must be marked by its owner with a file .eridion-release-target
// that contains "staging" or "production"; for production the exact version
// has to be approved on the command line. That file is also the lock for
// everything that writes below the target: only one publication runs at a
// time, and none while the server's services renew or accept update metadata
// (deploy/ct111/systemd takes the same lock). Nothing calls this script
// automatically.
//
// Usage: node scripts/release/publish.cjs --site DIR --target DIR
//          [--approve-production VERSION]
const { spawnSync } = require('node:child_process')
const fs = require('node:fs')
const path = require('node:path')
const { parseSums, sha256 } = require('./inputs.cjs')

const MARK = '.eridion-release-target'
const LOCK = '.eridion-release-lock'
const PRIVATE = '.publishing-'
const TIMESTAMP = 'updates/metadata/timestamp.json'
const LISTING = 'releases/index.html'
const sum = f => sha256(fs.readFileSync(f))
const changes = f => f.endsWith('.html') || f.endsWith('.css') || f === TIMESTAMP
const versionOf = f => { const m = /^releases\/([^/]+)\/./.exec(f); return m && m[1] !== 'assets' ? m[1] : undefined }
const kind = f => { try { return fs.lstatSync(f) } catch (e) { if (e.code === 'ENOENT') return undefined; throw e } }

// Names with "/", whatever the system.
function list (dir, base = '') {
  return fs.readdirSync(path.join(dir, base), { withFileTypes: true }).flatMap(e => {
    const f = base ? base + '/' + e.name : e.name
    if (e.isDirectory()) return list(dir, f)
    if (!e.isFile()) throw new Error(f + ' is not a regular file')
    return [f]
  }).sort()
}

function sync (f) {
  let fd
  try { fd = fs.openSync(f, fs.statSync(f).isDirectory() ? 'r' : 'r+'); fs.fsyncSync(fd) } catch (e) {
    if (process.platform !== 'win32') throw e // Windows cannot do this for a folder
  } finally { if (fd !== undefined) fs.closeSync(fd) }
}

// alone runs work while no other publication, renewal or acceptance can. On
// Linux the system holds the lock for this process and drops it however the
// process ends.
function alone (target, work) {
  const busy = new Error('Another publication is running for this target, or a renewal of its update metadata. Nothing was changed; try again when it has ended.')
  if (process.platform === 'linux') {
    const fd = fs.openSync(path.join(target, MARK), 'r')
    try {
      const r = spawnSync('flock', ['--nonblock', '--conflict-exit-code', '75', '3'], { stdio: ['ignore', 'ignore', 'pipe', fd], encoding: 'utf8' })
      if (r.status === 75) throw busy
      if (r.status !== 0) throw new Error('the target cannot be locked (flock, package util-linux): ' + (r.error?.message || r.stderr))
      return work()
    } finally { fs.closeSync(fd) }
  }
  const lock = path.join(target, LOCK)
  try { fs.closeSync(fs.openSync(lock, 'wx')) } catch (e) { if (e.code !== 'EEXIST') throw e; busy.message += ' If none is running, delete ' + lock; throw busy }
  try { return work() } finally { fs.rmSync(lock, { force: true }) }
}

// checkVersion: a version folder of the site holds what its own records say.
function checkVersion (site, version, files, sums) {
  const at = `releases/${version}/`; const own = files.filter(f => f.startsWith(at)).map(f => f.slice(at.length))
  for (const n of ['release.json', 'SHA256SUMS', 'index.html']) if (!own.includes(n)) throw new Error(`${at} in the site is incomplete: ${n} is missing`)
  const listed = parseSums(fs.readFileSync(path.join(site, at, 'SHA256SUMS'), 'utf8'), at + 'SHA256SUMS')
  const rest = own.filter(n => !['release.json', 'SHA256SUMS', 'index.html'].includes(n))
  if (rest.length !== listed.size || rest.some(n => listed.get(n) !== sums.get(at + n))) throw new Error(`${at} in the site does not match its SHA256SUMS`)
  const release = JSON.parse(fs.readFileSync(path.join(site, at, 'release.json'), 'utf8'))
  if (release.version !== version || !release.files?.length || release.files.some(f => listed.get(f.name) !== f.sha256)) throw new Error(`${at}release.json in the site does not match its files`)
}

const metadataVersion = f => JSON.parse(fs.readFileSync(f, 'utf8')).signed.version

function publish ({ site, target, approve }) {
  const mark = kind(path.join(target, MARK))?.isFile() ? fs.readFileSync(path.join(target, MARK), 'utf8').trim() : ''
  if (!['staging', 'production'].includes(mark)) throw new Error('the target is not marked as a release target')
  return alone(target, () => locked({ site, target, approve, mark }))
}

function locked ({ site, target, approve, mark }) {
  const at = f => path.join(target, f)
  const files = list(site).filter(f => f !== MARK)
  const hidden = files.find(f => f.split('/').some(n => n.startsWith('.'))); if (hidden) throw new Error(hidden + ' in the site is hidden: it is left over or does not belong there')
  const sums = new Map(files.map(f => [f, sum(path.join(site, f))]))
  const versions = [...new Set(files.map(versionOf).filter(Boolean))]
  const differs = f => kind(at(f)) !== undefined && sum(at(f)) !== sums.get(f)

  // ---- Everything is checked before the first file is written.
  for (const f of files) if (!changes(f) && !versions.includes(versionOf(f)) && differs(f)) throw new Error(f + ' is already published with other content')
  const added = []; const partial = []
  for (const v of versions) {
    const folder = at('releases/' + v); const found = kind(folder)
    if (!found) { added.push(v); continue }
    if (!found.isDirectory()) throw new Error(`${folder} is not a folder. Look at it and move it away, then publish again.`)
    const wanted = files.filter(f => versionOf(f) === v)
    // Files that a publisher was still writing have a name of their own.
    const there = list(target, 'releases/' + v).filter(f => !path.posix.basename(f).startsWith(PRIVATE))
    const wrong = there.filter(f => !sums.has(f) || (!changes(f) && sum(at(f)) !== sums.get(f)))
    if (wrong.length) {
      throw new Error(`${wrong.join(', ')} is already published with other content, or is not part of ${v} in the site. Nothing was changed. ` +
        `To repair: if ${v} was ever public, keep ${folder} as it is and publish a higher version. If it never was (an interrupted copy), move that folder out of the target and run the same command again.`)
    }
    if (wanted.some(f => !there.includes(f))) { added.push(v); partial.push(v) }
  }
  for (const v of versions) checkVersion(site, v, files, sums)
  if (mark === 'production') {
    if (files.some(f => f.endsWith('.html') && fs.readFileSync(path.join(site, f), 'utf8').includes('Staging copy'))) throw new Error('this is a staging copy')
    // Without a new version this completes, or repeats, an approved one.
    if (added.length ? added.length !== 1 || approve !== added[0] : !approve || !versions.includes(approve)) throw new Error('publishing needs --approve-production with the one new version: ' + (added.join(', ') || 'none is new; to complete a publication, name its version'))
    const published = kind(at('releases')) ? fs.readdirSync(at('releases'), { withFileTypes: true }).filter(e => e.isDirectory() && e.name !== 'assets' && !e.name.startsWith('.')).map(e => e.name) : []
    const lost = published.filter(v => !versions.includes(v))
    if (lost.length) throw new Error(`the site does not contain ${lost.join(', ')}, which the target has: its list would hide it. Prepare the new version in a copy of the published site.`)
  }
  const stamp = () => kind(at(TIMESTAMP)) && sum(at(TIMESTAMP)); const found = stamp()
  if (sums.has(TIMESTAMP) && differs(TIMESTAMP)) {
    const [ours, theirs] = [path.join(site, TIMESTAMP), at(TIMESTAMP)].map(metadataVersion)
    if (ours < theirs) throw new Error('the target has newer update metadata')
    if (!(ours > theirs)) throw new Error('the target has another timestamp with the same number')
  }
  const device = fs.statSync(target).dev
  for (const d of new Set(['releases', ...files.map(f => path.posix.dirname(f))])) if (kind(at(d)) && fs.statSync(at(d)).dev !== device) throw new Error(at(d) + ' is on another file system than the target: files could not be renamed into place')

  // ---- Copies in private; what an ended publication left there goes first.
  for (const n of fs.readdirSync(target)) if (n.startsWith(PRIVATE)) fs.rmSync(at(n), { recursive: true, force: true })
  const stage = fs.mkdtempSync(at(PRIVATE)); const made = f => path.join(stage, 'new', f)
  try {
    const wanted = files.filter(f => added.includes(versionOf(f)) || !kind(at(f)) || differs(f))
    const folders = new Set()
    for (const f of wanted) {
      fs.mkdirSync(path.dirname(made(f)), { recursive: true }); fs.copyFileSync(path.join(site, f), made(f))
      if (sum(made(f)) !== sums.get(f)) throw new Error('the copy of ' + f + ' is not the same as the file. Nothing was published.')
      sync(made(f)); folders.add(path.dirname(made(f)))
    }
    folders.forEach(sync)

    // ---- Into place. Every step is one renaming.
    const place = (from, f) => { fs.mkdirSync(path.dirname(at(f)), { recursive: true }); fs.renameSync(from, at(f)); sync(path.dirname(at(f))) }
    const single = wanted.filter(f => !added.includes(versionOf(f)) && f !== TIMESTAMP)
    // Metadata in the order in which each names the next.
    const order = ['.targets.json', '.snapshot.json']; const rank = f => f.startsWith('updates/metadata/') ? 2 + order.findIndex(n => f.endsWith(n)) : 0
    for (const f of single.filter(f => !changes(f)).sort((a, b) => rank(a) - rank(b))) place(made(f), f)
    for (const v of added) {
      if (partial.includes(v)) fs.renameSync(at('releases/' + v), path.join(stage, 'incomplete-' + v)) // never was complete
      place(made('releases/' + v), 'releases/' + v)
    }
    for (const f of single.filter(changes).sort((a, b) => (a === LISTING) - (b === LISTING))) place(made(f), f)
    if (wanted.includes(TIMESTAMP)) {
      // Nothing that takes the lock can cause this; it is for a program that does not.
      if (stamp() !== found) throw new Error('something that does not take the lock of the target wrote new update metadata during this publication: timestamp.json was not replaced. Everything else was published. Look at what wrote it, then check the repository.')
      place(made(TIMESTAMP), TIMESTAMP)
    }
  } finally { fs.rmSync(stage, { recursive: true, force: true }) }
  return { mark, added, files: files.length }
}

if (require.main === module) {
  const opt = (name, needed = true) => { const i = process.argv.indexOf('--' + name); if (i < 0 && needed) throw new Error('--' + name + ' is needed'); return i < 0 ? undefined : process.argv[i + 1] }
  const r = publish({ site: path.resolve(opt('site')), target: path.resolve(opt('target')), approve: opt('approve-production', false) })
  console.log(`${r.files} files are in the ${r.mark} folder; new versions: ${r.added.join(', ') || 'none'}`)
}
module.exports = { publish, MARK }
