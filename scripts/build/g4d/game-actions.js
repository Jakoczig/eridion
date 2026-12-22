import { useEffect, useState } from 'react'
import { sendEvent } from 'lib/socket'
import { Card, Notice, styles, useAction, useRead } from './shared'

// A paired LAN display is served over plain HTTP, where crypto.randomUUID is
// not available; getRandomValues is (G4I item 8).
function actionId () {
  if (typeof globalThis.crypto?.randomUUID === 'function') return globalThis.crypto.randomUUID()
  const bytes = globalThis.crypto.getRandomValues(new Uint8Array(16))
  return Array.from(bytes, b => b.toString(16).padStart(2, '0')).join('')
}

export function GameActions ({ route = false }) {
  const read = useRead('getG4FGameControls', {}, true, 2000)
  const action = useAction(read.refresh)
  const [reviewed, setReviewed] = useState(false)
  const [error, setError] = useState('')
  const controls = read.data
  const current = controls?.operation
  const pending = action.busy || ['waiting_focus', 'checking'].includes(current?.state)
  const canRun = reviewed && !action.busy && controls?.ticket && (route ? controls.canPrepareRoute : controls.canToggleGear)
  useEffect(() => {
    if (!error) return
    const timer = setTimeout(() => setError(''), 5000)
    return () => clearTimeout(timer)
  }, [error])
  const start = async () => {
    if (!canRun) return
    const operation = route ? 'route.prepareNext' : 'landingGear.toggle'
    setReviewed(false)
    // Only a refusal the player has to act on is shown, briefly (G4I).
    try { await sendEvent('runG4FGameAction', { id: actionId(), action: operation, ticket: controls.ticket, acknowledge: true }) } catch (failure) { setError(failure.message) } finally { read.refresh() }
  }
  const unavailable = !controls ? '' : !controls.supported ? (controls.reason || 'Game input is unavailable on this host') : !controls.enabled ? 'Allow game input in the ERIDION launcher' : ''
  return (
    <Card title={route ? 'Next target assistance' : 'Game actions'}>
      <Notice value={read} />
      {controls?.supported && (
        <div className={styles.controls}>
          <label className={styles.checkbox}><input type='checkbox' checked={reviewed} disabled={!!unavailable} onChange={event => setReviewed(event.target.checked)} /> I will focus Elite Dangerous when prompted</label>
          <button type='button' disabled={!canRun} title={unavailable || (current?.state === 'waiting_focus' ? 'Focus Elite Dangerous' : '')} style={pending ? { opacity: 0.6 } : undefined} onClick={start}>{route ? 'Prepare next target' : 'Toggle landing gear'}</button>
          {error && <small role='status'>{error}</small>}
        </div>
      )}
    </Card>
  )
}
