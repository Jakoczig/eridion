#!/usr/bin/env node
'use strict'
// ERIDION API reference library: check, refresh and accept.
//
//   node scripts/docs/api-reference.cjs check            offline: manifest, checksums, schemas
//   node scripts/docs/api-reference.cjs fetch [ids...]   download approved sources into the
//                                                        ignored cache and write a change report
//   node scripts/docs/api-reference.cjs accept <ids...>  pin what the last fetch retrieved
//   node scripts/docs/api-reference.cjs render           regenerate the README tables from the manifest
//   node scripts/docs/api-reference.cjs restore [ids...] fill the offline cache at the pinned versions
//
// Safety rules (see docs/api-reference/README.md, "Refresh workflow"):
// - GET requests only, HTTPS only, hosts on the manifest allowlist only;
// - never sends credentials, cookies or authorization headers, and refuses
//   URLs carrying credential-like query parameters;
// - writes only inside docs/api-reference/ (the manifest, committed vendor
//   files on accept, and the Git-ignored cache);
// - never replaces a pinned document unless `accept` names it explicitly.
const fs = require('node:fs')
const path = require('node:path')
const crypto = require('node:crypto')
const { execFileSync } = require('node:child_process')

const ROOT = path.resolve(__dirname, '../..')
const LIBRARY = path.join(ROOT, 'docs/api-reference')
const MANIFEST = path.join(LIBRARY, 'manifest.json')
const CACHE = path.join(LIBRARY, '.cache')
const MAX_BYTES = 25 << 20
const MAX_COLLECTION_FILES = 400
const TIMEOUT_MS = 30000
const USER_AGENT = 'ERIDION-api-reference/1 (documentation refresh; read-only)'
const SECRET_QUERY = /^(api[-_]?key|apikey|key|token|access[-_]?token|refresh[-_]?token|password|secret|code|client[-_]?secret|cmdr|commander(name)?)$/i
const CLASSIFICATIONS = ['official', 'community', 'observed', 'eridion']
const REDISTRIBUTION = ['committed', 'cache-only', 'link-only', 'unavailable']

function sha256 (buffer) { return crypto.createHash('sha256').update(buffer).digest('hex') }
function readManifest (file = MANIFEST) { return JSON.parse(fs.readFileSync(file, 'utf8')) }
function writeManifest (manifest, file = MANIFEST) { fs.writeFileSync(file, JSON.stringify(manifest, null, 2) + '\n') }
function today () { return new Date().toISOString().slice(0, 10) }

// Every write must stay inside the library.
function libraryPath (relative) {
  const resolved = path.resolve(ROOT, relative)
  if (!resolved.startsWith(LIBRARY + path.sep)) throw new Error('path outside docs/api-reference: ' + relative)
  return resolved
}

// The request gate: approved host, HTTPS, no userinfo, no credential-like query.
function assertApprovedUrl (raw, manifest) {
  const u = new URL(raw)
  if (u.protocol !== 'https:') throw new Error('refused (not HTTPS): ' + raw)
  if (u.username || u.password) throw new Error('refused (credentials in URL): ' + raw)
  if (!manifest.approvedHosts.includes(u.host)) throw new Error('refused (host not approved): ' + u.host)
  for (const key of u.searchParams.keys()) {
    if (SECRET_QUERY.test(key)) throw new Error('refused (credential-like query parameter "' + key + '"): ' + raw)
  }
  return u
}

