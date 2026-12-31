import { useEffect, useState } from 'react'

// 19 December (maintainer request): the system information cache is shown in
// the expanded Spansh settings as "84 MB / 5 GB · 1,482 systems", with its
// limit. Only the normalized system records count; the journal database and
// its write-ahead log are not Spansh usage and are not shown here.
export const CACHE_LIMITS = [[1000000000, '1 GB'], [5000000000, '5 GB'], [20000000000, '20 GB'], [0, 'Unlimited']]
const units = new Intl.NumberFormat('en-US', { maximumFractionDigits: 1 })
export const cacheBytes = value => value >= 1e9 ? units.format(value / 1e9) + ' GB' : units.format(Math.max(0, value) / 1e6) + ' MB'
export function cacheLimit (maxBytes) {
  const known = CACHE_LIMITS.find(([bytes]) => bytes === maxBytes)
  return known ? known[1] : cacheBytes(maxBytes)
}
export function cacheSummary (cache) {
  return cacheBytes(cache.usedBytes) + ' / ' + cacheLimit(cache.maxBytes) + ' · ' + new Intl.NumberFormat('en-US').format(cache.systems) + ' systems'
}
// The current limit stays selectable even when it is not one of the offered
// sizes (an older or edited setting).
export function cacheOptions (maxBytes) {
  return CACHE_LIMITS.some(([bytes]) => bytes === maxBytes) ? CACHE_LIMITS : [...CACHE_LIMITS, [maxBytes, cacheBytes(maxBytes)]]
}

export default function AstronomyCacheSettings ({ sendEvent }) {
  const [cache, setCache] = useState(null)
  const [busy, setBusy] = useState(false)
  const [notice, setNotice] = useState('')
  useEffect(() => {
    let active = true
    sendEvent('getG4FAstronomyCache').then(response => { if (active) setCache(response) }).catch(() => { if (active) setNotice('System information cache unavailable') })
    return () => { active = false }
  }, [sendEvent])
  async function save (request) {
    setBusy(true); setNotice('')
    try { setCache(await sendEvent('setG4FAstronomyCache', { ...request, acknowledge: true })) } catch { setNotice('Cache settings could not be saved') } finally { setBusy(false) }
  }
  return (
    <div className='go-astronomy-cache'>
      {cache && (
        <>
          <p>System information cache <span data-astronomy-cache>{cacheSummary(cache)}</span></p>
          <label>Cache limit
            <select disabled={busy} value={cache.maxBytes} onChange={event => save({ maxBytes: Number(event.target.value) })}>
              {cacheOptions(cache.maxBytes).map(([bytes, label]) => <option key={bytes} value={bytes}>{label}</option>)}
            </select>
          </label>
          <button disabled={busy || !cache.systems} onClick={() => { if (window.confirm('Clear the stored system information? Systems are looked up again when needed.')) save({ clear: true }) }}>Clear cache</button>
        </>
      )}
      {notice && <p role='status'>{notice}</p>}
    </div>
  )
}
