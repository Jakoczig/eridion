import value from '../../service/lib/exploration-value'
import { projectRouteFuel } from './g4b-route-formula'
import modules from './g4b-fsd-reference.json'

export function estimateBodies (bodies) {
  return bodies.map(body => {
    if (!(body.g4bMass > 0) || !body.subType || (!body.isStar && typeof body.isTerraformable !== 'boolean')) return body
    return {
      ...body,
      mappedValue: value.getBodyValue({
        bodyType: body.subType,
        mass: body.g4bMass,
        isTerraformable: body.isTerraformable,
        isMapped: !body.isStar
      })
    }
  })
}

export function explorationInventory (bodies) {
  const groups = new Map()
  for (const body of estimateBodies(bodies)) {
    let system = groups.get(body.systemAddress)
    if (!system) {
      system = { name: body.systemName || body.systemAddress, allSold: true, bodies: [], unsoldValue: 0, unsoldBodies: 0, unsoldBiologicals: 0, isValuable: false }
      groups.set(body.systemAddress, system)
    }
    const organics = (body.organics ?? []).map(organic => ({ ...organic, g4bSaleEvidence: true }))
    system.bodies.push({ ...body, organics, value: body.mappedValue, isFirstDiscoverer: null, isFirstMapped: null, g4bSaleEvidence: true })
    system.unsoldBiologicals += (body.organics ?? []).filter(organic => !organic.isSold).length
    if (system.unsoldBiologicals) system.allSold = false
    if (!body.isSold) {
      system.allSold = false
      system.unsoldBodies++
      if (Number.isFinite(body.mappedValue) && system.unsoldValue !== null) system.unsoldValue += body.mappedValue
      else system.unsoldValue = null
      if (body.mappedValue >= 1000000) system.isValuable = true
    }
  }
  const systems = [...groups.values()]
  const outstanding = systems.filter(system => !system.allSold)
  const exploration = outstanding.some(system => system.unsoldValue === null) ? null : outstanding.reduce((sum, system) => sum + system.unsoldValue, 0)
  const biologicals = outstanding.reduce((sum, system) => sum + system.unsoldBiologicals, 0)
  return {
    systems,
    totals: { systems: outstanding.length, bodies: outstanding.reduce((sum, system) => sum + system.unsoldBodies, 0), biologicals, unsoldValue: biologicals ? null : exploration, unsoldExplorationValue: exploration, unsoldBioValue: biologicals ? null : 0 }
  }
}

export function estimateRoute (view) {
  const { g4bFuelEvidence: evidence, g4bSurvey: survey, ...route } = view
  if (survey && route.currentSystem?.name === survey.name) {
    const current = route.route.find(row => row.isCurrentSystem && row.system === survey.name)
    const known = estimateBodies(survey.bodies).filter(body => Number.isFinite(body.mappedValue))
    if (current && known.length) current.bodyValue = known.reduce((sum, body) => sum + body.mappedValue, 0)
  }
  if (!evidence || !route.inSystemOnRoute) return route
  const current = route.route.findIndex(hop => hop.isCurrentSystem)
  if (current < 0 || route.route.slice(current + 1).some(hop => !(hop.hopDistance > 0) || !hop.starClass || /^N|^D/.test(hop.starClass))) return route
  if (/^N|^D/.test(route.route[current].starClass) || (!evidence.scoop && route.route.slice(current + 1).some(hop => hop.isScoopable))) return route
  const stock = modules[evidence.symbol]
  if (!stock || (evidence.moduleId && String(stock.id) !== evidence.moduleId)) return route
  const guardianBoosterRange = evidence.booster ? modules[evidence.booster]?.range : 0
  if (!Number.isFinite(guardianBoosterRange) || (evidence.booster && !(guardianBoosterRange > 0))) return route
  const optimalMass = evidence.engineered ? evidence.optimalMass : stock.optimalMass
  const maxFuelPerJump = evidence.engineered ? evidence.maxFuelPerJump : stock.maxFuelPerJump
  if (![optimalMass, maxFuelPerJump, stock.fuelMultiplier, stock.fuelPower, evidence.dryMass, evidence.fuelCapacity].every(x => x > 0) ||
    !Number.isFinite(evidence.availableFuel) || evidence.availableFuel < 0) return route
  return {
    ...route,
    ...projectRouteFuel(route.route, {
      ...evidence,
      optimalMass,
      maxFuelPerJump,
      fuelMultiplier: stock.fuelMultiplier,
      fuelPower: stock.fuelPower,
      currentMass: evidence.dryMass + evidence.availableFuel,
      guardianBoosterRange
    }, route.currentSystem.name)
  }
}
