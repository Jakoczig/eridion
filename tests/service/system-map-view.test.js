// The Navigation Map, Navigation List and inspector drawn from the real model
// (1.0.1, findings 2 and 3), with input shaped as the native host sends it.
const assert = require('node:assert/strict')
const fs = require('node:fs')
const Module = require('node:module')
const path = require('node:path')
const { test } = require('node:test')
const React = require('react')
const { renderToStaticMarkup } = require('react-dom/server')
const { transformSync } = require('next/dist/compiled/babel/core')
const SystemMap = require('../../src/service/lib/system-map')

const client = path.resolve(__dirname, '../../src/client')
function load (filename) {
  if (filename.endsWith('.json')) return require(filename)
  const code = transformSync(fs.readFileSync(filename, 'utf8'), { babelrc: false, configFile: false, presets: [[require('next/dist/compiled/babel/preset-react'), { runtime: 'automatic' }]], plugins: [require('next/dist/compiled/babel/plugin-transform-modules-commonjs')] }).code
  const mod = new Module(filename, module)
  mod.filename = filename
  mod.paths = module.paths
  mod.require = name => {
    const file = name.startsWith('.') ? path.resolve(path.dirname(filename), name) : /^(components|lib)\//.test(name) ? path.join(client, name) : null
    return file ? load(path.extname(file) ? file : file + '.js') : require(name)
  }
  mod._compile(code, filename)
  return mod.exports
}
const component = file => load(path.join(client, 'components/panels/nav', file)).default
const [Star, List, Inspector] = ['system-map/system-map-star.js', 'navigation-list-panel.js', 'navigation-inspector-panel.js'].map(component)

const body = (bodyId, name, type, parents, more = {}) => ({ bodyId, id64: 'journal-' + bodyId, name, type, subType: type === 'Star' ? 'K' : 'Rocky body', parents, radius: 2500, distanceToArrival: Number(bodyId) * 100, volcanismType: '', atmosphereType: '', solarMasses: 1, ...more })
const station = (name, type, distanceToArrival = 210) => ({ id64: 'station:' + name, bodyId: 'station:' + name, name, type, distanceToArrival })
const ordinary = [body('1', 'Synthetic A', 'Star', []), body('2', 'Synthetic A 1', 'Planet', [{ Star: '1' }]), body('3', 'Synthetic A 1 a', 'Planet', [{ Planet: '2' }, { Star: '1' }])]
const partial = [...ordinary,
  body('5', 'Synthetic B 1', 'Planet', [{ Null: '12' }]),
  body('6', 'Synthetic C 1', 'Planet', [{ Null: '13' }, { Null: '14' }]),
  body('7', 'Synthetic A 9 a', 'Planet', [{ Planet: '99' }, { Star: '1' }]),
  body('8', 'Synthetic X', 'Planet', [])]
const stations = [station('Synthetic Port', 'Coriolis Starport'), station('Far Port', 'Outpost', null), station('Synthetic Settlement', 'Odyssey Settlement')]

const text = html => html.replace(/<[^>]*>/g, ' ').replace(/&nbsp;| /g, ' ').replace(/\s+/g, ' ').trim()
const system = (bodies, stations) => new SystemMap(JSON.parse(JSON.stringify({ name: 'Synthetic', bodies, stations })))
const noop = () => {}
const map = view => view.stars.map(star => renderToStaticMarkup(React.createElement(Star, { star, setSystemObject: noop }))).filter(html => html !== '')
const list = view => renderToStaticMarkup(React.createElement(List, { system: view, setSystemObject: noop, showHelp: noop })).match(/<tr.*?<\/tr>/g).slice(1).map(text)
const inspect = (view, name) => text(renderToStaticMarkup(React.createElement(Inspector, { systemObject: view.objectsInSystem.find(object => object.name === name), setSystemObjectByName: noop })))

