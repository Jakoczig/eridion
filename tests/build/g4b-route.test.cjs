const assert = require('node:assert/strict')
const { execFileSync } = require('node:child_process')
const fs = require('node:fs')
const vm = require('node:vm')
const { test } = require('node:test')

const pin = '06a69635623c5bfacff51785a33fbb5f09948c9d'
const original = file => execFileSync('git', ['show', pin + ':' + file], { encoding: 'utf8' })
const valueModule = { exports: {} }
vm.runInNewContext(original('src/service/lib/exploration-value.js'), { module: valueModule })
const fits = { stock: { id: 1, optimalMass: 1000, maxFuelPerJump: 5, fuelMultiplier: 0.01, fuelPower: 2 }, booster: { id: 2, range: 5 } }
const source = fs.readFileSync('scripts/build/g4b-route.js', 'utf8').replaceAll('\r\n', '\n')
const { estimateBodies, estimateRoute } = vm.runInNewContext(source.replace(/^import .*\n/gm, '').replaceAll('export function', 'function') + '\n({estimateBodies, estimateRoute})', {
  value: valueModule.exports,
  modules: fits
})

test('qualified route uses the reference fuel equation and exact module IDs', () => {
  const route = [
    { system: 'Alpha', starClass: 'K', isCurrentSystem: true, isScoopable: true },
    { system: 'Beta', starClass: 'L', hopDistance: 25 }
  ]
  const evidence = { symbol: 'stock', moduleId: '1', dryMass: 200, availableFuel: 12, fuelCapacity: 16 }
  const view = { route, inSystemOnRoute: true, currentSystem: { name: 'Alpha' }, g4bFuelEvidence: evidence }
  assert.equal(estimateRoute(view).route[1].fuelRequiredFromPrevious, 0.28)
  assert.equal(estimateRoute({ ...view, g4bFuelEvidence: { ...evidence, booster: 'booster', boosterId: '2' } }).route[1].fuelRequiredFromPrevious, 0.26)
  for (const extra of [{ moduleId: '3' }, { booster: 'booster' }]) {
    assert.equal(estimateRoute({ ...view, g4bFuelEvidence: { ...evidence, ...extra } }).route[1].fuelRemaining, undefined)
  }
  // 13 December: an engineered drive whose journal reports only its optimal
  // mass keeps the stock maximum fuel per jump (its effective value); this
  // previously expected no estimate.
  assert.ok(estimateRoute({ ...view, g4bFuelEvidence: { ...evidence, engineered: true, optimalMass: 1200 } }).route[1].fuelRequiredFromPrevious > 0)
  assert.equal(estimateRoute({ ...view, route: [route[0], { ...route[1], hopDistance: null }] }).route[1].fuelRemaining, undefined)
})

test('witnessed charge applies once while neutron and injection scenarios remain hypothetical', () => {
  const route = [
    { system: 'Alpha', starClass: 'N', isCurrentSystem: true },
    { system: 'Beta', starClass: 'N', hopDistance: 250 },
    { system: 'Gamma', starClass: 'K', hopDistance: 250 }
  ]
  const view = { route, inSystemOnRoute: true, g4bFuelEvidence: { symbol: 'stock', moduleId: '1', dryMass: 200, availableFuel: 12, fuelCapacity: 16, scoop: true } }
  const baseline = estimateRoute(view)
  assert.equal(baseline.route[1].fuelRequiredFromPrevious, undefined)
  assert.equal(baseline.route[1].boostScenarios.neutron.fuelT, 1.76)
  assert.equal(baseline.route[1].boostScenarios.premium.reachable, false)
  const witnessed = estimateRoute({ ...view, g4bFuelEvidence: { ...view.g4bFuelEvidence, boost: { kind: 'neutron', multiplier: 4 } } })
  assert.equal(witnessed.route[1].fuelRequiredFromPrevious, 1.76)
  assert.equal(witnessed.route[2].fuelRequiredFromPrevious, undefined)
  assert.equal(witnessed.route[2].boostScenarios.neutron.reachable, true)
})

test('body estimates use pinned rules and require witnessed mass and terraformability', () => {
  const body = { subType: 'Rocky body', isTerraformable: false, g4bMass: 1.2 }
  assert.equal(estimateBodies([body])[0].mappedValue, valueModule.exports.getBodyValue({ bodyType: body.subType, mass: 1.2, isTerraformable: false, isMapped: true }))
  assert.equal(estimateBodies([{ ...body, g4bMass: null }])[0].mappedValue, undefined)
  assert.equal(estimateBodies([{ ...body, isTerraformable: null }])[0].mappedValue, undefined)
})

