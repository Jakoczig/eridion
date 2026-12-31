import { useState, useRef, useEffect } from 'react'
import { useRouter } from 'next/router'
import { Projection, zoomFrame, panFrame, panelLayout, mapCameraFrame, projectionUnits } from './go-galaxy-projection'
import { atlasExtents } from './go-atlas'
import { spatialSegments } from './go-spatial'
import { distance } from '../lib/go-display-controller'
import { coordinates, remainingRoute, automaticFrame, localScale, adjustAxis, verifiedGalaxyRoute } from '../lib/go-galaxy-policy'

export async function searchSystem (sendEvent, query, role, current = () => true) {
  const name = query.trim()
  if (!name) return null
  const cached = await sendEvent('getGoSystem', { name, search: true })
  if (!current()) return null
  // Task 4 / F05: a named hit without coordinates is not a usable result; with
  // consent it continues to the authorized lookup, which resolves coordinates
  // only for the same witnessed identity.
  if ((cached.point?.name && coordinates(cached.point)) || !cached.community?.enabled) return cached
  if (!cached.point?.name && cached.availability && cached.availability !== 'unavailable') return cached
  // One provider-wide slot opens each minute, with at most 32 queued
  // lookups. Keep the single Search action waiting for its scheduled turn.
  return sendEvent('lookupGoSystem', { name }, 35 * 60 * 1000)
}
// Source and freshness travel with the result they describe (Task 4 / F05).
export function searchNotice (result, point) {
  if (!point) return result?.community?.notice || 'System unavailable; external lookup unavailable'
  const parts = []
  if (!coordinates(point)) parts.push('No coordinates reported')
  else if (point.coordinatesSource) parts.push(`Coordinates from ${point.coordinatesSource}${point.coordinatesFetchedAt ? ` · retrieved ${point.coordinatesFetchedAt}` : ''}`)
  const community = result?.community
  if (community?.status === 'stale') parts.push(`Cached EDSM data${community.fetchedAt ? ` from ${community.fetchedAt}` : ''} (stale)`)
  else if (point.source === 'EDSM' && community?.fetchedAt) parts.push(`EDSM data retrieved ${community.fetchedAt}`)
  return parts.join(' · ')
}
// XYZ controls adjust the inspected data volume, never the camera.
export function adjustSlice (frame, camera, axis, direction) {
  return { selection: adjustAxis(frame, axis, direction), camera: camera || mapCameraFrame(frame) }
}
export default function GoGalaxy ({ context, route, sendEvent, role, policy = {}, compact = false, canonical = false, itinerary, inspection, onInspection, onReturn, onViewSystem }) {
  const router = useRouter()
  const [manualFrame, setManualFrame] = useState(inspection?.frame || null); const [manualCamera, setManualCamera] = useState(inspection?.camera || null); const [forcedMode, setForcedMode] = useState(inspection?.mode || null)
  const [query, setQuery] = useState(inspection?.query || ''); const [searched, setSearched] = useState(inspection?.searched || null); const [notice, setNotice] = useState(''); const [busy, setBusy] = useState(false)
  const searchPending = useRef(false)
  // Task 4 / F05: a search result belongs to the query that produced it.
  // searchedQuery is that query (null for a marker the user selected);
  // replies for an older request, a changed query or an unmounted map are
  // discarded.
  const [searchedQuery, setSearchedQuery] = useState(inspection?.searchedQuery ?? null)
  const queryRef = useRef(query); queryRef.current = query
  const searchSeq = useRef(0); const mounted = useRef(true)
  useEffect(() => { mounted.current = true; return () => { mounted.current = false } }, [])
  useEffect(() => {
    if (typeof window === 'undefined') return
    const changed = event => {
      if (event.detail?.enabled !== false) return
      searchSeq.current++
      searchPending.current = false
      setBusy(false)
      if (searched?.source === 'EDSM' || searched?.coordinatesSource === 'EDSM') {
        setSearched(null)
        setSearchedQuery(null)
        setNotice('')
      }
    }
    window.addEventListener('socketEvent_goCommunityChanged', changed)
    return () => window.removeEventListener('socketEvent_goCommunityChanged', changed)
  }, [searched])
  const [atlas, setAtlas] = useState(null); const [atlasNotice, setAtlasNotice] = useState(''); const [spatial, setSpatial] = useState(null); const [refresh, setRefresh] = useState(0)
  const spatialRef = useRef(null); spatialRef.current = spatial
  const area = useRef(null); const [size, setSize] = useState([320, 320]); const previousMode = useRef('galaxy')
  const galaxyEnabled = policy.galaxyMap !== false; const localEnabled = policy.localAtlas !== false
  const current = context?.current
  const verified = canonical ? verifiedGalaxyRoute(context) : null
  const remaining = verified?.remaining || remainingRoute(context, route)
  const destination = verified?.destination || (context?.points || []).find(p => p.name === route?.destinationSystem)
  const itineraryStops = itinerary?.stops || itinerary?.waypoints || []
  const planned = itineraryStops.slice(0, 192).map(stop => ({ coordinates: stop.coordinates }))
  const plannedKnown = planned.some(coordinates)
  const routeFrame = automaticFrame(current, verified ? { points: verified.bounds } : plannedKnown && !remaining.rawPoints.length ? { points: planned } : remaining, atlasExtents)
  const frame = manualFrame || routeFrame
  const frameKey = JSON.stringify(frame)
  const manualKey = JSON.stringify(manualFrame); const cameraKey = JSON.stringify(manualCamera)
  useEffect(() => { onInspection?.({ frame: manualFrame, camera: manualCamera, mode: forcedMode, query, searched, searchedQuery }) }, [manualKey, cameraKey, forcedMode, query, JSON.stringify(searched), searchedQuery, onInspection])
  const knownCenter = !!coordinates(current) || !!manualFrame || remaining.points.length > 0 || plannedKnown
  const wantsLocal = localEnabled && knownCenter && (forcedMode === 'local' || (!forcedMode && remaining.complete && localScale(frame, previousMode.current)))
  const q = { low: 'xyz'.split('').map(a => frame[a][0]), high: 'xyz'.split('').map(a => frame[a][1]), route: remaining.points.slice(0, 5).map(coordinates) }
  const spatialKey = JSON.stringify(q)
  const local = wantsLocal && spatial?.key === spatialKey && spatial.complete
  // Task 3 / F04: the XYZ controls follow the selected Local inspection, not
  // data readiness, so a pending, incomplete or failed slice can be adjusted.
  // Only a complete response for the current query renders as Local data.
  const localLoading = wantsLocal && !local && (spatial?.key !== spatialKey || spatial.pending)
  // 12 December: the terminal states the outcome only; the reason is in the
  // host's notice for diagnostics.
  const localStatus = !wantsLocal || local ? '' : localLoading ? 'Loading local systems…' : spatial.failed ? 'Local data request failed. Adjust the slice or retry.' : canonical ? '' : (spatial.notice || 'Local data unavailable for this slice.')
  const mode = local ? 'local' : galaxyEnabled ? 'galaxy' : 'unavailable'
  useEffect(() => { if (local) previousMode.current = 'local'; else if (!wantsLocal) previousMode.current = 'galaxy' }, [local, wantsLocal])
  useEffect(() => {
    if (typeof window === 'undefined') return
    const refresh = () => setRefresh(v => v + 1)
    const events = ['eridion-atlas-changed', 'eridion-spatial-changed', 'socketEvent_goSpatialChanged']
    events.forEach(name => window.addEventListener(name, refresh))
    return () => events.forEach(name => window.removeEventListener(name, refresh))
  }, [])
  useEffect(() => {
    if (!area.current || typeof window.ResizeObserver === 'undefined') return
    const measure = () => { if (!area.current) return; const next = [area.current.clientWidth, area.current.clientHeight]; setSize(old => old[0] === next[0] && old[1] === next[1] ? old : next) }
    const observer = new window.ResizeObserver(measure); observer.observe(area.current); measure()
    return () => observer.disconnect()
  }, [])
  useEffect(() => {
    if (!wantsLocal) return
    let active = true; let timer
    // G3K PERF-07: send the token of the view already held for this query;
    // an unchanged reply keeps the same points (no repaint). Poll only until
    // the viewport itself is ready; background prefetch progress arrives as
    // goSpatialChanged and refreshes with the token.
    const load = () => {
      const held = spatialRef.current
      const since = held && held.key === spatialKey && held.complete && held.viewToken ? held.viewToken : undefined
      sendEvent('getGoSpatialView', since ? { ...JSON.parse(spatialKey), since } : JSON.parse(spatialKey)).then(v => {
        if (!active) return
        if (v.unchanged && held && held.key === spatialKey && held.viewToken === v.viewToken) {
          if (held.prefetchPending !== v.prefetchPending || held.pending !== v.pending) setSpatial({ ...held, pending: v.pending, prefetchPending: v.prefetchPending })
        } else if (!v.unchanged) setSpatial({ ...v, key: spatialKey })
        const viewportPending = v.viewportReady === undefined ? v.pending : !v.viewportReady && (v.prefetchPending ?? v.pending)
        if (viewportPending) timer = setTimeout(load, 600)
      }).catch(() => { if (active) setSpatial({ key: spatialKey, complete: false, pending: false, failed: true }) })
    }
    timer = setTimeout(load, 180)
    return () => { active = false; clearTimeout(timer) }
  }, [sendEvent, spatialKey, wantsLocal, refresh])
  const spans = 'xyz'.split('').map(a => frame[a][1] - frame[a][0])
  const dimensions = panelLayout(size[0], size[1])
  // Keep the camera stable during XYZ slice edits. Y remains a slice axis in
  // the compressed side views; X/Z maintain equal LY scale in the main view.
  const displayFrame = manualCamera ? { ...manualCamera, y: frame.y } : mapCameraFrame(frame)
  const unit = (dimensions.width - 6) / (projectionUnits.x + projectionUnits.y)
  const pixelKey = JSON.stringify(Object.fromEntries(['xz', 'xy', 'yz'].map(axes => [axes, [...axes].map(axis => Math.ceil(unit * projectionUnits[axis]))])))
  const queryPixelsKey = JSON.stringify(Object.fromEntries(Object.entries(JSON.parse(pixelKey)).map(([axes, sizes]) => [axes, sizes.map((n, i) => Math.min(2048, Math.max(1, Math.ceil(n * (frame[axes[i]][1] - frame[axes[i]][0]) / (displayFrame[axes[i]][1] - displayFrame[axes[i]][0])))))])))
  useEffect(() => {
    if (!galaxyEnabled || local) return
    let active = true; let timer
    const load = () => sendEvent('getGoAtlasView', { frame: JSON.parse(frameKey), projectionPixels: JSON.parse(queryPixelsKey), pixels: 512, compact }).then(v => { if (!active) return; setAtlas(v); setAtlasNotice(v.installed ? (v.pending ? 'Loading…' : '') : canonical ? 'Galaxy map data not installed' : 'Galaxy atlas not installed'); if (v.pending) timer = setTimeout(load, 600) }).catch(() => { if (active) setAtlasNotice('Galaxy atlas unavailable') })
    timer = setTimeout(load, 180)
    return () => { active = false; clearTimeout(timer) }
  }, [sendEvent, frameKey, queryPixelsKey, galaxyEnabled, local, compact, refresh])
  const search = async () => {
    const submitted = query.trim()
    // Block only a duplicate of the pending query; a different query
    // supersedes it (the older reply is then discarded by the sequence).
    if (!submitted || searchPending.current === submitted) return
    const seq = ++searchSeq.current
    const current = () => mounted.current && seq === searchSeq.current && queryRef.current.trim() === submitted
    searchPending.current = submitted; setBusy(submitted)
    try {
      const result = await searchSystem(sendEvent, query, role, current)
      if (!current()) return
      const point = result?.point?.name ? result.point : null
      setSearched(point); setSearchedQuery(point ? submitted : null)
      setNotice(searchNotice(result, point))
    } catch {
      if (!current()) return
      setSearched(null); setSearchedQuery(null); setNotice('System lookup unavailable')
    } finally { if (seq === searchSeq.current) { searchPending.current = false; if (mounted.current) setBusy(false) } }
  }
  const editQuery = value => {
    setQuery(value)
    // Editing the query invalidates the result of the previous search.
    if (searchedQuery !== null) { setSearched(null); setSearchedQuery(null) }
    setNotice('')
  }
  const switchMode = next => { setForcedMode(next); setManualCamera(null); setManualFrame(next === 'local' && !localScale(routeFrame, 'local') && coordinates(current) ? automaticFrame(current, { points: [] }, atlasExtents) : null); previousMode.current = next }
  const path = verified?.path || [current, ...remaining.rawPoints].filter((p, i) => i !== 0 || coordinates(p))
  const onPan = (axes, dx, dy) => {
    if (Math.abs(dx) + Math.abs(dy) <= 0.01) return
    const ratio = axis => (displayFrame[axis][1] - displayFrame[axis][0]) / (frame[axis][1] - frame[axis][0])
    setManualFrame(panFrame(frame, axes, dx * ratio(axes[0]), dy * ratio(axes[1])))
    setManualCamera(panFrame(displayFrame, axes, dx, dy))
  }
  const zoom = factor => { setManualFrame(zoomFrame(frame, factor)); setManualCamera(zoomFrame(displayFrame, factor)); setForcedMode(null) }
  const routeSegments = verified
    ? [
        ...spatialSegments(path.slice(0, verified.currentIndex + 1), displayFrame).map(points => ({ points, completed: true })),
        ...spatialSegments(path.slice(Math.max(0, verified.currentIndex)), displayFrame).map(points => ({ points, completed: false }))
      ]
    : spatialSegments(path, frame)
  const plannedSegments = spatialSegments(planned, displayFrame).map(points => ({ points, planned: true }))
  const projectionProps = { current, destination, searched, route: path.filter(coordinates), onSelect: point => { setSearched(point); setSearchedQuery(null) }, frame: displayFrame, onPan, localGeometry: false, clipSelection: false, selectionFrame: frame, routeSegments: [...routeSegments, ...plannedSegments], keepNavigation: canonical, atlas: galaxyEnabled && !local ? atlas : null, spatial: local ? spatial.points || [] : null }
  const selectedDistance = distance(current?.coordinates, searched?.coordinates)
  return (
    <section className={`go-page go-galaxy go-g3d ${compact ? 'is-compact' : ''}`} aria-label='Galaxy map' data-mode={mode}>
      <div className='go-galaxy-sidebar'><h2>Galaxy Map</h2>
        {/* The terminal has one search, Navigation Search (12 December). */}
        {!canonical && <form onSubmit={e => { e.preventDefault(); search() }}><label>System<input aria-label='Galaxy system search' maxLength={128} value={query} onChange={e => editQuery(e.target.value)} /></label><button disabled={!query.trim() || busy === query.trim()}>Search</button></form>}
        <div className='go-galaxy-mode'><button aria-pressed={mode === 'galaxy'} disabled={!galaxyEnabled} onClick={() => switchMode('galaxy')}>Galaxy</button><button aria-pressed={mode === 'local'} disabled={!localEnabled || !knownCenter} onClick={() => switchMode('local')}>Local</button></div>
        {onReturn && <button type='button' onClick={onReturn}>Return to previous screen</button>}
        <button onClick={() => { setManualFrame(null); setManualCamera(null); setForcedMode(null) }}>Fit Route</button>
        <div className='go-galaxy-mode'><button aria-label='Galaxy zoom out' onClick={() => zoom(2)}>Zoom −</button><button aria-label='Galaxy zoom in' onClick={() => zoom(0.5)}>Zoom +</button></div>
        {wantsLocal && <div className='go-galaxy-axes'>{'xyz'.split('').map((axis, i) => <div key={axis}><span>{axis.toUpperCase()} {Math.round(spans[i])} LY</span><button aria-label={`Decrease ${axis.toUpperCase()} extent`} onClick={() => { const next = adjustSlice(frame, manualCamera, axis, -1); setManualCamera(next.camera); setManualFrame(next.selection) }}>−</button><button aria-label={`Increase ${axis.toUpperCase()} extent`} onClick={() => { const next = adjustSlice(frame, manualCamera, axis, 1); setManualCamera(next.camera); setManualFrame(next.selection) }}>+</button></div>)}</div>}
        {localStatus && <p className='go-galaxy-local-status' role='status'>{localStatus}</p>}
        {itinerary?.name && <p>Planned itinerary · {itinerary.name}{plannedKnown ? '' : ' · coordinates unavailable'}{itineraryStops.length > planned.length ? ' · first ' + planned.length + ' stops shown' : ''}</p>}
        <p>{current?.name || 'Current galactic position unknown'}</p><p>{coordinates(current) ? current.coordinates.map((v, i) => `${'XYZ'[i]} ${v}`).join(' · ') + ' LY' : 'No coordinates reported'}</p>
        {searched && <><p>{searched.name}</p><p>Distance {selectedDistance === null ? 'Unknown' : `${selectedDistance.toFixed(1)} LY`}</p><button onClick={() => { onViewSystem?.(); router.push({ pathname: '/nav/map', query: { system: searched.systemName || searched.name } }) }}>View System</button></>}
        <div role='status'>{!galaxyEnabled && !localEnabled ? 'Map renderers disabled' : wantsLocal && !local && !localLoading ? (galaxyEnabled ? (canonical ? 'Local detail unavailable' : 'Local detail unavailable; showing available overview') : 'Local detail unavailable; Galaxy Map disabled') : !remaining.complete ? 'Some route coordinates are unknown' : verified?.truncated ? 'Showing nearby legs of a longer verified route' : ''}{!local && galaxyEnabled && atlasNotice && <p>{atlasNotice}</p>}{busy && !notice && <p>Searching system data…</p>}{notice && <p>{notice}</p>}</div>
      </div>
      <div ref={area} className='go-galaxy-area'><div className='go-galaxy-projections' style={dimensions}>{['xz', 'xy', 'yz'].map(axes => <Projection key={axes} {...projectionProps} axes={axes} pixels={JSON.parse(pixelKey)[axes][0]} pixelHeight={JSON.parse(pixelKey)[axes][1]} />)}</div></div>
    </section>
  )
}
