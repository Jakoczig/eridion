const assert = require('node:assert/strict')
const fs = require('node:fs')
const path = require('node:path')
const { test } = require('node:test')

const source = fs.readFileSync(path.join(__dirname, '../../scripts/build/g4i/native-controls.js'), 'utf8').replaceAll('\r\n', '\n')
// eslint-disable-next-line no-new-func
const { nativeControlsClient } = new Function(source.replaceAll('export ', '') + ';return { nativeControlsClient, PENDING }')()
const settle = async () => { for (let i = 0; i < 10; i++) await Promise.resolve() }

// A manual clock: timers run only when the test says so.
function clock () {
  const queue = new Map()
  let id = 0
  let time = 0
  return {
    setTimeout: (run, ms) => { queue.set(++id, { run, at: time + ms }); return id },
    clearTimeout: key => queue.delete(key),
    now: () => time,
    pending: () => queue.size,
    async step () {
      const [key, next] = [...queue].sort((a, b) => a[1].at - b[1].at)[0] || []
      if (!next) return false
      queue.delete(key)
      time = next.at
      next.run()
      await settle()
      return true
    }
  }
}

// The host as it behaves since 11 December: a finished operation and the
// next ticket appear together.
function host () {
  const state = { on: false, ticket: 1, operation: null, busy: false, reads: 0, runs: 0 }
  return {
    state,
    view: () => ({ canToggleLights: !state.busy, ticket: state.busy ? '' : 't' + state.ticket, operation: state.operation && { ...state.operation }, busy: state.busy, lightsOn: state.on }),
    run: async request => {
      state.runs++
      if (state.busy || request.ticket !== 't' + state.ticket) throw Error('The game changed since this page loaded. Try again.')
      state.busy = true
      state.operation = { id: request.id, action: request.action, state: 'waiting_focus' }
      return { ...state.operation }
    },
    finish: outcome => { state.busy = false; state.ticket++; state.operation.state = outcome; if (outcome === 'confirmed') state.on = !state.on }
  }
}

test('ten on and off cycles without leaving the page', async () => {
  const h = host()
  const timers = clock()
  let view
  const client = nativeControlsClient({ read: async () => { h.state.reads++; return h.view() }, run: h.run, onChange: v => { view = v }, timers, now: timers.now })
  await client.refresh()
  for (let i = 0; i < 20; i++) {
    assert.ok(view.ticket && view.canToggleLights, 'click ' + (i + 1))
    await client.act('shipLights.toggle', 'id-' + i)
    await settle()
    // The operation reads the same several times: the old page stopped here.
    for (let n = 0; n < 4; n++) assert.ok(await timers.step(), 'still following')
    h.state.operation.state = 'checking'
    await client.refresh() // a Status event just before the host finishes
    h.finish('confirmed')
    assert.ok(await timers.step())
    assert.equal(view.operation.state, 'confirmed')
    assert.equal(view.lightsOn, i % 2 === 0)
    assert.equal(timers.pending(), 0, 'nothing is polled once the host is free')
  }
  assert.equal(h.state.runs, 20)
})

test('an older reply never replaces a newer one', async () => {
  const replies = []
  const timers = clock()
  let view
  const client = nativeControlsClient({ read: () => new Promise(resolve => replies.push(resolve)), run: async r => ({ id: r.id, action: r.action, state: 'waiting_focus' }), onChange: v => { view = v }, timers, now: timers.now })
  client.refresh()
  client.refresh()
  replies[1]({ ticket: 'new' })
  await settle()
  replies[0]({ ticket: 'old' })
  await settle()
  assert.equal(view.ticket, 'new')
  // A read from before the click cannot bring the spent ticket back.
  client.refresh()
  await client.act('shipLights.toggle', 'id')
  replies[2]({ ticket: 'new', canToggleLights: true })
  await settle()
  assert.equal(view.ticket, '')
  assert.equal(view.busy, true)
})

test('following is bounded, pauses on a hidden page and ends with it', async () => {
  const timers = clock()
  let visible = true
  let reads = 0
  const client = nativeControlsClient({ read: async () => { reads++; return { busy: true, operation: { id: 'x', state: 'checking' } } }, onChange: () => {}, visible: () => visible, timers, now: timers.now })
  await client.refresh()
  while (await timers.step()) assert.ok(reads < 400)
  assert.ok(timers.now() >= 44000 && timers.now() <= 46000, 'at most 45 seconds')
  await client.refresh()
  visible = false
  await timers.step()
  assert.equal(timers.pending(), 0, 'a hidden page reads nothing')
  visible = true
  await client.refresh()
  client.stop()
  assert.equal(timers.pending(), 0)
})

test('a lost connection or refusal is reported and never repeated', async () => {
  const timers = clock()
  let runs = 0
  let failing = true
  let view
  const client = nativeControlsClient({ read: async () => { if (failing) throw Error('offline'); return { ticket: 't', canToggleLights: true } }, run: async () => { runs++; throw Error('The connection to ERIDION was interrupted. Retry.') }, onChange: v => { view = v }, timers, now: timers.now })
  await client.refresh()
  assert.equal(view, undefined)
  failing = false
  await client.refresh()
  await assert.rejects(client.act('shipLights.toggle', 'id'), /interrupted/)
  await settle()
  while (await timers.step());
  assert.equal(runs, 1)
  assert.equal(view.ticket, 't')
})
