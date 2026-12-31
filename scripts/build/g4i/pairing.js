import { useEffect, useState } from 'react'

// G4I, 12 December: a display on the local network is paired once with a
// code from the launcher (Remote Display Server). It stays paired across
// restarts until the launcher revokes it.
export default function G4IPairing () {
  const [required, setRequired] = useState(false)
  const [code, setCode] = useState('')
  const [busy, setBusy] = useState(false)
  const [failed, setFailed] = useState(false)
  useEffect(() => {
    const show = () => setRequired(true)
    window.addEventListener('eridion:pairing-required', show)
    return () => window.removeEventListener('eridion:pairing-required', show)
  }, [])
  if (!required) return null
  async function pair (event) {
    event.preventDefault()
    setBusy(true)
    setFailed(false)
    try {
      const response = await fetch('/auth/pair', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ code: code.trim(), name: '' }) })
      if (!response.ok) throw Error('refused')
      window.location.reload()
    } catch {
      setFailed(true)
      setBusy(false)
    }
  }
  return (
    <div role='dialog' aria-modal='true' aria-labelledby='g4i-pairing-title' style={{ position: 'fixed', inset: 0, zIndex: 1000, display: 'grid', placeItems: 'center', background: 'rgba(0, 0, 0, .8)', padding: '1rem' }}>
      <form onSubmit={pair} className='layout__panel' style={{ width: 'min(28rem, 100%)', padding: '1.5rem', border: '.1rem solid var(--color-primary)', background: 'var(--color-background-panel, #000)' }}>
        <h2 id='g4i-pairing-title' className='text-primary' style={{ marginTop: 0 }}>Pair this display</h2>
        <label className='text-info' style={{ display: 'block' }}>Pairing code
          <input
            autoFocus required value={code} maxLength={6} autoComplete='off' autoCapitalize='characters' spellCheck={false}
            onChange={event => setCode(event.target.value.toUpperCase())}
            style={{ display: 'block', width: '100%', marginTop: '.5rem', fontSize: '2rem', letterSpacing: '.3em', textAlign: 'center' }}
          />
        </label>
        <button type='submit' className='button--active' disabled={busy || code.trim().length !== 6} style={{ marginTop: '1rem', width: '100%' }}>Pair</button>
        {failed && <p role='alert' className='text-danger' style={{ marginBottom: 0 }}>Code not accepted</p>}
      </form>
    </div>
  )
}
