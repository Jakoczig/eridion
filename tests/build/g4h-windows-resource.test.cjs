'use strict'
const test = require('node:test')
const assert = require('node:assert/strict')
const { build, numericVersion } = require('../../scripts/build/windows-version-resource.cjs')
const branding = require('../../scripts/build/g4h-branding-stage.cjs')
const bioValue = require('../../scripts/build/g4h-bio-value-stage.cjs')

test('Windows version resource is a valid AMD64 COFF object naming ERIDION', () => {
  const object = build('2.2.0-g4h+0123456789ab')
  assert.equal(object.readUInt16LE(0), 0x8664)
  assert.equal(object.readUInt16LE(2), 1)
  const section = object.subarray(20, 60)
  assert.equal(section.toString('ascii', 0, 5), '.rsrc')
  const raw = section.readUInt32LE(20)
  const size = section.readUInt32LE(16)
  const relocations = section.readUInt32LE(24)
  assert.equal(section.readUInt16LE(32), 1)
  // The single relocation is image-relative and targets the data entry.
  const dataEntry = object.readUInt32LE(relocations)
  assert.equal(object.readUInt16LE(relocations + 8), 3)
  const dataAt = object.readUInt32LE(raw + dataEntry)
  const length = object.readUInt32LE(raw + dataEntry + 4)
  assert.ok(dataAt + length <= size)
  const resource = object.subarray(raw + dataAt, raw + dataAt + length)
  assert.equal(resource.readUInt32LE(40), 0xFEEF04BD)
  const text = resource.toString('utf16le')
  for (const expected of ['ProductName\0ERIDION', 'FileDescription\0ERIDION', '2.2.0-g4h+0123456789ab', 'eridion-canonical.exe']) {
    assert.ok(text.replace(/\0+/g, '\0').includes(expected), expected)
  }
  assert.deepEqual(numericVersion('2.2.0-g4h+abc'), [2, 2, 0, 0])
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
