const test = require('node:test')
const assert = require('node:assert/strict')
const { harness } = require('../helpers/go-panel-harness.cjs')

// 11 December: Community Goals shows running goals only. An ended or
// complete goal, or one whose deadline is unknown, stays out, whatever an
// older journal subscription or an older Frontier snapshot says.
test('only goals with a future deadline that are not complete are active', () => {
  const h = harness('go-community-goals')
  try {
    const now = Date.parse('2026-12-11T19:00:00Z')
    const progress = (id, fields) => ({ entity: id, title: 'progress_snapshot', at: '2026-12-01T00:00:00Z', details: { fields } })
    const page = {
      goalMembership: { known: true, ids: ['1', '2', '3', '4'] },
      current: [
        progress('1', { Title: 'Running', Expiry: '2026-12-18T07:00:00Z', IsComplete: false, PlayerContribution: '40', TierReached: 'Tier 2', CurrentTotal: '900' }),
        progress('2', { Title: 'Ended', Expiry: '2026-11-20T07:00:00Z', IsComplete: false }),
        progress('3', { Title: 'Complete', Expiry: '2026-12-20T07:00:00Z', IsComplete: true }),
        progress('4', { Title: 'Deadline unknown', IsComplete: false })
      ],
      reference: [{
        field: 'communityGoals',
        source: 'frontier',
        stale: true,
        eligible: false,
        fetchedAt: '2026-11-01T00:00:00Z',
        value: { global: [{ id: '5', title: 'Old global', expiry: '2026-11-15T07:00:00Z' }, { id: '6', title: 'Global running', expiry: '2026-12-25T07:00:00Z', targetTotal: '5000' }] }
      }]
    }
    const active = h.exports.activeGoalCards(page, now)
    assert.deepEqual(active.map(goal => goal.title), ['Running', 'Global running'])
    const running = active[0]
    assert.equal(running.contribution, '40'); assert.equal(running.tier, 'Tier 2'); assert.equal(running.total, '900'); assert.equal(running.subscribed, true)
    assert.equal(active[1].target, '5000'); assert.equal(active[1].subscribed, false)
    // All of them stay in the stored records.
    assert.equal(h.exports.goalCards(page).length, 6)
    assert.deepEqual(h.exports.activeGoalCards(page, Date.parse('2026-12-30T00:00:00Z')), [])
  } finally { h.unmount() }
})
