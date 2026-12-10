import { useEffect, useState } from 'react'
import { useRouter } from 'next/router'
import { sendEvent } from 'lib/socket'
import { Card, Facts, Notice, Table, show, styles, useAccountEpoch, useAction, useRead, words } from './shared'

const modes = [
  ['neutron', 'Neutron Router'], ['exact', 'Galaxy / Exact Plotter', true], ['carrier', 'Fleet Carrier', true],
  ['trade', 'Trade', true], ['tourist', 'Tourist'], ['riches', 'Road to Riches'], ['ammonia', 'Ammonia Worlds'],
  ['earth', 'Earth-like Worlds'], ['rocky-metal', 'Rocky / Metal Worlds'], ['exobiology', 'Exobiology'], ['colonisation', 'Colonisation']
]
const discoveryModes = ['riches', 'ammonia', 'earth', 'rocky-metal', 'exobiology']

export function NativePlanner () {
  const router = useRouter()
  const [mode, setMode] = useState('neutron')
  const [vias, setVias] = useState('')
  const [radius, setRadius] = useState('100')
  const [maxResults, setMaxResults] = useState('20')
  const [maxArrivalLS, setMaxArrivalLS] = useState('10000')
  const [minValue, setMinValue] = useState('0')
  const [loop, setLoop] = useState(false)
  const [avoidThargoids, setAvoidThargoids] = useState(false)
  const [mappingValue, setMappingValue] = useState(false)
  const [multiplier, setMultiplier] = useState('4')
  const [origin, setOrigin] = useState('')
  const [destination, setDestination] = useState('')
  const [range, setRange] = useState('')
  const nav = useRead('getGoNavigation')
  const context = useRead('getGoNavigationContext')
  const ship = useRead('getGoWorkspace')
  const lookup = useRead('getGoSpanshPlan', {}, true, 3000)
  const action = useAction(lookup.refresh)
  const job = lookup.data
  const current = context.data?.navigation?.current
  const target = nav.data?.destinationSystem
  const verifiedRoute = ['verified', 'verified_last_known', 'cached'].includes(nav.data?.routeState)
  const reportedRange = ship.data?.parity?.ship?.maxJumpRangeLY
  const running = ['submitting', 'queued', 'running'].includes(job?.state)
  const discoveries = discoveryModes.includes(mode)
  const needsRange = mode === 'neutron' || mode === 'tourist' || discoveries
  const allowsValue = mode === 'riches' || mode === 'exobiology'
  const destinationRequired = mode === 'neutron' || mode === 'colonisation'
  // G4I final refinement: Calculate expresses the intent to use Spansh; the
  // via list remains only where the planner needs it (Tourist).
  const visits = mode === 'tourist' ? vias.split('\n').map(line => line.trim()).filter(Boolean) : []
  const readyToSend = !!job?.available && origin.trim() && (!destinationRequired || destination.trim()) &&
    (!needsRange || Number(range) >= 10) && (mode !== 'tourist' || (visits.length > 0 && visits.length <= 8)) &&
    !action.busy && !running
  const readyToImport = job?.state === 'completed' && !job.routeId && !action.busy
  function edit (setter, value) { setter(value) }
  return (
    <Card title='Calculate a Spansh itinerary'>
      <form
        className={styles.controls} onSubmit={async event => {
          event.preventDefault()
          if (!readyToSend) return
          await action.run('startGoSpanshPlan', {
            mode,
            origin: origin.trim(),
            destination: destination.trim(),
            ...(needsRange ? { range: Number(range) } : {}),
            ...(mode === 'neutron' ? { superchargeMultiplier: Number(multiplier) } : {}),
            ...(mode === 'tourist' ? { vias: visits, loop } : {}),
            ...(discoveries ? { radius: Number(radius), maxResults: Number(maxResults), maxArrivalLS: Number(maxArrivalLS), loop, avoidThargoids } : {}),
            ...(allowsValue ? { minValue: Number(minValue) } : {}),
            ...(mode === 'riches' ? { useMappingValue: mappingValue } : {}),
            acknowledge: true
          })
        }}
      >
        <label>Planner
          <select value={mode} onChange={event => edit(setMode, event.target.value)}>
            {modes.map(([id, label, unavailable]) => <option key={id} value={id} disabled={unavailable}>{label}{unavailable ? ' · Website' : ''}</option>)}
          </select>
        </label>
        <label>Origin <input value={origin} maxLength={128} required onChange={event => edit(setOrigin, event.target.value)} /></label>
        <button type='button' disabled={!current?.name || !current?.address} onClick={() => edit(setOrigin, current.name)}>Use current system</button>
        <label>Destination <input value={destination} maxLength={128} required={destinationRequired} onChange={event => edit(setDestination, event.target.value)} /></label>
        <button type='button' disabled={!target || !verifiedRoute} onClick={() => edit(setDestination, target)}>Use game destination</button>
        {needsRange && (
          <>
            <label>Jump range (LY) <input type='number' min='10' max='500' step='any' value={range} required onChange={event => edit(setRange, event.target.value)} /></label>
            <button type='button' disabled={!(reportedRange > 0)} onClick={() => edit(setRange, String(reportedRange))}>Use reported maximum</button>
          </>
        )}
        {mode === 'neutron' && (
          <label>Supercharge multiplier
            <select value={multiplier} onChange={event => edit(setMultiplier, event.target.value)}><option value='4'>4×</option><option value='6'>6× (compatible drive)</option></select>
          </label>
        )}
        {mode === 'tourist' && (
          <label>Systems to visit
            <textarea maxLength={1040} value={vias} required onChange={event => edit(setVias, event.target.value)} />
          </label>
        )}
        {(mode === 'tourist' || discoveries) && <label className={styles.checkbox}><input type='checkbox' checked={loop} onChange={event => edit(setLoop, event.target.checked)} /> Return to origin</label>}
        {discoveries && (
          <>
            <label>Search radius (LY) <input type='number' min='1' max='250' value={radius} required onChange={event => edit(setRadius, event.target.value)} /></label>
            <label>Maximum stops <input type='number' min='1' max='40' value={maxResults} required onChange={event => edit(setMaxResults, event.target.value)} /></label>
            <label>Maximum distance from arrival (LS) <input type='number' min='0' max='1000000' value={maxArrivalLS} required onChange={event => edit(setMaxArrivalLS, event.target.value)} /></label>
            {allowsValue && <label>Minimum value (CR) <input type='number' min='0' max='1000000000' value={minValue} required onChange={event => edit(setMinValue, event.target.value)} /></label>}
            <label className={styles.checkbox}><input type='checkbox' checked={avoidThargoids} onChange={event => edit(setAvoidThargoids, event.target.checked)} /> Avoid Thargoid systems</label>
            {mode === 'riches' && <label className={styles.checkbox}><input type='checkbox' checked={mappingValue} onChange={event => edit(setMappingValue, event.target.checked)} /> Use mapping values</label>}
          </>
        )}
        <button type='submit' disabled={!readyToSend}>Calculate</button>
      </form>
      {lookup.error && <Notice value={lookup} />}
      {job && !job.available && <p className='text-muted'>Enable Spansh planning in the launcher to calculate routes.</p>}
      {job?.id && (
        <>
          <Facts rows={[['Plan', [job.origin, job.destination].filter(Boolean).join(' → ')], ['Status', words(job.state)]]} />
          {running && <button type='button' disabled={action.busy} onClick={() => action.run('cancelGoSpanshPlan', { id: job.id })}>Cancel calculation</button>}
          {job.error && <p role='status'>{job.error}</p>}
          {job.state === 'completed' && job.stops?.length > 0 && (
            <>
              <Table
                label='Reviewed Spansh result' headers={['System', 'Objective', 'Neutron', 'Refuel', 'Jumps from previous']} rows={job.stops.map((stop, index) => [
                  stop.stopId || index, stop.system, [stop.body, stop.station, stop.objective?.species, stop.objective?.commodity].filter(Boolean).join(' · ') || words(stop.kind), show(stop.neutron), show(stop.refuel), show(stop.objective?.jumps)
                ])}
              />
              <div className={styles.controls}>
                <button
                  type='button' disabled={!readyToImport} onClick={async () => {
                    const loaded = await action.run('activateGoSpanshPlan', { id: job.id, name: ['Spansh', job.mode, job.destination || job.origin, job.id.slice(0, 8)].filter(Boolean).join(' · '), acknowledge: true })
                    if (loaded) router.push('/nav/route')
                  }}
                >Import and follow
                </button>
              </div>
            </>
          )}
        </>
      )}
      {action.notice && <p role='status'>{action.notice}</p>}
    </Card>
  )
}

