import { useEffect, useState } from 'react'
import { visibleInterval } from '../lib/visible-interval'

// Owner-attested live sessions (publication trust model, option B; 12
// December). Shown in the launcher only when a service has upload consent.
// Nothing is sent until the owner shares the current game session; sharing
// ends with the game session. 13 December: Live is the only publication
// timing; sharing is the authorization.
const RISK = 'Share this game session?\n\nFrom now on, ERIDION automatically uploads eligible live observations from this game session to the services you enabled for uploads, in the categories you selected. Journal history and earlier sessions are never sent.\n\nERIDION cannot prove that the game wrote each event: while sharing, a program copying or editing journal files at the same time could be reported as your gameplay. Share only while you are playing.'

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
  // 19 December (maintainer request): no sentence while uploads wait for a
  // game session; the Share button appears when there is one to share.
  if (session.state === 'waiting' && !session.ended && !error) return null
  const act = async (name, args) => {
    setBusy(true)
    setError('')
    try { setSession(await props.sendEvent(name, args)) } catch (failure) { setError(failure.message) } finally { setBusy(false) }
  }
  return (
    <div className='go-publication-session' data-publication-session={session.state}>
      {session.state === 'sharing' && <><span role='status'>Sharing this game session{session.commander ? ' · CMDR ' + session.commander : ''}</span> <button disabled={busy} onClick={() => act('stopGoPublicationSession', {})}>Stop sharing</button></>}
      {session.state === 'offered' && <button disabled={busy} onClick={() => { if (window.confirm(RISK)) act('shareGoPublicationSession', { id: session.id, confirm: true }) }}>Share this game session</button>}
      {session.state !== 'sharing' && session.ended && <small role='status'> · Sharing ended: {session.ended}{session.state === 'offered' ? '. This new game session needs your confirmation before anything is sent.' : ''}</small>}

      {error && <small role='alert'> {error}</small>}
    </div>
  )
}
