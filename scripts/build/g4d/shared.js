import { useCallback, useEffect, useState } from 'react'
import { eventListener, sendEvent, useSocket } from 'lib/socket'
import styles from './panels.module.css'

export function useRead (name, args = {}, enabled = true, interval = 6000) {
  const { connected } = useSocket()
  const payload = JSON.stringify(args)
  const [version, setVersion] = useState(0)
  const [state, setState] = useState(null)
  const refresh = useCallback(() => setVersion(n => n + 1), [])
  useEffect(() => {
    if (!connected) {
      setState(null)
      return
    }
    if (!enabled) return
    let active = true
    let busy = false
    const read = async () => {
      if (busy || document.hidden) return
      busy = true
      try {
        const data = await sendEvent(name, JSON.parse(payload), 12000)
        if (active) setState({ name, payload, data })
      } catch (error) {
        if (active) setState({ name, payload, error: error.message })
      } finally { busy = false }
    }
    read()
    const timer = interval ? setInterval(read, interval) : null
    document.addEventListener('visibilitychange', read)
    return () => { active = false; clearInterval(timer); document.removeEventListener('visibilitychange', read) }
  }, [name, enabled, connected, payload, version, interval])
  return {
    ...(connected && enabled && name === state?.name && payload === state?.payload ? state : {}),
    refresh
  }
}

export function useAccountEpoch () {
  const [epoch, setEpoch] = useState(0)
  useEffect(() => eventListener('accountEpoch', message => {
    if (message?.epoch != null) setEpoch(message.epoch)
  }), [])
  return epoch
}

export function useAction (refresh) {
  const [state, setState] = useState({ busy: false, notice: '' })
  async function run (name, args, message) {
    if (state.busy) return
    setState({ busy: true, notice: '' })
    try {
      const data = await sendEvent(name, args)
      refresh?.()
      setState({ busy: false, notice: message || data?.notice || '' })
      return data
    } catch (error) {
      setState({ busy: false, notice: error.message })
    }
  }
  return { ...state, run }
}

export function show (value, unit = '') {
  if (value == null || value === '') return '—'
  if (typeof value === 'boolean') return value ? 'Yes' : 'No'
  const formatted = typeof value === 'number'
    ? value.toLocaleString(undefined, { maximumFractionDigits: 4 })
    : /^-?[0-9]+$/.test(value) ? BigInt(value).toLocaleString() : String(value)
  return unit ? formatted + ' ' + unit : formatted
}

export function date (value) {
  if (!value) return '—'
  const parsed = new Date(value)
  return Number.isFinite(parsed.getTime()) ? parsed.toLocaleString() : '—'
}

export function words (value) {
  return typeof value === 'string' ? value.replace(/_/g, ' ').replace(/([a-z])([A-Z])/g, '$1 $2') : '—'
}

export function Facts ({ rows }) {
  return (
    <dl className={styles.facts}>{rows.map(([label, value, unit, title]) =>
      <div key={label} title={title}><dt className='text-muted'>{label}</dt><dd className='text-info'>{show(value, unit)}</dd></div>)}
    </dl>
  )
}

export function Card ({ title, children }) {
  return <section className={styles.card}><h3 className='text-primary'>{title}</h3>{children}</section>
}

export function Notice ({ value, empty, hasData }) {
  if (value?.error) return <p role='status' className='text-warning'>{value.error}</p>
  if (value && value.data === undefined) return <p role='status' className='text-muted'>Waiting for gameplay data…</p>
  if (!hasData && empty) return <p className='text-muted'>{empty}</p>
  return null
}

export function Table ({ headers, rows, label }) {
  return (
    <div className={styles.table}>
      <table className='table--interactive' aria-label={label}>
        <thead><tr>{headers.map(header => <th key={header} scope='col'>{header}</th>)}</tr></thead>
        <tbody>{rows.map(([key, ...cells]) => <tr key={key}>{cells.map((cell, index) => <td key={index}>{cell ?? '—'}</td>)}</tr>)}</tbody>
      </table>
    </div>
  )
}

export function Pager ({ before, next, setBefore }) {
  return (
    <div className={styles.controls}>
      <button type='button' disabled={!before} onClick={() => setBefore('')}>Newest</button>
      <button type='button' disabled={!next} onClick={() => setBefore(next)}>Older</button>
    </div>
  )
}

// G4I item 7: a system is copied to the gaming PC's native clipboard by the
// host, whichever display asked; success is shown only when the host's
// clipboard accepted it. With next, the host copies its own current next
// waypoint, and only if it is the one shown here.
export function Copy ({ value, next = false }) {
  const [feedback, setFeedback] = useState('')
  const [busy, setBusy] = useState(false)
  if (!value) return null
  return (
    <>
      <button
        type='button' disabled={busy} onClick={async () => {
          setBusy(true)
          setFeedback('')
          try {
            await sendEvent('copyGoSystem', next ? { next: true, name: value } : { name: value })
            setFeedback('Copied to the gaming PC')
          } catch (error) { setFeedback(error.message || 'Copy failed') } finally { setBusy(false) }
        }}
      >Copy system
      </button>{feedback && <small role='status'>{feedback}</small>}
    </>
  )
}

export const details = row => row?.details?.fields || row?.details || {}
export { styles }
