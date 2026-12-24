const assert = require('node:assert/strict')
const { execFileSync } = require('node:child_process')
const { test } = require('node:test')
const { addNavEntry } = require('../../scripts/build/g4e-stage.cjs')

test('the only change to the original menu is the Galaxy Map Navigation entry', () => {
  const pin = '06a69635623c5bfacff51785a33fbb5f09948c9d'
  const input = execFileSync('git', ['show', pin + ':src/client/lib/navigation-items.js'], { encoding: 'utf8' })
  const added = addNavEntry(input)
  const entry = / {6}name: 'Galaxy Map',\n {6}icon: 'system-orbits',\n {6}url: '\/nav\/galaxy'\n {4}},\n {4}\{\n/
  assert.equal(added.replace(entry, ''), input)
  assert.match(added.slice(added.indexOf('function NavPanelNavItems'), added.indexOf('function EngineeringPanelNavItems')), entry)
  assert.throws(() => addNavEntry(added), /Pinned Navigation subpages/)
})
