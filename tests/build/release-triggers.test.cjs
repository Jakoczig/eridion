// A pull request that changes how a release is made has to rehearse it. The
// inputs are read from the programs themselves, so that a new import is
// covered or fails here.
const test = require('node:test')
const assert = require('node:assert/strict')
const fs = require('node:fs')
const path = require('node:path')
const YAML = require('yaml')

const root = path.resolve(__dirname, '../..')
const read = f => fs.readFileSync(path.join(root, f), 'utf8')
const flow = YAML.parse(read('.github/workflows/release-candidate.yml'))
const paths = flow.on.pull_request.paths
const covered = f => paths.some(p => path.posix.matchesGlob(f, p))

// The scripts of the release and of its rehearsal, with what they require.
function scripts () {
  const seen = new Set(); const release = fs.readdirSync(path.join(root, 'scripts/release')).filter(n => n.endsWith('.cjs')).map(n => 'scripts/release/' + n)
  const visit = f => { if (seen.has(f)) return; seen.add(f); if (f.endsWith('.cjs')) for (const [, to] of read(f).matchAll(/require\('(\.[^']+)'\)/g)) visit(path.posix.join(path.posix.dirname(f), to)) }
  release.concat(['release-e2e', 'hosting-e2e', 'installer-shots'].map(n => `scripts/testing/${n}.cjs`)).forEach(visit)
  return [...seen]
}
// The packages of the updater, the launcher and the maintainer's program.
function packages () {
  const seen = new Set(); const visit = dir => {
    if (seen.has(dir)) return; seen.add(dir)
    for (const n of fs.readdirSync(path.join(root, dir)).filter(n => n.endsWith('.go') && !n.endsWith('_test.go'))) for (const [, to] of read(dir + '/' + n).matchAll(/"github\.com\/Jakoczig\/eridion\/(go\/[^"]+)"/g)) visit(to)
  }
  ['go/cmd/eridion-release', 'go/cmd/eridion-launcher'].forEach(visit)
  return [...seen]
}

test('every direct input of a release starts the rehearsal', () => {
  assert.ok(scripts().includes('scripts/build/go-build-identity.cjs') && packages().includes('go/internal/releasetool') && packages().includes('go/internal/site'), 'the inputs were found')
  const inputs = [...scripts(), ...packages().map(d => d + '/any.go'),
    'go/go.mod', 'go/go.sum', 'package.json', 'package-lock.json', 'upstream-sources.lock.json', 'LICENSE',
    'go/internal/update/trust/root.json', 'src/client/data/privacy-notice.json',
    'docs/release/notes-candidate.md', 'docs/licenses/fonts/Jura-OFL.txt', 'src/client/public/fonts/Jura-VariableFont_wght.ttf',
    'resources/branding/eridion-logo.svg', 'resources/installer/windows/eridion.nsi', 'resources/release/README-installed.txt',
    'deploy/ct111/setup.sh', '.github/workflows/release-build.yml', '.github/workflows/release-candidate.yml',
    'tests/build/release-publish.test.cjs', 'tests/helpers/release-fixture.cjs']
  for (const f of inputs) assert.ok(covered(f), f + ' does not start the release candidate workflow')
  for (const f of inputs.filter(f => !f.endsWith('any.go') && f !== 'go/internal/update/trust/root.json')) assert.ok(fs.existsSync(path.join(root, f)), f)
  for (const f of ['README.md', 'docs/handoffs/any.md', 'src/client/pages/index.js']) assert.ok(!covered(f), f + ' is not an input of its own')
})

test('the rehearsal stays read-only, exact and apart from a stable build', () => {
  const build = YAML.parse(read('.github/workflows/release-build.yml'))
  for (const f of [flow, build]) { assert.deepEqual(f.permissions, { contents: 'read' }); for (const job of Object.values(f.jobs)) assert.equal(job.permissions, undefined) }
  const check = flow.jobs.request.steps[0].run
  assert.match(check, /\[ "\$ASKED" = "\$TIP" \]/); assert.match(check, /\[ "\$EVENT" = workflow_dispatch \] \|\| \{ ASKED=\$TIP; NUMBER=1; \}/, 'a pull request makes candidate 1 only')
  const steps = build.jobs.platform.steps
  assert.ok(steps.some(s => /test "\$\(git rev-parse HEAD\)" = "\$COMMIT"/.test(s.run || '')))
  for (const s of steps.filter(s => /--test-trust/.test(s.run || ''))) assert.doesNotMatch(s.run, /RUNNER_TEMP\/candidate"/, 'a test build among the candidate\'s files')
  const collect = build.jobs.collect.steps.find(s => /site\.cjs/.test(s.run || '')).run
  assert.ok(collect.indexOf('sources.cjs') < collect.indexOf('> SHA256SUMS') && collect.indexOf('> SHA256SUMS') < collect.indexOf('site.cjs --files'), 'the list of the assembly comes after the sources and before the site')
})
