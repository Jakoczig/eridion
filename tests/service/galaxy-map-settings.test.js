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
    // Changed by mandate (22 December): the state follows the connection the
    // system reports, not the setting alone (this asserted metered: true).
    assert.equal(atlasState({ metered: true, paused: true, connection: 'metered' }, true), 'Paused on metered connection')
    assert.equal(atlasState({ metered: true, paused: true, connection: 'unknown' }, true), 'Paused · connection type unknown')
    assert.equal(atlasState({ metered: true, paused: false, connection: 'unmetered' }, true), 'Installing soon')
    const { spatialState, offlineConfirmation, offlineControls } = spatial.exports
    assert.equal(spatialState({ offlineRunning: true, offlineBytes: 50, offlineTotal: 100 }, true), 'Downloading offline atlas · 50%')
    assert.equal(spatialState({ offlineComplete: true, bubbleInstalled: true }, true), 'Offline atlas complete')
    assert.equal(spatialState({ bubbleInstalled: true }, true), 'Bubble available offline')
    assert.equal(spatialState({ bubbleInstalled: true }, false), 'Off')
    assert.equal(spatialState({ metered: true, paused: true, connection: 'unknown' }, true), 'Paused · connection type unknown')
    // 22 December (review): no fallback requirement any more (this asserted
    // offlineRequirement): confirmation waits for the host's plan of the
    // exact target and carries its release, signed total and download size.
    assert.equal(offlineConfirmation({ offlineTarget: 'a', offlineTargetTotal: 100 }), null, 'no plan yet')
    assert.equal(offlineConfirmation({ offlinePlanReady: true, offlineTarget: 'a', offlineTargetTotal: 0, offlineRequired: 300 }), null, 'no signed total')
    assert.deepEqual(offlineConfirmation({ offlinePlanReady: true, offlineTarget: 'b', offlineTargetTotal: 120, offlineNeeded: 40, offlineRequired: 300 }), { release: 'b', bytes: 120, needed: 40 })
    // Controls: a pending update keeps its own Cancel and Resume while the
    // installed offline atlas is complete.
    assert.equal(offlineControls({ offlineWanted: true, offlineComplete: true }), null)
    assert.deepEqual(offlineControls({ offlineWanted: true, offlineComplete: true, offlinePending: 'b', offlineRunning: true }), { kind: 'update', running: true, ready: false })
    assert.deepEqual(offlineControls({ offlineWanted: true, offlineComplete: true, offlinePending: 'b', offlinePaused: true, offlinePlanReady: true, offlineTarget: 'b', offlineTargetTotal: 120, offlineRequired: 300 }), { kind: 'update', running: false, ready: true })
    assert.deepEqual(offlineControls({ offlineWanted: true, offlineComplete: false, offlineRunning: false }), { kind: 'install', running: false, ready: false })
    assert.equal(spatialState({ offlinePending: 'b', offlinePaused: true, offlineComplete: true }, true), 'Offline atlas complete · update paused')
    // 21 December: a pending update and the estimated duration.
    assert.equal(spatialState({ offlineRunning: true, offlinePending: 'b', offlineBytes: 25, offlineTotal: 999, offlineTargetTotal: 100 }, true), 'Updating offline atlas · 25%')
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

// 22 December: a system that does not say whether the connection is metered
// must not leave the downloads waiting without a word.
test('an unknown connection type is said and offers an explicit override', async () => {
  const saved = []
  const config = { closeMode: 'tray', galaxyMap: true, localAtlas: true }
  let connection = 'unknown'
  const h = harness('go-companion', name => name === 'getGoLauncher' ? { config } : name === 'getGoAtlasStatus' || name === 'getGoSpatialStatus' ? { metered: true, paused: connection !== 'unmetered', connection } : {}, 'CompanionSettings')
  h.props.role = 'owner'
  const send = h.props.sendEvent
  h.props.sendEvent = async (name, message) => { if (name === 'setGoCompanion') { saved.push(message); Object.assign(config, message); return { config } } return send(name, message) }
  const open = async () => { h.html(); await h.flush(); h.elements('button').find(b => b.props.children === 'Galaxy Map').props.onClick(); h.html(); await h.flush(); await h.flush(); return h.html() }
  try {
    const html = await open()
    assert.match(html, /Map downloads are waiting: this computer does not report whether the connection is metered\./)
    assert.match(html, /<input type="checkbox"\/> Download when the connection type is unknown/)
    assert.deepEqual(saved, [], 'the override is never set by itself')
  } finally { h.unmount() }
  connection = 'metered'
  const known = harness('go-companion', name => name === 'getGoLauncher' ? { config } : { metered: true, paused: true, connection }, 'CompanionSettings')
  known.props.role = 'owner'
  try {
    known.html(); await known.flush(); known.elements('button').find(b => b.props.children === 'Galaxy Map').props.onClick(); known.html(); await known.flush(); await known.flush()
    assert.doesNotMatch(known.html(), /connection type is unknown/)
  } finally { known.unmount() }
})
