const fs = require('node:fs/promises')
const path = require('node:path')

// Compact first-logged estimates (G4H) in the existing System and
// Biologicals credit displays. Values come from the host's shared model
// (fieldops.Valuate); the page only shows them. A possible bonus is always
// worded as conditional, never as a confirmed payout.
const patches = [
  ['src/client/pages/exploration/system.js',
    "<span className='text-success'>{systemValue.bioValue.toLocaleString()} Cr bio</span>",
    "<span className='text-success'>{systemValue.bioValue.toLocaleString()} Cr bio</span>\n                {systemData?.bioFirstLogged?.firstLoggedBonus > 0 && <span className='text-secondary' title={systemData.bioFirstLogged.basis}> (+{systemData.bioFirstLogged.firstLoggedBonus.toLocaleString()} Cr if first logged)</span>}\n                {systemData?.bioFirstLogged?.confirmedSale > 0 && <span className='text-muted'> · sold {systemData.bioFirstLogged.confirmedSale.toLocaleString()} Cr{systemData.bioFirstLogged.confirmedBonus > 0 ? ' + ' + systemData.bioFirstLogged.confirmedBonus.toLocaleString() + ' Cr bonus' : ''}</span>}"],
  ['src/client/pages/exploration/system.js',
    "<span>{Number.isFinite(species.reward) ? species.reward.toLocaleString() + ' Cr' : '—'}</span>",
    "<span>{Number.isFinite(species.reward) ? species.reward.toLocaleString() + ' Cr' : '—'}</span>\n        {species.firstLogged === 'possible' && Number.isFinite(species.reward) && <small className='text-secondary' title={species.firstLoggedBasis}> +{(species.reward * 4).toLocaleString()} if first logged</small>}"],
  ['src/client/pages/exploration/biologicals.js',
    "              ? <span>{displayReward.toLocaleString()} Cr</span>\n              : <span className='text-muted'>Unknown value</span>}",
    "              ? <span>{displayReward.toLocaleString()} Cr</span>\n              : <span className='text-muted'>Unknown value</span>}\n            {bio.firstLoggedBonus > 0 && <small className='text-secondary' title={bio.firstLoggedBasis}> +{bio.firstLoggedBonus.toLocaleString()} Cr if first logged</small>}"],
  ['src/client/pages/exploration/biologicals.js',
    "          ? <span>{displayReward.toLocaleString()} Cr</span>\n          : <span className='text-muted'>—</span>}",
    "          ? <span>{displayReward.toLocaleString()} Cr</span>\n          : <span className='text-muted'>—</span>}\n        {bio.firstLoggedBonus > 0 && <small className='text-secondary' title={bio.firstLoggedBasis}> +{bio.firstLoggedBonus.toLocaleString()} if first logged</small>}"]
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
