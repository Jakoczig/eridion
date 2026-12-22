'use strict'
// THIRD-PARTY-NOTICES.txt for one platform's release: the licence of every
// Go module that is linked into the two programs, of the libraries in the
// interface, and of bundled fonts and reference data. Taken from what is
// actually built; a component without a licence text stops the release.
//
// Usage: node scripts/release/third-party-notices.cjs <windows|linux> <output>
const { execFileSync } = require('node:child_process')
const fs = require('node:fs')
const path = require('node:path')
const root = path.resolve(__dirname, '../..')

const LICENCE = /^(licen[cs]e|copying|notice|unlicense)([.-].*)?$/i
// The interface's own imports (src/client). Their dependencies follow.
const INTERFACE = ['react', 'react-dom', 'next', 'react-hot-toast']
const BUILD_ONLY = new Set(['loose-envify', 'js-tokens', 'csstype', 'caniuse-lite', 'postcss', 'nanoid', 'picocolors', 'source-map-js', '@next/env'])

// Published packages that contain no licence text at all: what they declare,
// with the standard text and no invented copyright line.
const MIT = `Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.`
const DECLARED = { '@swc/helpers': 'MIT, as declared in its package.json. The published package contains no licence\ntext or copyright line. Source: https://github.com/swc-project/swc\n\n' + MIT }

function licenceTexts (dir) {
  return fs.readdirSync(dir).filter(n => LICENCE.test(n) && fs.statSync(path.join(dir, n)).isFile()).sort().map(n => fs.readFileSync(path.join(dir, n), 'utf8').trim())
}

function goModules (os) {
  const env = { ...process.env, GOOS: os, GOARCH: 'amd64', CGO_ENABLED: '1', GOFLAGS: '-mod=mod' }
  const text = execFileSync('go', ['list', '-deps', '-f', '{{with .Module}}{{.Path}}\t{{.Version}}\t{{.Dir}}{{end}}', './cmd/daedalus', './cmd/eridion-launcher'], { cwd: path.join(root, 'go'), env, encoding: 'utf8', maxBuffer: 1 << 26 })
  const found = new Map()
  for (const line of text.split('\n')) {
    const [name, version, dir] = line.split('\t')
    if (dir && !name.startsWith('github.com/Jakoczig/eridion')) found.set(name, { name, version, dir })
  }
  return [...found.values()].sort((a, b) => a.name < b.name ? -1 : 1).map(m => {
    const texts = licenceTexts(m.dir)
    // Wails carries the WebView2 loader with a licence of its own.
    const loader = path.join(m.dir, 'internal/webview2/webviewloader')
    if (os === 'windows' && fs.existsSync(loader)) texts.push(...licenceTexts(loader))
    return { title: `${m.name} ${m.version}`, texts }
  })
}

