import { useCallback, useEffect, useState } from 'react'
import { sendEvent, eventListener } from 'lib/socket'

// G4I: ship lights and night vision through the host's native game control.
// Each click arms one typed action against the host's current ticket; the
// host waits for the game window to have focus, sends the installed keyboard
// binding once and reports the result only when a newer Status confirms it.
// The launcher opt-in is required; LAN displays cannot send game input.
const ACTIONS = [
  { id: 'shipLights.toggle', label: 'Ship lights', can: 'canToggleLights', on: 'lightsOn' },
  { id: 'nightVision.toggle', label: 'Night vision', can: 'canToggleNightVision', on: 'nightVisionOn' }
]
const words = state => ({ waiting_focus: 'Waiting for game focus', checking: 'Checking game status', confirmed: 'Confirmed', unconfirmed: 'Not confirmed', cancelled: 'Cancelled', failed: 'Failed' })[state] || state

export default function NativeShipToggles () {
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

  const run = async action => {
    if (busy || !controls?.ticket || !controls[action.can]) return
    setBusy(true)
    setNotice('')
    try {
      await sendEvent('runG4FGameAction', { id: globalThis.crypto.randomUUID(), action: action.id, ticket: controls.ticket, acknowledge: true })
    } catch (error) { setNotice(error.message) } finally {
      setBusy(false)
      refresh()
    }
  }

  if (!controls) return null
  const operation = controls.operation && ACTIONS.some(a => a.id === controls.operation.action) ? controls.operation : null
  return (
    <section className='g4i-native-toggles' aria-label='Ship lights and night vision'>
      <h3>Ship controls</h3>
      {!controls.supported && <p className='text-muted'>{controls.reason || 'Game input is unavailable on this display.'}</p>}
      {controls.supported && !controls.enabled && <p className='text-muted'>Allow deliberate game input in the ERIDION launcher (Advanced › Key Controls).</p>}
      {controls.supported && controls.enabled && (
        <div>
          <p className='text-muted'>Each press sends one key after you focus Elite Dangerous. The state shown comes from the game's status.</p>
          {ACTIONS.map(action => (
            <button key={action.id} type='button' disabled={busy || !controls.ticket || !controls[action.can]} onClick={() => run(action)}>
              {action.label} · {controls[action.on] ? 'On' : 'Off'}
            </button>
          ))}
          {!controls.canToggleLights && !controls.canToggleNightVision && <p className='text-muted'>Available in your ship in flight with no panel open and a keyboard binding (see the launcher).</p>}
        </div>
      )}
      {operation && <p role='status'>{words(operation.state)} · {operation.detail}</p>}
      {notice && <p role='status'>{notice}</p>}
    </section>
  )
}