// One bounded, unauthenticated GET. Redirects are followed manually, at most
// three, and only to approved hosts.
async function get (raw, manifest, fetchImpl = globalThis.fetch) {
  let url = assertApprovedUrl(raw, manifest).toString()
  for (let hop = 0; hop < 4; hop++) {
    const controller = new AbortController()
    const timer = setTimeout(() => controller.abort(), TIMEOUT_MS)
    let res
    try {
      res = await fetchImpl(url, { method: 'GET', redirect: 'manual', signal: controller.signal, headers: { 'User-Agent': USER_AGENT, Accept: '*/*' } })
    } catch (e) {
      clearTimeout(timer)
      return { status: 0, error: e.name === 'AbortError' ? 'timed out after ' + TIMEOUT_MS / 1000 + ' s' : (e.cause?.code || e.message) }
    }
    if ([301, 302, 303, 307, 308].includes(res.status)) {
      clearTimeout(timer)
      const next = new URL(res.headers.get('location'), url).toString()
      assertApprovedUrl(next, manifest)
      url = next
      continue
    }
    try {
      const chunks = []
      let size = 0
      for await (const chunk of res.body || []) {
        size += chunk.length
        if (size > MAX_BYTES) return { status: res.status, error: 'larger than ' + (MAX_BYTES >> 20) + ' MiB' }
        chunks.push(Buffer.from(chunk))
      }
      return { status: res.status, body: Buffer.concat(chunks), type: res.headers.get('content-type') || '', url }
    } catch (e) {
      return { status: res.status, error: e.name === 'AbortError' ? 'timed out after ' + TIMEOUT_MS / 1000 + ' s' : e.message }
    } finally {
      clearTimeout(timer)
    }
  }
  return { status: 0, error: 'too many redirects' }
}

// Machine-readable validation: JSON parses; OpenAPI/Swagger has a version and
// paths; JSON Schema is an object with a schema keyword.
function validate (format, buffer) {
  if (!['json', 'openapi', 'json-schema'].includes(format)) return null
  let doc
  try { doc = JSON.parse(buffer.toString('utf8')) } catch (e) { return 'invalid JSON: ' + e.message }
  if (format === 'openapi' && !((doc.openapi || doc.swagger) && doc.paths && typeof doc.paths === 'object')) return 'not an OpenAPI/Swagger document (missing openapi/swagger or paths)'
  if (format === 'json-schema' && (typeof doc !== 'object' || Array.isArray(doc) || !(doc.$schema || doc.type || doc.properties || doc.$ref || doc.allOf || doc.anyOf || doc.oneOf || doc.definitions || doc.$defs))) return 'not a JSON Schema document'
  return null
}

function formatFor (file, fallback) {
  if (/\.schema\.json$|schemas\/.*\.json$/.test(file) && fallback === 'json-schema') return 'json-schema'
  if (/\.json$/.test(file)) return fallback === 'openapi' ? 'openapi' : (fallback === 'json-schema' ? 'json-schema' : 'json')
  return 'text'
}

// ---------------------------------------------------------------- check
function checkManifestShape (manifest) {
  const errors = []
  const ids = new Set()
  if (manifest.schema !== 'eridion-api-reference/1') errors.push('manifest schema must be eridion-api-reference/1')
  if (!Array.isArray(manifest.approvedHosts) || manifest.approvedHosts.length === 0) errors.push('approvedHosts missing')
  const providers = new Set((manifest.providers || []).map(p => p.id))
  for (const p of manifest.providers || []) {
    for (const k of ['id', 'name', 'directory', 'integrations', 'coverage']) if (p[k] === undefined) errors.push(`provider ${p.id}: ${k} missing`)
    if (p.directory && !fs.existsSync(path.join(LIBRARY, p.directory, 'README.md'))) errors.push(`provider ${p.id}: ${p.directory}/README.md missing`)
  }
  for (const s of manifest.sources || []) {
    if (ids.has(s.id)) errors.push('duplicate source id ' + s.id)
    ids.add(s.id)
    for (const k of ['id', 'provider', 'title', 'canonicalUrl', 'classification', 'redistribution', 'license', 'retrieved', 'version', 'limitations']) {
      if (s[k] === undefined) errors.push(`source ${s.id}: ${k} missing`)
    }
    if (!providers.has(s.provider)) errors.push(`source ${s.id}: unknown provider ${s.provider}`)
    if (!CLASSIFICATIONS.includes(s.classification)) errors.push(`source ${s.id}: classification must be one of ${CLASSIFICATIONS.join(', ')}`)
    if (!REDISTRIBUTION.includes(s.redistribution)) errors.push(`source ${s.id}: redistribution must be one of ${REDISTRIBUTION.join(', ')}`)
    if (s.redistribution === 'committed' && !(s.licenseFile && fs.existsSync(path.join(ROOT, s.licenseFile)))) errors.push(`source ${s.id}: committed sources need a committed licenseFile`)
    if (s.redistribution !== 'unavailable' && s.redistribution !== 'link-only' && !s.files && !s.sha256) errors.push(`source ${s.id}: sha256 missing`)
    for (const u of [s.url, s.trackUrl].filter(Boolean)) {
      try { assertApprovedUrl(u, manifest) } catch (e) { errors.push(`source ${s.id}: ${e.message}`) }
    }
  }
  return errors
}

