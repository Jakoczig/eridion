const test = require('node:test')
const assert = require('node:assert/strict')
const { harness } = require('../helpers/go-panel-harness.cjs')
const { page, questions, read } = require('../../scripts/release/privacy.cjs')

// One text for the launcher and the website. A stable version is not built
// while the operator's details are missing (scripts/release/build.cjs).
test('the launcher and the website show the whole notice and what is still open', t => {
  const notice = read(); const h = harness('go-privacy'); t.after(() => h.unmount())
  const launcher = h.html(); const site = page(notice)
  assert.equal(h.elements('article').length, notice.sections.length)
  for (const s of notice.sections) assert.ok(site.includes(`id="${s.id}"`), s.id)
  const plain = v => v.replace(/<[^>]*>/g, '').replace(/&#x27;|&#39;/g, "'").replace(/&quot;/g, '"').replace(/&amp;/g, '&').replace(/\s+/g, ' ')
  for (const part of notice.sections.flatMap(s => s.body).flatMap(p => p.list || [p])) {
    const shown = part.replace(/\[\[(.*?)\]\]/g, '[to be completed: $1]')
    assert.ok(plain(launcher).includes(shown), 'launcher: ' + shown.slice(0, 60)); assert.ok(plain(site).includes(shown), 'website: ' + shown.slice(0, 60))
  }
  assert.equal(/Draft/.test(launcher), notice.status !== 'approved'); assert.equal(site.includes('Draft for approval'), notice.status !== 'approved')
  if (notice.status === 'approved') assert.deepEqual(questions(notice), [])
  assert.doesNotMatch(site, /<script|src="https?:/)
  for (const id of ['desktop', 'sharing', 'lan', 'frontier', 'manual', 'external', 'website']) assert.ok(site.includes(`id="${id}"`), 'an existing link to #' + id)
})
