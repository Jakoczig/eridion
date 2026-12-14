import { useState } from 'react'
import { sendEvent } from 'lib/socket'
import { NativePlanner } from './native-planner'
import { GameActions } from './game-actions'
import { BGSTally } from './bgs-tally'
import { Card, Copy, Facts, Notice, Pager, Table, date, styles, useAction, useRead, words } from './shared'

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
      <Notice value={read} empty='No entries' hasData={read.data?.rows?.length} />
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
      <Notice value={read} empty={missions?.snapshotKnown ? 'No missions' : 'No mission list yet'} hasData={rows.length} />
      {missions?.truncated && <p role='status'>Partial list</p>}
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
      <BGSTally />
    </>
  )
}

// G4I final refinement: the Spansh page is the planner and the saved plans.
// Each saved plan shows its planner, From and To, with Import (make it the
// active route at its saved progress) and Delete (inactive plans only).
export function NeutronPlotter () {
  const data = useRead('getGoFieldView')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const plans = data.data?.plans || []
  // Only a refusal is shown; a successful import or delete shows itself.
  const run = async (name, args) => {
    setBusy(true)
    setError('')
    try { await sendEvent(name, args) } catch (failure) { setError(failure.message) } finally { setBusy(false); data.refresh() }
  }
  return (
    <>
      <NativePlanner />
      {plans.length > 0 && (
        <Card title='Saved plans'>
          <Table
            label='Saved plans' headers={['Planner', 'From', 'To', '', '']} rows={plans.map(plan => [
              plan.id,
              plannerName(plan),
              plan.from || '—',
              // 14 December: a plan that finishes at the known system nearest
              // a destination Spansh did not know names where to continue.
              (plan.to || '—') + (plan.planner?.intendedDestination ? ' · then ' + plan.planner.intendedDestination : ''),
              <button key='import' type='button' disabled={busy || plan.active} onClick={() => run('setGoRouteLifecycle', { id: plan.id, revision: plan.revision, action: 'activate', acknowledge: true })}>Import</button>,
              <button key='delete' type='button' disabled={busy || plan.active} title={plan.active ? 'The active route cannot be deleted' : ''} onClick={() => run('deleteGoItinerary', { id: plan.id, hash: plan.hash, acknowledge: true })}>Delete</button>
            ])}
          />
          {error && <small role='status'>{error}</small>}
        </Card>
      )}
    </>
  )
}

function plannerName (plan) {
  if (plan.source === 'spansh_planner') return words(plan.kind || 'Spansh')
  return words(plan.kind || plan.source || 'Imported')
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
      <GameActions />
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
