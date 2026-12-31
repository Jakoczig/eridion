const assert = require('node:assert/strict')
const fs = require('node:fs')
const path = require('node:path')
const { test } = require('node:test')

const root = path.join(__dirname, '../..')
const read = file => fs.readFileSync(path.join(root, file), 'utf8').replaceAll('\r\n', '\n')
const json = file => JSON.parse(read(file))
const strip = source => source.replace(/^import [^]*?from .*\n/gm, '').replace(/^export default /gm, '').replace(/^export /gm, '')
const blueprints = json('src/service/data/edcd/coriolis/blueprints.json')
const materials = json('src/service/data/edcd/fdevids/material.json')
const people = json('src/service/data/engineers.json')
const blueprint = symbol => blueprints.find(item => item.symbol === symbol)
const calc = () => {
  // eslint-disable-next-line no-new-func
  return new Function(strip(read('src/client/lib/engineering-calc.js')) + ';return { buildEngineerRoute, moduleGrades, routeBlueprintLabel }')()
}
const contracts = catalog => {
  // eslint-disable-next-line no-new-func
  return new Function('materialCatalog', 'materialUses', 'engineerCatalog', 'blueprintCatalog', 'traders', 'sources', 'prerequisites', 'unlockStations',
    strip(read('scripts/build/g4b-engineering.js')) + ';return engineeringContracts')(materials, {}, people, catalog, [], {}, {}, {})
}

// 1.0.2 (B02). The inherited list kept the engineers of one module type per
// shared blueprint, so most engineers of the weapon blueprints were missing.
test('a shared blueprint names the engineers of every module type', () => {
  const overcharged = blueprint('Weapon_Overcharged').engineers
  assert.deepEqual(overcharged['The Sarge'].modules, { Cannon: ['1', '2', '3', '4', '5'] })
  assert.deepEqual(overcharged["Tod 'The Blaster' McQuinn"].modules, { Cannon: ['1', '2'], 'Fragment Cannon': ['1', '2', '3'], 'Multi-Cannon': ['1', '2', '3', '4', '5'] })
  assert.deepEqual(overcharged['Broo Tarquin'].modules, { 'Beam Laser': ['1', '2', '3', '4', '5'], 'Burst Laser': ['1', '2', '3', '4', '5'], 'Pulse Laser': ['1', '2', '3', '4', '5'] })
  assert.deepEqual(overcharged['The Dweller'], { grades: ['1', '2', '3', '4'], modules: { 'Beam Laser': ['1', '2', '3'], 'Burst Laser': ['1', '2', '3'], 'Pulse Laser': ['1', '2', '3', '4'] } })
  assert.ok(overcharged['Bill Turner'].modules['Plasma Accelerator'])
  // One module type, one list: nothing to tell apart.
  assert.deepEqual(blueprint('FSD_LongRange').engineers['Felicity Farseer'], { grades: ['1', '2', '3', '4', '5'] })
  assert.equal(blueprint('FSD_LongRange').moduleTypes, undefined)
})

test('every engineer of a blueprint is a known one and every ship engineer has blueprints', () => {
  const known = new Set(people.map(item => item.name))
  const named = new Set(blueprints.flatMap(item => Object.keys(item.engineers)))
  for (const name of named) assert.ok(known.has(name), name)
  for (const name of ['Petra Olmanova', 'Mel Brandon', 'Marsha Hicks', 'Etienne Dorn', 'Chloe Sedesi']) assert.ok(named.has(name), name)
})

test('the material uses are the blueprints\' own recipes', () => {
  const names = new Set(materials.map(item => item.name))
  for (const item of blueprints) for (const [grade, value] of Object.entries(item.grades)) for (const [name, cost] of Object.entries(value.components)) assert.ok(names.has(name) && cost > 0, item.symbol + ' ' + grade + ' ' + name)
  const uses = json('src/service/data/material-uses.json')
  assert.equal(uses.length, materials.length)
  const pairs = list => list.sort().join('\n')
  assert.equal(
    pairs(uses.flatMap(item => item.blueprints.flatMap(use => use.grades.map(grade => [item.name, use.symbol, grade].join('|'))))),
    pairs(blueprints.flatMap(item => Object.entries(item.grades).flatMap(([grade, value]) => Object.keys(value.components).map(name => [name, item.symbol, grade].join('|')))))
  )
})

