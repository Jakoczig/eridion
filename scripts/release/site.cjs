'use strict'
// The static download site, for a staging folder: a list of releases, a page
// for each version beside its files, and the updater's signed repository.
// It uses no script, no cookie and nothing from another server.
//
// Usage: node scripts/release/site.cjs --files DIR --notes FILE --date DATE
//          --out DIR [--repository DIR] [--staging]
// --files holds exactly the files of one release (scripts/release/inputs.cjs).
// An existing --out is extended by the new version; published versions are
// never changed. scripts/release/publish.cjs copies the result.
const fs = require('node:fs')
const path = require('node:path')
const { verify, sha256, KINDS, SIGNATURES } = require('./inputs.cjs')
const { STYLE, versionPage, listPage, releasesIn } = require('./pages.cjs')
const root = path.resolve(__dirname, '../..')

function site ({ files, notes, date, out, repository, staging }) {
  if (!/^\d{4}-\d{2}-\d{2}$/.test(date)) throw new Error('--date needs a date')
  // Everything is checked before the first file is written.
  const { version, revision, windows, records, downloads, sums } = verify(files, notes)
  const folder = path.join(out, 'releases', version)
  if (fs.existsSync(folder)) throw new Error('version ' + version + ' is already published; published versions are never changed')
  const release = { version, date, revision, notes: fs.readFileSync(notes, 'utf8').split('\n').map(l => l.replace(/^\s*-\s*/, '').trim()).filter(Boolean), authenticode: SIGNATURES[windows.authenticode], records, files: [] }
  for (const name of downloads) {
    const [, group, kind, text] = KINDS.find(([p]) => p.test(name))
    release.files.push({ name, group, kind, text, ...sums.get(name) })
  }
  const order = ['Installer', 'Portable', 'ERIDION', 'Upstream interface', 'Libraries']
  release.files.sort((a, b) => order.indexOf(a.kind) - order.indexOf(b.kind))
  // The version appears complete, by renaming, or not at all.
  fs.mkdirSync(path.join(out, 'releases'), { recursive: true })
  const stage = fs.mkdtempSync(path.join(out, 'releases/.preparing-'))
  try {
    const made = path.join(stage, version); fs.mkdirSync(made)
    const published = [...downloads, ...records].sort() // update packages are published by the signed repository only
    for (const name of published) {
      const data = fs.readFileSync(path.join(files, name))
      if (sha256(data) !== sums.get(name).sha256) throw new Error(name + ' changed while it was read')
      fs.writeFileSync(path.join(made, name), data)
    }
    fs.writeFileSync(path.join(made, 'SHA256SUMS'), published.map(name => `${sums.get(name).sha256}  ${name}\n`).join(''))
    fs.writeFileSync(path.join(made, 'release.json'), JSON.stringify(release, null, 2) + '\n')
    fs.writeFileSync(path.join(made, 'index.html'), versionPage(release, staging))
    fs.renameSync(made, folder)
  } finally { fs.rmSync(stage, { recursive: true, force: true }) }
  const assets = path.join(out, 'releases/assets'); fs.mkdirSync(assets, { recursive: true })
  fs.copyFileSync(path.join(root, 'resources/branding/eridion-logo.svg'), path.join(assets, 'eridion-logo.svg'))
  fs.copyFileSync(path.join(root, 'src/client/public/fonts/Jura-VariableFont_wght.ttf'), path.join(assets, 'Jura.ttf'))
  fs.copyFileSync(path.join(root, 'docs/licenses/fonts/Jura-OFL.txt'), path.join(assets, 'Jura-OFL.txt'))
  fs.writeFileSync(path.join(assets, 'style.css'), STYLE)
  fs.writeFileSync(path.join(out, 'releases/index.html'), listPage(releasesIn(out), staging))
  if (repository) fs.cpSync(repository, path.join(out, 'updates'), { recursive: true })
  return release
}

if (require.main === module) {
  const opt = (name, needed = true) => { const i = process.argv.indexOf('--' + name); if (i < 0 && needed) throw new Error('--' + name + ' is needed'); return i < 0 ? undefined : process.argv[i + 1] }
  const r = site({ files: path.resolve(opt('files')), notes: path.resolve(opt('notes')), date: opt('date'), out: path.resolve(opt('out')), repository: opt('repository', false), staging: process.argv.includes('--staging') })
  console.log(`ERIDION ${r.version}: ${r.files.length} downloads`)
}
module.exports = { site }
