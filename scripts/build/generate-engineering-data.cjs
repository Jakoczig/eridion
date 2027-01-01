const { execFileSync } = require('node:child_process')
const fs = require('node:fs')
const path = require('node:path')
const { revision } = require('./generate-fsd-reference.cjs')

// Community engineering reference: blueprints, their recipes and engineers.
// The upstream data is attributed to Frontier. Run it with a local checkout of
// EDCD/coriolis-data; it reads the pinned revision only.
const data = path.join(__dirname, '../../src/service/data')
const local = file => JSON.parse(fs.readFileSync(path.join(data, file), 'utf8'))

// Feature names as the inherited build wrote them. Others keep their key.
const featureNames = {
  fallofffromrange: 'Damage Falloff Start',
  power: 'Power Draw',
  range: 'Maximum Range',
  optmass: 'Optimal Mass',
  optmul: 'Optimal Multiplier',
  thermload: 'Thermal Load',
  thermres: 'Thermal Resistance',
  explres: 'Explosive Resistance',
  kinres: 'Kinetic Resistance',
  hullboost: 'Hull Boost',
  hullreinforcement: 'Hull Reinforcement',
  shotspeed: 'Shot Speed',
  pgen: 'Power Generation',
  eff: 'Heat Efficiency',
  reload: 'Reload Time',
  ammo: 'Ammo Maximum',
  mass: 'Mass',
  bust: 'Burst',
  burstrof: 'Burst Rate Of Fire',
  boot: 'Boot time',
  clip: 'Ammo Clip Size',
  distdraw: 'Distributer Draw',
  damage: 'Damage',
  facinglimit: 'Facing Limit',
  ranget: 'Range',
  proberadius: 'Probe Radius',
  scantime: 'Scan Time',
  angle: 'Scan Angle',
  falloff: 'Damage Falloff',
  piercing: 'Armour Piercing',
  shieldboost: 'Shield Boost',
  rof: 'Rate of Fire',
  shieldreinforcement: 'Shield Reinforcement',
  engcap: 'Engines Capacity',
  engrate: 'Engines Recharge',
  syscap: 'Systems Capacity',
  sysrate: 'Systems Recharge',
  wepcap: 'Weapons Capacity',
  weprate: 'Weapons Recharge',
  spinup: 'Spin Up Time',
  integrity: 'Integrity',
  jitter: 'Jitter',
  burst: 'Burst',
  duration: 'Duration',
  brokenregen: 'Broken Regeneration Rate',
  maxmass: 'Maximum Mass',
  maxmul: 'Maximum Multipler',
  maxmulacceleration: 'Maximum Acceleration Multiplier',
  maxmulrotation: 'Maximum Rotation Multiplier',
  maxmulspeed: 'Maximum Speed Multiplier',
  minmass: 'Minimum Mass',
  minmul: 'Minimum Multiplier',
  minmulacceleration: 'Minimum Accelleration Multiplier',
  minmulrotation: 'Minimum Rotation Multiplier',
  minmulspeed: 'Minimum Speed Multiplier',
  optmulacceleration: 'Optimal Accelleration Multiplier',
  optmulrotation: 'Optimal Rotation Multiplier'
}

