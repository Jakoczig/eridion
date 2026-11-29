import { useState } from 'react'
import { Card, Copy, Facts, Notice, Pager, Table, date, show, styles, useAction, useRead, words } from './shared'

export async function readFile (file) {
  if (!file || file.size > 512 * 1024) throw Error('Choose a file up to 512 KiB.')
  const bytes = new Uint8Array(await file.arrayBuffer())
  let binary = ''
  for (let i = 0; i < bytes.length; i += 8192) binary += String.fromCharCode(...bytes.subarray(i, i + 8192))
  return btoa(binary)
}

export function ExplorationLog () {
  const [view, setView] = useState('visits')
  const [before, setBefore] = useState('')
  const read = useRead('getG4DExplorationLog', { view, before })
  return (
    <>
      <div className={styles.controls}>
        <label>Log view
          <select value={view} onChange={event => { setView(event.target.value); setBefore('') }}>
            <option value='visits'>System visits</option><option value='survey'>Surveys and sale events</option>
          </select>
        </label>
      </div>
      <Notice value={read} empty='No matching expedition observations.' hasData={read.data?.rows?.length} />
      {read.data?.rows?.length > 0 && <Table
        label='Exploration observations' headers={['System', 'Journal event', 'Body', 'Observed']} rows={read.data.rows.map(row => [
          row.id, row.system ? <>{row.system} <Copy value={row.system} /></> : '—', words(row.kind), row.subject || '—', date(row.at)
        ])}
                                      />}
      <Pager before={before} next={read.data?.next} setBefore={setBefore} />
    </>
  )
}

export function Missions () {
  const read = useRead('getGoWorkspace')
  const [tab, setTab] = useState('active')
  const missions = read.data?.activity?.missions
  const rows = missions?.[tab] || []
  return (
    <>
      <div className={styles.controls}>
        <label>Mission list
          <select value={tab} onChange={e => setTab(e.target.value)}>
            <option value='active'>Active missions</option><option value='recent'>Recent outcomes</option>
          </select>
        </label>
      </div>
      <Notice value={read} empty={missions?.snapshotKnown ? 'No matching missions.' : 'A complete mission list has not been witnessed.'} hasData={rows.length} />
      {missions?.truncated && <p role='status'>The journal projection is partial.</p>}
      {rows.map((mission, index) => (
        <Card key={index} title={mission.localizedName || mission.name || 'Mission'}>
          <Facts rows={[
            ['State when observed', words(mission.state)], ['Faction', mission.faction],
            ['Destination', mission.destinationSystem], ['Commodity', mission.commodity],
            ['Units required', mission.count], ['Units recorded', mission.progress],
            ['Offered reward', mission.reward, 'CR'], ['Deadline', date(mission.expiry)]
          ]}
          />
          <div className={styles.controls}><Copy value={mission.destinationSystem} /></div>
        </Card>
      ))}
    </>
  )
}

export function LocalActivity () {
  const [filter, setFilter] = useState('')
  const [faction, setFaction] = useState('')
  const [ticks, setTicks] = useState(false)
  const read = useRead('getG4DLocalActivity', { context: 'missions', faction, ticks })
  const rings = useRead('getMiningRings')
  const power = useRead('getPowerplay')
  const current = power.data?.currentSystem
  return (
    <>
      {current?.name && <Facts rows={[
        ['Current system', current.name], ['Powerplay state', current.powerState], ['Powers', current.powers?.join(', ')]
      ]}
                        />}
      {rings.data?.rings?.length > 0 && (
        <Card title='Observed rings in this system'>
          <Table
            label='Mining hotspots' headers={['Ring', 'Class', 'Hotspots']} rows={rings.data.rings.map((ring, index) => [
              index, ring.bodyName, ring.ringType, (ring.hotspots || []).map(spot => words(spot.key) + ' ×' + spot.count).join(', ') || '—'
            ])}
          />
        </Card>
      )}
      <Card title='Private local activity'>
        <form className={styles.controls} onSubmit={event => { event.preventDefault(); setFaction(filter.trim()) }}>
          <label>Faction <input value={filter} maxLength={128} onChange={event => setFilter(event.target.value)} /></label>
          <button type='submit'>Filter</button>
          <label className={styles.checkbox}><input type='checkbox' checked={ticks} onChange={event => setTicks(event.target.checked)} /> Show tick evidence</label>
        </form>
        <Notice value={read} empty='No matching local activity records.' hasData={read.data?.length} />
        {read.data?.length > 0 && <Table
          label='Local BGS activity' headers={['Observed', 'Faction', 'Journal activity', 'Amount', 'Evidence']} rows={read.data.map((row, i) => [
            row.event + ':' + row.ordinal + ':' + i, date(row.at), row.faction || '—', words(row.category), show(row.amount, row.unit), words(row.qualifier)
          ])}
                                  />}
      </Card>
    </>
  )
}

