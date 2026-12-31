const fs = require('node:fs/promises')
const path = require('node:path')

// The approved ERIDION emblem (13 December 2026) in the canonical terminal.
// resources/branding/eridion-logo.svg is the vector master; the favicon and
// manifest icons are its approved derivatives. The multicolour emblem is an
// image, not the monochrome icon-font glyph, so it is never tinted. The
// DAEDALUS attribution (Credits, licence) is unchanged.
const root = path.join(__dirname, '..', '..')
const branding = path.join(root, 'resources', 'branding')
const emblem = "<img src='/eridion-logo.svg' alt='' aria-hidden='true' style={{ position: 'absolute', "

// Each image sits where the glyph was. 13 December (second round): the
// terminal header emblem is centred on the title and stays inside the
// header band (measured in the CI screenshot; it overlapped the line).
const patches = [
  ['src/client/components/header.js',
    "<i className='icon daedalus-terminal-logo' style={{ position: 'absolute', fontSize: '5rem', left: '-.5rem', top: '.7rem', textShadow: '0 0 1px' }} />ERIDION <span className='hidden-small'>Terminal</span>",
    emblem + "width: '4.4rem', height: '4.4rem', left: '.13rem', top: '-.53rem' }} />ERIDION <span className='hidden-small'>Terminal</span>"],
  ['src/client/pages/launcher.js',
    "<i className='icon daedalus-terminal-logo' style={{ position: 'absolute', left: '-.25rem', top: '.1rem', fontSize: '4rem', textShadow: '0 0 1px' }} />DAEDALUS",
    emblem + "width: '4rem', height: '4rem', left: '.21rem', top: '.08rem' }} />DAEDALUS"],
  ['src/client/pages/_document.js',
    "<link rel='manifest' href='/manifest.json' />",
    "<link rel='icon' href='/favicon.ico' sizes='any' />\n          <link rel='icon' type='image/svg+xml' href='/eridion-logo.svg' />\n          <link rel='manifest' href='/manifest.json' />"]
]

// The startup loader is replaced by the repository's emblem loader, which
// keeps the original keyframes, period and staggered delays.
const replacements = [
  ['src/client/components/loader.js', 'loader__arrow--outer-18'],
  ['src/client/css/ui/loader.css', '.loader__arrow--inner-6']
]

async function stageEmblem (original) {
  for (const [file, anchor, replacement] of patches) {
    const target = path.join(original, file)
    const source = await fs.readFile(target, 'utf8')
    if (source.split(anchor).length !== 2) throw Error('Pinned emblem anchor changed: ' + file + ': ' + anchor)
    await fs.writeFile(target, source.replace(anchor, replacement))
  }
  for (const [file, marker] of replacements) {
    const target = path.join(original, file)
    if (!(await fs.readFile(target, 'utf8')).includes(marker)) throw Error('Pinned loader changed: ' + file)
    await fs.copyFile(path.join(root, file), target)
  }
  const pub = path.join(original, 'src', 'client', 'public')
  await fs.copyFile(path.join(branding, 'eridion-logo.svg'), path.join(pub, 'eridion-logo.svg'))
  await fs.copyFile(path.join(branding, 'eridion-app-icon.ico'), path.join(pub, 'favicon.ico'))
  for (const icon of await fs.readdir(path.join(branding, 'icons'))) {
    await fs.copyFile(path.join(branding, 'icons', icon), path.join(pub, 'icons', icon))
  }
}

module.exports = { patches, replacements, stageEmblem }
