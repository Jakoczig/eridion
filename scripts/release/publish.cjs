'use strict'
// Copies a prepared site into the folder a web server serves, in the order
// that never shows a visitor or an installation half a release:
//
//   1. files with a name of their own (downloads, packages, numbered metadata)
//   2. pages
//   3. updates/metadata/timestamp.json, by renaming it into place
//
// Existing files of step 1 must be the same: published names are never
// reused. The target must be marked by its owner with a file
// .eridion-release-target that contains "staging" or "production"; for
// production the exact version has to be approved on the command line.
// Nothing calls this script automatically.
//
// Usage: node scripts/release/publish.cjs --site DIR --target DIR
//          [--approve-production VERSION]
const crypto = require('node:crypto')
const fs = require('node:fs')
const path = require('node:path')

const MARK = '.eridion-release-target'
const TIMESTAMP = path.join('updates', 'metadata', 'timestamp.json')
const sum = f => crypto.createHash('sha256').update(fs.readFileSync(f)).digest('hex')
const changes = f => f.endsWith('.html') || f.endsWith('.css') || f === TIMESTAMP

function list (dir, base = '') {
  return fs.readdirSync(path.join(dir, base), { withFileTypes: true }).flatMap(e => {
    const f = path.join(base, e.name)
    if (e.isDirectory()) return list(dir, f)
    if (!e.isFile()) throw new Error(f + ' is not a regular file')
    return [f]
  }).sort()
}

function place (from, to) {
  fs.mkdirSync(path.dirname(to), { recursive: true })
  const temp = path.join(path.dirname(to), '.publishing-' + path.basename(to))
  fs.copyFileSync(from, temp); const fd = fs.openSync(temp, 'r+'); fs.fsyncSync(fd); fs.closeSync(fd)
  fs.renameSync(temp, to)
}

function publish ({ site, target, approve }) {
  const mark = fs.existsSync(path.join(target, MARK)) ? fs.readFileSync(path.join(target, MARK), 'utf8').trim() : ''
  if (!['staging', 'production'].includes(mark)) throw new Error('the target is not marked as a release target')
  const files = list(site).filter(f => f !== MARK)
  const versions = [...new Set(files.map(f => /^releases[\\/]([^\\/]+)[\\/]release\.json$/.exec(f)?.[1]).filter(Boolean))]
  const added = versions.filter(v => !fs.existsSync(path.join(target, 'releases', v)))
  if (mark === 'production') {
    if (files.some(f => f.endsWith('.html') && fs.readFileSync(path.join(site, f), 'utf8').includes('Staging copy'))) throw new Error('this is a staging copy')
    if (added.length !== 1 || approve !== added[0]) throw new Error('publishing needs --approve-production with the one new version: ' + added.join(', '))
  }
  const fixed = files.filter(f => !changes(f))
  // Everything is checked before the first file is written.
  for (const f of fixed) { const to = path.join(target, f); if (fs.existsSync(to) && sum(to) !== sum(path.join(site, f))) throw new Error(f + ' is already published with other content') }
  if (files.includes(TIMESTAMP) && fs.existsSync(path.join(target, TIMESTAMP))) {
    const version = f => JSON.parse(fs.readFileSync(f, 'utf8')).signed.version
    if (version(path.join(site, TIMESTAMP)) < version(path.join(target, TIMESTAMP))) throw new Error('the target has newer update metadata')
  }
  for (const f of fixed) if (!fs.existsSync(path.join(target, f))) place(path.join(site, f), path.join(target, f))
  for (const f of files.filter(f => changes(f) && f !== TIMESTAMP)) place(path.join(site, f), path.join(target, f))
  if (files.includes(TIMESTAMP)) place(path.join(site, TIMESTAMP), path.join(target, TIMESTAMP))
  return { mark, added, files: files.length }
}

if (require.main === module) {
  const opt = (name, needed = true) => { const i = process.argv.indexOf('--' + name); if (i < 0 && needed) throw new Error('--' + name + ' is needed'); return i < 0 ? undefined : process.argv[i + 1] }
  const r = publish({ site: path.resolve(opt('site')), target: path.resolve(opt('target')), approve: opt('approve-production', false) })
  console.log(`${r.files} files are in the ${r.mark} folder; new versions: ${r.added.join(', ') || 'none'}`)
}
module.exports = { publish, MARK }
