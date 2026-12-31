// The orbital model behind the Navigation Map and List, with input shaped as
// the native host sends it (legacyOrbitalWithCommunity): body and parent
// identifiers are text, and a station has only a name, a type and a distance.
const assert = require('node:assert/strict')
const fs = require('node:fs')
const path = require('node:path')
const { test } = require('node:test')
const SystemMap = require('../../src/service/lib/system-map')

const body = (bodyId, name, type, parents, more = {}) => ({ bodyId, id64: 'journal-' + bodyId, name, type, subType: type === 'Star' ? 'K' : 'Rocky body', parents, radius: 2500, distanceToArrival: Number(bodyId) * 100, ...more })
const station = (name, more = {}) => ({ id64: 'station:' + name, bodyId: 'station:' + name, name, type: 'Coriolis Starport', distanceToArrival: 210, ...more })
const star = body('1', 'Synthetic A', 'Star', [], { distanceToArrival: 0, solarRadius: 0.8 })
const planet = body('2', 'Synthetic A 1', 'Planet', [{ Star: '1' }])
const map = (bodies, stations) => new SystemMap(JSON.parse(JSON.stringify({ name: 'Synthetic', bodies, stations })))
const found = (view, name) => view.objectsInSystem.find(object => object.name === name)

// 1.0.1, finding 2.
test('a station as the host sends it does not stop the map', () => {
  const view = map([star, planet], [station('Synthetic Port')])
  assert.equal(found(view, 'Synthetic Port').bodyId, 'station:Synthetic Port', 'the identifier is unchanged')
  assert.deepEqual(view.spaceStations.map(s => s.name), ['Synthetic Port'])
  assert.deepEqual(view.stars[0]._children.filter(c => c.type === 'Planet').map(c => c.name), ['Synthetic A 1'], 'the bodies are drawn')
})

test('services the host does not know stay unknown', () => {
  const services = more => {
    const { _shipServices, _otherServices } = found(map([star, planet], [station('Synthetic Port', more)]), 'Synthetic Port')
    return [_shipServices, _otherServices]
  }
  // Unknown: no list at all. An empty list would say that there are none.
  assert.deepEqual(services({}), [undefined, undefined])
  assert.deepEqual(services({ otherServices: null }), [undefined, undefined])
  assert.deepEqual(services({ otherServices: 'Repair' }), [undefined, undefined])
  assert.deepEqual(services({ otherServices: [] }), [[], []])
  assert.deepEqual(services({ otherServices: ['Repair', 'Missions', null, 7], haveMarket: true, haveShipyard: true }), [['Repair', 'Shipyard'], ['Market', 'Missions']])
  // What is known is shown, even without the list.
  assert.deepEqual(services({ haveMarket: true }), [undefined, ['Market']])
})

test('malformed stations never stop the map', () => {
  const view = map([star, planet], [null, 'station', 7, {}, { name: 'No type' }, { type: 'Outpost' }, station('', {}), station('No distance', { distanceToArrival: null }), station('Text distance', { distanceToArrival: 'far' }), station('Synthetic Port', { parents: 'Star', body: null })])
  for (const name of ['Synthetic A 1', 'No distance', 'Text distance', 'Synthetic Port']) assert.ok(found(view, name), name)
  assert.ok(view.objectsInSystem.every(object => typeof object.name === 'string' && object.name), 'every object can be looked up by its name')
  assert.ok(view.objectsInSystem.every(object => object.distanceToArrival == null || Number.isFinite(object.distanceToArrival)))
  for (const stations of [undefined, null, {}, 'none']) assert.ok(found(map([star, planet], stations), 'Synthetic A 1'))
})

