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
        g4bDistanceRemaining: complete ? surface.remainingM : null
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
      g4iUnknownSamples: surface.unknownSamples || 0,
      g4iEstimated: surface.estimatedSamples || []
    }
  }, [connected, ready, detail, surface])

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
// - exclusion circles are drawn only for a complete cycle; a located sample
//   of an incomplete cycle is a marker only, and the legend says how many
//   positions are unknown;
// - a short movement track of received positions for the current cycle.
function stageBioRadar (source) {
  const replace = (from, to) => {
    if (!source.includes(from)) throw Error('Pinned BioScan radar changed: ' + from.slice(0, 60))
    source = source.replace(from, to)
  }
  replace('function BioRadarMap ({ player: rawPlayer, organisms, planetRadius, shipPosition }) {\n  const player = useSmoothPosition(rawPlayer)\n',
    'function BioRadarMap ({ player: rawPlayer, organisms, planetRadius, shipPosition, cycle, unknownSamples, estimatedSamples }) {\n  const player = useSmoothPosition(rawPlayer)\n' +
    '  const track = useRef({ cycle, points: [] })\n' +
    '  if (track.current.cycle !== cycle) track.current = { cycle, points: [] }\n' +
    '  if (Number.isFinite(rawPlayer?.lat) && Number.isFinite(rawPlayer?.lon)) {\n' +
    '    const last = track.current.points[track.current.points.length - 1]\n' +
    '    if (!last || last.lat !== rawPlayer.lat || last.lon !== rawPlayer.lon) track.current.points = [...track.current.points.slice(-119), { lat: rawPlayer.lat, lon: rawPlayer.lon }]\n' +
    '  }\n')
  replace('      const dist = surfaceDistance(player.lat, player.lon, scan.lat, scan.lon, planetRadius)\n      maxRange = Math.max(maxRange, dist + org.colonyDistance)',
    '      const dist = surfaceDistance(rawPlayer.lat, rawPlayer.lon, scan.lat, scan.lon, planetRadius)\n      maxRange = Math.max(maxRange, dist + org.colonyDistance)')
  replace('    const shipDist = surfaceDistance(player.lat, player.lon, shipPosition.lat, shipPosition.lon, planetRadius)\n    maxRange = Math.max(maxRange, shipDist * 1.3)',
    '    const shipDist = surfaceDistance(rawPlayer.lat, rawPlayer.lon, shipPosition.lat, shipPosition.lon, planetRadius)\n    maxRange = Math.max(maxRange, shipDist * 1.3)')
  replace("                <circle cx={pos.x} cy={pos.y} r={radiusPx} fill={fillColor} stroke={strokeColor} strokeWidth='2' strokeDasharray={scan.scanType === 'Analyse' ? 'none' : '6,4'} />",
    "                {org.g4iExclusionComplete !== false && <circle cx={pos.x} cy={pos.y} r={radiusPx} fill={fillColor} stroke={strokeColor} strokeWidth='2' strokeDasharray={scan.scanType === 'Analyse' ? 'none' : '6,4'} />}")
  replace('        {/* Player position triangle */}',
    "        {(estimatedSamples || []).map((p, i) => { const q = toSvg(p.lat, p.lon); return <circle key={'estimated-' + i} className='bio-radar__estimated' cx={q.x} cy={q.y} r='6' fill='none' stroke='rgba(250,150,0,0.85)' strokeWidth='1.5' strokeDasharray='2,2'><title>Estimated sample position: same game second as the last fix, received first, while you stood still. Not used for exclusion zones or clearance.</title></circle> })}\n" +
    "        {track.current.points.length > 1 && <polyline className='bio-radar__track' points={track.current.points.map(p => { const q = toSvg(p.lat, p.lon); return q.x.toFixed(1) + ',' + q.y.toFixed(1) }).join(' ')} fill='none' stroke='rgba(250,150,0,0.35)' strokeWidth='1.5' strokeDasharray='2,3' />}\n\n        {/* Player position triangle */}")
  replace("        <span className='bio-radar__legend-item bio-radar__legend-item--range'>",
    "        {unknownSamples > 0 && (\n          <span className='bio-radar__legend-item text-warning' title='A sample whose position could not be proven is never given a guessed position. Exclusion zones are drawn when every sample of the cycle is located.'>\n            {unknownSamples === 1 ? '1 sample position unknown' : unknownSamples + ' sample positions unknown'}{estimatedSamples?.length > 0 ? ' (' + estimatedSamples.length + ' estimated)' : ''} · exclusion not drawn\n          </span>\n        )}\n        <span className='bio-radar__legend-item bio-radar__legend-item--range'>")
  replace('                        planetRadius={data.planetRadius}\n                        shipPosition={data.shipPosition}\n',
    '                        planetRadius={data.planetRadius}\n                        shipPosition={data.shipPosition}\n                        cycle={data.g4iCycle}\n                        unknownSamples={data.g4iUnknownSamples}\n                        estimatedSamples={data.g4iEstimated}\n')
  return source
}

function stageBioSurface (source) {
  const start = source.indexOf('  const [data, setData] = useState(null)')
  const end = source.indexOf('  const isOnSurface =', start)
  if (start < 0 || end < 0) throw Error('Pinned BioScan lifecycle changed')
  return stageBioRadar(source.slice(0, start) + surfaceController + source.slice(end))
    .replace('useRef, useCallback', 'useRef, useCallback, useMemo')
    .replace('const SAFETY_POLL_INTERVAL = 2000 // 2s safety-net poll (position is push-driven via gameStateChange)', 'const SAFETY_POLL_INTERVAL = 15000 // Recovery and reconciliation')
}

module.exports = { stageBioSurface, stageBioRadar }
