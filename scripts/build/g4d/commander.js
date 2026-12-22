import { useState } from 'react'
import { activeGoalCards, goalSource } from 'lib/goal-cards'
import { Card, Copy, Facts, Notice, Pager, Table, date, details, show, styles, useAction, useRead, words } from './shared'
import { percent, pilotCategories, rankLevel, rankName } from './ranks'

const fact = (cmdr, field) => cmdr?.facts?.find(entry => entry.field === field)

const SESSION = { in_game: 'In game', main_menu: 'Main menu', loaded: 'Game loaded', shutdown: 'Offline' }
const amount = value => value == null || value === '' ? null : show(value)

function Bar ({ value, label }) {
  const pct = percent(value)
  if (pct == null) return null
  return (
    <div className={styles.bar}>
      <div className={styles.track} role='progressbar' aria-label={label} aria-valuemin='0' aria-valuemax='100' aria-valuenow={pct}><i style={{ width: pct + '%' }} /></div>
      <span className={styles.pct}>{pct}%</span>
    </div>
  )
}

function RankTiles ({ ranks }) {
  const byCategory = Object.fromEntries(ranks.map(rank => [String(rank.category).toLowerCase(), rank]))
  const tiles = pilotCategories.filter(([category]) => rankName(category, byCategory[category]?.rank) != null)
  if (!tiles.length) return <p className='text-muted'>—</p>
  return (
    <div className={styles.ranks}>
      {tiles.map(([category, label, icon]) => {
        const rank = byCategory[category]
        return (
          <article key={category} className={styles.rank}>
            <i className={'icon daedalus-terminal-' + icon} aria-hidden='true' />
            <div>
              <span className={styles.label + ' text-primary'}>{label}</span>
              <strong className={styles.rankName + ' text-info'}>{rankName(category, rank.rank)}</strong>
              <Bar value={rank.progress} label={label + ' progress'} />
            </div>
          </article>
        )
      })}
    </div>
  )
}

function Standing ({ ranks, reputation }) {
  const naval = Object.fromEntries(ranks.map(rank => [String(rank.category).toLowerCase(), rank]))
  const rows = ['Federation', 'Empire', 'Alliance'].map(power => {
    const value = reputation.find(row => row.faction === power)?.value
    const rank = power === 'Alliance' ? null : rankName(power.toLowerCase(), naval[power.toLowerCase()]?.rank)
    return { power, value, rank }
  }).filter(row => row.value != null || row.rank)
  if (!rows.length) return <p className='text-muted'>—</p>
  return (
    <div className={styles.standing}>
      {rows.map(row => (
        <div key={row.power} className={styles.standingRow}>
          <div className={styles.standingTop}><strong className='text-info'>{row.power}</strong>{percent(row.value) != null && <span className='text-secondary'>{show(Math.round(Number(row.value)))}%</span>}</div>
          {row.rank && row.rank !== 'None' && <span className={styles.sub + ' text-muted'}>{row.rank}</span>}
          {percent(row.value) != null && <div className={styles.track} aria-hidden='true' style={{ marginTop: '.4rem' }}><i style={{ width: percent(row.value) + '%' }} /></div>}
        </div>
      ))}
    </div>
  )
}

