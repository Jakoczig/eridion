import { useState } from 'react'
import { Card, Notice, styles, useAction, useRead, words } from './shared'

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
  const controls = read.data
  const current = controls?.operation
  const canRun = reviewed && !action.busy && controls?.ticket && (route ? controls.canPrepareRoute : controls.canToggleGear)
  const start = async () => {
    if (!canRun) return
    const operation = route ? 'route.prepareNext' : 'landingGear.toggle'
    setReviewed(false)
    await action.run('runG4FGameAction', { id: actionId(), action: operation, ticket: controls.ticket, acknowledge: true })
  }
  return (
    <Card title={route ? 'Next target assistance' : 'Game actions'}>
      <Notice value={read} />
      {controls && !controls.supported && <p className='text-muted'>{controls.reason || 'Input execution is unavailable on this host.'}</p>}
      {controls?.supported && !controls.enabled && <p className='text-muted'>Enable game controls in the launcher.</p>}
      {controls?.supported && controls.enabled && (
        <div className={styles.controls}>
          <label className={styles.checkbox}><input type='checkbox' checked={reviewed} onChange={event => setReviewed(event.target.checked)} /> I will focus Elite Dangerous when prompted</label>
          <button type='button' disabled={!canRun} onClick={start}>{route ? 'Prepare next target' : 'Toggle landing gear'}</button>
        </div>
      )}
      {current?.state && <p role='status'>{words(current.state)} · {current.detail}</p>}
      {action.notice && <p role='status'>{action.notice}</p>}
    </Card>
  )
}
