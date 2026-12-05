'use strict'
// Windows version resource for the ERIDION executable (G4H).
//
// Writes a minimal COFF object (go/cmd/daedalus/rsrc_windows_amd64.syso) with
// one .rsrc section holding an RT_VERSION resource. The Go linker merges it
// into Windows/AMD64 builds only, so File Explorer, Task Manager and the
// file's Properties show "ERIDION" and the build version. No third-party
// tool is involved; the layout follows the PE/COFF specification.
//
// Usage: node scripts/build/windows-version-resource.cjs <version> [output]
const fs = require('node:fs')
const path = require('node:path')

function utf16z (text) {
  return Buffer.from(text + '\0', 'utf16le')
}

function pad4 (buffer) {
  const extra = (4 - (buffer.length % 4)) % 4
  return extra ? Buffer.concat([buffer, Buffer.alloc(extra)]) : buffer
}

// One VS_VERSIONINFO-style node: header, key, value, children.
function node (key, value, type, children = [], valueLengthOverride) {
  const header = Buffer.alloc(6)
  const keyBytes = pad4(Buffer.concat([header, utf16z(key)]))
  const valueBytes = value ? pad4(value) : Buffer.alloc(0)
  const body = Buffer.concat([keyBytes, valueBytes, ...children.map(pad4)])
  body.writeUInt16LE(body.length, 0)
  let valueLength = 0
  if (valueLengthOverride != null) valueLength = valueLengthOverride
  else if (value) valueLength = type === 1 ? value.length / 2 : value.length
  body.writeUInt16LE(valueLength, 2)
  body.writeUInt16LE(type, 4)
  return body
}

function numericVersion (version) {
  const parts = String(version).split(/[.+-]/).map(Number).filter(n => Number.isInteger(n) && n >= 0 && n <= 0xffff)
  while (parts.length < 4) parts.push(0)
  return parts.slice(0, 4)
}

function versionInfo ({ version, description = 'ERIDION', product = 'ERIDION', original = 'eridion-canonical.exe' }) {
  const [a, b, c, d] = numericVersion(version)
  const fixed = Buffer.alloc(52)
  const words = [0xFEEF04BD, 0x00010000, (a << 16 | b) >>> 0, (c << 16 | d) >>> 0, (a << 16 | b) >>> 0, (c << 16 | d) >>> 0, 0x3F, 0, 0x00040004, 1, 0, 0, 0]
  words.forEach((w, i) => fixed.writeUInt32LE(w >>> 0, i * 4))
  const numeric = [a, b, c, d].join('.')
  const strings = [['CompanyName', 'ERIDION contributors'], ['FileDescription', description], ['FileVersion', numeric], ['InternalName', 'ERIDION'],
    ['OriginalFilename', original], ['ProductName', product], ['ProductVersion', String(version)]]
  const table = node('040904B0', null, 1, strings.map(([k, v]) => node(k, utf16z(v), 1)))
  const translation = Buffer.alloc(4)
  translation.writeUInt16LE(0x0409, 0)
  translation.writeUInt16LE(0x04B0, 2)
  const children = [node('StringFileInfo', null, 1, [table]), node('VarFileInfo', null, 1, [node('Translation', translation, 0)])]
  return node('VS_VERSION_INFO', fixed, 0, children)
}

// Resource tree: type 16 (RT_VERSION) / name 1 / language 0x0409.
function coffObject (resource) {
  const dir = entries => {
    const b = Buffer.alloc(16 + entries.length * 8)
    b.writeUInt16LE(entries.length, 14) // NumberOfIdEntries
    entries.forEach(([id, offset, subdir], i) => {
      b.writeUInt32LE(id, 16 + i * 8)
      b.writeUInt32LE((offset | (subdir ? 0x80000000 : 0)) >>> 0, 20 + i * 8)
    })
    return b
  }
  const rootSize = 24
  const nameSize = 24
  const langSize = 24
  const dataEntryAt = rootSize + nameSize + langSize
  const dataAt = dataEntryAt + 16 + 8 // 8-byte aligned resource data
  const root = dir([[16, rootSize, true]])
  const names = dir([[1, rootSize + nameSize, true]])
  const langs = dir([[0x0409, dataEntryAt, false]])
  const entry = Buffer.alloc(16)
  entry.writeUInt32LE(dataAt, 0) // relocated to an image-relative address
  entry.writeUInt32LE(resource.length, 4)
  const section = Buffer.concat([root, names, langs, entry, Buffer.alloc(8), resource])
  const header = Buffer.alloc(20)
  const sectionHeader = Buffer.alloc(40)
  const relocation = Buffer.alloc(10)
  const symbol = Buffer.alloc(18)
  const rawAt = 20 + 40
  const relocAt = rawAt + section.length
  const symbolsAt = relocAt + relocation.length
  header.writeUInt16LE(0x8664, 0) // AMD64
  header.writeUInt16LE(1, 2)
  header.writeUInt32LE(symbolsAt, 8)
  header.writeUInt32LE(1, 12)
  sectionHeader.write('.rsrc', 0, 'ascii')
  sectionHeader.writeUInt32LE(section.length, 16)
  sectionHeader.writeUInt32LE(rawAt, 20)
  sectionHeader.writeUInt32LE(relocAt, 24)
  sectionHeader.writeUInt16LE(1, 32)
  sectionHeader.writeUInt32LE(0x40000040, 36) // initialized data, readable
  relocation.writeUInt32LE(dataEntryAt, 0)
  relocation.writeUInt32LE(0, 4)
  relocation.writeUInt16LE(0x0003, 8) // IMAGE_REL_AMD64_ADDR32NB
  symbol.write('.rsrc', 0, 'ascii')
  symbol.writeInt16LE(1, 12)
  symbol.writeUInt8(3, 16) // IMAGE_SYM_CLASS_STATIC
  const strings = Buffer.alloc(4)
  strings.writeUInt32LE(4, 0)
  return Buffer.concat([header, sectionHeader, section, relocation, symbol, strings])
}

function build (version) {
  return coffObject(versionInfo({ version }))
}

if (require.main === module) {
  const version = process.argv[2]
  if (!version) throw new Error('version required')
  const out = process.argv[3] || path.join(__dirname, '../../go/cmd/daedalus/rsrc_windows_amd64.syso')
  fs.writeFileSync(out, build(version))
  console.log('Windows version resource written: ' + path.relative(process.cwd(), out))
}

module.exports = { build, versionInfo, numericVersion }
