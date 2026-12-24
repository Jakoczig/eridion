const assert = require('node:assert/strict')
const fs = require('node:fs')
const path = require('node:path')
const { test } = require('node:test')

// 24 December: `npm run clean` called a script that had been removed (audit
// finding D10). Every npm script must find what it calls.
test('npm scripts call only scripts and files that exist', () => {
  const root = path.join(__dirname, '../..')
  const { scripts } = JSON.parse(fs.readFileSync(path.join(root, 'package.json'), 'utf8'))
  for (const [name, command] of Object.entries(scripts)) {
    for (const [, called] of command.matchAll(/npm run ([\w:-]+)/g)) assert.ok(scripts[called], `${name} calls the missing script ${called}`)
    for (const [file] of command.matchAll(/(?<![\w./-])(?:scripts|src|tests)\/[\w./-]+\.c?js\b/g)) assert.ok(fs.existsSync(path.join(root, file)), `${name} names the missing file ${file}`)
  }
})
