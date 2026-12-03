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
    const organisms = matched ? detail.organisms.map(organism => {
      const active = organism.speciesId === surface.speciesId && organism.variantId === surface.variantId
      const range = active && detail.cycle === surface.cycle && Number.isFinite(surface.remainingM)
      return {
        ...organism,
        scanPositions: range ? organism.scanPositions : [],
        g4bNearestScanDistance: range ? surface.distanceM : null,
        g4bDistanceRemaining: range ? surface.remainingM : null
      }
    }) : []
    return {
      ...(matched ? detail : null),
      systemAddress: surface.systemAddress,
      bodyId: surface.bodyId,
      organisms,
      player: surface.player,
      planetRadius: surface.planetRadius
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

function stageBioSurface (source) {
  const start = source.indexOf('  const [data, setData] = useState(null)')
  const end = source.indexOf('  const isOnSurface =', start)
  if (start < 0 || end < 0) throw Error('Pinned BioScan lifecycle changed')
  return (source.slice(0, start) + surfaceController + source.slice(end))
    .replace('useRef, useCallback', 'useRef, useCallback, useMemo')
    .replace('const SAFETY_POLL_INTERVAL = 2000 // 2s safety-net poll (position is push-driven via gameStateChange)', 'const SAFETY_POLL_INTERVAL = 15000 // Recovery and reconciliation')
}

module.exports = { stageBioSurface }
