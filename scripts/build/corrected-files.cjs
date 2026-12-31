const crypto = require('node:crypto')
const fs = require('node:fs/promises')
const path = require('node:path')

const root = path.resolve(__dirname, '../..')

// Inherited files that this repository corrected (1.0.1). The canonical build
// takes them from here instead of from the pinned commit. Each entry names the
// Git blob it replaces, so that a changed pin is noticed and reviewed.
const correctedFiles = {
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
