'use strict'
// Offline regression tests for the API reference refresh workflow: failed
// collection downloads, tampered staged files, rejected acceptance, rollback,
// explicit IDs, malformed documents and manual imports. Everything runs in a
// temporary library with mocked transports and Git listings.
const test = require('node:test')
const assert = require('node:assert/strict')
const fs = require('node:fs')
const os = require('node:os')
const path = require('node:path')
const tool = require('../../scripts/docs/api-reference.cjs')

const OLD = 'a'.repeat(40)
const NEW = 'b'.repeat(40)

function tempLibrary () {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'eridion-apiref-'))
  const lib = tool.library(root)
  const vendor = path.join(lib.dir, 'p/vendor/coll')
  fs.mkdirSync(vendor, { recursive: true })
  const pinned = { LICENSE: 'Licence text\n', 'a.json': '{"type":"object"}', 'b.md': '# B\n' }
  for (const [name, text] of Object.entries(pinned)) fs.writeFileSync(path.join(vendor, name), text)
  const docText = '{"openapi":"3.1.0","paths":{}}'
  const manifest = {
    schema: 'eridion-api-reference/1',
    approvedHosts: ['raw.githubusercontent.com', 'docs.example.test'],
    providers: [{ id: 'p', name: 'Provider', directory: 'p', integrations: [{ code: 'x', use: 'y' }], coverage: { documentation: [], missing: [], questions: [] } }],
    sources: [
      {
        id: 'coll',
        provider: 'p',
        title: 'Collection',
        classification: 'official',
        canonicalUrl: 'https://github.com/o/r/tree/' + OLD,
        version: 'git:o/r@' + OLD,
        license: 'MIT',
        licenseFile: 'docs/api-reference/p/vendor/coll/LICENSE',
        redistribution: 'committed',
        localPath: 'docs/api-reference/p/vendor/coll',
        format: 'json-schema',
        retrieved: '2026-01-01',
        limitations: '',
        git: { repo: 'o/r', ref: 'main', commit: OLD, include: ['.*'] },
        files: Object.entries(pinned).map(([p, text]) => ({ path: p, sha256: tool.sha256(Buffer.from(text)), bytes: Buffer.byteLength(text) }))
      },
      {
        id: 'doc',
        provider: 'p',
        title: 'Document',
        classification: 'official',
        url: 'https://docs.example.test/api.json',
        canonicalUrl: 'https://docs.example.test/api.json',
        cacheName: 'api.json',
        version: '1',
        license: 'none',
        redistribution: 'cache-only',
        format: 'openapi',
        retrieved: '2026-01-01',
        limitations: '',
        sha256: tool.sha256(Buffer.from(docText)),
        bytes: docText.length
      },
      { id: 'manual-doc', provider: 'p', title: 'Blocked page', classification: 'official', canonicalUrl: 'https://blocked.example.test/docs', version: 'unknown', license: 'none', redistribution: 'unavailable', refresh: false, retrieved: '2026-01-01', limitations: '' }
    ]
  }
  fs.writeFileSync(lib.manifest, JSON.stringify(manifest, null, 2) + '\n')
  fs.writeFileSync(path.join(lib.dir, 'README.md'), '<!-- BEGIN GENERATED: coverage -->\n<!-- END GENERATED: coverage -->\n<!-- BEGIN GENERATED: sources -->\n<!-- END GENERATED: sources -->\n')
  fs.writeFileSync(path.join(lib.dir, 'p/README.md'), '<!-- BEGIN GENERATED: documents -->\n<!-- END GENERATED: documents -->\n')
  tool.applyBlocks(manifest, true, lib)
  return { root, lib, manifest }
}

// Upstream as the mocked transport serves it: path -> body, or an Error.
function transport (files) {
  return async url => {
    const name = decodeURIComponent(new URL(url).pathname.split('/').slice(4).join('/'))
    const body = url.startsWith('https://docs.example.test/') ? files['@doc'] : files[name]
    if (body instanceof Error) throw body
    if (body === undefined) return { status: 404, headers: new Map(), body: [] }
    return { status: 200, headers: new Map(), body: [Buffer.from(body)] }
  }
}
const listing = names => () => ({ head: NEW, files: names })

function snapshot (lib) {
  const out = {}
  const walk = dir => {
    for (const e of fs.readdirSync(dir, { withFileTypes: true })) {
      const p = path.join(dir, e.name)
      if (e.isDirectory()) { if (e.name !== '.cache') walk(p) } else out[path.relative(lib.dir, p)] = fs.readFileSync(p, 'utf8')
    }
  }
  walk(lib.dir)
  return out
}

