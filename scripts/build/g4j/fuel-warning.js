import { useEffect, useState } from 'react'
import { eventListener, sendEvent, useSocket } from 'lib/socket'
import { updatePrefs } from 'lib/g4j-display-prefs'
import { useDisplayPrefs, warningIcon } from 'components/g4j-display-settings'
import { chooseFuelWarning, dismissFuelWarning, finite } from 'lib/g4j-fuel-choice'

// 16 December: Insufficient fuel for a full jump. The host evaluates the
// condition from live telemetry and gives each occurrence an identifier;
// this display shows it while the condition lasts, unless its notifications
// (the status bar button) or this notification type are off, or it was
// dismissed for this occurrence. A dismissal is kept per display (also
// across reconnects and reloads) until the condition clears and returns.
// Advisory only. LandingPad has priority: the warning waits while the
// assigned pad is shown, and while the Settings dialog is open.

export function useFuelWarning () {
  const { connected } = useSocket()
  const [warning, setWarning] = useState(null)
  useEffect(() => {
    if (!connected) {
      setWarning(null)
      return
    }
    let active = true
    let revision = 0
    const stop = eventListener('goFuelWarningChanged', value => {
      revision++
      setWarning(value || null)
    })
    const refresh = () => {
      const request = ++revision
      sendEvent('getGoFuelWarning', {}, 5000).then(value => {
        if (active && request === revision) setWarning(value || null)
      }).catch(() => {})
    }
    const stopAccount = eventListener('accountEpoch', () => {
      setWarning(null)
      refresh()
    })
    refresh()
    return () => { active = false; stop(); stopAccount() }
  }, [connected])
  return connected ? warning : null
}

const ly = v => v.toFixed(2)
const tonnes = v => v.toFixed(2)

export default function FuelWarning ({ blocked = false }) {
  const prefs = useDisplayPrefs()
  const warning = useFuelWarning()
  const [top, setTop] = useState(0)
  const kind = chooseFuelWarning(warning, prefs)
  const visible = !!kind && !blocked
  // The warning covers the page content only; the header and its
  // navigation stay visible and usable.
  useEffect(() => {
    if (!visible) return
    // The terminal zooms the document (CSS zoom on <html>): the header's
    // measured edge is in zoomed pixels, the layer's offset is not.
    const measure = () => {
      const zoom = Number(window.getComputedStyle(document.documentElement).zoom) || 1
      setTop(Math.max(0, Math.ceil((document.querySelector('header')?.getBoundingClientRect().bottom || 0) / zoom)))
    }
    measure()
    window.addEventListener('resize', measure)
    return () => window.removeEventListener('resize', measure)
  }, [visible])
  // A hidden marker of this display's evaluation (for diagnostics and tests).
  if (!visible) return <span hidden data-fuel-warning-state={warning?.state || 'none'} data-fuel-warning-reason={blocked && kind ? 'blocked' : !prefs.notifications.master ? 'master-off' : 'none'} />
  // Dismissing a warning also dismisses the lower-priority ones active now,
  // so they do not open one after the other; a later occurrence shows.
  const dismiss = () => updatePrefs(p => dismissFuelWarning(kind, warning, p))
  return (
    <div className='g4j-fuel-layer' style={{ top: top + 'px' }}>
      {kind === 'jump' ? <JumpWarning warning={warning} dismiss={dismiss} /> : <ReserveWarning warning={warning} critical={kind === 'critical'} prefs={prefs} dismiss={dismiss} />}
    </div>
  )
}