test('the map names every group and draws no orbit where none is known', () => {
  const groups = map(system(partial, stations))
  const headings = groups.map(html => text(html.slice(0, html.indexOf('</h3>'))))
  assert.deepEqual(headings, ['Synthetic A K', 'Barycentre 12 Objects not directly orbiting a star', 'Barycentre 13 Orbits barycentre 14', 'Additional Objects Parent body not known', 'Stations Orbit not known'])
  assert.deepEqual(groups.map(html => html.includes('<line')), [true, true, true, false, false])
  assert.match(text(groups[4]), /Synthetic Port 210 Ls Far Port$/, 'an unknown distance is not shown')
})

test('the map shows an unscanned body as not scanned', () => {
  const [star] = map(system(partial, []))
  assert.match(text(star), /Body 99 Not scanned A 9 a 700 Ls/)
  assert.match(text(star), /3 orbiting bodies found/)
})

test('the list shows the same groups, and the surface sites of the system', () => {
  assert.deepEqual(list(system(partial, stations)), [
    'Synthetic A Synthetic A 100 Ls', 'A 1 Synthetic A 1 200 Ls', 'A 1 a Synthetic A 1 a 300 Ls', 'Body 99 Unscanned body 99', 'A 9 a Synthetic A 9 a 700 Ls',
    'Barycentre 12', 'B 1 Synthetic B 1 500 Ls',
    'Barycentre 13, orbits barycentre 14', 'C 1 Synthetic C 1 600 Ls',
    'Parent body not known', 'X Synthetic X 800 Ls',
    'Stations, orbit not known', 'Synthetic Port Synthetic Port 210 Ls', 'Far Port Far Port', 'Synthetic Settlement Synthetic Settlement 210 Ls'])
  assert.ok(list(system(ordinary, [stations[2]])).some(row => row.startsWith('Synthetic Settlement')), 'also without a station in orbit')
})

test('an ordinary system looks as before', () => {
  const view = system([...ordinary, body('5', 'Synthetic AB 1', 'Planet', [{ Null: '0' }])], [])
  assert.deepEqual(list(view), ['Synthetic A Synthetic A 100 Ls', 'A 1 Synthetic A 1 200 Ls', 'A 1 a Synthetic A 1 a 300 Ls', '', 'AB 1 Synthetic AB 1 500 Ls'], 'only a line separates the additional objects')
  const [, additional] = map(view)
  assert.match(text(additional), /^Additional Objects Objects not directly orbiting a star 1 orbiting body found/, 'and no stray number')
  assert.deepEqual(map(system(ordinary, [])).length, 1)
})

test('the inspector claims nothing about an unscanned body', () => {
  const view = system([...partial, body('31', 'Synthetic D 1', 'Planet', [{ Star: '30' }])], [])
  assert.equal(inspect(view, 'Unscanned body 99'), 'Planet Unscanned body 99 Not scanned')
  assert.equal(inspect(view, 'Unscanned star 30'), 'Star Unscanned star 30 Not scanned')
  assert.match(inspect(view, 'Synthetic A 1'), /Rocky body .*Environment/)
})

test('the inspector lists no services that are not known', () => {
  assert.equal(inspect(system(ordinary, stations), 'Synthetic Port'), 'Starport Synthetic Port Coriolis Starport Distance from arrival 210 Ls')
})

// 1.0.1, review of finding 2.
const pairs = [...ordinary,
  body('4', 'Synthetic A 1 b', 'Planet', [{ Null: '14' }, { Planet: '2' }, { Star: '1' }]), body('5', 'Synthetic A 1 c', 'Planet', [{ Null: '14' }, { Planet: '2' }, { Star: '1' }]),
  body('6', 'Synthetic A 2', 'Planet', [{ Null: '12' }, { Null: '15' }, { Star: '1' }]), body('7', 'Synthetic A 3', 'Planet', [{ Null: '12' }, { Null: '15' }, { Star: '1' }]),
  body('8', 'Synthetic A 4', 'Planet', [{ Null: '13' }, { Star: '1' }]), body('9', 'Synthetic A 5', 'Planet', [{ Null: '13' }, { Star: '1' }])]
