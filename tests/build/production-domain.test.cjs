const test = require('node:test')
const assert = require('node:assert/strict')
const fs = require('node:fs')
const path = require('node:path')
const { execFileSync } = require('node:child_process')

// 24 December: the website moved from eridion.fitoserver.org to eridion.org.
// 26 December: eridion.org is the only official domain. The former one is the
// maintainer's personal infrastructure; nothing of the project may need it.
const root = path.join(__dirname, '../..')
const read = file => fs.readFileSync(path.join(root, file), 'utf8').replace(/\r\n/g, '\n')
const holding = text => {
  const found = execFileSync('git', ['grep', '-lIiF', '--untracked', '-e', text, '--', '.'], { cwd: root, encoding: 'utf8' })
  return found.trim().split('\n').sort()
}

// Every file that may name the former domain, and why: a record of the past,
// or a test that it is refused. Nothing else, no instruction for today.
const FORMER = {
  'docs/protocols/eridion-frontier-website-return.md': 'history: the former callback',
  'docs/release/domain-migration.md': 'history: the change and the separation',
  'docs/testing/g2p-launcher-settings-preview.md': 'history: instructions for one old preview',
  'docs/testing/g3c-hybrid-spatial-preview.md': 'history: instructions for one old preview',
  'docs/testing/g4e-signed-atlas-evidence.md': 'history: evidence of 29 November',
  'go/internal/atlas/security_test.go': 'test: a refused redirect target',
  'tests/build/production-domain.test.cjs': 'test: this list',
  'tests/service/g2o-atlas.test.js': 'test: a refused address'
}

test('the former domain is named only where it is history or a refused address', () => {
  assert.deepEqual(holding('fitoserver'), Object.keys(FORMER).sort())
})

test('the program takes its website address from one constant', () => {
  const site = read('go/internal/site/site.go')
  assert.match(site, /Host\s+= "eridion\.org"\n/)
  assert.match(site, /Origin\s+= "https:\/\/" \+ Host\n/)
  const others = holding('eridion.org').filter(f => f.startsWith('go/') && f.endsWith('.go') && !f.endsWith('_test.go'))
  assert.deepEqual(others, ['go/internal/site/site.go'])
  for (const [file, line] of [
    ['go/internal/providers/types.go', 'const FrontierRedirectURI = site.Origin + "/auth/frontier/callback"'],
    ['go/internal/update/trust.go', 'const productionRepository = site.Origin + "/updates/"'],
    ['go/internal/desktop/authorization.go', 'const ReleasePage = site.Origin + "/releases/"'],
    ['go/internal/atlas/protocol.go', 'const Origin = site.Origin'],
    ['go/internal/atlas/manager.go', 'r.URL.Host != site.Host']
  ]) assert.ok(read(file).includes(line), file)
})

test('package, installer, read-me files, privacy notice and pages name the same website', () => {
  assert.equal(JSON.parse(read('package.json')).homepage, 'https://eridion.org/')
  assert.ok(read('resources/installer/windows/eridion.nsi').includes('!define WEBSITE "https://eridion.org/"'))
  for (const kind of ['installed', 'portable']) assert.ok(read(`resources/release/README-${kind}.txt`).includes('https://eridion.org/releases/'))
  const { page, read: notice } = require('../../scripts/release/privacy.cjs')
  const text = JSON.stringify(notice())
  assert.ok(text.includes('website eridion.org,') && text.includes('on eridion.org.'))
  assert.ok(page(notice()).includes('<link rel="canonical" href="https://eridion.org/privacy.html">'))
})