// 1.0.1, finding 3. Bodies as the journal reports them: the parents of a body
// run from the nearest to the farthest.
const twoLevels = object => object._children.map(child => [child.name, (child._children || []).map(grandchild => grandchild.name)])
const drawn = view => view.stars.flatMap(root => [...(root.type === 'Null' ? [] : [root.name]), ...twoLevels(root).flat(2), ...(root._planetaryBases || []).map(base => base.name)])
const rootOf = (view, name) => view.stars.find(root => root.name === name || twoLevels(root).flat(2).includes(name) || (root._planetaryBases || []).some(base => base.name === name))
const observed = [
  star, planet,
  body('5', 'Synthetic B 1', 'Planet', [{ Null: '12' }]),
  body('6', 'Synthetic C 1', 'Planet', [{ Null: '13' }, { Null: '14' }]),
  body('7', 'Synthetic A 9 a', 'Planet', [{ Planet: '99' }, { Star: '1' }])
]

test('separate barycentres are separate groups and keep their place in each other', () => {
  const view = map(observed, [])
  const [first, second] = [rootOf(view, 'Synthetic B 1'), rootOf(view, 'Synthetic C 1')]
  assert.notEqual(first, second)
  assert.deepEqual([first.bodyId, second.bodyId], ['12', '13'])
  assert.deepEqual([first.parents, second.parents], [[], [{ Null: '14' }]])
  assert.deepEqual([first.type, second.type], ['Null', 'Null'])
  assert.match(first.name, /12/)
  assert.match(second.name + ' ' + second.description, /13.*14/)
  assert.deepEqual(twoLevels(rootOf(view, 'Synthetic A 1'))[0], ['Synthetic A 1', []], 'the ordinary planet stays with its star')
})

test('a single barycentre looks as before', () => {
  const view = map([star, planet, observed[2]], [])
  const group = rootOf(view, 'Synthetic B 1')
  assert.deepEqual([group.name, group.description, group.bodyId], ['Additional Objects', 'Objects not directly orbiting a star', '12'])
})

test('a scanned moon is visible before its planet, whose stand-in claims nothing', () => {
  const view = map(observed, [])
  const standIn = found(view, 'Unscanned body 99')
  assert.equal(rootOf(view, 'Synthetic A 9 a').name, 'Synthetic A', 'the journal names the star that planet 99 orbits')
  assert.deepEqual(standIn._children.map(moon => moon.name), ['Synthetic A 9 a'])
  assert.equal(standIn.unresolved, true)
  assert.deepEqual([standIn.bodyId, standIn.type, standIn.parents], ['99', 'Planet', [{ Star: '1' }]])
  for (const property of ['subType', 'radius', 'distanceToArrival', 'isLandable', 'gravity', 'atmosphereType', 'volcanismType', 'mapped', 'signals']) assert.equal(standIn[property], undefined, property)
  assert.equal(view.stars[0].numberOfPlanets, 2, 'only observed bodies are counted')
  assert.deepEqual(view.detail.bodies.map(b => b.bodyId), ['1', '2', '5', '6', '7'], 'the input is not changed')
})

test('the scanned planet replaces its stand-in', () => {
  const view = map([...observed, body('99', 'Synthetic A 9', 'Planet', [{ Star: '1' }])], [])
  assert.equal(found(view, 'Unscanned body 99'), undefined)
  assert.deepEqual(found(view, 'Synthetic A 9')._children.map(moon => moon.name), ['Synthetic A 9 a'])
  assert.equal(view.objectsInSystem.filter(object => object.bodyId === '99').length, 1)
})

test('every unscanned parent of a chain is shown once', () => {
  const view = map([star,
    body('21', 'Synthetic A 4 b a', 'Planet', [{ Planet: '20' }, { Null: '19' }, { Planet: '18' }, { Star: '1' }]),
    body('22', 'Synthetic A 4 b b', 'Planet', [{ Planet: '20' }, { Null: '19' }, { Planet: '18' }, { Star: '1' }]),
    body('31', 'Synthetic B 1', 'Planet', [{ Star: '30' }, { Null: '0' }])], [])
  assert.deepEqual(twoLevels(view.stars[0]), [['Unscanned body 18', ['Unscanned body 20', 'Synthetic A 4 b a', 'Synthetic A 4 b b']]])
  assert.deepEqual(twoLevels(rootOf(view, 'Unscanned star 30')), [['Synthetic B 1', []]])
  assert.equal(new Set(drawn(view)).size, drawn(view).length)
})

