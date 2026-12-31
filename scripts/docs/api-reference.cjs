#!/usr/bin/env node
'use strict'
// ERIDION API reference library: check, restore, fetch, accept, import, render.
//
//   node scripts/docs/api-reference.cjs check             offline: manifest, checksums, structure
//   node scripts/docs/api-reference.cjs restore [ids...]  fill the offline cache at the pinned versions
//   node scripts/docs/api-reference.cjs fetch [ids...]    download approved sources into the ignored
//                                                         cache and write a change report
//   node scripts/docs/api-reference.cjs accept <ids...>   pin reviewed results of the last fetch
//   node scripts/docs/api-reference.cjs import <id> <file> --captured YYYY-MM-DD --provenance "..."
//                                                         record a manually saved copy (kept ignored)
//   node scripts/docs/api-reference.cjs render            regenerate the README tables from the manifest
//
// Safety rules (see docs/api-reference/README.md, "Refresh workflow"):
// - GET requests only, HTTPS only, hosts on the manifest allowlist only;
// - never sends credentials, cookies or authorization headers, and refuses
//   URLs carrying credential-like query parameters;
// - writes only inside docs/api-reference/ (the manifest, committed vendor
//   files on accept, and the Git-ignored cache);
// - never replaces a pinned document unless `accept` names it explicitly, and
//   `accept` verifies every selected download before it writes anything.
const fs = require('node:fs')
const path = require('node:path')
const crypto = require('node:crypto')
const { execFileSync } = require('node:child_process')

const MAX_BYTES = 25 << 20
const MAX_COLLECTION_FILES = 400
const TIMEOUT_MS = 30000
const USER_AGENT = 'ERIDION-api-reference/1 (documentation refresh; read-only)'
const SECRET_QUERY = /^(api[-_]?key|apikey|key|token|access[-_]?token|refresh[-_]?token|password|secret|code|client[-_]?secret|cmdr|commander(name)?)$/i
const CLASSIFICATIONS = ['official', 'community', 'observed', 'eridion']
const REDISTRIBUTION = ['committed', 'cache-only', 'link-only', 'unavailable']
// Only these fetch outcomes can be accepted. "incomplete", "invalid",
// "removed", "unreachable" and "error" never can.
const ACCEPTABLE = ['changed', 'new', 'unchanged']

// The library being operated on. Tests pass a temporary tree.
function library (root = path.resolve(__dirname, '../..'), relative = 'docs/api-reference') {
  const dir = path.join(root, relative)
  return { root, relative, dir, manifest: path.join(dir, 'manifest.json'), cache: path.join(dir, '.cache') }
}
const DEFAULT = library()

function sha256 (buffer) { return crypto.createHash('sha256').update(buffer).digest('hex') }
function readManifest (lib = DEFAULT) { return JSON.parse(fs.readFileSync(lib.manifest, 'utf8')) }
function today () { return new Date().toISOString().slice(0, 10) }

// Atomic replace: write a sibling temporary file, then rename over the target.
function writeAtomic (file, data) {
  fs.mkdirSync(path.dirname(file), { recursive: true })
  const tmp = file + '.tmp-' + process.pid + '-' + crypto.randomBytes(4).toString('hex')
  fs.writeFileSync(tmp, data)
  fs.renameSync(tmp, file)
}
function writeManifest (manifest, lib = DEFAULT) { writeAtomic(lib.manifest, JSON.stringify(manifest, null, 2) + '\n') }

