'use strict'
const test = require('node:test')
const assert = require('node:assert/strict')
const fs = require('node:fs')
const os = require('node:os')
const path = require('node:path')
const { execFileSync } = require('node:child_process')
const { stageBranding } = require('../../scripts/build/g4h-branding-stage.cjs')
const { stageEmblem } = require('../../scripts/build/g4i-emblem-stage.cjs')

// The approved ERIDION emblem (13 December 2026) in the canonical terminal.
const root = path.join(__dirname, '..', '..')
const branding = path.join(root, 'resources', 'branding')
const master = fs.readFileSync(path.join(branding, 'eridion-logo.svg'), 'utf8')
const pin = '06a69635623c5bfacff51785a33fbb5f09948c9d'
// Windows checkouts may use CRLF.
const read = file => fs.readFileSync(path.join(root, file), 'utf8').replaceAll('\r\n', '\n')

test('the vector master is the approved emblem in the approved colours', () => {
  const colours = [...master.matchAll(/(?:fill|stroke)="(#[0-9A-F]{6})"/g)].map(m => m[1])
  assert.deepEqual([...new Set(colours)].sort(), ['#8CCFE9', '#D9F6FF', '#FA9600'])
  assert.equal(fs.readFileSync(path.join(root, 'src/client/public/eridion-logo.svg'), 'utf8'), master)
  assert.doesNotMatch(master, /currentColor|mask|<style/)
})

test('the loader draws the master geometry in its own colours, with the original blink', () => {
  const loader = read('src/client/components/loader.js')
  for (const d of new Set([...master.matchAll(/<path d="([^"]+)"/g)].map(m => m[1]))) assert.ok(loader.includes("'" + d + "'"), d)
  assert.ok(loader.includes("'" + master.match(/points="([^"]+)"/)[1] + "'"))
  for (const [, cx, cy, r] of master.matchAll(/<circle cx="(\d+)" cy="(\d+)" r="(\d+)"/g)) assert.ok(loader.includes(`[${cx}, ${cy}, ${r}]`), cx + ',' + cy)
  assert.ok(loader.includes("transform='translate(1000 0) scale(-1 1)'") || loader.includes("MIRROR = 'translate(1000 0) scale(-1 1)'"))
  for (const colour of ['#FA9600', '#8CCFE9', '#D9F6FF']) assert.ok(loader.includes("'" + colour + "'"), colour)
  assert.doesNotMatch(loader, /currentColor|color-primary|mask/)
  const css = read('src/client/css/ui/loader.css')
  assert.match(css, /\.eridion-loader__part \{\n {2}animation: loader__arrow-blink 1s infinite;\n\}/)
  assert.match(css, /@keyframes loader__arrow-blink \{\n {2}0% \{\n {4}opacity: 0\.1;\n {2}\}\n {2}30% \{\n {4}opacity: 1;\n {2}\}\n {2}100% \{\n {4}opacity: 0\.1;\n {2}\}\n\}/)
  assert.doesNotMatch(css, /color-primary|fill:|color:/)
})

test('no repository surface still draws the DAEDALUS glyph as the product emblem', () => {
  for (const file of ['src/client/components/go-companion.js', 'src/client/components/header.js', 'src/client/pages/launcher.js', 'scripts/build/g4d/commander.js']) {
    const source = read(file)
    assert.doesNotMatch(source, /daedalus-terminal-logo/, file)
    assert.match(source, /src='\/eridion-logo\.svg'/, file)
  }
})

test('the canonical stage installs the emblem, favicon, manifest icons and loader', async () => {
  const original = fs.mkdtempSync(path.join(os.tmpdir(), 'eridion-emblem-'))
  try {
    const files = ['src/client/components/header.js', 'src/client/pages/launcher.js', 'src/client/pages/_document.js', 'src/client/components/loader.js', 'src/client/css/ui/loader.css', 'src/client/components/window-title-bar.js', 'src/client/components/settings.js', 'src/client/public/manifest.json']
    for (const file of files) {
      fs.mkdirSync(path.join(original, path.dirname(file)), { recursive: true })
      fs.writeFileSync(path.join(original, file), execFileSync('git', ['show', pin + ':' + file], { cwd: root }))
    }
    fs.mkdirSync(path.join(original, 'src/client/public/icons'), { recursive: true })
    await stageBranding(original)
    await stageEmblem(original)
    const staged = file => fs.readFileSync(path.join(original, file))
    assert.doesNotMatch(staged('src/client/components/header.js').toString(), /daedalus-terminal-logo/)
    assert.doesNotMatch(staged('src/client/pages/launcher.js').toString(), /daedalus-terminal-logo/)
    assert.match(staged('src/client/components/header.js').toString(), /<img src='\/eridion-logo\.svg'[^\n]+\/>ERIDION <span/)
    assert.match(staged('src/client/pages/_document.js').toString(), /<link rel='icon' type='image\/svg\+xml' href='\/eridion-logo\.svg' \/>/)
    assert.deepEqual(staged('src/client/components/loader.js'), fs.readFileSync(path.join(root, 'src/client/components/loader.js')))
    assert.deepEqual(staged('src/client/css/ui/loader.css'), fs.readFileSync(path.join(root, 'src/client/css/ui/loader.css')))
    assert.equal(staged('src/client/public/eridion-logo.svg').toString(), master)
    assert.deepEqual(staged('src/client/public/favicon.ico'), fs.readFileSync(path.join(branding, 'eridion-app-icon.ico')))
    const manifest = JSON.parse(staged('src/client/public/manifest.json'))
    assert.equal(manifest.name, 'ERIDION Terminal')
    for (const icon of manifest.icons) {
      const png = staged(path.join('src/client/public', icon.src))
      assert.deepEqual(png, fs.readFileSync(path.join(branding, icon.src)))
      assert.equal(png.readUInt32BE(16) + 'x' + png.readUInt32BE(20), icon.sizes)
    }
    // An upstream change to an anchor stops the build instead of shipping
    // a half-branded terminal.
    await assert.rejects(stageEmblem(original), /Pinned (emblem anchor|loader) changed/)
  } finally {
    fs.rmSync(original, { recursive: true, force: true })
  }
})

test('the DAEDALUS attribution is kept', () => {
  const credits = read('src/client/components/go-credits.js')
  assert.match(credits, /\['DAEDALUS Terminal', [^\n]+'https:\/\/github\.com\/Varzeki\/daedalus'\]/)
  assert.match(credits, /\['ICARUS Terminal', [^\n]+'https:\/\/github\.com\/iaincollins\/icarus'\]/)
  assert.match(read('README.md'), /DAEDALUS Terminal\*\* is a fork of \[ICARUS Terminal\]/)
  assert.match(read('LICENSE'), /GNU GENERAL PUBLIC LICENSE/)
})