test('a dwarf star whose star is not scanned stays visible', () => {
  const view = map([body('3', 'Synthetic A 5', 'Star', [{ Star: '1' }], { solarRadius: undefined }), body('4', 'Synthetic A 5 a', 'Planet', [{ Star: '3' }, { Star: '1' }])], [])
  assert.deepEqual(twoLevels(rootOf(view, 'Unscanned star 1')), [['Synthetic A 5', ['Synthetic A 5 a']]])
})

test('a body without a known parent is shown as such', () => {
  for (const parents of [undefined, null, [], 'Star', [null, {}, { Ring: '3' }, { Planet: null }, { Planet: {} }, 'x']]) {
    const view = map([star, body('8', 'Synthetic X', 'Planet', parents)], [])
    const group = rootOf(view, 'Synthetic X')
    assert.equal(group.type, 'Null', JSON.stringify(parents))
    assert.match(group.description, /not known/)
  }
  // A ring is not a body of the map; the parent after it counts.
  assert.equal(rootOf(map([star, body('8', 'Synthetic X', 'Planet', [{ Ring: '3' }, { Star: '1' }])], []), 'Synthetic X').name, 'Synthetic A')
})

test('parents that form a loop are not believed, and nothing is lost or repeated', () => {
  const view = map([star, planet,
    body('40', 'Own parent', 'Planet', [{ Planet: '40' }]),
    body('41', 'Loop one', 'Planet', [{ Planet: '42' }, { Star: '1' }]),
    body('42', 'Loop two', 'Planet', [{ Planet: '43' }]),
    body('43', 'Loop three', 'Planet', [{ Planet: '41' }]),
    body('44', 'Moon of the loop', 'Planet', [{ Planet: '41' }]),
    body('45', 'Loop star one', 'Star', [{ Star: '46' }]),
    body('46', 'Loop star two', 'Star', [{ Star: '45' }])], [])
  assert.deepEqual(drawn(view).sort(), view.objectsInSystem.map(object => object.name).sort())
  assert.match(rootOf(view, 'Loop one').description, /not known/)
  assert.deepEqual(found(view, 'Loop one')._children.map(moon => moon.name), ['Moon of the loop'])
  assert.doesNotThrow(() => JSON.stringify(view))
  let depth = 0
  const walk = (objects, level) => { depth = Math.max(depth, level); for (const object of objects || []) walk(object._children, level + 1) }
  walk(view.stars, 0)
  assert.ok(depth <= 3, 'depth ' + depth)
})

test('the same body is shown once', () => {
  const view = map([star, planet, { ...planet }, { ...planet, id64: 'community-2' }], [station('Synthetic Port'), station('Synthetic Port')])
  assert.equal(drawn(view).filter(name => name === 'Synthetic A 1').length, 1)
  assert.equal(drawn(view).filter(name => name === 'Synthetic Port').length, 1)
})

test('identifiers are compared and ordered exactly', () => {
  const [low, high] = ['9007199254740992', '9007199254740993'] // the same JavaScript number
  const view = map([star,
    body(high, 'High', 'Planet', [{ Star: '1' }]), body(low, 'Low', 'Planet', [{ Star: '1' }]),
    body('9', 'Moon of high', 'Planet', [{ Planet: high }, { Star: '1' }]), body('10', 'Moon of low', 'Planet', [{ Planet: low }, { Star: '1' }])], [])
  assert.deepEqual(twoLevels(view.stars[0]), [['Low', ['Moon of low']], ['High', ['Moon of high']]])
  assert.deepEqual(view.objectsInSystem.map(object => object.bodyId), ['1', '9', '10', low, high])
  // EDSM data in the original service has numbers.
  assert.deepEqual(twoLevels(map([{ ...star, bodyId: null }, { ...planet, bodyId: 2, parents: [{ Star: 0 }] }], []).stars[0]), [['Synthetic A 1', []]])
})

