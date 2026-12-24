import { visibleInterval } from '../lib/visible-interval'
import { useEffect, useState } from 'react'
// 19 December (maintainer request): the separate "Community system map ·
// EDSM" switch that was here merged into EDSM public reference's Read
// permission (External Services), which now controls these lookups.
export function useCommunity (props, local) {
  const [value, setValue] = useState(null)
  useEffect(() => {
    setValue(null)
    if (props.stage !== 'G2E' || !props.connected || !props.ready || !local?.systemName) return
    let active = true
    const load = async () => {
      try {
        let next = await props.sendEvent('getGoCommunity')
        if (props.role === 'owner' && next.enabled && !['cached', 'waiting_for_journal'].includes(next.status)) next = await props.sendEvent('refreshGoCommunity')
        if (active) setValue(next)
      } catch { if (active) setValue(null) }
    }
    load()
    const stopTimer = visibleInterval(load, 15000)
    // A consent change made in the launcher (another window) is pushed by the
    // host, so an open map drops or restores community data at once.
    const stop = props.eventListener ? props.eventListener('goCommunityChanged', () => { if (active) load() }) : () => {}
    return () => { active = false; stopTimer(); stop() }
  }, [props.stage, props.connected, props.ready, props.role, props.sendEvent, props.eventListener, props.communityVersion, local])
  return value
}
