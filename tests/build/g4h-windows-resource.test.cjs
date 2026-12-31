'use strict'
const test = require('node:test')
const assert = require('node:assert/strict')
const fs = require('node:fs')
const path = require('node:path')
const { build, numericVersion } = require('../../scripts/build/windows-version-resource.cjs')
const branding = require('../../scripts/build/g4h-branding-stage.cjs')
const bioValue = require('../../scripts/build/g4h-bio-value-stage.cjs')

// Resolves resource type/id/language through the .rsrc directory tree, as
// the Windows loader does, and checks every data entry is relocated.
function resources (object) {
  const section = object.subarray(20, 60)
  assert.equal(section.toString('ascii', 0, 5), '.rsrc')
  const size = section.readUInt32LE(16)
  const raw = object.subarray(section.readUInt32LE(20), section.readUInt32LE(20) + size)
  const relocAt = section.readUInt32LE(24)
  const relocated = new Set()
  for (let i = 0; i < section.readUInt16LE(32); i++) {
    assert.equal(object.readUInt16LE(relocAt + i * 10 + 8), 3) // IMAGE_REL_AMD64_ADDR32NB
    relocated.add(object.readUInt32LE(relocAt + i * 10))
  }
  const entries = at => {
    const out = []
    const n = raw.readUInt16LE(at + 12) + raw.readUInt16LE(at + 14)
    for (let i = 0; i < n; i++) out.push([raw.readUInt32LE(at + 16 + i * 8), raw.readUInt32LE(at + 20 + i * 8)])
    return out
  }
  const found = {}
  for (const [type, typeAt] of entries(0)) {
    assert.ok(typeAt & 0x80000000)
    for (const [id, idAt] of entries(typeAt & 0x7fffffff)) {
      const [[lang, entryAt]] = entries(idAt & 0x7fffffff)
      assert.equal(lang, 0x0409)
      assert.ok(relocated.has(entryAt), 'data entry not relocated')
      const dataAt = raw.readUInt32LE(entryAt)
      const length = raw.readUInt32LE(entryAt + 4)
      assert.equal(dataAt % 8, 0)
      assert.ok(dataAt + length <= size)
      found[type + '/' + id] = raw.subarray(dataAt, dataAt + length)
    }
  }
  return found
}

test('Windows resource is a valid AMD64 COFF object naming ERIDION, with the approved icon', () => {
  const object = build('2.2.0-g4h+0123456789ab')
  assert.equal(object.readUInt16LE(0), 0x8664)
  assert.equal(object.readUInt16LE(2), 1)
  const found = resources(object)
  const version = found['16/1']
  assert.equal(version.readUInt32LE(40), 0xFEEF04BD)
  const text = version.toString('utf16le')
  for (const expected of ['ProductName\0ERIDION', 'FileDescription\0ERIDION', '2.2.0-g4h+0123456789ab', 'eridion-canonical.exe']) {
    assert.ok(text.replace(/\0+/g, '\0').includes(expected), expected)
  }
  assert.deepEqual(numericVersion('2.2.0-g4h+abc'), [2, 2, 0, 0])
  // 13 December: the approved ICO, every size, as group 3 (Wails' icon ID).
  const ico = fs.readFileSync(path.join(__dirname, '../../resources/branding/eridion-app-icon.ico'))
  const group = found['14/3']
  assert.ok(group, 'icon group 3')
  const count = ico.readUInt16LE(4)
  assert.equal(count, 7)
  assert.equal(group.readUInt16LE(2), 1)
  assert.equal(group.readUInt16LE(4), count)
  const sizes = []
  for (let i = 0; i < count; i++) {
    const id = group.readUInt16LE(6 + 14 * i + 12)
    const image = found['3/' + id]
    const at = 6 + 16 * i
    assert.ok(image, 'icon image ' + id)
    assert.ok(image.equals(ico.subarray(ico.readUInt32LE(at + 12), ico.readUInt32LE(at + 12) + ico.readUInt32LE(at + 8))))
    assert.equal(group.readUInt32LE(6 + 14 * i + 8), image.length)
    sizes.push(group[6 + 14 * i] || 256)
  }
  assert.deepEqual(sizes, [16, 24, 32, 48, 64, 128, 256])
})

test('G4H staging patches change only visible text', () => {
  for (const [file, anchor, replacement] of branding.patches) {
    assert.ok(file.startsWith('src/client/'))
    assert.ok(anchor.includes('DAEDALUS') && !replacement.includes('DAEDALUS') && replacement.includes('ERIDION'))
    assert.equal(anchor.replace(/DAEDALUS/g, 'ERIDION'), replacement)
  }
  for (const [, anchor, replacement] of bioValue.patches) {
    assert.ok(replacement.startsWith(anchor) && replacement.includes('if first logged'))
  }
})
