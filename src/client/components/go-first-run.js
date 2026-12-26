import { useEffect, useRef, useState } from 'react'
import { ACHERNAR, MIRROR, RIVER, STARS, WINGS } from './loader'
import { journalAction } from './go-journal-status'

// First launch (22 December 2026): the maintainer's approved concept
// (eridion-first-launch-concept.html) on the real host. One page per
// question; the layout, wording and styles are the concept's
// (css/panels/go-first-launch.css). The host decides what is true (checks,
// verified commander, completion) and every choice goes through the same
// requests as Settings, when the player continues from its page. On a new
// profile the host proposes the services (proposalOf): their page shows
// everything preselected, and nothing is allowed until the player continues
// from it. API keys live in this component's memory until the page is
// left, never in browser storage.

const STAGES = ['Checks', 'Commander', 'Services', 'Routing', 'Galaxy', 'Finish']

// The concept's order and texts. What a service supports, and whether it is
// available, comes from the host's capabilities.
export const SERVICES = [
  { id: 'frontier', name: 'Frontier', description: 'Connect your Elite Dangerous account to read official commander, ship, station and Community Goals information.', read: 'Official account and station information.' },
  { id: 'edsm', name: 'EDSM account', description: 'Keep your personal flight log and contribute exploration discoveries to the Elite Dangerous Star Map.', read: 'Retrieve your flight log.', write: 'Share selected gameplay events.' },
  { id: 'edsm-reference', name: 'EDSM public reference', description: 'Find nearby systems, known stars, stations and local map information from the public EDSM catalogue.', read: 'Public system and station data.' },
  { id: 'edastro', name: 'EDAstro', description: 'Explore community galaxy data and optionally contribute biological discoveries or fleet carrier observations.', read: 'Galaxy and system references.', write: 'Share selected discoveries and carrier data.' },
  { id: 'eddn', name: 'EDDN', description: 'Help keep community market, station and exploration databases up to date by contributing live observations.', write: 'Send selected public observations.' },
  { id: 'inara', name: 'Inara', description: 'Keep your Inara commander profile up to date and retrieve account information for your terminal.', read: 'Retrieve your commander profile.', write: 'Share selected commander updates.' },
  { id: 'spansh', name: 'Spansh', description: 'Search known systems, bodies and stations and calculate efficient long-distance routes.', read: 'System references and route calculations.' },
  { id: 'elitebgs', name: 'EliteBGS', description: 'Check faction influence, system states and background simulation observations.', read: 'Public faction and system data.' },
  { id: 'raven', name: 'Raven', description: 'Look up community colonisation projects and their reported progress.', read: 'Public project and system data.' },
  { id: 'canonn', name: 'Canonn', description: 'Find community science references, including biological, Guardian and Thargoid observations.', read: 'Public science reference data.' }
]
const CATEGORY = { loadout: 'Ship loadout', carrier: 'Carrier data', carrier_destination: 'Carrier destination' }
const keyLabel = v => v ? v.charAt(0).toUpperCase() + v.slice(1) : 'Empty'
const categoryLabel = id => CATEGORY[id] || (id.charAt(0).toUpperCase() + id.slice(1).replaceAll('_', ' '))

// The boot composition stays until the ignition has finished (about 2 s),
// counted from when it became visible;
// the checks themselves are shown as they are, whenever they finish.
const BOOT_MS = 3200
const BOOT_REDUCED_MS = 1200
const COMPLETE_MS = 2600

// whenVisible calls back once the player can see the page: the document is
// visible (the native window shows its web view only after loading), it has
// painted twice, and a moment has passed for the window itself to appear. A
// web view that never reports this does not hold up the setup.
const SETTLE_MS = 250
const NEVER_VISIBLE_MS = 10000
export function whenVisible (callback, env = typeof document === 'undefined' ? null : { document, frame: f => window.requestAnimationFrame(f) }) {
  if (!env) { callback(); return () => {} }
  const { document: doc, frame } = env
  let over = false; let attempt = 0; let settle
  const finish = () => { if (!over) { stop(); callback() } }
  const begin = () => {
    const mine = ++attempt // hidden again meanwhile: start over
    clearTimeout(settle)
    if (doc.visibilityState === 'hidden') return
    const current = f => () => { if (!over && mine === attempt) f() }
    frame(current(() => frame(current(() => { settle = setTimeout(finish, SETTLE_MS) }))))
  }
  const limit = setTimeout(finish, NEVER_VISIBLE_MS)
  const stop = () => { over = true; clearTimeout(limit); clearTimeout(settle); doc.removeEventListener('visibilitychange', begin) }
  doc.addEventListener('visibilitychange', begin)
  begin()
  return stop
}

const reducedMotion = () => typeof window !== 'undefined' && !!window.matchMedia?.('(prefers-reduced-motion: reduce)').matches
const wait = ms => new Promise(resolve => setTimeout(resolve, ms))

// ---- Rules (pure; tested) -------------------------------------------------

// selectedCommander is the commander whose permissions the setup edits.
export function selectedCommander (accounts) {
  const cards = accounts?.cards || []
  if (!accounts || accounts.choiceRequired || accounts.defaultRequired) return null
  if (accounts.settings?.multiple) return cards.find(c => c.active) || null
  return cards.find(c => c.default) || (!accounts.settings?.defaultFID && cards.find(c => c.active)) || null
}

// afterChecks: the page the checks lead to; '' while they are still running
// or could not be done (the boot page says which).
export function afterChecks (checks, accounts) {
  if (!checks || checks.game === 'checking' || checks.game === 'failed') return ''
  if (checks.game !== 'verified') return 'no-game'
  if (checks.journal === 'checking' || checks.journal === 'failed') return ''
  if (checks.journal !== 'verified') return 'no-journal'
  if (checks.commanders === 'none') return 'no-commander'
  if (checks.commanders !== 'found' || !accounts?.cards?.length) return ''
  return accounts.cards.length > 1 || !selectedCommander(accounts) ? 'commander' : 'portrait'
}

// resumeAt: where an interrupted setup continues. The commander always comes
// first when it is not resolved; an unknown page starts over.
export function resumeAt (step, first, services) {
  if (first !== 'portrait' && first !== 'commander') return first
  if (!step || step === 'commander' || step === 'portrait') return first
  if (step.startsWith('service:') && !services.some(s => 'service:' + s.id === step)) return first
  return step === 'bindings' ? 'routing' : step
}

