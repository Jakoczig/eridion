import { useCallback, useEffect, useState } from 'react'
import { visibleInterval } from '../lib/visible-interval'

// Launcher diagnostic workspace (G4H). Owner-only: every call here is a
// launcher RPC that LAN and gameplay displays cannot make. Tests perform one
// real read per service on the host; viewing this page makes no request.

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
  publication_unavailable: 'Publication unavailable in this build'
}
const tone = status => status === 'success' ? 'text-success' : ['auth_rejected', 'network_unavailable', 'provider_error'].includes(status) ? 'text-danger' : 'text-muted'
const when = at => at ? new Date(at).toLocaleString() : '—'

function capability (s) {
  const parts = []
  if (s.read?.length) parts.push('Read ' + (s.readConsent ? 'on' : 'off'))
  if (s.upload?.length) parts.push('Upload ' + (s.publicationAvailable ? (s.uploadConsent ? 'on' : 'off') : 'unavailable'))
  if (s.paused) parts.push('paused')
  if (s.gate) parts.push('gated: ' + s.gate)
  if (s.credentialStored) parts.push('credentials stored')
  return parts.join(' · ')
}

function ServiceRow ({ id, detail, test, running, onTest }) {
  return (
    <div className='go-diagnostics__service' role='listitem'>
      <div><strong>{names[id] || id}</strong><small>{detail}</small></div>
      <div>
        {test
          ? <><strong className={tone(test.status)}>{outcome[test.status] || test.status}</strong><span>{test.message}</span>{test.action && <span className='text-muted'>{test.action}</span>}{test.identity && <span className='text-muted'>Identity: {test.identity}</span>}<small>Tested {when(test.at)}{test.latencyMs ? ' · ' + test.latencyMs + ' ms' : ''}</small></>
          : <span className='text-muted'>Not tested yet</span>}
      </div>
      <div><button disabled={running} onClick={() => onTest(id)}>{running ? 'Testing…' : 'Test'}</button></div>
    </div>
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
  const act = async (name, message, done) => {
    setNotice('')
    try { const result = await sendEvent(name, message); if (done) await done(result); await refresh() } catch (e) { setNotice(e.message || 'Action failed') }
  }
  if (!view) return <section className='go-diagnostics'><h3>Diagnostics</h3><p role='status'>{notice || 'Loading diagnostics…'}</p></section>
  const running = new Set(view.running || [])
  const rows = [...(view.community ? [{ id: 'community', detail: view.community.enabled ? 'Community system information on' : 'Community system information off', test: view.community.lastTest }] : []),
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
  return (
    <section className='go-diagnostics' aria-label='Diagnostics'>
      <h3>Diagnostics</h3>
      {!view.publication?.available && <p className='go-diagnostics__notice' role='status'><strong>Uploads are off in this test build.</strong> {view.publication.notice} Inara, EDSM, EDDN and EDAstro uploads will not run even with Write enabled; reads still work.</p>}
      <div className='go-diagnostics__actions'>
        <button disabled={running.size > 0} onClick={() => act('testGoServices', {})}>{running.size > 0 ? 'Testing services…' : 'Test all services'}</button>
        <button onClick={copy}>Copy diagnostics</button>
        <button onClick={exportLog}>Export sanitized log</button>
        {view.native?.openFolder && <button onClick={() => act('openGoLogFolder', {})}>Open log folder</button>}
      </div>
      <label className='go-setting-row'><input type='checkbox' checked={!!view.logging?.verbose} onChange={e => act('setGoVerboseLogging', { enabled: e.target.checked })} /> Verbose logging</label>
      <p className='go-setting-help'>Off (recommended): warnings, errors and major events are logged. On: also records journal, provider, cache, route, LAN and BioScan decisions for troubleshooting. Keys, tokens and passwords are never logged. The log stays on this computer{view.logging?.directory ? ' in ' + view.logging.directory : ''} and is limited to {Math.round((view.logging?.maxBytes || 0) / 1048576)} MiB.</p>
      {view.logging?.writeFailing && <p role='alert'>The log file cannot be written; recent entries are kept in memory only.</p>}
      {notice && <p role='status'>{notice}</p>}
      <div className='go-diagnostics__services' role='list' aria-label='Service connection tests'>
        {rows.map(r => <ServiceRow key={r.id} id={r.id} detail={[r.detail, r.service?.lastSuccess && 'last success ' + when(r.service.lastSuccess.at), r.service?.lastFailure && 'last failure ' + when(r.service.lastFailure.at) + ' (' + r.service.lastFailure.message + ')'].filter(Boolean).join(' · ')} test={r.test} running={running.has(r.id)} onTest={id => act('testGoService', { id })} />)}
      </div>
      <details className='go-diagnostics__log'>
        <summary>Diagnostic log ({(view.recent || []).length} recent entries)</summary>
        <label>Show <select value={level} onChange={e => setLevel(e.target.value)}><option value='warn'>Warnings and errors</option><option value='info'>Information and above</option><option value='all'>Everything (verbose)</option></select></label>
        <ol>
          {records.map((r, i) => <li key={r.time + i} className={'go-diagnostics__log-' + r.level}><time>{new Date(r.time).toLocaleTimeString()}</time> <b>{r.level}</b> <code>{r.event}</code> {r.msg}{r.attrs && <small> {Object.entries(r.attrs).map(([k, v]) => k + '=' + (typeof v === 'object' ? JSON.stringify(v) : v)).join(' ')}</small>}</li>)}
          {records.length === 0 && <li className='text-muted'>No entries at this level.</li>}
        </ol>
      </details>
    </section>
  )
}