function JumpWarning ({ warning, dismiss }) {
  const current = warning.currentRangeLY
  const full = warning.fullRangeLY
  const share = Math.max(0, Math.min(100, (current / full) * 100))
  return (
    <section className='g4j-fuel' role='alertdialog' aria-modal='false' aria-labelledby='g4j-fuel-title' aria-describedby='g4j-fuel-hint' data-fuel-kind='jump' data-fuel-episode={warning.episode}>
      <div className='g4j-fuel__kicker'>{warningIcon}Fuel warning</div>
      <h1 id='g4j-fuel-title'>Insufficient fuel</h1>
      <div className='g4j-fuel__comparison'>
        <div className='g4j-fuel__available'>
          <small>Available jump range</small>
          <strong data-fuel-current={current}>{ly(current)} <span>LY</span></strong>
        </div>
        <div className='g4j-fuel__reference'>
          <small>Range with sufficient fuel</small>
          <strong data-fuel-full={full}>{ly(full)} <span>LY</span></strong>
        </div>
      </div>
      <div className='g4j-fuel__graphic' role='img' aria-label={'Available jump range ' + ly(current) + ' of ' + ly(full) + ' light years with sufficient fuel'}>
        <div className='g4j-fuel__scale'><span data-fuel-share={share.toFixed(1)} style={{ width: share + '%' }} /></div>
        <div className='g4j-fuel__labels'><span>0 LY</span><span>{ly(full)} LY</span></div>
      </div>
      {finite(warning.mainFuelT) && finite(warning.requiredFuelT) && (
        <div className='g4j-fuel__data'>
          <span>Main tank / required for full jump</span>
          <strong data-fuel-tonnes>{tonnes(warning.mainFuelT)} / {tonnes(warning.requiredFuelT)} t</strong>
        </div>
      )}
      <p id='g4j-fuel-hint' className='g4j-fuel__hint'>Refuel to restore full jump capability.</p>
      {warning.withoutCharge && <p className='g4j-fuel__extra'>Both ranges are without the active FSD charge.</p>}
      <button type='button' className='g4j-fuel__dismiss' onClick={dismiss}>Dismiss</button>
    </section>
  )
}

// The fuel reserve warnings (approved prototype of 17 December): the main
// tank's remaining share of its capacity, on a gauge with the 10 % and
// 25 % marks.
function ReserveWarning ({ warning, critical, prefs, dismiss }) {
  const r = warning.reserve
  const percent = Math.max(0, Math.min(100, r.percent))
  const episode = critical ? r.criticalEpisode : r.lowEpisode
  const jumpToo = warning.state === 'active' && prefs.notifications.fuel
  return (
    <section className={'g4j-fuel g4j-fuel--reserve' + (critical ? ' g4j-fuel--critical' : '')} role='alertdialog' aria-modal='false' aria-labelledby='g4j-fuel-title' aria-describedby='g4j-fuel-hint' data-fuel-kind={critical ? 'critical' : 'low'} data-fuel-episode={episode}>
      <div className='g4j-fuel__kicker'>{warningIcon}Fuel warning</div>
      <h1 id='g4j-fuel-title'>{critical ? 'Critical fuel' : 'Low fuel reserves'}</h1>
      <div className='g4j-fuel__percent' data-fuel-percent={r.percent}>{Math.round(percent)}<span>%</span></div>
      <div className='g4j-fuel__subtitle'>Main tank remaining</div>
      <div className='g4j-fuel__gauge' role='img' aria-label={'Main tank at ' + Math.round(percent) + ' percent of its capacity'}>
        <div className='g4j-fuel__tank'>
          <span style={{ width: percent + '%' }} />
          <i className='g4j-fuel__mark g4j-fuel__mark--critical' style={{ left: '10%' }} />
          <i className='g4j-fuel__mark' style={{ left: '25%' }} />
        </div>
        <div className='g4j-fuel__ticks'>
          <span>0</span><span className='g4j-fuel__tick--critical' style={{ left: '10%' }}>10%</span><span style={{ left: '25%' }}>25%</span><span>100%</span>
        </div>
      </div>
      <div className='g4j-fuel__data'>
        <span>Main tank / capacity</span>
        <strong data-fuel-tonnes>{tonnes(r.mainFuelT)} / {tonnes(r.capacityT)} t</strong>
      </div>
      {jumpToo && <p className='g4j-fuel__extra'>Insufficient fuel for a full jump.</p>}
      <p id='g4j-fuel-hint' className='g4j-fuel__hint'>{critical ? 'Refuel as soon as possible.' : 'Refuel at the next opportunity.'}</p>
      <button type='button' className='g4j-fuel__dismiss' onClick={dismiss}>Dismiss</button>
    </section>
  )
}
