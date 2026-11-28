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
  if (!stock) return route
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
