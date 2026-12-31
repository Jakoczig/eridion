const fs = require('node:fs/promises')
const path = require('node:path')
const { execFileSync } = require('node:child_process')
const { routePage, orbitalPage, miningDashboard, miningStatusPage } = require('./g4c-view-patches.cjs')
const { stagePages, overlayExports } = require('./g4d-stage.cjs')
const { stageLandingPad } = require('./g4f-landing-stage.cjs')
const { stageFieldIntegrations } = require('./g4f-stage.cjs')
const { stageGalaxy } = require('./g4e-stage.cjs')
const { stageBioSurface } = require('./g4g-bio-surface.cjs')
const { stageFlightSwitch } = require('./g4e-flight-stage.cjs')
const { stageBranding } = require('./g4h-branding-stage.cjs')
const { stageEmblem } = require('./g4i-emblem-stage.cjs')
const { stageBioValue } = require('./g4h-bio-value-stage.cjs')
const { stageG4I } = require('./g4i-stage.cjs')
const { stageDisplay } = require('./g4j-display-stage.cjs')
const { stageCorrectedFiles } = require('./corrected-files.cjs')
const { exportAssets } = require('./export-go-assets.cjs')
const { patch } = require('./lib/anchored-patch.cjs')

const pin = '06a69635623c5bfacff51785a33fbb5f09948c9d'
const root = path.resolve(__dirname, '../..')
const run = (name, args, cwd) => execFileSync(name, args, { cwd, stdio: 'inherit' })
function npm (args, cwd) {
  if (process.env.npm_execpath) return run(process.execPath, [process.env.npm_execpath, ...args], cwd)
  if (process.platform === 'win32') return run('cmd.exe', ['/d', '/c', 'npm', ...args], cwd)
  return run('npm', args, cwd)
}