function sourceFiles (s) {
  if (s.files) return s.files.map(f => ({ ...f, collection: true, localPath: s.localPath ? path.posix.join(s.localPath, f.path) : null, format: formatFor(f.path, s.format) }))
  return [{ path: s.localPath, sha256: s.sha256, bytes: s.bytes, localPath: s.localPath, format: s.format }]
}

function check (manifest = readManifest()) {
  const errors = checkManifestShape(manifest)
  let committed = 0
  let cached = 0
  for (const s of manifest.sources) {
    if (s.redistribution === 'committed') {
      for (const f of sourceFiles(s)) {
        const file = path.join(ROOT, f.localPath)
        if (!fs.existsSync(file)) { errors.push(`${s.id}: committed file missing ${f.localPath}`); continue }
        const buffer = fs.readFileSync(file)
        if (sha256(buffer) !== f.sha256) errors.push(`${s.id}: checksum mismatch for ${f.localPath}`)
        const invalid = validate(f.format, buffer)
        if (invalid) errors.push(`${s.id}: ${f.localPath}: ${invalid}`)
        committed++
      }
    } else if (s.redistribution === 'cache-only') {
      // Cached copies are optional (offline use); when present they must match.
      for (const f of sourceFiles(s)) {
        const file = path.join(CACHE, 'pinned', s.id, f.collection ? f.path : cacheName(s))
        if (fs.existsSync(file)) {
          cached++
          if (sha256(fs.readFileSync(file)) !== f.sha256) errors.push(`${s.id}: cached copy differs from the pinned checksum (${path.relative(ROOT, file)})`)
        }
      }
    }
  }
  errors.push(...applyBlocks(manifest, false))
  return { errors, committed, cached, sources: manifest.sources.length }
}

// ---------------------------------------------------------------- fetch
function cacheName (s) { return s.cacheName || (s.url ? path.basename(new URL(s.url).pathname) : '') || 'document' }

// Lists a pinned Git collection at the tracked ref without downloading blobs.
function gitListing (git, ref) {
  const dir = path.join(CACHE, 'repos', git.repo.replace('/', '_') + '@' + ref.replace(/[^A-Za-z0-9._-]/g, '_'))
  if (!/^[A-Za-z0-9_.-]+\/[A-Za-z0-9_.-]+$/.test(git.repo)) throw new Error('invalid repository ' + git.repo)
  const remote = 'https://github.com/' + git.repo
  assertApprovedUrl(remote, { approvedHosts: ['github.com'] })
  const env = { ...process.env, GIT_TERMINAL_PROMPT: '0', GIT_ASKPASS: 'true' }
  const opts = { env, stdio: ['ignore', 'pipe', 'pipe'], timeout: 120000 }
  const head = execFileSync('git', ['-c', 'credential.helper=', 'ls-remote', remote, ref], opts).toString().trim().split(/\s+/)[0]
  if (!/^[0-9a-f]{40}$/.test(head || '')) throw new Error('could not resolve ' + git.repo + ' ' + ref)
  if (!fs.existsSync(dir)) execFileSync('git', ['-c', 'credential.helper=', 'clone', '-q', '--depth', '1', '--filter=blob:none', '--no-checkout', '--branch', ref, remote, dir], opts)
  else execFileSync('git', ['-c', 'credential.helper=', '-C', dir, 'fetch', '-q', '--depth', '1', '--filter=blob:none', 'origin', ref], opts)
  const names = execFileSync('git', ['-C', dir, 'ls-tree', '-r', '--name-only', head], opts).toString().split('\n').filter(Boolean)
  const include = git.include.map(p => new RegExp(p))
  return { head, files: names.filter(n => include.some(r => r.test(n))).slice(0, MAX_COLLECTION_FILES + 1) }
}

