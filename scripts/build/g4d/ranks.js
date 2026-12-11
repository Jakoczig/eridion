// Rank names by journal rank number. Source: Frontier, Elite Dangerous Player
// Journal manual v38, appendix 15.1 "Ranks" (docs/api-reference/journal).
// A number the manual does not name is shown as a number, never guessed.
const names = {
  combat: ['Harmless', 'Mostly Harmless', 'Novice', 'Competent', 'Expert', 'Master', 'Dangerous', 'Deadly', 'Elite'],
  // The manual spells rank 1 "Mostly Pennliess", a typing error.
  trade: ['Penniless', 'Mostly Penniless', 'Peddler', 'Dealer', 'Merchant', 'Broker', 'Entrepreneur', 'Tycoon', 'Elite'],
  explore: ['Aimless', 'Mostly Aimless', 'Scout', 'Surveyor', 'Explorer', 'Pathfinder', 'Ranger', 'Pioneer', 'Elite'],
  exobiologist: ['Directionless', 'Mostly Directionless', 'Compiler', 'Collector', 'Cataloguer', 'Taxonomist', 'Ecologist', 'Geneticist', 'Elite'],
  soldier: ['Defenceless', 'Mostly Defenceless', 'Rookie', 'Soldier', 'Gunslinger', 'Warrior', 'Gladiator', 'Deadeye', 'Elite'],
  cqc: ['Helpless', 'Mostly Helpless', 'Amateur', 'Semi Professional', 'Professional', 'Champion', 'Hero', 'Legend', 'Elite'],
  federation: ['None', 'Recruit', 'Cadet', 'Midshipman', 'Petty Officer', 'Chief Petty Officer', 'Warrant Officer', 'Ensign', 'Lieutenant', 'Lt. Commander', 'Post Commander', 'Post Captain', 'Rear Admiral', 'Vice Admiral', 'Admiral'],
  empire: ['None', 'Outsider', 'Serf', 'Master', 'Squire', 'Knight', 'Lord', 'Baron', 'Viscount', 'Count', 'Earl', 'Marquis', 'Duke', 'Prince', 'King']
}

export const pilotCategories = [
  ['combat', 'Combat', 'shield'], ['trade', 'Trade', 'credits'], ['explore', 'Exploration', 'planet-ringed'],
  ['exobiologist', 'Exobiology', 'plant'], ['soldier', 'Mercenary', 'system-authority'], ['cqc', 'CQC', 'scan']
]

export function rankLevel (value) {
  const n = typeof value === 'string' && /^\d{1,3}$/.test(value) ? Number(value) : value
  return Number.isInteger(n) && n >= 0 ? n : null
}

export function rankName (category, value) {
  const level = rankLevel(value)
  if (level == null) return null
  return names[category]?.[level] ?? 'Rank ' + level
}

export function percent (value) {
  const n = typeof value === 'string' && value.trim() !== '' ? Number(value) : value
  return typeof n === 'number' && Number.isFinite(n) ? Math.max(0, Math.min(100, Math.round(n))) : null
}
