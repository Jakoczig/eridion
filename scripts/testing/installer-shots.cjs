// Walks through the Windows installer and uninstaller as a player does and
// photographs every page, for the maintainer's visual approval. It also
// checks the release candidate itself: installed by hand, started from the
// Start menu's program, without an update source, and removed again.
//
// Usage (Windows CI): node scripts/testing/installer-shots.cjs --setup DIR --out DIR
const assert = require('node:assert/strict')
const { execFileSync, spawn, spawnSync } = require('node:child_process')
const fs = require('node:fs')
const os = require('node:os')
const path = require('node:path')

if (process.env.CI !== 'true') throw new Error('run this only on a disposable computer')
const opt = name => path.resolve(process.argv[process.argv.indexOf('--' + name) + 1])
const out = opt('out'); fs.mkdirSync(out, { recursive: true })
const setup = fs.readdirSync(opt('setup')).filter(n => n.endsWith('-setup.exe')).map(n => path.join(opt('setup'), n))[0]
const version = /eridion-(.+)-windows/.exec(path.basename(setup))[1]
const install = path.join(process.env.LOCALAPPDATA, 'Programs/ERIDION'); const profile = path.join(process.env.APPDATA, 'eridion-go')
const work = fs.mkdtempSync(path.join(os.tmpdir(), 'eridion-installer-'))
const probe = path.join(work, 'probe.exe')
execFileSync(path.join(process.env.SystemRoot, 'Microsoft.NET/Framework64/v4.0.30319/csc.exe'), ['/nologo', '/platform:x64', '/r:System.Drawing.dll', '/out:' + probe, path.resolve('scripts/testing/native-probe.cs')], { stdio: 'inherit' })
const ui = (...a) => execFileSync(probe, ['ui', ...a], { stdio: 'inherit' })
const delay = ms => new Promise(resolve => setTimeout(resolve, ms))
const powershell = command => execFileSync('powershell.exe', ['-NoProfile', '-Command', command], { encoding: 'utf8' }).trim()
const running = () => powershell(`Get-Process | Where-Object { $_.Path -like '${install}\\*' } | ForEach-Object { $_.Id }`).split(/\s+/).filter(Boolean)
const report = { version, steps: [] }

async function main () {
  // The end-to-end test's silent removal leaves the uninstaller itself behind.
  assert.ok(!fs.existsSync(path.join(install, 'app'))); for (const d of [install, profile]) fs.rmSync(d, { recursive: true, force: true })
  const title = 'ERIDION ' + version; let n = 0
  const shot = name => ui('shot', title, path.join(out, `${++n}-${name}.png`))
  spawn(setup, [], { detached: true, stdio: 'ignore' }).unref()
  ui('wait', title, 'Next >'); shot('welcome'); ui('click', title, 'Next >'); await delay(700)
  shot('notice'); ui('click', title, 'Next >'); await delay(700)
  shot('license'); ui('click', title, 'Next >'); await delay(700)
  shot('folder'); ui('click', title, 'Next >'); await delay(700)
  shot('options'); ui('click', title, 'Install')
  ui('wait', title, 'Finish'); shot('finished')
  ui('click', title, 'Start ERIDION') // off: started below, as from the Start menu
  ui('click', title, 'Finish'); ui('gone', title)
  assert.ok(fs.existsSync(path.join(install, 'app/eridion.exe'))); assert.equal(running().length, 0)
  const entry = powershell("Get-ItemProperty 'HKCU:\\Software\\Microsoft\\Windows\\CurrentVersion\\Uninstall\\ERIDION' | Select-Object DisplayName,DisplayVersion,Publisher,InstallLocation,EstimatedSize | ConvertTo-Json")
  report.registered = JSON.parse(entry); assert.equal(report.registered.DisplayVersion, version)
  report.files = fs.readdirSync(install)
  const link = powershell("(New-Object -ComObject WScript.Shell).CreateShortcut([Environment]::GetFolderPath('Programs') + '\\ERIDION.lnk').TargetPath")
  assert.equal(link.toLowerCase(), path.join(install, 'ERIDION.exe').toLowerCase())
  assert.ok(!fs.existsSync(path.join(os.homedir(), 'Desktop/ERIDION.lnk')), 'the desktop shortcut is optional')
  report.signature = powershell(`(Get-AuthenticodeSignature '${setup}').Status`)
  report.steps.push('installed through its pages')

  spawn(link, [], { detached: true, stdio: 'ignore' }).unref()
  for (let i = 0; i < 120 && !fs.existsSync(path.join(profile, 'logs/eridion.log')); i++) await delay(500)
  for (let i = 0; i < 120 && !/launcher\.display/.test(fs.readFileSync(path.join(profile, 'logs/eridion.log'), 'utf8')); i++) await delay(500)
  const log = fs.readFileSync(path.join(profile, 'logs/eridion.log'), 'utf8')
  assert.match(log, /"event":"launcher\.display"/, 'the first launch is shown'); assert.ok(!/update\.(checked|failed)/.test(log), 'a candidate without a trust root contacts nothing')
  report.steps.push('started from the Start menu')
  // The uninstaller refuses while ERIDION runs (its question is shown).
  spawn(path.join(install, 'uninstall.exe'), [], { detached: true, stdio: 'ignore' }).unref()
  const un = 'ERIDION Uninstall'
  ui('wait', un, 'Next >'); ui('shot', un, path.join(out, `${++n}-uninstall-confirm.png`)); ui('click', un, 'Next >'); await delay(700)
  ui('shot', un, path.join(out, `${++n}-uninstall-options.png`)); ui('click', un, 'Uninstall'); await delay(1500)
  ui('shot', un, path.join(out, `${++n}-uninstall-running.png`))
  spawnSync('taskkill', ['/F', '/IM', 'eridion.exe']); await delay(2000)
  ui('click', un, 'Retry'); ui('wait', un, 'Close'); ui('shot', un, path.join(out, `${++n}-uninstalled.png`)); ui('click', un, 'Close'); ui('gone', un)
  await delay(1500)
  assert.ok(!fs.existsSync(path.join(install, 'app'))); assert.ok(fs.existsSync(path.join(profile, 'identity-v1.json')), 'player data was removed')
  report.steps.push('removed; settings and data are kept'); report.passed = true
}
main().then(() => 0, e => { console.error(e); report.error = e.stack; try { powershell(`Add-Type -AssemblyName System.Windows.Forms,System.Drawing; $b=[System.Windows.Forms.Screen]::PrimaryScreen.Bounds; $i=New-Object System.Drawing.Bitmap $b.Width,$b.Height; [System.Drawing.Graphics]::FromImage($i).CopyFromScreen(0,0,0,0,$i.Size); $i.Save('${path.join(out, 'failure.png')}')`) } catch {} return 1 }).then(code => { fs.writeFileSync(path.join(out, 'report.json'), JSON.stringify(report, null, 2)); process.exit(code) })