async function fetchSources (manifest, ids, fetchImpl) {
  const stamp = new Date().toISOString().replace(/[:.]/g, '-')
  const runDir = path.join(CACHE, 'runs', stamp)
  fs.mkdirSync(runDir, { recursive: true })
  const results = []
  for (const s of manifest.sources) {
    if (ids.length && !ids.includes(s.id)) continue
    if (s.refresh === false || s.redistribution === 'link-only' || s.redistribution === 'unavailable' || !(s.url || s.git)) {
      results.push({ id: s.id, outcome: 'skipped', note: s.refreshNote || 'not refreshable automatically' })
      continue
    }
    const entry = { id: s.id, outcome: 'unchanged', changes: [], invalid: [] }
    try {
      if (s.git) {
        const listing = gitListing(s.git, s.git.ref)
        if (listing.files.length > MAX_COLLECTION_FILES) throw new Error('collection exceeds ' + MAX_COLLECTION_FILES + ' files')
        entry.head = listing.head
        entry.pinnedCommit = s.git.commit
        entry.files = []
        const pinned = new Map((s.files || []).map(f => [f.path, f]))
        for (const name of listing.files) {
          const r = await get(`https://raw.githubusercontent.com/${s.git.repo}/${listing.head}/${name}`, manifest, fetchImpl)
          if (r.error || r.status !== 200) { entry.changes.push(`unreadable ${name}: ${r.error || 'HTTP ' + r.status}`); continue }
          const rel = s.git.root ? path.posix.relative(s.git.root, name) : name
          const out = path.join(runDir, s.id, rel)
          fs.mkdirSync(path.dirname(out), { recursive: true })
          fs.writeFileSync(out, r.body)
          const digest = sha256(r.body)
          const invalid = validate(formatFor(rel, s.format), r.body)
          if (invalid) entry.invalid.push(rel + ': ' + invalid)
          entry.files.push({ path: rel, sha256: digest, bytes: r.body.length })
          const old = pinned.get(rel)
          if (!old) entry.changes.push('new ' + rel)
          else if (old.sha256 !== digest) entry.changes.push('changed ' + rel)
          pinned.delete(rel)
        }
        for (const rel of pinned.keys()) entry.changes.push('removed ' + rel)
        if (listing.head !== s.git.commit) entry.changes.unshift(`upstream ${s.git.ref} moved ${s.git.commit.slice(0, 12)} -> ${listing.head.slice(0, 12)}`)
      } else {
        const r = await get(s.trackUrl || s.url, manifest, fetchImpl)
        entry.status = r.status
        if (r.error) { entry.outcome = 'unreachable'; entry.note = r.error } else if (r.status === 404 || r.status === 410) { entry.outcome = 'removed'; entry.note = 'HTTP ' + r.status } else if (r.status !== 200) { entry.outcome = 'unreachable'; entry.note = 'HTTP ' + r.status + (r.status === 403 || r.status === 503 ? ' (the site refuses automated requests; retrieve manually in a browser)' : '') } else {
          const out = path.join(runDir, s.id, cacheName(s))
          fs.mkdirSync(path.dirname(out), { recursive: true })
          fs.writeFileSync(out, r.body)
          entry.sha256 = sha256(r.body)
          entry.bytes = r.body.length
          const invalid = validate(s.format, r.body)
          if (invalid) entry.invalid.push(invalid)
          if (!s.sha256) entry.changes.push('newly available')
          else if (s.sha256 !== entry.sha256) entry.changes.push('changed')
        }
      }
      if (entry.outcome === 'unchanged' && entry.changes.length) entry.outcome = s.sha256 || s.files ? 'changed' : 'new'
      if (entry.invalid.length) entry.outcome = 'invalid'
    } catch (e) {
      entry.outcome = 'error'
      entry.note = e.message
    }
    results.push(entry)
  }
  const report = { schema: 'eridion-api-reference-run/1', run: stamp, date: today(), results }
  fs.writeFileSync(path.join(runDir, 'run.json'), JSON.stringify(report, null, 2))
  fs.writeFileSync(path.join(CACHE, 'last-run.json'), JSON.stringify({ run: stamp }, null, 2))
  const markdown = renderReport(report, manifest)
  fs.writeFileSync(path.join(runDir, 'report.md'), markdown)
  return { report, markdown, runDir }
}

