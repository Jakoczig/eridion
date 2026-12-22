'use strict'
// Compares two builds of one commit, file by file, for the evidence of a
// candidate. It reports and never fails: which files are the same is a fact
// to publish (docs/release/README.md), not a condition. Equal checksums here
// mean the same computer made the same bytes twice, nothing more.
//
// Usage: node scripts/release/compare.cjs DIR DIR
const crypto = require('node:crypto')
const fs = require('node:fs')
const path = require('node:path')

const sum = f => crypto.createHash('sha256').update(fs.readFileSync(f)).digest('hex')
const [a, b] = process.argv.slice(2)
if (!a || !b) throw new Error('two folders are needed')
for (const name of fs.readdirSync(a).sort()) {
  if (/^(provenance|SHA256SUMS)/.test(name)) continue // they name the build itself
  const other = path.join(b, name)
  console.log(fs.existsSync(other) && sum(path.join(a, name)) === sum(other) ? 'same     ' : 'different', name)
}
