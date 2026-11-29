const assert = require('node:assert/strict')
const { execFileSync } = require('node:child_process')
const fs = require('node:fs')
const vm = require('node:vm')
const { test } = require('node:test')

const pin = '06a69635623c5bfacff51785a33fbb5f09948c9d'
const original = file => execFileSync('git', ['show', pin + ':' + file], { encoding: 'utf8' })
const handler = original('src/service/lib/event-handlers/exploration.js')
const projectRouteFuel = vm.runInNewContext(handler.slice(handler.indexOf('function getJumpFuelUse ('), handler.indexOf('// Colony exclusion radius')) + '\nprojectRouteFuel')
const valueModule = { exports: {} }
vm.runInNewContext(original('src/service/lib/exploration-value.js'), { module: valueModule })
const fits = { stock: { optimalMass: 1000, maxFuelPerJump: 5, fuelMultiplier: 0.01, fuelPower: 2 }, booster: { range: 5 } }
const source = fs.readFileSync('scripts/build/g4b-route.js', 'utf8').replaceAll('\r\n', '\n')
const { estimateBodies, estimateRoute } = vm.runInNewContext(source.replace(/^import .*\n/gm, '').replaceAll('export function', 'function') + '\n({estimateBodies, estimateRoute})', {
  value: valueModule.exports,
  modules: fits,
  projectRouteFuel
})

test('qualified route matches the pinned projection and unsupported inputs stay absent', () => {
  const route = [
    { system: 'Alpha', starClass: 'K', isCurrentSystem: true, isScoopable: true },
    { system: 'Beta', starClass: 'L', hopDistance: 25 }
  ]
  const evidence = { symbol: 'stock', dryMass: 200, availableFuel: 12, fuelCapacity: 16 }
  const view = { route, inSystemOnRoute: true, currentSystem: { name: 'Alpha' }, g4bFuelEvidence: evidence }
  const expected = projectRouteFuel(route, { ...evidence, ...fits.stock, currentMass: 212 }, 'Alpha')
  assert.equal(estimateRoute(view).route[1].fuelRemaining, expected.route[1].fuelRemaining)
  const boosted = projectRouteFuel(route, { ...evidence, ...fits.stock, currentMass: 212, guardianBoosterRange: 5 }, 'Alpha')
  assert.equal(estimateRoute({ ...view, g4bFuelEvidence: { ...evidence, booster: 'booster' } }).route[1].fuelRemaining, boosted.route[1].fuelRemaining)
  assert.equal(estimateRoute({ ...view, g4bFuelEvidence: { ...evidence, booster: 'unmatched' } }).route[1].fuelRemaining, undefined)
  assert.equal(estimateRoute({ ...view, g4bFuelEvidence: { ...evidence, engineered: true, optimalMass: 1200 } }).route[1].fuelRemaining, undefined)
  assert.equal(estimateRoute({ ...view, route: [route[0], { ...route[1], hopDistance: null }] }).route[1].fuelRemaining, undefined)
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
  assert.equal(Object.keys(catalogue.modules).length, 35)
  for (const [symbol, entry] of Object.entries(catalogue.modules)) {
    assert.equal(fdevRows.get(String(entry.id)), symbol)
    for (const quantity of Object.values(entry)) assert.ok(Number.isFinite(quantity) && quantity > 0)
  }
  const drive = catalogue.modules.int_hyperdrive_size5_class5
  assert.equal(drive.id, 128064122)
  assert.equal(drive.maxFuelPerJump, 5)
  assert.equal(catalogue.modules.int_guardianfsdbooster_size5.range, 10.5)
})