// Module types a blueprint fits: upstream group, name, and the journal symbols
// of that type. Different engineers make some blueprints for each type.
const moduleTypes = {
  am: ['Auto Field-Maintenance Unit', '^int_repairer_'],
  bh: ['Armour', '_armour_'],
  bsg: ['Bi-Weave Shield Generator', '^int_shieldgenerator_.*_fast$'],
  psg: ['Prismatic Shield Generator', '^int_shieldgenerator_.*_strong$'],
  sg: ['Shield Generator', '^int_shieldgenerator_(?!.*_(fast|strong)$)'],
  cc: ['Collector Limpet Controller', '^int_dronecontrol_collection_'],
  fi: ['Frame Shift Drive Interdictor', '^int_fsdinterdictor_'],
  fs: ['Fuel Scoop', '^int_fuelscoop_'],
  fsd: ['Frame Shift Drive', '^int_hyperdrive_'],
  fx: ['Fuel Transfer Limpet Controller', '^int_dronecontrol_fueltransfer_'],
  hb: ['Hatch Breaker Limpet Controller', '^int_dronecontrol_resourcesiphon'],
  hr: ['Hull Reinforcement Package', '^int_hullreinforcement_'],
  ls: ['Life Support', '^int_lifesupport_'],
  pc: ['Prospector Limpet Controller', '^int_dronecontrol_prospector_'],
  pd: ['Power Distributor', '^int_powerdistributor_'],
  pp: ['Power Plant', '^int_powerplant_'],
  rf: ['Refinery', '^int_refinery_'],
  s: ['Sensors', '^int_sensors_'],
  sb: ['Shield Booster', '^hpt_shieldbooster_'],
  scb: ['Shield Cell Bank', '^int_shieldcellbank_'],
  ss: ['Detailed Surface Scanner', '^int_detailedsurfacescanner'],
  t: ['Thrusters', '^int_engine_'],
  bl: ['Beam Laser', '^hpt_beamlaser_'],
  ul: ['Burst Laser', '^hpt_pulselaserburst_'],
  pl: ['Pulse Laser', '^hpt_pulselaser_'],
  c: ['Cannon', '^hpt_cannon_'],
  fc: ['Fragment Cannon', '^hpt_slugshot_'],
  mc: ['Multi-Cannon', '^hpt_multicannon_'],
  advmc: ['Multi-Cannon', '^hpt_multicannon_'],
  mr: ['Missile Rack', '^hpt_(basic|drunk|dumbfire)missilerack_(?!.*_advanced$)'],
  amr: ['Advanced Missile Rack', '^hpt_dumbfiremissilerack_.*_advanced$'],
  tp: ['Torpedo Pylon', '^hpt_advancedtorppylon_'],
  nl: ['Mine Launcher', '^hpt_minelauncher_'],
  pa: ['Plasma Accelerator', '^hpt_plasmaaccelerator_'],
  rg: ['Rail Gun', '^hpt_railgun_'],
  ch: ['Chaff Launcher', '^hpt_chafflauncher_'],
  csl: ['Caustic Sink Launcher', '^hpt_causticsinklauncher_'],
  ec: ['Electronic Countermeasure', '^hpt_electroniccountermeasure_'],
  hs: ['Heat Sink Launcher', '^hpt_heatsinklauncher_'],
  po: ['Point Defence', '^hpt_plasmapointdefence_'],
  cs: ['Manifest Scanner', '^hpt_cargoscanner_'],
  ws: ['Wake Scanner', '^hpt_cloudscanner_']
}
// The game removed the Kill Warrant Scanner in update 4.5.
const retiredGroups = new Set(['kw'])
const spelling = { 'Tod "The Blaster" McQuinn': "Tod 'The Blaster' McQuinn", 'Felicty Farseer': 'Felicity Farseer', 'Auto field mainentance unit': 'Auto field maintenance unit' }

// Corrections of the pinned revision (31 December 2026). Each names the value
// it replaces, so a changed pin is noticed. PROVENANCE.md has the evidence.
const recipes = [
  ['ShieldCellBank_Rapid', 4, { 'Hybrid Capacitors': 1, 'Precipitated Alloys': 1, Sulphur: 1 }, { Chromium: 1, 'Electrochemical Arrays': 1, 'Thermic Alloys': 1 }],
  ['Armour_Explosive', 3, { 'Salvaged Alloys': 1, Vanadium: 1 }, { 'Salvaged Alloys': 1, Vanadium: 1, Zirconium: 1 }]
]
const features = [['Misc_HeatSinkCapacity', 1, 'ammo', [0.49, 0.49], [0.5, 0.5]]]
// Upstream no longer says whether more is better. It is: damage falls off later.
const higherIsBetter = { fallofffromrange: true }
// Sold finished by technology brokers; upstream has no recipe or engineer.
const omitted = new Set(['CargoRack_IncreasedCapacity'])

const same = (a, b) => JSON.stringify(a) === JSON.stringify(b)
const byKey = value => Object.fromEntries(Object.entries(value).sort(([a], [b]) => a < b ? -1 : 1))

function correct (blueprints, modules) {
  for (const [symbol, grade, before, after] of recipes) {
    const target = blueprints[symbol].grades[grade]
    if (!same(byKey(target.components), before)) throw Error('Pinned recipe changed: ' + symbol)
    target.components = after
  }
  for (const [symbol, grade, feature, before, after] of features) {
    const target = blueprints[symbol].grades[grade].features
    if (!same(target[feature], before)) throw Error('Pinned feature changed: ' + symbol)
    target[feature] = after
  }
  // Upstream gives the manifest scanner the engineers of the ship's sensors.
  // In the game all utility scanners have the same ones.
  if (!modules.cs.blueprints.Misc_LightWeight.grades[1].engineers.includes('Hera Tani')) throw Error('Pinned manifest scanner engineers changed')
  for (const symbol of Object.keys(modules.cs.blueprints)) modules.cs.blueprints[symbol] = modules.ws.blueprints[symbol]
}

