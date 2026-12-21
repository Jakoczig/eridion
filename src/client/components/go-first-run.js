import { useEffect, useState } from 'react'
import GoAccounts from './go-accounts'
import JournalSettings, { journalAction } from './go-journal-status'
import { CompactProvider, providerNames, purposes } from './go-provider-settings'

// 21 December (clean-installation physical test): the first-run setup screen.
// It confirms the journal folder and the commander, and lists every external
// service with its purpose. Each service stays off unless the owner sets it
// up here; Read and Write are chosen separately with the same controls as
// External Services, so credentials, Frontier sign-in and upload categories
// work as they do there. Existing settings (an upgrade or a partly reset
// profile) are shown as they are and never changed by the setup itself.
// Finishing records the setup on the host, which then checks the services
// the owner allowed.

// selectedCommander is the commander whose permissions the setup edits.
export function selectedCommander (accounts) {
  const cards = accounts?.cards || []
  if (!accounts || accounts.choiceRequired || accounts.defaultRequired) return null
  if (accounts.settings?.multiple) return cards.find(c => c.active) || null
  return cards.find(c => c.default) || (!accounts.settings?.defaultFID && cards.find(c => c.active)) || null
}

// serviceSummary describes what a service is allowed to do now.
export function serviceSummary (value) {
  const cfg = value?.config || {}
  if (value?.capability?.gate) return 'Not available yet'
  if (cfg.paused || (!cfg.read && !cfg.upload)) return 'Off'
  const parts = []
  if (cfg.read) parts.push('Read')
  if (cfg.upload) parts.push('Write: ' + ((cfg.categories || []).map(c => c.replaceAll('_', ' ')).join(', ') || 'no categories'))
  return parts.join(' · ')
}

// canFinish: the journal folder is confirmed (or none was found yet), and
// the commander is confirmed (or none was found yet).
export function canFinish ({ journalFound, journalConfirmed, commanders, commanderConfirmed }) {
  return (journalConfirmed || !journalFound) && (commanderConfirmed || commanders === 0)
}

export default function GoFirstRun (props) {
  const { sendEvent, setup, onDone } = props
  const [source, setSource] = useState(null)
  const [journalConfirmed, setJournalConfirmed] = useState(false)
  const [changeJournal, setChangeJournal] = useState(false)
  const [accounts, setAccounts] = useState(null)
  const [confirmedFID, setConfirmedFID] = useState('')
  const [services, setServices] = useState([])
  const [open, setOpen] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const refreshServices = async () => { try { setServices(await sendEvent('getGoProviders')) } catch { setError('External services are unavailable right now. You can set them up later in Settings.') } }
  useEffect(() => {
    let active = true
    journalAction('status').then(v => { if (active) setSource(v) }).catch(() => { if (active) setSource({ Error: 'The journal folder could not be read.' }) })
    refreshServices()
    // Permissions belong to the commander: a different commander shows its own.
    const changed = () => { setOpen(''); refreshServices() }
    if (typeof window !== 'undefined') window.addEventListener('eridion-account-changed', changed)
    return () => { active = false; if (typeof window !== 'undefined') window.removeEventListener('eridion-account-changed', changed) }
  }, [sendEvent])
  const commander = selectedCommander(accounts)
  const commanderConfirmed = !!commander && confirmedFID === commander.fid
  const commanders = accounts?.cards?.length || 0
  const journalFound = !!source?.Directory
  const ready = canFinish({ journalFound, journalConfirmed, commanders, commanderConfirmed })
  const finish = async () => {
    setBusy(true); setError('')
    try { onDone?.(await sendEvent('completeGoSetup', { journalConfirmed, commanderConfirmed })) } catch (e) { setError(e.message || 'The setup could not be saved. Your settings are kept; try again.') } finally { setBusy(false) }
  }
  const order = Object.keys(providerNames)
  return (
    <section className='go-first-run' aria-label='First-run setup'>
      <h2>Welcome to ERIDION</h2>
      <p>Confirm where your journal is and which commander you fly, then choose the online services ERIDION may use. Every service stays off unless you allow it here; you can change everything later in Settings.</p>
      {setup?.profile === 'existing' && <p role='status'>Settings from an earlier version or a partly reset profile were found. They are kept and shown below; the setup turns nothing on by itself.</p>}
      {setup?.notice && <p role='status'>{setup.notice}</p>}
      <ol className='go-first-run-steps'>
        <li aria-label='Journal folder'>
          <h3>Journal folder</h3>
          {source === null && <p>Looking for the Elite Dangerous journal…</p>}
          {source?.Error && <p role='alert'>{source.Error}</p>}
          {journalFound && <p>Found: <code>{source.Directory}</code>{source.Override ? ' (chosen by you)' : ' (found automatically)'}</p>}
          {source && !journalFound && !source.Error && <p>No journal folder was found yet. Start Elite Dangerous once, or choose the folder yourself.</p>}
          {journalFound && !changeJournal && <button aria-pressed={journalConfirmed} disabled={journalConfirmed} onClick={() => setJournalConfirmed(true)}>{journalConfirmed ? 'Journal folder confirmed' : 'Use this folder'}</button>}
          <button aria-expanded={changeJournal} onClick={() => setChangeJournal(!changeJournal)}>{changeJournal ? 'Done' : 'Choose another folder'}</button>
          {changeJournal && <JournalSettings {...props} settingsOnly />}
          {changeJournal && <button onClick={() => { setChangeJournal(false); setJournalConfirmed(false); journalAction('status').then(setSource).catch(() => {}) }}>Check the folder again</button>}
        </li>
        <li aria-label='Commander'>
          <h3>Commander</h3>
          <GoAccounts {...props} launcher onState={setAccounts} />
          {accounts && commanders === 0 && <p>No commander was found in the journal yet. You can finish now and choose your commander in the launcher after your first game session.</p>}
          {commander && <button aria-pressed={commanderConfirmed} disabled={commanderConfirmed} onClick={() => setConfirmedFID(commander.fid)}>{commanderConfirmed ? `${commander.name || 'Commander'} confirmed` : `Use ${commander.name || 'this commander'}`}</button>}
        </li>
        <li aria-label='External services'>
          <h3>External services <small>optional</small></h3>
          <p>Read lets ERIDION ask a service for information. Write shares the live gameplay categories you choose, only during a game session you share from the launcher; journal history is never sent. Leave a service off to skip it.</p>
          {!commanderConfirmed && commanders > 0 && <p role='status'>Confirm your commander first: permissions belong to the commander.</p>}
          <div className='go-provider-settings'>
            {[...services].sort((a, b) => order.indexOf(a.capability.id) - order.indexOf(b.capability.id)).map(v => {
              const id = v.capability.id
              return (
                <article key={id} data-service={id}>
                  <button className='go-provider-heading' aria-expanded={open === id} disabled={!commanderConfirmed && commanders > 0} onClick={() => setOpen(open === id ? '' : id)}>
                    <span>{providerNames[id] || id}</span><small>{serviceSummary(v)}</small>
                  </button>
                  {open !== id && <p className='go-setting-help'>{purposes[id]}</p>}
                  {open === id && <CompactProvider value={v} sendEvent={sendEvent} refresh={refreshServices} />}
                </article>
              )
            })}
          </div>
        </li>
      </ol>
      {error && <p role='alert'>{error}</p>}
      <div className='go-launcher-actions'>
        <button disabled={busy || !ready} onClick={finish}>{busy ? 'Saving…' : 'Finish setup'}</button>
      </div>
      {!ready && <p className='go-setting-help'>Confirm the journal folder and the commander to finish.</p>}
    </section>
  )
}
