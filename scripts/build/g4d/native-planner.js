import { useState } from 'react'
import { useRouter } from 'next/router'
import { GameActions } from './game-actions'
import { Card, Copy, Facts, Notice, Table, show, styles, useAccountEpoch, useAction, useRead, words } from './shared'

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
  const [efficiency, setEfficiency] = useState('60')
  const [confirmed, setConfirmed] = useState(false)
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
  const [website, setWebsite] = useState('neutron')
  const running = ['submitting', 'queued', 'running'].includes(job?.state)
  const discoveries = discoveryModes.includes(mode)
  const needsRange = mode === 'neutron' || mode === 'tourist' || discoveries
  const allowsValue = mode === 'riches' || mode === 'exobiology'
  const destinationRequired = mode === 'neutron' || mode === 'colonisation'
  const visits = vias.split('\n').map(line => line.trim()).filter(Boolean)
  const readyToSend = !!job?.available && origin.trim() && (!destinationRequired || destination.trim()) &&
    (!needsRange || Number(range) > 0) && (!['tourist', 'neutron'].includes(mode) || visits.length <= 8) && (mode !== 'tourist' || visits.length > 0) &&
    confirmed && !action.busy && !running
  const readyToImport = job?.state === 'completed' && !job.routeId && !action.busy
  function edit (setter, value) { setter(value); setConfirmed(false) }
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
            ...(mode === 'neutron' ? { efficiency: Number(efficiency), superchargeMultiplier: Number(multiplier), vias: visits } : {}),
            ...(mode === 'tourist' ? { vias: visits, loop } : {}),
            ...(discoveries ? { radius: Number(radius), maxResults: Number(maxResults), maxArrivalLS: Number(maxArrivalLS), loop, avoidThargoids } : {}),
            ...(allowsValue ? { minValue: Number(minValue) } : {}),
            ...(mode === 'riches' ? { useMappingValue: mappingValue } : {}),
            acknowledge: true
          })
          setConfirmed(false)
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
            <label>Jump range (LY) <input type='number' min='1' max='500' step='any' value={range} required onChange={event => edit(setRange, event.target.value)} /></label>
            <button type='button' disabled={!(reportedRange > 0)} onClick={() => edit(setRange, String(reportedRange))}>Use reported maximum</button>
          </>
        )}
        {mode === 'neutron' && <label>Efficiency (%) <input type='number' min='0' max='100' value={efficiency} required onChange={event => edit(setEfficiency, event.target.value)} /></label>}
        {mode === 'neutron' && (
          <label>Supercharge multiplier
            <select value={multiplier} onChange={event => edit(setMultiplier, event.target.value)}><option value='4'>4×</option><option value='6'>6× (compatible drive)</option></select>
          </label>
        )}
        {(mode === 'tourist' || mode === 'neutron') && (
          <label>Via systems · one per line
            <textarea maxLength={1040} value={vias} required={mode === 'tourist'} onChange={event => edit(setVias, event.target.value)} />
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
        <label className={styles.checkbox}><input type='checkbox' checked={confirmed} onChange={event => setConfirmed(event.target.checked)} /> Send these planning inputs to Spansh</label>
        <button type='submit' disabled={!readyToSend}>Calculate</button>
      </form>
      {current?.name && <p className='text-muted'>{context.data.navigation.fresh ? 'Verified current system' : 'Last verified system'} · {current.name}</p>}
      {needsRange && reportedRange > 0 && <p className='text-muted'>Reported maximum {show(reportedRange, 'LY')}. Confirm the usable range for this plan.</p>}
      <div className={styles.controls}>
        <label>Official Spansh website
          <select value={website} onChange={event => setWebsite(event.target.value)}>{modes.map(([id, label]) => <option key={id} value={id}>{label}</option>)}</select>
        </label>
        <a href={'https://spansh.co.uk/' + ({ neutron: 'plotter', exact: 'exact-plotter', carrier: 'fleet-carrier' }[website] || website)} target='_blank' rel='noopener noreferrer'>Open in browser</a>
      </div>
      {lookup.error && <Notice value={lookup} />}
      {job && !job.available && <p className='text-muted'>Enable Spansh planning in the launcher to calculate routes.</p>}
      {job?.id && (
        <>
          <Facts rows={[['Submission', [job.origin, job.destination].filter(Boolean).join(' → ')], ['Plan status', words(job.state)]]} />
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

function ImportedRoute ({ children, gameDestination }) {
  const view = useRead('getGoFieldView')
  const [reviewed, setReviewed] = useState(false)
  const action = useAction(view.refresh)
  const plan = view.data?.plan
  const detail = useRead('getGoItinerary', { id: plan?.id }, !!plan?.id)
  if (!plan || view.data?.state === 'module_disabled') return children
  const next = view.data.nextStop?.system || view.data.next?.name
  const read = view.data
  const stops = detail.data?.stops || detail.data?.waypoints || []
  if (!stops.length && !plan.total) return children
  const complete = plan.lifecycle === 'completed' || (read.total > 0 && read.completed >= read.total)
  return (
    <Card title={plan.name}>
      <p>Active itinerary · {plan.source ? words(plan.source) : 'Imported'}</p>
      <Facts rows={[
        ['Progress', complete ? 'Completed' : show(read.completed) + ' / ' + show(read.total)],
        ['Current system', read.currentSystem], ['Next planned stop', complete ? null : next],
        ['Game target', read.gameTarget], ['Game NavRoute destination', gameDestination]
      ]}
      />
      <div className={styles.controls}>
        <Copy value={complete ? null : next} />
        <label className={styles.checkbox}><input type='checkbox' checked={reviewed} onChange={event => setReviewed(event.target.checked)} /> Confirm route change</label>
        {['suspend', 'end'].map(mode => (
          <button
            type='button' key={mode} disabled={!reviewed || action.busy} onClick={async () => {
              const result = await action.run('setGoRouteLifecycle', { id: plan.id, revision: plan.revision, action: mode, acknowledge: true })
              if (result) setReviewed(false)
            }}
          >{mode === 'suspend' ? 'Suspend itinerary' : 'End itinerary'}
          </button>
        ))}
      </div>
      {!complete && <GameActions route />}
      {!!stops.length && <Table label='Itinerary stops' headers={['System', 'Activity', 'Progress']} rows={stops.map((stop, index) => [stop.stopId || stop.id || index, stop.system || stop.name, words(stop.kind || 'travel'), stop.completed ? 'Observed' : index === plan.next ? 'Next' : '—'])} />}
      {action.notice && <p role='status'>{action.notice}</p>}
    </Card>
  )
}

export function ActiveRoute (props) {
  const epoch = useAccountEpoch()
  return <ImportedRoute key={epoch} {...props} />
}
