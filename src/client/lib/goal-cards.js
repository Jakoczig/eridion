const fields = r => r?.details?.fields || r?.details || {}
export function goalCards (page) {
  // D0: fresh validated Frontier first, journal second. Totals and metadata
  // fall back field by field; only verified personal Frontier fields may
  // replace the journal contribution, and global data never creates membership.
  const source = (page?.reference || []).filter(f => f.field === 'communityGoals').flatMap(f => [f, ...(f.alternatives || [])]).find(f => f.source === 'frontier')
  const global = source?.value?.global || []
  const ids = new Set((page?.goalMembership?.ids || []).map(String))
  for (const g of global.slice(0, 256)) if (typeof g.id === 'string') ids.add(g.id)
  return [...ids].slice(0, 256).map(id => {
    const records = (page?.current || []).filter(r => r.entity === id)
    const progress = records.find(r => r.title === 'progress_snapshot'); const local = fields(progress)
    const remote = global.find(g => g.id === id); const fresh = remote && !source.stale && source.eligible !== false; const personal = fresh && source.value?.personalParticipationVerified === true
    const prefer = (key, fallback) => fresh && remote[key] != null && remote[key] !== '' ? remote[key] : fallback ?? remote?.[key]
    return { id, title: prefer('title', local.Title) || 'Community Goal', system: prefer('system', local.SystemName), station: prefer('station', local.MarketName), objective: prefer('objective', local.Objective), total: prefer('globalTotal', local.CurrentTotal), target: remote?.targetTotal, expiry: prefer('expiry', local.Expiry), contribution: (personal && remote.playerContribution != null && remote.playerContribution !== '' ? remote.playerContribution : local.PlayerContribution) ?? null, band: local.PlayerPercentileBand ?? null, tier: local.TierReached ?? null, contributors: local.NumContributors ?? null, complete: local.IsComplete, subscribed: page?.goalMembership?.ids?.includes(id) === true, bonus: local.Bonus, reward: fields(records.find(r => r.title === 'reward_received')).Reward, remote: !!remote, stale: source?.stale, fetched: source?.fetchedAt, observed: progress?.at }
  })
}

// The goals that are still running (11 December). A goal is shown only with
// a known deadline in the future and no report that it is complete: a goal
// whose deadline or status is unknown is not assumed to be running, and an
// older Frontier snapshot or journal subscription never brings back one
// that ended. The stored records are unchanged.
export function activeGoalCards (page, now = Date.now()) {
  return goalCards(page).filter(goal => {
    const ends = goalDeadline(goal.expiry)
    return Number.isFinite(ends) && ends > now && goal.complete !== true
  })
}

// Deadlines (19 December): RFC 3339 from the host; a stored Frontier time in
// the form "2026-12-24 12:00:00" is UTC, never left to the browser's guess.
export function goalDeadline (value) {
  if (typeof value !== 'string') return NaN
  const text = value.trim()
  return Date.parse(/^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}$/.test(text) ? text.replace(' ', 'T') + 'Z' : text)
}

// goalSource tells a confirmed absence of active goals (a fresh Frontier
// check) apart from goals not checked yet and from an expired check.
export function goalSource (page) {
  const source = (page?.reference || []).filter(f => f.field === 'communityGoals').flatMap(f => [f, ...(f.alternatives || [])]).find(f => f.source === 'frontier')
  if (!source) return { state: 'none' }
  return { state: source.stale || source.eligible === false ? 'stale' : 'fresh', fetched: source.fetchedAt }
}