// G4I final refinement: the active imported route keeps its first lines
// through Target, one Route to next stop button with the Auto copy switch,
// and the itinerary table. A system name copies to the gaming PC.
function ImportedRoute ({ children }) {
  const view = useRead('getGoFieldView')
  const controls = useRead('getG4FGameControls', {}, true, 2000)
  const action = useAction(view.refresh)
  const [error, setError] = useState('')
  const [copied, setCopied] = useState('')
  const plan = view.data?.plan
  const detail = useRead('getGoItinerary', { id: plan?.id }, !!plan?.id)
  useEffect(() => {
    if (!error) return
    const timer = setTimeout(() => setError(''), 5000)
    return () => clearTimeout(timer)
  }, [error])
  useEffect(() => {
    if (!copied) return
    const timer = setTimeout(() => setCopied(''), 2000)
    return () => clearTimeout(timer)
  }, [copied])
  if (!plan || view.data?.state === 'module_disabled') return children
  const next = view.data.nextStop?.system || view.data.next?.name
  const read = view.data
  const stops = detail.data?.stops || detail.data?.waypoints || []
  if (!stops.length && !plan.total) return children
  const complete = plan.lifecycle === 'completed' || (read.total > 0 && read.completed >= read.total)
  const game = controls.data
  const pending = action.busy || (game?.operation?.action === 'route.prepareNext' && ['waiting_focus', 'checking'].includes(game.operation.state))
  const canRoute = !complete && !action.busy && !!game?.ticket && !!game.canPrepareRoute
  const routeTitle = !game ? '' : !game.supported ? (game.reason || 'Game input is unavailable on this host') : !game.enabled ? 'Allow game input in the ERIDION launcher' : pending ? (game.operation?.state === 'waiting_focus' ? 'Focus Elite Dangerous' : 'Waiting for the plot') : canRoute ? 'Copies the next stop to the gaming PC, opens the Galaxy Map, and closes it after you plot the route' : 'Unavailable in the current game state'
  const routeToNext = async () => {
    if (!canRoute) return
    try { await sendEvent('runG4FGameAction', { id: actionId(), action: 'route.prepareNext', ticket: game.ticket, acknowledge: true }) } catch (failure) { setError(failure.message) } finally { controls.refresh() }
  }
  const copy = async name => {
    try { await sendEvent('copyGoSystem', { name }); setCopied(name) } catch (failure) { setError(failure.message) }
  }
  const systemCell = name => name
    ? <><button type='button' className='text-link' style={{ background: 'none', border: 0, padding: 0, color: 'inherit', textAlign: 'left', cursor: 'pointer' }} onClick={() => copy(name)}>{name}</button>{copied === name && <small className='text-muted'> Copied to clipboard</small>}</>
    : null
  return (
    <Card title={plan.name}>
      <p>Active itinerary · {plan.source ? words(plan.source) : 'Imported'}</p>
      <Facts rows={[
        ['Progress', complete ? 'Completed' : show(read.completed) + ' / ' + show(read.total)],
        ['Current system', read.currentSystem], ['Next planned stop', complete ? null : next],
        ['Game target', read.gameTarget]
      ]}
      />
      <div className={styles.controls}>
        <button type='button' disabled={!canRoute} title={routeTitle} style={pending ? { opacity: 0.6 } : undefined} onClick={routeToNext}>Route to next stop</button>
        <label className={styles.checkbox} title='After each arrival, put the next stop on the gaming PC clipboard. Sends no game input.'>
          <input type='checkbox' checked={read.autoCopy === true} disabled={complete || action.busy} onChange={event => action.run('setGoAutoCopy', { id: plan.id, enabled: event.target.checked })} /> Auto copy
        </label>
        {error && <small role='status'>{error}</small>}
      </div>
      {!!stops.length && <Table label='Itinerary stops' headers={['System', 'Activity', 'Progress']} rows={stops.map((stop, index) => [stop.stopId || stop.id || index, systemCell(stop.system || stop.name), words(stop.kind || 'travel'), stop.completed ? 'Observed' : index === plan.next ? 'Next' : '—'])} />}
    </Card>
  )
}

// A paired LAN display is served over plain HTTP, where crypto.randomUUID is
// not available; getRandomValues is (G4I item 8).
function actionId () {
  if (typeof globalThis.crypto?.randomUUID === 'function') return globalThis.crypto.randomUUID()
  const bytes = globalThis.crypto.getRandomValues(new Uint8Array(16))
  return Array.from(bytes, b => b.toString(16).padStart(2, '0')).join('')
}

export function ActiveRoute (props) {
  const epoch = useAccountEpoch()
  return <ImportedRoute key={epoch} {...props} />
}
