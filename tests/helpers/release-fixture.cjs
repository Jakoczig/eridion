'use strict'
// Small synthetic release files with the records that scripts/release makes:
// both platforms, the source archives and the list of the whole assembly.
const crypto = require('node:crypto')
const fs = require('node:fs')
const path = require('node:path')

const REVISION = '0123456789abcdef0123456789abcdef01234567'
const REFERENCE = '06a69635623c5bfacff51785a33fbb5f09948c9d'
const PRODUCTION = 'as embedded in this revision'
const digest = data => crypto.createHash('sha256').update(data).digest('hex')
const NAMES = {
  windows: ['-windows-amd64.update.zip', '-windows-amd64-portable.zip', '-windows-amd64-setup.exe'],
  linux: ['-linux-amd64.update.zip', '-linux-amd64-portable.tar.gz', '-linux-amd64-installer.tar.gz'],
  source: ['-source.tar.gz', '-upstream-interface-source.tar.gz', '-dependencies-source.tar.gz']
}

function identity (os, version = '1.0.0-rc.3', revision = REVISION) {
  const [baseVersion, candidate] = version.split('-'); const short = revision.slice(0, 12)
  return { schema: 'eridion-build-identity/1', product: 'ERIDION', version: `${version}+${short}`, baseVersion, milestone: candidate || 'release', revision, shortRevision: short, sourceDate: '2026-12-22T00:00:00Z', target: { os, arch: 'amd64' }, executable: os === 'windows' ? 'eridion.exe' : 'eridion', artifact: `eridion-${version}-${short}-${os}-amd64`, ci: null }
}

// seal writes the lists of checksums again, as the workflow does after it has
// collected the files. A test that changes a file and does not seal again
// tests the lists; one that does tests the records.
function seal (dir) {
  const line = n => `${digest(fs.readFileSync(path.join(dir, n)))}  ${n}\n`
  const all = () => fs.readdirSync(dir).filter(n => !['SHA256SUMS', 'notes.md'].includes(n)).sort()
  for (const os of ['windows', 'linux']) {
    const record = `provenance-${os}.json`; if (!fs.existsSync(path.join(dir, record))) continue
    const names = JSON.parse(fs.readFileSync(path.join(dir, record), 'utf8')).subjects.map(s => s.name).filter(n => fs.existsSync(path.join(dir, n)))
    fs.writeFileSync(path.join(dir, 'SHA256SUMS-' + os), [...new Set(names), record].map(line).join(''))
  }
  fs.writeFileSync(path.join(dir, 'SHA256SUMS'), all().map(line).join(''))
}

function releaseFiles (dir, { version = '1.0.0-rc.3', trust = PRODUCTION, revision = REVISION } = {}) {
  const put = n => { const name = `eridion-${version}${n}`; const data = `synthetic ${name}`; fs.writeFileSync(path.join(dir, name), data); return { name, bytes: data.length, sha256: digest(data) } }
  for (const os of ['windows', 'linux']) {
    fs.writeFileSync(path.join(dir, `provenance-${os}.json`), JSON.stringify({ schema: 'eridion-provenance/1', version, identity: identity(os, version, revision), subjects: NAMES[os].map(put), source: { repository: 'https://github.com/Jakoczig/eridion', revision, frontendReference: REFERENCE }, authenticode: os === 'windows' ? 'unsigned' : 'not applicable', updateTrust: trust }))
  }
  NAMES.source.forEach(put)
  fs.writeFileSync(path.join(dir, 'notes.md'), '- First <b>note</b>\n- Second')
  seal(dir)
  return dir
}

// The README's list of downloads as it was until 1.0.0 was published: what it
// has to look like while there is nothing to download.
const UNPUBLISHED_README = `# ERIDION Terminal

## Downloads

<!-- downloads -->
**No version has been published yet.** 1.0.0 for Windows and Linux is being prepared ([state](docs/release/blockers.md)). Its files, checksums and source archives will be in this repository's [releases](https://github.com/Jakoczig/eridion/releases) and at <https://eridion.org/>, and nowhere else. The artifacts of workflow runs are test builds.
<!-- /downloads -->

## What it does
`

module.exports = { UNPUBLISHED_README, releaseFiles, seal, identity, digest, NAMES, REVISION, REFERENCE, PRODUCTION }
