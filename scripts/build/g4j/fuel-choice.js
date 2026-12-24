export const finite = v => typeof v === 'number' && Number.isFinite(v)

// The fuel warnings in priority order.
export const FUEL_KINDS = ['critical', 'jump', 'low']

// choose decides which fuel warning this display shows, one at a time
// (17 December): the critical 10 % reserve first, then insufficient fuel for
// a full jump, then the 25 % reserve. Each type has its own switch and its
// own dismissal per occurrence.
export function chooseFuelWarning (warning, prefs) {
  const n = prefs.notifications
  if (!warning || !n.master) return null
  const reserve = warning.reserve
  const jump = warning.state === 'active' && !!warning.episode && finite(warning.currentRangeLY) && finite(warning.fullRangeLY) && warning.fullRangeLY > 0
  const reserveReady = reserve && finite(reserve.percent) && finite(reserve.mainFuelT) && reserve.capacityT > 0
  if (reserveReady && reserve.criticalEpisode && n.critical && prefs.criticalDismissed !== reserve.criticalEpisode) return 'critical'
  if (jump && n.fuel && prefs.fuelDismissed !== warning.episode) return 'jump'
  if (reserveReady && reserve.lowEpisode && n.low && prefs.lowDismissed !== reserve.lowEpisode) return 'low'
  return null
}

// dismissFuelWarning: dismissing a warning also dismisses the lower-priority
// ones active now, so they do not open one after the other; each type's
// next occurrence shows again.
export function dismissFuelWarning (kind, warning, prefs) {
  const next = { ...prefs }
  const rank = FUEL_KINDS.indexOf(kind)
  if (rank < 0) return next
  if (rank <= 0 && warning.reserve?.criticalEpisode) next.criticalDismissed = warning.reserve.criticalEpisode
  if (rank <= 1 && warning.state === 'active' && warning.episode) next.fuelDismissed = warning.episode
  if (warning.reserve?.lowEpisode) next.lowDismissed = warning.reserve.lowEpisode
  return next
}