export function NeutronPlotter () {
  const data = useRead('getGoFieldView')
  const [file, setFile] = useState('')
  const [name, setName] = useState('')
  const [selected, setSelected] = useState('')
  const [cursor, setCursor] = useState('')
  const [reviewed, setReviewed] = useState(false)
  const [removing, setRemoving] = useState(false)
  const [fileError, setFileError] = useState('')
  const active = data.data?.plan
  const id = selected || active?.id || ''
  const saved = useRead('getGoItinerary', { id }, !!id)
  const action = useAction(() => { data.refresh(); saved.refresh() })
  const plan = saved.data
  const index = cursor === '' ? plan?.next : Number(cursor)
  const nextName = plan?.waypoints?.[index]?.name
  const validCursor = Number.isInteger(index) && index >= 0 && index <= (plan?.waypoints?.length ?? -1)
  return (
    <>
      <p className='text-muted'>Import a Spansh CSV to follow its waypoints alongside your in-game route.</p>
      <div className={styles.controls}><a href='https://spansh.co.uk/plotter' target='_blank' rel='noopener noreferrer' className='text-link'>Open Spansh plotter</a></div>
      <Notice value={data} empty={data.data?.state === 'module_disabled' ? 'Itinerary tracking is disabled in the launcher.' : 'No active itinerary.'} hasData={!!active} />
      {active && (
        <Card title={active.name}>
          <Facts rows={[
            ['Current system', data.data.currentSystem], ['Game target', data.data.gameTarget],
            ['Waypoints reached', data.data.completed + ' / ' + data.data.total],
            ['Next planned waypoint', data.data.next?.name], ['Progress state', words(data.data.state)]
          ]}
          />
          <div className={styles.controls}><Copy value={data.data.next?.name} /></div>
        </Card>
      )}
      <Card title='Import itinerary'>
        <form
          className={styles.controls} onSubmit={async e => {
            e.preventDefault()
            const result = await action.run('importGoItinerary', { name: name.trim(), csvBase64: file }, 'Itinerary imported')
            if (result) { setSelected(''); setCursor(''); setReviewed(false); setRemoving(false) }
          }}
        >
          <label>Spansh CSV <input
            type='file' accept='.csv,text/csv' onChange={async e => {
              const chosen = e.target.files[0]
              setFile('')
              setFileError('')
              if (!chosen) return
              try { setFile(await readFile(chosen)); setName(chosen.name.replace(/\.csv$/i, '').slice(0, 128)) } catch (error) { setFileError(error.message) }
            }}
                            />
          </label>
          <label>Plan name <input value={name} maxLength={128} onChange={e => setName(e.target.value)} /></label>
          <button type='submit' disabled={!file || !name.trim() || action.busy}>Import CSV</button>
        </form>
        {fileError && <p role='status'>{fileError}</p>}
      </Card>
      {data.data?.plans?.length > 0 && (
        <Card title='Saved plans'>
          <div className={styles.controls}>
            <label>Plan
              <select value={id} onChange={e => { setSelected(e.target.value); setCursor(''); setReviewed(false); setRemoving(false) }}>
                {data.data.plans.map(choice => <option value={choice.id} key={choice.id}>{choice.name}</option>)}
              </select>
            </label>
          </div>
          <Notice value={saved} />
          {plan && (
            <>
              <div className={styles.controls}>
                <label>Next waypoint index <input type='number' min='0' max={plan.waypoints.length} value={index} onChange={e => { setCursor(e.target.value); setReviewed(false) }} /></label>
                <label className={styles.checkbox}><input type='checkbox' checked={reviewed} onChange={e => setReviewed(e.target.checked)} /> I reviewed this waypoint</label>
                <button
                  type='button' disabled={!validCursor || !reviewed || action.busy} onClick={async () => {
                    const result = await action.run('editGoItinerary', { id, next: index, acknowledge: true }, 'Manual progress saved')
                    if (result) setReviewed(false)
                  }}
                >Activate or correct progress
                </button>
              </div>
              {!plan.active && (
                <div className={styles.controls}>
                  <label className={styles.checkbox}>
                    <input type='checkbox' checked={removing} onChange={e => setRemoving(e.target.checked)} /> I reviewed the saved plan to remove
                  </label>
                  <button
                    type='button' disabled={!removing || action.busy} onClick={async () => {
                      const result = await action.run('deleteGoItinerary', { id, hash: plan.hash, acknowledge: true }, 'Saved plan removed')
                      if (result) { setSelected(''); setCursor(''); setReviewed(false); setRemoving(false) }
                    }}
                  >Remove inactive plan
                  </button>
                </div>
              )}
              <p>Selected waypoint · {validCursor ? nextName || 'Complete' : 'Outside the plan'}</p>
              <details><summary>Waypoints</summary>
                <Table
                  label='Saved waypoints' headers={['Index', 'System', 'Neutron', 'Refuel']} rows={plan.waypoints.map((waypoint, ordinal) => [
                    ordinal, ordinal, waypoint.name, show(waypoint.neutron), show(waypoint.refuel)
                  ])}
                />
              </details>
            </>
          )}
        </Card>
      )}
      {action.notice && <p role='status'>{action.notice}</p>}
    </>
  )
}

