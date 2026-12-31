// Pad number order from the original fleet carrier diagram and the
// LandingPad v2.6.0 layout reference pinned in the G4F provenance record.
export function carrierPads (layout, fleetPads) {
  if (layout === 'fleet-carrier') return fleetPads
  const standard = [...fleetPads.slice(0, 13), fleetPads[15], fleetPads[13], fleetPads[14]]
  if (layout === 'colonisation-ship') return standard
  if (layout !== 'squadron-carrier') return []
  return [26, -26].flatMap(offset => standard.map(pad => ({ ...pad, x: pad.x + offset })))
}
