import { useEffect, useState } from 'react'
import { eventListener, sendEvent, useSocket } from 'lib/socket'

export default function useLandingPad () {
  const { connected } = useSocket()
  const [grant, setGrant] = useState(null)
  const [dismissed, setDismissed] = useState('')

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
  const visible = hasGrant && dismissed !== grant.grantId
  const dismissLandingPad = () => setDismissed(grant?.grantId || '')
  const toggleLandingPad = () => {
    if (hasGrant) setDismissed(visible ? grant.grantId : '')
  }
  return { landingPadEnabled: hasGrant, landingPadData: visible ? grant : null, toggleLandingPad, dismissLandingPad }
}
