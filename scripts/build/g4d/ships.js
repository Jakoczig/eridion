import { useState } from 'react'
import ShipModuleInspectorPanel from 'components/panels/ship/ship-module-inspector-panel'
import { Card, Copy, Facts, Notice, Pager, Table, date, details, show, styles, useRead, words } from './shared'

export function FleetCarrier () {
  const [before, setBefore] = useState('')
  const [selected, setSelected] = useState('')
  const snapshot = useRead('getGoOperations', { kind: 'carrier', limit: 100 })
  const history = useRead('getGoOperations', { kind: 'carrier-history', before, limit: 30 })
  const ids = Array.from(new Set(snapshot.data?.rows?.map(row => row.entity)))
  const carrier = selected || ids[0]
  const rows = (snapshot.data?.rows || []).filter(row => row.entity === carrier)
  const values = Object.fromEntries(rows.map(row => [row.title, row.details]))
  const activity = (history.data?.rows || []).filter(row => !carrier || row.entity === carrier)
  const scalar = [
    ['Callsign', 'Callsign'], ['Docking access', 'DockingAccess'], ['Notorious permitted', 'AllowNotorious'],
    ['Tritium in tank', 'FuelLevel', 't'], ['Current jump range', 'JumpRangeCurr', 'LY'],
    ['Maximum range', 'JumpRangeMax', 'LY'], ['Balance', 'finance.CarrierBalance', 'CR'],
    ['Reserve balance', 'finance.ReserveBalance', 'CR'], ['Available balance', 'finance.AvailableBalance', 'CR']
  ]
  const services = rows.filter(row => row.title.startsWith('service.'))
  const space = Object.entries(values.SpaceUsage || {}).filter(([, value]) => typeof value === 'string' || typeof value === 'number')
  const orders = rows.filter(row => row.title.startsWith('order.'))
  return (
    <>
      <Notice value={snapshot} empty='No owned carrier facts have been recorded.' hasData={rows.length} />
      {ids.length > 1 && (
        <div className={styles.controls}>
          <label>Owned carrier
            <select value={carrier} onChange={e => { setSelected(e.target.value); setBefore('') }}>
              {ids.map(id => <option key={id} value={id}>{snapshot.data.rows.find(row => row.entity === id && row.title === 'Callsign')?.details || id}</option>)}
            </select>
          </label>
        </div>
      )}
      {rows.length > 0 && (
        <Card title={values.Name || values.Callsign || 'Owned carrier'}>
          <Facts rows={[
            ...scalar.map(([label, key, unit]) => [label, values[key], unit, 'Last witnessed · ' + date(rows.find(row => row.title === key)?.at)]),
            ['Last confirmed system', values.location?.StarSystem],
            ['Jump state', values.jumpRequest?.state && words(values.jumpRequest.state)],
            ['Requested destination', values.jumpRequest?.request?.SystemName],
            ['Scheduled departure', date(values.jumpRequest?.request?.DepartureTime)]
          ]}
          />
          <p className='text-muted'>Last witnessed carrier facts · {date(rows.reduce((at, row) => row.at > at ? row.at : at, ''))}</p>
          <div className={styles.controls}><Copy value={values.location?.StarSystem} /></div>
        </Card>
      )}
      {services.length > 0 && (
        <Card title='Services'>
          <Table
            label='Carrier services' headers={['Service', 'Activated', 'Enabled', 'Observed']} rows={services.map(row => [
              row.id, words(row.title.slice(8)), show(row.details?.Activated), show(row.details?.Enabled), date(row.at)
            ])}
          />
        </Card>
      )}
      {space.length > 0 && <Card title='Space usage'><Facts rows={space.map(([key, value]) => [words(key), value])} /></Card>}
      {orders.length > 0 && (
        <Card title='Last observed trade orders'>
          <Table
            label='Carrier orders' headers={['Commodity', 'Buy order', 'Sell order', 'Price', 'Cancelled']} rows={orders.map(row => [
              row.id, row.details?.Commodity || row.title.slice(6), show(row.details?.PurchaseOrder), show(row.details?.SaleOrder), show(row.details?.Price, 'CR'), show(row.details?.CancelTrade)
            ])}
          />
        </Card>
      )}
      <Card title='Carrier activity'>
        <Notice value={history} empty='No matching carrier events on this page.' hasData={activity.length} />
        {activity.length > 0 && <Table
          label='Carrier activity' headers={['Event', 'System or order', 'Observed']} rows={activity.map(row => [
            row.id, words(row.kind), row.details?.StarSystem || row.details?.SystemName || row.details?.Commodity || '—', date(row.at)
          ])}
                                />}
        <Pager before={before} next={history.data?.next} setBefore={setBefore} />
      </Card>
    </>
  )
}

