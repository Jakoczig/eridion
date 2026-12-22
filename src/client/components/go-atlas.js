import { useEffect, useState } from 'react'
import AtlasBinCanvas, { safeTileURL, tileGeometry, useBinSymbols } from './go-atlas-canvas'

export const atlasExtents = { x: [-65000, 65000], y: [-15000, 15000], z: [-35000, 95000] }
export { safeTileURL } from './go-atlas-canvas'
export function atlasLODLabel (atlas) {
  const tiles = atlas?.tiles || []; const requested = Math.max(0, ...tiles.map(t => t.level), ...Object.values(atlas?.requestedLevels || {})); const levels = [...new Set(tiles.map(t => t.sourceLevel))].sort((a, b) => a - b)
  const displayed = levels.length ? levels.map(n => `L${n}`).join('–') : 'none'; const fallback = tiles.some(t => t.sourceLevel < t.level)
  return `Requested L${requested} · Displayed ${displayed}${fallback ? ' fallback' : ''} · ${atlas?.missing || 0} ${atlas?.pending ? 'pending' : 'unavailable'} visible tiles`
}
export function AtlasTiles ({ atlas, axes, frame, width, height, pixels = 320, pixelHeight = pixels * height / width }) {
  const [readyKey, setReadyKey] = useState('')
  const extents = atlas?.extents
  if (!extents) return null
  const tiles = (atlas.tiles || []).filter(t => t.axes === axes && safeTileURL(t.url))
  const fine = tiles.filter(t => { const g = tileGeometry(t, extents, frame, pixels, pixelHeight); return useBinSymbols(t, g.w / g.sw, g.h / g.sh) })
  const viewKey = JSON.stringify([axes, frame, pixels, pixelHeight, fine.map(t => t.url)])
  return (
    <>{tiles.map(t => {
      if (readyKey === viewKey && fine.includes(t)) return null
      const g = tileGeometry(t, extents, frame, width, height)
      return <svg key={`${axes}-${t.level}-${t.x}-${t.y}`} data-atlas-level={t.level} data-source-level={t.sourceLevel} x={g.x} y={g.y} width={g.w} height={g.h} viewBox={`${g.sx} ${g.sy} ${g.sw} ${g.sh}`} preserveAspectRatio='none' overflow='hidden'><image href={t.url} x='0' y='0' width={g.iw} height={g.ih} preserveAspectRatio='none' style={{ imageRendering: t.sourceLevel < t.level ? 'pixelated' : 'auto' }} /></svg>
    })}{fine.length > 0 && <AtlasBinCanvas key={viewKey} tiles={fine} extents={extents} frame={frame} width={width} height={height} viewKey={viewKey} onReady={setReadyKey} />}
    </>
  )
}
// Sizes as in the approved prototype: MiB below 1 GiB, otherwise GiB.
const mebibytes = v => (Math.max(0, v || 0) / 1048576).toFixed(2) + ' MiB'
export const mapSize = v => { const n = Math.max(0, v || 0) / 1048576; return n >= 1024 ? (n / 1024).toFixed(2) + ' GiB' : n.toFixed(2) + ' MiB' }
// 22 December: a pause says why: a metered connection, or a connection whose
// cost the system does not report.
export const pausedState = v => v.connection === 'unknown' ? 'Paused · connection type unknown' : 'Paused on metered connection'
// 19 December (maintainer request and approved prototype): the Galaxy atlas
// is installed and kept while the Galaxy Map is on; the host installs it
// without a separate step. The owner sets only the update checks: Check for
// updates never installs, Update now installs a newer verified atlas.
export function atlasState (v, enabled) {
  if (!enabled) return 'Off'
  if (!v) return ''
  if (v.busy) return v.estimated ? `Installing · ${Math.min(100, Math.round(100 * (v.downloaded || 0) / v.estimated))}%` : 'Working…'
  if (v.installed) return v.updateAvailable ? 'Update available' : 'Installed · offline ready'
  if (v.paused) return pausedState(v)
  return v.error ? 'Not installed' : 'Installing soon'
}
export function AtlasSettings ({ role, sendEvent, enabled = true }) {
  const [value, setValue] = useState(null); const [error, setError] = useState(''); const [working, setWorking] = useState(false); const [checked, setChecked] = useState('')
  const [refresh, setRefresh] = useState(0)
  useEffect(() => {
    if (role !== 'owner') return
    let active = true; let timer
    const load = () => sendEvent('getGoAtlasStatus').then(v => {
      if (!active) return
      setValue(v)
      timer = setTimeout(load, v.busy ? 1000 : 10000)
      if (!v.busy) window.dispatchEvent(new Event('eridion-atlas-changed'))
    }).catch(() => { if (active) setError('Atlas status unavailable') })
    load()
    return () => { active = false; clearTimeout(timer) }
  }, [role, sendEvent, refresh])
  if (role !== 'owner') return null
  const action = async (name, message = {}) => { setWorking(true); setError(''); try { const v = await sendEvent(name, message); setValue(v); setRefresh(n => n + 1); return v } catch (e) { setError(e.message || 'Atlas operation failed; the installed atlas is kept.') } finally { setWorking(false) } }
  const configure = (key, on) => action('configureGoAtlas', { disabled: !!value?.disabled, details: !!value?.details, automatic: !!value?.automatic, metered: !!value?.metered, [key]: on })
  const busy = working || !!value?.busy
  const check = async () => { setChecked(''); const v = await action('checkGoAtlas'); if (v) setChecked(v.updateAvailable ? 'A newer verified atlas is available.' : 'The installed atlas is up to date.') }
  return (
    <section className='go-map-section' aria-label='Galaxy atlas' aria-disabled={!enabled}>
      <div className='go-map-section__head'><h3>Galaxy atlas</h3><small data-atlas-state>{atlasState(value, enabled)}</small></div>
      <p>EDSM-derived low-resolution galaxy density maps, stored locally.</p>
      <fieldset disabled={!enabled || !value}>
        <div className='go-map-storage'><span>Installed data</span><b>{value?.installed ? mapSize(value.cacheBytes) : value?.estimated ? 'Download ' + mapSize(value.estimated) : 'Not installed'}</b></div>
        <div className='go-map-options'>
          <label><input type='checkbox' checked={!!value?.automatic} onChange={e => configure('automatic', e.target.checked)} /> Check for updates at startup</label>
          <label><input type='checkbox' checked={!!value?.metered} onChange={e => configure('metered', e.target.checked)} /> Pause on metered connection</label>
        </div>
        <div className='go-map-actions'><button disabled={busy} onClick={check}>Check for updates</button><button disabled={busy} onClick={() => action('updateGoAtlas')}>Update now</button></div>
      </fieldset>
      <p className='go-map-notice' role='status'>{checked || 'Updates replace the installed atlas after verification.'}</p>
      {/* High-resolution tiles of the visible area stay within the 128 MiB
          target; only a larger visible working set may exceed it, up to a
          fixed maximum. Said only while that happens. */}
      {enabled && value?.detailBudgetBytes > 128 * 1048576 && <p className='go-map-notice' role='status'>Visible high-resolution tiles need {mebibytes(value.visibleDetailBytes)}. Only this working set may exceed the 128 MiB target; at most {mebibytes(value.workingSetLimitBytes)}.</p>}
      {(error || (enabled && value?.error && !value.paused)) && <p role='alert'>{error || value.error}</p>}
    </section>
  )
}
