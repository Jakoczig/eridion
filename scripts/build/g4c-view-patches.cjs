// These edits keep the pinned pages and their existing layout and classes.
function replace (source, from, to) {
  if (source.split(from).length !== 2) throw Error('Pinned gameplay template changed: ' + from)
  return source.replace(from, () => to)
}

function routePage (source) {
  source = replace(source, 'const currentSystemRef = useRef(null)', 'const currentSystemRef = useRef(null)\n  const routeRead = useRef(0)')
  source = replace(source, 'const fetchRoute = async () => {', 'const fetchRoute = async ({ cacheOnly = false, selectedAddress } = {}) => {\n    const read = ++routeRead.current')
  source = replace(source, "const result = await sendEvent('getExplorationRoute', {", "const result = await sendEvent('getExplorationRoute', {\n      cacheOnly,\n      selectedAddress,")
  source = replace(source, '    return result\n', '    return read === routeRead.current ? result : undefined\n')
  source = replace(source, "['Location', 'FSDJump', 'NavRoute', 'NavRouteClear']", "['Location', 'FSDJump', 'NavRoute', 'NavRouteClear', 'JetConeBoost', 'Synthesis', 'Loadout']")
  source = replace(source, "if (event.name === 'preferences') {", "if (['preferences', 'g4aRouteChanged', 'g4aSurveyChanged', 'g4cRouteEnriched'].includes(event.name)) {")
  source = replace(source, "  // Refresh when exploration preferences change\n  useEffect(() => eventListener('syncMessage', async (event) => {\n    if (['preferences', 'g4aRouteChanged', 'g4aSurveyChanged', 'g4cRouteEnriched'].includes(event.name)) {\n      const data = await fetchRoute()", "  useEffect(() => eventListener('syncMessage', async (event) => {\n    if (['preferences', 'g4aRouteChanged', 'g4aSurveyChanged', 'g4cRouteEnriched'].includes(event.name)) {\n      const data = await fetchRoute({ cacheOnly: event.name !== 'g4aRouteChanged' })")
  source = replace(source, '  const route = explorationRoute?.route', `  useEffect(() => eventListener('goCommunityChanged', async () => {
    const data = await fetchRoute({ cacheOnly: true })
    if (data) setExplorationRoute(data)
  }), [])

  const route = explorationRoute?.route`)
  source = replace(source, '  const route = explorationRoute?.route ?? []', '  const route = explorationRoute?.route ?? []\n  const enrichment = explorationRoute?.g4fCommunityProgress')
  // The original '> 0' test stays: an explicit zero is not a biological
  // indicator (G4G audit AUD-09). It is asserted, not rewritten.
  source = replace(source, '{entry.valuableBiologicals > 0', '{entry.valuableBiologicals > 0')
  source = replace(source, "<span className={isPast ? 'text-muted' : 'text-success'}>{entry.valuableBiologicals}</span>", "<span title={entry.bioSignalEvidence} className={isPast ? 'text-muted' : 'text-success'}>{entry.valuableBiologicals}</span>")

  source = replace(source, 'Refuel before leaving <CopyOnClick>{fuelRunOutSystem}</CopyOnClick> or this route will strand the ship.', 'The next jump from <CopyOnClick>{fuelRunOutSystem}</CopyOnClick> exceeds the estimated range.')
  source = replace(source, '                              Refuel here', '                              Estimated range exceeded')
  source = replace(source, '                          {entry.fuelRunsOutHere &&', `                          {['queued', 'loading', 'partial', 'not_recorded', 'unavailable', 'offline', 'failed', 'policy_limited', 'rate_limited', 'stale', 'stale_partial'].includes(entry.g4gCommunityStatus) &&
                            <small className='text-muted' title={entry.g4gCommunityStatus === 'policy_limited' ? 'Provider policy allows automatic lookups only for the current system and the stop you select' : undefined}>{({
                              queued: 'Lookup queued',
                              loading: 'Looking up…',
                              partial: 'Partial community record',
                              not_recorded: 'Unrecorded by provider',
                              unavailable: 'Provider unavailable · retrying',
                              offline: 'Offline · retrying',
                              failed: 'Lookup failed · retrying',
                              policy_limited: 'Select to look up',
                              rate_limited: 'Provider rate limited · retrying',
                              stale: 'Older cached record',
                              stale_partial: 'Older partial cached record'
                            })[entry.g4gCommunityStatus]}</small>}
                          {entry.fuelRunsOutHere &&`)
  const start = source.indexOf('                          {(() => {\n                            const hasBody')
  const end = source.indexOf('\n                        </td>', start)
  if (start < 0 || end < 0) throw Error('Pinned route values changed')
  source = source.slice(0, start) + `                          {entry.bodyValue > 0 && <div>Cartographic estimate {entry.bodyValue.toLocaleString()} Cr</div>}
                          {entry.bioValue > 0 && <div title={entry.bioValueCoverage}>
                            Biology base estimate {entry.bioValue.toLocaleString()} Cr
                            {entry.bioValueExtracted > 0 && <div>Analysed base {entry.bioValueExtracted.toLocaleString()} Cr</div>}
                            {entry.bioFirstLogged?.firstLoggedBonus > 0 && <div className='text-secondary' title={entry.bioFirstLogged.basis}>+{entry.bioFirstLogged.firstLoggedBonus.toLocaleString()} Cr if first logged</div>}
                            {entry.bioFirstLogged?.firstLogged === 'unknown' && <div className='text-muted' title={entry.bioFirstLogged.basis}>First-logged bonus unknown</div>}
                          </div>}
                          {entry.bioFirstLogged?.confirmedSale > 0 && <div>Sold {entry.bioFirstLogged.confirmedSale.toLocaleString()} Cr{entry.bioFirstLogged.confirmedBonus > 0 ? ' + ' + entry.bioFirstLogged.confirmedBonus.toLocaleString() + ' Cr bonus' : ''}</div>}
                          {entry.bioSalesLinked > 0 && <div>{entry.bioSalesLinked} samples linked to sale receipts</div>}
                          {!entry.bodyValue && !entry.bioValue && !entry.bioSalesLinked && <span className='text-muted'>—</span>}` + source.slice(end)
  source = replace(source, "              <table className='exploration-route__table", `              {enrichment?.enabled && enrichment.total > 0 && <p className='text-muted' role='status'>
                Community systems {enrichment.available + enrichment.partial} / {enrichment.total}
                {enrichment.partial > 0 && ' · ' + enrichment.partial + ' partial'}
                {enrichment.queued > 0 && ' · ' + enrichment.queued + ' queued'}
                {enrichment.notRecorded > 0 && ' · ' + enrichment.notRecorded + ' unrecorded'}
                {enrichment.loading > 0 && ' · looking up'}
                {enrichment.offline > 0 && ' · ' + enrichment.offline + ' offline'}
                {enrichment.failed > 0 && ' · ' + enrichment.failed + ' failed'}
                {enrichment.unavailable - (enrichment.offline ?? 0) - (enrichment.failed ?? 0) > 0 && ' · ' + (enrichment.unavailable - (enrichment.offline ?? 0) - (enrichment.failed ?? 0)) + ' temporarily unavailable'}
                {enrichment.rateLimited > 0 && ' · ' + enrichment.rateLimited + ' rate limited'}
                {enrichment.policyLimited > 0 && ' · ' + enrichment.policyLimited + ' not looked up automatically (select a stop)'}
              </p>}
              <table className='exploration-route__table`)
  // Selecting a stop is the explicit choice that provider policy allows for
  // an automatic lookup (G4H). It replaces the former Look up button.
  source = replace(source, '  useEffect(animateTableEffect, [explorationRoute])', `  const selectStop = async (entry) => {
    if (!explorationRoute?.communityEnabled || entry.isCurrentSystem) return
    const data = await fetchRoute({ selectedAddress: entry.address })
    if (data) setExplorationRoute(data)
  }

  useEffect(animateTableEffect, [explorationRoute])`)
  source = replace(source, `                        className={\`\${entry.isCurrentSystem ? 'table__row--highlighted' : 'table__row--highlight-primary-hover'} \${isPast ? 'exploration-route__row--past' : ''}\`}
                        tabIndex={0}
                      >`, `                        className={\`\${entry.isCurrentSystem ? 'table__row--highlighted' : 'table__row--highlight-primary-hover'} \${isPast ? 'exploration-route__row--past' : ''}\`}
                        tabIndex={0}
                        onClick={() => selectStop(entry)}
                        onKeyDown={(event) => { if (event.key === 'Enter') selectStop(entry) }}
                      >`)
  const distanceCell = '                                {entry.distance != null ? `$' + "{entry.distance.toLocaleString(undefined, { maximumFractionDigits: 2 })} Ly` : '—'}"
  return replace(source, distanceCell, `                                {entry.distance != null ? entry.distance.toLocaleString(undefined, { maximumFractionDigits: 2 }) + ' Ly' : '—'}
                                {entry.fuelRequiredFromPrevious != null && <div>Est. jump fuel {entry.fuelRequiredFromPrevious} t</div>}
                                {entry.witnessedBoost && <div>Journal boost ×{entry.witnessedBoost.multiplier}</div>}
                                {entry.boostScenarios && <details>
                                  <summary>Hypothetical boosts</summary>
                                  {Object.entries(entry.boostScenarios).map(([kind, scenario]) =>
                                    <div key={kind}>{kind === 'neutron' ? 'Neutron' : kind + ' injection'} · {scenario.reachable ? scenario.fuelT + ' t' : 'out of range'}</div>)}
                                </details>}`)
}

