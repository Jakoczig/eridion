import { useEffect, useRef, useState } from 'react'
import { project } from '../lib/go-display-controller'
import { pausedState } from './go-atlas'
// Exact XYZ semantics: frozen G3A spatial.py/local_view.py, GPL-3.0,
// 5d1cbf1aee7a707259000e57ea963175f7cd4f3b. Positions are not spectral classes.
export function spatialFrame (center, span, thickness, depth = span) { return Object.fromEntries('xyz'.split('').map((a, i) => [a, [Math.max(-1e6, center[i] - [span, thickness, depth][i] / 2), Math.min(1e6, center[i] + [span, thickness, depth][i] / 2)]])) }
export function spatialPixel (point, axes, frame, w, h) {
  if (!point?.every((p, i) => Number.isFinite(p) && p >= frame['xyz'[i]][0] && p < frame['xyz'[i]][1])) return null
  const p = project(point, axes, frame)
  return [Math.min(w - 1, Math.floor(p.x * w)), Math.min(h - 1, Math.floor(p.y * h))]
}
export function spatialSegments (route, frame) {
  const result = []
  for (let i = 1; i < route.length; i++) {
    const a = route[i - 1]?.coordinates; const b = route[i]?.coordinates; if (!a || !b) continue; let enter = 0; let leave = 1
    for (let j = 0; j < 3; j++) { const [lo, hi] = frame['xyz'[j]]; const delta = b[j] - a[j]; if (!delta) { if (a[j] < lo || a[j] >= hi) { enter = 1; leave = 0; break } } else { const bounds = [(lo - a[j]) / delta, (hi - a[j]) / delta].sort((x, y) => x - y); enter = Math.max(enter, bounds[0]); leave = Math.min(leave, bounds[1]) } }
    if (enter <= leave) result.push([enter, leave].map(t => a.map((v, j) => v + (b[j] - v) * t)))
  }
  return result
}
// paintPoints aggregates points into image (RGBA, w x h) exactly as
// spatialPixel places them (same bounds test, projection and clamping), with
// no per-point allocation (G3K PERF-09). Returns the number painted.
export function paintPoints (data, w, h, points, axes, frame) {
  const a = 'xyz'.indexOf(axes[0]); const b = 'xyz'.indexOf(axes[1])
  const [x0, x1] = frame.x; const [y0, y1] = frame.y; const [z0, z1] = frame.z
  const [a0, a1] = frame[axes[0]]; const [b0, b1] = frame[axes[1]]
  const aSpan = a1 - a0; const bSpan = b1 - b0
  let painted = 0
  for (let k = 0; k < points.length; k++) {
    const p = points[k]
    if (!p) continue
    const px = p[0]; const py = p[1]; const pz = p[2]
    if (!Number.isFinite(px) || !Number.isFinite(py) || !Number.isFinite(pz) || px < x0 || px >= x1 || py < y0 || py >= y1 || pz < z0 || pz >= z1) continue
    const u = (p[a] - a0) / aSpan; const v = 1 - (p[b] - b0) / bSpan
    const cx = Math.min(w - 1, Math.floor(u * w)); const cy = Math.min(h - 1, Math.floor(v * h))
    const i = (cy * w + cx) * 4
    data[i] = 168; data[i + 1] = 231; data[i + 2] = 253; data[i + 3] = Math.min(255, data[i + 3] + 130)
    painted++
  }
  return painted
}