function renderReport (report, manifest) {
  const lines = [`# API reference refresh report ${report.run}`, '', 'Nothing pinned was changed. Review each change, then run `accept` for the sources to pin.', '']
  const groups = ['invalid', 'changed', 'new', 'removed', 'unreachable', 'error', 'unchanged', 'skipped']
  for (const g of groups) {
    const rows = report.results.filter(r => r.outcome === g)
    if (!rows.length) continue
    lines.push(`## ${g} (${rows.length})`, '')
    for (const r of rows) {
      const s = manifest.sources.find(x => x.id === r.id)
      lines.push(`- **${r.id}** (${s?.provider}): ${[r.note, ...(r.changes || []).slice(0, 30), ...(r.invalid || [])].filter(Boolean).join('; ') || 'no change'}`)
      if ((r.changes || []).length > 30) lines.push(`  - … ${r.changes.length - 30} more changes in run.json`)
    }
    lines.push('')
  }
  return lines.join('\n')
}

// ---------------------------------------------------------------- restore
// Fills the offline cache for cache-only sources at their pinned versions.
// A download is kept only when it matches the pinned checksum; nothing in the
// manifest changes.
async function restore (manifest, ids, fetchImpl) {
  const out = []
  for (const s of manifest.sources) {
    if (s.redistribution !== 'cache-only' || (ids.length && !ids.includes(s.id))) continue
    const files = s.git ? s.files.map(f => ({ ...f, url: `https://raw.githubusercontent.com/${s.git.repo}/${s.git.commit}/${f.path}`, dest: path.join(CACHE, 'pinned', s.id, f.path) })) : [{ sha256: s.sha256, url: s.url, dest: path.join(CACHE, 'pinned', s.id, cacheName(s)) }]
    let kept = 0
    const problems = []
    for (const f of files) {
      if (fs.existsSync(f.dest) && sha256(fs.readFileSync(f.dest)) === f.sha256) { kept++; continue }
      const r = await get(f.url, manifest, fetchImpl)
      if (r.error || r.status !== 200) { problems.push(`${path.basename(f.dest)}: ${r.error || 'HTTP ' + r.status}`); continue }
      if (sha256(r.body) !== f.sha256) { problems.push(`${path.basename(f.dest)}: upstream no longer matches the pinned checksum (run fetch to review)`); continue }
      fs.mkdirSync(path.dirname(f.dest), { recursive: true })
      fs.writeFileSync(f.dest, r.body)
      kept++
    }
    out.push({ id: s.id, kept, total: files.length, problems })
  }
  return out
}

