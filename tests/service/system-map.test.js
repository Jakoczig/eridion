// The orbital model behind the Navigation Map and List, with input shaped as
// the native host sends it (legacyOrbitalWithCommunity): body and parent
// identifiers are text, and a station has only a name, a type and a distance.
const assert = require('node:assert/strict')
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
