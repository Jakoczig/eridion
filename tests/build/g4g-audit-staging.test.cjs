const assert = require('node:assert/strict')
const { execFileSync } = require('node:child_process')
const path = require('node:path')
const { test } = require('node:test')
const { patch } = require('../../scripts/build/lib/anchored-patch.cjs')
const { stageBioSurface } = require('../../scripts/build/g4g-bio-surface.cjs')
const { routePage } = require('../../scripts/build/g4c-view-patches.cjs')

const root = path.join(__dirname, '../..')
const pin = '06a69635623c5bfacff51785a33fbb5f09948c9d'
const pinned = file => execFileSync('git', ['show', pin + ':' + file], { cwd: root, encoding: 'utf8' }).replaceAll('\r\n', '\n')

test('canonical patches fail on missing, duplicated or unexpected anchors (AUD-09)', () => {
  assert.throws(() => patch('a b', 'fixture', [['missing', 'x']]), /found 0 times, expected 1/)
  assert.throws(() => patch('x x', 'fixture', [['x', 'y']]), /found 2 times, expected 1/)
  assert.equal(patch('x x', 'fixture', [['x', 'y', 2], ['x', 'z']]), 'y z')
})

test('Biologicals shows the original empty state when no body is current (AUD-05)', () => {
  const staged = stageBioSurface(pinned('src/client/pages/exploration/biologicals.js'))
  assert.match(staged, /if \(!surface\.bodyId\) return \{ organisms: \[\], predictions: \[\], player: null, planetRadius: null \}/)
  assert.doesNotMatch(staged, /!surface\?\.bodyId\) return null/)
  assert.match(staged, /loader=\{!data\}/, 'the original loader condition is unchanged')
  assert.match(staged, /Land on a body with biological signals to begin tracking\./)
})

test('an explicit zero biological count is not a biological indicator (AUD-09)', () => {
  const route = routePage(pinned('src/client/pages/exploration/route.js'))
  assert.match(route, /\{entry\.valuableBiologicals > 0/)
  assert.doesNotMatch(route, /Number\.isInteger\(entry\.valuableBiologicals\)/)
  const preview = require('node:fs').readFileSync(path.join(root, 'scripts/build/g4a-preview.cjs'), 'utf8')
  assert.doesNotMatch(preview, /Number\.isInteger\(body\.bioSignals\)/)
  assert.match(preview, /\['\{body\.bioSignals > 0', '\{body\.bioSignals > 0', 2\]/)
})

test('the canonical build removes the original developer pages (AUD-08)', () => {
  const preview = require('node:fs').readFileSync(path.join(root, 'scripts/build/g4a-preview.cjs'), 'utf8')
  assert.match(preview, /src\/client\/pages\/test/)
  for (const page of ['test.html', 'test/index.html', 'test/status.html', 'test/codex.html']) assert.ok(preview.includes(`'${page}'`), page)
})
