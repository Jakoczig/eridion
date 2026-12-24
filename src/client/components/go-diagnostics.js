import { useCallback, useEffect, useState } from 'react'
import { visibleInterval } from '../lib/visible-interval'

// Launcher diagnostics (G4H; 13 December: Advanced is a diagnostics and
// troubleshooting page). Owner-only: every call here is a launcher RPC that
// LAN and gameplay displays cannot make. Tests perform one real read per
// service on the host; viewing this page makes no request.

const names = { community: 'EDSM system information', frontier: 'Frontier', inara: 'Inara', edsm: 'EDSM account', 'edsm-reference': 'EDSM public reference', spansh: 'Spansh', edastro: 'EDAstro', eddn: 'EDDN', elitebgs: 'EliteBGS', canonn: 'Canonn', raven: 'Raven Colonial' }
const outcome = {
  success: 'Read works',
  not_configured: 'Not configured',
  disabled: 'Disabled by you',
  missing_consent: 'Read not enabled',
  blocked_policy: 'Blocked by application policy',
  auth_rejected: 'Authentication rejected',
  network_unavailable: 'Network unavailable',
  rate_limited: 'Rate limited',
  provider_error: 'Provider error',
  publication_unavailable: 'Publication switched off',
  upload_only: 'Upload only',
  local_cooldown: 'Waiting between requests'
}
// Reasons separate ERIDION's own spacing from limits the provider set, and
// name transport failures (G4H follow-up).
const reasons = {
  local_spacing: 'waiting between requests',
  provider_backoff: 'provider asked ERIDION to wait',
  provider_http_429: 'provider answered HTTP 429',
  provider_api_429: 'provider reported its API rate limit',
  dns: 'name lookup failed',
  tls: 'secure connection failed',
  connect: 'connection failed',
  connect_timeout: 'connection timed out',
  reply_timeout: 'connected, no reply',
  timeout: 'timed out',
  http_error: 'HTTP error',
  endpoint_retired: 'endpoint retired',
  malformed: 'malformed reply',
  identity_mismatch: 'unexpected identity'
}
// 13 December: each service's upload decisions since ERIDION started.
const decisions = {
  queued: 'queued',
  submitted_accepted: 'accepted',
  submitted_no_new_observations: 'accepted, nothing new',
  submitted_rejected: 'rejected by the service',
  delivery_uncertain: 'delivery uncertain',
  recipient_unreachable: 'service unreachable',
  recipient_server_error: 'service error',
  no_shared_session: 'game session not shared',
  not_fresh: 'too old to send',
  category_not_selected: 'category not selected',
  credentials_missing_or_mismatched: 'credentials missing or for another commander',
  consent_for_other_commander: 'upload consent is for another commander',
  discarded_by_recipient: 'not accepted by the service',
  event_not_supported_by_recipient: 'not supported by the service',
  payload_invalid: 'incomplete event',
  duplicate_suppressed: 'already sent',
  queue_full: 'queue full',
  waiting_for_request_budget: 'waiting for the request limit',
  expired_before_dispatch: 'expired before sending',
  session_ended_before_dispatch: 'session ended before sending',
  held_not_eligible: 'held',
  paused: 'paused',
  account_blocked: 'commander blocked',
  commander_mismatch: 'another commander is selected',
  no_commander: 'no commander',
  unsupported_game_version: 'unsupported game version',
  history_unavailable: 'history unavailable',
  ledger_unavailable: 'publication records unavailable',
  attribution_failed: 'event not attributed',
  blocked_by_application_policy: 'not available yet',
  publication_unavailable: 'uploads switched off'
}
const decisionText = counts => Object.entries(counts || {}).sort((a, b) => b[1] - a[1]).map(([k, n]) => (decisions[k] || k.replaceAll('_', ' ')) + ' ' + n).join(' · ')
const uploadStates = { waiting_session: 'waiting for sharing', sharing: 'sharing' }
const deliveries = { delivered: 'delivered', failed: 'delivery failed', uncertain: 'delivery uncertain' }
const tone = status => status === 'success' ? 'text-success' : ['auth_rejected', 'network_unavailable', 'provider_error'].includes(status) ? 'text-danger' : 'text-muted'
const when = at => at ? new Date(at).toLocaleString() : '—'
const remaining = until => {
  const seconds = Math.max(0, Math.ceil((new Date(until).getTime() - Date.now()) / 1000))
  return seconds >= 60 ? Math.floor(seconds / 60) + ' min ' + (seconds % 60) + ' s' : seconds + ' s'
}
const outcomeText = o => when(o.at) + ' (' + (o.operation ? o.operation + ': ' : '') + o.message + ')'