function orbitalPage (source, map) {
  source = source.replaceAll('{ useCache: false })', '{ useCache: true })')
    .replaceAll('?.name, useCache: false })\n      // Update system object', '?.name, useCache: true })\n      // Update system object')
  const current = map ? 'systemRef.current' : 'system'
  const object = map ? 'systemObjectRef.current' : 'systemObject'
  return replace(source, "  useEffect(() => eventListener('newLogEntry'", `  useEffect(() => {
    let mounted = true
    const refreshCommunity = async (changed) => {
      const selected = ${current}?.name
      if (!selected || (changed?.name && selected.toLowerCase() !== changed.name.toLowerCase())) return
      try {
        const data = await sendEvent('getSystem', { name: selected, useCache: true })
        if (mounted && selected === ${current}?.name && data) {
          setSystem(data)
          const chosen = ${object}?.name
          if (chosen) setSystemObject(data.objectsInSystem?.find(entry => entry.name === chosen) ?? null)
        }
      } catch {}
    }
    const offUpdate = eventListener('g4cSystemChanged', refreshCommunity)
    const offConsent = eventListener('goCommunityChanged', refreshCommunity)
    return () => { mounted = false; offUpdate(); offConsent() }
  }, ${map ? '[]' : '[system?.name, systemObject?.name]'})

  useEffect(() => eventListener('newLogEntry'`)
}

