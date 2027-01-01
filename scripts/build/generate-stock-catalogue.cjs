const { execFileSync } = require('node:child_process')
const fs = require('node:fs')
const path = require('node:path')
const { fdevIDs, identify, revision } = require('./generate-fsd-reference.cjs')

const checkout = process.argv[2]
if (!checkout) throw Error('Pass a local checkout of EDCD/coriolis-data')
const git = args => execFileSync('git', ['-C', checkout, ...args], { encoding: 'utf8' })
const csv = fs.readFileSync(path.join(__dirname, '../../go/internal/catalog/outfitting.csv'), 'utf8')
const ids = new Map(csv.split(/\r?\n/).map(row => {
  const [id, symbol] = row.split(',')
  return [Number(id), symbol?.toLowerCase()]
}))
const identities = fdevIDs()
const modules = {}
const conflicts = new Set()
for (const file of git(['ls-tree', '-r', '--name-only', revision, 'modules']).trim().split('\n')) {
  if (!file.endsWith('.json')) continue
  for (const group of Object.values(JSON.parse(git(['show', revision + ':' + file])))) {
    for (const item of group) {
      const id = identify(item, identities)
      const symbol = item.symbol?.toLowerCase()
      if (!Number.isSafeInteger(id) || id <= 0 || !symbol || ids.get(id) !== symbol) continue
      const stats = { symbol }
      for (const [key, source] of Object.entries({ mass: 'mass', power: 'power', refineryBins: 'bins', limpetLimit: 'maximum' })) {
        if ((key === 'refineryBins' && item.grp !== 'rf') ||
            (key === 'limpetLimit' && !['cc', 'pc', 'mlc'].includes(item.grp))) continue
        const value = item[source]
        if (Number.isFinite(value) && value >= 0) stats[key] = value
      }
      if (Object.keys(stats).length <= 1) continue
      if (modules[id] && JSON.stringify(stats) !== JSON.stringify(modules[id])) conflicts.add(id)
      modules[id] = stats
    }
  }
}
for (const id of conflicts) delete modules[id]
fs.writeFileSync(path.join(__dirname, '../../go/internal/catalog/stock-stats.json'), JSON.stringify({ revision, modules }, null, 2) + '\n')
