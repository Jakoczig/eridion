const fs = require('node:fs/promises')
const path = require('node:path')

// G4I, 12 December: terminal presentation round. Each patch replaces one
// anchor of the pinned canonical frontend, which must occur exactly once.
async function patchFile (original, file, pairs) {
  const target = path.join(original, file)
  let source = (await fs.readFile(target, 'utf8')).replaceAll('\r\n', '\n')
  for (const [anchor, replacement] of pairs) {
    if (source.split(anchor).length !== 2) throw Error('Pinned anchor changed in ' + file + ': ' + anchor.slice(0, 70))
    source = source.replace(anchor, replacement)
  }
  await fs.writeFile(target, source)
}

// A display that is not paired shows the pairing prompt.
async function stagePairing (original) {
  const client = path.join(original, 'src/client')
  await fs.copyFile(path.join(__dirname, 'g4i/pairing.js'), path.join(client, 'components/g4i-pairing.js'))
  await patchFile(original, 'src/client/lib/socket.js', [
    ["    if (!session.ok) throw Error('Session unavailable')", "    if (session.status === 401) window.dispatchEvent(new Event('eridion:pairing-required'))\n    if (!session.ok) throw Error('Session unavailable')"]
  ])
  await patchFile(original, 'src/client/pages/_app.js', [
    ["const Header = dynamic(() => import('components/header'), { ssr: false })", "const Header = dynamic(() => import('components/header'), { ssr: false })\nconst G4IPairing = dynamic(() => import('components/g4i-pairing'), { ssr: false })"],
    ['      <SocketProvider>\n', '      <SocketProvider>\n        <G4IPairing />\n']
  ])
}

// A page that fails to draw is replaced alone (g4i/page-boundary.js).
const boundaryPatches = [
  ["import G4IMotion from 'components/g4i-motion'\n", "import G4IMotion from 'components/g4i-motion'\nimport PageBoundary from 'components/g4i-page-boundary'\n"],
  ['        <Component {...pageProps} />\n', '        <PageBoundary key={this.props.router.pathname}>\n          <Component {...pageProps} />\n        </PageBoundary>\n']
]

async function stageBoundary (original) {
  await fs.copyFile(path.join(__dirname, 'g4i/page-boundary.js'), path.join(original, 'src/client/components/g4i-page-boundary.js'))
  await patchFile(original, 'src/client/pages/_app.js', boundaryPatches)
}

// The host sends no distance while a position is unknown (25 December): the
// Route page shows a dash for it and keeps the destination's name.
const routeDistancePatches = [
  ['export default function NavListPage () {\n', "const distanceText = value => Number.isFinite(value) ? value.toLocaleString(undefined, { maximumFractionDigits: 2 }) + ' Ly' : '—'\n\nexport default function NavListPage () {\n"],
  ['{navRoute?.destination?.distance > 0\n', '{navRoute?.destination?.distance !== 0\n'],
  ['{route.distance.toLocaleString(undefined, { maximumFractionDigits: 2 })} Ly</span>', '{distanceText(route.distance)}</span>'],
  ['{navRoute.destination.distance.toLocaleString(undefined, { maximumFractionDigits: 2 })} Ly\n', '{distanceText(navRoute.destination?.distance)}\n']
]

// Clear planned route on the Route page, under its heading. It re-reads the
// route when ERIDION has hidden it.
async function stageRoute (original) {
  await patchFile(original, 'src/client/pages/nav/route.js', [
    ...routeDistancePatches,
    ["import { ActiveRoute } from 'components/panels/g4d/native-planner'", "import { ActiveRoute, ClearPlannedRoute } from 'components/panels/g4d/native-planner'"],
    ['        <h2>Route Plan</h2>\n', "        <h2>Route Plan</h2>\n        <ClearPlannedRoute shown={navRoute?.route?.length > 0} onCleared={() => sendEvent('getNavRoute').then(next => next && setNavRoute(next))} />\n"]
  ])
}

// Engineering pages: the sentences explaining what engineers, blueprints and
// materials are go. Quantities, grades, sources, requirements and unlock
// information stay. The headings remain.
const engineeringIntros = [
  ['raw-materials', "        <h3 className='text-primary'>For engineering and synthesis</h3>\n        <p className='text-primary'>\n          Raw Materials are used in engineering and synthesis and can be exchanged at Raw Material Traders\n        </p>\n"],
  ['manufactured-materials', "        <h3 className='text-primary'>For engineering and synthesis</h3>\n        <p className='text-primary'>\n          Manufactured Materials are used in engineering and synthesis and can be exchanged at Manufactured Material Traders\n        </p>\n"],
  ['encoded-materials', "        <h3 className='text-primary'>For engineering and synthesis</h3>\n        <p className='text-primary'>\n          Encoded Materials are used in engineering and synthesis and can be exchanged at Encoded Material Traders\n        </p>\n"],
  ['xeno-materials', "        <h3 className='text-primary'>Guardian and Thargoid Technology</h3>\n        <p className='text-primary'>\n          Alien technology can be used in synthesis and exchanged with Technology Brokers\n        </p>\n"],
  ['engineers', "        <h3 className='text-primary'>Engineers &amp; Workshops</h3>\n        <p className='text-primary'>\n          Engineers can use Blueprints and Experimental Effects to improve ships and equipment\n        </p>\n"],
  ['engineers', "            <p className='text-primary'>Engineers required for your current engineering wishlist</p>\n"],
  ['blueprints', "          <h3 className='text-primary'>Ship &amp; equipment modifications</h3>\n\n          <p className='text-primary'>\n            Blueprints can be used to improve ships and equipment\n          </p>\n"],
  ['blueprints', "              <p className='text-primary'>\n                Equipment on your current ship that has been modified using Blueprints\n              </p>\n"],
  ['blueprints', "              <p className='text-primary'>\n                Equipment on your current ship that has been modified using this Blueprint\n              </p>\n"],
  ['blueprints', "          <p className='text-primary'>\n            Engineers who know how to apply or upgrade this Blueprint\n          </p>\n"]
]