test('a station is attached to a body only when a source says so', () => {
  const near = body('3', 'Synthetic A 2', 'Planet', [{ Star: '1' }], { id: 77, distanceToArrival: 210 })
  const view = map([star, planet, near], [
    station('Synthetic Port'), // as far from arrival as Synthetic A 2, which proves nothing
    station('Placed Port', { parents: [{ Planet: '2' }, { Star: '1' }] }),
    station('Placed Base', { type: 'Planetary Outpost', body: { id: 77, name: 'Synthetic A 2' } }),
    station('Loose Base', { type: 'Odyssey Settlement' }), station('Loose Ship', { type: 'Mega ship', distanceToArrival: null })])
  assert.equal(found(view, 'Synthetic Port').parents, undefined)
  const group = rootOf(view, 'Synthetic Port')
  assert.deepEqual([group.type, group.nonspatial], ['Null', true])
  assert.match(group.name + ' ' + group.description, /stations.*not known/i)
  assert.deepEqual(group._children.map(s => s.name), ['Synthetic Port', 'Loose Ship'])
  assert.deepEqual(group._planetaryBases.map(s => s.name), ['Loose Base'])
  assert.deepEqual(found(view, 'Synthetic A 1')._children.map(s => s.name), ['Placed Port'])
  assert.deepEqual(found(view, 'Synthetic A 2')._planetaryBases.map(s => s.name), ['Placed Base'])
  assert.deepEqual(drawn(view).filter(name => name.startsWith('Synthetic A')).sort(), ['Synthetic A', 'Synthetic A 1', 'Synthetic A 2'])
})

test('many stations neither shrink the bodies nor cover each other', () => {
  const alone = map([star, planet], [])
  const view = map([star, planet], Array.from({ length: 64 }, (_, i) => station('Port ' + i)))
  assert.deepEqual(view.stars[0]._viewBox, alone.stars[0]._viewBox)
  const group = rootOf(view, 'Port 0')
  assert.equal(new Set(group._children.map(s => s._x + ':' + s._y)).size, 64)
  const [left, top, width, height] = group._viewBox
  assert.ok(group._children.every(s => s._x - s._r >= left && s._x + s._r <= left + width && s._y - s._r >= top && s._y + s._r <= top + height), 'all are inside the picture')
})

// 1.0.1, review of finding 2: barycentres between an object and its star or
// planet. The objects of a row (around a star) or column (below a planet) as a
// tree: each barycentre with what is around it.
const around = object => {
  const inside = (first, last, level) => {
    const tree = []
    for (let i = first; i <= last; i++) {
      const barycentre = (object._barycentres ?? []).find(mark => mark.level === level && mark.first === i)
      if (!barycentre) { tree.push(object._children[i].name); continue }
      tree.push([barycentre.label, inside(i, barycentre.last, level + 1)])
      i = barycentre.last
    }
    return tree
  }
  return inside(0, object._children.length - 1, 0)
}
const bodies = (type, parents, ...ids) => ids.map(id => body(id, type + ' ' + id, type, parents))
const planets = (parents, ...ids) => bodies('Planet', parents, ...ids)
const STAR = { Star: '1' }
const shuffled = list => [...list.filter((_, i) => i % 2), ...list.filter((_, i) => i % 2 === 0)].reverse()