export function FleetManager () {
  const [draft, setDraft] = useState('')
  const [filter, setFilter] = useState('')
  const [state, setState] = useState('owned')
  const [cursor, setCursor] = useState({ after: 0, revision: '' })
  const [ship, setShip] = useState('')
  const [mode, setMode] = useState('loadouts')
  const fleet = useRead('getGoOperations', { kind: 'fleet', fleetState: state, commodity: filter, fleetAfter: cursor.after, fleetRevision: cursor.revision, limit: 30 })
  const inspections = useRead('getGoOperations', { kind: mode, id: mode === 'modules' ? '' : ship, limit: mode === 'loadouts' ? 8 : 30 }, !!ship || mode === 'modules')
  const page = fleet.data
  const rows = page?.rows || []
  const selected = rows.find(row => row.entity === ship)
  const reset = () => { setCursor({ after: 0, revision: '' }); setShip('') }
  return (
    <>
      <form className={styles.controls} onSubmit={e => { e.preventDefault(); setFilter(draft.trim()); reset() }}>
        <label>Ship name or model <input value={draft} maxLength={128} onChange={e => setDraft(e.target.value)} /></label>
        <label>Ownership
          <select value={state} onChange={e => { setState(e.target.value); reset() }}>
            <option value='owned'>Owned and in transit</option><option value='in_transit'>In transit</option>
            <option value='sold'>Sold</option><option value=''>All recorded ships</option>
          </select>
        </label><button type='submit'>Find ships</button>
      </form>
      <Notice value={fleet} empty='No matching ships in the resolved fleet.' hasData={rows.length} />
      {page?.fleetCoverage && <p className='text-muted'>{page.fleetTotal} owned · {page.fleetCoverage} coverage</p>}
      {rows.length > 0 && <Table
        label='Resolved fleet' headers={['Ship', 'State', 'Last known location', 'Observed']} rows={rows.map(row => {
          const d = details(row)
          return [row.id, (
            <button key='inspect' type='button' aria-pressed={row.entity === ship && mode !== 'modules'} onClick={() => { setShip(row.entity); setMode('loadouts') }}>
              {d.shipName || d.modelLabel || row.title}{d.current ? ' · current' : ''}
            </button>
          ), words(row.state), [d.system, d.station].filter(Boolean).join(' · ') || '—', date(row.at)]
        })}
                          />}
      <div className={styles.controls}>
        <button type='button' disabled={!cursor.after} onClick={reset}>First page</button>
        <button
          type='button' disabled={!page?.fleetNext} onClick={() => {
            setShip(''); setCursor({ after: page.fleetNext, revision: page.fleetRevision })
          }}
        >Next page
        </button>
        <button type='button' aria-pressed={mode === 'modules'} onClick={() => setMode('modules')}>Stored modules</button>
      </div>
      {(selected || mode === 'modules') && (
        <Card title={mode === 'modules' ? 'Stored modules' : details(selected).shipName || details(selected).modelLabel || 'Selected ship'}>
          {selected && mode !== 'modules' && (
            <>
              <Facts rows={[
                ['Rebuy observed', details(selected).Rebuy ?? details(selected).rebuy, 'CR'],
                ['Transfer cost observed', details(selected).TransferPrice ?? details(selected).TransferCost, 'CR'],
                ['Transfer time observed', details(selected).TransferTime, 's']
              ]}
              />
              <div className={styles.controls}>
                <button type='button' aria-pressed={mode === 'loadouts'} onClick={() => setMode('loadouts')}>Loadouts</button>
                <button type='button' aria-pressed={mode === 'fleet-history'} onClick={() => setMode('fleet-history')}>Ownership and transfers</button>
              </div>
            </>
          )}
          <Notice value={inspections} empty='No matching witnessed details.' hasData={inspections.data?.rows?.length} />
          {mode === 'loadouts'
            ? inspections.data?.rows?.map(row => <details key={row.id}><summary>Fitted loadout · {date(row.at)}</summary><HistoricalLoadout rows={details(row).Modules} /></details>)
            : inspections.data?.rows?.length > 0 && <Table
                label={mode === 'modules' ? 'Stored modules' : 'Ownership history'} headers={['Record', 'Observed', 'Details']} rows={inspections.data.rows.map(row => [
                  row.id, mode === 'modules' ? row.title : words(row.kind), date(row.at), [
                    details(row).StarSystem || details(row).SystemName, details(row).TransferCost != null ? show(details(row).TransferCost, 'CR') : '',
                    details(row).TransferTime != null ? show(details(row).TransferTime, 's') : ''
                  ].filter(Boolean).join(' · ') || '—'
                ])}
                                                    />}
        </Card>
      )}
    </>
  )
}