export function ButtonPane () {
  const files = useRead('getKeybindFiles', {}, true, 0)
  const [preset, setPreset] = useState('')
  const [filter, setFilter] = useState('')
  const [fileError, setFileError] = useState('')
  const [selectedFile, setSelectedFile] = useState(null)
  const active = preset || files.data?.files?.find(row => row.active)?.name || files.data?.files?.[0]?.name || ''
  const known = useRead('getKeybinds', { preset: active }, !!active && !selectedFile, 0)
  const action = useAction()
  const config = selectedFile || known.data
  const rows = Object.entries(config?.bindings || {}).filter(([key]) => words(key).toLowerCase().includes(filter.trim().toLowerCase())).sort(([a], [b]) => a.localeCompare(b))
  const binding = key => key ? (key.display || key.key) + ' · ' + words(key.device) : '—'
  return (
    <>
      <p className='text-muted'>Review the controls in a game preset. Control activation requires a supported, authorized game action.</p>
      <div className={styles.controls}>
        {files.data?.files?.length > 0 && (
          <label>Game preset
            <select value={active} onChange={e => { setPreset(e.target.value); setSelectedFile(null) }}>
              {files.data.files.map(row => <option key={row.name} value={row.name}>{row.name}{row.active ? ' · active' : ''}</option>)}
            </select>
          </label>
        )}
        <label>Read a .binds file <input
          type='file' accept='.binds' disabled={action.busy} onChange={async e => {
            const file = e.target.files[0]
            setFileError('')
            if (!file) return
            try {
              const data = await action.run('getG4DBindingGuide', { base64: await readFile(file) })
              if (data) setSelectedFile(data)
            } catch (error) { setFileError(error.message) }
          }}
                                  />
        </label>
        <label>Find a control <input value={filter} maxLength={128} onChange={e => setFilter(e.target.value)} /></label>
      </div>
      {config?.presetName && <h3>{config.presetName}</h3>}
      {(fileError || action.notice || known.error) && <p role='status'>{fileError || action.notice || known.error}</p>}
      {rows.length > 0
        ? <Table
            label='Preset controls' headers={['Control', 'Primary', 'Secondary', 'Modifier']} rows={rows.slice(0, 160).map(([key, entry]) => [
              key, words(key), binding(entry.primary || entry.binding), binding(entry.secondary), binding(entry.modifier)
            ])}
          />
        : <p className='text-muted'>{config ? 'No matching controls.' : 'Select a detected preset or read a .binds file.'}</p>}
      {rows.length > 160 && <p className='text-muted'>Showing 160 controls. Filter to narrow the list.</p>}
    </>
  )
}