test('two barycentres beneath one star stay apart', () => {
  const system = [star, ...planets([STAR], '2'), ...planets([{ Null: '12' }, STAR], '3', '4'), ...planets([{ Null: '13' }, STAR], '5', '6')]
  for (const list of [system, shuffled(system)]) {
    const view = map(list, [])
    assert.deepEqual(around(view.stars[0]), ['Planet 2', ['Barycentre 12', ['Planet 3', 'Planet 4']], ['Barycentre 13', ['Planet 5', 'Planet 6']]])
    assert.deepEqual(view.stars[0]._barycentres.map(mark => mark.bodyId), ['12', '13'])
    assert.equal(view.stars[0].numberOfPlanets, 5)
    assert.deepEqual(drawn(view).sort(), view.objectsInSystem.map(object => object.name).sort(), 'everything is drawn once')
  }
})

test('the objects around one barycentre are drawn next to each other', () => {
  const view = map([star, ...planets([{ Null: '12' }, STAR], '3', '6'), ...planets([STAR], '4'), ...planets([{ Null: '13' }, STAR], '5', '7')], [])
  assert.deepEqual(around(view.stars[0]), [['Barycentre 12', ['Planet 3', 'Planet 6']], 'Planet 4', ['Barycentre 13', ['Planet 5', 'Planet 7']]])
})

test('barycentres beneath a planet stay apart, with the moons of their moons', () => {
  const view = map([star, ...planets([STAR], '2'),
    ...planets([{ Null: '12' }, { Planet: '2' }, STAR], '3', '5'), ...planets([{ Planet: '3' }, { Null: '12' }, { Planet: '2' }, STAR], '4'),
    ...planets([{ Null: '13' }, { Planet: '2' }, STAR], '6', '7'), ...planets([{ Planet: '2' }, STAR], '8')], [])
  assert.deepEqual(around(view.stars[0]), ['Planet 2'])
  assert.deepEqual(around(found(view, 'Planet 2')), [['Barycentre 12', ['Planet 3', 'Planet 4', 'Planet 5']], ['Barycentre 13', ['Planet 6', 'Planet 7']], 'Planet 8'])
  // The moons of a planet are drawn in one column, whatever they orbit in it.
  const deeper = map([star, ...planets([STAR], '2'), ...planets([{ Planet: '2' }, STAR], '3'), ...planets([{ Null: '12' }, { Planet: '3' }, { Planet: '2' }, STAR], '4', '5')], [])
  assert.deepEqual(around(found(deeper, 'Planet 2')), ['Planet 3', ['Barycentre 12, orbits Planet 3', ['Planet 4', 'Planet 5']]])
})

test('barycentres in barycentres keep their place beneath a star, a planet and in a group', () => {
  const nested = host => [...planets([{ Null: '12' }, { Null: '14' }, ...host], '3', '4'), ...planets([{ Null: '13' }, { Null: '14' }, ...host], '5', '6'), ...planets([{ Null: '14' }, ...host], '7')]
  const expected = [['Barycentre 14', [['Barycentre 12', ['Planet 3', 'Planet 4']], ['Barycentre 13', ['Planet 5', 'Planet 6']], 'Planet 7']]]
  assert.deepEqual(around(map([star, ...nested([STAR])], []).stars[0]), expected)
  assert.deepEqual(around(found(map([star, ...planets([STAR], '2'), ...nested([{ Planet: '2' }, STAR])], []), 'Planet 2')), expected)
  const groups = map([star, ...nested([{ Null: '0' }])], []).stars.filter(row => row.type === 'Null' && row._children.length)
  assert.deepEqual(groups.map(group => [group.name, group.description, around(group)]), [
    ['Barycentre 12', 'Orbits barycentre 14 in barycentre 0', ['Planet 3', 'Planet 4']],
    ['Barycentre 13', 'Orbits barycentre 14 in barycentre 0', ['Planet 5', 'Planet 6']],
    ['Barycentre 14', 'Orbits barycentre 0', ['Planet 7']]])
})

