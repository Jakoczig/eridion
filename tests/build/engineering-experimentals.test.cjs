const assert = require('node:assert/strict')
const fs = require('node:fs')
const path = require('node:path')
const { test } = require('node:test')

const root = path.join(__dirname, '../..')
const read = file => fs.readFileSync(path.join(root, file), 'utf8').replaceAll('\r\n', '\n')
// eslint-disable-next-line no-new-func
const { getModuleExperimentals, lists } = new Function(read('src/service/data/engineering-experimentals.js').replace(/^export \{.*$/gm, '').replace(/^export /gm, '') +
  ';return { getModuleExperimentals, lists: CATEGORY_EXPERIMENTALS }')()
const [header, ...rows] = read('go/internal/catalog/outfitting.csv').trim().split('\n').map(line => line.split(','))
const modules = rows.map(row => Object.fromEntries(header.map((name, index) => [name, row[index]])))

// The name of a module in the pinned list, and its list of effects.
const expected = {
  'Beam Laser': 'BEAM_LASER',
  'Burst Laser': 'BURST_LASER',
  'Pulse Laser': 'PULSE_LASER',
  'Multi-Cannon': 'MULTI_CANNON',
  Cannon: 'CANNON',
  'Fragment Cannon': 'FRAGMENT_CANNON',
  'Missile Rack': 'DUMBFIRE_MISSILE_RACK',
  'Seeker Missile Rack': 'SEEKER_MISSILE_RACK',
  'Torpedo Pylon': 'TORPEDO_PYLON',
  'Mine Launcher': 'MINE_LAUNCHER',
  'Plasma Accelerator': 'PLASMA_ACCELERATOR',
  'Rail Gun': 'RAIL_GUN',
  'Power Plant': 'POWER_PLANT',
  'Lightweight Alloy': 'ARMOUR',
  'Hull Reinforcement Package': 'HULL_REINFORCEMENT_PACKAGE',
  'Shield Cell Bank': 'SHIELD_CELL_BANK',
  'Shield Booster': 'SHIELD_BOOSTER',
  'Shield Generator': 'SHIELD_GENERATOR',
  'Bi-Weave Shield Generator': 'SHIELD_GENERATOR',
  'Frame Shift Drive': 'FRAME_SHIFT_DRIVE',
  'Frame Shift Drive (SCO)': 'FRAME_SHIFT_DRIVE',
  Thrusters: 'THRUSTERS',
  'Power Distributor': 'POWER_DISTRIBUTOR'
}

test('every list of experimental effects reaches the modules it is for', () => {
  assert.deepEqual([...new Set(Object.values(expected))].sort(), Object.keys(lists).sort())
  const wrong = []
  for (const [name, list] of Object.entries(expected)) {
    const found = modules.filter(item => item.name === name)
    assert.ok(found.length > 0, name + ' is not in the pinned list')
    for (const { symbol } of found) {
      if (getModuleExperimentals(symbol).map(item => item.key).join() !== lists[list].join()) wrong.push(`${name}: ${symbol}`)
    }
  }
  assert.deepEqual(wrong, [])
})

test('modules without experimental effects get none', () => {
  for (const name of ['Cargo Rack', 'Fuel Scoop', 'Frame Shift Drive Interdictor', 'Mining Laser', 'Chaff Launcher', 'Guardian Hybrid Power Plant']) {
    for (const { symbol } of modules.filter(item => item.name === name)) assert.deepEqual(getModuleExperimentals(symbol), [], symbol)
  }
})
