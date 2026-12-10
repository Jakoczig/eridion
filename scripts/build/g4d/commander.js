import { useState } from 'react'
import { goalCards } from 'lib/goal-cards'
import { Card, Copy, Facts, Notice, Pager, Table, date, details, show, styles, useAction, useRead, words } from './shared'

const rankTitle = { explore: 'Exploration', exobiologist: 'Exobiology', cqc: 'CQC' }
const rankLabel = category => rankTitle[category.toLowerCase()] || category[0].toUpperCase() + category.slice(1)
const fact = (cmdr, field) => cmdr?.facts?.find(entry => entry.field === field)
const origin = record => record ? (record.source || 'Journal') + (record.stale ? ' · last known' : '') + (record.observedAt || record.fetchedAt ? ' · ' + date(record.observedAt || record.fetchedAt) : '') : ''

function Ranks ({ ranks }) {
  return (
    <>{ranks.length
      ? <Table
          label='Pilot ranks' headers={['Category', 'Grade', 'Progress', 'Evidence']} rows={ranks.map(rank => [
            rank.category, rankLabel(rank.category), show(rank.rank),
            rank.progress == null ? '—' : <><progress max='100' value={rank.progress} aria-label={rankLabel(rank.category) + ' progress'} /> {show(rank.progress, '%')}</>,
            origin(rank) || 'Journal'
          ])}
        />
      : <p className='text-muted'>Rank evidence unavailable.</p>}
    </>
  )
}

// Game update 4.5: the newest crime records the journal reported, per
// jurisdiction. An amount the game did not report stays blank, never 0.
const CRIME = { unconfirmed: 'Unconfirmed', confirmed: 'Confirmed', paid: 'Paid' }
export function crimeRow (record, index) {
  const amounts = [['Bounty', record.bounty], ['Fine', record.fine]].filter(([, amount]) => Number.isFinite(amount) && amount > 0)
  return [
    index, record.name, CRIME[record.status] + (Number.isFinite(record.tier) ? ' · Tier ' + record.tier : ''),
    amounts.map(([label, amount]) => label + ' ' + amount.toLocaleString() + ' CR').join(' · ') || null, date(record.at)
  ]
}

export function CommanderOverview () {
  const commander = useRead('getGoCommanderOverview')
  const legal = useRead('getGoLegalStatus')
  const workspace = useRead('getGoWorkspace')
  const value = commander.data
  const credits = fact(value, 'credits')
  const debt = fact(value, 'debt')
  const standing = workspace.data?.activity?.commander?.reputation || []
  return (
    <>
      <Notice value={commander} empty='Commander identity unavailable.' hasData={value?.name} />
      {value?.name && <h3 className='text-info'>{value.name}</h3>}
      {value?.journalMismatch && <p role='status'>Showing the selected profile. The game journal is on a different commander.</p>}
      <Facts rows={[
        ['Ship', [value?.shipName, value?.shipType].filter(Boolean).join(' · ')],
        ['System', value?.system],
        ['Credits', credits?.value, 'CR', origin(credits)],
        ['Debt', debt?.value, 'CR', origin(debt)],
        ['Owned ships recorded', value?.fleetCount],
        ...(legal.data?.status ? [['Legal status', words(legal.data.status)]] : [])
      ]}
      />
      {legal.data?.records?.length > 0 && (
        <Card title='Crime records'>
          <Table label='Crime records' headers={['Jurisdiction', 'Status', 'Amount', 'Reported']} rows={legal.data.records.map(crimeRow)} />
        </Card>
      )}
      <Card title='Pilot ranks'><Ranks ranks={value?.ranks || []} /></Card>
      <Card title='Superpower reputation'>
        {standing.length ? <Facts rows={standing.map(row => [row.faction, row.value, '%'])} /> : <p className='text-muted'>Reputation has not been observed.</p>}
      </Card>
    </>
  )
}

export function SessionSummary () {
  const workspace = useRead('getGoWorkspace')
  const summary = useRead('getG4DSessionEvidence')
  const commander = useRead('getGoCommanderOverview')
  const activity = workspace.data?.activity?.commander
  const session = activity?.session
  const credit = fact(commander.data, 'credits')
  const known = !!session?.startedAt
  return (
    <>
      <Notice value={workspace} empty='Load a game session to begin tracking activity.' hasData={known} />
      <Facts rows={[
        ['Started', date(session?.startedAt)], ['Last event', date(session?.lastEventAt)],
        ['Session state', session?.gameState], ['Jump count', known ? session.jumps : null],
        ['Observed jump distance', summary.data?.jumpDistanceLY, 'LY'],
        ['Systems visited', summary.data?.systemsVisited], ['Purchased units', known ? session.boughtUnits : null],
        ['Sold units', known ? session.soldUnits : null]
      ]}
      />
      <Card title='Credits and trade'>
        <Facts rows={[
          ['Opening balance', summary.data?.creditsAtStart, 'CR', 'Journal LoadGame'],
          ['Last verified balance', credit?.value, 'CR', origin(credit)],
          ['Commodity expenditure', summary.data?.tradeSpent, 'CR'], ['Commodity sale receipts', summary.data?.tradeReceipts, 'CR']
        ]}
        />
        {summary.error && <Notice value={summary} />}
      </Card>
      <Card title='Rank progress'><Ranks ranks={commander.data?.ranks || []} /></Card>
    </>
  )
}

