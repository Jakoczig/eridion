'use strict'
// Assembles one platform's release files from two built programs:
//
//   eridion-<version>-<os>-amd64.update.zip       for ERIDION's updater
//   eridion-<version>-windows-amd64-setup.exe     Windows installer
//   eridion-<version>-linux-amd64-installer.tar.gz
//   eridion-<version>-<os>-amd64-portable.zip|.tar.gz
//   provenance-<os>.json, SHA256SUMS-<os>
//
// The programs themselves say what they are; every mismatch with the build
// identity stops the assembly. Nothing here signs or publishes. With
// ERIDION_SIGN_COMMAND the Windows files are signed (Authenticode) by the
// maintainer's own command before they are packed (docs/release/authenticode.md).
//
// Usage: node scripts/release/assemble.cjs --identity FILE --app FILE
//          --launcher FILE --release-tool FILE --out DIR [--test-trust]
const { execFileSync, spawnSync } = require('node:child_process')
const crypto = require('node:crypto')
const fs = require('node:fs')
const os = require('node:os')
const path = require('node:path')
const { validateIdentity } = require('../build/go-build-identity.cjs')
const { numericVersion } = require('../build/windows-version-resource.cjs')
const { notices } = require('./third-party-notices.cjs')

const root = path.resolve(__dirname, '../..')
// Names that only builds for tests contain.
const TEST_TRUST = 'ERIDION_UPDATE_TEST_ROOT'
const DEBUG_PORT = 'ERIDION_NATIVE_PROBE_PORT'

const publicVersion = id => id.version.split('+')[0]
const stem = id => `eridion-${publicVersion(id)}-${id.target.os}-amd64`
const sha256 = file => crypto.createHash('sha256').update(fs.readFileSync(file)).digest('hex')

// numericOf: the four numbers Windows compares; a candidate's number is last.
function numericOf (id) {
  const candidate = /-rc\.(\d+)/.exec(id.version)
  return [...id.baseVersion.split('.').map(Number), candidate ? Number(candidate[1]) : 0].join('.')
}

function checkProgram (file, id, testTrust) {
  const reported = JSON.parse(execFileSync(file, ['--build-info'], { encoding: 'utf8', timeout: 60000 }))
  for (const k of ['version', 'revision', 'milestone', 'sourceDate']) if (reported[k] !== id[k]) throw new Error(`${path.basename(file)} reports another ${k}: ${reported[k]}`)
  if (reported.target.os !== id.target.os || reported.target.arch !== 'amd64') throw new Error(`${path.basename(file)} is for another system`)
  if (!reported.vcs || reported.vcs.revision !== id.revision || reported.vcs.modified !== false) throw new Error(`${path.basename(file)} was not built from the clean revision`)
  const bytes = fs.readFileSync(file)
  if (bytes.includes(DEBUG_PORT)) throw new Error(`${path.basename(file)} has a debugging port`)
  if (bytes.includes(TEST_TRUST) !== !!testTrust) throw new Error(testTrust ? 'not a test build' : `${path.basename(file)} trusts test keys`)
}

function sign (file) {
  const command = process.env.ERIDION_SIGN_COMMAND
  if (!command) return false
  const r = spawnSync(command.replaceAll('%1', file), { shell: true, stdio: 'inherit' })
  if (r.status !== 0) throw new Error('signing failed: ' + path.basename(file))
  return true
}

function copyText (from, to, values) {
  let text = fs.readFileSync(path.join(root, from), 'utf8')
  for (const [k, v] of Object.entries(values)) text = text.replaceAll('@' + k + '@', v)
  fs.writeFileSync(to, text)
}

const tar = (args, cwd) => execFileSync('tar', args, { cwd, stdio: 'inherit' })
// The same input gives the same archive, whoever builds it (GNU tar).
const reproducible = id => ['--sort=name', '--owner=0', '--group=0', '--numeric-owner', '--mtime=' + id.sourceDate]

// Windows' zip and NSIS store file times: all are the commit's, so that a
// second build of the same programs gives the same files.
function sameTimes (dir, id) {
  const at = new Date(id.sourceDate)
  for (const e of fs.readdirSync(dir, { recursive: true, withFileTypes: true })) fs.utimesSync(path.join(e.parentPath, e.name), at, at)
  fs.utimesSync(dir, at, at)
}

