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
  // The original '> 0' test stays: an explicit zero is not a biological
  // indicator (G4G audit AUD-09). It is asserted, not rewritten.
  source = replace(source, '{entry.valuableBiologicals > 0', '{entry.valuableBiologicals > 0')
  source = replace(source, "<span className={isPast ? 'text-muted' : 'text-success'}>{entry.valuableBiologicals}</span>", "<span title={entry.bioSignalEvidence} className={isPast ? 'text-muted' : 'text-success'}>{entry.valuableBiologicals}</span>")

  source = replace(source, 'Refuel before leaving <CopyOnClick>{fuelRunOutSystem}</CopyOnClick> or this route will strand the ship.', 'The next jump from <CopyOnClick>{fuelRunOutSystem}</CopyOnClick> exceeds the estimated range.')
  source = replace(source, '                              Refuel here', '                              Estimated range exceeded')
  // G4I final refinement: only a stop that is genuinely queued or being
  // looked up says so; provider and cache states stay out of the page.
  source = replace(source, '                          {entry.fuelRunsOutHere &&', `                          {['queued', 'loading'].includes(entry.g4gCommunityStatus) &&
                            <small className='text-muted'>Looking up…</small>}
                          {entry.fuelRunsOutHere &&`)
  const start = source.indexOf('                          {(() => {\n                            const hasBody')
  const end = source.indexOf('\n                        </td>', start)
  if (start < 0 || end < 0) throw Error('Pinned route values changed')
  source = source.slice(0, start) + `                          {entry.bodyValue > 0 && <div title={entry.bodyValueBasis}>Cartographic estimate {entry.bodyValue.toLocaleString()} Cr</div>}
                          {entry.bioValue > 0 && <div title={entry.bioValueCoverage + (entry.bioFirstLogged?.firstLogged && entry.bioFirstLogged.firstLogged !== 'possible' ? ' · first-logged bonus ' + entry.bioFirstLogged.firstLogged + ': ' + (entry.bioFirstLogged.basis ?? '') : '')}>
                            Biology {entry.bioValue.toLocaleString()} Cr
                            {entry.bioFirstLogged?.firstLoggedBonus > 0 && <span className='text-secondary' title={'Possible extra if first logged (5× base in total). ' + (entry.bioFirstLogged.basis ?? '')}> +{entry.bioFirstLogged.firstLoggedBonus.toLocaleString()}</span>}
                            {entry.bioValueExtracted > 0 && <div className='text-muted'>Analysed {entry.bioValueExtracted.toLocaleString()} Cr</div>}
                          </div>}
                          {!(entry.bioValue > 0) && entry.bioPotential && <div className='text-muted' title={entry.bioPotential.maxBase > 0 ? 'Prediction, not an observation: the most valuable plausible species (' + entry.bioPotential.species + ' on ' + entry.bioPotential.body + ') among ' + entry.bioPotential.signalBodies + ' bodies with biological signals in the ' + entry.bioPotential.source + ' record. Not part of any total.' : 'The ' + entry.bioPotential.source + ' record lists biological signals but lacks the body details needed to predict species.'}>{entry.bioPotential.maxBase > 0 ? 'Bio potential up to ' + entry.bioPotential.maxBase.toLocaleString() + ' Cr' : 'Bio potential unknown'}</div>}
                          {entry.bioFirstLogged?.confirmedSale > 0 && <div className='text-muted' title='Vista Genomics sale receipts'>Sold {entry.bioFirstLogged.confirmedSale.toLocaleString()} Cr{entry.bioFirstLogged.confirmedBonus > 0 ? ' +' + entry.bioFirstLogged.confirmedBonus.toLocaleString() : ''}</div>}
                          {entry.bioSalesLinked > 0 && <div>{entry.bioSalesLinked} samples linked to sale receipts</div>}
                          {!entry.bodyValue && !entry.bioValue && !entry.bioSalesLinked && !entry.bioPotential && <span className='text-muted'>—</span>}` + source.slice(end)

  // G4I: every route stop is checked automatically; there is no row
  // selection. Unrecorded stops have their own badge and every status has
  // its basis as a tooltip.
  source = replace(source, `function BodyStatusBadge ({ bodyStatus, bodyStatusText }) {
  if (bodyStatus === 'unknown') {`, `function BodyStatusBadge ({ bodyStatus, bodyStatusText, bodyStatusTitle }) {
  if (bodyStatus === 'unrecorded') {
    return (
      <span className='exploration-route__body-status exploration-route__body-status--unknown' title={bodyStatusTitle}>
        <span className='text-muted'>{bodyStatusText}</span>
      </span>
    )
  }
  if (bodyStatus === 'unknown') {`)
  source = replace(source, '      <span className=\'exploration-route__body-status exploration-route__body-status--partial\'>', '      <span className=\'exploration-route__body-status exploration-route__body-status--partial\' title={bodyStatusTitle}>')
  source = replace(source, '    <span className=\'exploration-route__body-status exploration-route__body-status--complete\'>', '    <span className=\'exploration-route__body-status exploration-route__body-status--complete\' title={bodyStatusTitle}>')
  source = replace(source, '<BodyStatusBadge bodyStatus={entry.bodyStatus} bodyStatusText={entry.bodyStatusText} />', '<BodyStatusBadge bodyStatus={entry.bodyStatus} bodyStatusText={entry.bodyStatusText} bodyStatusTitle={entry.bodyStatusTitle} />')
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

