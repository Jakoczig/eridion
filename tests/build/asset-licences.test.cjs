const test = require('node:test')
const assert = require('node:assert/strict')
const fs = require('node:fs')
const path = require('node:path')
const { bundled } = require('../../scripts/release/third-party-notices.cjs')

const root = path.resolve(__dirname, '../..')
const base = path.join(root, 'src/client/public')
const { assets } = JSON.parse(fs.readFileSync(path.join(root, 'docs/licenses/assets.json'), 'utf8'))
const pattern = p => new RegExp('^' + p.replace(/[.+()]/g, '\\$&').replaceAll('*', '[^/]*') + '$')

// Licensing review for 1.0.0 (docs/licenses/ASSETS.md): a picture, icon or
// font reaches players only with a recorded origin.
test('every distributed picture and font has exactly one recorded origin', () => {
  const files = fs.readdirSync(base, { recursive: true, withFileTypes: true }).filter(e => e.isFile()).map(e => path.relative(base, path.join(e.parentPath, e.name)).split(path.sep).join('/')).filter(f => !f.endsWith('.py') && f !== 'manifest.json')
  assert.ok(files.length > 100)
  // Drawn into the interface by the build, not copied from public/.
  for (const f of [...files, 'eridion-logo.svg']) assert.equal(assets.filter(a => a.files.some(p => pattern(p).test(f))).length, 1, f)
  for (const a of assets) {
    for (const k of ['id', 'title', 'basis', 'origin', 'evidence', 'licence']) assert.ok(a[k], a.id + ': ' + k)
    for (const p of a.files) assert.ok(p === 'eridion-logo.svg' || files.some(f => pattern(p).test(f)), a.id + ' names a file that is not there: ' + p)
    if (a.notice.startsWith('docs/')) assert.ok(fs.existsSync(path.join(root, a.notice)), a.notice)
  }
})

test('the notices carry the licences of the projects ERIDION comes from, and name the pictures of the game', () => {
  const text = bundled().map(c => c.title + '\n' + c.texts.join('\n')).join('\n')
  for (const v of ['Copyright (c) 2021 Iain Collins', 'Copyright (c) 2025 DAEDALUS Terminal Contributors', 'Copyright (c) 2017 Richard Buckle', 'SrvSurvey', 'copyright Frontier\nDevelopments plc', 'SIL OPEN FONT LICENSE']) assert.ok(text.includes(v), v)
  for (const a of assets.filter(a => a.basis.includes('Frontier'))) assert.ok(text.includes(a.title), a.title)
})