function npmPackages () {
  const seen = new Map()
  const visit = name => {
    if (seen.has(name) || BUILD_ONLY.has(name)) return
    const dir = path.join(root, 'node_modules', name)
    const info = JSON.parse(fs.readFileSync(path.join(dir, 'package.json'), 'utf8'))
    let texts = licenceTexts(dir)
    if (!texts.length && info.license) {
      // Some small packages state the licence only in their README.
      const readme = fs.readdirSync(dir).find(n => /^readme/i.test(n))
      const text = readme && fs.readFileSync(path.join(dir, readme), 'utf8')
      const at = text ? text.search(/^#+\s*licen[cs]e/im) : -1
      if (at >= 0) texts = [`${info.license} (from its README)\n${text.slice(at).trim()}`]
    }
    if (!texts.length && DECLARED[name] && info.license === 'MIT') texts = [DECLARED[name]]
    seen.set(name, { name, dir, title: `${info.name} ${info.version} (${info.license})`, texts })
    for (const next of Object.keys(info.dependencies || {})) visit(next)
  }
  INTERFACE.forEach(visit)
  return [...seen.values()]
}

const read = file => fs.readFileSync(path.join(root, file), 'utf8').trim()

// Pictures that belong to the game are not under ERIDION's licence.
function pictures () {
  const { assets } = JSON.parse(read('docs/licenses/assets.json'))
  const list = assets.filter(a => a.basis.includes('Frontier')).map(a => `- ${a.title}: ${a.origin}.`)
  return `ERIDION uses imagery from Elite Dangerous, which is copyright Frontier\nDevelopments plc. These files are not covered by the GNU General Public License\nand may be used only as Frontier Developments allows, not commercially:\n\n${list.join('\n')}\n\nERIDION is not endorsed by nor reflects the views or opinions of Frontier\nDevelopments and no employee of Frontier Developments was involved in the\nmaking of it.`
}

function bundled () {
  const lock = JSON.parse(read('upstream-sources.lock.json'))
  const data = lock.sources.map(s => ({ title: `${s.id} (${s.repository}, ${s.revision})`, texts: [[s.attribution, s.license].filter(Boolean).join('\n')] }))
  const files = [
    ['ICARUS Terminal (the origin of the interface, its icons and textures)', 'docs/licenses/ICARUS-LICENSE.txt'],
    ['EDRefCard (controller drawings and binding names)', 'docs/licenses/EDRefCard-LICENSE.txt'],
    ['Jura typeface', 'docs/licenses/fonts/Jura-OFL.txt'],
    ['EDDN schemas', 'go/internal/providers/schemas/LICENSE'],
    ['EDMC-BioScan data', 'go/internal/fieldops/upstream/bioscan/LICENSE.txt'],
    ['EDMC-ExploData data', 'go/internal/fieldops/upstream/explodata/LICENSE.txt'],
    ['Elite Dangerous region map', 'go/internal/fieldops/upstream/regionmap/LICENSE'],
    ['BGS-Tally', 'docs/licenses/g2k/BGS-Tally-LICENSE.txt'],
    ['Neutron Dancer', 'docs/licenses/g2k/NeutronDancer-LICENSE.txt']
  ]
  const named = [
    ['DAEDALUS Terminal', 'Copyright (c) 2025 DAEDALUS Terminal Contributors. GNU General Public License,\nversion 3 (LICENSE.txt). https://github.com/Varzeki/daedalus'],
    ['SrvSurvey', 'By njthomson. GNU General Public License, version 3 (LICENSE.txt). Species\ncriteria, exploration values and settlement pad positions reached ERIDION through\nDAEDALUS Terminal. https://github.com/njthomson/SrvSurvey'],
    ['Pictures of Elite Dangerous', pictures()]
  ]
  return [...data, ...files.map(([title, file]) => ({ title, texts: [read(file)] })), ...named.map(([title, text]) => ({ title, texts: [text] }))]
}

function goLicence () {
  const dir = execFileSync('go', ['env', 'GOROOT'], { cwd: path.join(root, 'go'), encoding: 'utf8' }).trim()
  return { title: 'Go standard library and runtime', texts: licenceTexts(dir) }
}

function notices (os) {
  const parts = [['Programs', [goLicence(), ...goModules(os)]], ['Interface', npmPackages()], ['Fonts and reference data', bundled()]]
  const missing = parts.flatMap(([, list]) => list).filter(c => !c.texts.length || c.texts.some(t => !t))
  if (missing.length) throw new Error('No licence text for: ' + missing.map(c => c.title).join(', '))
  const line = '='.repeat(78)
  const out = [
    'ERIDION - third-party notices',
    '',
    'ERIDION continues DAEDALUS Terminal (Varzeki and contributors) and ICARUS',
    'Terminal (Iain Collins and contributors), and is licensed as a whole under the',
    'GNU General Public License, version 3 (LICENSE.txt). It contains the components',
    'below under their own terms.',
    '',
    'Elite Dangerous is a trademark of Frontier Developments plc. ERIDION is not',
    'affiliated with or endorsed by Frontier Developments. Game data and names',
    'remain the property of Frontier Developments.',
    ''
  ]
  for (const [title, list] of parts) {
    out.push(line, title.toUpperCase(), line, '')
    for (const c of list) out.push(c.title, '-'.repeat(Math.min(78, c.title.length)), '', ...c.texts, '', '')
  }
  return out.join('\n').replace(/\r\n/g, '\n') + '\n'
}

if (require.main === module) {
  const [os, file] = process.argv.slice(2)
  if (!['windows', 'linux'].includes(os) || !file) throw new Error('usage: third-party-notices.cjs <windows|linux> <output>')
  fs.writeFileSync(file, notices(os))
  console.log('Third-party notices written for ' + os)
}
module.exports = { notices, goModules, npmPackages, bundled }
