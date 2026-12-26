'use strict'
// Prepares what the maintainer enters by hand for a release at GitHub, from
// the site that scripts/release/site.cjs made: the text of the release and
// the README's list of downloads. The release holds the same files as the
// site's version folder, so both have the same checksums, and its links do
// not expire as those of workflow artifacts do.
// It contacts nothing and publishes nothing (docs/release/release-day.md).
//
// Usage: node scripts/release/github.cjs --site DIR --version V --out DIR
//          [--readme FILE]
// Writes release.md and, from FILE, a README.md with the downloads.
const fs = require('node:fs')
const path = require('node:path')
const { parseSums, sha256 } = require('./inputs.cjs')
const { homepage } = require('../../package.json')
const root = path.resolve(__dirname, '../..')

const REPOSITORY = 'https://github.com/Jakoczig/eridion'
const MARKS = /<!-- downloads -->[\s\S]*<!-- \/downloads -->/

// The statements that the installers show, as paragraphs.
function statements () {
  return fs.readFileSync(path.join(root, 'resources/installer/notice.txt'), 'utf8').trim().split(/\r?\n\r?\n/).map(p => p.replace(/\r?\n/g, ' ')).map(p => p === p.toUpperCase() ? `### ${p[0]}${p.slice(1).toLowerCase()}` : p).join('\n\n')
}

function prepare ({ site, version, out, readme }) {
  const folder = path.join(site, 'releases', version); const page = fs.readFileSync(path.join(folder, 'index.html'), 'utf8')
  if (page.includes('Staging copy')) throw new Error('this is a staging copy')
  const release = JSON.parse(fs.readFileSync(path.join(folder, 'release.json'), 'utf8')); if (release.version !== version) throw new Error('release.json is of another version')
  const sums = parseSums(fs.readFileSync(path.join(folder, 'SHA256SUMS'), 'utf8')); const assets = fs.readdirSync(folder).filter(n => n !== 'index.html').sort()
  const listed = assets.filter(n => n !== 'SHA256SUMS' && n !== 'release.json')
  if (listed.length !== sums.size || listed.some(n => sums.get(n) !== sha256(fs.readFileSync(path.join(folder, n)))) || release.files.some(f => sums.get(f.name) !== f.sha256)) throw new Error('the files are not those that SHA256SUMS names')

  const address = name => `${REPOSITORY}/releases/download/v${version}/${name}`
  const mib = n => (n / 1048576).toFixed(1) + ' MiB'
  const signed = release.authenticode ? 'The Windows files are signed by their publisher.' : 'The Windows files are not signed by a publisher, so Windows may warn before the first start. Do not switch any protection off: compare the checksum first.'
  const rows = group => release.files.filter(f => f.group === group).map(f => `| ${group === 'Source' ? 'Source: ' + f.kind : `${group}, ${f.kind.toLowerCase()}`} | [${f.name}](${address(f.name)}) | ${mib(f.bytes)} |`)
  const table = groups => ['| | File | Size |', '| --- | --- | --- |', ...groups.flatMap(rows)].join('\n')
  const more = `The same files, with their checksums, are at ${homepage}releases/${version}/.`

  fs.mkdirSync(out, { recursive: true })
  fs.writeFileSync(path.join(out, 'release.md'), `${release.notes.map(n => '- ' + n).join('\n')}

## Downloads

${table(['Windows', 'Linux', 'Source'])}

${more} ${signed}

Every package contains the GNU General Public License (LICENSE.txt) and the notices of all components (THIRD-PARTY-NOTICES.txt). "Source code (zip)" and "(tar.gz)" below are made by GitHub; the complete source of this version is the three source archives above.

## Checksums (SHA-256)

\`\`\`text
${release.files.map(f => `${f.sha256}  ${f.name}`).join('\n')}
\`\`\`

Built from commit \`${release.revision}\`. How is recorded in provenance-windows.json and provenance-linux.json.

## Before you install

${statements()}
`)
  if (readme) {
    const text = fs.readFileSync(readme, 'utf8'); if (!MARKS.test(text)) throw new Error('the README has no marked list of downloads')
    fs.writeFileSync(path.join(out, 'README.md'), text.replace(MARKS, () => `<!-- downloads -->
**ERIDION ${version}** (${release.date}) for Windows and Linux:

${table(['Windows', 'Linux'])}

${more} [All files, source archives and release notes](${REPOSITORY}/releases/tag/v${version}). ${signed}
<!-- /downloads -->`))
  }
  return { assets }
}

if (require.main === module) {
  const opt = (name, needed = true) => { const i = process.argv.indexOf('--' + name); if (i < 0 && needed) throw new Error('--' + name + ' is needed'); return i < 0 ? undefined : process.argv[i + 1] }
  const readme = opt('readme', false); const r = prepare({ site: path.resolve(opt('site')), version: opt('version'), out: path.resolve(opt('out')), readme: readme && path.resolve(readme) })
  console.log(`Files of the release:\n${r.assets.join('\n')}`)
}
module.exports = { prepare }
