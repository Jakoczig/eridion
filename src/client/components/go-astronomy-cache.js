import { useEffect, useState } from 'react'

const sizes = [[1000000000, '1 GB'], [5000000000, '5 GB'], [20000000000, '20 GB'], [0, 'Unlimited']]
const units = new Intl.NumberFormat(undefined, { maximumFractionDigits: 1 })
const bytes = value => value >= 1e9 ? units.format(value / 1e9) + ' GB' : units.format(value / 1e6) + ' MB'

export default function AstronomyCacheSettings ({ sendEvent }) {
  const [cache, setCache] = useState(null)
  const [size, setSize] = useState(5000000000)
  const [clear, setClear] = useState(false)
  const [busy, setBusy] = useState(false)
  const [notice, setNotice] = useState('')
  useEffect(() => {
    let active = true
    sendEvent('getG4FAstronomyCache').then(response => {
      if (active) { setCache(response); setSize(response.maxBytes) }
    }).catch(() => { if (active) setNotice('Astronomical cache unavailable') })
    return () => { active = false }
  }, [sendEvent])
  async function save (request) {
    setBusy(true)
    try {
      const response = await sendEvent('setG4FAstronomyCache', { ...request, acknowledge: true })
      setCache(response)
      setSize(response.maxBytes)
      setClear(false)
      setNotice(request.clear ? 'Astronomical cache cleared' : 'Cache limit saved')
    } catch { setNotice('Cache settings could not be saved') } finally { setBusy(false) }
  }
  return (
    <details>
      <summary>System information cache</summary>
      {cache && (
        <>
          <p>{cache.systems.toLocaleString()} stored systems · {bytes(cache.usedBytes)} of normalized data</p>
          <label>Maximum normalized astronomy data
            <select value={size} onChange={event => setSize(Number(event.target.value))}>
              {sizes.map(([bytes, label]) => <option key={bytes} value={bytes}>{label}</option>)}
            </select>
          </label>
          <p>Shared SQLite files · {bytes(cache.databaseBytes)} database · {bytes(cache.walBytes)} write-ahead log. SQLite reports {bytes(cache.reusablePageBytes)} of reusable pages.</p>
          <button disabled={busy || size === cache.maxBytes} onClick={() => save({ maxBytes: size })}>Save cache limit</button>
          <label><input type='checkbox' checked={clear} onChange={event => setClear(event.target.checked)} /> Confirm clearing downloaded astronomical records</label>
          <button disabled={busy || !clear} onClick={() => save({ clear: true })}>Clear system cache</button>
        </>
      )}
      {notice && <p role='status'>{notice}</p>}
    </details>
  )
}
