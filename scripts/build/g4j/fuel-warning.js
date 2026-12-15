import { useEffect, useState } from 'react'
import { eventListener, sendEvent, useSocket } from 'lib/socket'
import { updatePrefs } from 'lib/g4j-display-prefs'
import { useDisplayPrefs, warningIcon } from 'components/g4j-display-settings'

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

const finite = v => typeof v === 'number' && Number.isFinite(v)
const ly = v => v.toFixed(2)
const tonnes = v => v.toFixed(2)

export default function FuelWarning ({ blocked = false }) {
  const prefs = useDisplayPrefs()
  const warning = useFuelWarning()
  const [top, setTop] = useState(0)
  const ready = warning?.state === 'active' && !!warning.episode && finite(warning.currentRangeLY) && finite(warning.fullRangeLY) && warning.fullRangeLY > 0
  const visible = ready && prefs.notifications.master && prefs.notifications.fuel && prefs.fuelDismissed !== warning.episode && !blocked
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
  if (!visible) return <span hidden data-fuel-warning-state={warning?.state || 'none'} data-fuel-warning-reason={!ready ? 'not-active' : !prefs.notifications.master ? 'master-off' : !prefs.notifications.fuel ? 'type-off' : blocked ? 'blocked' : 'dismissed'} />
  const current = warning.currentRangeLY
  const full = warning.fullRangeLY
  const share = Math.max(0, Math.min(100, (current / full) * 100))
  const dismiss = () => updatePrefs(p => ({ ...p, fuelDismissed: warning.episode }))
  return (
    <div className='g4j-fuel-layer' style={{ top: top + 'px' }}>
      <section className='g4j-fuel' role='alertdialog' aria-modal='false' aria-labelledby='g4j-fuel-title' aria-describedby='g4j-fuel-hint' data-fuel-episode={warning.episode}>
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
        <button type='button' className='g4j-fuel__dismiss' onClick={dismiss}>Dismiss</button>
      </section>
    </div>
  )
}
