import { useEffect, useState } from 'react'
import { visibleInterval } from '../lib/visible-interval'

// Owner-attested live sessions (publication trust model, option B; 12
// December). Shown in the launcher only when a service has upload consent.
// Nothing is sent until the owner shares the current game session; sharing
// ends with the game session.
const RISK = 'Share this game session?\n\nERIDION sends the events the game writes from now on to the services you enabled for uploads. Journal history is never sent.\n\nERIDION cannot prove that the game wrote each event: while sharing, a program copying or editing journal files at the same time could be reported as your gameplay. Share only while you are playing.'

export default function PublicationSession (props) {
  const [session, setSession] = useState(null)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  useEffect(() => {
    let active = true
    const update = () => props.sendEvent('getGoPublicationSession').then(v => { if (active) setSession(v) }).catch(() => {})
    update()
    const stop = visibleInterval(update, 5000)
    return () => { active = false; stop() }
  }, [props.sendEvent])
  if (!session?.uploads || session.state === 'unavailable') return null
  const act = async (name, args) => {
    setBusy(true)
    setError('')
    try { setSession(await props.sendEvent(name, args)) } catch (failure) { setError(failure.message) } finally { setBusy(false) }
  }
  return (
    <div className='go-publication-session' data-publication-session={session.state}>
      {session.state === 'sharing' && <><span role='status'>Sharing this game session{session.commander ? ' · CMDR ' + session.commander : ''}</span> <button disabled={busy} onClick={() => act('stopGoPublicationSession', {})}>Stop sharing</button></>}
      {session.state === 'offered' && <button disabled={busy} onClick={() => { if (window.confirm(RISK)) act('shareGoPublicationSession', { id: session.id, confirm: true }) }}>Share this game session</button>}
      {session.state === 'waiting' && <span>Uploads wait for a game session to share</span>}
      {session.state !== 'sharing' && session.ended && <small role='status'> · Sharing ended: {session.ended}{session.state === 'offered' ? '. This new game session needs your confirmation before anything is sent.' : ''}</small>}
      {/* 13 December: the commander's publication timing holds every live
          upload unless it is Live, also while sharing. */}
      {session.policy && session.policy !== 'Live' && <p role='alert' className='go-publication-policy'>Nothing is sent: this commander's publication timing is {session.policy}. Change it under Settings › Advanced › Maintenance tools › Exploration publication policy (it applies to every upload).</p>}
      {error && <small role='alert'> {error}</small>}
    </div>
  )
}