function miningDashboard (source) {
  source = replace(source, 'const pipsOk = !weaponPips || weaponPips.isFull', 'const pipsOk = weaponPips?.isFull')
  source = replace(source, 'const halfPips = weaponPips?.halfPips ?? 8', 'const halfPips = weaponPips?.halfPips')
  source = replace(source, '{halfPips % 2 === 0 ? halfPips / 2 : (halfPips / 2).toFixed(1)} / 4', "{halfPips == null ? '—' : halfPips / 2} / 4")
  source = replace(source, 'MiningSessionCard ({ session, refined, limpets, estimatedProfit, className })', 'MiningSessionCard ({ session, refined, limpets, marketEstimate, saleReceipts, className })')
  // An incomplete launch tally is unknown, not zero.
  source = replace(source, 'const { used: limpetsUsed = 0 } = limpets ?? {}', "const { used: limpetsUsed = '—' } = limpets ?? {}")
  const start = source.indexOf('  const profitDisplay =')
  const end = source.indexOf('  return (', start)
  if (start < 0 || end < 0) throw Error('Pinned mining estimate changed')
  source = source.slice(0, start) + source.slice(end)
  source = replace(source, 'Est. Profit', 'Est. refined output value')
  source = replace(source, '{profitDisplay ?? <span style={{ opacity: 0.3 }}>—</span>}', `{marketEstimate
            ? <span title={marketEstimate.source + ' · ' + marketEstimate.station + ' · ' + marketEstimate.observedAt}>{marketEstimate.credits.toLocaleString()} CR</span>
            : <span style={{ opacity: 0.3 }}>—</span>}`)
  const receiptRow = `      {saleReceipts?.length > 0 && <div className='mining-panel__stat-row'>
        <span className='mining-panel__stat-label'>Latest attributed sale</span>
        <span className='mining-panel__stat-value'>{BigInt(saleReceipts[0]).toLocaleString()} CR</span>
      </div>}
`
  source = replace(source, '  </div>\n  )\n}\n\nfunction MiningRefinedCard', receiptRow + '    </div>\n  )\n}\n\nfunction MiningRefinedCard')
  source = replace(source, 'MiningRefinedCard ({ refined, className })', 'MiningRefinedCard ({ refined, miningSlots, className })')
  source = replace(source, "<div className='mining-panel__section-title'>Refined</div>", `<div className='mining-panel__section-title'>Refined</div>
      {miningSlots?.map(slot => <div className='mining-panel__stat-row' key={slot.slot}>
        <span className='mining-panel__stat-label' title={slot.slot}>{slot.kind}</span>
        <span className='mining-panel__stat-value'>
          {slot.bins != null ? slot.bins + ' bins' : slot.limpetLimit != null ? slot.limpetLimit + ' limit' : '—'}
          {slot.on === false ? ' · off' : ''}
        </span>
      </div>)}`)
  source = replace(source, 'result={activeProspectors?.[0] ?? null}', 'result={recentProspect ?? null}')
  source = replace(source, 'cargo, limpets, activeProspectors, session', 'cargo, limpets, recentProspect, session')
  source = replace(source, 'weaponPips, estimatedProfit } = miningStatus', 'weaponPips, marketEstimate, saleReceipts, miningSlots } = miningStatus')
  source = replace(source, 'estimatedProfit={estimatedProfit}', 'marketEstimate={marketEstimate}\n              saleReceipts={saleReceipts}')
  return replace(source, '<MiningRefinedCard\n              refined={refined}', '<MiningRefinedCard\n              refined={refined}\n              miningSlots={miningSlots}')
}

function miningStatusPage (source) {
  return replace(source, `  useEffect(() => eventListener('miningStateChange', (status) => {
    setMiningStatus(status)
  }), [])`, `  useEffect(() => {
    if (!connected) return
    let current = true
    let read = 0
    const refresh = async () => {
      if (document.hidden) return
      const requested = ++read
      try {
        const status = await sendEvent('getMiningStatus')
        if (current && requested === read) setMiningStatus(status)
      } catch {}
    }
    const unsubscribe = eventListener('miningStateChange', refresh)
    const timer = window.setInterval(refresh, 15000)
    document.addEventListener('visibilitychange', refresh)
    return () => {
      current = false
      window.clearInterval(timer)
      document.removeEventListener('visibilitychange', refresh)
      unsubscribe()
    }
  }, [connected])`)
}

module.exports = { routePage, orbitalPage, miningDashboard, miningStatusPage }
