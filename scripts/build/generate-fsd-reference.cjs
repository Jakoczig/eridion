const { execFileSync } = require('node:child_process')
const fs = require('node:fs')
const path = require('node:path')

// Community stock reference. The upstream data is attributed to Frontier.
const revision = '0db9234b5b9ce8c939ea84133d7ce336eea88e27'

const supplements = {
  int_hyperdrive_overcharge_size8_class5_overchargebooster_mkii: { id: 129038968, optimalMass: 4670, maxFuelPerJump: 6.8, fuelMultiplier: 0.011, fuelPower: 2.5025 }
}
const supplementSources = {
  int_hyperdrive_overcharge_size8_class5_overchargebooster_mkii: 'EDCD/coriolis-data master modules/standard/frame_shift_drive.json (read 2026-12-13); identity 129038968 from the FDevIDs outfitting catalogue; validated against ten physical FSDJump records of 13 December 2026 (fuel within 0.33%) and the game\'s Loadout MaxJumpRange 86.3369'
}

function extract (read) {
  const groups = [
    ['modules/standard/frame_shift_drive.json', 'fsd', /^int_hyperdrive_(?:overcharge_)?size[2-7]_class[1-5]$/, {
      optimalMass: 'optmass', maxFuelPerJump: 'maxfuel', fuelMultiplier: 'fuelmul', fuelPower: 'fuelpower'
    }],
    ['modules/internal/guardian_fsd_booster.json', 'gfsb', /^int_guardianfsdbooster_size[1-5]$/, { range: 'jumpboost' }]
  ]
  const modules = {}
  const ids = new Set()
  for (const [file, group, pattern, fields] of groups) {
    for (const item of JSON.parse(read(file))[group]) {
      const symbol = item.symbol?.toLowerCase()
      if (!pattern.test(symbol) || item.edID == null) continue
      if (Object.hasOwn(modules, symbol) || !Number.isSafeInteger(item.edID) || item.edID <= 0 || ids.has(item.edID)) {
        throw Error('Ambiguous stock module identity: ' + symbol)
      }
      const entry = { id: item.edID }
      for (const [name, field] of Object.entries(fields)) {
        if (!Number.isFinite(item[field]) || item[field] <= 0) throw Error('Missing stock attribute for ' + symbol + ': ' + field)
        entry[name] = item[field]
      }
      ids.add(item.edID)
      modules[symbol] = entry
    }
  }
  // 13 December: the size 8 Mk II SCO drive is newer than the pinned
  // revision. Reviewed supplement (source and physical validation recorded
  // in the output).
  for (const [symbol, entry] of Object.entries(supplements)) {
    if (Object.hasOwn(modules, symbol) || ids.has(entry.id)) throw Error('Supplement duplicates a stock module: ' + symbol)
    modules[symbol] = entry
  }
  return { revision, modules: Object.fromEntries(Object.entries(modules).sort(([a], [b]) => a.localeCompare(b, 'en'))), supplements: supplementSources }
}

if (require.main === module) {
  const checkout = process.argv[2]
  if (!checkout) throw Error('Pass a local checkout of EDCD/coriolis-data')
  const read = file => execFileSync('git', ['-C', checkout, 'show', revision + ':' + file], { encoding: 'utf8' })
  fs.writeFileSync(path.join(__dirname, 'g4c-fsd-stock.json'), JSON.stringify(extract(read), null, 2) + '\n')
}

module.exports = { extract, revision, supplements }