test('a failed download makes a collection incomplete, never removed, and it cannot be accepted', async () => {
  const { lib, manifest } = tempLibrary()
  const before = snapshot(lib)
  const upstream = { LICENSE: 'Licence text\n', 'a.json': '{"type":"object","title":"new"}', 'b.md': new Error('ECONNRESET') }
  const { report } = await tool.fetchSources(manifest, ['coll'], { fetchImpl: transport(upstream), list: listing(['LICENSE', 'a.json', 'b.md']), lib })
  const r = report.results[0]
  assert.equal(r.outcome, 'incomplete')
  assert.deepEqual(r.failed.map(f => f.split(':')[0]), ['b.md'])
  assert.ok(!r.changes.some(c => c.startsWith('removed')), 'a failed download is not a removal: ' + r.changes)
  assert.throws(() => tool.accept(tool.readManifest(lib), ['coll'], { lib }), /cannot be accepted/)
  assert.deepEqual(snapshot(lib), before, 'pinned files and manifest unchanged')
})

test('a file absent from a successful listing is a genuine removal and can be accepted', async () => {
  const { lib, manifest } = tempLibrary()
  const upstream = { LICENSE: 'Licence text\n', 'a.json': '{"type":"object"}' }
  const { report } = await tool.fetchSources(manifest, ['coll'], { fetchImpl: transport(upstream), list: listing(['LICENSE', 'a.json']), lib })
  assert.equal(report.results[0].outcome, 'changed')
  assert.ok(report.results[0].changes.includes('removed b.md'))
  tool.accept(tool.readManifest(lib), ['coll'], { lib })
  assert.ok(!fs.existsSync(path.join(lib.dir, 'p/vendor/coll/b.md')))
  const after = tool.readManifest(lib).sources.find(s => s.id === 'coll')
  assert.equal(after.git.commit, NEW)
  assert.deepEqual(after.files.map(f => f.path), ['LICENSE', 'a.json'])
})

test('a tampered staged file is refused and nothing changes', async () => {
  const { lib, manifest } = tempLibrary()
  const before = snapshot(lib)
  const upstream = { LICENSE: 'Licence text\n', 'a.json': '{"type":"object","title":"new"}', 'b.md': '# B\n' }
  const { runDir } = await tool.fetchSources(manifest, ['coll'], { fetchImpl: transport(upstream), list: listing(['LICENSE', 'a.json', 'b.md']), lib })
  fs.writeFileSync(path.join(runDir, 'coll', 'a.json'), '{"type":"object","title":"tampered"}')
  assert.throws(() => tool.accept(tool.readManifest(lib), ['coll'], { lib }), /SHA-256/)
  assert.deepEqual(snapshot(lib), before)
})

test('one rejected source blocks the whole acceptance, including valid sources', async () => {
  const { lib, manifest } = tempLibrary()
  const before = snapshot(lib)
  const upstream = { '@doc': '{"openapi":"3.1.0","paths":{"/x":{}}}', LICENSE: 'Licence text\n', 'a.json': '{"type":"object","title":"new"}', 'b.md': '# B\n' }
  const list = listing(['LICENSE', 'a.json', 'b.md'])
  const { runDir } = await tool.fetchSources(manifest, ['doc', 'coll'], { fetchImpl: transport(upstream), list, lib })
  fs.truncateSync(path.join(runDir, 'coll', 'b.md'), 1)
  assert.throws(() => tool.accept(tool.readManifest(lib), ['doc', 'coll'], { lib }), /nothing was accepted[\s\S]*bytes/)
  assert.deepEqual(snapshot(lib), before)
  assert.ok(!fs.existsSync(path.join(lib.cache, 'pinned', 'doc', 'api.json')), 'the valid source was not written either')
})

test('a failure while writing rolls every change back', async () => {
  const { lib, manifest } = tempLibrary()
  const before = snapshot(lib)
  const upstream = { LICENSE: 'Licence text v2\n', 'a.json': '{"type":"object","title":"new"}', 'b.md': '# B v2\n' }
  await tool.fetchSources(manifest, ['coll'], { fetchImpl: transport(upstream), list: listing(['LICENSE', 'a.json', 'b.md']), lib })
  let writes = 0
  assert.throws(() => tool.accept(tool.readManifest(lib), ['coll'], { lib, afterWrite: () => { if (++writes === 2) throw new Error('disk full') } }), /rolled back/)
  assert.deepEqual(snapshot(lib), before)
})

test('acceptance needs explicit reviewed source IDs; there is no shortcut', async () => {
  const { lib, manifest } = tempLibrary()
  await tool.fetchSources(manifest, ['doc'], { fetchImpl: transport({ '@doc': '{"openapi":"3.1.0","paths":{}}' }), lib })
  assert.throws(() => tool.accept(manifest, [], { lib }), /reviewed source IDs/)
  assert.throws(() => tool.accept(manifest, ['all-fetched'], { lib }), /not in the manifest/)
  const source = fs.readFileSync(path.join(__dirname, '../../scripts/docs/api-reference.cjs'), 'utf8')
  assert.doesNotMatch(source, /all-fetched/)
})

