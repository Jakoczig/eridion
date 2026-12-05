const fs = require('node:fs/promises')
const path = require('node:path')

// G4I physical-test corrections to the canonical staged frontend.

// Compact Biologicals cards: a small thumbnail, the name and terrain on
// readable lines, and value and status kept on one line each. The DAEDALUS
// colours, borders and section headings are unchanged.
const bioCardStyle = `
/* G4I: compact Biologicals cards with readable lines */
.bio-list__entry:not(.bio-list__entry--active):not(.bio-list__entry--hidden) { padding: .45rem .75rem; gap: .75rem; }
.bio-list__thumb { width: 6.4rem; height: 6.4rem; }
.bio-list__row-info { flex: 1 1 auto; min-width: 0; line-height: 1.3; }
.bio-list__row-info .bio-list__species-name { display: block; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.bio-list__row-terrain { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.bio-list__row-value { flex: 0 0 auto; white-space: nowrap; text-align: right; }
.bio-list__row-status { flex: 0 0 7rem; white-space: normal; line-height: 1.2; text-align: right; }
`

async function stageBioCards (original) {
  const css = path.join(original, 'src/client/css/panels/exploration-panel.css')
  const source = (await fs.readFile(css, 'utf8')).replaceAll('\r\n', '\n')
  if (!source.includes('.bio-list__thumb {') || !source.includes('.bio-list__row-value')) throw Error('Pinned Biologicals card styles changed')
  await fs.writeFile(css, source + bioCardStyle)
}

// The terminal Settings dialog offers Theme only (G4I). In the canonical Go
// host the Sounds, Exploration and Integrations panels have no backend
// (getPreferences answers an empty object and setPreferences is not
// served); provider settings live in the launcher. Theme preferences stay
// in this display's local storage, as before. No setting reaches a LAN
// display through this dialog.
const settingsPatches = [
  ['src/client/lib/navigation-items.js', `    {
      name: 'Theme',
      icon: 'color-picker'
    },
    {
      name: 'Sounds',
      icon: 'sound'
    },
    {
      name: 'Exploration',
      icon: 'scan'
    },
    {
      name: 'Integrations',
      icon: 'route'
    }
  ]`, `    {
      name: 'Theme',
      icon: 'color-picker'
    }
  ]`],
  ['src/client/components/settings.js', `        {activeSettingsPanel === 'Sounds' && <SoundSettings visible={visible} />}
        {activeSettingsPanel === 'Exploration' && <ExplorationSettings visible={visible} />}
        {activeSettingsPanel === 'Integrations' && <IntegrationsSettings visible={visible} />}
`, ''],
  ['src/client/components/settings.js', `          <button className='float-right' onClick={toggleVisible}>
            Close`, `          <span className='text-muted' style={{ lineHeight: '2.5rem' }}>Provider settings are in the ERIDION launcher on the host computer.</span>
          <button className='float-right' onClick={toggleVisible}>
            Close`]
]

async function stageSettings (original) {
  for (const [file, anchor, replacement] of settingsPatches) {
    const target = path.join(original, file)
    const source = (await fs.readFile(target, 'utf8')).replaceAll('\r\n', '\n')
    if (source.split(anchor).length !== 2) throw Error('Pinned settings anchor changed: ' + file)
    await fs.writeFile(target, source.replace(anchor, replacement))
  }
}

