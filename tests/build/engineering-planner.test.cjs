const assert = require('node:assert/strict')
const fs = require('node:fs')
const path = require('node:path')
const { test } = require('node:test')

const root = path.join(__dirname, '../..')
const read = file => fs.readFileSync(path.join(root, file), 'utf8').replaceAll('\r\n', '\n')
const json = file => JSON.parse(read(file))
const strip = source => source.replace(/^import [^]*?from .*\n/gm, '').replace(/^export default /gm, '').replace(/^export /gm, '')
const catalog = json('src/service/data/edcd/coriolis/blueprints.json')
const people = json('src/service/data/engineers.json')
// eslint-disable-next-line no-new-func
const calc = new Function(strip(read('src/client/lib/engineering-calc.js')) + ';return { buildEngineerRoute, generateSmartRoute, routeBlueprintLabel, planEngineeringGoals: typeof planEngineeringGoals === "function" ? planEngineeringGoals : () => [], blueprintsForShip: typeof blueprintsForShip === "function" ? blueprintsForShip : list => list }')()
// eslint-disable-next-line no-new-func
const contracts = new Function('materialCatalog', 'materialUses', 'engineerCatalog', 'blueprintCatalog', 'traders', 'sources', 'prerequisites', 'unlockStations',
  strip(read('scripts/build/g4b-engineering.js')) + ';return engineeringContracts')(json('src/service/data/edcd/fdevids/material.json'), {}, people, catalog, [], {}, {}, {})

// 1.0.2 review (R02). The modules are as the host sends them: `class` is set
// for a module its catalogue has.
const part = (slot, symbol, name, size = 3) => ({ slot, symbol, name, ...(size ? { class: size } : {}) })
const cannon = slot => part(slot, 'hpt_cannon_gimbal_large', 'Cannon')
const beam = slot => part(slot, 'hpt_beamlaser_gimbal_large', 'Beam Laser')
const roster = people.map(item => ({ id: item.id, name: item.name, rank: 5, progress: 'Unlocked' }))
const snapshot = modules => ({ shipId: 'ship-a', ship: { modules: Object.fromEntries(modules.map(item => [item.slot, item])) }, engineersReported: true, engineers: roster })
const makes = (engineer, symbol, type, grade) => catalog.find(item => item.symbol === symbol).engineers[engineer.name]?.modules?.[type]?.includes(String(grade))
const goal = (blueprintSymbol, grade, moduleSlot) => ({ id: blueprintSymbol, type: 'engineering', blueprintSymbol, grade, ...(moduleSlot ? { moduleSlot } : {}) })

function plan (modules, item, { without = () => false } = {}) {
  const input = snapshot(modules)
  const blueprints = calc.blueprintsForShip(contracts.getBlueprints(input), 'ship-a')
  const engineers = contracts.getEngineers(input).filter(engineer => !without(engineer))
  const wishlist = [item].flat()
  const stops = calc.buildEngineerRoute(wishlist, blueprints, engineers, [0, 0, 0]).filter(stop => stop.type === 'engineer')
  const smart = calc.generateSmartRoute({ allocatedShortfalls: [], engineers, wishlist, blueprints, materialSources: {}, materialTraders: {}, currentPos: [0, 0, 0], enabledMethods: new Set() }).filter(stop => stop.type === 'engineer')
  assert.deepEqual(smart.map(stop => stop.engineerName), stops.map(stop => stop.engineerName), 'both routes visit the same engineers')
  const goals = calc.planEngineeringGoals(wishlist, blueprints, engineers, [0, 0, 0])
  // The warnings and the route come from one decision.
  assert.deepEqual([...new Set(goals.filter(item => item.engineer).map(item => item.engineer.name))].sort(), stops.filter(stop => stop.blueprints.length > 0).map(stop => stop.engineerName).sort())
  return { stops: stops.map(stop => stop.engineerName), notes: stops.flatMap(stop => stop.blueprints.map(item => item.note)), goals }
}

test('a cannon goal never goes to an engineer who does no cannons', () => {
  const without = engineer => makes(engineer, 'Weapon_Overcharged', 'Cannon', 5)
  assert.ok(roster.some(without), 'the data has a cannon specialist to leave out')
  for (const slot of ['LargeHardpoint1', undefined]) {
    const { stops, goals } = plan([cannon('LargeHardpoint1')], goal('Weapon_Overcharged', 5, slot), { without })
    assert.deepEqual(stops, [], 'the review found an engineer here who does no cannons')
    assert.equal(goals.length, 1)
    assert.equal(goals[0].engineer, null)
    assert.match(goals[0].note, /grade 5.*Cannon/)
  }
  assert.deepEqual(plan([cannon('LargeHardpoint1')], goal('Weapon_Overcharged', 5, 'LargeHardpoint1')).stops, ['The Sarge'])
})