function capability (s) {
  const parts = []
  if (s.read?.length) parts.push('Read ' + (s.readConsent ? 'on' : 'off'))
  if (s.upload?.length) parts.push('Upload ' + (s.publicationAvailable ? (s.uploadConsent ? 'on' : 'off') : 'unavailable'))
  // 13 December: the same publication and delivery state as the launcher
  // and exports.
  if (s.upload?.length && s.uploadState && s.uploadState !== 'disabled') parts.push(uploadStates[s.uploadState] + ' · ' + (deliveries[s.delivery] || 'no uploads yet'))
  if (s.paused) parts.push('paused')
  if (s.gate) parts.push('not available: ' + s.gate)
  if (s.credentialStored) parts.push('credentials stored')
  Object.keys(s.unavailable || {}).forEach(kind => parts.push(kind + ' unavailable: ' + s.unavailable[kind]))
  if (s.admission) parts.push('uploads: ' + decisionText(s.admission))
  return parts.join(' · ')
}

function JobState ({ job }) {
  if (job.state === 'waiting') {
    const provider = job.reason === 'provider_backoff'
    return <span className='go-diagnostics__job' role='status'>{provider ? 'Waiting: the service asked ERIDION to wait' : 'Waiting between requests'} · {remaining(job.until)} left</span>
  }
  return <span className='go-diagnostics__job' role='status'>{job.state === 'running' ? 'Testing now…' : 'Queued'}</span>
}

function ServiceRow ({ id, detail, test, job, onTest }) {
  return (
    <div className='go-diagnostics__service' role='listitem'>
      <div><strong>{names[id] || id}</strong><small>{detail}</small></div>
      <div>
        {job && <JobState job={job} />}
        {test
          ? <><strong className={tone(test.status)}>{outcome[test.status] || test.status}{test.reason && reasons[test.reason] ? ' — ' + reasons[test.reason] : ''}</strong><span>{test.message}</span>{test.action && <span className='text-muted'>{test.action}</span>}{test.identity && <span className='text-muted'>Identity: {test.identity}</span>}<small>Tested {when(test.at)}{test.operation ? ' · ' + test.operation : ''}{test.latencyMs ? ' · ' + test.latencyMs + ' ms' : ''}{test.retryAt ? ' · retry after ' + when(test.retryAt) : ''}</small></>
          : !job && <span className='text-muted'>Not tested yet</span>}
      </div>
      <div><button disabled={!!job} onClick={() => onTest(id)}>{job ? (job.state === 'running' ? 'Testing…' : 'Queued') : 'Test'}</button></div>
    </div>
  )
}

