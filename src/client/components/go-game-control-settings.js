import { useEffect, useState } from 'react'

const keyName = key => key ? key.replace(/^Key_/, '').replace(/([a-z])([A-Z])/g, '$1 $2') : ''

// Key Controls: which key each deliberate game action uses. Automatic
// follows the preset the game itself uses; a chosen key always wins. Changes
// are saved at once, like the other General settings.
export default function GameControlSettings ({ sendEvent }) {
  const [settings, setSettings] = useState(null)
  const [busy, setBusy] = useState(false)
  const [notice, setNotice] = useState('')

  useEffect(() => {
    let mounted = true
    sendEvent('getG4FGameSettings').then(value => {
      if (mounted) setSettings(value)
    }).catch(error => { if (mounted) setNotice(error.message) })
    return () => { mounted = false }
  }, [sendEvent])

  async function change (key, value) {
    setBusy(true)
    setNotice('')
    try { setSettings(await sendEvent('setG4FGameSettings', { ...settings.config, [key]: value })) } catch (error) { setNotice(error.message) } finally { setBusy(false) }
  }
  async function cancel () {
    try { await sendEvent('cancelG4FGameAction', {}); setNotice('Cancellation requested.') } catch (error) { setNotice(error.message) }
  }

  const config = settings?.config
  return (
    <section aria-label='Key Controls'>
      <h3>Key Controls</h3>
      {settings?.reason && <p>{settings.reason}</p>}
      {config && (
        <>
          <label className='go-setting-row'><input type='checkbox' checked={!!config.enabled} disabled={busy || (!settings.supported && !config.enabled)} onChange={event => change('enabled', event.target.checked)} /> Allow deliberate game input on this PC</label>
          <label className='go-setting-row'>Game preset <select value={config.preset || ''} disabled={busy} onChange={event => change('preset', event.target.value)}>
            <option value=''>Automatic{!config.preset && settings.activePreset ? ' · ' + settings.activePreset : ''}</option>
            {config.preset && !(settings.presets || []).includes(config.preset) && <option value={config.preset}>{config.preset}</option>}
            {(settings.presets || []).map(preset => <option value={preset} key={preset}>{preset}</option>)}
          </select>
          </label>
          {settings.presetNote && <p className='go-setting-help'>{settings.presetNote}.</p>}
          {(settings.actions || []).map(action => (
            <label className='go-setting-row' key={action.field}>{action.label} <select value={config[action.field] || ''} disabled={busy} onChange={event => change(action.field, event.target.value)}>
              <option value=''>Automatic{!action.manual ? ' · ' + (keyName(action.key) || 'no key') : ''}</option>
              {(settings.keys || []).map(key => <option value={key} key={key}>{keyName(key)}</option>)}
            </select>{action.note && <small> {action.note}</small>}
            </label>
          ))}
          <button type='button' onClick={cancel}>Cancel active game action</button>
        </>
      )}
      {notice && <p role='status'>{notice}</p>}
    </section>
  )
}
