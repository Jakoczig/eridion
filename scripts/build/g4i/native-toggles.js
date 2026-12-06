import { useCallback, useEffect, useState } from 'react'
import { sendEvent, eventListener } from 'lib/socket'

// A paired LAN display is served over plain HTTP, where crypto.randomUUID is
// not available; getRandomValues is (G4I item 8).
function actionId () {
  if (typeof globalThis.crypto?.randomUUID === 'function') return globalThis.crypto.randomUUID()
  const bytes = globalThis.crypto.getRandomValues(new Uint8Array(16))
  return Array.from(bytes, b => b.toString(16).padStart(2, '0')).join('')
}

// G4I: ship lights and night vision through the host's native game control.
// Each click arms one typed action against the host's current ticket; the
// host waits for the game window to have focus, sends the installed keyboard
// binding once and reports the result only when a newer Status confirms it.
// The switches keep showing the game's Status flags. The launcher opt-in is
// required. Main and paired displays share the same host ticket (G4I).
const LABELS = { 'shipLights.toggle': 'Ship lights', 'nightVision.toggle': 'Night vision' }
const CAN = { 'shipLights.toggle': 'canToggleLights', 'nightVision.toggle': 'canToggleNightVision' }
const words = state => ({ waiting_focus: 'Focus Elite Dangerous now', checking: 'Checking game status', confirmed: 'Confirmed', unconfirmed: 'Not confirmed', cancelled: 'Cancelled', failed: 'Failed' })[state] || state

export function useNativeShipToggles () {
  const [controls, setControls] = useState(null)
  const [busy, setBusy] = useState(false)
  const [notice, setNotice] = useState('')
  const refresh = useCallback(async () => {
    try { setControls(await sendEvent('getG4FGameControls', {})) } catch (error) { setNotice(error.message) }
  }, [])
  useEffect(() => { refresh() }, [refresh])
  useEffect(() => eventListener('gameStateChange', event => { if (event?._changedFile === 'Status') refresh() }), [refresh])
  useEffect(() => {
    const state = controls?.operation?.state
    if (state !== 'waiting_focus' && state !== 'checking') return
    const timer = setTimeout(refresh, 500)
    return () => clearTimeout(timer)
  }, [controls, refresh])

  const can = action => !busy && !!controls?.ticket && !!controls?.[CAN[action]]
  const run = async action => {
    if (!can(action)) return
    setBusy(true)
    setNotice('')
    try {
      await sendEvent('runG4FGameAction', { id: actionId(), action, ticket: controls.ticket, acknowledge: true })
    } catch (error) { setNotice(error.message) } finally {
      setBusy(false)
      refresh()
    }
  }
  const operation = controls?.operation && LABELS[controls.operation.action] ? controls.operation : null
  let message = notice
  if (!message && operation) message = LABELS[operation.action] + ': ' + words(operation.state) + ' · ' + operation.detail
  if (!message && controls && !controls.supported) message = controls.reason || 'Game input is unavailable on this display.'
  if (!message && controls?.supported && !controls.enabled) message = 'Ship lights and night vision: allow deliberate game input in the ERIDION launcher (Advanced › Key Controls).'
  return { controls, can, run, message }
}