const marks = html => [...html.matchAll(/data-barycentre="([^"]*)"/g)].map(match => match[1])

test('the map marks each barycentre beneath a star or planet', () => {
  const rows = map(system(pairs, []))
  assert.equal(rows.length, 1, 'the planets stay with their star')
  assert.deepEqual(marks(rows[0]), ['15', '12', '13', '14'])
  for (const name of ['Barycentre 12', 'Barycentre 13', 'Barycentre 14', 'Barycentre 15']) assert.equal(text(rows[0]).split(name).length, 2, name + ' is named once')
  assert.match(text(rows[0]), /^Synthetic A K 8 orbiting bodies found/)
  assert.deepEqual(marks(map(system(ordinary, []))[0]), [], 'an ordinary row has none')
})

test('the list puts bodies below their barycentre', () => {
  const view = system(pairs, [])
  assert.deepEqual(list(view), ['Synthetic A Synthetic A 100 Ls', 'A 1 Synthetic A 1 200 Ls', 'A 1 a Synthetic A 1 a 300 Ls',
    'Barycentre 14', 'A 1 b Synthetic A 1 b 400 Ls', 'A 1 c Synthetic A 1 c 500 Ls',
    'Barycentre 15', 'Barycentre 12', 'A 2 Synthetic A 2 600 Ls', 'A 3 Synthetic A 3 700 Ls',
    'Barycentre 13', 'A 4 Synthetic A 4 800 Ls', 'A 5 Synthetic A 5 900 Ls'])
  const rows = renderToStaticMarkup(React.createElement(List, { system: view, setSystemObject: noop, showHelp: noop })).match(/<tr.*?<\/tr>/g).slice(1)
  const depth = name => Number(rows.find(row => text(row).startsWith(name)).match(/padding-left:([\d.]+)rem/)[1])
  const inOrder = [['Synthetic A', 'A 1 '], ['A 1 ', 'A 1 a'], ['Barycentre 14', 'A 1 b'], ['Barycentre 15', 'Barycentre 12'], ['Barycentre 12', 'A 2'], ['Barycentre 13', 'A 4']]
  for (const [outer, inner] of inOrder) assert.ok(depth(outer) < depth(inner), inner + ' is inside ' + outer)
  for (const [one, other] of [['A 1 ', 'Barycentre 15'], ['A 1 a', 'Barycentre 14'], ['A 2', 'A 3'], ['Barycentre 15', 'Barycentre 13']]) assert.equal(depth(one), depth(other), one + ' and ' + other)
})

test('binary stars name the barycentre they orbit', () => {
  const view = system([body('1', 'Synthetic A', 'Star', [{ Null: '10' }, { Null: '0' }]), body('2', 'Synthetic B', 'Star', [{ Null: '10' }, { Null: '0' }]), body('3', 'Synthetic AB 1', 'Planet', [{ Null: '10' }, { Null: '0' }]), body('5', 'Synthetic C 1', 'Planet', [{ Star: '4' }, { Null: '0' }])], [])
  assert.deepEqual(map(view).map(html => text(html.slice(0, html.indexOf('</h3>')))), [
    'Synthetic A K, orbits barycentre 10 in barycentre 0', 'Synthetic B K, orbits barycentre 10 in barycentre 0', 'Unscanned star 4 orbits barycentre 0', 'Barycentre 10 Orbits barycentre 0'])
  assert.deepEqual(list(view), ['Synthetic A Synthetic A , orbits barycentre 10 in barycentre 0 100 Ls', 'Synthetic B Synthetic B , orbits barycentre 10 in barycentre 0 200 Ls',
    'Star 4 Unscanned star 4 , orbits barycentre 0', 'C 1 Synthetic C 1 500 Ls', 'Barycentre 10, orbits barycentre 0', 'AB 1 Synthetic AB 1 300 Ls'])
})
