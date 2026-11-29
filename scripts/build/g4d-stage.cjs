const fs = require('node:fs/promises')
const path = require('node:path')

const pages = [
  'cmdr/overview', 'cmdr/session', 'cmdr/community-goals', 'cmdr/wing', 'controls/button-pane',
  'exploration/log', 'missions/overview', 'missions/local-activity', 'nav/neutron-plotter',
  'ship/carrier', 'ship/fleet', 'ship/stats', 'trade/commodities', 'trade/routes', 'trade/fcoc', 'trade/ptn'
]

function replacePlaceholder (source, page) {
  const component = /<ComingSoonPanel[\s\S]*?\n {8}\/>/
  const imported = "import ComingSoonPanel from 'components/panels/coming-soon-panel'"
  if (!pages.includes(page) || !component.test(source) || !source.includes(imported)) {
    throw Error('Pinned placeholder changed: ' + page)
  }
  return source.replace(imported, "import G4DPanel from 'components/panels/g4d'").replace(component, '<G4DPanel route="/' + page + '" />')
}

async function stagePages (client, root) {
  const panels = path.join(client, 'components/panels/g4d')
  await fs.cp(path.join(__dirname, 'g4d'), panels, { recursive: true })
  await fs.copyFile(path.join(root, 'src/client/lib/goal-cards.js'), path.join(client, 'lib/goal-cards.js'))
  for (const page of pages) {
    const file = path.join(client, 'pages', page + '.js')
    await fs.writeFile(file, replacePlaceholder(await fs.readFile(file, 'utf8'), page))
  }
}

async function overlayExports (canonical, reference, overlay) {
  await fs.cp(canonical, overlay, { recursive: true })
  // Only the reference launcher and its static dependencies go into the
  // canonical executable. In particular, reference HTML cannot supply a route.
  const next = path.join(reference, '_next')
  const pageChunks = path.join(next, 'static', 'chunks', 'pages')
  await fs.cp(next, path.join(overlay, '_next'), {
    recursive: true,
    force: false,
    filter (source) {
      if (!source.startsWith(pageChunks + path.sep)) return true
      return /^(?:_app|_error|launcher)-[a-f0-9]+\.js$/.test(path.relative(pageChunks, source))
    }
  })
  await fs.copyFile(path.join(reference, 'launcher.html'), path.join(overlay, 'launcher.html'))
  for (const folder of ['device-svgs', 'fonts', 'icons', 'images']) {
    await fs.cp(path.join(reference, folder), path.join(overlay, folder), { recursive: true, force: false })
  }
  for (const page of pages) {
    const html = await fs.readFile(path.join(overlay, page + '.html'), 'utf8')
    if (!html.includes('data-g4d-route="/' + page + '"')) throw Error('Canonical gameplay route missing: ' + page)
  }
}

module.exports = { pages, replacePlaceholder, stagePages, overlayExports }
