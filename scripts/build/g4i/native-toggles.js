import { useCallback, useEffect, useRef, useState } from 'react'
import { sendEvent, eventListener } from 'lib/socket'

// G4I: the Ship › Status switches run through the host's native game
// control. Each click arms one typed action against the host's current
// ticket; the host waits for the game window to have focus, sends the
// installed keyboard binding once and confirms only from a newer Status.
// The switches always show the game's Status flags, never an optimistic
// state. Routine progress is a subtle pending style; text appears only
// briefly when the player must act. Main and paired displays share the
// same host ticket.
const CAN = {
  'landingGear.toggle': 'canToggleGear',
  'shipLights.toggle': 'canToggleLights',
  'nightVision.toggle': 'canToggleNightVision',
  'cargoScoop.toggle': 'canToggleCargoScoop',
  'hardpoints.toggle': 'canToggleHardpoints'
}
const PENDING = ['waiting_focus', 'checking']
// Outcomes the player has to act on; anything else stays silent.
const ACT = {
  failed: 'Not sent: check the game focus and key binding',
  cancelled: 'Cancelled: the game focus or state changed'
}

// A paired LAN display is served over plain HTTP, where crypto.randomUUID is
// not available; getRandomValues is (G4I item 8).
function actionId () {
  if (typeof globalThis.crypto?.randomUUID === 'function') return globalThis.crypto.randomUUID()
  const bytes = globalThis.crypto.getRandomValues(new Uint8Array(16))
  return Array.from(bytes, b => b.toString(16).padStart(2, '0')).join('')
}

export function useNativeShipToggles () {
  const [controls, setControls] = useState(null)
  const [busy, setBusy] = useState('')
  const [notice, setNotice] = useState('')
  const mine = useRef(new Set())
  const seen = useRef('')
  const refresh = useCallback(async () => {
    try { setControls(await sendEvent('getG4FGameControls', {})) } catch { /* the next Status retries */ }
  }, [])
  useEffect(() => { refresh() }, [refresh])
  useEffect(() => eventListener('gameStateChange', event => { if (event?._changedFile === 'Status') refresh() }), [refresh])
  const operation = controls?.operation && CAN[controls.operation.action] ? controls.operation : null
  useEffect(() => {
    if (!operation || !PENDING.includes(operation.state)) return
    const timer = setTimeout(refresh, 500)
    return () => clearTimeout(timer)
  }, [operation?.id, operation?.state, refresh])
  // A brief message for an outcome of this display's own click that needs
  // the player; it clears itself.
  useEffect(() => {
    const key = operation ? operation.id + ':' + operation.state : ''
    if (!operation || key === seen.current || !mine.current.has(operation.id)) return
    seen.current = key
    if (ACT[operation.state]) setNotice(ACT[operation.state])
  }, [operation?.id, operation?.state])
  useEffect(() => {
    if (!notice) return
    const timer = setTimeout(() => setNotice(''), 5000)
    return () => clearTimeout(timer)
  }, [notice])

  const can = action => !busy && !!controls?.ticket && !!controls?.[CAN[action]]
  const pending = action => busy === action || (operation?.action === action && PENDING.includes(operation.state))
  const title = action => {
    if (!controls) return ''
    if (!controls.supported) return controls.reason || 'Game input is unavailable on this host'
    if (!controls.enabled) return 'Allow game input in the ERIDION launcher (Advanced › Key Controls)'
    if (pending(action)) return operation?.state === 'waiting_focus' ? 'Focus Elite Dangerous' : 'Waiting for the game'
    return controls[CAN[action]] ? '' : 'Unavailable in the current game state or without a keyboard binding'
  }
  const run = async action => {
    if (!can(action)) return
    const id = actionId()
    mine.current.add(id)
    setBusy(action)
    setNotice('')
    try {
      await sendEvent('runG4FGameAction', { id, action, ticket: controls.ticket, acknowledge: true })
    } catch (error) { setNotice(error.message) } finally {
      setBusy('')
      refresh()
    }
  }
  const message = notice || (operation?.state === 'waiting_focus' && mine.current.has(operation.id) ? 'Focus Elite Dangerous' : '')
  return { controls, can, run, pending, title, message }
}