test('binary stars keep the barycentre they share with each other and with planets', () => {
  const [AB, OUTER] = [{ Null: '10' }, { Null: '0' }]
  const view = map([
    ...bodies('Star', [AB, OUTER], '1', '2'), ...bodies('Star', [OUTER], '3'),
    ...planets([STAR, AB, OUTER], '4'), ...planets([{ Null: '11' }, STAR, AB, OUTER], '5', '6'),
    ...planets([AB, OUTER], '7'), ...planets([{ Null: '12' }, AB, OUTER], '8', '9')], [])
  assert.deepEqual(view.stars.filter(row => row._children.length || row.type === 'Star').map(row => [row.name, row._orbits, around(row)]), [
    ['Star 1', 'barycentre 10 in barycentre 0', ['Planet 4', ['Barycentre 11', ['Planet 5', 'Planet 6']]]],
    ['Star 2', 'barycentre 10 in barycentre 0', []],
    ['Star 3', 'barycentre 0', []],
    ['Barycentre 10', 'barycentre 0', ['Planet 7']],
    ['Barycentre 12', 'barycentre 10 in barycentre 0', ['Planet 8', 'Planet 9']]])
  // The number of an only barycentre says which stars its planets go around.
  const two = map([...bodies('Star', [OUTER], '1', '2'), ...planets([OUTER], '3')], [])
  assert.deepEqual([rootOf(two, 'Planet 3').name, rootOf(two, 'Planet 3').description], ['Barycentre 0', 'Objects not directly orbiting a star'])
  // Two dwarf stars that orbit a star are drawn like planets, with their own.
  const dwarfs = map([star, ...bodies('Star', [{ Null: '12' }, STAR], '3', '4'), ...planets([{ Star: '3' }, { Null: '12' }, STAR], '5'), ...planets([{ Null: '12' }, STAR], '6')], [])
  assert.deepEqual(around(dwarfs.stars[0]), [['Barycentre 12', ['Star 3', 'Star 4', 'Planet 6']]])
  assert.deepEqual(around(found(dwarfs, 'Star 3')), ['Planet 5'])
})

test('the parents in the recorded journals keep their barycentre', () => {
  for (const [file, name] of [['bio-signals/mining-only.jsonl', 'Fixture Mining 4'], ['g4i-physical/replay.jsonl', 'Fixture Survey 4']]) {
    const scans = fs.readFileSync(path.join(__dirname, '../testdata', file), 'utf8').split('\n').filter(Boolean).map(line => JSON.parse(line)).filter(entry => entry.event === 'Scan' && entry.Parents)
    const text = parents => parents.map(parent => Object.fromEntries(Object.entries(parent).map(([type, id]) => [type, String(id)])))
    const view = map(scans.map(scan => body(String(scan.BodyID), scan.BodyName, 'Planet', text(scan.Parents))), [])
    assert.deepEqual(around(view.stars[0]).find(Array.isArray), ['Barycentre 6', [name]], file)
  }
})

test('a barycentre is kept while its star or planet is not scanned', () => {
  const pair = [...planets([{ Null: '12' }, { Planet: '9' }, STAR], '3', '4')]
  for (const [list, planet] of [[pair, 'Unscanned body 9'], [[...pair, ...planets([STAR], '9')], 'Planet 9']]) {
    const view = map(list, [])
    assert.deepEqual(around(rootOf(view, planet)), [planet])
    assert.deepEqual(around(found(view, planet)), [['Barycentre 12', ['Planet 3', 'Planet 4']]])
  }
})

test('what one member says of a barycentre counts for all', () => {
  for (const [one, other] of [['3', '4'], ['4', '3']]) {
    const view = map([star, ...planets([{ Null: '12' }, { Null: '14' }, STAR], one), ...planets([{ Null: '12' }], other)], [])
    assert.deepEqual(around(view.stars[0]), [['Barycentre 14', [['Barycentre 12', ['Planet 3', 'Planet 4']]]]])
  }
  // But not against what a member says of its own star or planet.
  const other = map([star, ...planets([STAR], '2'), ...planets([{ Null: '12' }, STAR], '3'), ...planets([{ Null: '12' }, { Planet: '2' }, STAR], '4')], [])
  assert.deepEqual(around(other.stars[0]), ['Planet 2', ['Barycentre 12', ['Planet 3']]])
  assert.deepEqual(around(found(other, 'Planet 2')), [['Barycentre 12', ['Planet 4']]])
})