// previous: Back, in the fixed order of the pages.
export function previous (screen, { services, several }) {
  switch (screen) {
    case 'journal': return 'no-journal'
    case 'portrait': return several ? 'commander' : ''
    case 'services': return 'portrait'
    case 'routing': return services.length ? 'service:' + services[services.length - 1].id : 'services'
    case 'bindings': return 'routing'
    case 'galaxy': return 'routing'
    case 'finish': return 'galaxy'
  }
  const i = services.findIndex(s => 'service:' + s.id === screen)
  return i < 0 ? '' : i === 0 ? 'services' : 'service:' + services[i - 1].id
}

// draftOf: a stored permission as the page shows it. A paused one is off.
export function draftOf (config = {}) {
  const on = !config.paused
  return { read: !!config.read && on, upload: !!config.upload && on, categories: config.upload && on ? [...(config.categories || [])] : [] }
}

// proposalOf: what the page of a service preselects on a new profile, which
// is everything the service supports.
export function proposalOf (capability = {}) {
  return { read: !!capability.read?.length, upload: !!capability.upload?.length, categories: [...(capability.upload || [])] }
}

export function sameDraft (a, b) {
  return a.read === b.read && a.upload === b.upload && a.categories.length === b.categories.length && a.categories.every(c => b.categories.includes(c))
}

// serviceReady: Continue is possible. Write needs at least one category, and
// a permission that needs an account needs an accepted one.
export function serviceReady (id, draft, { connected, rejected }) {
  if (draft.upload && !draft.categories.length) return false
  return !needsAccount(id, draft) || (connected && !rejected)
}

export function needsAccount (id, draft) {
  return id === 'frontier' ? draft.read : ['edsm', 'inara'].includes(id) && (draft.read || draft.upload)
}

// keyCheck: what a finished account check says about the entered key.
export function keyCheck (status) {
  if (status === 'success') return 'accepted'
  if (status === 'auth_rejected') return 'rejected'
  if (status === 'network_unavailable' || status === 'provider_error') return 'unavailable'
  return 'saved' // not checked now (for example a request limit)
}

export function bootLines (checks) {
  const state = v => v === 'verified' ? ['done', 'Detected'] : v === 'not_found' ? ['failed', 'Not found'] : v === 'failed' ? ['failed', 'Check failed'] : ['active', 'Checking']
  const lines = [['Elite Dangerous installation', ...state(checks?.game)]]
  if (checks?.game === 'verified') lines.push(['Journal files', ...state(checks.journal)])
  if (checks?.game === 'verified' && checks.journal === 'verified') {
    if (checks.commanders === 'reading') lines.push(['Commander', 'active', 'Reading journals'])
    if (checks.commanders === 'failed') lines.push(['Commander', 'failed', 'Check failed'])
  }
  return lines
}

export function bootProgress (checks) {
  if (checks?.game !== 'verified') return 35
  if (checks.journal !== 'verified') return 72
  return checks.commanders === 'reading' ? 88 : 100
}

// ---- Artwork of the concept ----------------------------------------------

const random = seed => () => { seed = (seed * 1664525 + 1013904223) >>> 0; return seed / 4294967296 }

function fit (canvas) {
  const r = canvas.getBoundingClientRect(); const d = Math.min(window.devicePixelRatio || 1, 2)
  canvas.width = Math.max(1, Math.floor(r.width * d)); canvas.height = Math.max(1, Math.floor(r.height * d))
  const ctx = canvas.getContext('2d')
  if (!ctx) return null
  ctx.scale(d, d)
  ctx.clearRect(0, 0, r.width, r.height)
  return { ctx, w: r.width, h: r.height }
}

function drawSpace (canvas) {
  const c = fit(canvas)
  if (!c) return
  const { ctx, w, h } = c; const r = random(537)
  for (let n = 0; n < 240; n++) {
    const x = r() * w; const y = r() * h; const rad = 0.25 + r() * 0.75; const a = 0.12 + r() * 0.5
    ctx.fillStyle = 'rgba(155,207,230,' + a + ')'; ctx.beginPath(); ctx.arc(x, y, rad, 0, Math.PI * 2); ctx.fill()
  }
  for (let n = 0; n < 25; n++) {
    const x = r() * w; const y = r() * h
    ctx.strokeStyle = 'rgba(225,176,112,' + (r() * 0.12) + ')'; ctx.beginPath(); ctx.moveTo(x - 3, y); ctx.lineTo(x + 3, y); ctx.moveTo(x, y - 3); ctx.lineTo(x, y + 3); ctx.stroke()
  }
}

// An illustration, not a dataset (the concept's own drawing).
function drawGalaxy (canvas) {
  const c = fit(canvas)
  if (!c) return
  const { ctx, w, h } = c; const r = random(42); const cx = w * 0.5; const cy = h * 0.49; const R = Math.min(w, h) * 0.43
  const glow = ctx.createRadialGradient(cx, cy, 1, cx, cy, R * 0.58)
  glow.addColorStop(0, '#e7c68b40'); glow.addColorStop(0.15, '#cd814318'); glow.addColorStop(1, '#0b172300')
  ctx.fillStyle = glow; ctx.fillRect(0, 0, w, h)
  for (let i = 0; i < 16500; i++) {
    const arm = Math.floor(r() * 4); const rr = Math.pow(r(), 0.82) * R; const spread = (r() - 0.5) * (1.08 + rr / R * 0.35); const theta = arm * Math.PI / 2 + rr / R * 5.7 + spread
    const noise = (r() - 0.5) * R * 0.12; const x = cx + Math.cos(theta) * (rr + noise); const y = cy + Math.sin(theta) * (rr + noise) * 0.80; const center = 1 - rr / R
    ctx.fillStyle = r() > 0.79 ? 'rgba(246,175,97,' + (0.10 + center * 0.25) + ')' : 'rgba(126,199,230,' + (0.10 + center * 0.17) + ')'
    ctx.fillRect(x, y, 0.6 + r() * 0.8, 0.6 + r() * 0.8)
  }
  for (let i = 0; i < 160; i++) {
    const x = cx + (r() - 0.5) * 2 * R; const y = cy + (r() - 0.5) * 1.6 * R
    ctx.fillStyle = 'rgba(164,215,236,.45)'; ctx.fillRect(x, y, 1, 1)
  }
  const p = [[0.25, 0.65], [0.34, 0.57], [0.40, 0.56], [0.46, 0.51], [0.5, 0.49], [0.57, 0.43], [0.63, 0.37]]
  ctx.beginPath(); ctx.strokeStyle = '#fa9600e0'; ctx.lineWidth = 1.6
  p.forEach(([x, y], i) => i ? ctx.lineTo(x * w, y * h) : ctx.moveTo(x * w, y * h)); ctx.stroke()
  p.forEach(([x, y], i) => { ctx.beginPath(); ctx.arc(x * w, y * h, i === 0 || i === p.length - 1 ? 3 : 2, 0, 2 * Math.PI); ctx.fillStyle = '#ffbb65'; ctx.fill() })
  ctx.beginPath(); ctx.strokeStyle = '#d9f6ff'; ctx.arc(p[0][0] * w, p[0][1] * h, 7, 0, 2 * Math.PI); ctx.stroke()
}

