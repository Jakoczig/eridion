// Ship › Status: the words beside the current jump range (1.0.2). The host
// calculates every number; an active charge is already included in
// currentJumpRange, so nothing is multiplied here.
const INJECTIONS = ['basic', 'standard', 'premium']
const STARS = { neutron: 'a neutron star', white_dwarf: 'a white dwarf' }

const charged = ship => ship.currentJumpRange != null && ship.jumpChargeMultiplier > 1

// The multiplier the shown range includes, or nothing.
export function jumpChargeLabel (ship) {
  return charged(ship) ? '×' + ship.jumpChargeMultiplier : ''
}

export function jumpRangeTitle (ship) {
  if (ship.currentJumpRange == null) return ship.currentJumpRangeNote || 'Unavailable'
  if (charged(ship)) {
    const by = INJECTIONS.includes(ship.jumpCharge)
      ? `with a ${ship.jumpCharge} FSD injection (${jumpChargeLabel(ship)})`
      : `supercharged ${jumpChargeLabel(ship)} at ${STARS[ship.jumpCharge] || 'a jet cone'}`
    const ordinary = ship.ordinaryJumpRange == null ? '' : `. Without the charge ${ship.ordinaryJumpRange.toFixed(2)} Ly`
    return 'Range of the next jump with this fuel and cargo, ' + by + ordinary
  }
  const ordinary = 'Current range with this fuel and cargo, without supercharge'
  return ship.jumpCharge === 'unknown' ? ordinary + '. The charge of the frame shift drive is unknown' : ordinary
}
