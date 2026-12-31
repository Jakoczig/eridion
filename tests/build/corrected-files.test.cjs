const assert = require('node:assert/strict')
const { execFileSync } = require('node:child_process')
const fs = require('node:fs/promises')
const os = require('node:os')
const path = require('node:path')
const { test } = require('node:test')
const { correctedFiles, stageCorrectedFiles } = require('../../scripts/build/corrected-files.cjs')

const root = path.join(__dirname, '../..')
const pin = '06a69635623c5bfacff51785a33fbb5f09948c9d'
const text = async file => (await fs.readFile(file, 'utf8')).replaceAll('\r\n', '\n')

async function pinnedStage (context) {
  const stage = await fs.mkdtemp(path.join(os.tmpdir(), 'eridion-corrected-'))
  context.after(() => fs.rm(stage, { recursive: true, force: true }))
  for (const file of [...Object.keys(correctedFiles), 'src/shared/consts.js']) {
    await fs.mkdir(path.dirname(path.join(stage, file)), { recursive: true })
    await fs.writeFile(path.join(stage, file), execFileSync('git', ['show', pin + ':' + file], { cwd: root }))
  }
  return stage
}

test('the canonical build uses this repository\'s corrected files (1.0.1)', async context => {
  const stage = await pinnedStage(context)
  await stageCorrectedFiles(stage)
  for (const file of Object.keys(correctedFiles)) assert.equal(await text(path.join(stage, file)), await text(path.join(root, file)), file)
  // The system map as staged draws a station of the native host.
  const SystemMap = require(path.join(stage, 'src/service/lib/system-map.js'))
  const view = new SystemMap({ name: 'Synthetic', bodies: [{ bodyId: '1', id64: 'journal-1', name: 'Synthetic A', type: 'Star', parents: [] }], stations: [{ id64: 'station:Port', bodyId: 'station:Port', name: 'Port', type: 'Coriolis Starport', distanceToArrival: 5 }] })
  assert.equal(view.spaceStations.length, 1)
})

test('a pinned file with other contents is never replaced unseen', async context => {
  const stage = await pinnedStage(context)
  const file = path.join(stage, 'src/service/lib/system-map.js')
  // Git for Windows may write the same file with other line endings.
  await fs.writeFile(file, (await text(file)).replaceAll('\n', '\r\n'))
  await stageCorrectedFiles(stage)
  const changed = await pinnedStage(context)
  await fs.writeFile(path.join(changed, 'src/service/lib/system-map.js'), 'changed')
  await assert.rejects(stageCorrectedFiles(changed), /Pinned file changed: src\/service\/lib\/system-map\.js/)
})

test('the canonical build stages the corrected files before its own changes', async () => {
  const preview = await text(path.join(root, 'scripts/build/g4a-preview.cjs'))
  const at = preview.indexOf('await stageCorrectedFiles(original)')
  assert.ok(at > 0 && at < preview.indexOf('await stageBranding(original)'))
})
