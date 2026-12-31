import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { eventListener, sendEvent } from 'lib/socket'

// Ship › Status (17 December, review correction). Fuel, reservoir, cargo
// and the current jump range come together from the host's live telemetry,
// the same evaluation as the insufficient-fuel warning and the same range
// calculation as getShipStatus and Spansh; nothing is computed here. The
// host pushes a change only when a value changes, so a high-frequency
// Status no longer costs a full ship read on every display. A full read
// (modules, cargo inventory, statistics) is coalesced, at most one in
// flight and one following, and is repeated when the ship, the commander's
// session or the piloted vehicle changes.
export function useLiveShip (connected) {
  const [base, setBase] = useState()
  const [telemetry, setTelemetry] = useState(null)
  const [pips, setPips] = useState(null)
  const inFlight = useRef(null)
  const generation = useRef(0)
  const identity = useRef('')

  const refreshShip = useCallback(() => {
    if (inFlight.current) {
      inFlight.current.again = true
      return inFlight.current.done
    }
    const state = { again: false }
    const own = generation.current
    state.done = (async () => {
      do {
        state.again = false
        try {
          const value = await sendEvent('getShipStatus')
          // A read started before a disconnect belongs to the old session.
          if (own === generation.current) {
            setBase(value)
            setPips(null)
          }
        } catch (e) { /* timeout or disconnect: the next change reads again */ }
      } while (state.again && own === generation.current)
      if (inFlight.current === state) inFlight.current = null
    })()
    inFlight.current = state
    return state.done
  }, [])

  useEffect(() => {
    if (!connected) {
      // A commander change closes the connection: nothing of the previous
      // session is merged after it.
      generation.current++
      inFlight.current = null
      identity.current = ''
      setTelemetry(null)
      return
    }
    let active = true
    let revision = 0
    const stop = eventListener('goShipTelemetryChanged', value => {
      revision++
      setTelemetry(value || null)
    })
    const request = ++revision
    sendEvent('getGoShipTelemetry', {}, 5000).then(value => {
      if (active && request === revision) setTelemetry(value || null)
    }).catch(() => {})
    return () => { active = false; stop() }
  }, [connected])

  // Another ship, session or piloted vehicle, or the end of the live
  // session: the page reads the ship again.
  useEffect(() => {
    if (!telemetry) return
    const next = telemetry.state + ':' + (telemetry.ship || '')
    if (identity.current && identity.current !== next) refreshShip()
    identity.current = next
  }, [telemetry?.state, telemetry?.ship])

  const ship = useMemo(() => {
    let value = base
    if (value && telemetry?.state === 'live') {
      value = {
        ...value,
        onBoard: telemetry.onBoard,
        fuelLevel: telemetry.fuelLevel,
        fuelReservoir: telemetry.fuelReservoir,
        currentJumpRange: telemetry.currentJumpRange,
        currentJumpRangeNote: telemetry.currentJumpRangeNote,
        jumpCharge: telemetry.jumpCharge,
        jumpChargeMultiplier: telemetry.jumpChargeMultiplier,
        ordinaryJumpRange: telemetry.ordinaryJumpRange,
        cargo: telemetry.cargoT != null ? { ...value.cargo, count: telemetry.cargoT } : value.cargo
      }
    }
    return value && pips ? { ...value, pips } : value
  }, [base, telemetry, pips])

  return { ship, refreshShip, setPips, telemetry }
}