function Drawing ({ draw, className, page }) {
  const ref = useRef(null)
  useEffect(() => {
    if (!ref.current || typeof window === 'undefined') return
    let timer
    const paint = () => { if (ref.current) draw(ref.current) }
    const resized = () => { clearTimeout(timer); timer = setTimeout(paint, 80) }
    paint()
    window.addEventListener('resize', resized)
    return () => { clearTimeout(timer); window.removeEventListener('resize', resized) }
  }, [draw, page])
  return <canvas ref={ref} className={className} aria-hidden='true' />
}

// The approved emblem: seven stars and the radiant eighth ignite in river
// order (450 ms, then every 150 ms); route and wings appear together after
// the last one (1.7 s). The geometry and colours are the page loader's.
// The ignition plays once: a later visit to the page shows it complete.
export function BootEmblem ({ still = false }) {
  const ignite = i => ({ '--ignite-delay': 450 + 150 * i + 'ms' })
  return (
    <svg className={'efl-boot-emblem' + (still ? ' efl-still' : '')} viewBox='0 0 1000 1000' preserveAspectRatio='xMidYMid meet' role='img' aria-label='ERIDION stellar river emblem'>
      <g className='efl-boot-reveal' fill='#FA9600'>
        {WINGS.map(([d]) => <path key={'l' + d} d={d} />)}
        <g transform={MIRROR}>{WINGS.map(([d]) => <path key={'r' + d} d={d} />)}</g>
      </g>
      <polyline className='efl-boot-reveal' points={RIVER} fill='none' stroke='#8CCFE9' strokeWidth='19' strokeLinecap='round' strokeLinejoin='round' />
      <g fill='#D9F6FF'>{STARS.map(([cx, cy, r], i) => <circle key={cy} className='efl-boot-star' style={ignite(i)} cx={cx} cy={cy} r={r} />)}</g>
      <path className='efl-boot-star' style={ignite(STARS.length)} d={ACHERNAR} fill='#D9F6FF' />
    </svg>
  )
}

// ---- Setup ----------------------------------------------------------------

