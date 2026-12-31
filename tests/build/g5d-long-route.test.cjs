const assert = require('node:assert/strict')
const { execFileSync } = require('node:child_process')
const fs = require('node:fs')
const path = require('node:path')
const { test } = require('node:test')
const { boundaryPatches, motionPatches, routeDistancePatches } = require('../../scripts/build/g4i-terminal-stage.cjs')
const { socketPatches } = require('../../scripts/build/g4i-stage.cjs')

const root = path.join(__dirname, '../..')
const pin = '06a69635623c5bfacff51785a33fbb5f09948c9d'
const pinned = file => execFileSync('git', ['show', pin + ':' + file], { cwd: root, encoding: 'utf8' }).replaceAll('\r\n', '\n')
const read = file => fs.readFileSync(path.join(root, file), 'utf8').replaceAll('\r\n', '\n')
function staged (source, patches) {
  for (const [anchor, replacement] of patches) {
    assert.equal(source.split(anchor).length, 2, anchor.slice(0, 60))
    source = source.replace(anchor, () => replacement)
  }
  return source
}

// 25 December: physical testing with 202 plotted systems.
test('the Route page draws a system whose distance is unknown', () => {
  const page = staged(pinned('src/client/pages/nav/route.js'), routeDistancePatches)
  assert.equal(page.split('.toLocaleString(').length, 2, 'numbers are formatted in one guarded place')
  // eslint-disable-next-line no-new-func
  const text = new Function(page.match(/const distanceText = .*/)[0] + ';return distanceText')()
  assert.equal(text(null), '—')
  assert.equal(text(undefined), '—')
  assert.match(text(0), /^0 Ly$/)
  assert.match(text(12.345), /^12.3\d Ly$/)
})

test('a page that fails to draw leaves the header and its tabs', () => {
  const app = staged(staged(pinned('src/client/pages/_app.js'), motionPatches.slice(0, 1)), boundaryPatches)
  assert.match(app, /<Header \/>\}\n {8}<PageBoundary key=\{this\.props\.router\.pathname\}>\n {10}<Component \{\.\.\.pageProps\} \/>\n {8}<\/PageBoundary>/)
  assert.match(read('scripts/build/g4i/page-boundary.js'), /componentDidCatch \(error\) \{\n {4}reportClientError\('page', error\)/)
  // The module exports by name; the build says nothing about a missing one.
  const socket = staged(pinned('src/client/lib/socket.js'), socketPatches.slice(0, 1))
  assert.match(socket.slice(socket.indexOf('module.exports = {')), /\n {2}reportClientError,\n/)
})

test('the Galaxy Map draws every planned stop and waypoint', () => {
  assert.doesNotMatch(read('src/client/components/go-unified-galaxy.js'), /itineraryStops\.slice/)
  assert.doesNotMatch(read('src/client/components/go-galaxy-projection.js'), /route\.slice/)
})