test('a goal for one slot never uses the module of another slot', () => {
  const mining = part('LargeHardpoint1', 'hpt_mininglaser_fixed_medium', 'Mining Laser')
  const { stops, goals } = plan([mining, cannon('LargeHardpoint2')], goal('Weapon_Overcharged', 5, 'LargeHardpoint1'))
  assert.deepEqual(stops, [])
  assert.equal(goals[0].slot, 'LargeHardpoint1')
  assert.match(goals[0].note, /Mining Laser/)
  assert.deepEqual(plan([mining, cannon('LargeHardpoint2')], goal('Weapon_Overcharged', 5, 'LargeHardpoint2')).stops, ['The Sarge'])
})

test('a blueprint with one list of engineers is also held to its slot', () => {
  const rack = part('Slot02_Size6', 'int_cargorack_size6_class1', 'Cargo Rack')
  const shield = part('Slot01_Size7', 'int_shieldgenerator_size7_class5', 'Shield Generator')
  const refused = plan([rack, shield], goal('ShieldGenerator_Reinforced', 3, 'Slot02_Size6'))
  assert.deepEqual(refused.stops, [])
  assert.match(refused.goals[0].note, /Cargo Rack/)
  const taken = plan([rack, shield], goal('ShieldGenerator_Reinforced', 3, 'Slot01_Size7'))
  assert.equal(taken.stops.length, 1)
  assert.equal(taken.goals[0].note, undefined)
})

test('modules whose names only look right are not accepted', () => {
  const refused = [
    ['FSD_LongRange', part('Slot03_Size4', 'int_fsdinterdictor_size4_class5', 'Frame Shift Drive Interdictor')],
    ['PowerPlant_Boosted', part('PowerPlant', 'int_guardianpowerplant_size6', 'Guardian Hybrid Power Plant')],
    // A weapon named after the drive it stops, and an internal module named
    // after the weapons it serves. The symbol says what each of them is.
    ['FSD_LongRange', part('MediumHardpoint1', 'hpt_fsddestabiliserminelauncher_fixed_medium', 'FSD Destabiliser Mine Launcher', 2)],
    ['Weapon_HighCapacity', part('Slot04_Size3', 'int_expmodulestabiliser_size3_class3', 'Experimental Weapon Stabiliser')],
    ['FSD_LongRange', part('MediumHardpoint1', 'hpt_fixturelance_fixed_medium', 'FSD Fixturelance', 0)]
  ]
  for (const [symbol, item] of refused) assert.deepEqual(plan([item], goal(symbol, 3, item.slot)).stops, [], item.name)
})

test('a goal whose module is not known is said to be unconfirmed', () => {
  const unconfirmed = [
    ['nothing reported in the slot', [cannon('LargeHardpoint2')], goal('Weapon_Overcharged', 5, 'LargeHardpoint1')],
    ['nothing fitted takes it', [part('Slot01_Size7', 'int_cargorack_size6_class1', 'Cargo Rack')], goal('Weapon_Overcharged', 5)],
    ['ship not reported', [], goal('Weapon_Overcharged', 5)],
    ['module the catalogue does not have', [part('LargeHardpoint1', 'hpt_fixturelance_fixed_large', 'Fixturelance', 0)], goal('Weapon_Overcharged', 5, 'LargeHardpoint1')],
    ['module of an unconfirmed kind', [part('MainEngines', 'int_mkiiagileboost_engine_size5_class5', 'Mk II Agile Boost Thrusters')], goal('Engine_Dirty', 5, 'MainEngines')]
  ]
  for (const [name, modules, item] of unconfirmed) {
    const { stops, notes, goals } = plan(modules, item)
    assert.equal(stops.length, 1, name)
    assert.ok(notes[0], name)
    assert.equal(goals[0].note, notes[0], name)
  }
  // Every engineer of this blueprint does every module it fits.
  assert.deepEqual(plan([], goal('FSD_LongRange', 5)).notes, [undefined])
  assert.deepEqual(plan([], goal('FSD_LongRange', 5, 'FrameShiftDrive')).notes, [undefined], 'another ship in the selector')
})

test('a goal without a slot stays with the fitted types', () => {
  const both = plan([cannon('LargeHardpoint1'), beam('LargeHardpoint2')], goal('Weapon_Overcharged', 5))
  assert.equal(both.stops.length, 1)
  assert.match(both.notes[0], /Beam Laser.*Cannon/, 'either module may be meant')
  const cannons = plan([cannon('LargeHardpoint1'), cannon('LargeHardpoint2')], goal('Weapon_Overcharged', 5))
  assert.deepEqual(cannons, { ...cannons, stops: ['The Sarge'], notes: [undefined] })
})