async function main () {
  const stagingRoot = process.env.ERIDION_BUILD_STAGING
    ? path.resolve(process.env.ERIDION_BUILD_STAGING)
    : path.join(root, 'temp')
  await fs.mkdir(stagingRoot, { recursive: true })
  const stage = await fs.mkdtemp(path.join(stagingRoot, 'eridion-g4a-'))
  const original = path.join(stage, 'original')
  const archive = path.join(stage, 'original.tar')
  const overlay = path.join(stage, 'overlay')
  await fs.mkdir(original)
  run('git', ['archive', '--output=' + archive, pin], root)
  const sourceArchive = await fs.open(archive, 'r')
  try {
    // Git for Windows can put GNU tar first. A drive-qualified archive name
    // would be treated as a remote host; stdin works with GNU tar and bsdtar.
    execFileSync('tar', ['-xf', '-'], { cwd: original, stdio: [sourceArchive.fd, 'inherit', 'inherit'] })
  } finally {
    await sourceArchive.close()
  }
  await fs.unlink(archive)
  await stageCorrectedFiles(original)
  // The log page's markup escapes journal text (23 December, security review).
  const format = path.join(original, 'src/client/lib/format.js')
  if ((await fs.readFile(format, 'utf8')).split('function objectToHtml (').length !== 2) throw Error('Pinned log formatter changed')
  await fs.copyFile(path.join(root, 'src/client/lib/format.js'), format)
  // Video is an approved removal from the canonical dashboard.
  const navigation = path.join(original, 'src/client/lib/navigation-items.js')
  const navSource = await fs.readFile(navigation, 'utf8')
  const videoLink = /[ \t]*\{\s*name: 'Video',\s*icon: 'sound',\s*url: '\/media\/video'\s*\},\r?\n/
  if (!videoLink.test(navSource)) throw Error('Pinned Video navigation entry changed')
  await fs.writeFile(navigation, navSource.replace(videoLink, ''))
  const css = path.join(original, 'src/client/css/main.css')
  const cssSource = await fs.readFile(css, 'utf8')
  const videoStyle = '@import "panels/video-panel.css";'
  if (!cssSource.includes(videoStyle)) throw Error('Pinned Video stylesheet import changed')
  await fs.writeFile(css, cssSource.replace(videoStyle, ''))
  await fs.unlink(path.join(original, 'src/client/css/panels/video-panel.css'))
  await fs.unlink(path.join(original, 'src/client/pages/media/video.js'))
  // The original developer pages (/test, /test/status, /test/codex) are not
  // gameplay destinations; they stay out of the canonical executable and its
  // LAN listener (G4G audit AUD-08). The legacy Node build keeps them.
  const developerPages = path.join(original, 'src/client/pages/test')
  for (const page of ['index.js', 'status.js', 'codex.js']) await fs.access(path.join(developerPages, page))
  await fs.rm(developerPages, { recursive: true })
  const socket = path.join(original, 'src/client/lib/socket.js')
  await fs.copyFile(path.join(__dirname, 'g4b-engineering.js'), path.join(path.dirname(socket), 'g4b-engineering.js'))
  await fs.copyFile(path.join(__dirname, 'g4b-wishlist.js'), path.join(path.dirname(socket), 'g4b-wishlist.js'))
  await fs.copyFile(path.join(__dirname, 'g4b-route.js'), path.join(path.dirname(socket), 'g4b-route.js'))
  const { modules: drives } = require('./g4c-fsd-stock.json')
  await fs.writeFile(path.join(path.dirname(socket), 'g4b-fsd-reference.json'), JSON.stringify(drives))
  const text = await fs.readFile(socket, 'utf8')
  const start = 'socket = new WebSocket(\'ws://\' + window.location.host)'
  if (text.split(start).length !== 2) throw Error('Pinned socket entry point changed')
  const decode = '({ requestId, name, message } = JSON.parse(event.data))'
  if (text.split(decode).length !== 2) throw Error('Pinned socket decode entry point changed')
  const transport = text.replace('function sendEvent (', 'function sendRPC (').replace('socket.onclose = (e) => {', 'socket.onclose = (e) => {\n    resetWishlist()\n    if (isEngineering()) window.location.reload()').replace(decode, `const envelope = JSON.parse(event.data)
      if (envelope.name === 'getSystem' && envelope.message?.g4bOrbitalInput) {
        const input = envelope.message
        envelope.message = { ...input, ...new SystemMap(input) }
        event = new MessageEvent('message', { data: JSON.stringify(envelope) })
      }
      if (envelope.message?.g4bEngineering && Object.hasOwn(engineeringContracts, envelope.name)) {
        envelope.message = engineeringContracts[envelope.name](envelope.message.data)
        event = new MessageEvent('message', { data: JSON.stringify(envelope) })
      }
      if (envelope.name === 'getExplorationSystem' && envelope.message?.bodies) {
        envelope.message.bodies = estimateBodies(envelope.message.bodies)
        event = new MessageEvent('message', { data: JSON.stringify(envelope) })
      }
      if (envelope.name === 'getExplorationRoute' && envelope.message?.route) {
        envelope.message = estimateRoute(envelope.message)
        event = new MessageEvent('message', { data: JSON.stringify(envelope) })
      }
      if (envelope.name === 'getExplorationInventory' && envelope.message?.g4bInventoryBodies) {
        envelope.message = explorationInventory(envelope.message.g4bInventoryBodies)
        event = new MessageEvent('message', { data: JSON.stringify(envelope) })
      }
      ;({ requestId, name, message } = envelope)`)
  await fs.writeFile(socket, "import SystemMap from '../../service/lib/system-map'\nimport { engineeringContracts } from './g4b-engineering'\nimport { hydrateWishlist, refreshWishlist, resetWishlist, setWishlistTransport } from './g4b-wishlist'\nimport { estimateBodies, estimateRoute, explorationInventory } from './g4b-route'\n" + transport.replace('function connect (', 'let authenticating = false\nasync function connect (').replace(start, `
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
  }`) + `
const isEngineering = () => typeof window !== 'undefined' && /^\\/eng\\/(wishlist|material-planner)/.test(window.location.pathname)
function sendEvent (name, message, timeout) {
  if (name !== 'getShipStatus' || !isEngineering()) return sendRPC(name, message, timeout)
  return Promise.all([sendRPC(name, message, timeout), hydrateWishlist(socket, sendRPC)])
    .then(([ship, shipId]) => ({ ...ship, shipId }))
}
setWishlistTransport(sendRPC)
if (typeof window !== 'undefined') window.setInterval(() => {
  if (isEngineering() && !document.hidden) refreshWishlist(socket)
}, 2000)
`)
  await stageFlightSwitch(socket)
  await stageBranding(original)
  await stageEmblem(original)
  for (const file of ['src/client/lib/wishlist.js', 'src/client/pages/eng/wishlist.js']) {
    const target = path.join(original, file)
    const source = await fs.readFile(target, 'utf8')
    await fs.writeFile(target, "import { wishlistStorage } from 'lib/g4b-wishlist'\n" + source.replaceAll('window.localStorage', 'wishlistStorage'))
  }
  const wishlistPage = path.join(original, 'src/client/pages/eng/wishlist.js')
  let wishlistSource = (await fs.readFile(wishlistPage, 'utf8')).replaceAll('\r\n', '\n')
  const persist = 'if (!shipId) return\n    setWishlist(shipId, wishlist)'
  if (wishlistSource.split(persist).length !== 2) throw Error('Pinned wishlist persistence hook changed')
  wishlistSource = wishlistSource.replace(persist, 'if (!shipId || !wishlistEdited.current) return\n    wishlistEdited.current = false\n    setWishlist(shipId, wishlist)')
  const effect = '  // Persist full wishlist whenever it changes'
  wishlistSource = wishlistSource.replace(effect, '  const wishlistEdited = useRef(false)\n\n' + effect)
  for (const mutation of ['(slot, newGoal)', '(item)', '(id)', '(id, changes)']) {
    const handler = 'useCallback(' + mutation + ' => {'
    if (wishlistSource.split(handler).length !== 2) throw Error('Pinned wishlist edit hook changed: ' + mutation)
    wishlistSource = wishlistSource.replace(handler, handler + '\n    wishlistEdited.current = true')
  }
  await fs.writeFile(wishlistPage, wishlistSource)
  const refreshCondition = "if (event.name === 'preferences') {"
  for (const [file, events] of [
    ['system.js', ['g4aSurveyChanged']]
  ]) {
    const page = path.join(original, 'src/client/pages/exploration', file)
    const source = await fs.readFile(page, 'utf8')
    if (source.split(refreshCondition).length !== 2) throw Error('Pinned refresh entry point changed: ' + file)
    const conditions = ['preferences', ...events].map(event => 'event.name === ' + JSON.stringify(event))
    await fs.writeFile(page, source.replace(refreshCondition, 'if (' + conditions.join(' || ') + ') {'))
  }
  for (const [file, applyView] of [
    ['pages/exploration/route.js', routePage],
    ['pages/nav/list.js', source => orbitalPage(source, false)],
    ['pages/nav/map.js', source => orbitalPage(source, true)],
    ['pages/mining/status.js', miningStatusPage],
    ['components/panels/mining/mining-status/index.js', miningDashboard]
  ]) {
    const target = path.join(original, 'src/client', file)
    await fs.writeFile(target, applyView((await fs.readFile(target, 'utf8')).replaceAll('\r\n', '\n')))
  }
  const mapObject = path.join(original, 'src/client/components/panels/nav/system-map/system-map-object.js')
  const ringPage = path.join(original, 'src/client/pages/mining/rings.js')
  const ringSource = await fs.readFile(ringPage, 'utf8')
  const ringRead = "setMiningStatus(await sendEvent('getMiningStatus'))"
  if (ringSource.split(ringRead).length !== 2) throw Error('Pinned ring read changed')
  await fs.writeFile(ringPage, ringSource.replace(ringRead, "setMiningStatus(await sendEvent('getMiningRings'))")
    .replace(/useEffect\(\(\) => eventListener\('miningStateChange',[\s\S]*?\}\), \[\]\)/, `useEffect(() => eventListener('newLogEntry', async (log) => {
    if (['Scan', 'SAASignalsFound', 'Location', 'FSDJump'].includes(log.event)) setMiningStatus(await sendEvent('getMiningRings'))
  }), [])`))
  const mapSource = await fs.readFile(mapObject, 'utf8')
  const distance = '`$' + '{systemObject.distanceToArrival.toFixed(0)} Ls`'
  if (mapSource.split(distance).length !== 3) throw Error('Pinned map distance entry points changed')
  await fs.writeFile(mapObject, mapSource.replaceAll(distance, `(Number.isFinite(systemObject.distanceToArrival) ? ${distance} : '')`))
  const inspector = path.join(original, 'src/client/components/panels/nav/navigation-inspector-panel.js')
  const inspectorSource = await fs.readFile(inspector, 'utf8')
  const mass = 'systemObject.solarMasses.toFixed(2)'
  if (inspectorSource.split(mass).length !== 2) throw Error('Pinned orbital inspector changed')
  await fs.writeFile(inspector, patch(inspectorSource, 'orbital inspector', [
    [mass, "systemObject.solarMasses?.toFixed(2) ?? '—'"],
    ['>No Atmosphere</p>', ">{systemObject.atmosphereType || 'Unknown'}</p>"]
  ]))
  const explorationSystem = path.join(original, 'src/client/pages/exploration/system.js')
  const systemSource = (await fs.readFile(explorationSystem, 'utf8')).replaceAll('\r\n', '\n')
  // Both pinned bio-signal tests keep their original '> 0' semantics: an
  // explicit zero shows neither the plant indicator nor a count (AUD-09).
  await fs.writeFile(explorationSystem, patch(systemSource, 'exploration system', [
    ['{species.reward.toLocaleString()} Cr', "{Number.isFinite(species.reward) ? species.reward.toLocaleString() + ' Cr' : '—'}"],
    ["{species.isConfirmed ? '100' : species.probability}%", "{species.isScanned ? 'Analysed' : species.isConfirmed ? (Number.isFinite(species.samples) ? species.samples + ' / 3' : 'Observed') : species.evidenceState === 'possible' ? 'Plausible' : 'Uncertain'}"],
    ['if (sp.reward >= minBioValue)', 'if (sp.isConfirmed && sp.reward >= minBioValue)'],
    ['{body.bioSignals > 0', '{body.bioSignals > 0', 2],
    ["<span className='text-success'>{body.bioSignals}</span>", "<span className='text-success' title={body.bioSignalSource || 'Journal'}>{body.bioSignals}{body.bioSignalSource ? ' · ' + body.bioSignalSource : ''}</span>"],
    ['event.name === "g4aSurveyChanged"', "['g4aSurveyChanged', 'g4cRouteEnriched'].includes(event.name)"]
  ]))
  const biology = path.join(original, 'src/client/pages/exploration/biologicals.js')
  const inventoryPage = path.join(original, 'src/client/pages/exploration/inventory.js')
  let inventorySource = await fs.readFile(inventoryPage, 'utf8')
  for (const [source, replacement] of [
    ['system.unsoldValue.toLocaleString()', "system.unsoldValue?.toLocaleString() ?? '—'"],
    ['totals.unsoldValue.toLocaleString()', "totals.unsoldValue?.toLocaleString() ?? '—'"],
    ['totals.unsoldExplorationValue.toLocaleString()', "totals.unsoldExplorationValue?.toLocaleString() ?? '—'"]
  ]) {
    if (inventorySource.split(source).length !== 2) throw Error('Pinned inventory amount changed: ' + source)
    inventorySource = inventorySource.replace(source, replacement)
  }
  inventorySource = patch(inventorySource, 'inventory sale state', [
    ["<span className='text-primary'>Unsold</span>", "<span className='text-primary'>{organic.g4bSaleEvidence ? 'Unconfirmed' : 'Unsold'}</span>", 2],
    ["<span className='text-primary'>Unsold</span>", "<span className='text-primary'>{body.g4bSaleEvidence ? 'Unconfirmed' : 'Unsold'}</span>"]
  ])
  await fs.writeFile(inventoryPage, inventorySource)
  const bioSource = (await fs.readFile(biology, 'utf8')).replaceAll('\r\n', '\n')
  const spacingStart = bioSource.indexOf('  if (isScanned && player?.lat && planetRadius && bio.scanPositions?.length > 0) {')
  const spacingEnd = bioSource.indexOf('\n\n  let entryClass', spacingStart)
  if (spacingStart < 0 || spacingEnd < 0) throw Error('Pinned BioScan distance entry point changed')
  const spacing = bioSource.slice(spacingStart, spacingEnd)
  await fs.writeFile(biology, patch(stageBioSurface(bioSource), 'biologicals', [
    ['if (!player?.lat || !planetRadius) return null', 'if (!Number.isFinite(rawPlayer?.lat) || !Number.isFinite(rawPlayer?.lon) || !Number.isFinite(player?.lat) || !Number.isFinite(player?.lon) || !planetRadius) return null'],
    ['<BioRadarMap\n', '<BioRadarMap key={data.systemAddress + ":" + data.bodyId}\n'],
    ['const ringStep = maxRange > 2000 ? 1000 : maxRange > 500 ? 250 : maxRange > 200 ? 100 : 50', 'const ringStep = Math.max(maxRange > 2000 ? 1000 : maxRange > 500 ? 250 : maxRange > 200 ? 100 : 50, Math.ceil(maxRange / 12 / 50) * 50)'],
    ['const lonD = t.lon - c.lon', 'const lonD = (t.lon - c.lon + 540) % 360 - 180'],
    ['c.lon += lonD * k', 'c.lon = (c.lon + lonD * k + 540) % 360 - 180'],
    ['dist + org.colonyDistance', 'dist + (org.colonyDistance || 0)'],
    ['org.colonyDistance * 1.5', '(org.colonyDistance || 0) * 1.5'],
    ['org => !org.isComplete', 'org => !org.isComplete && Number.isFinite(org.colonyDistance)'],
    // G4I: highest credit value first, unknown values last; ties by name and
    // then scanned before predicted, so the order never depends on arrival.
    ['  // Split into valuable / non-valuable for sectioned display', `  const g4iBioValue = bio => typeof bio.reward === 'number' && Number.isFinite(bio.reward) ? bio.reward : null
  combinedBios.sort((a, b) => {
    const va = g4iBioValue(a)
    const vb = g4iBioValue(b)
    if (va !== vb) {
      if (va == null) return 1
      if (vb == null) return -1
      return vb - va
    }
    const name = bio => [bio.genus, bio.species, bio.variant ?? '', bio.source === 'scanned' ? 0 : 1].join(' | ')
    return name(a) < name(b) ? -1 : name(a) > name(b) ? 1 : 0
  })

  // Split into valuable / non-valuable for sectioned display`],
    ['isFiltered, player, planetRadius, isFirstFootfall', 'isFiltered, isFirstFootfall'],
    [spacing, `  if (isScanned && Number.isFinite(bio.g4bNearestScanDistance) && Number.isFinite(bio.g4bDistanceRemaining)) {
    nearestScanDist = bio.g4bNearestScanDistance
    distanceRemaining = bio.g4bDistanceRemaining
    isInsideExclusion = distanceRemaining > 0
  }`]
  ]))
  // Each press names the snapshot this display rendered, so the host can
  // refuse it if that media session is no longer current (G4G re-audit M1).
  const music = path.join(original, 'src/client/pages/media/music.js')
  await fs.writeFile(music, patch((await fs.readFile(music, 'utf8')).replaceAll('\r\n', '\n'), 'music transport', [
    ['  const currentRef = useRef(null)\n', '  const currentRef = useRef(null)\n  const snapshotRevisionRef = useRef(null)\n'],
    ['    currentRef.current = nextState?.current || null\n', '    currentRef.current = nextState?.current || null\n    snapshotRevisionRef.current = nextState?.snapshotRevision ?? null\n'],
    ["sendEvent('systemMediaTransport', { action }, 10000)", "sendEvent('systemMediaTransport', { action, snapshotRevision: snapshotRevisionRef.current }, 10000)"]
  ]))
  const galnet = path.join(original, 'src/client/pages/media/galnet.js')
  const galnetSource = await fs.readFile(galnet, 'utf8')
  const feedMount = 'useEffect(() => { fetchArticles(false) }, [])'
  if (galnetSource.split(feedMount).length !== 2) throw Error('Pinned Galnet request changed')
  await fs.writeFile(galnet, galnetSource.replace(feedMount, 'useEffect(() => { if (connected && ready) fetchArticles(false) }, [connected, ready, fetchArticles])'))
  for (const [page, sourceName] of [['cargo', 'Cargo'], ['inventory', 'ShipLocker']]) {
    const file = path.join(original, 'src/client/pages/ship', page + '.js')
    const source = await fs.readFile(file, 'utf8')
    const originalFilter = "if (event?._changedFile === 'Status') return"
    if (source.split(originalFilter).length !== 2) throw Error('Pinned ship state handler changed: ' + page)
    await fs.writeFile(file, source.replace(originalFilter, "if (event?._changedFile !== '" + sourceName + "') return"))
  }
  const miningStatistics = path.join(original, 'src/client/pages/mining/statistics.js')
  const miningStatisticsSource = await fs.readFile(miningStatistics, 'utf8')
  // limpets.used is omitted when the session tally is incomplete.
  const unknownMiningValue = /(cargo\?\.(?:current|max|fillPercent)|limpets\?\.(?:remaining|synthed|used)|refined\?\.totalTons|session\?\.goodRocks) \?\? 0/g
  const unknownMiningCount = (miningStatisticsSource.match(unknownMiningValue) || []).length
  if (unknownMiningCount !== 8) throw Error('Pinned mining statistics defaults changed: ' + unknownMiningCount)
  await fs.writeFile(miningStatistics, miningStatisticsSource.replaceAll(unknownMiningValue, "$1 ?? '—'"))
  const controlsLog = path.join(original, 'src/client/pages/controls/log.js')
  const controlsLogSource = await fs.readFile(controlsLog, 'utf8')
  await fs.writeFile(controlsLog, patch(controlsLogSource, 'controls log', [
    ["sendEvent('getLogEntries', { count: 100 })", "sendEvent('getLegacyGameplayLog')"],
    ['setLogEntries(prevState => [newLogEntry, ...prevState])', 'if (!newLogEntry.timestamp || !newLogEntry._checksum) return\n    setLogEntries(prevState => [newLogEntry, ...prevState].slice(0, 100))']
  ]))
  const materialEvents = "'Materials', 'MaterialCollected', 'MaterialDiscarded', 'MaterialTrade', 'EngineerCraft'"
  for (const file of ['blueprints', 'raw-materials', 'encoded-materials', 'manufactured-materials', 'xeno-materials', 'material-planner', 'wishlist']) {
    const page = path.join(original, 'src/client/pages/eng', file + '.js')
    const source = await fs.readFile(page, 'utf8')
    if (!source.includes(materialEvents)) throw Error('Pinned material refresh contract changed: ' + file)
    const bridge = `
function engineeringEvents (callback) {
  const stopJournal = eventListener('newLogEntry', callback)
  const stopProjection = eventListener('syncMessage', event => {
    if (event.name === 'g4bMaterialsChanged') callback({ event: 'G4BMaterialsChanged' })
  })
  return () => { stopJournal(); stopProjection() }
}
`
    await fs.writeFile(page, source.replaceAll("eventListener('newLogEntry',", 'engineeringEvents(').replace(materialEvents, materialEvents + ", 'G4BMaterialsChanged'") + bridge)
  }
  await stagePages(path.join(original, 'src/client'), root)
  await stageGalaxy(path.join(original, 'src/client'), root)
  await stageFieldIntegrations(path.join(original, 'src/client'))
  await stageLandingPad(path.join(original, 'src/client'))
  await stageBioValue(original)
  await stageG4I(original)
  await stageDisplay(original)
  // The pinned interface is built with this repository's tools, not with those
  // of its own old lock file, which have known vulnerabilities. The libraries
  // that become part of the interface have the same versions in both.
  for (const file of ['package.json', 'package-lock.json']) await fs.copyFile(path.join(root, file), path.join(original, file))
  const config = await fs.readFile(path.join(root, 'src/client/next.config.js'), 'utf8')
  if (!config.includes("'reference'")) throw Error('The build ID of the interface is not set')
  await fs.writeFile(path.join(original, 'src/client/next.config.js'), config.replace("'reference'", "'canonical'"))
  npm(['ci', '--ignore-scripts', '--prefer-offline', '--no-audit', '--loglevel=error'], original)
  npm(['run', 'build:client'], original)
  await overlayExports(path.join(original, 'build/client'), path.join(root, 'build/client'), overlay)
  const galaxy = await fs.readFile(path.join(overlay, 'nav/galaxy.html'), 'utf8')
  if (!galaxy.includes('data-g4e-galaxy')) throw Error('Canonical Galaxy Map was not exported')
  for (const page of ['media/video.html', 'media/video/index.html', 'test.html', 'test/index.html', 'test/status.html', 'test/codex.html']) {
    try {
      await fs.access(path.join(overlay, page))
      throw Error('Removed page is present in the canonical export: ' + page)
    } catch (err) {
      if (err.code !== 'ENOENT') throw err
    }
  }
  // Files of the pinned source that no page uses are not distributed.
  const unused = ['images/textures/noise.png', ...(await fs.readdir(path.join(overlay, 'device-svgs'))).filter(n => n.endsWith('.py')).map(n => 'device-svgs/' + n)]
  for (const file of unused) await fs.unlink(path.join(overlay, file))
  await fs.writeFile(path.join(overlay, 'canonical-frontend.txt'), pin + '\n')
  await exportAssets({ sourceDir: overlay, destinationDir: path.join(root, 'go/internal/frontend/dist') })
  if (process.argv.includes('--assets-only')) return
  const revision = execFileSync('git', ['rev-parse', 'HEAD'], { cwd: root, encoding: 'utf8' }).trim()
  const sourceDate = execFileSync('git', ['show', '-s', '--format=%cI', 'HEAD'], { cwd: root, encoding: 'utf8' }).trim()
  const info = 'github.com/Jakoczig/eridion/go/internal/buildinfo'
  const { version } = JSON.parse(await fs.readFile(path.join(root, 'package.json'), 'utf8'))
  const flags = ['-X main.compatibilityTrial=g4a', '-X ' + info + '.Milestone=g4f', '-X ' + info + '.Revision=' + revision, '-X ' + info + '.Version=' + version + '-g4f+' + revision.slice(0, 12), '-X ' + info + '.SourceDate=' + sourceDate]
  const executable = 'bin/eridion-g4a' + (process.platform === 'win32' ? '.exe' : '')
  run('go', ['-C', 'go', 'build', '-ldflags=' + flags.join(' '), '-o', executable, './cmd/daedalus'], root)
  console.log('Unsigned compatibility preview: go/' + executable)
}
main().catch(err => { console.error(err.message); process.exitCode = 1 })