test('recipes that differ from the pinned source are the reviewed ones', () => {
  const recipe = (symbol, grade) => blueprint(symbol).grades[grade].components
  assert.deepEqual(recipe('ShieldCellBank_Rapid', 4), { Chromium: 1, 'Electrochemical Arrays': 1, 'Thermic Alloys': 1 })
  assert.deepEqual(recipe('Armour_Explosive', 3), { 'Salvaged Alloys': 1, Vanadium: 1, Zirconium: 1 })
  assert.deepEqual(recipe('FSDinterdictor_Expanded', 5), { 'Classified Scan Fragment': 1, 'Eccentric Hyperspace Trajectories': 1, 'Mechanical Components': 1 })
  assert.deepEqual(blueprint('Misc_HeatSinkCapacity').grades[1].features['Ammo Maximum'].value, [0.5, 0.5], 'the pinned source rounds a display value')
  assert.equal(blueprint('CargoRack_IncreasedCapacity'), undefined, 'sold finished; no engineer makes it')
})

const source = (modules, list) => file => JSON.stringify({ 'modifications/modules.json': modules, 'modifications/blueprints.json': list, 'modifications/modifications.json': { mass: { type: 'percentage', method: 'multiplicative', higherbetter: false } } }[file] ?? Object.fromEntries(Object.keys(modules).map(group => [group, []])))

test('every module type is one the pinned module list has', () => {
  const { moduleTypes } = require('../../scripts/build/generate-engineering-data.cjs')
  const symbols = read('go/internal/catalog/outfitting.csv').split('\n').slice(1).map(line => line.split(',')[1]?.toLowerCase()).filter(Boolean)
  const types = new Map(Object.values(moduleTypes))
  for (const [name, pattern] of types) assert.ok(symbols.some(symbol => new RegExp(pattern).test(symbol)), name)
  for (const symbol of symbols) assert.ok([...types.values()].filter(pattern => new RegExp(pattern).test(symbol)).length < 2, symbol)
})

test('the generator refuses what it cannot identify', () => {
  const { build } = require('../../scripts/build/generate-engineering-data.cjs')
  const grade = (...engineers) => ({ grades: { 1: { engineers } } })
  const list = { Weapon_Test: { fdname: 'Weapon_Test', name: 'Test', modulename: ['Weapon'], grades: { 1: { components: { Iron: 1 }, features: { mass: [-0.1, -0.2] } } } } }
  const result = build(source({ bl: { blueprints: { Weapon_Test: grade('Broo Tarquin') } }, c: { blueprints: { Weapon_Test: grade('The Sarge') } } }, list), { reviewed: false })
  assert.deepEqual(result[0].engineers, { 'Broo Tarquin': { grades: ['1'], modules: { 'Beam Laser': ['1'] } }, 'The Sarge': { grades: ['1'], modules: { Cannon: ['1'] } } })
  assert.deepEqual(result[0].grades[1].features, { Mass: { value: [-0.1, -0.2], type: 'percentage', method: 'multiplicative', improvement: true } })
  assert.throws(() => build(source({ bl: { blueprints: { Weapon_Test: grade('Nobody') } } }, list), { reviewed: false }), /Unknown engineer: Nobody/)
  assert.throws(() => build(source({ bl: { blueprints: { Weapon_Test: grade('Broo Tarquin') } }, zz: { blueprints: { Weapon_Test: grade('The Sarge') } } }, list), { reviewed: false }), /Unknown module type: zz/)
  list.Weapon_Test.grades[1].components = { Unobtainium: 1 }
  assert.throws(() => build(source({ bl: { blueprints: { Weapon_Test: grade('Broo Tarquin') } } }, list), { reviewed: false }), /Unknown material: Unobtainium/)
})

const snapshot = modules => ({ ship: { modules }, engineersReported: true, engineers: [['The Sarge', 5], ['Broo Tarquin', 5], ["Tod 'The Blaster' McQuinn", 5], ['Petra Olmanova', 5], ['Etienne Dorn', 5]].map(([name, rank]) => ({ name, rank, progress: 'Unlocked' })) })
const fitted = (slot, symbol) => ({ [slot]: { slot, symbol, name: symbol } })
const engineers = getEngineers => getEngineers(snapshot({}))

