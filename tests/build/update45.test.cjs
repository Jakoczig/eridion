const assert = require('node:assert/strict')
const { execFileSync } = require('node:child_process')
const fs = require('node:fs')
const path = require('node:path')
const { test } = require('node:test')

const root = path.join(__dirname, '../..')
const pin = '06a69635623c5bfacff51785a33fbb5f09948c9d'
const pinned = file => execFileSync('git', ['show', pin + ':' + file], { cwd: root, encoding: 'utf8', maxBuffer: 1 << 26 }).replaceAll('\r\n', '\n')
const read = file => fs.readFileSync(path.join(root, file), 'utf8').replaceAll('\r\n', '\n')
const strip = source => source.replace(/^import .*\n/gm, '').replace(/^export default /gm, '').replace(/^export /gm, '')

// Game update 4.5 removed the Kill Warrant Scanner: no blueprint offers it,
// and one fitted in an earlier loadout still shows its engineering.
test('blueprints no longer offer the Kill Warrant Scanner', () => {
  const catalog = JSON.parse(pinned('src/service/data/edcd/coriolis/blueprints.json'))
  const offered = catalog.filter(b => b.modulename.includes('Kill warrant scanner')).map(b => b.symbol)
  assert.ok(offered.length >= 6, 'the pinned catalogue still lists it')
  // eslint-disable-next-line no-new-func
  const contracts = new Function('materialCatalog', 'materialUses', 'engineerCatalog', 'blueprintCatalog', 'traders', 'sources', 'prerequisites', 'unlockStations',
    strip(read('scripts/build/g4b-engineering.js')) + ';return engineeringContracts')({}, {}, [], catalog, [], {}, {}, {})
  const fitted = { slot: 'TinyHardpoint1', name: 'Kill Warrant Scanner', engineering: { symbol: offered[0] } }
  const list = contracts.getBlueprints({ ship: { modules: { TinyHardpoint1: fitted } } })
  assert.equal(list.length, catalog.length)
  for (const blueprint of list) assert.ok(!blueprint.modules.some(name => /kill warrant|^KWS$/i.test(name)), blueprint.symbol)
  assert.deepEqual(list.find(b => b.symbol === offered[0]).appliedToModules, [fitted])
  assert.ok(list.find(b => b.symbol === offered[0]).modules.includes('Wake scanner'), 'the other scanners stay')
})

test('crime records show reported amounts only', () => {
  const source = read('scripts/build/g4d/commander.js')
  const start = source.indexOf('const CRIME =')
  // eslint-disable-next-line no-new-func
  const row = new Function('date', source.slice(start, source.indexOf('export function CommanderOverview')).replace('export ', '') + ';return crimeRow')(at => at)
  assert.deepEqual(row({ at: 'T', status: 'paid', name: 'Syndicate', bounty: 400, fine: 200, tier: 2 }, 0), [0, 'Syndicate', 'Paid · Tier 2', 'Bounty 400 CR · Fine 200 CR', 'T'])
  assert.deepEqual(row({ at: 'T', status: 'unconfirmed', name: 'Power', bounty: null, fine: null, tier: null }, 1), [1, 'Power', 'Unconfirmed', null, 'T'], 'unknown is blank, not 0')
  // 12 December (Commander redesign, maintainer request): an unreported
  // status is shown as a dash, never as Clean. This previously checked that
  // the row was left out of the fact list.
  assert.match(source, /<Metric label='Legal status' value=\{status \? words\(status\) : null\}/, 'an unreported status is a dash')
  assert.doesNotMatch(source, /notoriety/i)
})

// 13 December (maintainer): Auto copy became Auto-target, which plots the
// next waypoint; this test previously required the label "Auto copy".
test('Auto-target says what it does', () => {
  const planner = read('scripts/build/g4d/native-planner.js')
  assert.match(planner, /\/> Auto-target\n/)
  assert.match(planner, /'Automatically plots the next Spansh waypoint after arrival\.'/)
  assert.doesNotMatch(planner, /Auto plan|\/> Auto copy|Sends no game input|only copies/)
})
