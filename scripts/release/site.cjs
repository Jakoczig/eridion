'use strict'
// The static download site, for a staging folder: a list of releases, a page
// for each version beside its files, and the updater's signed repository.
// It uses no script, no cookie and nothing from another server.
//
// Usage: node scripts/release/site.cjs --files DIR --notes FILE --date DATE
//          --out DIR [--repository DIR] [--staging]
// An existing --out is extended by the new version; published versions are
// never changed. scripts/release/publish.cjs copies the result.
const crypto = require('node:crypto')
const fs = require('node:fs')
const path = require('node:path')
const { homepage } = require('../../package.json') // the canonical address; the old one serves the same files
const root = path.resolve(__dirname, '../..')

const esc = v => String(v).replace(/[&<>"]/g, c => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' }[c]))
const mib = n => (n / 1048576).toFixed(1) + ' MiB'
const KINDS = [
  [/-windows-amd64-setup\.exe$/, 'Windows', 'Installer', 'For your Windows account, without administrator rights. Updates itself when you approve it.'],
  [/-windows-amd64-portable\.zip$/, 'Windows', 'Portable', 'Unpack and start eridion.exe. Does not update itself.'],
  [/-linux-amd64-installer\.tar\.gz$/, 'Linux', 'Installer', 'Unpack and run ./install.sh as yourself. Updates itself when you approve it.'],
  [/-linux-amd64-portable\.tar\.gz$/, 'Linux', 'Portable', 'Unpack and start eridion. Does not update itself.'],
  [/-upstream-interface-source\.tar\.gz$/, 'Source', 'Upstream interface', 'The pinned DAEDALUS Terminal interface that this version builds on.'],
  [/-dependencies-source\.tar\.gz$/, 'Source', 'Libraries', 'Source of the linked libraries.'],
  [/-source\.tar\.gz$/, 'Source', 'ERIDION', 'The complete source of this version (GPL-3.0).']
]

const STYLE = `@font-face{font-family:Jura;src:url(/releases/assets/Jura.ttf);font-weight:300 700}
:root{--orange:#fa9600;--cyan:#8ccfe9;--ice:#d9f6ff;--muted:#89a3b2;--line:#1f323c}
*{box-sizing:border-box}body{margin:0;background:#05090c;color:var(--ice);font:500 17px/1.6 Jura,system-ui,sans-serif}
main{max-width:62rem;margin:0 auto;padding:2.5rem 1.2rem 4rem}header{display:flex;align-items:center;gap:1rem;border-bottom:1px solid var(--line);padding-bottom:1.2rem}
header img{width:64px;height:64px}header b{display:block;font-size:1.7rem;letter-spacing:.14em;color:var(--orange);line-height:1.1}header span{letter-spacing:.3em;font-size:.8rem}
h1{font-size:2rem;margin:2rem 0 .2rem}h2{margin:2.4rem 0 .6rem;color:var(--orange);font-size:1.25rem;letter-spacing:.06em}a{color:var(--cyan)}a:focus-visible{outline:2px solid var(--cyan);outline-offset:3px}
.staging{border:1px solid var(--orange);padding:.7rem 1rem;margin:1.5rem 0;color:var(--orange)}.muted{color:var(--muted)}
.files{display:grid;gap:.8rem;grid-template-columns:repeat(auto-fit,minmax(min(100%,19rem),1fr));padding:0;list-style:none}.files li{border:1px solid var(--line);background:#0a1318;padding:1rem;min-width:0}
.files a{display:inline-block;margin:.5rem 0;padding:.5rem .9rem;border:1px solid var(--cyan);text-decoration:none;overflow-wrap:anywhere}.files small{display:block;color:var(--muted);overflow-wrap:anywhere}
pre,code{font:14px/1.5 ui-monospace,monospace;background:#0a1318}pre{padding:1rem;overflow:auto;border:1px solid var(--line)}code{overflow-wrap:anywhere}`

const page = (title, address, body) => `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><meta name="referrer" content="no-referrer"><title>${esc(title)}</title><link rel="canonical" href="${homepage}${esc(address)}"><link rel="icon" href="/releases/assets/eridion-logo.svg"><link rel="stylesheet" href="/releases/assets/style.css"></head>
<body><main><header><img src="/releases/assets/eridion-logo.svg" alt=""><div><b>ERIDION</b><span>TERMINAL</span></div></header>
${body}
<h2>About</h2><p class="muted">ERIDION is a companion terminal for Elite Dangerous. It is free software under the GNU General Public License, version 3, and continues DAEDALUS Terminal by Varzeki and contributors and ICARUS Terminal by Iain Collins and contributors. Every download contains the license and the notices of the components it uses. ERIDION is not affiliated with or endorsed by Frontier Developments; Elite Dangerous is a trademark of Frontier Developments plc.</p>
<p class="muted"><a href="/">ERIDION website</a> · <a href="/privacy.html">Privacy</a></p>
</main></body></html>
`

const REQUIREMENTS = `<h2>Requirements</h2><ul>
<li><b>Windows:</b> a supported 64-bit Windows 11, or Windows 10 version that still receives updates, with the Microsoft Edge WebView2 Runtime. Windows 11 includes it; the installer adds it when it is missing.</li>
<li><b>Linux:</b> x86-64 with glibc 2.39, GTK 4 and WebKitGTK 6.0: Ubuntu 24.04, Debian 13, Fedora 40, or newer. Game controls are available on Windows only.</li>
<li>Elite Dangerous with its journal files on the same computer.</li></ul>`

function versionPage (r, staging) {
  const group = name => { const list = r.files.filter(f => f.group === name); return list.length ? `<h2>${name}</h2><ul class="files">${list.map(f => `<li><b>${esc(f.kind)}</b> <span class="muted">${mib(f.bytes)}</span><br>${esc(f.text)}<br><a href="${esc(encodeURI(f.name))}">Download</a><small>${esc(f.name)}</small><small>SHA-256 ${f.sha256}</small></li>`).join('')}</ul>` : '' }
  return page('ERIDION ' + r.version, `releases/${r.version}/`, `${staging ? '<p class="staging">Staging copy for review. This is not a public release.</p>' : ''}
<h1>ERIDION ${esc(r.version)}</h1><p class="muted">${esc(r.date)} · <a href="/releases/">All versions</a></p>
<h2>What is new</h2><ul>${r.notes.map(n => `<li>${esc(n)}</li>`).join('')}</ul>
${group('Windows')}${group('Linux')}${REQUIREMENTS}
<h2>Check a download</h2><p>Compare the SHA-256 of the file with <a href="SHA256SUMS">SHA256SUMS</a>:</p>
<pre>Windows (PowerShell)   Get-FileHash .\\FILE
Linux                  sha256sum --check --ignore-missing SHA256SUMS</pre>
<p>${r.authenticode ? 'The Windows files are signed by their publisher; see the file\'s Properties › Digital Signatures.' : '<b>The Windows files are not signed by a publisher</b> (no Authenticode certificate). Windows therefore names the publisher as unknown, and SmartScreen or an antivirus program may warn before the first start. Do not switch any protection off: compare the checksum first, and only then decide in the warning itself whether to go on.'} This is separate from ERIDION's own updates, which are accepted only with a valid release signature. How the files were built is recorded in ${r.records.map(n => `<a href="${esc(n)}">${esc(n)}</a>`).join(' and ')}.</p>
${group('Source')}`)
}

function site ({ files, notes, date, out, repository, staging }) {
  if (!/^\d{4}-\d{2}-\d{2}$/.test(date)) throw new Error('--date needs a date')
  const records = fs.readdirSync(files).filter(n => /^provenance-(windows|linux)\.json$/.test(n)).sort()
  if (records.length !== 2) throw new Error('both platforms are needed')
  const provenance = records.map(n => JSON.parse(fs.readFileSync(path.join(files, n), 'utf8')))
  const [version] = [...new Set(provenance.map(p => p.version))]; const revisions = new Set(provenance.map(p => p.identity.revision))
  if (new Set(provenance.map(p => p.version)).size !== 1 || revisions.size !== 1) throw new Error('the two platforms are of different releases')
  if (provenance.some(p => p.updateTrust !== 'as embedded in this revision')) throw new Error('test builds are never offered')
  const folder = path.join(out, 'releases', version)
  if (fs.existsSync(folder)) throw new Error('version ' + version + ' is already published; published versions are never changed')
  const release = { version, date, revision: [...revisions][0], notes: fs.readFileSync(notes, 'utf8').split('\n').map(l => l.replace(/^\s*-\s*/, '').trim()).filter(Boolean), authenticode: provenance.find(p => p.identity.target.os === 'windows').authenticode.startsWith('signed'), records, files: [] }
  fs.mkdirSync(folder, { recursive: true })
  const sums = []
  for (const name of fs.readdirSync(files).sort()) {
    const from = path.join(files, name); const kind = KINDS.find(([p]) => p.test(name))
    if (!kind && !records.includes(name)) continue // update packages are published by the signed repository only
    const data = fs.readFileSync(from); const sha256 = crypto.createHash('sha256').update(data).digest('hex')
    const made = provenance.flatMap(p => p.subjects).find(s => s.name === name)
    if (made && made.sha256 !== sha256) throw new Error(name + ' is not the file that was built')
    fs.writeFileSync(path.join(folder, name), data); sums.push(`${sha256}  ${name}\n`)
    if (kind) release.files.push({ name, group: kind[1], kind: kind[2], text: kind[3], bytes: data.length, sha256 })
  }
  const order = ['Installer', 'Portable', 'ERIDION', 'Upstream interface', 'Libraries']
  release.files.sort((a, b) => order.indexOf(a.kind) - order.indexOf(b.kind))
  for (const [, group, kind] of KINDS) if (!release.files.some(f => f.group === group && f.kind === kind)) throw new Error(`the ${group} ${kind} file is missing`)
  fs.writeFileSync(path.join(folder, 'SHA256SUMS'), sums.join(''))
  fs.writeFileSync(path.join(folder, 'release.json'), JSON.stringify(release, null, 2) + '\n')
  fs.writeFileSync(path.join(folder, 'index.html'), versionPage(release, staging))
  const assets = path.join(out, 'releases/assets'); fs.mkdirSync(assets, { recursive: true })
  fs.copyFileSync(path.join(root, 'resources/branding/eridion-logo.svg'), path.join(assets, 'eridion-logo.svg'))
  fs.copyFileSync(path.join(root, 'src/client/public/fonts/Jura-VariableFont_wght.ttf'), path.join(assets, 'Jura.ttf'))
  fs.copyFileSync(path.join(root, 'docs/licenses/fonts/Jura-OFL.txt'), path.join(assets, 'Jura-OFL.txt'))
  fs.writeFileSync(path.join(assets, 'style.css'), STYLE)
  const all = fs.readdirSync(path.join(out, 'releases')).filter(n => fs.existsSync(path.join(out, 'releases', n, 'release.json'))).map(n => JSON.parse(fs.readFileSync(path.join(out, 'releases', n, 'release.json'), 'utf8'))).sort((a, b) => a.date < b.date || (a.date === b.date && a.version.localeCompare(b.version, 'en', { numeric: true }) < 0) ? 1 : -1)
  fs.writeFileSync(path.join(out, 'releases/index.html'), page('ERIDION downloads', 'releases/', `${staging ? '<p class="staging">Staging copy for review. This is not a public release.</p>' : ''}<h1>Downloads</h1><ul class="files">${all.map((r, i) => `<li><b>ERIDION ${esc(r.version)}</b> <span class="muted">${esc(r.date)}${i === 0 ? ' · newest' : ''}</span><br>${esc(r.notes[0] || '')}<br><a href="/releases/${esc(r.version)}/">Open</a></li>`).join('')}</ul>${REQUIREMENTS}`))
  if (repository) fs.cpSync(repository, path.join(out, 'updates'), { recursive: true })
  return release
}

if (require.main === module) {
  const opt = (name, needed = true) => { const i = process.argv.indexOf('--' + name); if (i < 0 && needed) throw new Error('--' + name + ' is needed'); return i < 0 ? undefined : process.argv[i + 1] }
  const r = site({ files: path.resolve(opt('files')), notes: path.resolve(opt('notes')), date: opt('date'), out: path.resolve(opt('out')), repository: opt('repository', false), staging: process.argv.includes('--staging') })
  console.log(`ERIDION ${r.version}: ${r.files.length} downloads`)
}
module.exports = { site }
