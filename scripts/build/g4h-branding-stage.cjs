const fs = require('node:fs/promises')
const path = require('node:path')

// User-facing product name in the canonical gameplay terminal (G4H). Only
// visible text changes. Icon classes, storage keys, event names, upstream
// attribution and links keep their original identifiers.
const patches = [
  ['src/client/components/header.js', "textShadow: '0 0 1px' }} />DAEDALUS <span className='hidden-small'>Terminal</span>", "textShadow: '0 0 1px' }} />ERIDION <span className='hidden-small'>Terminal</span>"],
  ['src/client/components/window-title-bar.js', '<span>DAEDALUS Terminal</span>', '<span>ERIDION Terminal</span>'],
  ['src/client/components/settings.js', 'Connect DAEDALUS Terminal to external Elite Dangerous services to share', 'Connect ERIDION Terminal to external Elite Dangerous services to share'],
  ['src/client/components/settings.js', 'System and station links in DAEDALUS will open on Spansh when enabled.', 'System and station links in ERIDION will open on Spansh when enabled.'],
  ['src/client/public/manifest.json', '"name": "DAEDALUS Terminal"', '"name": "ERIDION Terminal"'],
  ['src/client/public/manifest.json', '"short_name": "DAEDALUS"', '"short_name": "ERIDION"']
]

async function stageBranding (original) {
  for (const [file, anchor, replacement] of patches) {
    const target = path.join(original, file)
    const source = await fs.readFile(target, 'utf8')
    if (source.split(anchor).length !== 2) throw Error('Pinned branding anchor changed: ' + file + ': ' + anchor)
    await fs.writeFile(target, source.replace(anchor, replacement))
  }
}

module.exports = { patches, stageBranding }