test('malformed machine-readable documents, including null, are reported without crashing', async () => {
  for (const [format, text] of [['openapi', 'null'], ['openapi', '[]'], ['openapi', '"x"'], ['json-schema', 'null'], ['json-schema', '42'], ['json-schema', '{}'], ['openapi', '{"openapi":"3.1.0","paths":[]}']]) {
    const problem = tool.validate(format, Buffer.from(text))
    assert.match(problem, /structural check failed/, `${format} ${text}`)
  }
  const { lib, manifest } = tempLibrary()
  const { report } = await tool.fetchSources(manifest, ['doc'], { fetchImpl: transport({ '@doc': 'null' }), lib })
  assert.equal(report.results[0].outcome, 'invalid')
  assert.throws(() => tool.accept(tool.readManifest(lib), ['doc'], { lib }), /cannot be accepted/)
})

test('a manually saved document is recorded with checksum, capture date and provenance, and stays ignored', () => {
  const { lib, manifest } = tempLibrary()
  const saved = path.join(lib.root, 'saved page.html')
  fs.writeFileSync(saved, '<html>docs</html>')
  assert.throws(() => tool.importManual(manifest, 'manual-doc', saved, { captured: 'yesterday', provenance: 'Saved from a browser while signed out', lib }), /YYYY-MM-DD/)
  assert.throws(() => tool.importManual(manifest, 'manual-doc', saved, { captured: '2026-12-05', provenance: 'x', lib }), /provenance/)
  assert.throws(() => tool.importManual(manifest, 'coll', saved, { captured: '2026-12-05', provenance: 'Saved from a browser while signed out', lib }), /committed sources/)
  const record = tool.importManual(manifest, 'manual-doc', saved, { captured: '2026-12-05', provenance: 'Saved from a browser while signed out (File > Save Page As, HTML only)', lib })
  assert.equal(record.sha256, tool.sha256(Buffer.from('<html>docs</html>')))
  assert.equal(record.capturedAt, '2026-12-05')
  assert.equal(record.canonicalUrl, 'https://blocked.example.test/docs')
  const copy = path.join(lib.cache, 'manual', 'manual-doc', 'saved_page.html')
  assert.ok(fs.existsSync(copy), 'the copy lives in the ignored cache')
  const after = tool.readManifest(lib)
  assert.equal(after.sources.find(s => s.id === 'manual-doc').redistribution, 'unavailable', 'a manual import never changes the copy status')
  tool.applyBlocks(after, true, lib)
  assert.deepEqual(tool.check(after, lib).errors, [])
  fs.writeFileSync(copy, '<html>edited</html>')
  assert.match(tool.check(after, lib).errors.join('\n'), /manual copy differs/)
})

test('generated tables stay current when a checkout converts README line endings to CRLF', () => {
  const { lib, manifest } = tempLibrary()
  for (const file of ['README.md', 'p/README.md']) {
    const p = path.join(lib.dir, file)
    fs.writeFileSync(p, fs.readFileSync(p, 'utf8').replace(/\n/g, '\r\n'))
  }
  assert.deepEqual(tool.check(manifest, lib).errors, [])
})

test('a licence file scheduled for removal does not satisfy the licence requirement of any source', async () => {
  const { lib, manifest } = tempLibrary()
  // A committed single document whose licence lives inside the collection,
  // as the EliteBGS Swagger document relies on the EliteBGS source licence.
  const single = '{"openapi":"3.1.0","paths":{}}'
  fs.writeFileSync(path.join(lib.dir, 'p/vendor/api.json'), single)
  manifest.sources.push({ id: 'single', provider: 'p', title: 'Single', classification: 'official', url: 'https://docs.example.test/single.json', canonicalUrl: 'https://docs.example.test/single.json', version: '1', license: 'MIT', licenseFile: 'docs/api-reference/p/vendor/coll/LICENSE', redistribution: 'committed', localPath: 'docs/api-reference/p/vendor/api.json', format: 'openapi', retrieved: '2026-01-01', limitations: '', sha256: tool.sha256(Buffer.from(single)), bytes: single.length })
  fs.writeFileSync(lib.manifest, JSON.stringify(manifest, null, 2) + '\n')
  tool.applyBlocks(manifest, true, lib)
  const before = snapshot(lib)
  // Upstream drops LICENSE from a successful listing: a genuine removal.
  const { report } = await tool.fetchSources(tool.readManifest(lib), ['coll'], { fetchImpl: transport({ 'a.json': '{"type":"object"}', 'b.md': '# B\n' }), list: listing(['a.json', 'b.md']), lib })
  assert.ok(report.results[0].changes.includes('removed LICENSE'))
  const plan = tool.preflight(tool.readManifest(lib), ['coll'], lib)
  assert.ok(plan.problems.some(p => p.startsWith('coll:') && p.includes('licence')), plan.problems.join('; '))
  assert.ok(plan.problems.some(p => p.startsWith('single:') && p.includes('licence')), 'the unselected source relying on that licence is protected: ' + plan.problems.join('; '))
  assert.throws(() => tool.accept(tool.readManifest(lib), ['coll'], { lib }), /licence/)
  assert.deepEqual(snapshot(lib), before, 'nothing changed')
})
