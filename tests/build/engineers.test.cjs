const assert = require('node:assert/strict')
const fs = require('node:fs')
const path = require('node:path')
const { test } = require('node:test')

const root = path.join(__dirname, '../..')
const read = file => fs.readFileSync(path.join(root, file), 'utf8').replaceAll('\r\n', '\n')
const strip = source => source.replace(/^import .*\n/gm, '').replace(/^export default /gm, '').replace(/^export /gm, '')

// 12 December (final round): Engineering › Engineers matches the game's
// EngineerID first; without a full roster an engineer is 'Not reported',
// never Locked ('Unknown' is what the page shows as Locked).
test('engineers are matched by EngineerID and unreported is not Locked', () => {
  const catalog = [
    { id: '300160', name: 'Elvira Martuuk' },
    { id: '300110', name: 'Ram Tah' },
    { id: '300000', name: 'Didi Vatermann' }
  ]
  // eslint-disable-next-line no-new-func
  const contracts = new Function('materialCatalog', 'materialUses', 'engineerCatalog', 'blueprintCatalog', 'traders', 'sources', 'prerequisites', 'unlockStations',
    strip(read('scripts/build/g4b-engineering.js')) + ';return engineeringContracts')({}, {}, catalog, [], [], {}, {}, {})
  const status = list => Object.fromEntries(list.map(e => [e.id, e.progress.status]))
  const roster = [{ id: '300160', name: 'Elvira  Martuuk (renamed)', progress: 'Unlocked', rank: 2, rankProgress: 26 }, { name: 'Ram Tah', progress: 'Invited' }]
  const reported = contracts.getEngineers({ engineers: roster, reported: true })
  assert.deepEqual(status(reported), { 300160: 'Unlocked', 300110: 'Invited', 300000: 'Unknown' })
  assert.deepEqual(reported.find(e => e.id === '300160').progress, { status: 'Unlocked', rank: 2, rankProgress: 26 })
  assert.deepEqual(status(contracts.getEngineers({ engineers: roster.slice(0, 1), reported: false })), { 300160: 'Unlocked', 300110: 'Not reported', 300000: 'Not reported' })
  assert.deepEqual(status(contracts.getEngineers({ engineers: [], reported: false })), { 300160: 'Not reported', 300110: 'Not reported', 300000: 'Not reported' })
  assert.deepEqual(status(contracts.getEngineers({ engineers: [{ id: '300110', name: 'Ram Tah', progress: '' }], reported: true })), { 300160: 'Unknown', 300110: 'Not reported', 300000: 'Unknown' }, 'an unrecognised progress is not reported')
})