// The Controls section leaves the terminal's primary navigation (G4I). Its
// pages stay valid destinations, so bookmarks and direct links keep working
// (the button pane is an authorized canonical route). The Ship › Status
// switches for ship lights and night vision run through the host's native
// game control and keep showing the game's Status flags.
async function stageControls (original) {
  const client = path.join(original, 'src/client')
  const nav = path.join(client, 'components/primary-navigation.js')
  const navSource = (await fs.readFile(nav, 'utf8')).replaceAll('\r\n', '\n')
  const entry = "  { name: 'Media', abbr: 'Media', path: '/media' },\n  { name: 'Controls', abbr: 'Ctrl', path: '/controls' }\n"
  if (navSource.split(entry).length !== 2) throw Error('Pinned primary navigation changed')
  await fs.writeFile(nav, navSource.replace(entry, "  { name: 'Media', abbr: 'Media', path: '/media' }\n"))
  await fs.copyFile(path.join(__dirname, 'g4i/native-toggles.js'), path.join(client, 'components/g4i-native-toggles.js'))
  const instrumentation = path.join(client, 'components/panels/ship/ship-status/ship-instrumentation.js')
  let source = (await fs.readFile(instrumentation, 'utf8')).replaceAll('\r\n', '\n')
  const switches = '<table className={`ship-panel__switches table--layout ' + '$' + "{!ship.onBoard ? 'text-muted' : ''}`}>"
  const anchors = [
    ["import { useEffect, useRef } from 'react'\n", "import { useEffect, useRef } from 'react'\nimport { useNativeShipToggles } from 'components/g4i-native-toggles'\n"],
    ['  const scaledContent = useRef()\n', '  const scaledContent = useRef()\n  const native = useNativeShipToggles()\n'],
    [switches, switches.slice(0, -1) + " style={{ pointerEvents: 'auto' }}>"],
    ["                    onChange={() => toggleSwitch('lights')}\n                    disabled\n", "                    onChange={() => native.run('shipLights.toggle')}\n                    disabled={!native.can('shipLights.toggle')}\n"],
    ["                    onChange={() => toggleSwitch('nightVision')}\n                    disabled\n", "                    onChange={() => native.run('nightVision.toggle')}\n                    disabled={!native.can('nightVision.toggle')}\n"],
    ['          </tbody>\n        </table>\n\n        <table className={`ship-panel__ship-stats visible-medium', "          </tbody>\n        </table>\n        {native.message && <p className='text-primary text-center' role='status' style={{ margin: '.5rem 0 0' }}>{native.message}</p>}\n\n        <table className={`ship-panel__ship-stats visible-medium"]
  ]
  for (const [anchor, replacement] of anchors) {
    if (source.split(anchor).length !== 2) throw Error('Pinned ship instrumentation anchor changed: ' + anchor.slice(0, 40))
    source = source.replace(anchor, replacement)
  }
  await fs.writeFile(instrumentation, source)
}

// Biological evidence levels (G4I): a signal count says organisms are
// present (FSS or DSS), a genus comes from the commander's own Detailed
// Surface Scan, a species only from the genetic sampler. A predicted species
// in a DSS-confirmed genus reads "Genus confirmed"; provider data never
// changes these labels.
const evidencePatches = [
  ['src/client/pages/exploration/system.js',
    "<span className={species.isConfirmed ? '' : 'text-muted'}>{species.isScanned ? 'Analysed' : species.isConfirmed ? (Number.isFinite(species.samples) ? species.samples + ' / 3' : 'Observed') : species.evidenceState === 'possible' ? 'Plausible' : 'Uncertain'}</span>",
    "<span className={species.isConfirmed ? '' : 'text-muted'} title={species.isConfirmed ? 'Species confirmed by your genetic sampler' : species.genusConfirmed ? 'Genus confirmed by your Detailed Surface Scan; the species is predicted from the body conditions' : 'Predicted from the body conditions; not observed'}>{species.isScanned ? 'Analysed' : species.isConfirmed ? (Number.isFinite(species.samples) ? species.samples + ' / 3' : 'Observed') : species.genusConfirmed ? 'Genus confirmed' : species.evidenceState === 'possible' ? 'Plausible' : 'Uncertain'}</span>"],
  ['src/client/pages/exploration/biologicals.js',
    "{!isScanned && bio.probability == null && <span className='text-muted'>Predicted</span>}",
    "{!isScanned && bio.probability == null && <span className='text-muted' title={bio.genusConfirmed ? 'Genus confirmed by your Detailed Surface Scan; the species is predicted' : 'Predicted from the body conditions; not observed'}>{bio.genusConfirmed ? 'Genus confirmed' : 'Predicted'}</span>}"]
]

async function stageEvidence (original) {
  for (const [file, anchor, replacement] of evidencePatches) {
    const target = path.join(original, file)
    const source = (await fs.readFile(target, 'utf8')).replaceAll('\r\n', '\n')
    if (source.split(anchor).length !== 2) throw Error('Pinned biological evidence anchor changed: ' + file)
    await fs.writeFile(target, source.replace(anchor, replacement))
  }
}

async function stageG4I (original) {
  await stageEvidence(original)
  await stageBioCards(original)
  await stageSettings(original)
  await stageControls(original)
}

module.exports = { stageG4I, bioCardStyle, settingsPatches, evidencePatches }