test('nothing is claimed about a barycentre but its number and its place', () => {
  const list = [star, ...planets([{ Null: '12' }, STAR], '3', '4')]
  const view = map(list, [])
  const [mark, ...more] = view.stars[0]._barycentres
  assert.equal(more.length, 0)
  assert.deepEqual(Object.keys(mark).filter(key => !key.startsWith('_')).sort(), ['bodyId', 'first', 'label', 'last', 'level', 'name'])
  assert.equal(view.objectsInSystem.length, 3, 'it is not a body')
  assert.equal(view.stars[0].numberOfPlanets, 2)
  assert.deepEqual(view.detail.bodies, list, 'the input is not changed')
})

test('barycentres in contradictory parents neither repeat nor lose anything', () => {
  const view = map([star,
    ...planets([{ Null: '12' }, { Null: '13' }, STAR], '3'), ...planets([{ Null: '13' }, { Null: '12' }, STAR], '4'),
    ...planets([{ Null: '14' }, { Null: '14' }, STAR], '5'), ...planets([{ Null: '15' }, { Planet: '6' }], '6'),
    ...planets([{ Null: '16' }, { Planet: '8' }], '7'), ...planets([{ Null: '17' }, { Planet: '7' }], '8')], [])
  assert.deepEqual(drawn(view).sort(), view.objectsInSystem.map(object => object.name).sort())
  const unknown = rootOf(view, 'Planet 6')
  assert.match(unknown.description, /not known/)
  assert.deepEqual(around(unknown), ['Planet 6', 'Planet 7', 'Planet 8'], 'nor are their barycentres believed')
  assert.doesNotThrow(() => JSON.stringify(view))
})

test('barycentre numbers are compared exactly', () => {
  const view = map([star, ...planets([{ Null: '9007199254740992' }, STAR], '3'), ...planets([{ Null: '9007199254740993' }, STAR], '4')], [])
  assert.deepEqual(around(view.stars[0]), [['Barycentre 9007199254740992', ['Planet 3']], ['Barycentre 9007199254740993', ['Planet 4']]])
})

test('bodies keep their places, and the marks have room of their own', () => {
  const place = object => [object.name, object._x, object._y, object._r, object._children.map(moon => [moon.name, moon._x, moon._r])]
  const list = inner => [star, ...planets([STAR], '2'), ...planets([...inner('12'), STAR], '3', '4'), ...planets([...inner('13'), STAR], '5', '6'), ...planets([...inner('14'), { Planet: '6' }, STAR], '7', '8')]
  const [plain, marked] = [map(list(() => []), []).stars[0], map(list(id => [{ Null: id }]), []).stars[0]]
  assert.deepEqual(marked._children.map(place), plain._children.map(place))
  assert.equal(marked._viewBox[2], plain._viewBox[2], 'the scale is the same')
  const [left, top, width, height] = marked._viewBox
  const extent = mark => [mark._x1, mark._x2, mark._y1, mark._y2, mark._labelY]
  for (const mark of [...marked._barycentres, ...found({ objectsInSystem: marked._children }, 'Planet 6')._barycentres]) {
    assert.ok(extent(mark).every(Number.isFinite), JSON.stringify(mark))
    assert.ok(mark._x1 >= left && mark._x2 <= left + width && mark._labelY - 400 >= top && mark._y2 <= top + height, 'inside the picture')
  }
  // Lone members are close together; the names of their barycentres are not.
  const [first, second] = map([star, ...planets([{ Null: '12' }, STAR], '3'), ...planets([{ Null: '13' }, STAR], '4')], []).stars[0]._barycentres
  assert.ok(second._x1 - first._x1 >= 3000)
})