export function CommunityGoals () {
  const page = useRead('getGoOperations', { kind: 'goals', limit: 30 })
  const providers = useRead('getGoProviderGameplay')
  const action = useAction(page.refresh)
  const cards = goalCards(page.data)
  const past = (page.data?.rows || []).filter(row => row.entity && (row.kind === 'CommunityGoalReward' || !page.data?.goalMembership?.ids?.includes(row.entity)))
  const canRefresh = providers.data?.some(provider => provider.id === 'frontier' && provider.readReady)
  return (
    <>
      <div className={styles.controls}>
        <button type='button' disabled={!canRefresh || action.busy} onClick={() => action.run('refreshGoCommunityGoals', {}, 'Frontier goals refreshed')}>Refresh Frontier goals</button>
      </div>
      {!canRefresh && providers.data && <p className='text-muted'>Enable Frontier reads in the launcher to refresh global goals.</p>}
      <Notice value={page} empty='No goals in the saved snapshots.' hasData={cards.length || past.length} />
      {cards.map(goal => (
        <Card key={goal.id} title={goal.title}>
          <p className='text-info'>{[goal.system, goal.station].filter(Boolean).join(' · ') || 'Location unreported'}</p>
          <div className={styles.controls}><Copy value={goal.system} /></div>
          {goal.objective && <p>{goal.objective}</p>}
          <Facts rows={[
            ['Participation', goal.subscribed ? 'Subscribed' : 'Global goal'],
            ['Status', goal.complete == null ? null : goal.complete ? 'Complete' : 'In progress when observed'],
            ['Deadline', date(goal.expiry)], ['Global total', goal.total], ['Global target', goal.target],
            ...(goal.subscribed ? [['Your contribution', goal.contribution], ['Tier', goal.tier], ['Received reward', goal.reward, 'CR']] : [])
          ]}
          />
          <small className='text-muted'>{[goal.remote ? (goal.stale ? 'Expired Frontier snapshot' : 'Frontier snapshot') + ' · ' + date(goal.fetched) : null, goal.observed ? 'Journal evidence · ' + date(goal.observed) : null].filter(Boolean).join(' / ')}</small>
        </Card>
      ))}
      {past.length > 0 && (
        <details><summary>Past participation and rewards</summary>
          <Table
            label='Goal history' headers={['Goal', 'Event', 'Reward', 'Observed']} rows={past.map(row => [
              row.id, details(row).Title || 'Goal ' + row.entity, words(row.kind), show(details(row).Reward, 'CR'), date(row.at)
            ])}
          />
        </details>
      )}
      {action.notice && <p role='status'>{action.notice}</p>}
    </>
  )
}

export function WingCrew () {
  const [kind, setKind] = useState('wing')
  const [before, setBefore] = useState('')
  const read = useRead('getGoOperations', { kind, before, limit: 30 })
  const page = read.data
  return (
    <>
      <div className={styles.controls}>
        <label>Activity
          <select value={kind} onChange={e => { setKind(e.target.value); setBefore('') }}>
            <option value='wing'>Wing</option><option value='crew'>Crew and multicrew</option><option value='squadron'>Squadron</option>
          </select>
        </label>
      </div>
      <p className='text-muted'>Last witnessed journal activity. Presence is unverified.</p>
      <Notice value={read} empty='No matching wing or crew records.' hasData={page?.rows?.length} />
      {page?.rows?.length > 0 && <Table
        label='Crew activity' headers={['Event', 'Reported members', 'Role or rank', 'Observed']} rows={page.rows.map(row => {
          const d = details(row)
          const people = [d.Name, d.Captain, d.SquadronName, ...(Array.isArray(d.Others) ? d.Others : []), ...(Array.isArray(d.Members) ? d.Members : [])].filter(x => typeof x === 'string').join(', ')
          return [row.id, words(row.kind), people || '—', show(d.Role ?? d.NewRank ?? d.CurrentRank ?? d.CombatRank), date(row.at)]
        })}
                                 />}
      <Pager before={before} next={page?.next} setBefore={setBefore} />
    </>
  )
}
