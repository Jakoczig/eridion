'use strict'
// Builds one platform's release candidate from the checked-out commit: the
// identity, the two programs, and the files of scripts/release/assemble.cjs.
// The interface must be built before (npm run build:go-assets).
//
// Usage: node scripts/release/build.cjs --candidate N --out DIR [--test-trust]
//
// --test-trust makes programs for the update tests, which trust a synthetic
// repository instead of the production one; such files must never be offered.
const { execFileSync } = require('node:child_process')
const fs = require('node:fs')
const path = require('node:path')
const { generate, ldflags } = require('../build/go-build-identity.cjs')
const { build: versionResource } = require('../build/windows-version-resource.cjs')
const { assemble } = require('./assemble.cjs')

const root = path.resolve(__dirname, '../..')

function build ({ candidate, out, testTrust = false }) {
  if (!/^[1-9][0-9]{0,3}$/.test(String(candidate))) throw new Error('--candidate needs a number from 1')
  const windows = process.platform === 'win32'; const exe = windows ? '.exe' : ''
  const identity = generate({ root, milestone: 'rc.' + candidate, os: windows ? 'Windows' : 'Linux' })
  const bin = path.join(root, 'go/bin', testTrust ? 'release-test' : 'release'); fs.mkdirSync(bin, { recursive: true })
  if (windows) {
    fs.writeFileSync(path.join(root, 'go/cmd/daedalus/rsrc_windows_amd64.syso'), versionResource(identity.version, undefined, { original: 'eridion.exe' }))
    fs.writeFileSync(path.join(root, 'go/cmd/eridion-launcher/rsrc_windows_amd64.syso'), versionResource(identity.version, undefined, { description: 'ERIDION launcher', original: 'ERIDION.exe' }))
  }
  const go = (output, target, { cgo, plain } = {}) => {
    const file = path.join(bin, output + exe)
    execFileSync('go', ['build', '-trimpath', '-buildvcs=true', ...(testTrust && !plain ? ['-tags', 'updatetest'] : []), '-ldflags', plain ? '-s -w' : ldflags(identity) + ' -s -w', '-o', file, target], { cwd: path.join(root, 'go'), env: { ...process.env, CGO_ENABLED: cgo ? '1' : '0' }, stdio: 'inherit' })
    return file
  }
  const app = go('eridion', './cmd/daedalus', { cgo: true })
  const launcher = go('eridion-launcher', './cmd/eridion-launcher')
  const releaseTool = go('eridion-release', './cmd/eridion-release', { plain: true })
  return { identity, app, launcher, releaseTool, ...assemble({ identity, app, launcher, releaseTool, out: path.resolve(out), testTrust }) }
}

if (require.main === module) {
  const opt = name => { const i = process.argv.indexOf('--' + name); return i > 0 ? process.argv[i + 1] : undefined }
  if (!opt('out')) throw new Error('--out is needed')
  const made = build({ candidate: opt('candidate'), out: opt('out'), testTrust: process.argv.includes('--test-trust') })
  if (process.env.GITHUB_OUTPUT) fs.appendFileSync(process.env.GITHUB_OUTPUT, `version=${made.identity.version.split('+')[0]}\nrevision=${made.identity.revision}\n`)
  console.log(made.identity.version)
}
module.exports = { build }