export default function GoFirstRun ({ sendEvent, setup, onDone }) {
  const [host, setHost] = useState(setup || {})
  const [screen, setScreen] = useState('boot')
  const [accounts, setAccounts] = useState(null)
  const [portrait, setPortrait] = useState('')
  const [providers, setProviders] = useState([])
  const [drafts, setDrafts] = useState({})
  const [key, setKey] = useState({ commander: null, apiKey: '' })
  const [editing, setEditing] = useState(false)
  const [account, setAccount] = useState({}) // id: checking, waiting, accepted, rejected, unavailable, saved, pending, declined
  const [routing, setRouting] = useState(null)
  const [preview, setPreview] = useState(null)
  const [input, setInput] = useState(false)
  const [bindings, setBindings] = useState('idle') // idle, running, failed; otherwise the preview decides
  const [galaxy, setGalaxy] = useState(null)
  const [path, setPath] = useState('')
  const [chosen, setChosen] = useState('')
  const [visible, setVisible] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const mounted = useRef(true)
  const main = useRef(null)
  const started = useRef(0)
  const page = useRef('boot')
  const revisited = useRef(false)
  const entry = useRef({}) // each service's permission when its page opened
  const entered = useRef({}) // services whose key was entered in this setup

  // A commander change on the host answers older requests with an error;
  // they are asked again for the new commander.
  const ask = async (name, message = {}, timeout) => {
    for (let i = 0; ; i++) {
      try { return await sendEvent(name, message, timeout) } catch (e) {
        if (i >= 5 || !/Commander changed/.test(e.message || '')) throw e
        await wait(250)
      }
    }
  }
  const services = SERVICES.filter(s => providers.some(p => p.capability.id === s.id))
  const providerOf = id => providers.find(p => p.capability.id === id)
  const several = (accounts?.cards?.length || 0) > 1
  const commander = selectedCommander(accounts)

  const go = next => {
    page.current = next
    setError(''); setBusy(false)
    if (next !== screen) { setKey({ commander: null, apiKey: '' }); setEditing(false) }
    setScreen(next)
    if (/^(commander|portrait|services|service:.+|routing|bindings|galaxy|finish)$/.test(next)) ask('setGoSetupStep', { step: next }).catch(() => {})
  }
  const run = async (work, message = 'This did not work. Please try again.') => {
    setBusy(true); setError('')
    try { return await work() } catch (e) { if (mounted.current) setError(e.message || message) } finally { if (mounted.current) setBusy(false) }
  }
  // revisit shows the checks again, long enough to be read.
  const revisit = () => { revisited.current = true; started.current = Date.now() - BOOT_MS + 900; go('boot') }
  const loadAccounts = async () => { const v = await ask('getGoAccounts'); if (mounted.current) setAccounts(v); return v }
  const loadProviders = async () => { const v = await ask('getGoProviders'); if (mounted.current) setProviders(v); return v }

  useEffect(() => { mounted.current = true; return () => { mounted.current = false } }, [])
  // The welcome animation begins when the window shows it, and its time
  // counts from there. What the window reports goes to the local log.
  useEffect(() => {
    const opened = Date.now()
    return whenVisible(() => {
      started.current = Date.now()
      setVisible(true)
      if (typeof document === 'undefined') return
      ask('reportGoLauncherDisplay', { reducedMotion: reducedMotion(), width: window.innerWidth, height: window.innerHeight, scale: window.devicePixelRatio || 1, waitedMs: started.current - opened }).catch(() => {})
    })
  }, [])
  useEffect(() => {
    if (typeof window === 'undefined') return
    main.current?.focus?.({ preventScroll: true })
    main.current?.closest?.('.efl')?.scrollTo?.(0, 0)
  }, [screen])

  // The checks: followed while the boot page shows them.
  useEffect(() => {
    if (screen !== 'boot') return
    let active = true; let timer
    const follow = async () => {
      try {
        const v = await sendEvent('getGoSetup')
        if (!active) return
        setHost(v)
        const a = v.checks?.commanders === 'found' ? await loadAccounts() : null
        const next = afterChecks(v.checks, a)
        const left = (reducedMotion() ? BOOT_REDUCED_MS : BOOT_MS) - (started.current ? Date.now() - started.current : 0)
        if (next && left <= 0) {
          const list = next === 'commander' || next === 'portrait' ? await loadProviders() : []
          if (active) go(resumeAt(v.step, next, SERVICES.filter(s => list.some(p => p.capability.id === s.id))))
          return
        }
        timer = setTimeout(follow, next ? Math.max(50, left) : 500)
      } catch { if (active) timer = setTimeout(follow, 1000) }
    }
    follow()
    return () => { active = false; clearTimeout(timer) }
  }, [screen, sendEvent])

  // The selected commander's own portrait, in full size.
  useEffect(() => {
    if (screen !== 'portrait') return
    let active = true
    ask('getGoCommanderOverview').then(v => { if (active) setPortrait(v?.avatar || '') }).catch(() => {})
    return () => { active = false }
  }, [screen, commander?.fid])

  // Routing: whether this computer supports it, and its current permission.
  useEffect(() => {
    if (screen !== 'routing' && screen !== 'finish' && screen !== 'bindings') return
    let active = true
    ask('getG4FGameSettings').then(v => { if (active) { setRouting(v); setInput(!!v.config?.enabled) } }).catch(() => { if (active) setRouting({ supported: false }) })
    if (screen === 'finish') ask('previewG4FTargeting').then(v => { if (active) setPreview(v) }).catch(() => {})
    return () => { active = false }
  }, [screen])

  // ---- Actions
  const close = () => run(() => sendEvent('desktopAction', { action: 'quit' }), 'Close the ERIDION window to quit.')
  const recheck = () => run(async () => { setHost(await ask('checkGoSetup')); revisit() })
  const locate = () => run(async () => {
    const v = await ask('chooseGoGameFolder', {}, 0)
    setHost(v)
    if (v.checks?.game !== 'not_found' && v.checks?.game !== 'failed') revisit()
  })
  const browse = () => run(async () => {
    const v = await ask('chooseGoJournalFolder', {}, 0)
    if (!v.directory) return
    setPath(v.directory)
    if (v.error) setError(v.error)
  })
  const saveJournal = () => run(async () => {
    await journalAction('selectDir', { directory: path.trim() })
    setHost(await ask('checkGoSetup'))
    revisit()
  })
  const saveCommander = () => run(async () => {
    const fid = chosen || commander?.fid
    const multiple = !!accounts?.settings?.multiple
    if (!commander || commander.fid !== fid) {
      const v = await sendEvent('setGoAccounts', multiple ? { multiple, selected: fid } : { multiple, selected: '', default: fid })
      setAccounts(v)
      if (typeof window !== 'undefined') window.dispatchEvent(new Event('eridion-account-changed'))
    }
    // Permissions belong to the commander: read the selected one's own.
    setDrafts({}); setAccount({}); entry.current = {}
    await loadProviders()
    setHost(await ask('getGoSetup'))
    go('portrait')
  })
  const changePortrait = remove => run(async () => {
    await ask(remove ? 'removeGoAvatar' : 'chooseGoAvatar', { fid: commander?.fid }, 0)
    const v = await ask('getGoCommanderOverview')
    setPortrait(v?.avatar || '')
  })

  const proposed = id => !!host.proposals?.includes(id)
  const draftFor = id => drafts[id] || (proposed(id) ? proposalOf(providerOf(id)?.capability) : draftOf(providerOf(id)?.config))
  const remember = id => { if (!entry.current[id]) entry.current[id] = providerOf(id)?.config || {} }
  // decide records that the player answered this page, before the answer is
  // stored: from then on nothing is proposed for the service again.
  const decide = async id => {
    if (!proposed(id)) return
    await ask('setGoSetupStep', { step: 'service:' + id, decided: true })
    setHost(h => ({ ...h, proposals: h.proposals.filter(x => x !== id) }))
  }
  const edit = (id, change) => { remember(id); setDrafts(d => ({ ...d, [id]: { ...draftFor(id), ...change } })) }
  // saveService stores the page's permission, and only when it changed: an
  // unchanged service causes no request at all.
  const saveService = async (id, draft) => {
    const config = providerOf(id)?.config || {}
    if (sameDraft(draft, draftOf(config))) return
    const next = { ...config, paused: false, read: draft.read, upload: draft.upload, categories: draft.upload ? draft.categories : [] }
    setProviders(await ask('configureGoProvider', { id, config: next }))
  }
  const forget = id => setDrafts(d => { const next = { ...d }; delete next[id]; return next })
  const nextService = id => { const i = services.findIndex(s => s.id === id); return i + 1 < services.length ? 'service:' + services[i + 1].id : 'routing' }
  const continueService = id => run(async () => {
    const draft = draftFor(id)
    setDrafts(d => ({ ...d, [id]: draft })) // kept if storing it fails
    await decide(id)
    await saveService(id, draft)
    forget(id)
    go(nextService(id))
  })
  // Skip leaves the service as it was before this page: off, or an earlier
  // permission. A key that was entered here and refused is not kept.
  const skipService = id => run(async () => {
    const before = entry.current[id]
    await decide(id)
    if (entered.current[id] && account[id] !== 'accepted') await ask('disconnectGoProvider', { id, remove: true })
    if (before) await ask('configureGoProvider', { id, config: before })
    await loadProviders()
    delete entered.current[id]
    forget(id); setAccount(a => ({ ...a, [id]: undefined }))
    go(nextService(id))
  })
  // checkKey asks the service to accept the stored key; it needs Read. The
  // host spaces its requests, so a check may have to wait for its turn.
  const checkKey = async id => {
    const last = d => d?.services?.find(s => s.id === id)?.lastTest
    const set = v => { if (mounted.current) setAccount(a => ({ ...a, [id]: v })) }
    set('checking')
    const before = last(await ask('getGoDiagnostics'))?.at
    await ask('testGoService', { id })
    for (let i = 0; i < 150 && mounted.current && page.current === 'service:' + id; i++) {
      const d = await ask('getGoDiagnostics')
      const job = d.queue?.find(j => j.id === id)
      if (!job && last(d) && last(d).at !== before) { set(keyCheck(last(d).status)); return }
      if (!job && i > 2) { set('saved'); return }
      if (job?.state === 'waiting') set('waiting')
      await wait(1000)
    }
  }
  // Only Read is stored for the check; Write waits for Continue.
  const allowRead = id => saveService(id, { ...draftOf(providerOf(id)?.config), read: true })
  const saveKey = id => run(async () => {
    const draft = draftFor(id)
    remember(id)
    setDrafts(d => ({ ...d, [id]: draft }))
    await ask('setGoProviderCredential', { id, credential: { apiKey: key.apiKey.trim(), commander: (key.commander ?? commander?.name ?? '').trim() } })
    entered.current[id] = true
    await loadProviders()
    setEditing(false)
    if (!draft.read) { setAccount(a => ({ ...a, [id]: 'saved' })); return }
    await allowRead(id)
    checkKey(id).catch(() => { if (mounted.current) setAccount(a => ({ ...a, [id]: 'saved' })) })
  })
  const connect = () => run(async () => {
    const id = 'frontier'
    remember(id)
    await allowRead(id)
    setAccount(a => ({ ...a, [id]: 'pending' })); setEditing(false)
    try { await ask('connectGoFrontier') } catch (e) { setAccount(a => ({ ...a, [id]: 'declined' })); return }
    ;(async () => {
      while (mounted.current && page.current === 'service:' + id) {
        await wait(1500)
        const v = (await loadProviders().catch(() => [])).find(p => p.capability.id === id)
        if (!v || v.authorization === 'pending') continue
        setAccount(a => ({ ...a, [id]: v.authorization === 'connected' ? 'accepted' : 'declined' }))
        return
      }
    })()
  })
  const allowSpansh = () => run(() => saveService('spansh', { read: true, upload: false, categories: [] }))
  const checkBindings = () => run(async () => {
    setBindings('idle')
    const v = await ask('previewG4FTargeting')
    setPreview(v)
    setBindings(v.state === 'changes' && v.running ? 'running' : 'checked')
  })
  const applyBindings = () => run(async () => {
    try {
      await ask('setupG4FTargeting', { acknowledge: true, preview: preview.digest })
      setPreview(await ask('previewG4FTargeting'))
      setBindings('checked')
    } catch (e) {
      const v = await ask('previewG4FTargeting').catch(() => null)
      setBindings(v?.running ? 'running' : 'failed')
    }
  })
  const saveInput = async allowed => {
    if (!routing?.config || !!routing.config.enabled === allowed) return
    setRouting(await ask('setG4FGameSettings', { ...routing.config, enabled: allowed }))
  }
  const leaveBindings = allowed => run(async () => { if (allowed || !input) await saveInput(allowed); go('galaxy') })
  const chooseGalaxy = enabled => run(async () => { await ask('setGoSetupGalaxy', { enabled }); setGalaxy(enabled); go('finish') })
  const finish = () => run(async () => {
    const v = await ask('completeGoSetup')
    page.current = 'complete'
    setScreen('complete')
    setTimeout(() => { if (mounted.current) onDone?.(v) }, COMPLETE_MS)
  })

  // ---- Building blocks of the concept
  const btn = (label, onClick, style = 'primary', disabled = false) => <button type='button' className={'efl-btn efl-' + style} disabled={busy || disabled} onClick={onClick}>{label}</button>
  const alert = text => text ? <div className='efl-notice efl-error' role='alert'>{text}</div> : null
  const stage = ['no-game', 'not-installed', 'no-journal', 'run-game', 'journal'].includes(screen) ? 0 : ['no-commander', 'commander', 'portrait'].includes(screen) ? 1 : screen.startsWith('service') ? 2 : ['routing', 'bindings'].includes(screen) ? 3 : screen === 'galaxy' ? 4 : 5
  const back = previous(screen, { services, several })
  const layout = (content, primary = null) => (
    <>
      <header className='efl-header'>
        <div className='efl-brand'><img alt='' src='/eridion-logo.svg' /><div>ERIDION<span>TERMINAL</span></div></div>
        <div className='efl-header-right'><i className='efl-live-dot' /> First-time setup</div>
      </header>
      <main className='efl-shell' ref={main} tabIndex={-1}>{content}</main>
      <footer className='efl-footer'>
        <div>{back ? btn('← Back', () => go(back), 'subtle') : null}</div>
        <div className='efl-progress' aria-label='Setup progress'>{STAGES.map((s, i) => <div key={s} className={'efl-progress-item' + (i === stage ? ' efl-active' : i < stage ? ' efl-done' : '')} aria-current={i === stage ? 'step' : undefined}><i /><span>{s}</span></div>)}</div>
        <div className='efl-actions'>{primary}</div>
      </footer>
    </>
  )
  const center = ({ eyebrow, title, lead, actions, warning, extra, primary }) => layout(
    <section key={screen} className='efl-screen efl-center'>
      {eyebrow && <p className='efl-eyebrow'>{eyebrow}</p>}
      <h1>{title}</h1>
      {lead && <p className='efl-lead'>{lead}</p>}
      {warning && <div className='efl-status-glyph efl-warning-glyph' style={{ marginTop: '30px' }} aria-hidden='true'>!</div>}
      {extra}
      {alert(!extra && error)}
      {actions && <div className='efl-center-actions'>{actions}</div>}
    </section>, primary)
  const split = (left, right, primary) => layout(<section key={screen} className='efl-screen efl-split'><div>{left}</div>{right}</section>, primary)
  const row = actions => <div className='efl-center-actions' style={{ justifyContent: 'flex-start' }}>{actions}</div>
  const choice = (label, on, change) => (
    <div className='efl-choice' role='group' aria-label={label}>
      <button type='button' disabled={busy} aria-pressed={!on} className={on ? '' : 'efl-sel-off'} onClick={() => change(false)}>Off</button>
      <button type='button' disabled={busy} aria-pressed={on} className={on ? 'efl-sel-on' : ''} onClick={() => change(true)}>Allow</button>
    </div>
  )
  const permission = (title, text, on, change) => <div className='efl-permission'><div><div className='efl-perm-title'>{title}</div><div className='efl-perm-text'>{text}</div></div>{choice(title + ' permission', on, change)}</div>

  // ---- Pages
  const boot = () => {
    const checks = host.checks
    const failed = checks?.game === 'failed' || checks?.journal === 'failed' || checks?.commanders === 'failed'
    return (
      <main className={'efl-boot-shell' + (visible ? '' : ' efl-boot-held')} ref={main} tabIndex={-1}>
        <div className='efl-boot-block'>
          <div className='efl-emblem-wrap'><div className='efl-boot-ring' /><BootEmblem still={revisited.current} /></div>
          <div className='efl-boot-title' role='heading' aria-level={1}><span>Welcome to</span><strong>Eridion</strong>Terminal</div>
          <div className='efl-boot-checks' aria-live='polite'>
            <div className='efl-boot-lines'>{bootLines(checks).map(([label, kind, reply]) => <div key={label} className={'efl-boot-line efl-' + kind}><i className='efl-indicator' /><span>{label}</span><span className='efl-result'>{reply}</span></div>)}</div>
            <div className='efl-boot-meter'><span style={{ width: bootProgress(checks) + '%' }} /></div>
            {failed && <div className='efl-center-actions'>{btn('Check again', recheck)}{checks.game === 'failed' && btn('Locate game', locate, 'ghost')}</div>}
            {alert(error)}
          </div>
        </div>
      </main>
    )
  }

  const servicePage = service => {
    const { id } = service
    const value = providerOf(id); const cap = value?.capability || {}
    const position = services.findIndex(s => s.id === id)
    const eyebrow = `External services · ${position + 1} / ${services.length}`
    const problem = 'External services · ' + service.name
    const draft = draftFor(id); const state = account[id]
    if (!value || cap.gate || state === 'unavailable') {
      return center({
        eyebrow: problem,
        title: 'Service unavailable',
        lead: 'This service is currently unavailable. You can configure it later in Settings.',
        warning: true,
        actions: <>{btn('Try again', () => run(async () => { await loadProviders(); if (state === 'unavailable') { setAccount(a => ({ ...a, [id]: 'checking' })); checkKey(id).catch(() => {}) } }))}{btn('Skip service', () => skipService(id), 'ghost')}</>
      })
    }
    if (state === 'declined') {
      return center({
        eyebrow: problem,
        title: 'Authentication unsuccessful',
        lead: 'Connection could not be authorized. Please try again.',
        warning: true,
        actions: <>{btn('Try again', connect)}{btn('Skip service', () => skipService(id), 'ghost')}</>
      })
    }
    const needs = needsAccount(id, draft)
    const connected = !!value.credentialStored && !editing && state !== 'pending'
    const rejected = state === 'rejected'
    const ready = serviceReady(id, draft, { connected, rejected })
    const skip = connected && !rejected ? null : btn('Skip service', () => skipService(id), 'subtle')
    const setDraft = change => edit(id, change)
    const saved = { checking: 'Checking the key…', waiting: 'Credentials saved. The key is checked when the service allows the next request.', accepted: '✓ Credentials accepted' }[state] || '✓ Credentials saved'
    return split(
      <>
        <p className='efl-eyebrow'>{eyebrow}</p>
        <div className='efl-service-index' aria-hidden='true'>{services.map((s, i) => <i key={s.id} className={'efl-dash' + (i === position ? ' efl-current' : i < position ? ' efl-done' : '')} />)}</div>
        <h1 className='efl-service-name'>{service.name}</h1>
        <p className='efl-lead'>{service.description}</p>
        {cap.upload?.length > 0 && <div className='efl-notice'>Writes only occur during a game session you explicitly share. Journal history is never sent.</div>}
      </>,
      <div className='efl-terminal-frame efl-decision-panel'>
        {cap.read?.length > 0 && permission('Read', service.read, draft.read, read => setDraft({ read }))}
        {cap.upload?.length > 0 && permission('Write', service.write, draft.upload, upload => setDraft({ upload, categories: upload ? draft.categories : [] }))}
        {draft.upload && (
          <div className='efl-category-panel'>
            <h3>Choose what to share</h3>
            <div className='efl-chips'>{cap.upload.map(c => <button type='button' key={c} disabled={busy} aria-pressed={draft.categories.includes(c)} className={'efl-chip' + (draft.categories.includes(c) ? ' efl-selected' : '')} onClick={() => setDraft({ categories: draft.categories.includes(c) ? draft.categories.filter(x => x !== c) : [...draft.categories, c] })}>{categoryLabel(c)}</button>)}</div>
          </div>
        )}
        {needs && id === 'frontier' && (
          <div className='efl-credential-panel'>
            <div className='efl-credential-head'><h3>Frontier sign-in</h3>{skip}</div>
            {connected
              ? <><p className='efl-credential-state'>✓ Account connected</p>{btn('Change', () => setEditing(true), 'subtle')}</>
              : <>{btn(state === 'pending' ? 'Open the browser again ↗' : 'Connect Frontier ↗', connect, 'ghost')}<p className='efl-small efl-muted' style={{ marginTop: '8px' }} role='status'>{state === 'pending' ? 'Waiting for your sign-in in the browser…' : 'Opens your system browser.'}</p></>}
          </div>
        )}
        {needs && id !== 'frontier' && (
          <div className='efl-credential-panel'>
            <div className='efl-credential-head'><h3>Account credentials</h3>{skip}</div>
            {connected && !rejected
              ? <><p className='efl-credential-state' role='status'>{saved}</p>{btn('Change', () => setEditing(true), 'subtle', state === 'checking')}</>
              : (
                <form onSubmit={e => { e.preventDefault(); saveKey(id) }}>
                  <label className='efl-field-label' htmlFor='efl-account'>Commander name</label>
                  <input id='efl-account' className='efl-field' placeholder='Commander name' autoComplete='off' maxLength={80} value={key.commander ?? commander?.name ?? ''} onChange={e => setKey({ ...key, commander: e.target.value })} />
                  <label className='efl-field-label' htmlFor='efl-key'>API key</label>
                  <div className='efl-field-row'>
                    <input id='efl-key' className='efl-field' type='password' placeholder='Paste API key' autoComplete='new-password' maxLength={512} value={key.apiKey} aria-invalid={rejected || undefined} onChange={e => setKey({ ...key, apiKey: e.target.value })} />
                    <button type='submit' className='efl-btn efl-ghost' disabled={busy || !key.apiKey.trim() || !(key.commander ?? commander?.name ?? '').trim()}>Save</button>
                  </div>
                  {rejected && <p className='efl-field-error' role='alert'>{service.name.replace(' account', '')} did not accept this key. Check it and save again.</p>}
                </form>
                )}
          </div>
        )}
        {error && <p className='efl-field-error' role='alert'>{error}</p>}
        {(!cap.read?.length || !cap.upload?.length) && <p className='efl-small efl-muted' style={{ marginTop: '15px' }}>{!cap.read?.length ? 'Write-only service.' : 'Read-only service.'}</p>}
      </div>,
      btn('Continue →', () => continueService(id), 'primary', !ready))
  }

  const routingPage = () => {
    if (routing && !routing.supported) {
      return center({
        eyebrow: 'Spansh route planning',
        title: 'Auto-routing unavailable',
        lead: routing.platform === 'windows' ? 'Automatic route plotting is not available with this installation. You can still plan routes with Spansh.' : 'Automatic route plotting is not currently supported on this platform. You can still plan routes with Spansh.',
        actions: btn('Continue', () => go('galaxy'))
      })
    }
    const spansh = draftOf(providerOf('spansh')?.config).read
    return split(
      <>
        <p className='efl-eyebrow'>Spansh route planning</p>
        <h1>Plot the next stop.</h1>
        <p className='efl-lead'>Use Spansh to plan long-distance routes. Auto-routing selects the next stop and plots it in the in-game Galaxy Map. You turn it on for each route.</p>
        <div className='efl-notice efl-warning'><strong>Optional automation.</strong> Frontier’s rules restrict automation in the game, and turning auto-routing on is your own decision. ERIDION plots routes only: it does not fly your ship or start hyperspace jumps.</div>
        {!spansh && <div className='efl-notice'><strong>Spansh Read is off.</strong> Auto-routing requires Spansh access.<br />{btn('Allow Spansh Read', allowSpansh, 'subtle')}</div>}
        {alert(error)}
        {row(<>{btn('Set up auto-routing', () => { setBindings('idle'); setPreview(null); go('bindings') }, 'primary', !spansh || !routing)}{btn('Not now', () => go('galaxy'), 'ghost')}</>)}
      </>,
      <div className='efl-terminal-frame efl-route-panel' role='img' aria-label='Illustration of the next route waypoint'>
        <div className='efl-route-track'>{['Current', 'Next stop', 'Stop 3', 'Destination'].map((n, i) => <div key={n} className={'efl-route-node' + (i === 1 ? ' efl-target' : '')}><i /><span>{n}</span></div>)}</div>
        <div className='efl-route-caption'><span>Spansh route</span><strong>Next stop selected</strong></div>
      </div>)
  }

  const bindingsPage = () => {
    const state = bindings === 'checked' ? preview?.state : bindings
    const without = () => btn('Continue without auto-routing', () => leaveBindings(false), 'ghost')
    if (state === 'running') {
      return center({ eyebrow: 'Auto-routing · Binding setup', title: 'Elite Dangerous is running', lead: 'Close Elite Dangerous before applying binding changes.', warning: true, actions: <>{btn('Check again', checkBindings)}{without()}</> })
    }
    if (state === 'failed') {
      return center({ eyebrow: 'Auto-routing · Binding setup', title: 'Binding changes unsuccessful', lead: 'The changes could not be saved.', warning: true, actions: <>{btn('Try again', checkBindings)}{without()}</> })
    }
    const text = {
      compatible: ['Bindings ready.', 'Your existing flight and camera controls are preserved. Allow game input to let ERIDION press the keys that plot a route.'],
      conflict: ['Resolve a key conflict.', 'ERIDION will not overwrite your bindings. Resolve the conflict in Elite Dangerous, or continue without auto-routing.'],
      unread: ['Bindings not found.', 'Your current controls could not be read. Start Elite Dangerous once, close it, then check again.'],
      changes: ['Review binding changes.', 'ERIDION will assign UI navigation to the arrow keys. Existing flight controls and Galaxy Map camera keys are preserved.']
    }[state] || ['Prepare your controls.', 'ERIDION needs compatible UI navigation bindings to plot routes. It checks your current controls before making any change.']
    const actions = state === 'compatible'
      ? <>{btn('Continue →', () => leaveBindings(true), 'primary', !input)}{!input && without()}</>
      : state === 'changes'
        ? <>{btn('Apply binding changes', applyBindings)}{without()}</>
        : <>{btn(state === 'conflict' || state === 'unread' ? 'Check again' : 'Check bindings', checkBindings)}{without()}</>
    return split(
      <>
        <p className='efl-eyebrow'>Auto-routing · Binding setup</p>
        <h1>{text[0]}</h1>
        <p className='efl-lead'>{text[1]}</p>
        {state === 'changes' && <div className='efl-notice efl-warning'>Only the listed changes are applied after your confirmation.{preview.copy ? ` Your built-in preset ${preview.preset} stays as it is; ERIDION creates a copy named ${preview.copy}.` : ''} A backup is kept.</div>}
        {(state === 'conflict' || state === 'unread') && preview?.note && <div className='efl-notice efl-warning'>{preview.note}</div>}
        {alert(error)}
        {row(actions)}
      </>,
      <div className='efl-terminal-frame efl-bindings'>
        <div className='efl-keys' aria-label='Arrow keys for UI navigation'>{[['up', '↑'], ['left', '←'], ['down', '↓'], ['right', '→']].map(([n, k]) => <div key={n} className={'efl-key efl-' + n}>{k}</div>)}</div>
        {state === 'changes'
          ? <ul className='efl-changes' aria-label='Binding changes'>{preview.changes.map(c => <li key={c.control + c.slot}><span>{c.control} <small>{c.slot}</small></span><strong><s>{keyLabel(c.before)} →</s>{keyLabel(c.after)}</strong></li>)}</ul>
          : <div className='efl-bind-summary'><span>UI navigation</span><strong>{state === 'compatible' ? 'Compatible' : state === 'conflict' ? 'Conflict' : state === 'unread' ? 'Not read' : 'To be checked'}</strong></div>}
        <div className='efl-bind-summary'><span>Flight controls</span><strong>Preserved</strong></div>
        <div className='efl-bind-summary'><span>Galaxy Map camera</span><strong>Preserved</strong></div>
        {state === 'compatible' && permission('Game input', 'Also enables ERIDION’s other ship controls: ship lights, night vision, landing gear, cargo scoop and hardpoints.', input, setInput)}
      </div>)
  }

  const finishPage = () => {
    const enabled = services.filter(s => { const d = draftOf(providerOf(s.id)?.config); return d.read || d.upload }).length
    const auto = !!routing?.supported && !!routing.config?.enabled && preview?.state === 'compatible' && draftOf(providerOf('spansh')?.config).read
    const items = [['Commander', commander?.name || 'Commander'], ['External services', enabled + ' enabled'], ['Auto-routing', auto ? 'Ready' : 'Off'], ['Galaxy Map', (galaxy ?? host.galaxyMap) ? 'Enabled' : 'Off']]
    return center({
      eyebrow: 'Setup summary',
      title: 'Terminal ready.',
      lead: 'Finish setup to start using ERIDION.',
      extra: <><div className='efl-terminal-frame efl-summary'>{items.map(([name, v]) => <div key={name} className='efl-summary-item'><small>{name}</small><strong>{v}</strong></div>)}</div>{alert(error)}</>,
      actions: btn('Finish setup →', finish)
    })
  }

  const pages = {
    boot,
    'no-game': () => center({ eyebrow: 'Game check', title: 'Game not found automatically', lead: 'Elite Dangerous could not be located automatically.', warning: true, actions: <>{btn('Locate game', locate)}{btn('Not installed', () => go('not-installed'), 'ghost')}</> }),
    'not-installed': () => center({ eyebrow: 'Game check', title: 'Game not installed', lead: 'Please install Elite Dangerous, then start ERIDION again.', warning: true, actions: btn('Close', close) }),
    'no-journal': () => center({ eyebrow: 'Journal not found', title: 'Have you run Elite Dangerous at least once?', lead: 'ERIDION needs the game’s journal files.', actions: <>{btn('Yes', () => go('journal'))}{btn('No', () => go('run-game'), 'ghost')}</> }),
    'run-game': () => center({ eyebrow: 'Journal required', title: 'Run Elite Dangerous once.', lead: 'Then start ERIDION again.', actions: btn('Close', close) }),
    journal: () => center({
      eyebrow: 'Journal folder',
      title: 'Find your journal files.',
      lead: 'Choose the folder containing your Elite Dangerous journal.',
      extra: (
        <div className='efl-terminal-frame' style={{ margin: '28px auto 0', maxWidth: '660px', textAlign: 'left' }}>
          <label className='efl-field-label' htmlFor='efl-journal'>Journal folder</label>
          <div className='efl-field-row'>
            <input id='efl-journal' className='efl-field' value={path} disabled={busy} placeholder='Saved Games\Frontier Developments\Elite Dangerous' autoComplete='off' spellCheck={false} onChange={e => { setPath(e.target.value); setError('') }} />
            {btn('Browse…', browse, 'ghost')}
          </div>
          {error ? <p className='efl-field-error' role='alert'>{error}</p> : <p className='efl-field-note'>Choose a folder with Elite Dangerous journal files.</p>}
        </div>
      ),
      primary: btn('Continue →', saveJournal, 'primary', !path.trim())
    }),
    'no-commander': () => center({ eyebrow: 'Commander profile', title: 'Commander not found', lead: 'Run Elite Dangerous and enter the game with your commander.', warning: true, actions: btn('Check again', recheck) }),
    commander: () => center({
      eyebrow: 'Commander profile',
      title: 'Choose your commander.',
      lead: 'Select the local commander you want to set up. You can enable multiple profiles later.',
      extra: (
        <>
          <div className='efl-commanders'>{(accounts?.cards || []).map(c => {
            const on = (chosen || commander?.fid) === c.fid
            return <button type='button' key={c.fid} disabled={busy} aria-pressed={on} className={on ? 'efl-selected' : ''} onClick={() => setChosen(c.fid)}><span className='efl-cmd-icon' aria-hidden='true'>◇</span><span><strong>CMDR {c.name || 'Unnamed'}</strong><small>{c.system || 'Verified local journal'}</small></span><span className='efl-cmd-check' aria-hidden='true'>{on ? '✓' : ''}</span></button>
          })}
          </div>
          {alert(error)}
        </>
      ),
      primary: btn('Continue →', saveCommander, 'primary', !(chosen || commander))
    }),
    portrait: () => split(
      <>
        <p className='efl-eyebrow'>Commander profile</p>
        <h1>Make it yours.</h1>
        <p className='efl-lead'>Add a profile picture for your commander, or continue without one.</p>
        {alert(error)}
        {row(<>{btn(portrait ? 'Choose another picture' : 'Choose picture', () => changePortrait(false))}{!portrait && btn('Skip', () => go('services'), 'ghost')}</>)}
      </>,
      <div className='efl-terminal-frame efl-portrait-panel'>
        <div className='efl-portrait-frame'>{portrait ? <img alt='Selected commander portrait' src={portrait} /> : <div className='efl-avatar-blank' aria-hidden='true' />}</div>
        <div><div className='efl-portrait-name'>CMDR {commander?.name || 'Commander'}</div><div className='efl-portrait-sub'>Journal commander detected</div></div>
        {portrait && btn('Remove picture', () => changePortrait(true), 'subtle')}
      </div>,
      portrait ? btn('Continue →', () => go('services')) : null),
    services: () => split(
      <>
        <p className='efl-eyebrow'>External services</p>
        <h1>Connect to the community.</h1>
        <p className='efl-lead'>ERIDION combines your journal with online references. Connections are optional; you decide which services to use.</p>
        {host.proposals?.length > 0 && <div className='efl-notice'>Every available permission is preselected. A service is allowed only when you continue from its page.</div>}
        {alert(error)}
      </>,
      <div className='efl-terminal-frame efl-intro-visual'>
        <div className='efl-flow-line'><div className='efl-symbol' aria-hidden='true'>↓</div><div><strong>Read</strong><p>Retrieve information for your terminal.</p></div></div>
        <div className='efl-divider' />
        <div className='efl-flow-line efl-write'><div className='efl-symbol' aria-hidden='true'>↑</div><div><strong>Write</strong><p>Share selected live events only during a session you authorize.</p></div></div>
        <p className='efl-small efl-muted'>Services can receive your IP and relevant game data. Your journal history is never uploaded.</p>
      </div>,
      btn('Continue →', () => go(services.length ? 'service:' + services[0].id : 'routing'))),
    routing: routingPage,
    bindings: bindingsPage,
    galaxy: () => split(
      <>
        <p className='efl-eyebrow'>Galaxy Map</p>
        <h1>See the galaxy<br />in greater detail.</h1>
        <p className='efl-lead'>Enable the detailed Galaxy Map with local star positions, your plotted route and downloadable galaxy and spatial atlases.</p>
        <div className='efl-notice'>Atlas updates are checked at startup. Downloads pause on metered connections.</div>
        {alert(error)}
        {row(<>{btn('Enable Galaxy Map', () => chooseGalaxy(true))}{btn('Not now', () => chooseGalaxy(false), 'ghost')}</>)}
      </>,
      <div className='efl-terminal-frame efl-map-panel' role='img' aria-label='Illustrative spiral galaxy map'>
        <Drawing draw={drawGalaxy} />
        <div className='efl-map-overlay' /><div className='efl-map-scale'>GALACTIC PLANE · XY</div><div className='efl-map-label'>Detailed atlas</div>
      </div>),
    finish: finishPage,
    complete: () => center({ eyebrow: 'Setup complete', title: 'Welcome, Commander.', lead: 'Your choices are saved. Everything can be changed later in Settings.' })
  }
  const service = screen.startsWith('service:') && services.find(s => 'service:' + s.id === screen)
  return (
    <div className='efl' data-first-launch={screen} data-bindings={screen === 'bindings' ? (bindings === 'checked' ? preview?.state : bindings) : undefined}>
      <div className='efl-app'>
        <Drawing draw={drawSpace} className='efl-space' page={screen} />
        {service ? servicePage(service) : (pages[screen] || boot)()}
      </div>
    </div>
  )
}