test('stock forecast catalogue covers exact standard FSD and Guardian booster identities', () => {
  const { revision } = require('../../scripts/build/generate-fsd-reference.cjs')
  const catalogue = require('../../scripts/build/g4c-fsd-stock.json')
  assert.equal(catalogue.revision, revision)
  const fdevRows = new Map(fs.readFileSync('go/internal/catalog/outfitting.csv', 'utf8')
    .trim().split(/\r?\n/).slice(1).map(row => {
      const [id, symbol] = row.split(',')
      return [id, symbol.toLowerCase()]
    }))
  // 65 stock modules and the six size 8 SCO drives, all from the pinned
  // revision; the size 8 drives have no edID there, so their identity is the
  // pinned FDevIDs row (Mk II since 13 December, the others since 31 December).
  assert.equal(Object.keys(catalogue.modules).length, 71)
  assert.deepEqual(catalogue.modules.int_hyperdrive_overcharge_size8_class5, { id: 129036580, optimalMass: 4670, maxFuelPerJump: 20.7, fuelMultiplier: 0.013, fuelPower: 2.9 })
  assert.deepEqual(catalogue.modules.int_hyperdrive_overcharge_size8_class5_overchargebooster_mkii, { id: 129038968, optimalMass: 4670, maxFuelPerJump: 6.8, fuelMultiplier: 0.011, fuelPower: 2.5025 })
  // The host model embeds the same reference (both copies are -text and
  // pinned in upstream-sources.lock.json; compared as data here).
  assert.deepEqual(JSON.parse(fs.readFileSync('go/internal/fsdrange/fsd-reference.json', 'utf8')), catalogue)
  for (const [symbol, entry] of Object.entries(catalogue.modules)) {
    assert.equal(fdevRows.get(String(entry.id)), symbol)
    for (const quantity of Object.values(entry)) assert.ok(Number.isFinite(quantity) && quantity > 0)
  }
  const sco = catalogue.modules.int_hyperdrive_overcharge_size5_class5
  assert.equal(sco.id, 129030592)
  assert.equal(sco.maxFuelPerJump, 5.2)
  assert.equal(sco.optimalMass, 1175)
  const drive = catalogue.modules.int_hyperdrive_size5_class5
  assert.equal(drive.id, 128064122)
  assert.equal(drive.maxFuelPerJump, 5)
  assert.equal(catalogue.modules.int_guardianfsdbooster_size5.range, 10.5)
})

// 13 December: the physical Mk II SCO case, with the real reference entry.
// The fuel of the 16:23 jump (75.947 LY from a full tank) and of a witnessed
// 6x neutron jump (479.029 LY) is reproduced; the host model
// (go/internal/fsdrange) uses the same data and formula.
test('Mk II SCO drive matches the physical journal and its 6x charge', () => {
  const catalogue = require('../../scripts/build/g4c-fsd-stock.json').modules
  const real = vm.runInNewContext(source.replace(/^import .*\n/gm, '').replaceAll('export function', 'function') + '\n({estimateRoute})', {
    value: valueModule.exports, modules: catalogue
  })
  const evidence = { symbol: 'int_hyperdrive_overcharge_size8_class5_overchargebooster_mkii', moduleId: '129038968', engineered: true, optimalMass: 7528.039551, booster: 'int_guardianfsdbooster_size5', boosterId: '128833979', dryMass: 1287.790039, fuelCapacity: 128, scoop: true }
  const hop = (distance, fuel, extra = {}) => real.estimateRoute({ route: [{ system: 'A', starClass: 'N', isCurrentSystem: true }, { system: 'B', starClass: 'K', hopDistance: distance }], inSystemOnRoute: true, g4bFuelEvidence: { ...evidence, availableFuel: fuel, ...extra } }).route[1]
  assert.ok(Math.abs(hop(75.947, 128).fuelRequiredFromPrevious - 6.0) <= 0.01)
  assert.ok(Math.abs(hop(479.029, 43.113692, { boost: { kind: 'neutron', multiplier: 6 } }).fuelRequiredFromPrevious - 5.94) <= 0.02)
  assert.equal(hop(479.029, 43.113692).boostScenarios.neutron.reachable, true, 'the neutron scenario is 6x for the Mk II drive')
})
