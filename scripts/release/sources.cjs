'use strict'
// The corresponding source offered beside every release (GPL-3.0, section
// 6d): the exact commit, the pinned upstream interface it builds on, and the
// source of the Go modules and interface libraries that are linked in. The
// pinned upstream commit still has voice recordings that no ERIDION program
// uses and that may not be passed on; they are left out of its archive.
//
// Usage: node scripts/release/sources.cjs --version V --out DIR
const { execFileSync } = require('node:child_process')
const fs = require('node:fs')
const os = require('node:os')
const path = require('node:path')
const { npmPackages } = require('./third-party-notices.cjs')

const root = path.resolve(__dirname, '../..')
const REFERENCE = '06a69635623c5bfacff51785a33fbb5f09948c9d'
const run = (command, args, options = {}) => execFileSync(command, args, { cwd: root, stdio: ['ignore', 'pipe', 'inherit'], maxBuffer: 1 << 28, ...options })

function sources ({ version, out }) {
  if (run('git', ['status', '--porcelain']).toString().trim()) throw new Error('the source tree has uncommitted changes')
  const date = run('git', ['show', '-s', '--format=%cI', 'HEAD']).toString().trim()
  fs.mkdirSync(out, { recursive: true })
  const made = []
  const archive = (name, commit) => { const f = path.join(out, `eridion-${version}-${name}.tar.gz`); run('git', ['archive', '--format=tar.gz', `--prefix=eridion-${version}-${name}/`, '-o', f, commit, '--', '.', ':(exclude)game_voicelines']); made.push(f) }
  archive('source', 'HEAD'); archive('upstream-interface-source', REFERENCE)
  const work = fs.mkdtempSync(path.join(os.tmpdir(), 'eridion-sources-'))
  try {
    const name = `eridion-${version}-dependencies-source`; const folder = path.join(work, name)
    run('go', ['mod', 'vendor', '-o', path.join(folder, 'go/vendor')], { cwd: path.join(root, 'go') })
    for (const p of npmPackages()) fs.cpSync(p.dir, path.join(folder, 'node_modules', p.name), { recursive: true, dereference: true })
    fs.writeFileSync(path.join(folder, 'README.txt'), 'Source of the libraries in ERIDION ' + version + ', as fetched for its build.\ngo/vendor: Go modules (go/go.mod and go/go.sum name and verify them).\nnode_modules: libraries of the interface (package-lock.json names and verifies them).\nPut both into the matching folders of the ERIDION source to build without fetching them.\n')
    const f = path.join(out, name + '.tar.gz')
    run('tar', ['--sort=name', '--owner=0', '--group=0', '--numeric-owner', '--mtime=' + date, '-czf', f, name], { cwd: work }); made.push(f)
  } finally { fs.rmSync(work, { recursive: true, force: true }) }
  return made
}

if (require.main === module) {
  const opt = name => { const i = process.argv.indexOf('--' + name); if (i < 0) throw new Error('--' + name + ' is needed'); return process.argv[i + 1] }
  for (const f of sources({ version: opt('version'), out: path.resolve(opt('out')) })) console.log(path.basename(f), (fs.statSync(f).size / 1048576).toFixed(1) + ' MiB')
}
module.exports = { sources }
