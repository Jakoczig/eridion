const { execFileSync } = require('node:child_process')
const fs = require('node:fs')
const path = require('node:path')

// Community stock reference. The upstream data is attributed to Frontier.
const revision = '0db9234b5b9ce8c939ea84133d7ce336eea88e27'

// Records of the pinned revision without a usable edID (none, a placeholder or
// another module's number). Their identity is the pinned FDevIDs outfitting
// row with the same symbol, which must be the only one. Each was reviewed:
// - the size 8 Mk II SCO drive (13 December) against ten physical FSDJump
//   records (fuel within 0.33 %) and the game's Loadout MaxJumpRange 86.3369;
// - the others (31 December) against EDSY's published figures of 10 December
//   2026, which agree in every value used here. The 8E SCO drive also gives
//   the game's MaxJumpRange of two stock Caspian Explorers.
// Not listed, because the two sources disagree: the small turreted
// Sub-Surface Displacement Missile.
const identifiedBySymbol = new Set([
  'int_hyperdrive_overcharge_size8_class1',
  'int_hyperdrive_overcharge_size8_class2',
  'int_hyperdrive_overcharge_size8_class3',
  'int_hyperdrive_overcharge_size8_class4',
  'int_hyperdrive_overcharge_size8_class5',
  'int_hyperdrive_overcharge_size8_class5_overchargebooster_mkii',
  'int_mkiiagileboost_engine_size5_class5',
  'int_expmodulestabiliser_size5_class3',
  'hpt_mining_subsurfdispmisle_fixed_small',
  'hpt_mining_subsurfdispmisle_fixed_medium',
  'hpt_mining_subsurfdispmisle_turret_medium',
  'hpt_mining_seismchrgwarhd_fixed_medium'
])

// The numeric ID of an upstream record; undefined when it has none.
function identify (item, identities) {
  const symbol = item.symbol?.toLowerCase()
  return identifiedBySymbol.has(symbol) ? identities.get(symbol) ?? undefined : item.edID ?? undefined
}

function fdevIDs () {
  const csv = fs.readFileSync(path.join(__dirname, '../../go/internal/catalog/outfitting.csv'), 'utf8')
  const bySymbol = new Map()
  for (const row of csv.split(/\r?\n/).slice(1)) {
    const [id, symbol] = row.split(',')
    if (!symbol) continue
    const key = symbol.toLowerCase()
    bySymbol.set(key, bySymbol.has(key) ? null : Number(id))
  }
  return bySymbol
}

function extract (read, identities = fdevIDs()) {
  const groups = [
    ['modules/standard/frame_shift_drive.json', 'fsd', /^int_hyperdrive_(?:overcharge_)?size[2-7]_class[1-5]$|^int_hyperdrive_overcharge_size8_class[1-5](?:_overchargebooster_mkii)?$/, {
      optimalMass: 'optmass', maxFuelPerJump: 'maxfuel', fuelMultiplier: 'fuelmul', fuelPower: 'fuelpower'
    }],
    ['modules/internal/guardian_fsd_booster.json', 'gfsb', /^int_guardianfsdbooster_size[1-5]$/, { range: 'jumpboost' }]
  ]
  const modules = {}
  const ids = new Set()
  for (const [file, group, pattern, fields] of groups) {
    for (const item of JSON.parse(read(file))[group]) {
      const symbol = item.symbol?.toLowerCase()
      const edID = identify(item, identities)
      if (!pattern.test(symbol) || edID == null) continue
      if (Object.hasOwn(modules, symbol) || !Number.isSafeInteger(edID) || edID <= 0 || ids.has(edID)) {
        throw Error('Ambiguous stock module identity: ' + symbol)
      }
      const entry = { id: edID }
      for (const [name, field] of Object.entries(fields)) {
        if (!Number.isFinite(item[field]) || item[field] <= 0) throw Error('Missing stock attribute for ' + symbol + ': ' + field)
        entry[name] = item[field]
      }
      ids.add(edID)
      modules[symbol] = entry
    }
  }
  return { revision, modules: Object.fromEntries(Object.entries(modules).sort(([a], [b]) => a.localeCompare(b, 'en'))) }
}

if (require.main === module) {
  const checkout = process.argv[2]
  if (!checkout) throw Error('Pass a local checkout of EDCD/coriolis-data')
  const read = file => execFileSync('git', ['-C', checkout, 'show', revision + ':' + file], { encoding: 'utf8' })
  fs.writeFileSync(path.join(__dirname, 'g4c-fsd-stock.json'), JSON.stringify(extract(read), null, 2) + '\n')
}

module.exports = { extract, fdevIDs, identify, revision }
