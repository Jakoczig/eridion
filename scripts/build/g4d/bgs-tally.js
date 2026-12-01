import { useEffect, useRef, useState } from 'react'
import { Card, Notice, Pager, Table, date, show, styles, useAccountEpoch, useAction, useRead, words } from './shared'

const scopes = { missions: 'Mission and combat', trade: 'Trade', powerplay: 'Powerplay', colonisation: 'Colonisation', commander: 'All recorded activity' }

function Tally ({ scope }) {
  const [factionDraft, setFactionDraft] = useState('')
  const [faction, setFaction] = useState('')
  const [context, setContext] = useState(scope || 'missions')
  const [ticks, setTicks] = useState(false)
  const [before, setBefore] = useState('')
  const [reviewed, setReviewed] = useState(false)
  const args = { context, faction, ticks, before }
  const read = useRead('getG4DLocalActivity', args)
  const action = useAction()
  const rows = read.data || []
  const last = rows.length === 100 && rows.at(-1)
  const cursor = last ? last.event + ':' + last.ordinal : ''
  function reset () { setBefore(''); setReviewed(false) }
  async function save () {
    const result = await action.run('exportG4FLocalActivity', { ...args, acknowledge: true })
    if (result?.csv) {
      const url = URL.createObjectURL(new Blob([result.csv], { type: 'text/csv;charset=utf-8' }))
      const download = document.createElement('a')
      download.href = url
      download.download = 'eridion-private-activity.csv'
      download.click()
      setTimeout(() => URL.revokeObjectURL(url), 1000)
    }
    if (result) setReviewed(false)
  }
  return (
    <Card title='Private local activity'>
      <form className={styles.controls} onSubmit={event => { event.preventDefault(); setFaction(factionDraft.trim()); reset() }}>
        {!scope && (
          <label>Activity
            <select value={context} onChange={event => { setContext(event.target.value); reset() }}>
              {Object.entries(scopes).map(([id, label]) => <option key={id} value={id}>{label}</option>)}
            </select>
          </label>
        )}
        <label>Faction <input value={factionDraft} maxLength={128} onChange={event => setFactionDraft(event.target.value)} /></label>
        <button type='submit'>Filter</button>
        <label className={styles.checkbox}><input type='checkbox' checked={ticks} onChange={event => { setTicks(event.target.checked); reset() }} /> Show tick evidence</label>
      </form>
      <Notice value={read} empty='No matching local activity records.' hasData={rows.length} />
      {rows.length > 0 && (
        <>
          <p className='text-muted'>Journal activity · {rows.length} records on this page. Verified tick boundaries apply where recorded. Other periods are UTC days.</p>
          <Table
            label='Local BGS activity' headers={['Observed', 'Faction', 'System address', 'Journal activity', 'Amount', 'Evidence', 'Period']} rows={rows.map(row => [
              row.event + ':' + row.ordinal, date(row.at), row.faction || '—', row.system || '—', words(row.category), show(row.amount, row.unit), words(row.qualifier), row.period
            ])}
          />
          <div className={styles.controls}>
            <label className={styles.checkbox}><input type='checkbox' checked={reviewed} onChange={event => setReviewed(event.target.checked)} /> Include private commander and faction details in this export</label>
            <button type='button' disabled={!reviewed || action.busy} onClick={save}>Export displayed records</button>
          </div>
        </>
      )}
      <Pager before={before} next={cursor} setBefore={next => { setBefore(next); setReviewed(false) }} />
      {action.notice && <p role='status'>{action.notice}</p>}
    </Card>
  )
}

export function BGSTally ({ scope, collapsed = false }) {
  const epoch = useAccountEpoch()
  const [open, setOpen] = useState(false)
  const disclosure = useRef(null)
  useEffect(() => {
    const node = disclosure.current
    if (!node) return
    const sync = () => setOpen(node.open)
    node.addEventListener('toggle', sync)
    node.dataset.localActivityReady = 'true'
    sync()
    return () => {
      node.removeEventListener('toggle', sync)
      delete node.dataset.localActivityReady
    }
  }, [collapsed])
  if (!collapsed) return <Tally key={epoch} scope={scope} />
  return <details ref={disclosure}><summary>Local activity tally</summary>{open && <Tally key={epoch} scope={scope} />}</details>
}