// ---------------------------------------------------------------- accept
function accept (manifest, ids) {
  const last = JSON.parse(fs.readFileSync(path.join(CACHE, 'last-run.json'), 'utf8')).run
  const runDir = path.join(CACHE, 'runs', last)
  const report = JSON.parse(fs.readFileSync(path.join(runDir, 'run.json'), 'utf8'))
  const accepted = []
  for (const id of ids) {
    const s = manifest.sources.find(x => x.id === id)
    const r = report.results.find(x => x.id === id)
    if (!s || !r) throw new Error(id + ': not in the last fetch')
    if (!['changed', 'new', 'unchanged'].includes(r.outcome)) throw new Error(`${id}: last fetch outcome "${r.outcome}" cannot be accepted`)
    if (s.git) {
      s.git.commit = r.head
      s.version = `git:${s.git.repo}@${r.head}`
      s.canonicalUrl = s.canonicalUrl.replace(/[0-9a-f]{40}/, r.head)
      s.files = r.files
      for (const f of r.files) {
        const from = path.join(runDir, s.id, f.path)
        const dest = s.redistribution === 'committed' ? libraryPath(path.posix.join(s.localPath, f.path)) : path.join(CACHE, 'pinned', s.id, f.path)
        fs.mkdirSync(path.dirname(dest), { recursive: true })
        fs.copyFileSync(from, dest)
      }
      if (s.redistribution === 'committed') {
        const keep = new Set(r.files.map(f => path.join(ROOT, s.localPath, f.path)))
        for (const file of walk(libraryPath(s.localPath))) if (!keep.has(file)) fs.rmSync(file)
      }
    } else {
      const from = path.join(runDir, s.id, cacheName(s))
      s.sha256 = r.sha256
      s.bytes = r.bytes
      const dest = s.redistribution === 'committed' ? libraryPath(s.localPath) : path.join(CACHE, 'pinned', s.id, cacheName(s))
      fs.mkdirSync(path.dirname(dest), { recursive: true })
      fs.copyFileSync(from, dest)
    }
    s.retrieved = report.date
    accepted.push(id)
  }
  writeManifest(manifest)
  return accepted
}

// ---------------------------------------------------------------- render
// Tables generated from the manifest, between markers, so the README files
// cannot drift from it. `check` fails when a generated block is stale.
const md = v => String(v ?? '').replace(/\|/g, '\\|').replace(/\n/g, ' ')
function where (s) {
  if (s.redistribution === 'committed') return '`' + path.posix.relative('docs/api-reference', s.localPath) + '`'
  if (s.redistribution === 'cache-only') return 'cache: `.cache/pinned/' + s.id + '/`'
  return '—'
}
function digest (s) { return s.files ? s.files.length + ' files' : (s.sha256 ? '`' + s.sha256.slice(0, 12) + '`' : '—') }
function renderBlocks (manifest) {
  const blocks = {}
  const rows = ['| Service | ERIDION integration | Local documentation | Missing | Open questions |', '| --- | --- | --- | --- | --- |']
  for (const p of manifest.providers) {
    rows.push(`| [${md(p.name)}](${p.directory}/README.md) | ${p.integrations.map(i => '`' + md(i.code) + '`').join('<br>')} | ${md(p.coverage.documentation.join('; ')) || '—'} | ${md(p.coverage.missing.join('; ')) || '—'} | ${md(p.coverage.questions.join('; ')) || '—'} |`)
  }
  blocks['README.md:coverage'] = rows.join('\n')
  const index = ['| Source | Service | Class | Version | Retrieved | Licence | Copy | Location | SHA-256 |', '| --- | --- | --- | --- | --- | --- | --- | --- | --- |']
  for (const s of manifest.sources) {
    index.push(`| [${md(s.id)}](${s.canonicalUrl}) | ${md(s.provider)} | ${s.classification} | ${md(s.version)} | ${s.retrieved} | ${md(s.license)} | ${s.redistribution} | ${where(s)} | ${digest(s)} |`)
  }
  blocks['README.md:sources'] = index.join('\n')
  for (const p of manifest.providers) {
    const out = ['**ERIDION integration**', '']
    for (const i of p.integrations) out.push(`- \`${i.code}\`: ${i.use}`)
    out.push('', '**Reference documents** (from `manifest.json`)', '')
    const own = manifest.sources.filter(s => s.provider === p.id)
    if (!own.length) out.push('None beyond the repository documents listed above.')
    for (const s of own) {
      out.push(`- **${s.title}** (\`${s.id}\`, ${s.classification})`)
      out.push(`  - Source: <${s.canonicalUrl}>; version \`${s.version}\`; retrieved ${s.retrieved}`)
      out.push(`  - Licence: ${s.license}; copy: ${s.redistribution}${s.redistribution === 'committed' || s.redistribution === 'cache-only' ? ' (' + where(s).replace('cache: ', '') + ', ' + digest(s) + ')' : ''}`)
      if (s.limitations) out.push(`  - Limitations: ${s.limitations}`)
    }
    out.push('', '**Coverage**', '', '- Missing: ' + (p.coverage.missing.join('; ') || 'nothing known'), '- Open questions: ' + (p.coverage.questions.join('; ') || 'none recorded'))
    blocks[p.directory + '/README.md:documents'] = out.join('\n')
  }
  return blocks
}
function applyBlocks (manifest, write) {
  const stale = []
  for (const [key, body] of Object.entries(renderBlocks(manifest))) {
    const [rel, name] = key.split(':')
    const file = path.join(LIBRARY, rel)
    if (!fs.existsSync(file)) { stale.push(rel + ' missing'); continue }
    const text = fs.readFileSync(file, 'utf8')
    const begin = `<!-- BEGIN GENERATED: ${name} -->`
    const end = `<!-- END GENERATED: ${name} -->`
    const i = text.indexOf(begin)
    const j = text.indexOf(end)
    if (i < 0 || j < i) { stale.push(`${rel}: generated block "${name}" missing`); continue }
    const next = text.slice(0, i + begin.length) + '\n' + body + '\n' + text.slice(j)
    if (next !== text) {
      if (write) fs.writeFileSync(file, next)
      else stale.push(`${rel}: generated block "${name}" is stale; run render`)
    }
  }
  return stale
}