// The game writes one blueprint name for both of upstream's overcharged
// weapon blueprints (cannon and multi-cannon), and their recipes are equal. So
// the blueprint with the game's name has the engineers of both.
function engineersOf (symbol, modules, blueprints, known) {
  const names = Object.keys(blueprints).filter(name => name === symbol || blueprints[name].fdname === symbol)
  const lists = Object.entries(modules).filter(([group]) => !retiredGroups.has(group)).flatMap(([group, value]) => names.filter(name => value.blueprints?.[name]).map(name => [group, value.blueprints[name]])).map(([group, blueprint]) => {
    const engineers = {}
    for (const [grade, entry] of Object.entries(blueprint.grades)) {
      for (const upstream of entry.engineers) {
        const name = spelling[upstream] ?? upstream
        if (!known.has(name)) throw Error('Unknown engineer: ' + name)
        ;(engineers[name] ??= []).push(grade)
      }
    }
    return [group, engineers]
  })
  const shared = new Set(lists.map(([, engineers]) => JSON.stringify(byKey(engineers)))).size > 1
  const result = {}
  const types = {}
  for (const [group, engineers] of lists) {
    if (!moduleTypes[group]) throw Error('Unknown module type: ' + group)
    types[moduleTypes[group][0]] = moduleTypes[group][1]
    for (const [name, grades] of Object.entries(engineers)) {
      const entry = (result[name] ??= shared ? { grades: [], modules: {} } : { grades: [] })
      entry.grades = [...new Set([...entry.grades, ...grades])].sort()
      if (shared) entry.modules[moduleTypes[group][0]] = grades
    }
  }
  return { engineers: result, moduleTypes: types }
}

function build (read, { reviewed = true } = {}) {
  const upstream = name => JSON.parse(read('modifications/' + name + '.json'))
  const [modules, blueprints, modifications] = ['modules', 'blueprints', 'modifications'].map(upstream)
  const people = new Set(local('engineers.json').map(item => item.name))
  const materials = new Set(local('edcd/fdevids/material.json').map(item => item.name))
  if (reviewed) correct(blueprints, modules)
  return Object.entries(blueprints).filter(([symbol]) => !omitted.has(symbol)).map(([symbol, blueprint]) => ({
    fdname: blueprint.fdname,
    grades: Object.fromEntries(Object.entries(blueprint.grades).map(([grade, value]) => {
      for (const name of Object.keys(value.components)) if (!materials.has(name)) throw Error('Unknown material: ' + name)
      return [grade, {
        ...value,
        features: Object.fromEntries(Object.entries(value.features).map(([key, range]) => {
          const { type, method, higherbetter = higherIsBetter[key] } = modifications[key]
          if (typeof higherbetter !== 'boolean') throw Error('Unknown direction: ' + key)
          return [featureNames[key] ?? key, { value: range, type, method, improvement: (Math.max(...range) > 0 && higherbetter === true) || (Math.min(...range) < 0 && higherbetter === false) }]
        }))
      }]
    })),
    id: blueprint.id,
    modulename: blueprint.modulename.map(name => spelling[name] ?? name),
    name: blueprint.name,
    symbol,
    ...engineersOf(symbol, modules, blueprints, people)
  }))
}

function materialUses (blueprints) {
  return local('edcd/fdevids/material.json').map(material => ({
    symbol: material.symbol,
    name: material.name,
    blueprints: blueprints.map(({ symbol, name, grades }) => ({
      symbol, name, grades: Object.keys(grades).filter(grade => grades[grade].components[material.name])
    })).filter(item => item.grades.length > 0)
  }))
}

if (require.main === module) {
  const checkout = process.argv[2]
  if (!checkout) throw Error('Pass a local checkout of EDCD/coriolis-data')
  const blueprints = build(file => execFileSync('git', ['-C', checkout, 'show', revision + ':' + file], { encoding: 'utf8', maxBuffer: 1 << 26 }))
  fs.writeFileSync(path.join(data, 'edcd/coriolis/blueprints.json'), JSON.stringify(blueprints, null, 2))
  fs.writeFileSync(path.join(data, 'material-uses.json'), JSON.stringify(materialUses(blueprints), null, 2))
}

module.exports = { build, materialUses, moduleTypes }
