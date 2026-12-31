'use strict'
// API reference library (docs/api-reference): offline integrity, the refresh
// tool's safety rules, coverage of every integration, and exclusion from the
// shipped application. No test touches the network.
const test = require('node:test')
const assert = require('node:assert/strict')
const fs = require('node:fs')
const path = require('node:path')
const tool = require('../../scripts/docs/api-reference.cjs')

const root = path.resolve(__dirname, '../..')
const library = path.join(root, 'docs/api-reference')
const manifest = JSON.parse(fs.readFileSync(path.join(library, 'manifest.json'), 'utf8'))

test('the committed library matches its manifest offline', () => {
  const result = tool.check(manifest)
  assert.deepEqual(result.errors, [])
  assert.ok(result.committed > 300, 'committed vendor files are verified')
})

test('every committed source carries its licence; cache-only and link-only sources commit no copy', () => {
  for (const s of manifest.sources) {
    if (s.redistribution === 'committed') {
      assert.ok(fs.existsSync(path.join(root, s.licenseFile)), s.id + ' licence file')
      assert.ok(s.localPath.startsWith('docs/api-reference/'), s.id + ' stays in the library')
    } else {
      assert.ok(!s.localPath, s.id + ' must not name a committed copy')
      const dir = path.join(library, s.provider, 'vendor', s.id)
      assert.ok(!fs.existsSync(dir), s.id + ' has no committed copy')
    }
  }
})

test('no committed library file is hidden by a .gitignore rule', () => {
  const { execFileSync } = require('node:child_process')
  const files = manifest.sources.filter(s => s.redistribution === 'committed').flatMap(s => s.files ? s.files.map(f => path.posix.join(s.localPath, f.path)) : [s.localPath])
  let ignored = ''
  try { ignored = execFileSync('git', ['check-ignore', '--no-index', '--stdin'], { cwd: root, input: files.join('\n') }).toString() } catch (e) { ignored = e.stdout ? e.stdout.toString() : '' }
  assert.equal(ignored.trim(), '', 'ignored library files would be missing from commits: ' + ignored)
  // Pinned bytes must survive checkout on Windows (core.autocrlf): no line-ending conversion.
  const attrs = execFileSync('git', ['check-attr', 'text', '--stdin'], { cwd: root, input: files.join('\n') }).toString().trim().split('\n')
  const converted = attrs.filter(line => !line.endsWith(': text: unset'))
  assert.deepEqual(converted, [], 'library files without -text would change on Windows checkouts')
})