// 15 December: the Spansh targeting timings, shown only while the host's
// verbose logging is on (the host refuses both calls otherwise). Whole
// milliseconds within the host's limits; a change applies to the next
// targeting operation, and the saved values stay when verbose logging is
// switched off.
const timingGroups = [['holds', 'Key hold durations'], ['delays', 'Delays between inputs'], ['timeouts', 'Confirmation timeouts']]
function TargetTimings ({ sendEvent }) {
  const [state, setState] = useState(null)
  const [draft, setDraft] = useState({})
  const [notice, setNotice] = useState('')
  const [busy, setBusy] = useState(false)
  useEffect(() => {
    let active = true
    sendEvent('getG4FTargetTiming', {}).then(v => { if (active) { setState(v); setDraft(v.values) } }).catch(e => { if (active) setNotice(e.message || 'Timings unavailable') })
    return () => { active = false }
  }, [sendEvent])
  const save = async message => {
    setBusy(true)
    setNotice('')
    try {
      const v = await sendEvent('setG4FTargetTiming', message)
      setState(v)
      setDraft(v.values)
      setNotice(message.restoreDefaults ? 'Defaults restored. They apply to the next targeting.' : 'Saved. The timings apply to the next targeting.')
    } catch (e) {
      setNotice((e.message || 'Not saved') + '. The previous timings stay in effect.')
    } finally { setBusy(false) }
  }
  if (!state) return <section className='go-target-timings' aria-label='Spansh targeting timings'><h4>Spansh targeting timings</h4>{notice && <p role='status'>{notice}</p>}</section>
  const invalid = state.limits.filter(l => { const v = Number(draft[l.name]); return !Number.isInteger(v) || v < l.min || v > l.max })
  return (
    <section className='go-target-timings' aria-label='Spansh targeting timings'>
      <h4>Spansh targeting timings</h4>
      <p className='go-setting-help'>For tuning Route to next stop. All values are milliseconds; a change applies to the next targeting operation.</p>
      {timingGroups.map(([group, title]) => (
        <fieldset key={group} data-timing-group={group}>
          <legend>{title}</legend>
          {state.limits.filter(l => l.group === group).map(l => (
            <label key={l.name} className='go-setting-row'>
              <span>{l.label}</span>
              <input type='number' inputMode='numeric' step='1' min={l.min} max={l.max} name={l.name} value={draft[l.name] ?? ''} aria-invalid={invalid.includes(l)} onChange={e => setDraft({ ...draft, [l.name]: e.target.value === '' ? '' : Number(e.target.value) })} />
              <small>{l.min}–{l.max} ms · default {state.defaults[l.name]}</small>
            </label>
          ))}
        </fieldset>
      ))}
      <div className='go-diagnostics__actions'>
        <button disabled={busy || invalid.length > 0} onClick={() => save({ values: Object.fromEntries(state.limits.map(l => [l.name, Number(draft[l.name])])) })}>Save</button>
        <button disabled={busy} onClick={() => save({ restoreDefaults: true })}>Restore defaults</button>
      </div>
      {invalid.length > 0 && <p role='alert'>Enter whole numbers within the ranges shown: {invalid.map(l => l.label).join(', ')}.</p>}
      {notice && <p role='status'>{notice}</p>}
    </section>
  )
}