function assemble ({ identity, app, launcher, releaseTool, out, testTrust, makensis = process.env.MAKENSIS || 'makensis' }) {
  const id = validateIdentity(identity)
  const windows = id.target.os === 'windows'
  const version = publicVersion(id)
  if (!/^\d+\.\d+\.\d+(-rc\.\d+)?$/.test(version)) throw new Error('only release candidates and releases can be assembled: ' + version)
  checkProgram(app, id, testTrust); checkProgram(launcher, id, testTrust)
  fs.mkdirSync(out, { recursive: true })
  if (fs.readdirSync(out).length) throw new Error('the output folder is not empty')
  const work = fs.mkdtempSync(path.join(os.tmpdir(), 'eridion-assemble-'))
  const names = { app: windows ? 'eridion.exe' : 'eridion', launcher: windows ? 'ERIDION.exe' : 'eridion-launcher' }
  const files = []
  const file = suffix => { const f = path.join(out, stem(id) + suffix); files.push(f); return f }
  try {
    // ---- The application folder: the content of the update package and of
    // the installers.
    const folder = path.join(work, 'payload'); fs.mkdirSync(path.join(folder, 'launcher'), { recursive: true })
    fs.copyFileSync(app, path.join(folder, names.app)); fs.copyFileSync(launcher, path.join(folder, 'launcher', names.launcher))
    if (!windows) for (const f of [path.join(folder, names.app), path.join(folder, 'launcher', names.launcher)]) fs.chmodSync(f, 0o755)
    const signed = windows && [path.join(folder, names.app), path.join(folder, 'launcher', names.launcher)].map(sign).every(Boolean)
    fs.writeFileSync(path.join(folder, 'BUILD-IDENTITY.json'), JSON.stringify(id, null, 2) + '\n')
    fs.copyFileSync(path.join(root, 'LICENSE'), path.join(folder, 'LICENSE.txt'))
    fs.writeFileSync(path.join(folder, 'THIRD-PARTY-NOTICES.txt'), notices(id.target.os))
    copyText('resources/release/README-installed.txt', path.join(folder, 'README.txt'), { VERSION: version })
    if (!windows) fs.copyFileSync(path.join(root, 'resources/branding/eridion-app-icon.png'), path.join(folder, 'eridion.png'))
    execFileSync(releaseTool, ['pack', '--folder', folder, '--version', version, '--revision', id.revision, '--os', id.target.os, '--out', file('.update.zip')], { stdio: 'inherit' })

    // ---- Portable: the same program without the launcher.
    const portable = path.join(work, 'portable'); const inside = path.join(portable, 'ERIDION ' + version); fs.mkdirSync(inside, { recursive: true })
    for (const n of [names.app, 'BUILD-IDENTITY.json', 'LICENSE.txt', 'THIRD-PARTY-NOTICES.txt']) fs.copyFileSync(path.join(folder, n), path.join(inside, n))
    copyText('resources/release/README-portable.txt', path.join(inside, 'README.txt'), { VERSION: version, PROGRAM: names.app })
    sameTimes(folder, id); sameTimes(portable, id)
    if (windows) {
      execFileSync('powershell.exe', ['-NoProfile', '-Command', `Compress-Archive -Path '${inside}' -DestinationPath '${file('-portable.zip')}'`], { stdio: 'inherit' })
    } else {
      fs.chmodSync(path.join(inside, names.app), 0o755)
      tar([...reproducible(id), '-czf', file('-portable.tar.gz'), 'ERIDION ' + version], portable)
    }

    // ---- Installers.
    if (windows) {
      const added = path.join(root, 'resources/installer/windows/MicrosoftEdgeWebview2Setup.exe'); fs.utimesSync(added, new Date(id.sourceDate), new Date(id.sourceDate))
      const notice = path.join(work, 'notice.txt'); fs.writeFileSync(notice, fs.readFileSync(path.join(root, 'resources/installer/notice.txt'), 'utf8').replace(/\r?\n/g, '\r\n'))
      const defines = { VERSION: version, NUMERIC: numericOf(id), PAYLOAD: folder, NOTICE: notice, OUTPUT: file('-setup.exe') }
      if (process.env.ERIDION_SIGN_COMMAND) defines.SIGN = process.env.ERIDION_SIGN_COMMAND
      execFileSync(makensis, ['-V2', '-INPUTCHARSET', 'UTF8', ...Object.entries(defines).map(([k, v]) => `-D${k}=${v}`), 'eridion.nsi'], { cwd: path.join(root, 'resources/installer/windows'), stdio: 'inherit' })
    } else {
      const name = `eridion-${version}-installer`
      const installer = path.join(work, name); fs.mkdirSync(installer)
      fs.renameSync(folder, path.join(installer, 'payload'))
      for (const n of ['install.sh', 'eridion.apparmor']) fs.copyFileSync(path.join(root, 'resources/installer/linux', n), path.join(installer, n))
      fs.copyFileSync(path.join(root, 'resources/installer/notice.txt'), path.join(installer, 'notice.txt'))
      fs.chmodSync(path.join(installer, 'install.sh'), 0o755)
      tar([...reproducible(id), '-czf', file('-installer.tar.gz'), name], work)
    }

    // ---- What was made, from what, by what.
    const text = (command, args) => { try { return execFileSync(command, args, { encoding: 'utf8', cwd: path.join(root, 'go') }).trim().split('\n')[0] } catch { return 'unknown' } }
    const provenance = {
      schema: 'eridion-provenance/1',
      version,
      identity: id,
      subjects: files.map(f => ({ name: path.basename(f), bytes: fs.statSync(f).size, sha256: sha256(f) })),
      source: { repository: 'https://github.com/Jakoczig/eridion', revision: id.revision, frontendReference: '06a69635623c5bfacff51785a33fbb5f09948c9d' },
      builder: {
        workflow: process.env.GITHUB_WORKFLOW_REF || 'local',
        run: process.env.GITHUB_RUN_ID ? `${process.env.GITHUB_SERVER_URL}/${process.env.GITHUB_REPOSITORY}/actions/runs/${process.env.GITHUB_RUN_ID}` : 'local',
        image: process.env.ImageOS ? `${process.env.ImageOS} ${process.env.ImageVersion}` : os.platform(),
        go: text('go', ['version']),
        node: process.version,
        nsis: windows ? text(makensis, ['-VERSION']) : undefined
      },
      materials: ['go/go.sum', 'package-lock.json', 'upstream-sources.lock.json'].map(f => ({ name: f, sha256: sha256(path.join(root, f)) })),
      authenticode: windows ? (signed ? 'signed by the maintainer\'s command' : 'unsigned') : 'not applicable',
      updateTrust: testTrust ? 'test repository only' : 'as embedded in this revision',
      note: 'This record is not a signature. It says how the files were made; the signed update metadata says which files are released.'
    }
    const record = path.join(out, `provenance-${id.target.os}.json`)
    fs.writeFileSync(record, JSON.stringify(provenance, null, 2) + '\n')
    fs.writeFileSync(path.join(out, 'SHA256SUMS-' + id.target.os), [...files, record].map(f => `${sha256(f)}  ${path.basename(f)}\n`).join(''))
    return { files, provenance }
  } finally {
    fs.rmSync(work, { recursive: true, force: true })
  }
}

if (require.main === module) {
  const opt = name => { const i = process.argv.indexOf('--' + name); return i > 0 ? process.argv[i + 1] : undefined }
  for (const n of ['identity', 'app', 'launcher', 'release-tool', 'out']) if (!opt(n)) throw new Error('--' + n + ' is needed')
  const { files } = assemble({ identity: JSON.parse(fs.readFileSync(opt('identity'), 'utf8')), app: path.resolve(opt('app')), launcher: path.resolve(opt('launcher')), releaseTool: path.resolve(opt('release-tool')), out: path.resolve(opt('out')), testTrust: process.argv.includes('--test-trust') })
  for (const f of files) console.log(path.basename(f), (fs.statSync(f).size / 1048576).toFixed(1) + ' MiB')
}
module.exports = { assemble, checkProgram, numericOf, publicVersion, stem, numericVersion, TEST_TRUST }
