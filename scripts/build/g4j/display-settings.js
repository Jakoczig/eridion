import { useEffect, useState } from 'react'
import { PREFS_EVENT, readPrefs, updatePrefs } from 'lib/g4j-display-prefs'
import { NAV_BUTTONS } from 'components/primary-navigation'

// 16 December: this display's preferences in the terminal Settings dialog.

export function useDisplayPrefs () {
  const [prefs, setPrefs] = useState(readPrefs)
  useEffect(() => {
    const changed = event => setPrefs(event?.detail || readPrefs())
    window.addEventListener(PREFS_EVENT, changed)
    setPrefs(readPrefs())
    return () => window.removeEventListener(PREFS_EVENT, changed)
  }, [])
  return prefs
}

// Switching notifications (or one type) on evaluates the live state again:
// a warning dismissed earlier shows if its condition still holds.
const DISMISSED = { fuel: 'fuelDismissed', low: 'lowDismissed', critical: 'criticalDismissed' }
export function setNotification (key, on) {
  updatePrefs(p => {
    const next = { ...p, notifications: { ...p.notifications, [key]: on } }
    if (on) {
      for (const [type, field] of Object.entries(DISMISSED)) {
        if (key === 'master' || key === type) next[field] = ''
      }
    }
    return next
  })
}

// The notification types a display can receive (approved prototype of
// 17 December); a later type adds a row here and its own preference key.
export const NOTIFICATION_TYPES = [
  { key: 'low', label: 'Low fuel reserve — 25%', help: 'Early warning when the main tank is at or below 25% of its capacity.', level: '25%' },
  { key: 'critical', label: 'Critical fuel reserve — 10%', help: 'Urgent warning when the main tank is at or below 10% of its capacity.', level: '10%', critical: true },
  { key: 'fuel', label: 'Insufficient fuel for a full jump', help: 'Warn when remaining fuel reduces your available jump range.' }
]

export const warningIcon = (
  <svg className='g4j-icon' viewBox='0 0 24 24' aria-hidden='true'><path d='M12 3 22 21H2zM12 9v5M12 17v.2' /></svg>
)

export function NotificationSettings () {
  const prefs = useDisplayPrefs()
  return (
    <div className='modal-dialog__panel modal-dialog__panel--with-navigation scrollable' data-g4j-notification-settings>
      <h3 className='text-primary'>Notifications</h3>
      <p className='g4j-settings__status'>
        Status bar notifications: <b data-notifications-master={prefs.notifications.master ? 'on' : 'off'}>{prefs.notifications.master ? 'On' : 'Off'}</b>
      </p>
      {NOTIFICATION_TYPES.map(type => (
        <div className='g4j-settings__row' key={type.key}>
          <div>
            <label className='g4j-settings__check'>
              <input type='checkbox' name={'notification-' + type.key} checked={prefs.notifications[type.key]} onChange={event => setNotification(type.key, event.target.checked)} />
              {type.label}
            </label>
            <p className='g4j-settings__help'>{type.help}</p>
          </div>
          {type.level ? <span className={'g4j-settings__level' + (type.critical ? ' g4j-settings__level--critical' : '')}>{type.level}</span> : warningIcon}
        </div>
      ))}
      <p className='g4j-settings__help'>Saved on this display. The Notifications button in the status bar switches every notification on this display on or off.</p>
    </div>
  )
}

// Visible tabs: one checkbox per primary tab, from the primary navigation's
// own registry. Hiding is presentation only; the host is unaffected.
export function VisibleTabs () {
  const prefs = useDisplayPrefs()
  const shown = NAV_BUTTONS.filter(button => !prefs.hiddenTabs.includes(button.path))
  const everyTab = shown.length === 0 // an unusable saved list shows every tab
  const visible = button => everyTab || !prefs.hiddenTabs.includes(button.path)
  const count = everyTab ? NAV_BUTTONS.length : shown.length
  function change (button, on) {
    updatePrefs(p => {
      const hidden = p.hiddenTabs.filter(path => NAV_BUTTONS.some(b => b.path === path))
      if (on) return { ...p, hiddenTabs: hidden.filter(path => path !== button.path) }
      if (NAV_BUTTONS.length - hidden.length <= 1) return p // the final visible tab stays
      return { ...p, hiddenTabs: [...hidden, button.path] }
    })
  }
  return (
    <div className='g4j-tabs' data-g4j-visible-tabs>
      <div className='g4j-tabs__title'>
        <h4 className='text-primary'>Visible tabs</h4>
        <small data-visible-tab-count={count}>{count} of {NAV_BUTTONS.length} shown</small>
      </div>
      <div className='g4j-tabs__grid'>
        {NAV_BUTTONS.map(button => (
          <label key={button.path} className={'g4j-tabs__row' + (visible(button) ? '' : ' g4j-tabs__row--off')}>
            <input
              type='checkbox' name={'tab' + button.path.replaceAll('/', '-')} aria-label={'Show ' + button.name}
              checked={visible(button)} disabled={visible(button) && count === 1}
              onChange={event => change(button, event.target.checked)}
            />
            {button.name}
          </label>
        ))}
      </div>
      <p className='g4j-settings__help'>Choose which sections appear on this display. The last visible tab cannot be hidden.</p>
      <button type='button' disabled={count === NAV_BUTTONS.length} onClick={() => updatePrefs(p => ({ ...p, hiddenTabs: [] }))}>Show all</button>
    </div>
  )
}
