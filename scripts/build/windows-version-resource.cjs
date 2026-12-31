'use strict'
// Windows version resource for the ERIDION executable (G4H).
//
// Writes a minimal COFF object (go/cmd/daedalus/rsrc_windows_amd64.syso) with
// one .rsrc section holding an RT_VERSION resource and the approved
// application icon (RT_ICON images and an RT_GROUP_ICON). The Go linker merges it
// into Windows/AMD64 builds only, so File Explorer, Task Manager and the
// file's Properties show "ERIDION" and the build version. No third-party
// tool is involved; the layout follows the PE/COFF specification.
//
// Usage: node scripts/build/windows-version-resource.cjs <version> [output] [original file name]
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

// The approved application icon (13 December): every image of the ICO as an
// RT_ICON, and one RT_GROUP_ICON with ID 3, which Wails loads for the window
// and taskbar icon; Explorer shows the first icon group.
const ICON = path.join(__dirname, '../../resources/branding/eridion-app-icon.ico')

function iconResources (ico) {
  if (ico.readUInt16LE(0) !== 0 || ico.readUInt16LE(2) !== 1) throw new Error('not an icon file')
  const count = ico.readUInt16LE(4)
  const group = Buffer.alloc(6 + 14 * count)
  group.writeUInt16LE(1, 2)
  group.writeUInt16LE(count, 4)
  const icons = []
  for (let i = 0; i < count; i++) {
    const at = 6 + 16 * i
    const size = ico.readUInt32LE(at + 8)
    const offset = ico.readUInt32LE(at + 12)
    if (offset + size > ico.length) throw new Error('truncated icon file')
    ico.copy(group, 6 + 14 * i, at, at + 12) // width .. bytesInRes
    group.writeUInt16LE(i + 1, 6 + 14 * i + 12) // RT_ICON id
    icons.push({ type: 3, id: i + 1, data: ico.subarray(offset, offset + size) })
  }
  return [...icons, { type: 14, id: 3, data: group }]
}

// Resource tree: type / name / language 0x0409, IDs ascending at each level.
function coffObject (resources) {
  const dir = entries => {
    const b = Buffer.alloc(16 + entries.length * 8)
    b.writeUInt16LE(entries.length, 14) // NumberOfIdEntries
    entries.forEach(([id, offset, subdir], i) => {
      b.writeUInt32LE(id, 16 + i * 8)
      b.writeUInt32LE((offset | (subdir ? 0x80000000 : 0)) >>> 0, 20 + i * 8)
    })
    return b
  }
  const sorted = [...resources].sort((a, b) => a.type - b.type || a.id - b.id)
  const types = [...new Set(sorted.map(r => r.type))]
  // Layout: root, one name directory per type, one language directory per
  // resource, the data entries, then the 8-byte aligned data.
  const rootSize = 16 + types.length * 8
  const nameSizes = types.map(t => 16 + sorted.filter(r => r.type === t).length * 8)
  const namesAt = rootSize
  const langsAt = namesAt + nameSizes.reduce((a, b) => a + b, 0)
  const entriesAt = langsAt + sorted.length * 24
  let dataAt = entriesAt + sorted.length * 16
  dataAt += (8 - (dataAt % 8)) % 8
  const parts = []
  const root = dir(types.map((t, i) => [t, namesAt + nameSizes.slice(0, i).reduce((a, b) => a + b, 0), true]))
  parts.push(root)
  let index = 0
  for (const t of types) {
    const ofType = sorted.filter(r => r.type === t)
    parts.push(dir(ofType.map((r, k) => [r.id, langsAt + (index + k) * 24, true])))
    index += ofType.length
  }
  sorted.forEach((r, i) => parts.push(dir([[0x0409, entriesAt + i * 16, false]])))
  const datas = []
  let cursor = dataAt
  const relocations = []
  sorted.forEach((r, i) => {
    const entry = Buffer.alloc(16)
    entry.writeUInt32LE(cursor, 0) // relocated to an image-relative address
    entry.writeUInt32LE(r.data.length, 4)
    parts.push(entry)
    relocations.push(entriesAt + i * 16)
    const padded = Buffer.concat([r.data, Buffer.alloc((8 - (r.data.length % 8)) % 8)])
    datas.push(padded)
    cursor += padded.length
  })
  const head = Buffer.concat(parts)
  const section = Buffer.concat([head, Buffer.alloc(dataAt - head.length), ...datas])
  const header = Buffer.alloc(20)
  const sectionHeader = Buffer.alloc(40)
  const relocation = Buffer.alloc(10 * relocations.length)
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
  sectionHeader.writeUInt16LE(relocations.length, 32)
  sectionHeader.writeUInt32LE(0x40000040, 36) // initialized data, readable
  relocations.forEach((at, i) => {
    relocation.writeUInt32LE(at, i * 10)
    relocation.writeUInt32LE(0, i * 10 + 4)
    relocation.writeUInt16LE(0x0003, i * 10 + 8) // IMAGE_REL_AMD64_ADDR32NB
  })
  symbol.write('.rsrc', 0, 'ascii')
  symbol.writeInt16LE(1, 12)
  symbol.writeUInt8(3, 16) // IMAGE_SYM_CLASS_STATIC
  const strings = Buffer.alloc(4)
  strings.writeUInt32LE(4, 0)
  return Buffer.concat([header, sectionHeader, section, relocation, symbol, strings])
}

function build (version, icon = fs.readFileSync(ICON), names = {}) {
  return coffObject([{ type: 16, id: 1, data: versionInfo({ version, ...names }) }, ...iconResources(icon)])
}

if (require.main === module) {
  const version = process.argv[2]
  if (!version) throw new Error('version required')
  const out = process.argv[3] || path.join(__dirname, '../../go/cmd/daedalus/rsrc_windows_amd64.syso')
  fs.writeFileSync(out, build(version, undefined, process.argv[4] ? { original: process.argv[4] } : {}))
  console.log('Windows version resource written: ' + path.relative(process.cwd(), out))
}

module.exports = { build, versionInfo, numericVersion, iconResources }
