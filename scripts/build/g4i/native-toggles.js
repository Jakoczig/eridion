import { useCallback, useEffect, useRef, useState } from 'react'
import { sendEvent, eventListener, useSocket } from 'lib/socket'
import { PENDING, nativeControlsClient } from 'components/g4i-native-controls'

// G4I: the Ship › Status switches and Route to next stop run through the
// host's native game control. Each click arms one typed action against the
// host's current ticket; the host waits for the game window to have focus,
// sends the installed keyboard binding once and confirms only from the
// game's own evidence. The switches always show the game's Status flags,
// never an optimistic state. Main and paired displays share one host ticket.
const CAN = {
  'landingGear.toggle': 'canToggleGear',
  'shipLights.toggle': 'canToggleLights',
  'nightVision.toggle': 'canToggleNightVision',
  'cargoScoop.toggle': 'canToggleCargoScoop',
  'hardpoints.toggle': 'canToggleHardpoints',
  'route.prepareNext': 'canPrepareRoute'
}
// 12 December: the switches show the game's state and nothing else; how an
// action ended is in the diagnostics. 13 December: Route to next stop says
// how the targeting ended when the player has to act (the host's concise
// detail: the map left open, the route not confirmed, what stopped it).
const ACT = {
  'route.prepareNext': { failed: 'detail', unconfirmed: 'detail', cancelled: 'detail' }
}

// A paired LAN display is served over plain HTTP, where crypto.randomUUID is
// not available; getRandomValues is (G4I item 8).
function actionId () {
  if (typeof globalThis.crypto?.randomUUID === 'function') return globalThis.crypto.randomUUID()
  const bytes = globalThis.crypto.getRandomValues(new Uint8Array(16))
  return Array.from(bytes, b => b.toString(16).padStart(2, '0')).join('')
}

export function useNativeControls () {
  const { connected } = useSocket()
  const [controls, setControls] = useState(null)
  const [busy, setBusy] = useState('')
  const [notice, setNotice] = useState('')
  const mine = useRef(new Set())
  const seen = useRef('')
  const client = useRef(null)
  const refresh = useCallback(() => client.current?.refresh(), [])
  useEffect(() => {
    if (!connected) return
    const current = nativeControlsClient({
      read: () => sendEvent('getG4FGameControls', {}),
      run: request => sendEvent('runG4FGameAction', request),
      onChange: setControls,
      visible: () => !document.hidden
    })
    client.current = current
    current.refresh()
    const onVisible = () => { if (!document.hidden) current.refresh() }
    document.addEventListener('visibilitychange', onVisible)
    const stop = eventListener('gameStateChange', event => { if (event?._changedFile === 'Status' && !document.hidden) current.refresh() })
    return () => {
      current.stop()
      client.current = null
      document.removeEventListener('visibilitychange', onVisible)
      stop?.()
      setControls(null)
    }
  }, [connected])
  const operation = controls?.operation && CAN[controls.operation.action] ? controls.operation : null
  // A brief message for an outcome of this display's own click that needs
  // the player; it clears itself.
  useEffect(() => {
    const key = operation ? operation.id + ':' + operation.state : ''
    if (!operation || key === seen.current || !mine.current.has(operation.id)) return
    seen.current = key
    const message = ACT[operation.action]?.[operation.state]
    if (message) setNotice(message === 'detail' ? operation.detail || 'Not completed' : message)
  }, [operation?.id, operation?.state])
  useEffect(() => {
    if (!notice) return
    const timer = setTimeout(() => setNotice(''), 5000)
    return () => clearTimeout(timer)
  }, [notice])

  const can = action => !busy && !controls?.busy && !!controls?.ticket && !!controls?.[CAN[action]]
  const pending = action => busy === action || (operation?.action === action && PENDING.includes(operation.state))
  const title = action => {
    if (!controls) return ''
    if (!controls.supported) return controls.reason || 'Game input is unavailable on this host'
    if (!controls.enabled) return 'Allow game input in the ERIDION launcher (General › Key Controls)'
    if (pending(action)) return ''
    return controls.unavailable?.[action] || ''
  }
  const run = async action => {
    if (pending(action)) return
    // 12 December: an unavailable control says why in its tooltip only.
    if (!can(action) || !client.current) return
    const id = actionId()
    mine.current.add(id)
    setBusy(action)
    setNotice('')
    try { await client.current.act(action, id) } catch (error) { setNotice(error.message) } finally { setBusy('') }
  }
  const message = notice
  return { controls, can, run, pending, title, message, refresh }
}
