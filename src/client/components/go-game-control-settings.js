import { useEffect, useState } from 'react'

const keyName = key => key ? key.replace(/^Key_/, '').replace(/([a-z])([A-Z])/g, '$1 $2') : ''

// 13 December: the owner's explicit authorization to change the game's
// binding files for Spansh auto-targeting. Second round: compatible
// bindings are ready by themselves; the button repairs incompatible ones and
// reports when nothing is needed.
// 22 December: the confirmation lists the exact changes the host planned, and
// only those are written.
export const setupQuestion = preview => 'Change these bindings for Spansh auto-targeting?\n\n' +
  preview.changes.map(c => `${c.control} (${c.slot}): ${c.before || 'empty'} → ${c.after || 'empty'}`).join('\n') + '\n\n' +
  (preview.copy ? `Your built-in preset ${preview.preset} is not changed; ERIDION creates a copy named ${preview.copy}. ` : '') +
  'Every other binding stays as it is.\n\n' +
  'Close Elite Dangerous first. A backup is kept, and Restore my bindings reverses only ERIDION\'s changes.\n\n' +
  'Route to next stop and Auto-target send a sequence of key presses to the game (open the map, search, plot, close). ' +
  'Frontier\'s terms restrict automation; Frontier has not approved this feature. Use it at your own discretion.'
const RESTORE = 'Restore your bindings?\n\nERIDION reverses only its own changes; bindings you changed since are kept. Close Elite Dangerous first.'

function TargetingSetup ({ sendEvent }) {
  const [view, setView] = useState(null)
  const [busy, setBusy] = useState(false)
  const [notice, setNotice] = useState('')
  useEffect(() => {
    let mounted = true
    sendEvent('getG4FTargetingSetup').then(value => { if (mounted) setView(value) }).catch(error => { if (mounted) setNotice(error.message) })
    return () => { mounted = false }
  }, [sendEvent])
  async function act (name, question) {
    if (!window.confirm(question)) return
    setBusy(true)
    setNotice('')
    try {
      const next = await sendEvent(name, { acknowledge: true })
      setView(next)
      setNotice(next.message || '')
    } catch (error) { setNotice(error.message) } finally { setBusy(false) }
  }
  async function setUp () {
    setBusy(true)
    setNotice('')
    try {
      const preview = await sendEvent('previewG4FTargeting')
      if (preview.state === 'compatible') { setNotice('Your bindings are already compatible. No changes are necessary.'); return }
      if (preview.state !== 'changes') { setNotice(preview.note || 'Your bindings could not be checked.'); return }
      if (!window.confirm(setupQuestion(preview))) return
      const next = await sendEvent('setupG4FTargeting', { acknowledge: true, preview: preview.digest })
      setView(next)
      setNotice(next.message || '')
    } catch (error) { setNotice(error.message) } finally { setBusy(false) }
  }
  if (!view) return notice ? <p role='status'>{notice}</p> : null
  return (
    <div className='go-targeting-setup' aria-label='Spansh auto-targeting' data-targeting-ready={view.ready ? 'true' : 'false'}>
      <p className='go-setting-help'>Spansh auto-targeting: {view.ready ? 'ready — your bindings are compatible' : view.note || 'unavailable'}{view.preset ? ' · General preset ' + view.preset : ''}</p>
      {view.migrate && <p className='go-setting-help' data-targeting-migrate>An earlier setup moved the Galaxy Map translation to the arrow keys. Set up again to restore it and use the arrow keys for UI navigation instead.</p>}
      <button type='button' disabled={busy || !view.supported} onClick={setUp}>Set up Spansh auto-targeting</button>
      {view.restore && <button type='button' disabled={busy} onClick={() => act('restoreG4FTargeting', RESTORE)}>Restore my bindings</button>}
      {notice && <p role='status'>{notice}</p>}
    </div>
  )
}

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
          <TargetingSetup sendEvent={sendEvent} />
        </>
      )}
      {notice && <p role='status'>{notice}</p>}
    </section>
  )
}
