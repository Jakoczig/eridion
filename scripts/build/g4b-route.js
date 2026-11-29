import value from '../../service/lib/exploration-value'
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
  if (current < 0) return route
  const stock = modules[evidence.symbol]
  if (!stock || String(stock.id) !== evidence.moduleId) return route
  const booster = evidence.booster ? modules[evidence.booster] : null
  if (evidence.booster && (!booster || String(booster.id) !== evidence.boosterId || !(booster.range > 0))) return route
  const optimalMass = evidence.engineered ? evidence.optimalMass : stock.optimalMass
  const maxFuelPerJump = evidence.engineered ? evidence.maxFuelPerJump : stock.maxFuelPerJump
  if (![optimalMass, maxFuelPerJump, stock.fuelMultiplier, stock.fuelPower, evidence.dryMass, evidence.fuelCapacity]
    .every(x => Number.isFinite(x) && x > 0) ||
    !Number.isFinite(evidence.availableFuel) || evidence.availableFuel < 0 || evidence.availableFuel > evidence.fuelCapacity) return route

  const rows = route.route.slice()
  let fuel = evidence.availableFuel
  const round = quantity => Number(quantity.toFixed(2))
  rows[current] = { ...rows[current], fuelRemaining: round(fuel) }
  for (let i = current + 1; i < rows.length; i++) {
    const previous = rows[i - 1]
    const row = { ...rows[i] }
    const distance = row.hopDistance
    if (!Number.isFinite(distance) || distance <= 0) break
    // EDSY's single-jump range and proportional fuel model. The booster adds
    // flat uncharged range. A charge scales range and never raises the fuel cap.
    const cap = Math.min(fuel, maxFuelPerJump)
    const baseRange = Math.pow(cap / stock.fuelMultiplier, 1 / stock.fuelPower) * optimalMass / (evidence.dryMass + fuel) + (booster?.range ?? 0)
    const estimate = multiplier => {
      const required = cap * Math.pow(distance / (baseRange * multiplier), stock.fuelPower)
      const reachable = cap > 0 && distance <= baseRange * multiplier && Number.isFinite(required)
      return { reachable, fuelT: reachable ? round(required) : null, required }
    }
    const scenarios = { basic: 1.25, standard: 1.5, premium: 2 }
    if (evidence.scoop && previous.starClass === 'N') scenarios.neutron = 4
    row.boostScenarios = Object.fromEntries(Object.entries(scenarios).map(([kind, multiplier]) => {
      const { reachable, fuelT } = estimate(multiplier)
      return [kind, { reachable, fuelT }]
    }))
    rows[i] = row
    const boost = i === current + 1 && evidence.boost
    if (boost && ![1.25, 1.5, 2, 4].includes(boost.multiplier)) break
    const jump = estimate(boost ? boost.multiplier : 1)
    if (!jump.reachable) {
      return { ...route, route: rows, fuelRunOutSystem: previous.system }
    }
    fuel = Math.max(0, fuel - jump.required)
    if (row.isScoopable && evidence.scoop) fuel = evidence.fuelCapacity
    row.fuelRequiredFromPrevious = jump.fuelT
    row.fuelRemaining = round(fuel)
    if (boost) row.witnessedBoost = boost
  }
  return { ...route, route: rows }
}
