import { useEffect, useState } from 'react'
import { eventListener, sendEvent, useSocket } from 'lib/socket'
import { displayStorage } from 'lib/g4j-display-prefs'

// 12 December (final round): the header button is this display's LandingPad
// switch, independent of any grant. On (the default), a live DockingGranted
// shows its assignment at once; the overlay can be dismissed and reopened
// with the button while the assignment lasts. Off hides it and shows no
// assignment on this display. The host still decides which grants exist
// (verified commander, live journal, clearing on Docked, cancellation,
// denial, timeout, travel, session end). 13 December: the switch is the only
// LandingPad control; there is no host module setting and no expiry.
// 16 December: the switch is stored per display (lib/g4j-display-prefs).
const SETTING = 'eridion-landing-pad-overlay'

function readSetting () {
  return displayStorage.getItem(SETTING) !== 'off'
}

export default function useLandingPad () {
  const { connected } = useSocket()
  const [grant, setGrant] = useState(null)
  const [dismissed, setDismissed] = useState('')
  const [enabled, setEnabled] = useState(readSetting)

  useEffect(() => {
    if (!connected) {
      setGrant(null)
      setDismissed('')
      return
    }
    let active = true
    let revision = 0
    const stopPad = eventListener('goLandingPadChanged', pad => {
      revision++
      setGrant(pad?.grantId ? pad : null)
    })
    const refresh = () => {
      const request = ++revision
      sendEvent('getGoLandingPad', {}, 5000).then(pad => {
        if (active && request === revision) setGrant(pad?.grantId ? pad : null)
      }).catch(() => {})
    }
    const stopAccount = eventListener('accountEpoch', () => {
      setGrant(null)
      setDismissed('')
      refresh()
    })
    refresh()
    return () => { active = false; stopPad(); stopAccount() }
  }, [connected])

  const hasGrant = connected && !!grant
  const visible = enabled && hasGrant && dismissed !== grant.grantId
  const dismissLandingPad = () => setDismissed(grant?.grantId || '')
  const setSwitch = next => {
    setEnabled(next)
    displayStorage.setItem(SETTING, next ? 'on' : 'off')
  }
  // A dismissed current assignment reopens; otherwise the switch changes.
  const toggleLandingPad = () => {
    if (enabled && hasGrant && !visible) setDismissed('')
    else setSwitch(!enabled)
  }
  const landingPadTitle = !enabled
    ? 'Landing pad overlay off'
    : hasGrant && !visible ? 'Show assigned landing pad' : 'Landing pad overlay on'
  return { landingPadEnabled: enabled, landingPadAssigned: hasGrant, landingPadTitle, landingPadData: visible ? grant : null, toggleLandingPad, dismissLandingPad }
}
