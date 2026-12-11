const assert = require('node:assert/strict')
const { execFileSync } = require('node:child_process')
const path = require('node:path')
const { test } = require('node:test')
const { stageBioSurface } = require('../../scripts/build/g4g-bio-surface.cjs')
const { speciesNameHelper, speciesNamePatches } = require('../../scripts/build/g4i-stage.cjs')

const root = path.join(__dirname, '../..')
const pin = '06a69635623c5bfacff51785a33fbb5f09948c9d'
const pinned = file => execFileSync('git', ['show', pin + ':' + file], { cwd: root, encoding: 'utf8' }).replaceAll('\r\n', '\n')

// Item 3: one display name per organism, whatever form the species name has.
test('organism display names never repeat the genus', () => {
  // eslint-disable-next-line no-new-func
  const name = new Function(speciesNameHelper + ';return g4iSpeciesName')()
  assert.deepEqual(name('Concha', 'Concha Renibus'), { full: 'Concha Renibus', rest: 'Renibus' })
  assert.deepEqual(name('Brain Tree', 'Roseum Brain Tree'), { full: 'Roseum Brain Tree', rest: 'Roseum Brain Tree' })
  assert.deepEqual(name('Bacterium', 'Aurasus'), { full: 'Bacterium Aurasus', rest: 'Aurasus' })
  assert.deepEqual(name('Stratum', 'stratum Tectonicas'), { full: 'stratum Tectonicas', rest: 'Tectonicas' })
  assert.deepEqual(name('Fonticulua', 'Fonticulua'), { full: 'Fonticulua', rest: '' })
  assert.deepEqual(name('', 'Concha Renibus'), { full: 'Concha Renibus', rest: 'Concha Renibus' })
  for (const [file, anchor, , count] of speciesNamePatches) {
    assert.equal(pinned(file).split(anchor).length, count + 1, file + ': ' + anchor)
  }
  const system = speciesNamePatches.find(p => p[1].includes('{species.genus} {species.species}'))
  assert.ok(system, 'the System row concatenation is replaced')
})

// Items 4 and 5: per-sample zones, approximate estimates, cycle-scoped trail.
test('the BioScan radar draws evidence per sample and never claims clearance early', () => {
  const staged = stageBioSurface(pinned('src/client/pages/exploration/biologicals.js'))
  assert.doesNotMatch(staged, /g4iExclusionComplete !== false &&/, 'confirmed zones do not wait for every sample')
  assert.match(staged, /bio-radar__zone bio-radar__zone--confirmed/)
  assert.match(staged, /bio-radar__zone bio-radar__zone--approx[^>]*strokeDasharray='3,4'/)
  // Clearance distances come only from a complete cycle.
  assert.match(staged, /g4bDistanceRemaining: complete \? surface\.remainingM : null/)
  assert.match(staged, /g4iGuidance: active && !complete \?/)
  assert.match(staged, /Move \{formatDistance\(bio\.g4iGuidance\.remaining\)\} from confirmed samples/)
  // The trail exists only for an active cycle and is keyed by it.
  assert.match(staged, /g4iTrack: surface\.speciesId \? surface\.cycle \+ '\/' \+ surface\.speciesId/)
  assert.match(staged, /if \(trackKey && Number\.isFinite\(rawPlayer\?\.lat\)/)
  assert.match(staged, /points\.slice\(-119\)/, 'the trail stays bounded')
  // Status text is inside the map, not in the legend.
  assert.doesNotMatch(staged, /exclusion not drawn/)
  assert.match(staged, />Estimated<title>/)
  assert.match(staged, />Position unavailable<title>/)
})

// Item 2: the Value sort includes biological potential.
test('System Value sort ranks biological potential, other modes unchanged', () => {
  const { systemValueHelper, systemValuePatches } = require('../../scripts/build/g4i-stage.cjs')
  const source = pinned('src/client/pages/exploration/system.js')
  for (const [anchor, , count] of systemValuePatches) assert.equal(source.split(anchor).length, count + 1, anchor.slice(0, 60))
  const helper = systemValueHelper.slice(0, systemValueHelper.indexOf('function G4IBioPotential'))
  // eslint-disable-next-line no-new-func
  const valueSort = new Function(helper + ';return g4iValueSort')()
  const lowCartographicHighBio = { name: 'A 1', mappedValue: 300000, bioPotential: { observed: 0, high: 19000000, sortValue: 19000000 } }
  const highCartographicNoBio = { name: 'A 2', mappedValue: 5000000 }
  const sampled = { name: 'A 3', mappedValue: 100000, bioValue: 2000000, bioPotential: { observed: 2000000, high: 0, sortValue: 2000000 } }
  const descending = [highCartographicNoBio, sampled, lowCartographicHighBio].sort((a, b) => valueSort(b) - valueSort(a)).map(b => b.name)
  assert.deepEqual(descending, ['A 1', 'A 2', 'A 3'])
  assert.equal(valueSort(sampled), 2100000, 'observed value is not added twice')
  assert.equal(valueSort({ mappedValue: 0 }), 0)
  assert.match(source, /case 'name': va = a\.name/, 'the other sort modes are untouched')
})

// Items 7 and 8: copies go to the gaming PC through the host, and paired
// LAN displays (plain HTTP) can create action IDs.
test('system copies use the host clipboard and paired displays can arm actions', () => {
  const fs = require('node:fs')
  const { copyOnClick } = require('../../scripts/build/g4i-stage.cjs')
  assert.match(copyOnClick, /sendEvent\('copyGoSystem', \{ name: text \}\)/)
  assert.match(copyOnClick, /Copied to the gaming PC/)
  assert.match(copyOnClick, /Copied on this display only/, 'a local fallback never claims the gaming PC')
  assert.match(pinned('src/client/components/copy-on-click.js'), /navigator\.clipboard\.writeText\(text\)/)
  const shared = fs.readFileSync(path.join(root, 'scripts/build/g4d/shared.js'), 'utf8')
  assert.match(shared, /sendEvent\('copyGoSystem', next \? \{ next: true, name: value \} : \{ name: value \}\)/)
  assert.doesNotMatch(shared, /navigator\.clipboard/)
  // G4I final refinement: the active route copies a system by its name in
  // the itinerary table, through the host (the Copy buttons were removed).
  const planner = fs.readFileSync(path.join(root, 'scripts/build/g4d/native-planner.js'), 'utf8')
  assert.match(planner, /sendEvent\('copyGoSystem', \{ name \}\)/)
  // 12 December (maintainer request): a routine copy shows no confirmation;
  // a failure still does. This previously expected "Copied to clipboard".
  assert.doesNotMatch(planner, /Copied to clipboard/)
  assert.match(planner, /catch \(failure\) \{ setError\(failure\.message\) \}/)
  assert.match(planner, />Route to next stop</)
  assert.match(planner, /setGoAutoCopy/)
  assert.doesNotMatch(planner, /Send these planning inputs|Official Spansh website|Open in browser|Verified current system|Reported maximum|Suspend itinerary/)
  for (const file of ['scripts/build/g4d/game-actions.js', 'scripts/build/g4i/native-toggles.js']) {
    const source = fs.readFileSync(path.join(root, file), 'utf8')
    assert.match(source, /getRandomValues/, file)
    assert.doesNotMatch(source, /id: globalThis\.crypto\.randomUUID\(\)/, file)
  }
})