async function stageEngineering (original) {
  for (const [page, anchor] of engineeringIntros) {
    await patchFile(original, 'src/client/pages/eng/' + page + '.js', [[anchor, '']])
  }
  // Final round, 12 December: an engineer the game has not reported is
  // 'Not reported', not Locked, and is listed with the locked engineers
  // under a heading that says so.
  await patchFile(original, 'src/client/pages/eng/engineers.js', [
    ["              engineers={engineers.filter(e => e.progress.status !== UNKNOWN_VALUE && e.progress.status.toLowerCase() !== 'unlocked')}", "              engineers={engineers.filter(e => e.progress.status !== UNKNOWN_VALUE && e.progress.status !== 'Not reported' && e.progress.status.toLowerCase() !== 'unlocked')}"],
    ["              <h4 className='section-heading__text' style={{ marginTop: '1rem' }}>Locked Engineers</h4>", "              <h4 className='section-heading__text' style={{ marginTop: '1rem' }}>{engineers.some(e => e.progress.status === 'Not reported') ? (engineers.some(e => e.progress.status === UNKNOWN_VALUE) ? 'Locked or not reported' : 'Progress not reported') : 'Locked Engineers'}</h4>"],
    ['              engineers={engineers.filter(e => e.progress.status === UNKNOWN_VALUE)}', "              engineers={engineers.filter(e => e.progress.status === UNKNOWN_VALUE || e.progress.status === 'Not reported')}"]
  ])
}

// Engineering Wishlist: a ship is named by its name and model, never by the
// internal identifier that keys its wishlist.
async function stageWishlist (original) {
  await patchFile(original, 'src/client/pages/eng/wishlist.js', [
    ["{info.name && info.name !== 'Unknown' ? `${info.name}  (${info.type})` : info.type || `Ship ${id}`}", "{info.name && info.name !== 'Unknown' ? `${info.name}  (${info.type})` : info.type || 'Ship'}"],
    ["                  ? (info.name && info.name !== 'Unknown' ? `${info.name}  ·  ${info.type}` : info.type || `Ship ${shipId}`)\n                  : `Ship ${shipId}`", "                  ? (info.name && info.name !== 'Unknown' ? `${info.name}  ·  ${info.type}` : info.type || 'Ship')\n                  : 'Ship'"],
    ["                  : `Ship ${shipId}  ·  ${shipStatus?.type ?? ''}`)", "                  : shipStatus?.type || 'Ship')"]
  ])
}

// 14 December: the approved terminal motion (scripts/build/g4i/motion.js):
// the startup presentation and the page transition, both with the one
// emblem of components/loader. A static import, so the exported pages hold
// the startup markup and no header shows before it.
const motionPatches = [
  ["import { SocketProvider, eventListener } from 'lib/socket'\n", "import { SocketProvider, eventListener } from 'lib/socket'\nimport G4IMotion from 'components/g4i-motion'\n"],
  ['      <SocketProvider>\n        <G4IPairing />\n', '      <SocketProvider>\n        <G4IPairing />\n        <G4IMotion />\n']
]

async function stageMotion (original) {
  const client = path.join(original, 'src/client')
  await fs.copyFile(path.join(__dirname, 'g4i/motion.js'), path.join(client, 'components/g4i-motion.js'))
  await fs.copyFile(path.join(__dirname, 'g4i/motion-state.js'), path.join(client, 'lib/g4i-motion-state.js'))
  await fs.copyFile(path.join(__dirname, 'g4i/motion.css'), path.join(client, 'css/ui/g4i-motion.css'))
  await patchFile(original, 'src/client/pages/_app.js', motionPatches)
  await patchFile(original, 'src/client/css/main.css', [['@import "ui/loader.css";\n', '@import "ui/loader.css";\n@import "ui/g4i-motion.css";\n']])
}

async function stageTerminal (original) {
  await stagePairing(original)
  await stageMotion(original)
  await stageBoundary(original)
  await stageRoute(original)
  await stageEngineering(original)
  await stageWishlist(original)
}

module.exports = { boundaryPatches, engineeringIntros, motionPatches, patchFile, routeDistancePatches, stageTerminal }
