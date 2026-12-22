import { useEffect, useState } from 'react'
import { useRouter } from 'next/router'
import { sendEvent } from 'lib/socket'
import { useNativeControls } from 'components/g4i-native-toggles'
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
  // 12 December: the multiplier follows the frame shift drive fitted in the
  // current ship (6x only for the Mk II SCO drive) until the player picks one.
  const [chosenMultiplier, setChosenMultiplier] = useState('')
  const [origin, setOrigin] = useState('')
  const [destination, setDestination] = useState('')
  // 14 December: the destination Spansh did not know, after the player
  // chose the known system nearest it ('' otherwise). Plan metadata only.
  const [intended, setIntended] = useState('')
  const [range, setRange] = useState('')
  const nav = useRead('getGoNavigation')
  const context = useRead('getGoNavigationContext')
  const lookup = useRead('getGoSpanshPlan', {}, true, 3000)
  const epoch = useAccountEpoch()
  const action = useAction(lookup.refresh)
  const job = lookup.data
  const fitted = job?.supercharge === 6 ? '6' : job?.supercharge === 4 ? '4' : ''
  const multiplier = chosenMultiplier || fitted || '4'
  const current = context.data?.navigation?.current
  const target = nav.data?.destinationSystem
  const verifiedRoute = ['verified', 'verified_last_known', 'cached'].includes(nav.data?.routeState)
  // 13 December: an empty range means the ship's current unboosted range,
  // which the host resolves again when Calculate is pressed; a typed range
  // is a deliberate override. The theoretical maximum is never used.
  const currentRange = job?.currentRange > 0 ? job.currentRange : null
  const running = ['submitting', 'queued', 'running'].includes(job?.state)
  const discoveries = discoveryModes.includes(mode)
  const needsRange = mode === 'neutron' || mode === 'tourist' || discoveries
  const allowsValue = mode === 'riches' || mode === 'exobiology'
  const destinationRequired = mode === 'neutron' || mode === 'colonisation'
  // G4I final refinement: Calculate expresses the intent to use Spansh; the
  // via list remains only where the planner needs it (Tourist).
  const visits = mode === 'tourist' ? vias.split('\n').map(line => line.trim()).filter(Boolean) : []
  const readyToSend = !!job?.available && origin.trim() && (!destinationRequired || destination.trim()) &&
    (!needsRange || (range === '' ? currentRange >= 10 : Number(range) >= 10)) && (mode !== 'tourist' || (visits.length > 0 && visits.length <= 8)) &&
    !action.busy && !running
  // A calculation that was imported before, also in an earlier session, can
  // be followed again: the host makes the same itinerary active at its saved
  // progress and never creates a second copy.
  const readyToImport = job?.state === 'completed' && !action.busy
  // The request as the form describes it; overrides name the endpoint the
  // player has just accepted, so a submission never relies on React state
  // that has not been rendered yet (16 December).
  function request (overrides = {}) {
    const from = overrides.origin ?? origin.trim()
    const to = overrides.destination ?? destination.trim()
    const meant = overrides.intended ?? intended
    return {
      mode,
      origin: from,
      destination: to,
      ...(meant && to && to !== meant ? { intendedDestination: meant } : {}),
      ...(needsRange && range !== '' ? { range: Number(range) } : {}),
      ...(mode === 'neutron' ? { superchargeMultiplier: Number(multiplier) } : {}),
      ...(mode === 'tourist' ? { vias: visits, loop } : {}),
      ...(discoveries ? { radius: Number(radius), maxResults: Number(maxResults), maxArrivalLS: Number(maxArrivalLS), loop, avoidThargoids } : {}),
      ...(allowsValue ? { minValue: Number(minValue) } : {}),
      ...(mode === 'riches' ? { useMappingValue: mappingValue } : {}),
      acknowledge: true
    }
  }
  // The request last sent from this page, to tell whether the form still
  // describes the rejected calculation.
  const [submitted, setSubmitted] = useState(null)
  function submit (overrides) {
    const q = request(overrides)
    setSubmitted(JSON.stringify(q))
    return action.run('startGoSpanshPlan', q)
  }
  // 11 December: Spansh has no record of the starting system, and
  // (14 December) the finishing system: the known system nearest it is
  // offered; nothing is substituted without the player's press. 16 December:
  // that one press accepts the suggestion, updates the endpoint and submits
  // the recalculation at once with every other input unchanged (range,
  // planner, multiplier, constraints and the intended destination). When
  // both are unknown Spansh names the starting system first; the
  // destination is offered after that recalculation. A suggestion is
  // discarded when the request, the endpoint or the commander changes.
  const rejected = job?.state === 'rejected' ? job.error || '' : ''
  const unknownOrigin = /could not find starting system/i.test(rejected) ? job.origin : ''
  const unknownDestination = !unknownOrigin && /could not find finishing system/i.test(rejected) ? job.destination : ''
  const unknown = unknownOrigin || unknownDestination
  const [nearby, setNearby] = useState(null)
  useEffect(() => {
    setNearby(null)
    if (!unknown) return
    let active = true
    sendEvent('findGoSpanshOrigin', unknownOrigin ? { origin: unknownOrigin } : { destination: unknownDestination })
      .then(found => { if (active) setNearby(found?.name ? { ...found, job: job.id, epoch } : { missing: true }) })
      .catch(error => { if (active) setNearby({ missing: true, reason: error?.message }) })
    return () => { active = false }
  }, [job?.id, unknownOrigin, unknownDestination, epoch])
  const sameRequest = submitted
    ? submitted === JSON.stringify(request())
    : !!job && job.mode === mode && job.origin === origin.trim() && (job.destination || '') === destination.trim()
  const suggestion = nearby?.name && nearby.job === job?.id && nearby.epoch === epoch && sameRequest ? nearby : null
  function accept (overrides) {
    setNearby(null)
    if (overrides.origin) setOrigin(overrides.origin)
    if (overrides.destination) { setDestination(overrides.destination); setIntended(overrides.intended) }
    return submit(overrides)
  }
  function edit (setter, value) { setter(value) }
  return (
    <Card title='Calculate a Spansh itinerary'>
      <form
        className={styles.controls} onSubmit={async event => {
          event.preventDefault()
          if (!readyToSend) return
          await submit()
        }}
      >
        <label>Planner
          <select value={mode} onChange={event => edit(setMode, event.target.value)}>
            {modes.map(([id, label, unavailable]) => <option key={id} value={id} disabled={unavailable}>{label}{unavailable ? ' · Website' : ''}</option>)}
          </select>
        </label>
        <label>Origin <input value={origin} maxLength={128} required onChange={event => edit(setOrigin, event.target.value)} /></label>
        <button type='button' disabled={!current?.name || !current?.address} onClick={() => edit(setOrigin, current.name)}>Use current system</button>
        <label>Destination <input value={destination} maxLength={128} required={destinationRequired} onChange={event => { setIntended(''); edit(setDestination, event.target.value) }} /></label>
        <button type='button' disabled={!target || !verifiedRoute} onClick={() => { setIntended(''); edit(setDestination, target) }}>Use game destination</button>
        {needsRange && (
          <>
            <label>Jump range (LY) <input type='number' min='10' max='500' step='any' value={range} placeholder={currentRange ? currentRange.toFixed(2) + ' (current)' : 'Enter a range'} onChange={event => edit(setRange, event.target.value)} /></label>
            <button type='button' disabled={range === ''} onClick={() => edit(setRange, '')}>Use current range</button>
            <small role='status' data-current-range={currentRange ?? ''}>{range !== '' ? 'Manual range' : currentRange ? 'Current range ' + currentRange.toFixed(2) + ' LY' : 'Current range unavailable' + (job?.currentRangeNote ? ': ' + job.currentRangeNote : '') + '. Enter a range.'}</small>
          </>
        )}
        {mode === 'neutron' && (
          <label>Supercharge multiplier
            <select value={multiplier} onChange={event => edit(setChosenMultiplier, event.target.value)}>
              <option value='4'>4×{fitted === '4' ? ' · fitted drive' : ''}</option><option value='6'>6×{fitted === '6' ? ' · fitted drive' : ' · Mk II SCO drive'}</option>
            </select>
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
      {job && !job.available && <p className='text-muted'>Enable Spansh in the launcher</p>}
      {job?.id && (
        <>
          <Facts rows={[['Plan', [job.origin, job.destination].filter(Boolean).join(' → ')], ...(job.intendedDestination ? [['Intended destination', job.intendedDestination + ' · continue there after ' + job.destination]] : []), ['Status', words(job.state)]]} />
          {running && <button type='button' disabled={action.busy} onClick={() => action.run('cancelGoSpanshPlan', { id: job.id })}>Cancel calculation</button>}
          {job.error && !unknown && <p role='status'>{job.error}</p>}
          {unknown && (
            <div className={styles.controls} role='status' data-unknown-endpoint={unknownOrigin ? 'origin' : 'destination'}>
              <span className='text-warning'>Spansh does not know {unknown}</span>
              {suggestion && unknownOrigin && (
                <button type='button' disabled={!readyToSend} title={'Calculates again from ' + suggestion.name + '; ' + unknownOrigin + ' stays your current system'} onClick={() => accept({ origin: suggestion.name })}>
                  Start from {suggestion.name} · {show(Math.round(suggestion.distance * 10) / 10, 'LY')}{currentRange && suggestion.distance > currentRange ? ' · more than one jump at the current range' : ''}
                </button>
              )}
              {suggestion && unknownDestination && (
                <button type='button' disabled={!readyToSend} title={'Calculates again to ' + suggestion.name + ', the known system nearest ' + unknownDestination + '; the plan keeps ' + unknownDestination + ' as where to continue'} onClick={() => accept({ destination: suggestion.name, intended: unknownDestination })}>
                  Finish at {suggestion.name} · {show(Math.round(suggestion.distance * 10) / 10, 'LY')}
                </button>
              )}
              {nearby?.missing && <span className='text-muted'>{nearby.reason || 'The nearest known system cannot be determined'}</span>}
            </div>
          )}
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
// through Target, one Route to next stop button with the Auto-target switch,
// and the itinerary table. A system name copies to the gaming PC.
//
// 13 December: Route to next stop runs the host's route-targeting operation
// (search, plot, confirm from the game's NavRoute) once the launcher's
// Spansh auto-targeting setup is done. Until then it is greyed out, stays
// clickable to say "Set up in launcher first." and sends nothing. Where
// this PC cannot send game input at all, it copies the next stop instead
// and says that automated targeting is unavailable.
function ImportedRoute ({ children }) {
  const view = useRead('getGoFieldView')
  const native = useNativeControls()
  const action = useAction(view.refresh)
  const [error, setError] = useState('')
  const plan = view.data?.plan
  const detail = useRead('getGoItinerary', { id: plan?.id }, !!plan?.id)
  useEffect(() => {
    if (!error) return
    const timer = setTimeout(() => setError(''), 5000)
    return () => clearTimeout(timer)
  }, [error])
  const next = view.data?.nextStop?.system || view.data?.next?.name
  // The host knows whether the next stop can be prepared; it changes with
  // the itinerary as well as with the game.
  // 13 December: also when the launcher setup changes targeting (the field
  // view, read every few seconds, says so); no game Status marks it.
  useEffect(() => { native.refresh() }, [next, plan?.revision, view.data?.autoTargetReady, view.data?.autoTargetNote])
  if (!plan || view.data?.state === 'module_disabled') return children
  const read = view.data
  const stops = detail.data?.stops || detail.data?.waypoints || []
  if (!stops.length && !plan.total) return children
  const complete = plan.lifecycle === 'completed' || (read.total > 0 && read.completed >= read.total)
  const pending = native.pending('route.prepareNext')
  const canRoute = !complete && native.can('route.prepareNext')
  const controls = native.controls
  const unsupported = !!controls && !controls.supported
  const setUp = !!controls?.enabled && !!controls?.targetingReady
  const copyOnly = !complete && unsupported && !!next
  const routeReason = complete
    ? 'The itinerary is complete'
    : unsupported ? 'Automated targeting is unavailable on this PC. Copies the next stop instead.' : !setUp ? 'Set up in launcher first.' : native.title('route.prepareNext')
  const routeTitle = canRoute ? 'Searches the Galaxy Map for the next stop and plots the route' : routeReason
  const routeToNext = async () => {
    if (canRoute) return native.run('route.prepareNext')
    if (copyOnly) {
      try {
        await sendEvent('copyGoItineraryNext', {})
        setError('Copied. Automated targeting is unavailable on this PC.')
      } catch (failure) { setError(failure.message) }
      return
    }
    if (routeReason) setError(routeReason)
  }
  const autoTitle = 'Automatically plots the next Spansh waypoint after arrival.'
  const autoReady = read.autoTargetReady === true
  const copy = async name => {
    try { await sendEvent('copyGoSystem', { name }) } catch (failure) { setError(failure.message) }
  }
  const systemCell = name => name
    ? <button type='button' className='text-link' title='Copy to the gaming PC' style={{ background: 'none', border: 0, padding: 0, color: 'inherit', textAlign: 'left', cursor: 'pointer' }} onClick={() => copy(name)}>{name}</button>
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
        <button type='button' aria-disabled={!canRoute} disabled={complete || pending} title={routeTitle} data-route-state={canRoute ? 'ready' : copyOnly ? 'copy' : 'unavailable'} style={canRoute ? undefined : { opacity: 0.6 }} onClick={routeToNext}>Route to next stop</button>
        <label className={styles.checkbox} title={autoTitle}>
          <input type='checkbox' checked={read.autoCopy === true} disabled={complete || action.busy || (!autoReady && read.autoCopy !== true)} onChange={event => action.run('setGoAutoCopy', { id: plan.id, enabled: event.target.checked })} /> Auto-target
        </label>
        {/* 12 December (final round): Remove route stops following this
            itinerary through the revision-checked lifecycle. The saved plan,
            its observed stops and any Spansh calculation stay; Saved plans
            › Import resumes it. Auto-target stops with it. */}
        <button type='button' disabled={action.busy} title='Stops following this itinerary. It stays in Saved plans with its progress.' onClick={() => action.run('setGoRouteLifecycle', { id: plan.id, revision: plan.revision, action: 'suspend', acknowledge: true })}>Remove route</button>
        {(error || native.message || action.notice) && <small role='status'>{error || native.message || action.notice}</small>}
      </div>
      {!!stops.length && <Table label='Itinerary stops' headers={['System', 'Activity', 'Progress']} rows={stops.map((stop, index) => [stop.stopId || stop.id || index, systemCell(stop.system || stop.name), words(stop.kind || 'travel'), stop.completed ? 'Observed' : index === plan.next ? 'Next' : '—'])} />}
    </Card>
  )
}

// Clear planned route (12 December). The game has no key binding that
// clears its plotted route, so ERIDION stops showing that route; the game
// keeps its plot until it is cleared there. Saved itineraries stay.
export function ClearPlannedRoute ({ shown, onCleared }) {
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  if (!shown) return null
  return (
    <div className={styles.controls} style={{ justifyContent: 'flex-end' }}>
      <button
        type='button' disabled={busy} title='Clears it in ERIDION. The game keeps its plotted route until you clear it there.' onClick={async () => {
          setBusy(true)
          setError('')
          try { await sendEvent('clearGoPlannedRoute', {}); onCleared?.() } catch (failure) { setError(failure.message) } finally { setBusy(false) }
        }}
      >Clear planned route
      </button>
      {error && <small role='status'>{error}</small>}
    </div>
  )
}

export function ActiveRoute (props) {
  const epoch = useAccountEpoch()
  return <ImportedRoute key={epoch} {...props} />
}