function HistoricalLoadout ({ rows }) {
  if (!Array.isArray(rows) || !rows.length) return <p className='text-muted'>No fitted module attributes in this record.</p>
  return (
    <Table
      label='Historical fitted modules' headers={['Slot', 'Module', 'State', 'Final engineering']} rows={rows.map((module, n) => [
        n, module.Slot, words(module.Item), show(module.On),
        module.Engineering
          ? (
            <details><summary>{[module.Engineering.BlueprintName, module.Engineering.Level].filter(v => v != null).join(' · ') || 'Engineering observed'}</summary>
              {module.Engineering.ExperimentalEffect && <p>{words(module.Engineering.ExperimentalEffect)}</p>}
              <Facts rows={(module.Engineering.Modifiers || []).map((modifier, i) => [words(modifier.Label) + (i ? ' ' : ''), modifier.Value])} />
            </details>
            )
          : '—'
      ])}
    />
  )
}

export function ShipStatistics () {
  const workspace = useRead('getGoWorkspace')
  const identity = useRead('getGoShipName')
  const effective = useRead('getGoEngineeredStatistics')
  const fitting = useRead('getShipStatus')
  const [slot, setSlot] = useState('')
  const parity = workspace.data?.parity
  const ship = parity?.ship
  const status = parity?.status
  const power = effective.data
  const selected = fitting.data?.modules?.[slot]
  return (
    <>
      <Notice value={workspace} empty='No fitted ship has been witnessed.' hasData={ship?.shipType} />
      {ship?.shipType && <h3 className='text-info'>{[identity.data?.shipName, identity.data?.shipType || fitting.data?.type].filter(Boolean).join(' · ')}</h3>}
      <Card title='Jump, mass and capacity'>
        <Facts rows={[
          ['Reported maximum jump range', ship?.maxJumpRangeLY, 'LY'], ['Unladen mass', ship?.unladenMassT, 't'],
          ['Main fuel', status?.state === 'known' ? status.fuelMainT : ship?.fuelMainT, 't'], ['Fuel capacity', ship?.fuelCapacityT, 't'],
          ['Cargo carried', status?.state === 'known' ? status.cargoT : parity?.cargo?.count, 't'], ['Cargo capacity', ship?.cargoCapacityT, 't'],
          ['Hull integrity', ship?.hullHealth == null ? null : ship.hullHealth * 100, '%'], ['Insurance rebuy', ship?.rebuyCredits, 'CR']
        ]}
        />
        <small className='text-muted'>Loadout · {date(ship?.loadoutAt)} · Status · {date(status?.observedAt)}</small>
      </Card>
      <Card title='Rated power'>
        <Facts rows={[
          ['Plant capacity', power?.capacityMW, 'MW'], ['Stowed draw', power?.stowedMW, 'MW'],
          ['Deployed draw', power?.deployedMW, 'MW'], ['Deployed load', power?.deployedPercent, '%']
        ]}
        />
        {power?.unknownPower > 0 && <p className='text-muted'>{power.unknownPower} fitted power inputs unverified. Full draw is unknown.</p>}
        {power?.knownPriorityMW && (
          <details><summary>Known power by priority</summary>
            <Facts rows={power.knownPriorityMW.map((value, i) => ['Priority ' + (i + 1), value, 'MW'])} />
          </details>
        )}
      </Card>
      <Card title='Fitted modules'>
        <div className={styles.controls}>
          <label>Inspect module
            <select value={slot} onChange={e => setSlot(e.target.value)}>
              <option value=''>Choose a slot</option>
              {Object.values(fitting.data?.modules || {}).map(module => <option key={module.slot} value={module.slot}>{module.slot} · {module.name}</option>)}
            </select>
          </label>
        </div>
        {selected && <ShipModuleInspectorPanel module={selected} setSelectedModule={() => setSlot('')} />}
        {slot && <Facts rows={(power?.modules?.find(module => module.slot === slot)?.attributes || []).map(attribute => [
          words(attribute.label), attribute.value, '', attribute.source
        ])}
                 />}
        <details><summary>Unavailable performance figures</summary>
          {(power?.unavailable || []).map(value => <p key={value}>{value}</p>)}
        </details>
      </Card>
    </>
  )
}
