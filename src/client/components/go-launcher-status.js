import { useEffect, useState } from 'react'

export function journalLabel (v) {
  if (!v) return 'Waiting for journal status'
  if (v.importInProgress || v.sourceState === 'replaying') return 'Loading journal history'
  const labels = { waiting_game: 'Waiting for game to start', waiting: 'Waiting for journal files', permission_error: 'Journal permission denied', source_error: 'Journal directory unavailable', db_error: 'Journal history unavailable', partial: 'Waiting for journal record', parse_warning: 'Journal connected · some records unreadable', stopped: 'Journal monitoring stopped' }
  return labels[v.sourceState] || (v.cached ? 'Cached journal history' : v.sourceState === 'live' ? 'Journal connected' : 'Journal status unavailable')
}
export function providerHealth (v, since) {
  if ((!v.config?.read && !v.config?.upload) || v.config?.paused || v.capability?.gate) return 'disabled'
  // Upload alone does nothing while this build has publication unavailable.
  if (!v.config?.read && v.publicationAvailable === false) return 'disabled'
  if (v.lastError) return 'error'
  return Date.parse(v.lastSuccess) >= since ? 'verified' : 'unverified'
}
// 12 December (final round): the launcher shows the process's startup
// service checks as they answer (go/internal/webapp/service_round.go). It
// reads their status only; it never starts a check or a provider request.
const LABELS = { online: 'online', unavailable: 'unavailable', rate_limited: 'rate limited', authentication_required: 'authentication required', delivery_failed: 'delivery failed', uncertain: 'delivery uncertain', waiting_session: 'waiting for sharing', unverified: 'no uploads yet', deferred: 'deferred', checking: 'checking' }
export function roundSummary (round) {
  if (!round) return 'Checking services'
  const active = (round.services || []).filter(s => s.state !== 'disabled')
  if (round.state !== 'done') return 'Checking services'
  if (active.length === 0) return 'No live services enabled'
  const counts = {}
  for (const s of active) counts[s.state] = (counts[s.state] || 0) + 1
  if (counts.online === active.length) return 'All services online'
  return Object.keys(LABELS).filter(k => counts[k]).map(k => counts[k] + ' ' + LABELS[k]).join(' · ')
}
export default function LauncherServices ({ sendEvent, connected, ready }) {
  const [round, setRound] = useState(null); const [error, setError] = useState('')
  useEffect(() => {
    if (!connected || !ready) return
    let active = true; let timer
    const update = () => sendEvent('getGoServiceRound').then(v => {
      if (!active) return
      setRound(v); setError('')
      const checking = v.state !== 'done' || (v.services || []).some(s => s.state === 'checking')
      const deferred = (v.services || []).some(s => ['deferred', 'unverified', 'waiting_session'].includes(s.state))
      timer = setTimeout(update, checking ? 1000 : deferred ? 5000 : 15000)
    }).catch(() => { if (active) { setError('Service status unavailable'); timer = setTimeout(update, 5000) } })
    update()
    return () => { active = false; clearTimeout(timer) }
  }, [sendEvent, connected, ready])
  if (error && !round) return <span>{error}</span>
  const title = (round?.services || []).filter(s => s.state !== 'disabled').map(s => s.name + ': ' + (LABELS[s.state] || s.state)).join('\n')
  return <span role='status' title={title || undefined}>{roundSummary(round)}</span>
}
