const { execFileSync } = require('node:child_process')
const fs = require('node:fs')
const path = require('node:path')

// Community stock reference. The upstream data is attributed to Frontier.
const revision = '0db9234b5b9ce8c939ea84133d7ce336eea88e27'

// 13 December: the size 8 Mk II SCO drive is in the pinned revision, but
// without an edID. Its identity comes from the pinned FDevIDs outfitting
// row with the same symbol (exactly one); its constants were validated
// against ten physical FSDJump records of 13 December 2026 (fuel within
// 0.33 %) and the game's Loadout MaxJumpRange 86.3369.
const identifiedBySymbol = new Set(['int_hyperdrive_overcharge_size8_class5_overchargebooster_mkii'])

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
    ['modules/standard/frame_shift_drive.json', 'fsd', /^int_hyperdrive_(?:overcharge_)?size[2-7]_class[1-5]$|^int_hyperdrive_overcharge_size8_class5_overchargebooster_mkii$/, {
      optimalMass: 'optmass', maxFuelPerJump: 'maxfuel', fuelMultiplier: 'fuelmul', fuelPower: 'fuelpower'
    }],
    ['modules/internal/guardian_fsd_booster.json', 'gfsb', /^int_guardianfsdbooster_size[1-5]$/, { range: 'jumpboost' }]
  ]
  const modules = {}
  const ids = new Set()
  for (const [file, group, pattern, fields] of groups) {
    for (const item of JSON.parse(read(file))[group]) {
      const symbol = item.symbol?.toLowerCase()
      const edID = item.edID ?? (identifiedBySymbol.has(symbol) ? identities.get(symbol) : undefined)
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

module.exports = { extract, revision }
