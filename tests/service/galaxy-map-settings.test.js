const test = require('node:test')
const assert = require('node:assert/strict')
const { harness } = require('../helpers/go-panel-harness.cjs')

// 19 December (maintainer request, approved prototype): the deletion offered
// when the Galaxy Map is turned off names what it holds; only downloaded map
// data counts. The section states never invent an install.
test('Galaxy Map data sizes and section states', () => {
  const h = harness('go-companion', null, 'mapDataSizes')
  const atlas = harness('go-atlas', null, 'AtlasSettings')
  const spatial = harness('go-spatial', null, 'SpatialSettings')
  try {
    const sizes = h.exports.mapDataSizes
    assert.deepEqual(sizes({ installed: 'a', cacheBytes: 10 }, { bubbleInstalled: true, bubbleDiskBytes: 3, cacheBytes: 4, offlineBytes: 5, installed: 'b', metadataBytes: 2 }), { galaxy: 10, local: 14, total: 24 })
    assert.deepEqual(sizes({ installed: '', cacheBytes: 99 }, { bubbleInstalled: false, bubbleDiskBytes: 3, cacheBytes: 0, offlineBytes: 0, installed: '', metadataBytes: 7 }), { galaxy: 0, local: 0, total: 0 })
    const { atlasState } = atlas.exports
    assert.equal(atlasState({ installed: 'a' }, false), 'Off')
    assert.equal(atlasState({ busy: true, estimated: 200, downloaded: 50 }, true), 'Installing · 25%')
    assert.equal(atlasState({ installed: 'a', updateAvailable: true }, true), 'Update available')
    assert.equal(atlasState({ installed: 'a' }, true), 'Installed · offline ready')
    assert.equal(atlasState({ metered: true }, true), 'Paused on metered connection')
    const { spatialState, offlineRequirement } = spatial.exports
    assert.equal(spatialState({ offlineRunning: true, offlineBytes: 50, offlineTotal: 100 }, true), 'Downloading offline atlas · 50%')
    assert.equal(spatialState({ offlineComplete: true, bubbleInstalled: true }, true), 'Offline atlas complete')
    assert.equal(spatialState({ bubbleInstalled: true }, true), 'Bubble available offline')
    assert.equal(spatialState({ bubbleInstalled: true }, false), 'Off')
    assert.equal(offlineRequirement(1000 * 1048576), 1000 * 1048576 + 100 * 1048576 + 256 * 1048576)
    // 21 December: a pending update and the estimated duration.
    assert.equal(spatialState({ offlineRunning: true, offlinePending: 'b', offlineBytes: 25, offlineTotal: 100 }, true), 'Updating offline atlas · 25%')
    const { duration } = spatial.exports
    assert.equal(duration(7600), 'about 2 hours')
    assert.equal(duration(600), 'about 10 minutes')
  } finally { h.unmount(); atlas.unmount(); spatial.unmount() }
})

test('the detailed local atlas is greyed out while the Galaxy Map is off', async () => {
  const config = { closeMode: 'tray', galaxyMap: false, localAtlas: true }
  const h = harness('go-companion', name => name === 'getGoLauncher' ? { config } : {}, 'CompanionSettings')
  h.props.role = 'owner'
  try {
    h.html(); await h.flush()
    const galaxyButton = h.elements('button').find(b => b.props.children === 'Galaxy Map')
    galaxyButton.props.onClick()
    const html = h.html()
    assert.match(html, /Enable Galaxy Map/)
    assert.match(html, /<input type="checkbox" disabled=""\/> Enable detailed local atlas/)
    assert.doesNotMatch(html, /Show Map During FSD|Open local dashboard|Advanced map management|Clear map data/)
    assert.match(html, /aria-label="Galaxy atlas" aria-disabled="true"/)
  } finally { h.unmount() }
})
