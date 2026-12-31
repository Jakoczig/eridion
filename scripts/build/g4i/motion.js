import { useEffect, useRef, useState } from 'react'
import { useRouter } from 'next/router'
import { useSocket, sendEvent, eventListener } from 'lib/socket'
import { EridionEmblem } from 'components/loader'
import { CYCLE_MS, FADE_MS, redirectStub, shouldTransition, startupState, welcomeName } from 'lib/g4i-motion-state'

// ERIDION terminal motion (14 December 2026, the maintainer's approved
// concept). Both presentations reuse the one animated emblem
// (components/loader): the startup presentation once per freshly loaded
// terminal document, and one animation cycle over the page content on each
// actual page change. Neither blocks input, delays data, navigation or the
// connection, or covers the LandingPad assistance (z-index below it).
// Automated visual suites set window.ERIDION_AUTOMATION_NO_MOTION before any
// page script, except the motion suite itself; it is not a setting.

let startupFinished = false // once per document; reconnects never replay it

const automation = () => typeof window !== 'undefined' && window.ERIDION_AUTOMATION_NO_MOTION === true
function reducedMotion () {
  try { return window.matchMedia('(prefers-reduced-motion: reduce)').matches } catch { return false }
}
function mark (name, value) {
  try { document.documentElement.dataset[name] = String(value) } catch {}
}

export default function G4IMotion () {
  const router = useRouter()
  if (router.pathname === '/launcher') return null
  return (
    <>
      <StartupPresentation />
      <PageTransition />
    </>
  )
}

function StartupPresentation () {
  const { connected } = useSocket()
  const [view, setView] = useState(() => ({ phase: startupFinished ? 'gone' : 'initializing', successAt: 0, name: null }))
  const startedAt = useRef(0)
  const prepared = useRef(false)
  const name = useRef(null)
  const pairing = useRef(false)
  const connectedRef = useRef(connected)
  connectedRef.current = connected

  // The initial data: the host's verified commander projection. A new
  // account epoch (every connection announces one) asks again, so no
  // earlier identity is ever welcomed.
  useEffect(() => {
    if (startupFinished || !connected) return
    let active = true
    const load = () => {
      prepared.current = false
      sendEvent('getGoCommanderOverview', {})
        .then(v => { if (active) { name.current = welcomeName(v?.name); prepared.current = true } })
        .catch(() => { if (active) { name.current = null; prepared.current = true } })
    }
    load()
    const stop = eventListener('accountEpoch', load)
    return () => { active = false; stop?.() }
  }, [connected])

  useEffect(() => {
    if (startupFinished) return
    if (automation()) {
      startupFinished = true
      mark('eridionStartup', 'gone')
      setView(v => ({ ...v, phase: 'gone' }))
      return
    }
    startedAt.current = Date.now()
    const onPairing = () => { pairing.current = true }
    window.addEventListener('eridion:pairing-required', onPairing)
    let successAt = 0
    let finishing = 0
    const tick = window.setInterval(() => {
      if (finishing) return
      const next = startupState({ now: Date.now(), startedAt: startedAt.current, connected: connectedRef.current, prepared: prepared.current, successAt, pairing: pairing.current })
      successAt = next.successAt
      mark('eridionStartup', next.phase)
      if (next.phase === 'done') {
        startupFinished = true
        finishing = window.setTimeout(() => { mark('eridionStartup', 'gone'); setView(v => ({ ...v, phase: 'gone' })) }, reducedMotion() ? 0 : FADE_MS)
      }
      setView(v => (v.phase === next.phase && v.successAt === successAt ? v : { phase: next.phase, successAt, name: name.current }))
    }, 100)
    return () => {
      window.clearInterval(tick)
      window.clearTimeout(finishing)
      window.removeEventListener('eridion:pairing-required', onPairing)
    }
  }, [])

  if (view.phase === 'gone') return null
  const success = view.phase === 'success' || (view.phase === 'done' && view.successAt)
  const status = success ? 'Success' : view.phase === 'waiting' ? 'Waiting for host' : 'Initializing'
  return (
    <div className={'eridion-startup' + (view.phase === 'done' ? ' eridion-startup--done' : '')} data-phase={view.phase} role='status' aria-live='polite'>
      <div className='eridion-startup__content'>
        <div className='eridion-startup__emblem'><EridionEmblem id='eridion-startup-glow' still={!!success} /></div>
        <h1 className='eridion-startup__title'>ERIDION<span>Terminal</span></h1>
        <p className={'eridion-startup__status eridion-startup__status--' + (success ? 'success' : view.phase)}>{status}</p>
        <div className='eridion-startup__greeting' aria-hidden={!success}>
          {success && view.name && <><span>Welcome back, Commander</span><strong>{view.name}</strong></>}
          {success && !view.name && <span>Connected to ERIDION</span>}
        </div>
      </div>
    </div>
  )
}

// 15 December: one emblem, one place. The transition's emblem sits where
// the page loader's does (the content area); once faded in, the loader's
// copy is hidden (html[data-eridion-transition=on]). When the page still
// prepares its data at the end of the cycle, the transition keeps its
// emblem until the page is ready, so the emblem never moves, doubles or
// restarts. A newer page change restarts the timing on the same element.
const FADE_IN_MS = 200
const FADE_OUT_MS = 200
function pageLoading () {
  const loader = document.getElementById('loader')
  return !!loader && loader.closest('.layout') !== null && loader.style.opacity !== '' && Number(loader.style.opacity) > 0
}

function PageTransition () {
  const router = useRouter()
  const [run, setRun] = useState(null) // { id, out }
  const previous = useRef(null)
  const count = useRef(0)
  const timers = useRef([])

  useEffect(() => {
    previous.current = router.asPath
    const clear = () => { timers.current.forEach(t => window.clearTimeout(t)); timers.current = [] }
    const later = (fn, ms) => timers.current.push(window.setTimeout(fn, ms))
    const changed = url => {
      const from = previous.current
      if (!redirectStub(url)) previous.current = url
      if (automation() || !shouldTransition(from, url, { startup: !startupFinished, reducedMotion: reducedMotion() })) return
      count.current++
      mark('eridionTransitions', count.current)
      const id = count.current
      const running = !!document.querySelector('.eridion-transition')
      clear()
      setRun({ id, out: false })
      if (running) mark('eridionTransition', 'on')
      else {
        mark('eridionTransition', 'in')
        later(() => mark('eridionTransition', 'on'), FADE_IN_MS)
      }
      const finish = () => {
        if (pageLoading()) { later(finish, 100); return }
        setRun(r => (r && r.id === id ? { ...r, out: true } : r))
        later(() => {
          setRun(r => (r && r.id === id ? null : r))
          try { delete document.documentElement.dataset.eridionTransition } catch {}
        }, FADE_OUT_MS)
      }
      later(finish, CYCLE_MS - FADE_OUT_MS)
    }
    router.events.on('routeChangeComplete', changed)
    return () => { clear(); router.events.off('routeChangeComplete', changed) }
  }, [])

  if (!run) return null
  return (
    <div className={'eridion-transition' + (run.out ? ' eridion-transition--out' : '')} data-eridion-transition={run.id} aria-hidden='true'>
      <EridionEmblem id='eridion-transition-glow' />
    </div>
  )
}