// Every write must stay inside the library.
function inside (lib, relative) {
  const resolved = path.resolve(lib.root, relative)
  if (!resolved.startsWith(lib.dir + path.sep)) throw new Error('path outside ' + lib.relative + ': ' + relative)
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
      const location = res.headers.get('location')
      if (!location) return { status: res.status, error: 'redirect without a location' }
      const next = new URL(location, url).toString()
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

// Structural checks only, not specification conformance: the document parses
// as JSON; an OpenAPI/Swagger document is an object declaring `openapi` or
// `swagger` with a `paths` object; a JSON Schema document is an object with
// at least one schema keyword. Returns a problem description or null, and
// never throws (malformed input such as `null` is a problem, not a crash).
function validate (format, buffer) {
  if (!['json', 'openapi', 'json-schema'].includes(format)) return null
  let doc
  try { doc = JSON.parse(Buffer.from(buffer).toString('utf8')) } catch (e) { return 'invalid JSON: ' + e.message }
  const object = doc !== null && typeof doc === 'object' && !Array.isArray(doc)
  if (format === 'openapi') {
    if (!object) return 'structural check failed: an OpenAPI/Swagger document must be a JSON object'
    if (!(doc.openapi || doc.swagger) || !doc.paths || typeof doc.paths !== 'object' || Array.isArray(doc.paths)) return 'structural check failed: missing openapi/swagger version or paths object'
  }
  if (format === 'json-schema') {
    if (!object) return 'structural check failed: a JSON Schema document must be a JSON object'
    if (!['$schema', 'type', 'properties', '$ref', 'allOf', 'anyOf', 'oneOf', 'definitions', '$defs', 'enum', 'items'].some(k => k in doc)) return 'structural check failed: no JSON Schema keyword'
  }
  return null
}

function formatFor (file, fallback) {
  if (!/\.json$/.test(file)) return 'text'
  return ['openapi', 'json-schema'].includes(fallback) ? fallback : 'json'
}

function cacheName (s) { return s.cacheName || (s.url ? path.basename(new URL(s.url).pathname) : '') || 'document' }

// ---------------------------------------------------------------- check
function checkManifestShape (manifest, lib = DEFAULT) {
  const errors = []
  const ids = new Set()
  if (manifest.schema !== 'eridion-api-reference/1') errors.push('manifest schema must be eridion-api-reference/1')
  if (!Array.isArray(manifest.approvedHosts) || manifest.approvedHosts.length === 0) errors.push('approvedHosts missing')
  const providers = new Set((manifest.providers || []).map(p => p.id))
  for (const p of manifest.providers || []) {
    for (const k of ['id', 'name', 'directory', 'integrations', 'coverage']) if (p[k] === undefined) errors.push(`provider ${p.id}: ${k} missing`)
    if (p.directory && !fs.existsSync(path.join(lib.dir, p.directory, 'README.md'))) errors.push(`provider ${p.id}: ${p.directory}/README.md missing`)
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
    if (s.redistribution === 'committed' && !(s.licenseFile && fs.existsSync(path.join(lib.root, s.licenseFile)))) errors.push(`source ${s.id}: committed sources need a committed licenseFile`)
    if (['committed', 'cache-only'].includes(s.redistribution) && !s.files && !s.sha256) errors.push(`source ${s.id}: sha256 missing`)
    if (s.manual) {
      for (const k of ['capturedAt', 'provenance', 'sha256', 'bytes', 'file', 'importedAt']) if (s.manual[k] === undefined) errors.push(`source ${s.id}: manual.${k} missing`)
      if (s.redistribution === 'committed') errors.push(`source ${s.id}: manual imports are never committed`)
    }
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

function check (manifest = readManifest(), lib = DEFAULT) {
  const errors = checkManifestShape(manifest, lib)
  let committed = 0
  let cached = 0
  for (const s of manifest.sources) {
    if (s.redistribution === 'committed') {
      for (const f of sourceFiles(s)) {
        const file = path.join(lib.root, f.localPath)
        if (!fs.existsSync(file)) { errors.push(`${s.id}: committed file missing ${f.localPath}`); continue }
        const buffer = fs.readFileSync(file)
        if (sha256(buffer) !== f.sha256) errors.push(`${s.id}: checksum mismatch for ${f.localPath}`)
        if (f.bytes !== undefined && buffer.length !== f.bytes) errors.push(`${s.id}: size mismatch for ${f.localPath}`)
        const invalid = validate(f.format, buffer)
        if (invalid) errors.push(`${s.id}: ${f.localPath}: ${invalid}`)
        committed++
      }
    } else if (s.redistribution === 'cache-only') {
      // Cached copies are optional (offline use); when present they must match.
      for (const f of sourceFiles(s)) {
        const file = path.join(lib.cache, 'pinned', s.id, f.collection ? f.path : cacheName(s))
        if (fs.existsSync(file)) {
          cached++
          if (sha256(fs.readFileSync(file)) !== f.sha256) errors.push(`${s.id}: cached copy differs from the pinned checksum (${path.relative(lib.root, file)})`)
        }
      }
    }
    if (s.manual) {
      const file = path.join(lib.cache, 'manual', s.id, s.manual.file)
      if (fs.existsSync(file) && sha256(fs.readFileSync(file)) !== s.manual.sha256) errors.push(`${s.id}: manual copy differs from its recorded checksum (${path.relative(lib.root, file)})`)
    }
  }
  errors.push(...applyBlocks(manifest, false, lib))
  return { errors, committed, cached, sources: manifest.sources.length }
}

// ---------------------------------------------------------------- fetch
// Lists a Git collection at the tracked ref without downloading blobs.
function gitListing (git, ref, lib = DEFAULT) {
  if (!/^[A-Za-z0-9_.-]+\/[A-Za-z0-9_.-]+$/.test(git.repo)) throw new Error('invalid repository ' + git.repo)
  const dir = path.join(lib.cache, 'repos', git.repo.replace('/', '_') + '@' + ref.replace(/[^A-Za-z0-9._-]/g, '_'))
  const remote = 'https://github.com/' + git.repo
  const env = { ...process.env, GIT_TERMINAL_PROMPT: '0', GIT_ASKPASS: 'true' }
  const opts = { env, stdio: ['ignore', 'pipe', 'pipe'], timeout: 120000 }
  const head = execFileSync('git', ['-c', 'credential.helper=', 'ls-remote', remote, ref], opts).toString().trim().split(/\s+/)[0]
  if (!/^[0-9a-f]{40}$/.test(head || '')) throw new Error('could not resolve ' + git.repo + ' ' + ref)
  if (!fs.existsSync(dir)) execFileSync('git', ['-c', 'credential.helper=', 'clone', '-q', '--depth', '1', '--filter=blob:none', '--no-checkout', '--branch', ref, remote, dir], opts)
  else execFileSync('git', ['-c', 'credential.helper=', '-C', dir, 'fetch', '-q', '--depth', '1', '--filter=blob:none', 'origin', ref], opts)
  const names = execFileSync('git', ['-C', dir, 'ls-tree', '-r', '--name-only', head], opts).toString().split('\n').filter(Boolean)
  const include = git.include.map(p => new RegExp(p))
  return { head, files: names.filter(n => include.some(r => r.test(n))) }
}

async function fetchSources (manifest, ids, { fetchImpl, list = gitListing, lib = DEFAULT } = {}) {
  const stamp = new Date().toISOString().replace(/[:.]/g, '-')
  const runDir = path.join(lib.cache, 'runs', stamp)
  fs.mkdirSync(runDir, { recursive: true })
  const results = []
  for (const s of manifest.sources) {
    if (ids.length && !ids.includes(s.id)) continue
    if (s.refresh === false || s.redistribution === 'link-only' || s.redistribution === 'unavailable' || !(s.url || s.git)) {
      results.push({ id: s.id, outcome: 'skipped', note: s.refreshNote || 'not refreshable automatically' })
      continue
    }
    const entry = { id: s.id, outcome: 'unchanged', changes: [], invalid: [], failed: [] }
    try {
      if (s.git) {
        // The listing itself must succeed; otherwise nothing about the
        // collection is known and the whole fetch is an error.
        const listing = list(s.git, s.git.ref, lib)
        if (listing.files.length > MAX_COLLECTION_FILES) throw new Error('collection exceeds ' + MAX_COLLECTION_FILES + ' files')
        entry.head = listing.head
        entry.pinnedCommit = s.git.commit
        entry.files = []
        const pinned = new Map((s.files || []).map(f => [f.path, f]))
        const listed = new Set()
        for (const name of listing.files) {
          const rel = s.git.root ? path.posix.relative(s.git.root, name) : name
          listed.add(rel)
          const r = await get(`https://raw.githubusercontent.com/${s.git.repo}/${listing.head}/${name.split('/').map(encodeURIComponent).join('/')}`, manifest, fetchImpl)
          if (r.error || r.status !== 200) {
            // A failed download is not a removal: the file is still listed
            // upstream. It makes the collection incomplete.
            entry.failed.push(`${rel}: ${r.error || 'HTTP ' + r.status}`)
            continue
          }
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
        }
        // Only files absent from the successful listing are removed upstream.
        for (const rel of pinned.keys()) if (!listed.has(rel)) entry.changes.push('removed ' + rel)
        if (listing.head !== s.git.commit) entry.changes.unshift(`upstream ${s.git.ref} moved ${s.git.commit.slice(0, 12)} -> ${listing.head.slice(0, 12)}`)
      } else {
        const r = await get(s.trackUrl || s.url, manifest, fetchImpl)
        entry.status = r.status
        if (r.error) { entry.outcome = 'unreachable'; entry.note = r.error } else if (r.status === 404 || r.status === 410) { entry.outcome = 'removed'; entry.note = 'HTTP ' + r.status } else if (r.status !== 200) { entry.outcome = 'unreachable'; entry.note = 'HTTP ' + r.status + (r.status === 403 || r.status === 503 ? ' (the site refuses automated requests; save it manually and use import)' : '') } else {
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
      if (entry.outcome === 'unchanged' && entry.changes.length) entry.outcome = s.sha256 || (s.files && s.files.length) ? 'changed' : 'new'
      if (entry.invalid.length) entry.outcome = 'invalid'
      if (entry.failed.length) {
        entry.outcome = 'incomplete'
        entry.note = `${entry.failed.length} listed file(s) could not be downloaded; the collection cannot be accepted until a complete fetch`
      }
    } catch (e) {
      entry.outcome = 'error'
      entry.note = e.message
    }
    results.push(entry)
  }
  const report = { schema: 'eridion-api-reference-run/1', run: stamp, date: today(), results }
  fs.writeFileSync(path.join(runDir, 'run.json'), JSON.stringify(report, null, 2))
  fs.writeFileSync(path.join(lib.cache, 'last-run.json'), JSON.stringify({ run: stamp }, null, 2))
  const markdown = renderReport(report, manifest)
  fs.writeFileSync(path.join(runDir, 'report.md'), markdown)
  return { report, markdown, runDir }
}

function renderReport (report, manifest) {
  const lines = [`# API reference refresh report ${report.run}`, '', 'Nothing pinned was changed. Review each change, then run `accept` with the reviewed source IDs.', '']
  const groups = ['incomplete', 'invalid', 'changed', 'new', 'removed', 'unreachable', 'error', 'unchanged', 'skipped']
  for (const g of groups) {
    const rows = report.results.filter(r => r.outcome === g)
    if (!rows.length) continue
    lines.push(`## ${g} (${rows.length})${ACCEPTABLE.includes(g) ? '' : g === 'skipped' ? '' : ' — cannot be accepted'}`, '')
    for (const r of rows) {
      const s = manifest.sources.find(x => x.id === r.id)
      const details = [r.note, ...(r.failed || []).slice(0, 10).map(f => 'failed ' + f), ...(r.changes || []).slice(0, 30), ...(r.invalid || [])].filter(Boolean)
      lines.push(`- **${r.id}** (${s?.provider}): ${details.join('; ') || 'no change'}`)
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
async function restore (manifest, ids, { fetchImpl, lib = DEFAULT } = {}) {
  const out = []
  for (const s of manifest.sources) {
    if (s.redistribution !== 'cache-only' || (ids.length && !ids.includes(s.id))) continue
    const files = s.git ? s.files.map(f => ({ ...f, url: `https://raw.githubusercontent.com/${s.git.repo}/${s.git.commit}/${f.path.split('/').map(encodeURIComponent).join('/')}`, dest: path.join(lib.cache, 'pinned', s.id, f.path) })) : [{ sha256: s.sha256, url: s.url, dest: path.join(lib.cache, 'pinned', s.id, cacheName(s)) }]
    let kept = 0
    const problems = []
    for (const f of files) {
      if (fs.existsSync(f.dest) && sha256(fs.readFileSync(f.dest)) === f.sha256) { kept++; continue }
      const r = await get(f.url, manifest, fetchImpl)
      if (r.error || r.status !== 200) { problems.push(`${path.basename(f.dest)}: ${r.error || 'HTTP ' + r.status}`); continue }
      if (sha256(r.body) !== f.sha256) { problems.push(`${path.basename(f.dest)}: upstream no longer matches the pinned checksum (run fetch to review)`); continue }
      writeAtomic(f.dest, r.body)
      kept++
    }
    out.push({ id: s.id, kept, total: files.length, problems })
  }
  return out
}

// ---------------------------------------------------------------- accept
// Two phases. Preflight verifies every selected source against the run's
// records (checksum, byte count, structure, completeness, licence) and plans
// every write; it changes nothing. Only when every source passes are the
// files written, with backups, and the manifest replaced atomically last. Any
// failure while writing restores the previous files.
function lastRun (lib) {
  const last = JSON.parse(fs.readFileSync(path.join(lib.cache, 'last-run.json'), 'utf8')).run
  const runDir = path.join(lib.cache, 'runs', last)
  return { runDir, report: JSON.parse(fs.readFileSync(path.join(runDir, 'run.json'), 'utf8')) }
}

function preflight (manifest, ids, lib) {
  if (!Array.isArray(ids) || ids.length === 0) throw new Error('accept needs the reviewed source IDs')
  const { runDir, report } = lastRun(lib)
  const next = JSON.parse(JSON.stringify(manifest))
  const problems = []
  const writes = []
  const removals = []
  const verify = (id, staged, record, format) => {
    if (!fs.existsSync(staged)) { problems.push(`${id}: staged file missing ${path.relative(lib.root, staged)}`); return }
    const buffer = fs.readFileSync(staged)
    if (buffer.length !== record.bytes) problems.push(`${id}: ${path.basename(staged)} is ${buffer.length} bytes, the run recorded ${record.bytes}`)
    if (sha256(buffer) !== record.sha256) problems.push(`${id}: ${path.basename(staged)} does not match the SHA-256 the run recorded`)
    const invalid = validate(format, buffer)
    if (invalid) problems.push(`${id}: ${path.basename(staged)}: ${invalid}`)
  }
  for (const id of [...new Set(ids)]) {
    const s = next.sources.find(x => x.id === id)
    const r = report.results.find(x => x.id === id)
    if (!s) { problems.push(id + ': not in the manifest'); continue }
    if (!r) { problems.push(id + ': not in the last fetch'); continue }
    if (!ACCEPTABLE.includes(r.outcome)) { problems.push(`${id}: last fetch outcome "${r.outcome}" cannot be accepted${r.note ? ' (' + r.note + ')' : ''}`); continue }
    if (s.git) {
      if (!Array.isArray(r.files) || !r.head || (r.failed && r.failed.length)) { problems.push(id + ': the fetched collection is incomplete'); continue }
      for (const f of r.files) {
        const staged = path.join(runDir, s.id, f.path)
        verify(id, staged, f, formatFor(f.path, s.format))
        const dest = s.redistribution === 'committed' ? inside(lib, path.posix.join(s.localPath, f.path)) : path.join(lib.cache, 'pinned', s.id, f.path)
        writes.push({ staged, dest, sha256: f.sha256 })
      }
      if (s.redistribution === 'committed') {
        const keep = new Set(r.files.map(f => path.join(lib.root, s.localPath, f.path)))
        for (const file of walk(inside(lib, s.localPath))) if (!keep.has(file)) removals.push(file)
      }
      s.git.commit = r.head
      s.version = `git:${s.git.repo}@${r.head}`
      s.canonicalUrl = s.canonicalUrl.replace(/[0-9a-f]{40}/, r.head)
      s.files = r.files
    } else {
      if (!r.sha256 || r.bytes === undefined) { problems.push(id + ': the run recorded no download'); continue }
      const staged = path.join(runDir, s.id, cacheName(s))
      verify(id, staged, r, s.format)
      const dest = s.redistribution === 'committed' ? inside(lib, s.localPath) : path.join(lib.cache, 'pinned', s.id, cacheName(s))
      writes.push({ staged, dest, sha256: r.sha256 })
      s.sha256 = r.sha256
      s.bytes = r.bytes
    }
    s.retrieved = report.date
  }
  // Licence presence is judged on the files as they will be after this
  // acceptance: an existing licence scheduled for removal does not count.
  // Every committed source is checked, not only the selected ones, because a
  // collection can hold the licence another source relies on.
  const removed = new Set(removals)
  const written = new Set(writes.map(w => w.dest))
  for (const s of next.sources) {
    if (s.redistribution !== 'committed' || !s.licenseFile) continue
    const licence = path.join(lib.root, s.licenseFile)
    const present = written.has(licence) || (fs.existsSync(licence) && !removed.has(licence))
    if (!present) problems.push(`${s.id}: its licence file ${s.licenseFile} would be missing after this acceptance`)
  }
  return { problems, writes, removals, next }
}

function accept (manifest, ids, { lib = DEFAULT, afterWrite } = {}) {
  const plan = preflight(manifest, ids, lib)
  if (plan.problems.length) {
    const e = new Error('nothing was accepted:\n- ' + plan.problems.join('\n- '))
    e.problems = plan.problems
    throw e
  }
  const backups = new Map()
  const backupDir = path.join(lib.cache, 'accept-backup-' + Date.now())
  const remember = file => {
    if (backups.has(file)) return
    if (fs.existsSync(file)) {
      const copy = path.join(backupDir, String(backups.size))
      fs.mkdirSync(backupDir, { recursive: true })
      fs.copyFileSync(file, copy)
      backups.set(file, copy)
    } else backups.set(file, null)
  }
  try {
    for (const w of plan.writes) {
      remember(w.dest)
      const buffer = fs.readFileSync(w.staged)
      if (sha256(buffer) !== w.sha256) throw new Error('staged file changed during accept: ' + w.staged)
      writeAtomic(w.dest, buffer)
      if (afterWrite) afterWrite(w.dest)
    }
    for (const file of plan.removals) { remember(file); fs.rmSync(file) }
    remember(lib.manifest)
    writeManifest(plan.next, lib)
  } catch (e) {
    for (const [file, copy] of backups) {
      if (copy) writeAtomic(file, fs.readFileSync(copy))
      else fs.rmSync(file, { force: true })
    }
    throw new Error('accept failed and every change was rolled back: ' + e.message)
  } finally {
    fs.rmSync(backupDir, { recursive: true, force: true })
  }
  return [...new Set(ids)]
}

// ---------------------------------------------------------------- import
// Records a document a maintainer saved manually (for sites that refuse
// automated requests). The copy stays in the Git-ignored cache; the manifest
// records its checksum, size, capture date and provenance.
function importManual (manifest, id, file, { captured, provenance, lib = DEFAULT } = {}) {
  const s = manifest.sources.find(x => x.id === id)
  if (!s) throw new Error(id + ': not in the manifest')
  if (s.redistribution === 'committed') throw new Error(id + ': committed sources are refreshed with fetch, not imported')
  if (!/^\d{4}-\d{2}-\d{2}$/.test(captured || '') || Number.isNaN(Date.parse(captured)) || Date.parse(captured) > Date.now() + 86400000) throw new Error('--captured must be the capture date as YYYY-MM-DD')
  if (!provenance || provenance.trim().length < 10 || provenance.length > 500) throw new Error('--provenance must say how the copy was made (10 to 500 characters)')
  const buffer = fs.readFileSync(file)
  if (buffer.length === 0 || buffer.length > MAX_BYTES) throw new Error('the saved file is empty or larger than ' + (MAX_BYTES >> 20) + ' MiB')
  const name = path.basename(file).replace(/[^A-Za-z0-9._-]/g, '_')
  const dest = path.join(lib.cache, 'manual', id, name)
  writeAtomic(dest, buffer)
  const next = JSON.parse(JSON.stringify(manifest))
  next.sources.find(x => x.id === id).manual = { file: name, sha256: sha256(buffer), bytes: buffer.length, capturedAt: captured, importedAt: today(), provenance: provenance.trim(), canonicalUrl: s.canonicalUrl }
  writeManifest(next, lib)
  return next.sources.find(x => x.id === id).manual
}

// ---------------------------------------------------------------- render
// Tables generated from the manifest, between markers, so the README files
// cannot drift from it. `check` fails when a generated block is stale.
const md = v => String(v ?? '').replace(/\|/g, '\\|').replace(/\n/g, ' ')
function where (s) {
  if (s.redistribution === 'committed') return '`' + path.posix.relative('docs/api-reference', s.localPath) + '`'
  if (s.redistribution === 'cache-only') return 'cache: `.cache/pinned/' + s.id + '/`'
  if (s.manual) return 'manual: `.cache/manual/' + s.id + '/`'
  return '—'
}
function digest (s) {
  if (s.files) return s.files.length + ' files'
  const value = s.sha256 || s.manual?.sha256
  return value ? '`' + value.slice(0, 12) + '`' : '—'
}
function renderBlocks (manifest) {
  const blocks = {}
  const rows = ['| Service | ERIDION integration | Local documentation | Missing | Open questions |', '| --- | --- | --- | --- | --- |']
  for (const p of manifest.providers) {
    rows.push(`| [${md(p.name)}](${p.directory}/README.md) | ${p.integrations.map(i => '`' + md(i.code) + '`').join('<br>')} | ${md(p.coverage.documentation.join('; ')) || '—'} | ${md(p.coverage.missing.join('; ')) || '—'} | ${md(p.coverage.questions.join('; ')) || '—'} |`)
  }
  blocks['README.md:coverage'] = rows.join('\n')
  const index = ['| Source | Service | Class | Version | Retrieved | Licence | Copy | Location | SHA-256 |', '| --- | --- | --- | --- | --- | --- | --- | --- | --- |']
  for (const s of manifest.sources) {
    index.push(`| [${md(s.id)}](${s.canonicalUrl}) | ${md(s.provider)} | ${s.classification} | ${md(s.version)} | ${s.manual ? 'captured ' + s.manual.capturedAt : s.retrieved} | ${md(s.license)} | ${s.redistribution}${s.manual ? ' (manual copy)' : ''} | ${where(s)} | ${digest(s)} |`)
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
      if (s.manual) out.push(`  - Manual copy: captured ${s.manual.capturedAt}, imported ${s.manual.importedAt}, \`${s.manual.sha256.slice(0, 12)}\` (${s.manual.bytes} bytes), kept in \`.cache/manual/${s.id}/\` (Git-ignored). Provenance: ${s.manual.provenance}`)
      if (s.limitations) out.push(`  - Limitations: ${s.limitations}`)
    }
    out.push('', '**Coverage**', '', '- Missing: ' + (p.coverage.missing.join('; ') || 'nothing known'), '- Open questions: ' + (p.coverage.questions.join('; ') || 'none recorded'))
    blocks[p.directory + '/README.md:documents'] = out.join('\n')
  }
  return blocks
}
function applyBlocks (manifest, write, lib = DEFAULT) {
  const stale = []
  for (const [key, body] of Object.entries(renderBlocks(manifest))) {
    const [rel, name] = key.split(':')
    const file = path.join(lib.dir, rel)
    if (!fs.existsSync(file)) { stale.push(rel + ' missing'); continue }
    // Line endings may be converted on checkout (core.autocrlf); compare as LF.
    const text = fs.readFileSync(file, 'utf8').replace(/\r\n/g, '\n')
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

function option (args, name) {
  const i = args.indexOf(name)
  if (i < 0) return undefined
  const value = args[i + 1]
  args.splice(i, 2)
  return value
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
  } else if (command === 'restore') {
    for (const r of await restore(manifest, rest)) console.log(`${r.id}: ${r.kept}/${r.total} pinned files cached${r.problems.length ? ' — ' + r.problems.join('; ') : ''}`)
  } else if (command === 'fetch') {
    const { markdown, runDir } = await fetchSources(manifest, rest)
    console.log(markdown)
    console.log('Report and downloads: ' + path.relative(DEFAULT.root, runDir))
  } else if (command === 'accept') {
    console.log('Accepted: ' + accept(manifest, rest).join(', '))
    console.log('Run `render` and `check`, review `git diff docs/api-reference`, then commit.')
  } else if (command === 'import') {
    const captured = option(rest, '--captured')
    const provenance = option(rest, '--provenance')
    const [id, file] = rest
    if (!id || !file) throw new Error('usage: import <id> <saved-file> --captured YYYY-MM-DD --provenance "how the copy was made"')
    const m = importManual(manifest, id, file, { captured, provenance })
    console.log(`Recorded ${id}: ${m.file}, ${m.bytes} bytes, SHA-256 ${m.sha256}, captured ${m.capturedAt}. The copy stays in .cache/manual/${id}/ (Git-ignored).`)
    console.log('Run `render` and `check`, then commit the manifest change.')
  } else {
    throw new Error('usage: api-reference.cjs check | render | restore [ids...] | fetch [ids...] | accept <ids...> | import <id> <file> --captured YYYY-MM-DD --provenance "..."')
  }
}

if (require.main === module) main(process.argv.slice(2)).catch(e => { console.error(e.message); process.exitCode = 1 })

module.exports = { library, applyBlocks, assertApprovedUrl, get, validate, check, checkManifestShape, fetchSources, preflight, accept, importManual, renderReport, renderBlocks, restore, sha256, readManifest }