// Replaces the region from the first anchor up to the second one.
function replaceRegion (source, from, to, replacement) {
  if (source.split(from).length !== 2) throw Error('Pinned gameplay template changed: ' + from)
  const start = source.indexOf(from)
  const end = source.indexOf(to, start)
  if (end < 0) throw Error('Pinned gameplay template changed: ' + to)
  return source.slice(0, start) + replacement + source.slice(end)
}

// The Navigation Map and List take the shown system, its refreshes and the
// address from lib/system-view (1.0.1). Before, they refreshed only on journal
// entries and so missed carrier arrivals, surveys and mapping.
function orbitalPage (source, map) {
  const setHook = names => `  const { ${names} } = useSystemView({ router, connected, ready })\n`
  source = replace(source, "import Layout from 'components/layout'", "import { useSystemView } from 'lib/system-view'\nimport Layout from 'components/layout'")
  source = replace(source, ' exit={system?.isCurrentLocation === false ? () => getSystem() : null}', ' exit={exit}')
  if (map) {
    source = replace(source, "import { useState, useEffect, useRef } from 'react'", "import { useState, useEffect } from 'react'")
    source = replaceRegion(source, '  const [componentReady,', '  const setSystemObjectByName =', setHook('system, systemObject, setSystemObject, componentReady, rescanInProgress, search, exit, rescanSystem') + '  const [cmdrStatus, setCmdrStatus] = useState()\n\n')
    source = replace(source, ' getSystem={getSystem}', '')
    source = replace(source, ' systemLoading={systemLoading}', '')
    return replaceRegion(source, '  useEffect(() => {\n    if (!connected || !router.isReady) return\n', '  return (\n    <Layout', `  useEffect(() => {
    if (!connected) return
    const readStatus = () => sendEvent('getCmdrStatus').then(setCmdrStatus, () => {})
    readStatus()
    return eventListener('newLogEntry', log => { if (['Location', 'FSDJump'].includes(log.event)) readStatus() })
  }, [connected, ready])

`)
  }
  source = replace(source, "import { useSocket, sendEvent, eventListener } from 'lib/socket'", "import { useSocket } from 'lib/socket'")
  source = replaceRegion(source, '  const [componentReady,', '  const [helpVisible,', setHook('system, systemObject, setSystemObject, componentReady, search, exit'))
  source = replaceRegion(source, '  const getSystem = async', '  const setSystemObjectByName =', '')
  return replaceRegion(source, '  useEffect(() => {\n    ;(async () => {\n', '  return (\n    <>', `  // A body selected on the Map keeps its row highlighted here.
  useEffect(() => {
    if (componentReady && systemObject) document.querySelector(\`[data-system-object-name="\${systemObject.name}" i]\`)?.focus()
  }, [componentReady])

`)
}

// The Route page hands the system on to the Map and List tabs; the marker says
// that it is the commander's current one, which those pages follow.
function routePlanPage (source) {
  return replace(source, '      q.system = system?.name?.toLowerCase()\n', "      q.system = system?.name?.toLowerCase()\n      if (system.currentSystem) q.current = '1'\n")
}

// The percentage is the journal's: scanned bodies of those the system reported.
function systemMapPanel (source) {
  return replace(source, 'EDSM {system?.scanPercentComplete}%', 'SCAN {system?.scanPercentComplete}%')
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

module.exports = { routePage, orbitalPage, routePlanPage, systemMapPanel, miningDashboard, miningStatusPage }
