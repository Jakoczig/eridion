const fs = require('node:fs/promises')
const path = require('node:path')

function augmentPage (source, imports, replacements) {
  for (const [anchor, replacement] of replacements) {
    if (source.split(anchor).length !== 2) throw Error('Pinned G4F integration anchor changed: ' + anchor)
    source = source.replace(anchor, replacement)
  }
  return imports + '\n' + source
}

async function stageFieldIntegrations (client) {
  const route = path.join(client, 'pages/nav/route.js')
  const routeSource = await fs.readFile(route, 'utf8')
  await fs.writeFile(route, augmentPage(routeSource, "import { ActiveRoute } from 'components/panels/g4d/native-planner'", [
    ['        <h2>Route Plan</h2>', '        <ActiveRoute gameDestination={navRoute?.destination?.system}>\n        <h2>Route Plan</h2>'],
    ['      </Panel>', '        </ActiveRoute>\n      </Panel>']
  ]))
  const powerplay = path.join(client, 'pages/missions/powerplay.js')
  const powerplaySource = await fs.readFile(powerplay, 'utf8')
  await fs.writeFile(powerplay, augmentPage(powerplaySource, "import { BGSTally } from 'components/panels/g4d/bgs-tally'", [
    ['      </Panel>', "        <BGSTally scope='powerplay' collapsed />\n      </Panel>"]
  ]))
}

module.exports = { augmentPage, stageFieldIntegrations }
