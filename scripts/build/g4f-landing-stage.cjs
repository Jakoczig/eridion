const fs = require('node:fs/promises')
const path = require('node:path')

function replaceOne (source, from, to) {
  if (source.split(from).length !== 2) throw Error('Pinned LandingPad frontend changed ' + from.split('\n')[0])
  return source.replace(from, to)
}

function patchHeader (source) {
  source = source.replaceAll('\r\n', '\n')
  // 12 December (final round): the button is this display's LandingPad
  // switch, enabled whether or not a grant exists; a dismissed current
  // assignment reopens with it. Notifications and COVAS audio leave the
  // status bar; their settings and implementations stay.
  source = replaceOne(source, 'const { landingPadEnabled, landingPadData, toggleLandingPad, dismissLandingPad } = useLandingPad()', 'const { landingPadEnabled, landingPadAssigned, landingPadTitle, landingPadData, toggleLandingPad, dismissLandingPad } = useLandingPad()')
  source = replaceOne(source, "onClick={toggleLandingPad} className='button--icon' style={{ marginRight: '.5rem' }} data-tooltip='Landing pad overlay'", "onClick={toggleLandingPad} className='button--icon' style={{ marginRight: '.5rem' }} aria-label='Landing pad overlay' aria-pressed={landingPadEnabled} data-landing-pad-assigned={landingPadAssigned ? 'true' : 'false'} data-tooltip={landingPadTitle}")
  source = replaceOne(source, "<i className={`icon daedalus-terminal-planet-lander ${landingPadEnabled ? '' : 'text-muted'}`}", "<i className={`icon daedalus-terminal-planet-lander ${landingPadEnabled ? (landingPadAssigned ? 'text-secondary' : '') : 'text-muted'}`}")
  source = replaceOne(source, "<button tabIndex='1' onClick={toggleNotifications} className='button--icon' style={{ marginRight: '.5rem' }} data-tooltip='Notifications'>", "<button hidden tabIndex='1' onClick={toggleNotifications} className='button--icon' style={{ display: 'none' }} data-tooltip='Notifications'>")
  source = replaceOne(source, "<button tabIndex='1' onClick={toggleAudio} className='button--icon' style={{ marginRight: '.5rem' }} data-tooltip='COVAS audio'>", "<button hidden tabIndex='1' onClick={toggleAudio} className='button--icon' style={{ display: 'none' }} data-tooltip='COVAS audio'>")
  return replaceOne(source, '<LandingPadOverlay data={landingPadData} onDismiss={dismissLandingPad} />', '{landingPadData && <LandingPadOverlay key={landingPadData.grantId} data={landingPadData} onDismiss={dismissLandingPad} />}')
}

function patchOverlay (source) {
  source = source.replaceAll('\r\n', '\n')
  const begin = source.indexOf('function getCarrierSteps (')
  const end = source.indexOf('function getOutpostSteps (', begin)
  if (begin < 0 || end < 0) throw Error('Pinned carrier diagram changed')
  const carrier = source.slice(begin, end)
    .replace('padNumber, colors)', 'padNumber, colors, layout)')
    .replace('const unit = size / FC_BOX_H', "const pads = carrierPads(layout, FC_PADS)\n  const unit = size / (layout === 'squadron-carrier' ? 100 : FC_BOX_H)")
    .replaceAll('FC_PADS.length', 'pads.length')
    .replace('const p = FC_PADS[pi]', 'const p = pads[pi]')
    .replace('padNumber <= 16', 'padNumber <= pads.length')
    .replace('const p = FC_PADS[padNumber - 1]', 'const p = pads[padNumber - 1]')
  if (!carrier.includes('padNumber <= pads.length')) throw Error('Pinned pad numbering changed')
  source = source.slice(0, begin) + carrier + source.slice(end)
  source = replaceOne(source, "const stationType = (displayData.stationType || '').toLowerCase()", "const stationType = displayData.layout === 'starport' ? 'coriolis' : ''")
  source = replaceOne(source, `    let steps
    if (STARPORT_TYPES.has(stationType)) {
      steps = getStarportSteps(ctx, cx, cy, drawSize / 2, displayData.pad, colors)
    } else if (CARRIER_TYPES.has(stationType)) {
      steps = getCarrierSteps(ctx, cx, cy, drawSize, displayData.pad, colors)
    } else if (SETTLEMENT_TYPES.has(stationType)) {
      steps = getSettlementSteps(ctx, cx, cy, drawSize, displayData.pad, displayData.economy, colors)
    } else {
      steps = getOutpostSteps(ctx, cx, cy, drawSize, displayData.pad, colors)
    }`, `    const steps = STARPORT_TYPES.has(stationType)
      ? getStarportSteps(ctx, cx, cy, drawSize / 2, displayData.pad, colors)
      : getCarrierSteps(ctx, cx, cy, drawSize, displayData.pad, colors, displayData.layout)`)
  source = replaceOne(source, '    beginExit(() => onDismiss())', "    if (displayData.layout === 'unknown') onDismiss()\n    else beginExit(() => onDismiss())")
  source = replaceOne(source, "className='landing-pad-overlay'\n      onClick={handleDismiss}", "className='landing-pad-overlay'\n      role='dialog'\n      aria-label='Assigned landing pad'\n      data-landing-pad-layout={displayData.layout}\n      onClick={handleDismiss}")
  source = replaceOne(source, 'PAD {displayData.pad}', "PAD {displayData.pad || 'UNKNOWN'}")
  source = replaceOne(source, '        <canvas\n          ref={canvasRef}', "        {displayData.layout === 'unknown' ? <p role='status'>Docking layout unknown</p> : <canvas\n          ref={canvasRef}")
  source = replaceOne(source, "maxHeight: '600px'\n          }}\n        />", "maxHeight: '600px'\n          }}\n        />}")
  source = replaceOne(source, "<p className='text-muted' style={{ fontSize: '.9rem', marginTop: '1rem', opacity: 0.5 }}>\n          Click anywhere to dismiss\n        </p>", "<button type='button' style={{ marginTop: '1rem' }} onClick={event => { event.stopPropagation(); handleDismiss() }}>Dismiss</button>")
  return "import { carrierPads } from 'lib/g4f-carrier-pads'\n" + source
}

async function stageLandingPad (client) {
  const from = path.join(__dirname, 'g4f')
  await fs.copyFile(path.join(from, 'use-landing-pad.js'), path.join(client, 'lib/use-landing-pad.js'))
  await fs.copyFile(path.join(from, 'carrier-pads.js'), path.join(client, 'lib/g4f-carrier-pads.js'))
  const header = path.join(client, 'components/header.js')
  await fs.writeFile(header, patchHeader(await fs.readFile(header, 'utf8')))
  const overlay = path.join(client, 'components/landing-pad-overlay.js')
  await fs.writeFile(overlay, patchOverlay(await fs.readFile(overlay, 'utf8')))
}

module.exports = { stageLandingPad, patchHeader, patchOverlay }