// SpatialCanvas paints verified XYZ positions. Paint requests (new data,
// frame, size or DPR) coalesce into one animation frame; the ImageData is
// reused while the size is unchanged; hidden documents are not painted and
// are repainted once when visible; pending work is cancelled on unmount.
export function SpatialCanvas ({ points, axes, frame, width, height }) {
  const ref = useRef(null)
  const frameKey = JSON.stringify(frame)
  useEffect(() => {
    const canvas = ref.current; if (!canvas) return
    let pending = 0; let image = null; let alive = true
    const paint = () => {
      pending = 0
      if (!alive || (typeof document !== 'undefined' && document.visibilityState === 'hidden')) return
      const r = canvas.getBoundingClientRect(); const dpr = Math.min(2, window.devicePixelRatio || 1)
      const w = Math.max(1, Math.min(2048, Math.ceil(r.width * dpr))); const h = Math.max(1, Math.min(2048, Math.ceil(r.height * dpr)))
      if (canvas.width !== w || canvas.height !== h) { canvas.width = w; canvas.height = h; image = null }
      const ctx = canvas.getContext('2d')
      if (!image || image.width !== w || image.height !== h) image = ctx.createImageData(w, h)
      else image.data.fill(0)
      paintPoints(image.data, w, h, points, axes, frame)
      ctx.putImageData(image, 0, 0); canvas.dataset.positions = String(points.length); canvas.dataset.mode = 'verified-xyz-pixel-aggregation'
      canvas.dataset.paints = String((Number(canvas.dataset.paints) || 0) + 1)
    }
    const request = () => {
      if (pending || !alive) return
      pending = typeof window.requestAnimationFrame === 'function' ? window.requestAnimationFrame(paint) : setTimeout(paint, 16)
    }
    request()
    const observer = typeof window.ResizeObserver === 'function' ? new window.ResizeObserver(request) : null
    if (observer) observer.observe(canvas)
    const onVisibility = () => { if (document.visibilityState !== 'hidden') request() }
    if (typeof document !== 'undefined') document.addEventListener('visibilitychange', onVisibility)
    return () => {
      alive = false
      if (pending) { if (typeof window.cancelAnimationFrame === 'function') window.cancelAnimationFrame(pending); else clearTimeout(pending) }
      if (observer) observer.disconnect()
      if (typeof document !== 'undefined') document.removeEventListener('visibilitychange', onVisibility)
    }
  }, [points, axes, frameKey])
  return <foreignObject x='0' y='0' width={width} height={height} pointerEvents='none' data-spatial-projection={axes}><canvas ref={ref} style={{ width: '100%', height: '100%', display: 'block' }} aria-label='Verified EDSM XYZ positions; overlapping pixels aggregated' /></foreignObject>
}
const mapSize = v => { const n = Math.max(0, v || 0) / 1048576; return n >= 1024 ? (n / 1024).toFixed(2) + ' GiB' : n.toFixed(2) + ' MiB' }
export const SPATIAL_CACHE_LIMITS = [64, 128, 256, 512, 1024]
const limitLabel = n => n >= 1024 ? n / 1024 + ' GiB' : n + ' MiB'
export const duration = seconds => seconds >= 5400 ? 'about ' + Math.round(seconds / 3600 * 2) / 2 + ' hours' : seconds >= 90 ? 'about ' + Math.round(seconds / 60) + ' minutes' : 'under 2 minutes'
// 22 December (review): the confirmation is for the exact target release
// (a pending update, otherwise the installed release) and only once the
// host's storage plan for it is ready; it carries that release, its signed
// total and the download size shown, which the host checks again. There is
// no fallback estimate.
export function offlineConfirmation (v) {
  if (!v?.offlinePlanReady || !v.offlineTarget || !(v.offlineTargetTotal > 0) || !(v.offlineRequired > 0)) return null
  return { release: v.offlineTarget, bytes: v.offlineTargetTotal, needed: v.offlineNeeded || 0 }
}
// The download controls: the first installation (Cancel turns offline mode
// off, as before) or a pending update (Cancel pauses it; the installed
// offline atlas stays complete and in use).
export function offlineControls (v) {
  if (!v?.offlineWanted) return null
  if (v.offlinePending) return { kind: 'update', running: !!v.offlineRunning, ready: !!offlineConfirmation(v) }
  if (!v.offlineComplete) return { kind: 'install', running: !!v.offlineRunning, ready: !!offlineConfirmation(v) }
  return null
}
function OfflineControls ({ value, busy, action }) {
  const controls = offlineControls(value)
  if (!controls) return null
  const update = controls.kind === 'update'
  return (
    <div className='go-map-actions' data-offline-controls={controls.kind}>
      {controls.running
        ? <button onClick={() => update ? action('pauseGoSpatialOffline') : action('stopGoSpatialOffline', { remove: false })}>{update ? 'Cancel update' : 'Cancel download'}</button>
        : <button disabled={busy || !controls.ready} onClick={() => action('startGoSpatialOffline', offlineConfirmation(value))}>{update ? 'Resume update' : 'Resume download'}</button>}
    </div>
  )
}
const offlineShare = v => {
  const total = v.offlinePending ? v.offlineTargetTotal : v.offlineTotal
  return total ? Math.min(99, Math.floor(100 * v.offlineBytes / total)) : 0
}
export function spatialState (v, enabled) {
  if (!enabled) return 'Off'
  if (!v) return ''
  if (v.offlineRunning) return `${v.offlinePending ? 'Updating' : 'Downloading'} offline atlas · ${offlineShare(v)}%`
  if (v.offlinePending && v.offlinePaused && v.offlineComplete) return 'Offline atlas complete · update paused'
  if (v.busy) return 'Working…'
  if (v.offlineComplete) return 'Offline atlas complete'
  if (v.updateAvailable) return 'Update available'
  if (v.bubbleInstalled) return 'Bubble available offline'
  if (v.paused) return pausedState(v)
  return v.error ? 'Not installed' : 'Installing soon'
}
// 19 December (maintainer request and approved prototype): the index,
// metadata and the 350 LY Bubble install without a separate step while the
// detailed local atlas is on; other regions download as needed into the
// regional cache (limit chosen here). Offline mode keeps the whole published
// atlas locally after a confirmation with its signed size and the disk check.
export function SpatialSettings ({ role, sendEvent, onChange, enabled = true }) {
  const [value, setValue] = useState(null); const [error, setError] = useState(''); const [working, setWorking] = useState(false); const [checked, setChecked] = useState(''); const [refresh, setRefresh] = useState(0)
  useEffect(() => {
    if (role !== 'owner') return
    let active = true; let timer
    const load = () => sendEvent('getGoSpatialStatus').then(v => {
      if (!active) return
      setValue(v)
      const moving = v.busy || v.offlineRunning
      timer = setTimeout(load, moving ? 1000 : 10000)
      if (!moving) { onChange?.(); window.dispatchEvent(new Event('eridion-spatial-changed')) }
    }).catch(() => { if (active) setError('Spatial status unavailable') })
    load()
    return () => { active = false; clearTimeout(timer) }
  }, [role, sendEvent, refresh])
  if (role !== 'owner') return null
  const action = async (name, message = {}) => { setWorking(true); setError(''); try { const v = await sendEvent(name, message); setValue(v); setRefresh(n => n + 1); return v } catch (e) { setError(e.message || 'Spatial operation failed; the installed data is kept.') } finally { setWorking(false) } }
  const configure = (key, v) => action('configureGoSpatial', { downloads: !!value?.downloads, automatic: !!value?.automatic, metered: !!value?.metered, offline: false, cacheMiB: value?.cacheMiB || 0, [key]: v })
  const busy = working || !!value?.busy
  const limit = value?.cacheBudget ? Math.round(value.cacheBudget / 1048576) : 64
  const check = async () => { setChecked(''); const v = await action('checkGoSpatial'); if (v) setChecked('Checking for a newer verified release…') }
  const offline = async on => {
    if (on) {
      // 21–22 December: the download, the requirement and the estimate come
      // from the host's plan of the target release's own files; without it
      // nothing is confirmed (no zero or fallback figures).
      const confirmation = offlineConfirmation(value)
      if (!confirmation) { setError('The download size is still being calculated; try again in a moment.'); return }
      const time = value.offlineEstimateSeconds ? `\nEstimated time: ${duration(value.offlineEstimateSeconds)} (${(value.offlineFiles || 0).toLocaleString('en-US')} files)` : ''
      if (!window.confirm(`Keep the whole spatial atlas on this computer?\n\nDownload: ${mapSize(value.offlineNeeded)} (full atlas ${mapSize(value.offlineTargetTotal)}, from the verified release)\nFree disk space needed: ${mapSize(value.offlineRequired)} · available: ${mapSize(value.diskFree)}${time}\n\nThe download runs in the background, can be cancelled and continues where it stopped. Afterwards the map needs no regional downloads.`)) return
      // The host refuses it if the release or its size changed meanwhile;
      // the new size is then shown for a fresh confirmation.
      await action('startGoSpatialOffline', confirmation)
    } else {
      const remove = (value.offlineBytes || 0) > 0 && window.confirm(`Turn off offline mode.\n\nAlso delete the stored offline atlas (${mapSize(value.offlineBytes)})? OK deletes it; Cancel keeps it on disk.`)
      await action('stopGoSpatialOffline', { remove })
    }
  }
  const cacheShare = value ? Math.min(100, 100 * (value.cacheBytes || 0) / (value.cacheBudget || 1)) : 0
  return (
    <section className='go-map-section' aria-label='Spatial atlas' aria-disabled={!enabled}>
      <div className='go-map-section__head'><h3>Spatial atlas</h3><small data-spatial-state>{spatialState(value, enabled)}</small></div>
      <p>Actual EDSM-derived star positions for detailed local regions.</p>
      <fieldset disabled={!enabled || !value}>
        <div className='go-map-storage'><span>Permanent Bubble package</span><b>{value?.bubbleInstalled ? mapSize(value.bubbleDiskBytes || value.bubbleBytes) : value?.bubbleBytes ? 'Download ' + mapSize(value.bubbleBytes) : 'Not installed'}</b></div>
        <div className='go-map-storage'><span>Regional cache</span><b data-spatial-cache>{(value ? ((value.cacheBytes || 0) / 1048576).toFixed(2) : '0.00') + ' / ' + limitLabel(limit)}</b></div>
        <div className='go-map-meter'><span style={{ width: cacheShare + '%' }} /></div>
        <label className='go-map-cache'>Maximum regional cache
          <select value={limit} onChange={e => configure('cacheMiB', Number(e.target.value))}>
            {(SPATIAL_CACHE_LIMITS.includes(limit) ? SPATIAL_CACHE_LIMITS : [...SPATIAL_CACHE_LIMITS, limit]).map(n => <option key={n} value={n}>{limitLabel(n)}</option>)}
          </select>
        </label>
        <div className='go-map-options'>
          <label><input type='checkbox' checked={!!value?.automatic} onChange={e => configure('automatic', e.target.checked)} /> Check for updates at startup</label>
          <label><input type='checkbox' checked={!!value?.metered} onChange={e => configure('metered', e.target.checked)} /> Pause on metered connection</label>
        </div>
        <div className='go-map-actions'><button disabled={busy || value?.offlineRunning} onClick={check}>Check for updates</button><button disabled={busy || value?.offlineRunning} onClick={() => action('updateGoSpatial')}>Update now</button></div>
        <div className='go-map-offline'>
          <label><input type='checkbox' checked={!!value?.offlineWanted} disabled={busy || (!value?.offlineWanted && !offlineConfirmation(value))} onChange={e => offline(e.target.checked)} /> Offline mode</label>
          <p>Keep all published star positions locally. The full download size comes from the verified release before installation.</p>
          <div className='go-map-storage'><span>Full spatial atlas</span><b data-spatial-offline>{value?.offlineTotal ? `${mapSize(value.offlineBytes)} / ${mapSize(value.offlinePending ? value.offlineTargetTotal : value.offlineTotal)}` : 'Size not yet checked'}</b></div>
          {value?.installed && !value.offlineWanted && !value.offlinePlanReady && <p className='go-map-notice' role='status' data-offline-plan='pending'>Calculating the download size…</p>}
          {value?.offlineRunning && <div className='go-map-meter'><span style={{ width: offlineShare(value) + '%' }} /></div>}
          <OfflineControls value={value} busy={busy} action={action} />
          <p className='go-map-notice'>The permanent atlas is separate from the regional cache limit.</p>
        </div>
      </fieldset>
      {(checked || value?.updateAvailable) && <p className='go-map-notice' role='status'>{value?.updateAvailable ? 'A newer verified release is available.' : value?.busy ? checked : 'The installed release is up to date.'}</p>}
      {(error || (enabled && !value?.paused && (value?.offlineError || value?.error))) && <p role='alert'>{error || value.offlineError || value.error}</p>}
    </section>
  )
}
