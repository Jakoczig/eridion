const crypto = require('node:crypto')
const fs = require('node:fs/promises')
const path = require('node:path')

const root = path.resolve(__dirname, '../..')

// Inherited files that this repository corrected (1.0.1 and 1.0.2). The canonical build
// takes them from here instead of from the pinned commit. Each entry names the
// Git blob it replaces, so that a changed pin is noticed and reviewed.
const correctedFiles = {
  'src/client/components/panels/nav/navigation-inspector-panel.js': '86228b36f04037c20653b038a04aee096b9656c5',
  'src/client/components/panels/nav/navigation-list-panel.js': '2e4ca0e4614bbd9b2919547408a7878e9f4b784d',
  'src/client/components/panels/nav/system-map/system-map-object.js': 'e844970f36d79d81ab3c64166f380f809fac843b',
  'src/client/components/panels/nav/system-map/system-map-star.js': '6b4d98fd13a83a106ed5a5e954be33957a92297e',
  'src/client/lib/engineering-calc.js': '4026d54ee4228314f1dec23c601c4b65f325a4bd',
  'src/client/lib/wishlist.js': '8a7825c476a0e09c3ef46465ec70b2916c123dd2',
  'src/client/pages/eng/blueprints.js': 'c4093b9e2e92e2426210313ce680fc78e5fbc90c',
  'src/client/pages/eng/engineers.js': '7934ed564e9f4e1d2cbe6192ee21d8a4fe9a6372',
  'src/client/pages/eng/material-planner.js': 'e18c8f4631509658dce67b29ffc87774fc7c271b',
  'src/client/pages/eng/wishlist.js': '56bcca15ce982a243f113ff54d3658d42d4b29da',
  'src/service/data/edcd/coriolis/blueprints.json': '1888933a144fe6eb4d4f9673ef8b083a8f3e7827',
  'src/service/data/engineering-experimentals.js': '3cc77b6c6d5564d5c638a8cce17328a36f1121f6',
  'src/service/data/material-uses.json': '33c86e857498929b03ef1d3b35f277ec527e5dd9',
  'src/service/lib/system-map.js': '526bd7a011ec53ec7f92ecf7df87347b8719ac42'
}

const blob = text => crypto.createHash('sha1').update(`blob ${Buffer.byteLength(text)}\0${text}`).digest('hex')

async function stageCorrectedFiles (original) {
  for (const [file, pinned] of Object.entries(correctedFiles)) {
    const target = path.join(original, file)
    if (blob((await fs.readFile(target, 'utf8')).replaceAll('\r\n', '\n')) !== pinned) throw Error('Pinned file changed: ' + file)
    await fs.copyFile(path.join(root, file), target)
  }
}

module.exports = { correctedFiles, stageCorrectedFiles }
