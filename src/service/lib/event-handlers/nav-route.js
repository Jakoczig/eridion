const distance = require('../../../shared/distance')

class NavRoute {
  constructor ({ eliteLog, eliteJson, system }) {
    this.eliteLog = eliteLog
    this.eliteJson = eliteJson
    this.system = system
  }

  async getNavRoute () {
    const currentSystem = await this.system.getSystem()

    let inSystemOnRoute = false
    let jumpsToDestination = null

    const routeSystems = (await this.eliteJson.json())?.NavRoute?.Route ?? []
    const route = []

    for (const system of routeSystems) {
      const distanceToHop = distance(currentSystem.position, system.StarPos)

      // Replaced logic as currentSystem.position (and hence distanceToHop)
      // is not known. Using the name like this should work, although there may
      // be edge cases where the names don't match, may have to watch for that.
      // const isCurrentSystem = (distanceToHop === 0)
      const isCurrentSystem = (system?.StarSystem?.toLowerCase() === currentSystem?.name?.toLowerCase())

      if (isCurrentSystem) { inSystemOnRoute = true }

      if (isCurrentSystem) {
        jumpsToDestination = 0
      } else if (jumpsToDestination !== null) {
        jumpsToDestination++
      }

      // Look up system (uses EDSM + journal enrichment + caching via getSystem)
      if (!global.CACHE.SYSTEMS[system.StarSystem.toLowerCase()]) {
        await this.system.getSystem({ name: system.StarSystem, useCache: false })
      }
      const cacheResponse = global.CACHE.SYSTEMS[system.StarSystem.toLowerCase()]
      
      // The "stars" of a system also contain the groups of objects that do not
      // orbit a star (barycentres, stations), which are not counted here.
      const numberOfStars = (cacheResponse?.stars ?? []).filter(star => star.type !== 'Null').length

      // Note: Sometimes there is incomplete data for a system, so it may
      // have stars and planets mapped in EDSM but with incomplete data,
      // in which case we don't count it as explored.
      const isExplored = numberOfStars > 0

      route.push({
        system: system.StarSystem,
        address: system.SystemAddress,
        position: system.StarPos,
        starClass: system.StarClass,
        distance: distanceToHop,
        isCurrentSystem,
        numberOfStars,
        numberOfPlanets: (cacheResponse?.bodies?.length ?? 0) - numberOfStars,
        isExplored
      })
    }

    const navRoute = {
      currentSystem,
      destination: route?.[route.length - 1] ?? [],
      jumpsToDestination,
      route,
      inSystemOnRoute
    }

    return navRoute
  }

  getHandlers () {
    return {
      getNavRoute: (args) => this.getNavRoute(args)
    }
  }
}

module.exports = NavRoute
