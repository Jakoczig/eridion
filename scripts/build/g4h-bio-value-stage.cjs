const fs = require('node:fs/promises')
const path = require('node:path')

// Compact first-logged estimates (G4H, G4I) in the existing System and
// Biologicals credit displays. Values come from the host's shared model
// (fieldops.Valuate); the page only shows them. G4I format: the base value,
// then the possible extra in the secondary colour ("19,010,800 Cr
// +76,043,200"), with the evidence in a tooltip. A plausible (predicted)
// species is worded as conditional on its presence; it is never summed.
const tip = (row) => `(${row}.firstLoggedPlausible ? 'If this plausible species is present: ' : '') + 'Possible extra if first logged (5× base in total). ' + (${row}.firstLoggedBasis ?? '')`
const patches = [
  ['src/client/pages/exploration/system.js',
    "<span className='text-success'>{systemValue.bioValue.toLocaleString()} Cr bio</span>",
    "<span className='text-success'>{systemValue.bioValue.toLocaleString()} Cr bio</span>\n                {systemData?.bioFirstLogged?.firstLoggedBonus > 0 && <span className='text-secondary' title={'Witnessed organisms: possible extra if first logged (5× base in total). ' + (systemData.bioFirstLogged.basis ?? '')}> +{systemData.bioFirstLogged.firstLoggedBonus.toLocaleString()}</span>}\n                {systemData?.bioFirstLogged?.confirmedSale > 0 && <span className='text-muted' title='Vista Genomics sale receipts'> · sold {systemData.bioFirstLogged.confirmedSale.toLocaleString()} Cr{systemData.bioFirstLogged.confirmedBonus > 0 ? ' +' + systemData.bioFirstLogged.confirmedBonus.toLocaleString() : ''}</span>}"],
  ['src/client/pages/exploration/system.js',
    "<span>{Number.isFinite(species.reward) ? species.reward.toLocaleString() + ' Cr' : '—'}</span>",
    "<span>{Number.isFinite(species.reward) ? species.reward.toLocaleString() + ' Cr' : '—'}</span>\n        {species.firstLoggedBonus > 0 && <small className='text-secondary' title={" + tip('species') + "}> +{species.firstLoggedBonus.toLocaleString()}</small>}"],
  ['src/client/pages/exploration/biologicals.js',
    "              ? <span>{displayReward.toLocaleString()} Cr</span>\n              : <span className='text-muted'>Unknown value</span>}",
    "              ? <span>{displayReward.toLocaleString()} Cr</span>\n              : <span className='text-muted'>Unknown value</span>}\n            {bio.firstLoggedBonus > 0 && <small className='text-secondary' title={" + tip('bio') + "}> +{bio.firstLoggedBonus.toLocaleString()}</small>}"],
  ['src/client/pages/exploration/biologicals.js',
    "          ? <span>{displayReward.toLocaleString()} Cr</span>\n          : <span className='text-muted'>—</span>}",
    "          ? <span>{displayReward.toLocaleString()} Cr</span>\n          : <span className='text-muted'>—</span>}\n        {bio.firstLoggedBonus > 0 && <small className='text-secondary' title={" + tip('bio') + "}> +{bio.firstLoggedBonus.toLocaleString()}</small>}"]
]

async function stageBioValue (original) {
  for (const [file, anchor, replacement] of patches) {
    const target = path.join(original, file)
    const source = await fs.readFile(target, 'utf8')
    if (source.split(anchor).length !== 2) throw Error('Pinned value anchor changed: ' + file)
    await fs.writeFile(target, source.replace(anchor, replacement))
  }
}

module.exports = { patches, stageBioValue }
