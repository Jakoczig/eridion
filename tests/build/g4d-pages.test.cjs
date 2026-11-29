const assert = require('node:assert/strict')
const { execFileSync } = require('node:child_process')
const { readFileSync } = require('node:fs')
const fs = require('node:fs/promises')
const os = require('node:os')
const path = require('node:path')
const vm = require('node:vm')
const { test } = require('node:test')
const { pages, replacePlaceholder, overlayExports } = require('../../scripts/build/g4d-stage.cjs')

test('the canonical replacements preserve the pinned panel wrappers for all 16 authorized routes', () => {
  assert.equal(pages.length, 16)
  assert.equal(new Set(pages).size, 16)
  for (const page of pages) {
    const original = execFileSync('git', ['show', '06a69635623c5bfacff51785a33fbb5f09948c9d:src/client/pages/' + page + '.js'], { encoding: 'utf8' })
    const updated = replacePlaceholder(original, page)
    assert.ok(updated.includes('<G4DPanel route='), page)
    assert.ok(!updated.includes('ComingSoonPanel'), page)
    assert.equal(updated.match(/<Panel .*?>/)[0], original.match(/<Panel .*?>/)[0], page)
    assert.equal(updated.match(/<Layout .*?>/)[0], original.match(/<Layout .*?>/)[0], page)
  }
  assert.throws(() => replacePlaceholder('different content', 'cmdr/overview'))
})

test('reference assets supply only launcher HTML and static files', async t => {
  const base = await fs.mkdtemp(path.join(os.tmpdir(), 'eridion-g4d-overlay-'))
  t.after(() => fs.rm(base, { recursive: true, force: true }))
  const original = path.join(base, 'original')
  const reference = path.join(base, 'reference')
  const overlay = path.join(base, 'overlay')
  async function put (dir, name, contents) {
    const file = path.join(dir, name)
    await fs.mkdir(path.dirname(file), { recursive: true })
    await fs.writeFile(file, contents)
  }
  for (const page of pages) {
    await put(original, page + '.html', '<section data-g4d-route="/' + page + '"></section>')
    await put(reference, page + '.html', 'reference placeholder')
  }
  for (const folder of ['_next', 'device-svgs', 'fonts', 'icons', 'images']) {
    await put(reference, folder + '/launcher.file', 'reference static asset')
  }
  await put(original, '_next/shared.js', 'canonical script')
  await put(reference, '_next/shared.js', 'reference script')
  await put(reference, 'launcher.html', 'launcher')
  await put(reference, '_next/static/chunks/pages/launcher-abc.js', 'launcher code')
  await put(reference, '_next/static/chunks/pages/nav/galaxy-cafe.js', 'reference-only code')
  await put(reference, 'nav/galaxy.html', 'reference-only page')
  await overlayExports(original, reference, overlay)
  assert.equal(await fs.readFile(path.join(overlay, '_next/shared.js'), 'utf8'), 'canonical script')
  assert.equal(await fs.readFile(path.join(overlay, 'launcher.html'), 'utf8'), 'launcher')
  assert.equal(await fs.readFile(path.join(overlay, '_next/static/chunks/pages/launcher-abc.js'), 'utf8'), 'launcher code')
  await assert.rejects(fs.access(path.join(overlay, 'nav/galaxy.html')), { code: 'ENOENT' })
  await assert.rejects(fs.access(path.join(overlay, '_next/static/chunks/pages/nav/galaxy-cafe.js')), { code: 'ENOENT' })
})

test('trade estimates require exact available cargo, supply, demand and verified station pads', () => {
  const source = readFileSync(path.join(__dirname, '../../scripts/build/g4d/trade-estimate.js'), 'utf8')
  const { tradeEstimate } = vm.runInNewContext(source.replace(/export /g, '') + '\n;({ tradeEstimate })')
  const buy = { market: '9007199254740993', buy: '9007199254740993', stock: '12', largePad: true }
  const sell = { market: '9007199254740994', sell: '9007199254740995', demand: '8', largePad: true }
  assert.equal(tradeEstimate(buy, sell, 64, 61).gross, '6')
  assert.equal(tradeEstimate(buy, sell, 64, 64).units, '0')
  assert.equal(tradeEstimate(buy, sell, 64, null).gross, null)
  assert.equal(tradeEstimate(buy, { ...sell, largePad: null }, 64, 0).gross, null)
  assert.equal(tradeEstimate(buy, { ...sell, demand: '0' }, 64, 0), null)
  assert.equal(tradeEstimate(buy, { ...sell, market: buy.market }, 64, 0), null)
})