test('every integrated service has a page, a coverage entry and a mapped integration', () => {
  const required = ['frontier', 'journal', 'inara', 'edsm', 'eddn', 'spansh', 'edastro', 'canonn', 'elitebgs', 'raven', 'galnet', 'fdevids']
  const ids = manifest.providers.map(p => p.id)
  for (const id of required) assert.ok(ids.includes(id), id)
  for (const p of manifest.providers) {
    assert.ok(fs.existsSync(path.join(library, p.directory, 'README.md')), p.id + ' page')
    assert.ok(p.integrations.length > 0, p.id + ' integration map')
    for (const i of p.integrations) assert.ok(fs.existsSync(path.join(root, i.code)), `${p.id}: ${i.code} exists`)
  }
  // Every provider host the Go runtime may contact is covered by a page.
  const adapters = fs.readFileSync(path.join(root, 'go/internal/providers/adapters.go'), 'utf8').replace(/\r\n/g, '\n')
  const allow = adapters.slice(adapters.indexOf('func allowedEndpoint'), adapters.indexOf('\n}\n', adapters.indexOf('func allowedEndpoint')))
  const consts = Object.fromEntries([...fs.readFileSync(path.join(root, 'go/internal/providers/community_reference.go'), 'utf8').matchAll(/(\w+Host)\s*=\s*"([^"]+)"/g)].map(m => [m[1], m[2]]))
  const hosts = [...allow.matchAll(/^\s*case (.+):\s*$/gm)].flatMap(m => m[1].split(',').map(x => x.trim()).map(x => x.startsWith('"') ? x.slice(1, -1) : consts[x]))
  assert.ok(hosts.length >= 10 && hosts.every(h => /\./.test(h)), 'allowlist hosts parsed: ' + hosts)
  const readme = fs.readdirSync(library).filter(d => fs.existsSync(path.join(library, d, 'README.md'))).map(d => fs.readFileSync(path.join(library, d, 'README.md'), 'utf8')).join('\n') + JSON.stringify(manifest)
  const aliases = { 'cms.zaonce.net': 'GalNet', 'eddn.edcd.io:4430': 'eddn.edcd.io', 'companion.orerve.net': 'companion.orerve.net', 'auth.frontierstore.net': 'auth.frontierstore.net' }
  for (const host of hosts) assert.ok(readme.includes(aliases[host] || host), 'no reference page mentions ' + host)
})

test('the refresh gate refuses unapproved, insecure and credential-bearing requests', () => {
  const m = { approvedHosts: ['docs.example.test'] }
  assert.ok(tool.assertApprovedUrl('https://docs.example.test/api.json', m))
  for (const bad of ['http://docs.example.test/api.json', 'https://other.example.test/api.json', 'https://user:pass@docs.example.test/', 'https://docs.example.test/x?apiKey=1', 'https://docs.example.test/x?token=1', 'https://docs.example.test/x?cmdr=Someone']) {
    assert.throws(() => tool.assertApprovedUrl(bad, m), bad)
  }
})

test('refresh requests are unauthenticated GETs that never follow redirects off the allowlist', async () => {
  const m = { approvedHosts: ['docs.example.test'] }
  const seen = []
  const fetchImpl = async (url, init) => {
    seen.push({ url, init })
    if (url.endsWith('/moved')) return { status: 302, headers: new Map([['location', 'https://evil.example.test/x']]) }
    return { status: 200, headers: new Map([['content-type', 'application/json']]), body: [Buffer.from('{"openapi":"3.1.0","paths":{}}')] }
  }
  const ok = await tool.get('https://docs.example.test/api.json', m, fetchImpl)
  assert.equal(ok.status, 200)
  assert.equal(seen[0].init.method, 'GET')
  const headers = Object.keys(seen[0].init.headers).map(h => h.toLowerCase())
  assert.ok(!headers.includes('authorization') && !headers.includes('cookie'))
  await assert.rejects(() => tool.get('https://docs.example.test/moved', m, fetchImpl), /host not approved/)
})

test('machine-readable documents are validated', () => {
  assert.equal(tool.validate('openapi', Buffer.from('{"swagger":"2.0","paths":{}}')), null)
  assert.match(tool.validate('openapi', Buffer.from('{"title":"x"}')), /structural check failed/)
  assert.equal(tool.validate('json-schema', Buffer.from('{"$schema":"http://json-schema.org/draft-04/schema#","type":"object"}')), null)
  assert.match(tool.validate('json', Buffer.from('<html>')), /invalid JSON/)
  assert.equal(tool.validate('text', Buffer.from('anything')), null)
})

test('the change report never claims to have replaced pinned documents', () => {
  const report = tool.renderReport({ run: 't', results: [{ id: 'x', outcome: 'changed', changes: ['changed'] }, { id: 'y', outcome: 'unreachable', note: 'HTTP 403 (the site refuses automated requests; retrieve manually in a browser)' }] }, { sources: [{ id: 'x', provider: 'p' }, { id: 'y', provider: 'q' }] })
  assert.match(report, /Nothing pinned was changed/)
  assert.match(report, /## changed \(1\)/)
  assert.match(report, /## unreachable \(1\)/)
})

test('the library is excluded from the compiled binary and the shipped packages', () => {
  // Go can embed only files inside each package directory; no embed pattern may name the docs.
  const embeds = []
  const walk = dir => {
    for (const e of fs.readdirSync(dir, { withFileTypes: true })) {
      const p = path.join(dir, e.name)
      if (e.isDirectory()) { if (!['node_modules', 'dist', 'testdata'].includes(e.name)) walk(p) } else if (e.name.endsWith('.go')) {
        for (const m of fs.readFileSync(p, 'utf8').matchAll(/\/\/go:embed (.+)/g)) embeds.push(path.relative(root, p) + ': ' + m[1])
      }
    }
  }
  walk(path.join(root, 'go'))
  assert.ok(embeds.length > 0)
  for (const e of embeds) assert.doesNotMatch(e, /api-reference|\.\.\//, e)
  // Preview and release packaging copy only named documents.
  for (const file of ['.github/workflows/go-desktop.yml', '.github/workflows/release-candidate.yml', '.github/workflows/release-build.yml', 'scripts/build/package-go-preview.cjs', 'scripts/release/assemble.cjs']) {
    const text = fs.readFileSync(path.join(root, file), 'utf8')
    assert.doesNotMatch(text, /docs\/api-reference\/|cp -r docs|docs\/\*\*/, file)
  }
  const pkg = JSON.parse(fs.readFileSync(path.join(root, 'package.json'), 'utf8'))
  assert.doesNotMatch(JSON.stringify(pkg.build || {}), /docs/)
  // The download cache is never committed.
  assert.match(fs.readFileSync(path.join(root, '.gitignore'), 'utf8'), /^docs\/api-reference\/\.cache\/$/m)
})