function walk (dir) {
  if (!fs.existsSync(dir)) return []
  return fs.readdirSync(dir, { withFileTypes: true }).flatMap(e => e.isDirectory() ? walk(path.join(dir, e.name)) : [path.join(dir, e.name)])
}

async function main (argv) {
  const [command = 'check', ...rest] = argv
  const manifest = readManifest()
  if (command === 'check') {
    const r = check(manifest)
    for (const e of r.errors) console.error('ERROR ' + e)
    console.log(`API reference check: ${r.sources} sources, ${r.committed} committed files verified, ${r.cached} cached copies verified, ${r.errors.length} problems.`)
    process.exitCode = r.errors.length ? 1 : 0
  } else if (command === 'render') {
    const stale = applyBlocks(manifest, true)
    for (const e of stale) console.error('ERROR ' + e)
    console.log('Generated tables updated from manifest.json.')
    process.exitCode = stale.length ? 1 : 0
  } else if (command === 'fetch') {
    const { markdown, runDir } = await fetchSources(manifest, rest)
    console.log(markdown)
    console.log('Report and downloads: ' + path.relative(ROOT, runDir))
  } else if (command === 'restore') {
    for (const r of await restore(manifest, rest)) console.log(`${r.id}: ${r.kept}/${r.total} pinned files cached${r.problems.length ? ' — ' + r.problems.join('; ') : ''}`)
  } else if (command === 'accept') {
    if (!rest.length) throw new Error('accept needs explicit source ids (or "all-fetched" for every source the last fetch retrieved)')
    const ids = rest[0] === 'all-fetched' ? JSON.parse(fs.readFileSync(path.join(CACHE, 'runs', JSON.parse(fs.readFileSync(path.join(CACHE, 'last-run.json'))).run, 'run.json'))).results.filter(r => ['changed', 'new', 'unchanged'].includes(r.outcome)).map(r => r.id) : rest
    console.log('Accepted: ' + accept(manifest, ids).join(', '))
    console.log('Review `git diff docs/api-reference`, run `check`, then commit.')
  } else {
    throw new Error('usage: api-reference.cjs check | render | restore [ids...] | fetch [ids...] | accept <ids...|all-fetched>')
  }
}

if (require.main === module) main(process.argv.slice(2)).catch(e => { console.error(e.message); process.exitCode = 1 })

module.exports = { assertApprovedUrl, get, validate, check, checkManifestShape, renderReport, renderBlocks, restore, sha256 }
