const fs = require('node:fs/promises')
const path = require('node:path')

const renderers = ['go-unified-galaxy', 'go-galaxy-projection', 'go-atlas', 'go-atlas-canvas', 'go-spatial']
const helpers = ['go-galaxy-policy', 'go-display-controller']

function addNavEntry (source) {
  const neutron = "      name: 'Neutron Plotter',"
  if (source.split(neutron).length !== 2 || source.includes("name: 'Galaxy Map'")) throw Error('Pinned Navigation subpages changed')
  return source.replace(neutron, "      name: 'Galaxy Map',\n      icon: 'system-orbits',\n      url: '/nav/galaxy'\n    },\n    {\n" + neutron)
}

async function stageGalaxy (client, root) {
  const source = path.join(root, 'src/client')
  for (const [dir, names] of [['components', renderers], ['lib', helpers]]) {
    await Promise.all(names.map(name => fs.copyFile(path.join(source, dir, name + '.js'), path.join(client, dir, name + '.js'))))
  }
  const entry = path.join(client, 'pages/nav/galaxy.js')
  await fs.copyFile(path.join(__dirname, 'g4e/galaxy-page.js'), entry, require('node:fs').constants.COPYFILE_EXCL)
  await fs.copyFile(path.join(__dirname, 'g4e/g4e-galaxy.module.css'), path.join(path.dirname(entry), 'g4e-galaxy.module.css'))
  const menu = path.join(client, 'lib/navigation-items.js')
  await fs.writeFile(menu, addNavEntry(await fs.readFile(menu, 'utf8')))
}

module.exports = { stageGalaxy, addNavEntry }
