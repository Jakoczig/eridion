const surfaceController = `  const [detail, setDetail] = useState(null)
  const [surface, setSurface] = useState(null)
  const [minBioValue, setMinBioValue] = useState(DEFAULT_MIN_BIO_VALUE)
  const data = useMemo(() => {
    if (!connected || !ready || !surface) return null
    // No current body (deep space, unresolved body or invalid telemetry): an
    // empty page model lets the original page show its empty state instead
    // of the loader.
    if (!surface.bodyId) return { organisms: [], predictions: [], player: null, planetRadius: null }
    const matched = detail?.systemAddress === surface.systemAddress && detail?.bodyId === surface.bodyId
    // G4I: sample markers come from the live surface frame (located samples
    // of the active cycle), so they stay stable on every position update
    // without a survey read. Exclusion zones and distances need every sample
    // of the cycle located; otherwise only the markers are drawn.
    const organisms = matched ? detail.organisms.map(organism => {
      const active = organism.speciesId === surface.speciesId && organism.variantId === surface.variantId
      const complete = active && surface.exclusionComplete === true && Number.isFinite(surface.remainingM)
      return {
        ...organism,
        scanPositions: active ? (surface.samples || []) : [],
        g4iExclusionComplete: complete,
        g4iUnknownSamples: active ? (surface.unknownSamples || 0) : 0,
        g4iEstimatedPositions: active ? (surface.estimatedSamples || []) : [],
        g4bNearestScanDistance: complete ? surface.distanceM : null,
        g4bDistanceRemaining: complete ? surface.remainingM : null,
        g4iGuidance: active && !complete ? confirmedGuidance(surface, organism.colonyDistance) : null
      }
    }) : []
    return {
      ...(matched ? detail : null),
      systemAddress: surface.systemAddress,
      bodyId: surface.bodyId,
      organisms,
      player: surface.player,
      planetRadius: surface.planetRadius,
      g4iCycle: surface.cycle,
      // The movement trail belongs to an active sampling cycle on this body:
      // it starts with the cycle's first witnessed sample and ends with it.
      g4iTrack: surface.speciesId ? surface.cycle + '/' + surface.speciesId + '/' + (surface.variantId || '') : null,
      g4iUnknownSamples: surface.unknownSamples || 0,
      g4iEstimated: surface.estimatedSamples || []
    }
  }, [connected, ready, detail, surface])

  // G4I: while a sample position is unconfirmed, overall clearance is never
  // claimed. Distances to the confirmed samples are approximate guidance
  // only and are labelled as such.
  function confirmedGuidance (surface, colonyDistance) {
    const samples = surface.samples || []
    const unconfirmed = surface.unknownSamples || 0
    if (!unconfirmed || !samples.length || !Number.isFinite(colonyDistance) || !surface.player || !surface.planetRadius) return null
    let remaining = 0
    for (const s of samples) {
      const d = surfaceDistance(surface.player.lat, surface.player.lon, s.lat, s.lon, surface.planetRadius)
      remaining = Math.max(remaining, colonyDistance - d)
    }
    return { remaining, unconfirmed, estimated: (surface.estimatedSamples || []).length }
  }

  useEffect(() => {
    if (!connected || !ready) return
    let mounted = true
    let current
    let reading = false
    let queued = false
    setDetail(null)
    setSurface(null)

    function applySurface (next, refresh) {
      if (!mounted || document.hidden || !next || (current && next.revision < current.revision)) return
      const reconcile = current?.bodyId !== next.bodyId || current?.systemAddress !== next.systemAddress ||
        current?.cycle !== next.cycle
      current = next
      setSurface(next)
      if (refresh && reconcile) {
        if (next.bodyId) read()
        else setDetail(null)
      }
    }

    async function read () {
      if (!mounted || document.hidden) return
      if (reading) {
        queued = true
        return
      }
      reading = true
      try {
        do {
          queued = false
          const sampled = current
          const result = await sendEvent('getExplorationBiologicals')
          if (!mounted) return
          if (current === sampled || (result?.surface?.revision ?? -1) > (current?.revision ?? -1)) {
            applySurface(result?.surface, false)
          }
          if (current?.systemAddress === result?.systemAddress && current?.bodyId === result?.bodyId) setDetail(result)
        } while (queued && !document.hidden)
      } catch {
        // The visibility and reconciliation handlers recover a failed read.
      } finally {
        reading = false
      }
    }

    function subscribe () {
      const enabled = !document.hidden
      if (!enabled) {
        current = undefined
        setSurface(null)
      }
      sendEvent('setGoBioSurface', { enabled }).catch(() => {})
      if (enabled) read()
    }

    const offSurface = eventListener('goBioSurfaceChanged', next => applySurface(next, true))
    const offSurvey = eventListener('syncMessage', event => { if (event.name === 'g4aSurveyChanged') read() })
    const offJournal = eventListener('newLogEntry', event => {
      if (['ScanOrganic', 'Disembark', 'Embark', 'Touchdown', 'Liftoff', 'Location',
        'ApproachBody', 'LeaveBody', 'FSSBodySignals', 'SAASignalsFound', 'SAAScanComplete'].includes(event.event)) read()
    })
    document.addEventListener('visibilitychange', subscribe)
    sendEvent('getPreferences').then(prefs => {
      if (mounted && prefs?.explorationMinBioValue != null) setMinBioValue(prefs.explorationMinBioValue)
    }).catch(() => {})
    subscribe()
    const recovery = setInterval(read, SAFETY_POLL_INTERVAL)
    return () => {
      mounted = false
      offSurface()
      offSurvey()
      offJournal()
      document.removeEventListener('visibilitychange', subscribe)
      clearInterval(recovery)
      sendEvent('setGoBioSurface', { enabled: false }).catch(() => {})
    }
  }, [connected, ready])

`