test('the engineer route visits an engineer who does the fitted module', () => {
  const api = contracts(blueprints)
  const { buildEngineerRoute, routeBlueprintLabel } = calc()
  const route = (modules, item) => buildEngineerRoute([{ type: 'engineering', grade: 5, ...item }], api.getBlueprints(snapshot(modules)), engineers(api.getEngineers), [0, 0, 0]).filter(stop => stop.type === 'engineer')
  const weapon = { blueprintSymbol: 'Weapon_Overcharged' }
  const cannon = route(fitted('LargeHardpoint1', 'Hpt_Cannon_Gimbal_Large'), weapon)
  assert.deepEqual(cannon.map(stop => stop.engineerName), ['The Sarge'])
  assert.equal(routeBlueprintLabel(cannon[0].blueprints[0]), 'Overcharged Weapon G5 (Cannon)')
  const beam = route(fitted('LargeHardpoint1', 'hpt_beamlaser_gimbal_large'), weapon)
  assert.deepEqual(beam.map(stop => stop.engineerName), ['Broo Tarquin'])
  assert.equal(routeBlueprintLabel(beam[0].blueprints[0]), 'Overcharged Weapon G5 (Beam Laser, Burst Laser, Pulse Laser)')
  // A goal set for one slot uses that slot's module, not the other one.
  const both = { ...fitted('TinyHardpoint1', 'hpt_heatsinklauncher_turret_tiny'), ...fitted('TinyHardpoint2', 'hpt_cloudscanner_size0_class5') }
  assert.deepEqual(route(both, { blueprintSymbol: 'Misc_LightWeight', moduleSlot: 'TinyHardpoint1' }).map(stop => stop.engineerName), ['Petra Olmanova'])
  assert.deepEqual(route(both, { blueprintSymbol: 'Misc_LightWeight', moduleSlot: 'TinyHardpoint2' }).map(stop => stop.engineerName), ['Etienne Dorn'])
  // Nothing suitable fitted: any engineer of the blueprint, as before.
  assert.equal(route({}, weapon).length, 1)
  assert.equal(route(fitted('LargeHardpoint1', 'hpt_mininglaser_fixed_medium'), weapon).length, 1)
  // The game calls an overcharged multi-cannon by the same blueprint name.
  assert.deepEqual(route(fitted('LargeHardpoint1', 'hpt_multicannon_gimbal_large'), weapon).map(stop => stop.engineerName), ["Tod 'The Blaster' McQuinn"])
  assert.equal(routeBlueprintLabel({ name: 'Long Range FSD', grade: 5 }), 'Long Range FSD G5')
})

test('the blueprint page shows which modules an engineer does', () => {
  const { moduleGrades } = calc()
  assert.equal(moduleGrades(blueprint('Weapon_Overcharged').engineers["Tod 'The Blaster' McQuinn"]), 'Cannon 1–2, Fragment Cannon 1–3, Multi-Cannon 1–5')
  assert.equal(moduleGrades(blueprint('Weapon_Overcharged').engineers['The Sarge']), 'Cannon 1–5')
  assert.equal(moduleGrades({ grades: ['1'], modules: { Cannon: ['1'] } }), 'Cannon 1')
  assert.equal(moduleGrades(blueprint('FSD_LongRange').engineers['Felicity Farseer']), '')
  assert.match(read('src/client/pages/eng/blueprints.js'), /moduleGrades\(selectedBlueprint\?\.engineers\[engineer\]\)/)
})

test('the planner does not judge another ship by the fitted modules', () => {
  const planner = read('src/client/pages/eng/material-planner.js')
  assert.match(planner, /isViewingInactiveShip \? loadedBlueprints\.map\(\(\{ fitted, \.\.\.blueprint \}\) => blueprint\) : loadedBlueprints/)
  // Boarding another ship changes what is fitted.
  assert.match(planner, /setWishlist\(getWishlist\(id\)\)\n {6}setBlueprints\(\(await sendEvent\('getBlueprints'\)\) \?\? \[\]\)/)
})
