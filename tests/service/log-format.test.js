const test = require('node:test')
const assert = require('node:assert/strict')
const { objectToHtml } = require('../../src/client/lib/format.js')

// Security review for 1.0.0: names in the journal come from other players.
test('journal text cannot become markup on the log page', () => {
  const attack = '<img src=x onerror=alert(1)>'
  const html = objectToHtml({ Name: attack, [attack]: 1, Crew: [attack, { Rank: `"'${attack}` }], Wing: { Leader: attack } })
  assert.doesNotMatch(html, /<img|<script/i)
  assert.equal(html.match(/&lt;img src=x onerror=alert\(1\)&gt;/g).length, 5)
  // Ordinary entries look as before.
  assert.equal(objectToHtml({ StarSystem: 'Sol', Docked: true, _checksum: 'x' }), '<div class="text-formatted-object"><div class="text-formatted-object-property" data-depth="0" style="padding-left: 0rem;"><label>Star System</label> <span class="text-formatted-object-value">Sol</span></div><div class="text-formatted-object-property" data-depth="0" style="padding-left: 0rem;"><label>Docked</label> <span class="text-formatted-object-value">true</span></div></div>')
})