test('a wishlist of an earlier version keeps working', () => {
  const { stops, goals } = plan([cannon('LargeHardpoint1')], [
    { id: '1', type: 'engineering', blueprintSymbol: 'weapon_overcharged', grade: 5, quantity: 1 },
    { id: '2', type: 'engineering', blueprintSymbol: 'Fixture_Removed', blueprintName: 'Removed', grade: 1 },
    { id: '3', type: 'engineer_unlock', engineerId: people.find(item => item.name === 'Felicity Farseer').id, engineerName: 'Felicity Farseer' }
  ])
  assert.deepEqual(stops.sort(), ['Felicity Farseer', 'The Sarge'].sort())
  assert.deepEqual(goals.map(item => [item.item.id, item.name, item.engineer?.name]), [['1', 'Overcharged Weapon', 'The Sarge'], ['2', 'Removed', undefined]])
  assert.match(goals[1].note, /no blueprint/i)
})

test('fitted modules count only for the ship they were read from', () => {
  const list = contracts.getBlueprints(snapshot([cannon('LargeHardpoint1')]))
  const fitted = (shipId, blueprints = list) => Object.keys(calc.blueprintsForShip(blueprints, shipId).find(item => item.symbol === 'Weapon_Overcharged').fitted ?? {})
  assert.deepEqual(fitted('ship-a'), ['LargeHardpoint1'])
  assert.deepEqual(fitted('ship-b'), [])
  assert.deepEqual(fitted(null), [])
  const unnamed = contracts.getBlueprints({ ...snapshot([cannon('LargeHardpoint1')]), shipId: '' })
  assert.deepEqual(fitted('', unnamed), [], 'the host does not know the ship')
})

// The two pages keep the wishlist of each ship; the host names the ship in use.
function wishlistStore () {
  const window = { WebSocket: { OPEN: 1 }, location: { reload () {} } }
  const storage = strip(read('scripts/build/g4b-wishlist.js'))
  const store = strip(read('src/client/lib/wishlist.js')).replaceAll('window.localStorage', 'wishlistStorage')
  // eslint-disable-next-line no-new-func
  return new Function('window', storage + store + ';return { hydrateWishlist, setWishlistTransport, getActiveShipId, setActiveShipId, getWishlist, activeShip: typeof activeShip === "function" ? activeShip : status => getActiveShipId() ?? status.shipId }')(window)
}

test('the ship the host reports is the active ship', async () => {
  const host = { revision: 1, shipId: 'ship-a', data: {} }
  const send = async (name, message) => {
    if (name === 'saveEngineeringWishlist') { host.data = message.data; return { revision: ++host.revision } }
    return JSON.parse(JSON.stringify(host))
  }
  const open = async shipId => {
    const page = wishlistStore()
    page.setWishlistTransport(send)
    await page.hydrateWishlist({ readyState: 1 }, send)
    const active = page.activeShip({ shipId })
    await new Promise(resolve => setImmediate(resolve))
    return [active, page.getActiveShipId()]
  }
  assert.deepEqual(await open('ship-a'), ['ship-a', 'ship-a'])
  assert.deepEqual(await open('ship-b'), ['ship-b', 'ship-b'], 'the first ship stayed the active one for good')
  assert.deepEqual(await open(''), ['ship-b', 'ship-b'], 'the last known ship while the host cannot tell')
  for (const page of ['material-planner', 'wishlist']) assert.match(read('src/client/pages/eng/' + page + '.js'), /= activeShip\(newShipStatus\)/, page)
})

test('goals saved from the blueprint page count', async () => {
  const saved = [{ id: '1', blueprintSymbol: 'FSD_LongRange', grade: 2, quantity: 1 }, { id: '2', type: 'engineer_unlock', engineerId: 1 }]
  const page = wishlistStore()
  await page.hydrateWishlist({}, async () => ({ revision: 1, shipId: 'ship-a', data: { 'daedalus_engineering_wishlist_ship-a': saved } }))
  assert.deepEqual(page.getWishlist('ship-a').map(item => item.type), ['engineering', 'engineer_unlock'])
  assert.match(read('src/client/pages/eng/blueprints.js'), /type: 'engineering', blueprintSymbol: selectedBlueprint\.symbol, blueprintName: selectedBlueprint\.name/)
})

test('a late answer cannot replace newer fitted modules', async () => {
  const planner = read('src/client/pages/eng/material-planner.js')
  const loader = planner.match(/function latestOnly [^]*?\n}\n/)?.[0]
  assert.ok(loader, 'the planner loads blueprints through one guarded function')
  // eslint-disable-next-line no-new-func
  const latestOnly = new Function(loader + ';return latestOnly')()
  const answers = []
  const shown = []
  const load = latestOnly(() => new Promise(resolve => answers.push(resolve)), value => shown.push(value))
  const [first, second] = [load(), load()]
  answers[1](['ship-b'])
  await second
  answers[0](['ship-a'])
  await first
  assert.deepEqual(shown, [['ship-b']])
  // Every load goes through it, also after a refit of the same ship.
  assert.equal(planner.split("sendEvent('getBlueprints')").length, 2)
  assert.match(planner, /if \(log\.event === 'Loadout'\) loadBlueprints\(\)/)
  assert.match(planner, /blueprintsForShip\(loadedBlueprints, viewShipId\)/)
})