// G4I radar presentation, applied to the original BioRadarMap:
// - the map scale follows the received position, not the animated one, so
//   it does not re-zoom on every animation frame;
// - every confirmed sample has its own exclusion zone, whatever the other
//   samples' state; a strictly qualified estimate has a dashed amber,
//   approximate zone; an unknown position has no marker and no zone;
// - concise indicators (Estimated, Position unavailable) inside the map, so
//   status text never changes the radar's size; detail is in tooltips;
// - a short movement track for the active sampling cycle only.
function stageBioRadar (source) {
  const replace = (from, to) => {
    if (!source.includes(from)) throw Error('Pinned BioScan radar changed: ' + from.slice(0, 60))
    source = source.replace(from, to)
  }
  replace('function BioRadarMap ({ player: rawPlayer, organisms, planetRadius, shipPosition }) {\n  const player = useSmoothPosition(rawPlayer)\n',
    'function BioRadarMap ({ player: rawPlayer, organisms, planetRadius, shipPosition, trackKey, unknownSamples, estimatedSamples }) {\n  const player = useSmoothPosition(rawPlayer)\n' +
    '  const track = useRef({ key: null, points: [] })\n' +
    '  if (track.current.key !== (trackKey || null)) track.current = { key: trackKey || null, points: [] }\n' +
    '  if (trackKey && Number.isFinite(rawPlayer?.lat) && Number.isFinite(rawPlayer?.lon)) {\n' +
    '    const last = track.current.points[track.current.points.length - 1]\n' +
    '    if (!last || last.lat !== rawPlayer.lat || last.lon !== rawPlayer.lon) track.current.points = [...track.current.points.slice(-119), { lat: rawPlayer.lat, lon: rawPlayer.lon }]\n' +
    '  }\n' +
    '  const estimatedCount = (estimatedSamples || []).length\n' +
    '  const unavailableCount = Math.max(0, (unknownSamples || 0) - estimatedCount)\n')
  replace('    for (const scan of (org.scanPositions || [])) {',
    '    for (const scan of [...(org.scanPositions || []), ...(org.g4iEstimatedPositions || [])]) {')
  replace('      const dist = surfaceDistance(player.lat, player.lon, scan.lat, scan.lon, planetRadius)\n      maxRange = Math.max(maxRange, dist + org.colonyDistance)',
    '      const dist = surfaceDistance(rawPlayer.lat, rawPlayer.lon, scan.lat, scan.lon, planetRadius)\n      maxRange = Math.max(maxRange, dist + org.colonyDistance)')
  replace('    const shipDist = surfaceDistance(player.lat, player.lon, shipPosition.lat, shipPosition.lon, planetRadius)\n    maxRange = Math.max(maxRange, shipDist * 1.3)',
    '    const shipDist = surfaceDistance(rawPlayer.lat, rawPlayer.lon, shipPosition.lat, shipPosition.lon, planetRadius)\n    maxRange = Math.max(maxRange, shipDist * 1.3)')
  replace('          (org.scanPositions || []).map((scan, si) => {\n            const pos = toSvg(scan.lat, scan.lon)',
    "          [...(org.g4iEstimatedPositions || []).map((p, ei) => {\n" +
    "            const q = toSvg(p.lat, p.lon)\n" +
    "            return (\n" +
    "              <g key={`${oi}-estimated-${ei}`}>\n" +
    "                <circle className='bio-radar__zone bio-radar__zone--approx' cx={q.x} cy={q.y} r={org.colonyDistance * scale} fill='rgba(250,150,0,0.05)' stroke='rgba(250,150,0,0.8)' strokeWidth='1.5' strokeDasharray='3,4'><title>Approximate exclusion zone around an estimated sample position. Not confirmed; not used for clearance.</title></circle>\n" +
    "                <circle className='bio-radar__estimated' cx={q.x} cy={q.y} r='4' fill='none' stroke='rgba(250,150,0,0.9)' strokeWidth='1.5' />\n" +
    "              </g>\n" +
    "            )\n" +
    "          }), ...(org.scanPositions || []).map((scan, si) => {\n            const pos = toSvg(scan.lat, scan.lon)")
  replace("                <circle cx={pos.x} cy={pos.y} r={radiusPx} fill={fillColor} stroke={strokeColor} strokeWidth='2' strokeDasharray={scan.scanType === 'Analyse' ? 'none' : '6,4'} />",
    "                <circle className='bio-radar__zone bio-radar__zone--confirmed' cx={pos.x} cy={pos.y} r={radiusPx} fill={fillColor} stroke={strokeColor} strokeWidth='2' strokeDasharray={scan.scanType === 'Analyse' ? 'none' : '6,4'}><title>Confirmed sample position: {formatDistance(org.colonyDistance)} exclusion zone</title></circle>")
  replace('              </g>\n            )\n          })\n        )}\n\n        {/* Ship position marker',
    '              </g>\n            )\n          })]\n        )}\n\n        {/* Ship position marker')
  replace('        {/* Player position triangle */}',
    "        {track.current.points.length > 1 && <polyline className='bio-radar__track' points={track.current.points.map(p => { const q = toSvg(p.lat, p.lon); return q.x.toFixed(1) + ',' + q.y.toFixed(1) }).join(' ')} fill='none' stroke='rgba(250,150,0,0.35)' strokeWidth='1.5' strokeDasharray='2,3' />}\n\n" +
    "        {estimatedCount > 0 && <text className='bio-radar__status' x='12' y='20' fill='rgba(250,150,0,0.85)' fontSize='11'>Estimated<title>{estimatedCount === 1 ? 'One sample position is estimated' : estimatedCount + ' sample positions are estimated'}: recorded in the same game second as a stationary position fix. Its zone is approximate (dashed amber) and never counts as clearance.</title></text>}\n" +
    "        {unavailableCount > 0 && <text className='bio-radar__status' x={MAP_SIZE - 12} y='20' textAnchor='end' fill='rgba(255,190,60,0.9)' fontSize='11'>Position unavailable<title>{unavailableCount === 1 ? 'One sample has' : unavailableCount + ' samples have'} no proven position, so no marker or zone is drawn for it and clearance is not claimed.</title></text>}\n\n" +
    '        {/* Player position triangle */}')
  replace('                        planetRadius={data.planetRadius}\n                        shipPosition={data.shipPosition}\n',
    '                        planetRadius={data.planetRadius}\n                        shipPosition={data.shipPosition}\n                        trackKey={data.g4iTrack}\n                        unknownSamples={data.g4iUnknownSamples}\n                        estimatedSamples={data.g4iEstimated}\n')
  replace('organisms={(data.organisms || []).filter(o => !o.isComplete && o.scanPositions?.length > 0)}',
    'organisms={(data.organisms || []).filter(o => !o.isComplete && (o.scanPositions?.length > 0 || o.g4iEstimatedPositions?.length > 0))}')
  // Approximate guidance while a sample position is unconfirmed.
  replace('          {nearestScanDist != null && (\n',
    "          {nearestScanDist == null && bio.g4iGuidance && (\n" +
    "            <div className='bio-list__guidance text-warning' title='Measured from confirmed samples only. Clearance is not claimed while a sample position is unconfirmed.'>\n" +
    "              {bio.g4iGuidance.remaining > 0 ? <>Move {formatDistance(bio.g4iGuidance.remaining)} from confirmed samples</> : <>Outside confirmed zones</>}\n" +
    "              <span className='text-muted'> · {bio.g4iGuidance.unconfirmed === 1 ? '1 position unconfirmed' : bio.g4iGuidance.unconfirmed + ' positions unconfirmed'}</span>\n" +
    "            </div>\n" +
    "          )}\n" +
    '          {nearestScanDist != null && (\n')
  return source
}

// The radar keeps one size in every sampling state: the legend has a fixed
// height and never wraps its items into extra lines (G4I).
const radarStyle = `
/* G4I: stable BioScan radar */
.bio-radar__legend { flex: 0 0 4.4rem; height: 4.4rem; flex-wrap: wrap; align-content: center; column-gap: 1.2rem; row-gap: 0; overflow: hidden; font-size: 1.4rem; line-height: 2.2rem; }
.bio-radar__legend-item { white-space: nowrap; }
.bio-list__guidance { font-size: 1.3rem; }
`

function stageBioSurface (source) {
  const start = source.indexOf('  const [data, setData] = useState(null)')
  const end = source.indexOf('  const isOnSurface =', start)
  if (start < 0 || end < 0) throw Error('Pinned BioScan lifecycle changed')
  return stageBioRadar(source.slice(0, start) + surfaceController + source.slice(end))
    .replace('useRef, useCallback', 'useRef, useCallback, useMemo')
    .replace('const SAFETY_POLL_INTERVAL = 2000 // 2s safety-net poll (position is push-driven via gameStateChange)', 'const SAFETY_POLL_INTERVAL = 15000 // Recovery and reconciliation')
}

module.exports = { stageBioSurface, stageBioRadar, radarStyle }
