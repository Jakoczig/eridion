import { useEffect, useState } from 'react'

export default function GameControlSettings ({ sendEvent }) {
  const [settings, setSettings] = useState(null)
  const [draft, setDraft] = useState(null)
  const [busy, setBusy] = useState(false)
  const [notice, setNotice] = useState('')

  useEffect(() => {
    let mounted = true
    sendEvent('getG4FGameSettings').then(value => {
      if (mounted) { setSettings(value); setDraft(value.config) }
    }).catch(error => { if (mounted) setNotice(error.message) })
    return () => { mounted = false }
  }, [sendEvent])

  const update = (key, value) => setDraft(current => ({ ...current, [key]: value }))
  async function save (event) {
    event.preventDefault()
    setBusy(true)
    try {
      const updated = await sendEvent('setG4FGameSettings', draft)
      setSettings(updated); setDraft(updated.config); setNotice('Key Controls saved.')
    } catch (error) { setNotice(error.message) } finally { setBusy(false) }
  }
  async function cancel () {
    try { await sendEvent('cancelG4FGameAction', {}); setNotice('Cancellation requested.') } catch (error) { setNotice(error.message) }
  }

  return (
    <section aria-label='Key Controls'>
      <h3>Key Controls</h3>
      {settings?.platform && <p>Host platform · {settings.platform}</p>}
      {settings?.reason && <p>{settings.reason}</p>}
      {settings && draft && (
        <form onSubmit={save}>
          <label><input type='checkbox' checked={!!draft.enabled} disabled={!settings.supported && !draft.enabled} onChange={event => update('enabled', event.target.checked)} /> Allow deliberate game input on this host</label>
          <label>Installed ship preset
            <select value={draft.preset || ''} onChange={event => update('preset', event.target.value)}>
              <option value=''>Choose a preset</option>
              {(settings.presets || []).map(preset => <option value={preset} key={preset}>{preset}</option>)}
            </select>
          </label>
          {[['gearKey', 'Landing gear binding', settings.resolvedGear], ['mapKey', 'Open Galaxy Map binding', settings.resolvedMap], ['lightsKey', 'Ship lights binding', settings.resolvedLights, settings.lightsNote], ['nightVisionKey', 'Night vision binding', settings.resolvedNightVision, settings.nightVisionNote]].map(([field, label, resolved, note]) => (
            <label key={field}>{label}
              <select value={draft[field] || ''} onChange={event => update(field, event.target.value)}>
                <option value=''>Detect from installed preset</option>
                {(settings.keys || []).map(key => <option value={key} key={key}>{key}</option>)}
              </select>
              <small>Resolved · {resolved || 'Unavailable'}{note ? ' · ' + note : ''}</small>
            </label>
          ))}
          <button type='submit' disabled={busy}>Save Key Controls</button>
          <button type='button' onClick={cancel}>Cancel active game action</button>
        </form>
      )}
      {notice && <p role='status'>{notice}</p>}
    </section>
  )
}
