const fs = require('node:fs/promises')
const path = require('node:path')
const { execFileSync } = require('node:child_process')
const { exportAssets } = require('./export-go-assets.cjs')

const pin = '06a69635623c5bfacff51785a33fbb5f09948c9d'
const root = path.resolve(__dirname, '../..')
const run = (name, args, cwd) => execFileSync(name, args, { cwd, stdio: 'inherit' })
function npm (args, cwd) {
  if (process.env.npm_execpath) return run(process.execPath, [process.env.npm_execpath, ...args], cwd)
  if (process.platform === 'win32') return run('cmd.exe', ['/d', '/c', 'npm', ...args], cwd)
  return run('npm', args, cwd)
}

async function main () {
  const stagingRoot = path.join(root, 'temp')
  await fs.mkdir(stagingRoot, { recursive: true })
  const stage = await fs.mkdtemp(path.join(stagingRoot, 'eridion-g4a-'))
  const original = path.join(stage, 'original')
  const archive = path.join(stage, 'original.tar')
  const overlay = path.join(stage, 'overlay')
  await fs.mkdir(original)
  run('git', ['archive', '--output=' + archive, pin], root)
  run('tar', ['-xf', archive, '-C', original], root)
  const socket = path.join(original, 'src/client/lib/socket.js')
  const text = await fs.readFile(socket, 'utf8')
  const start = 'socket = new WebSocket(\'ws://\' + window.location.host)'
  if (text.split(start).length !== 2) throw Error('Pinned socket entry point changed')
  await fs.writeFile(socket, text.replace('function connect (', 'let authenticating = false\nasync function connect (').replace(start, `
  if (authenticating) return
  authenticating = true
  try {
    const session = await fetch('/auth/session', { method: 'POST' })
    if (!session.ok) throw Error('Session unavailable')
    const url = new URL('/', window.location.href)
    url.protocol = window.location.protocol === 'https:' ? 'wss:' : 'ws:'
    url.searchParams.set('compat', 'g4a')
    socket = new WebSocket(url)
  } catch (err) {
    socketDebugMessage('Session unavailable', err.message)
    setTimeout(() => connect(socketState, setSocketState), 5000)
    return
  } finally {
    authenticating = false
  }`))
  const systemPage = path.join(original, 'src/client/pages/exploration/system.js')
  const systemSource = await fs.readFile(systemPage, 'utf8')
  const refreshCondition = "if (event.name === 'preferences') {"
  if (systemSource.split(refreshCondition).length !== 2) throw Error('Pinned survey refresh entry point changed')
  await fs.writeFile(systemPage, systemSource.replace(refreshCondition, "if (event.name === 'preferences' || event.name === 'g4aSurveyChanged') {"))
  npm(['ci', '--ignore-scripts', '--prefer-offline', '--no-audit', '--loglevel=error'], original)
  npm(['run', 'build:client'], original)
  // The G3L launcher stays available for secure account/pairing management.
  // Keep each export's hashed JS/CSS assets. Original dashboard pages win.
  await fs.cp(path.join(root, 'build/client'), overlay, { recursive: true })
  for (const entry of await fs.readdir(path.join(original, 'build/client'))) {
    if (entry === 'launcher' || entry === 'launcher.html') continue
    await fs.cp(path.join(original, 'build/client', entry), path.join(overlay, entry), { recursive: true, force: true })
  }
  await exportAssets({ sourceDir: overlay, destinationDir: path.join(root, 'go/internal/frontend/dist') })
  const revision = execFileSync('git', ['rev-parse', 'HEAD'], { cwd: root, encoding: 'utf8' }).trim()
  const sourceDate = execFileSync('git', ['show', '-s', '--format=%cI', 'HEAD'], { cwd: root, encoding: 'utf8' }).trim()
  const info = 'github.com/Jakoczig/eridion/go/internal/buildinfo'
  const flags = ['-X main.compatibilityTrial=g4a', '-X ' + info + '.Milestone=g4a', '-X ' + info + '.Revision=' + revision, '-X ' + info + '.Version=2.2.0-g4a+' + revision.slice(0, 12), '-X ' + info + '.SourceDate=' + sourceDate]
  run('go', ['-C', 'go', 'build', '-ldflags=' + flags.join(' '), '-o', 'bin/eridion-g4a.exe', './cmd/daedalus'], root)
  console.log('Unsigned Windows compatibility trial: go/bin/eridion-g4a.exe')
}
main().catch(err => { console.error(err.message); process.exitCode = 1 })