export default function GoDiagnostics ({ sendEvent }) {
  const [view, setView] = useState(null)
  const [notice, setNotice] = useState('')
  const [level, setLevel] = useState('warn')
  const refresh = useCallback(async () => {
    try { setView(await sendEvent('getGoDiagnostics')) } catch { setNotice('Diagnostics unavailable') }
  }, [sendEvent])
  useEffect(() => { refresh(); return visibleInterval(refresh, 2000) }, [refresh])
  // A one-second tick keeps waiting countdowns current between polls.
  const [, setTick] = useState(0)
  const waiting = (view?.queue || []).some(job => job.state === 'waiting')
  useEffect(() => {
    if (!waiting) return
    const timer = setInterval(() => setTick(n => n + 1), 1000)
    return () => clearInterval(timer)
  }, [waiting])
  const act = async (name, message, done) => {
    setNotice('')
    try { const result = await sendEvent(name, message); if (done) await done(result); await refresh() } catch (e) { setNotice(e.message || 'Action failed') }
  }
  if (!view) return <section className='go-diagnostics'><p role='status'>{notice || 'Loading…'}</p></section>
  const jobs = Object.fromEntries((view.queue || []).map(job => [job.id, job]))
  const busy = (view.queue || []).length > 0
  // 19 December: the system map's EDSM lookups are tested as EDSM public
  // reference (one permission); no separate "EDSM system information" row.
  const rows = [
    ...view.services.map(s => ({ id: s.id, detail: capability(s), test: s.lastTest, service: s }))]
  const records = (view.recent || []).filter(r => level === 'all' || (level === 'info' ? r.level !== 'debug' : r.level === 'warn' || r.level === 'error')).slice(-150).reverse()
  const copy = async () => act('copyGoDiagnostics', {}, async r => {
    if (r.copied) { setNotice('Diagnostics copied.'); return }
    try { await navigator.clipboard.writeText(r.text); setNotice('Diagnostics copied.') } catch { setNotice('Clipboard unavailable; use Export instead.') }
  })
  const exportLog = async () => act('exportGoDiagnostics', {}, async r => {
    if (r.saved) { setNotice('Saved ' + r.filename + '.'); return }
    const link = document.createElement('a')
    link.href = URL.createObjectURL(new Blob([r.text], { type: 'text/plain' }))
    link.download = r.filename
    link.click()
    setTimeout(() => URL.revokeObjectURL(link.href), 5000)
    setNotice('Downloaded ' + r.filename + '.')
  })
  // 22 December (maintainer): only the switch is shown while verbose logging
  // is off. The tools are hidden, not changed: saved timings, the log itself
  // and running service checks continue as they are.
  const verbose = !!view.logging?.verbose
  const tools = () => (
    <>
      <h3>Diagnostics</h3>
      {!view.publication?.available && <p className='go-diagnostics__notice' role='status'><strong>Uploads are unavailable.</strong> {view.publication?.notice}</p>}
      <div className='go-diagnostics__actions'>
        <button disabled={busy} onClick={() => act('testGoServices', {})}>{busy ? 'Testing services…' : 'Test all services'}</button>
        <button onClick={copy}>Copy diagnostics</button>
        <button onClick={exportLog}>Export sanitized log</button>
        {view.native?.openFolder && <button onClick={() => act('openGoLogFolder', {})}>Open log folder</button>}
      </div>
      <div className='go-diagnostics__services' role='list' aria-label='Service connection tests'>
        {rows.map(r => <ServiceRow key={r.id} id={r.id} detail={[r.detail, r.service?.lastSuccess && 'last success ' + outcomeText(r.service.lastSuccess), r.service?.lastFailure && 'last failure ' + outcomeText(r.service.lastFailure)].filter(Boolean).join(' · ')} test={r.test} job={jobs[r.id]} onTest={id => act('testGoService', { id })} />)}
      </div>
      <details className='go-diagnostics__log'>
        <summary>Diagnostic log ({(view.recent || []).length} recent entries)</summary>
        <label>Show <select value={level} onChange={e => setLevel(e.target.value)}><option value='warn'>Warnings and errors</option><option value='info'>Information and above</option><option value='all'>Everything (verbose)</option></select></label>
        <ol>
          {records.map((r, i) => <li key={r.time + i} className={'go-diagnostics__log-' + r.level}><time>{new Date(r.time).toLocaleTimeString()}</time> <b>{r.level}</b> <code>{r.event}</code> {r.msg}{r.attrs && <small> {Object.entries(r.attrs).map(([k, v]) => k + '=' + (typeof v === 'object' ? JSON.stringify(v) : v)).join(' ')}</small>}</li>)}
          {records.length === 0 && <li className='text-muted'>No entries at this level.</li>}
        </ol>
      </details>
    </>
  )
  return (
    <section className='go-diagnostics' aria-label='Diagnostics'>
      <label className='go-setting-row'><input type='checkbox' checked={verbose} onChange={e => act('setGoVerboseLogging', { enabled: e.target.checked })} /> Verbose logging</label>
      <p className='go-setting-help'>Shows the diagnostic tools and records more detail for troubleshooting. Keys, tokens and passwords are never logged; the log stays on this computer.</p>
      {verbose && <TargetTimings sendEvent={sendEvent} />}
      {view.logging?.writeFailing && <p role='alert'>The log file cannot be written; recent entries are kept in memory only.</p>}
      {notice && <p role='status'>{notice}</p>}
      {verbose && tools()}
    </section>
  )
}
