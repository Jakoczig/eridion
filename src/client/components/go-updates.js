import { useCallback, useEffect, useState } from 'react'
import { visibleInterval } from '../lib/visible-interval'
import { mapSize } from './go-atlas'

// Application updates: the first section of Launcher › Settings › General.
// The host does the work and keeps every rule (internal/update). Nothing is
// downloaded or installed unless the player presses that button here.

const WORKING = ['checking', 'downloading', 'installing']

export const versionText = v => (v || '').replace(/\+.*/, '') || 'Development build'

// statusOf is the short word at the section's title.
export function statusOf (state) {
  if (!state.configured) return 'Not set up'
  switch (state.phase) {
    case 'checking': return 'Checking…'
    case 'available': return 'Update available'
    case 'downloading': return 'Downloading…'
    case 'ready': return 'Ready to install'
    case 'installing': return 'Installing…'
  }
  return state.checked && !state.error ? 'Up to date' : ''
}

const RESULTS = {
  installed: r => `ERIDION was updated to ${r.version}.`,
  rolled_back: r => `Version ${r.version} was not kept: ${r.reason} The previous version runs again. Your data was kept; if services were paused, allow them again in External Services.`,
  abandoned: r => `Version ${r.version} was not installed. ${r.reason || ''}`,
  kept: r => `Version ${r.version} had problems starting. ${r.reason || ''}`
}

export function useUpdates (sendEvent, interval = 5000) {
  const [state, setState] = useState(null)
  const load = useCallback(() => sendEvent('getGoUpdates').then(setState).catch(() => {}), [sendEvent])
  const busy = WORKING.includes(state?.phase)
  useEffect(() => { load(); return visibleInterval(load, busy ? 500 : interval) }, [load, busy, interval])
  return [state, setState]
}

// UpdateNotice: one line on the launcher's first page for a new version that
// was not postponed, or for how the last update ended.
export function UpdateNotice ({ sendEvent, onOpen }) {
  const [state] = useUpdates(sendEvent, 15000)
  const offer = state?.offer
  if (state?.result && state.result.outcome !== 'installed') return <p className='go-update-notice' role='status'>The last update did not complete. <button onClick={onOpen}>Details</button></p>
  if (!offer || offer.postponed || !['available', 'ready'].includes(state.phase)) return null
  return <p className='go-update-notice' role='status'>ERIDION {offer.version} is available. <button onClick={onOpen}>View update</button></p>
}

export default function GoUpdates ({ sendEvent }) {
  const [state, setState] = useUpdates(sendEvent)
  const [error, setError] = useState('')
  const [confirm, setConfirm] = useState(false)
  if (!state) return null
  const act = async (name, message = {}) => {
    setError(''); setConfirm(false)
    try { setState(await sendEvent(name, message)) } catch (e) { setError(e.message || 'This did not work. Try again.') }
  }
  const { offer, phase, result } = state
  const status = statusOf(state)
  const percent = offer?.size ? Math.min(100, Math.floor(100 * (state.done || 0) / offer.size)) : 0
  const checkable = phase === 'idle' || phase === 'available' || phase === 'ready'
  return (
    <section className='go-map-section go-updates' aria-label='Updates' data-phase={phase}>
      <div className='go-map-section__head'><h3>Updates</h3>{status && <small>{status}</small>}</div>
      {result && RESULTS[result.outcome] && (
        <div className='go-updates__result' data-outcome={result.outcome} role='status'><p>{RESULTS[result.outcome](result)}</p><button onClick={() => act('dismissGoUpdateResult')}>OK</button></div>
      )}
      <div className='go-map-storage'><span>Installed version</span><strong title={state.version}>{versionText(state.version)}</strong></div>
      {!state.configured
        ? <p>This build has no update source, so it does not look for updates.</p>
        : (
          <>
            {offer && (
              <div className='go-updates__offer'>
                <div className='go-map-storage'><span>New version</span><strong>{offer.version}</strong></div>
                <div className='go-map-storage'><span>Download size</span><strong>{mapSize(offer.size)}</strong></div>
                {offer.released && <div className='go-map-storage'><span>Released</span><strong>{offer.released}</strong></div>}
                {offer.notes?.length > 0 && <><h4>What is new</h4><ul>{offer.notes.map((n, i) => <li key={i}>{n}</li>)}</ul></>}
                {offer.failed && <p role='alert'>This version did not start on this computer before, and the previous version was restored.</p>}
              </div>
            )}
            {phase === 'downloading' && (
              <div className='go-updates__progress'><progress max={100} value={percent} aria-label='Download progress' /><span>{mapSize(state.done || 0)} of {mapSize(offer?.size || 0)}</span></div>
            )}
            {phase === 'installing' && <p role='status'>ERIDION closes, installs the update and starts again. Paired displays reconnect by themselves.</p>}
            {confirm && phase === 'ready' && <p role='alert'>ERIDION will close and start again. Displays lose their connection for a moment. Your settings and data are kept.</p>}
            {state.error && <p role='alert'>{state.error.text}</p>}
            {error && <p role='alert'>{error}</p>}
            <div className='go-updates__actions'>
              {phase === 'available' && (state.installed
                ? <button onClick={() => act('downloadGoUpdate')}>Download update</button>
                : <button onClick={() => act('openGoReleasePage')}>Open download page</button>)}
              {phase === 'ready' && (confirm
                ? <button onClick={() => act('installGoUpdate')}>Close and install now</button>
                : <button onClick={() => { setError(''); setConfirm(true) }}>Install and restart</button>)}
              {confirm && phase === 'ready' && <button onClick={() => setConfirm(false)}>Cancel</button>}
              {!confirm && (phase === 'available' || phase === 'ready') && !offer.postponed && <button onClick={() => act('postponeGoUpdate')}>Not now</button>}
              {(phase === 'checking' || phase === 'downloading') && <button onClick={() => act('cancelGoUpdate')}>Cancel</button>}
              {checkable && !confirm && <button onClick={() => act('checkGoUpdates')}>Check for updates</button>}
            </div>
            {phase === 'available' && !state.installed && <p>This is a portable copy. Replace it with the new version from the ERIDION website; your settings and data are kept.</p>}
            <label className='go-setting-row'><input type='checkbox' checked={state.automatic} onChange={e => act('setGoUpdates', { automatic: e.target.checked })} /> Automatically check for updates on startup</label>
            <p className='go-setting-help'>Only looks for a new version. ERIDION never downloads or installs one without your approval.{state.checked ? ' Last checked ' + new Date(state.checked).toLocaleString() + '.' : ''}</p>
          </>
          )}
    </section>
  )
}