function Metric ({ label, value, unit, className = 'text-info' }) {
  return (
    <div>
      <span className={styles.label + ' text-primary'}>{label}</span>
      <span className={styles.value + ' ' + (value == null ? 'text-muted' : className)}>{value == null ? '—' : <>{value}{unit && <small className='text-muted'> {unit}</small>}</>}</span>
    </div>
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
  const credits = fact(value, 'credits')?.value
  const debt = fact(value, 'debt')?.value
  const activity = workspace.data?.activity?.commander
  const reputation = activity?.reputation || []
  const ranks = value?.ranks || []
  const state = SESSION[activity?.session?.gameState]
  const squadron = details(value?.squadron?.[0])
  const power = details(value?.powerplay?.[0])
  const status = legal.data?.status
  const records = legal.data?.records || []
  return (
    <>
      <Notice value={commander} hasData={value?.name} />
      {value?.journalMismatch && <p role='status' className='text-warning'>The game is on another commander</p>}
      <section className={styles.profile} aria-label='Commander'>
        <div className={styles.portrait}>
          {value?.avatar ? <img src={value.avatar} alt={'Portrait of ' + (value.name || 'the commander')} /> : <img className={styles.emblem} src='/eridion-logo.svg' alt='' aria-hidden='true' />}
        </div>
        <div className={styles.identity}>
          <h3 className='text-info'><span className={styles.cmdr + ' text-primary'}>CMDR</span>{value?.name || '—'}</h3>
          {state && <p className={styles.presence + ' ' + (activity?.session?.gameState === 'in_game' ? 'text-success' : 'text-muted')}>{state}</p>}
          <div className={styles.pair}>
            <div>
              <span className={styles.label + ' text-primary'}>Current ship</span>
              <span className={styles.value + ' text-info'}>{value?.shipName || value?.shipType || '—'}</span>
              {value?.shipName && value?.shipType && <span className={styles.sub + ' text-muted'}>{value.shipType}</span>}
            </div>
            <div>
              <span className={styles.label + ' text-primary'}>Current system</span>
              <span className={styles.value + ' text-info'}>{value?.system || '—'}</span>
            </div>
          </div>
        </div>
        <div className={styles.summary}>
          <span className={styles.label + ' text-primary'}>Credits</span>
          <div className={styles.credits + ' text-info'}>{credits == null ? <span className='text-muted'>—</span> : <>{show(credits)} <small className='text-muted'>CR</small></>}</div>
          <div className={styles.summaryGrid}>
            <Metric label='Fleet' value={value?.fleetCount == null ? null : value.fleetCount + (value.fleetCount === 1 ? ' ship' : ' ships')} />
            <Metric label='Legal status' value={status ? words(status) : null} className={status === 'Clean' ? 'text-success' : 'text-warning'} />
            <Metric label='Debt' value={amount(debt)} unit={debt == null ? '' : 'CR'} />
            <Metric label='Squadron' value={squadron.SquadronName || null} />
          </div>
        </div>
      </section>
      <div className={styles.columns}>
        <section aria-label='Pilot ranks'>
          <h3 className={styles.sectionTitle + ' text-primary'}>Pilot ranks</h3>
          <RankTiles ranks={ranks} />
        </section>
        <section aria-label='Superpower standing'>
          <h3 className={styles.sectionTitle + ' text-primary'}>Superpower standing</h3>
          <Standing ranks={ranks} reputation={reputation} />
        </section>
      </div>
      {(records.length > 0 || power.Power) && (
        <div className={styles.bottom}>
          {records.length > 0
            ? (
              <details className={styles.legal}>
                <summary className='text-primary'>Crime records</summary>
                <Table label='Crime records' headers={['Jurisdiction', 'Status', 'Amount', 'Last reported']} rows={records.map(crimeRow)} />
              </details>
              )
            : <div />}
          {power.Power && (
            <div className={styles.pledge}>
              <span className={styles.label + ' text-primary'}>Powerplay</span>
              <span className={styles.value + ' text-info'}>{power.Power}</span>
              {rankLevel(power.Rank) != null && <span className={styles.sub + ' text-muted'}>Rank {rankLevel(power.Rank)}{power.Merits != null ? ' · ' + show(power.Merits) + ' merits' : ''}</span>}
            </div>
          )}
        </div>
      )}
    </>
  )
}

export function SessionSummary () {
  const workspace = useRead('getGoWorkspace')
  const summary = useRead('getG4DSessionEvidence')
  const commander = useRead('getGoCommanderOverview')
  const activity = workspace.data?.activity?.commander
  const session = activity?.session
  const credits = fact(commander.data, 'credits')?.value
  const known = !!session?.startedAt
  return (
    <>
      <Notice value={workspace} empty='No game session yet' hasData={known} />
      <Facts rows={[
        ['Started', date(session?.startedAt)], ['Last activity', date(session?.lastEventAt)],
        ['Status', SESSION[session?.gameState]], ['Jumps', known ? session.jumps : null],
        ['Distance travelled', summary.data?.jumpDistanceLY, 'LY'],
        ['Systems visited', summary.data?.systemsVisited], ['Units bought', known ? session.boughtUnits : null],
        ['Units sold', known ? session.soldUnits : null]
      ]}
      />
      <Card title='Credits and trade'>
        <Facts rows={[
          ['Credits at start', summary.data?.creditsAtStart, 'CR'],
          ['Credits', credits, 'CR'],
          ['Spent on commodities', summary.data?.tradeSpent, 'CR'], ['Commodity sales', summary.data?.tradeReceipts, 'CR']
        ]}
        />
        {summary.error && <Notice value={summary} />}
      </Card>
      <Card title='Pilot ranks'><RankTiles ranks={commander.data?.ranks || []} /></Card>
    </>
  )
}

// 12 December: only goals that are still running. Stored records, older
// snapshots and past rewards stay in history.
// 19 December: no card means no active goal only after a fresh Frontier
// check; otherwise the line says the goals are not checked or out of date.
function goalsEmpty (data) {
  const source = goalSource(data)
  if (source.state === 'fresh') return 'No active community goals'
  if (source.state === 'stale') return 'Global goals out of date · last checked ' + date(source.fetched)
  return 'Global goals not checked yet'
}

export function CommunityGoals () {
  const page = useRead('getGoOperations', { kind: 'goals', limit: 30 })
  const providers = useRead('getGoProviderGameplay')
  const action = useAction(page.refresh)
  const cards = activeGoalCards(page.data)
  const canRefresh = providers.data?.some(provider => provider.id === 'frontier' && provider.readReady)
  return (
    <>
      {canRefresh && (
        <div className={styles.controls}>
          <button type='button' disabled={action.busy} onClick={() => action.run('refreshGoCommunityGoals', {}, '')}>Refresh</button>
        </div>
      )}
      <Notice value={page} empty={goalsEmpty(page.data)} hasData={cards.length} />
      {cards.map(goal => (
        <Card key={goal.id} title={goal.title}>
          <p className='text-info'>{[goal.system, goal.station].filter(Boolean).join(' · ') || '—'}</p>
          <div className={styles.controls}><Copy value={goal.system} /></div>
          {goal.objective && <p>{goal.objective}</p>}
          <Facts rows={[
            ['Deadline', date(goal.expiry)], ['Global total', goal.total], ['Global target', goal.target],
            ...(goal.subscribed ? [['Your contribution', goal.contribution], ['Tier', goal.tier]] : [])
          ]}
          />
        </Card>
      ))}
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
      <Notice value={read} empty='No activity' hasData={page?.rows?.length} />
      {page?.rows?.length > 0 && <Table
        label='Activity history' headers={['Event', 'Commanders', 'Role or rank', 'Date']} rows={page.rows.map(row => {
          const d = details(row)
          const people = [d.Name, d.Captain, d.SquadronName, ...(Array.isArray(d.Others) ? d.Others : []), ...(Array.isArray(d.Members) ? d.Members : [])].filter(x => typeof x === 'string').join(', ')
          return [row.id, words(row.kind), people || '—', show(d.Role ?? d.NewRank ?? d.CurrentRank ?? d.CombatRank), date(row.at)]
        })}
                                 />}
      <Pager before={before} next={page?.next} setBefore={setBefore} />
    </>
  )
}
