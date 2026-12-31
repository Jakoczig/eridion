const {
  MEGASHIPS,
  SPACE_STATIONS,
  SURFACE_PORTS,
  PLANETARY_OUTPOSTS,
  SETTLEMENTS,
  PLANETARY_BASES
} = require('../../shared/consts')

const USE_ICONS_FOR_PLANETS = false
const SHOW_LABELS = true
const NORMALIZE_VIEWBOX_WIDTH = true
const MIN_VIEWBOX_WIDTH = 20000

const SOLAR_RADIUS = 696340 // Size of Sol in km

const PARENT_TYPES = ['Star', 'Planet', 'Null']
const OBJECTS_ON_MAP = ['Planet'].concat(SPACE_STATIONS).concat(MEGASHIPS)

// Body identifiers can be longer than a JavaScript number is exact, so they are
// only ever compared as text. Stations have no such identifier and come last.
function compareBodyIds (a, b) {
  const [idA, idB] = [String(a.bodyId), String(b.bodyId)]
  const [isBodyA, isBodyB] = [/^\d+$/.test(idA), /^\d+$/.test(idB)]
  if (!isBodyA || !isBodyB) return isBodyB - isBodyA
  return idA.length - idB.length || (idA < idB ? -1 : idA > idB ? 1 : 0)
}

// The parents a source reports for an object, nearest first. Rings are not on
// the map; anything malformed says nothing.
function getUsableParents (parents) {
  if (!Array.isArray(parents)) return []
  return parents.flatMap(parent => {
    const type = PARENT_TYPES.find(type => Number.isSafeInteger(parent?.[type]) || (typeof parent?.[type] === 'string' && parent[type] !== ''))
    return type ? [{ [type]: parent[type] }] : []
  })
}

function escapeRegExp (text) {
  return text.replace(/[[\]{}()*+?.,\-\\^$|#\s]/g, '\\$&')
}

class SystemMap {
  // Each object on the map, and the star, body or group it is shown with
  #hosts = new Map()

  constructor (system) {
    this.detail = system
    let { name = '', bodies: _bodies, stations } = this.detail
    this.name = this.getSystemObjectName(name)

    stations = this.#getUsableStations(stations)

    // On the map, we draw a system view for each Star in a system, as that's
    // a great way to organise the information to make it easy to read.
    //
    // However, for this to work we need to to treat "Stars" that are more like
    // Planets (e.g. Class Y Brown Dawrf Stars or Class T Tauri Stars) that 
    // orbit other stars as if they were regular planets.
    //
    // We use our own classification system (stored in ._type) for the purpose
    // of deciding how we want to treat them for the purposes of the system map
    let bodies = this.#findStarsOrbitingOtherStarsLikePlanets(this.#addUnscannedParents(_bodies || [], stations))

    // Squash duplicate entries (e.g. Rhea system, where Rhea 4 is now Forsyth),
    // or you end up with two planets with different names and the same body id
    // on the map
    bodies = this.#getUniqueObjectsByProperty(bodies, 'bodyId')

    // Filter out megaships that are designated as rescue ships, they are almost
    // always out of date and clutter the map
    stations = stations.filter(body => !body.name.toLowerCase().startsWith("rescue ship - "))

    this.stars = bodies.filter(body => body?._type === 'Star')
    this.planets = bodies.filter(body => body?._type === 'Planet')
    this.spaceStations = stations.filter(station => SPACE_STATIONS.includes(station.type))
    this.planetaryPorts = stations.filter(station => SURFACE_PORTS.includes(station.type))
    this.planetaryOutposts = stations.filter(station => PLANETARY_OUTPOSTS.includes(station.type))
    this.settlements = stations.filter(station => SETTLEMENTS.includes(station.type))
    this.megaships = stations.filter(station => MEGASHIPS.includes(station.type))
    this.objectsInSystem = bodies.concat(stations).sort(compareBodyIds)

    this.init()
  }

  // Only a station's name and type are needed to show it. Everything else is
  // optional and may be missing or malformed; a distance that is not a number
  // is unknown.
  #getUsableStations (stations) {
    if (!Array.isArray(stations)) return []
    const usableStations = stations
      .filter(station => [station?.name, station?.type].every(value => typeof value === 'string' && value !== ''))
      .map(station => {
        const parents = getUsableParents(station.parents)
        return {
          ...station,
          distanceToArrival: Number.isFinite(station.distanceToArrival) ? station.distanceToArrival : null,
          parents: parents.length > 0 ? parents : undefined
        }
      })
    return [...new Map(usableStations.map(station => [String(station.id ?? station.id64 ?? station.name), station])).values()]
  }

  // A body can be scanned before the star or planet it orbits, which is then
  // only a number among the parents of the body. Add each of these as a body
  // that is not scanned: nothing is known of it but its type and, from the same
  // list, its own parents. Once it is scanned it is among the bodies.
  #addUnscannedParents (_bodies, stations) {
    const bodies = _bodies.map(body => ({
      ...body,
      // This shouldn't be the case, but for some reason the main star in some
      // systems in the Formidine Rift have a null Body ID in EDSM (SPOOKY!)
      // None of the logic in this class will work if we don't patch this.
      bodyId: body.type === 'Star' && body.bodyId === null ? 0 : body.bodyId,
      parents: getUsableParents(body.parents)
    }))
    const scanned = new Set(bodies.map(body => String(body.bodyId)))
    const unscanned = new Map()
    for (const { isMainStar, parents = [] } of bodies.concat(stations)) {
      // The Mizar and Castor systems list a parent of the main star that does
      // not exist.
      if (isMainStar === true) continue
      parents.forEach((parent, i) => {
        const [type, bodyId] = Object.entries(parent)[0]
        const id = String(bodyId)
        if (type === 'Null' || scanned.has(id)) return
        const itsParents = parents.slice(i + 1)
        if (unscanned.get(id)?.parents.length >= itsParents.length) return
        unscanned.set(id, {
          bodyId,
          id64: `unscanned-${id}`,
          name: `Unscanned ${type === 'Star' ? 'star' : 'body'} ${id}`,
          type,
          parents: itsParents,
          unresolved: true
        })
      })
    }
    return bodies.concat([...unscanned.values()])
  }

  // The services of a station. A source may not report them at all: that is
  // unknown (undefined), not an empty list, which would say it has none.
  #setStationServices (station) {
    const known = Array.isArray(station.otherServices)
    const reported = known ? station.otherServices.filter(service => typeof service === 'string') : []
    const shipServices = ['Repair', 'Refuel', 'Restock', 'Tuning'].filter(service => reported.includes(service))
    if (station.haveShipyard) shipServices.push('Shipyard')
    if (station.haveOutfitting) shipServices.push('Outfitting')
    const otherServices = [...new Set([...(station.haveMarket ? ['Market'] : []), ...reported])].filter(service => !shipServices.includes(service))
    station._shipServices = known || shipServices.length > 0 ? shipServices.sort() : undefined
    station._otherServices = known || otherServices.length > 0 ? otherServices.sort() : undefined
  }

  #getUniqueObjectsByProperty(arrayOfSystemObjects, key) {
    const systemObjectsBy64BitId = {}

    // The EDSM API sometimes returns data for multiple planets in a system
    // with the same body ID, this is likely if a planet has changed over time
    // (e.g. if it has been renamed or made a landable planet in an update).
    //
    // Loop through all objects and assign them a timestamp based on discovered date
    // TODO In future may expand this to use other properties for different types
    // of objects (e.g. stations/ships with the most recent dates).
    //
    // The primary purpose of this is to de-dupe duplicate planets from EDSM
    // by only using the most recent data for an object, but the intention is to
    // expand this to merge in data from ship scans and Full Spectrum Scans 
    // performed by players locally and display a unified view in the UI.
    arrayOfSystemObjects.forEach(systemObject => {
      const systemObjectWithTimestamp = JSON.parse(JSON.stringify(systemObject))
      systemObjectWithTimestamp.timestamp = systemObject?.discovery?.date

      // This should never happen
      if (!systemObjectWithTimestamp.hasOwnProperty('id64'))
        return console.log('#getUniqueObjectsByProperty error - systemObject does not have id64 property', systemObject)

      if (systemObjectsBy64BitId[systemObjectWithTimestamp.id64]) {
        // If this item is newer, replace it with the one we already have
        if (Date.parse(systemObjectWithTimestamp.timestamp) > Date.parse(systemObjectsBy64BitId[systemObjectWithTimestamp.id64]?.discovery?.date)) {
          systemObjectsBy64BitId[systemObjectWithTimestamp.id64] = systemObjectWithTimestamp
        }
      } else {
        systemObjectsBy64BitId[systemObjectWithTimestamp.id64] = systemObjectWithTimestamp
      }
    })

    const prunedArrayOfSystemObjects = [
      ...Object.keys(systemObjectsBy64BitId).map(id64 => systemObjectsBy64BitId[id64])
    ]

    return [...new Map(prunedArrayOfSystemObjects.map(item => [String(item[key] ?? item.id64), item])).values()]
  }

  #findStarsOrbitingOtherStarsLikePlanets (_bodies) {
    const bodies = JSON.parse(JSON.stringify(_bodies))

    const starsOrbitingStarsLikePlanets = []

    bodies.forEach((body, i) => {
      body._type = body.type

      // Only applies to stars
      if (body.type !== 'Star') return

      // Never applies to main stars (the Mizar or Castor systems are listed as
      // having a parent object that doesn't actually exist, this check catches
      // that exception).
      if (body.isMainStar === true) return

      // If Star doesn't have any non-null parent objects (i.e. it's not 
      // orbiting a planet or star) then we still treat it as one of the
      // "main stars" and don't reclassify it as a Planet for the system map
      if (this.#getNearestNotNullParent(body) === null) return

      // Change each _type from 'Star' to 'Planet')
      body._type = 'Planet'

      // Add a standard radius property (based on it's Solar radius)
      // This property is required to be able to draw the body on a map
      if (Number.isFinite(body.solarRadius)) body.radius = body.solarRadius * SOLAR_RADIUS

      // Save the ID of this Body for the loop below...
      starsOrbitingStarsLikePlanets.push(body.bodyId)
    })

    // Update the 'parent' reference to each object orbiting 'star' from
    // orbiting a 'Star' to a 'Planet' so it's plotted correctly.
    bodies.forEach((body, i) => {
      (body?.parents ?? []).forEach((parent, i) => {
        const [k, v] = Object.entries(parent)[0]
        if (starsOrbitingStarsLikePlanets.includes(v)) {
          body.parents[i] = { Planet: v }
        }
      })
    })
    
    return bodies
  }

  #getNearestNotNullParent(body) {
    let nonNullParent = null
    ;(body?.parents || []).every(parent => {
      const [k, v] = Object.entries(parent)[0]
      if (k !== 'Null') {
        nonNullParent = v
        return false
      }
      return true
    })
    return nonNullParent
  }

  init () {
    for (const systemObject of this.objectsInSystem) {
      if (!systemObject._type) systemObject._type = systemObject.type
      
      systemObject.name = this.getSystemObjectName(systemObject.name)
      systemObject.label = systemObject.unresolved
        ? systemObject.name.replace(/^Unscanned s/, 'S').replace(/^Unscanned b/, 'B')
        : this.getSystemObjectLabelFromSystemObject(systemObject)

      if (SPACE_STATIONS.concat(PLANETARY_BASES).concat(MEGASHIPS).includes(systemObject.type)) {
        systemObject.radius = 1000
        this.#setStationServices(systemObject)
      }
    }

    const stationsWithoutOrbit = this.#findHosts()

    // Calculate position to draw items on map
    let maxViewBoxWidth = MIN_VIEWBOX_WIDTH
    this.stars.forEach(star => {
      this.plotObjectsAroundStar(star)
      if (star._viewBox[2] > maxViewBoxWidth) maxViewBoxWidth = star._viewBox[2]
    })

    if (NORMALIZE_VIEWBOX_WIDTH) {
      this.stars.forEach(star => {
        star._viewBox[2] = maxViewBoxWidth
      })
    }

    if (stationsWithoutOrbit.length > 0) this.stars.push(this.#getStationsGroup(stationsWithoutOrbit, maxViewBoxWidth))
  }

  // Find what each object orbits: the nearest star or planet among its parents,
  // or else its nearest barycentre. Only what a source states counts. Being as
  // far from the arrival point as a planet does not make a station orbit it.
  //
  // Returns the stations of which no source says where they are.
  #findHosts () {
    const bodies = this.stars.concat(this.planets)
    const bodiesById = new Map(bodies.map(body => [String(body.bodyId), body]))
    const stationsWithoutOrbit = []
    const withoutBody = []

    for (const systemObject of this.objectsInSystem) {
      if (systemObject._type === 'Star') continue
      const parentId = this.#getNearestNotNullParent(systemObject)
      const host = parentId === null
        ? bodies.find(body => body.id != null && body.id === systemObject.body?.id)
        : bodiesById.get(String(parentId))

      if (PLANETARY_BASES.includes(systemObject._type)) {
        if (host) {
          host._planetaryBases = [...(host._planetaryBases ?? []), systemObject]
        } else {
          stationsWithoutOrbit.push(systemObject)
        }
      } else if (host) {
        this.#hosts.set(systemObject, host)
      } else if (systemObject._type === 'Planet' || systemObject.parents) {
        withoutBody.push(systemObject)
      } else if (OBJECTS_ON_MAP.includes(systemObject._type)) {
        stationsWithoutOrbit.push(systemObject)
      }
    }

    // Parents that lead back to the object itself can't be right
    const inLoop = this.objectsInSystem.filter(systemObject => {
      const visited = new Set()
      let host = this.#hosts.get(systemObject)
      while (host && host !== systemObject && !visited.has(host)) {
        visited.add(host)
        host = this.#hosts.get(host)
      }
      return host === systemObject
    })

    // There can be multiple 'Null' objects around which planets orbit. Each is
    // a group of its own, which knows the barycentres it orbits itself.
    const barycentres = new Map()
    const withoutOrbit = [...inLoop]
    for (const systemObject of withoutBody) {
      const [barycentre, ...itsParents] = systemObject.parents ?? []
      if (!barycentre) {
        withoutOrbit.push(systemObject)
        continue
      }
      const id = String(barycentre.Null)
      if (!barycentres.has(id)) barycentres.set(id, { id: `barycentre-${id}`, bodyId: barycentre.Null, type: 'Null', _type: 'Null', parents: [] })
      const group = barycentres.get(id)
      if (itsParents.length > group.parents.length) group.parents = itsParents
      this.#hosts.set(systemObject, group)
    }
    const groups = [...barycentres.values()].sort(compareBodyIds)
    for (const group of groups) {
      const orbits = group.parents[0]?.Null
      const isOnlyGroup = groups.length === 1 && withoutOrbit.length === 0 && orbits === undefined
      group.name = isOnlyGroup ? 'Additional Objects' : `Barycentre ${group.bodyId}`
      group.description = orbits === undefined ? 'Objects not directly orbiting a star' : `Orbits barycentre ${orbits}`
      if (!isOnlyGroup) group.label = orbits === undefined ? group.name : `${group.name}, orbits barycentre ${orbits}`
    }

    // This object contains everything of which no source says what it orbits. It
    // is always there, also without children.
    const additionalObjects = {
      bodyId: 0,
      name: 'Additional Objects',
      label: 'Parent body not known',
      description: 'Parent body not known',
      type: 'Null',
      _type: 'Null',
      nonspatial: true
    }
    for (const systemObject of withoutOrbit) this.#hosts.set(systemObject, additionalObjects)

    this.stars.push(...groups, additionalObjects)
    return stationsWithoutOrbit
  }

  // Stations of which only the system is known are listed next to each other
  // below the bodies, at the same scale. Their places have no meaning.
  #getStationsGroup (stations, width) {
    const R = 800
    const COLUMN_WIDTH = 5600 // Room for the icon and the label next to it
    const ROW_HEIGHT = 2200
    const columns = Math.max(1, Math.floor(width / COLUMN_WIDTH))
    const orbital = stations.filter(station => OBJECTS_ON_MAP.includes(station._type))
    orbital.forEach((station, i) => {
      station._children = []
      station._r = R
      station._x = R + 200 + (i % columns) * COLUMN_WIDTH
      station._y = Math.floor(i / columns) * ROW_HEIGHT
      station.orbitsStar = false
    })
    return {
      id: 'stations',
      name: 'Stations',
      label: 'Stations, orbit not known',
      description: 'Orbit not known',
      type: 'Null',
      _type: 'Null',
      nonspatial: true,
      _children: orbital,
      _planetaryBases: stations.filter(station => !OBJECTS_ON_MAP.includes(station._type)),
      _maxObjectsInOrbit: 0,
      _viewBox: [0, -ROW_HEIGHT / 2, width, Math.ceil(orbital.length / columns) * ROW_HEIGHT]
    }
  }

  plotObjectsAroundStar (star) {
    // If USE_ICONS_FOR_PLANETS is set, use alternate metrics
    const MIN_R = USE_ICONS_FOR_PLANETS ? 800 : 800
    const MAX_R = USE_ICONS_FOR_PLANETS ? 800 : 2000
    const SUB_MIN_R = USE_ICONS_FOR_PLANETS ? 800 : 800
    const SUB_MAX_R = USE_ICONS_FOR_PLANETS ? 800 : 2000
    const R_DIVIDER = USE_ICONS_FOR_PLANETS ? 1 : 10
    const X_SPACING = USE_ICONS_FOR_PLANETS ? 1 : 600
    const Y_SPACING = USE_ICONS_FOR_PLANETS ? 1 : 600
    const MIN_LABEL_X_SPACING = SHOW_LABELS ? 5000 : 0
    const RING_X_SPACING_FACTOR = 0.8
    const Y_LABEL_OFFSET = SHOW_LABELS ? 800 : 0

    star._xMax = 0
    star._yMax = 0
    star._xOffset = 0
    star._yOffset = 0

    // let previousItemInOrbit = null
    // Get each objects directly orbiting star
    star._children = this.getChildren(star, true).map((itemInOrbit, i) => {
      // Ensure planets are always drawn slightly larger than their moons
      const MAIN_PLANET_MIN_R = MIN_R

      itemInOrbit._children = this.getChildren(itemInOrbit, false)

      itemInOrbit._r = (itemInOrbit.radius || 0) / R_DIVIDER
      if (itemInOrbit._r < MAIN_PLANET_MIN_R) itemInOrbit._r = MAIN_PLANET_MIN_R
      if (itemInOrbit._r > MAX_R) itemInOrbit._r = MAX_R

      // Set attribute on smaller planets so we can select a different setting
      // on front end that will render them better
      if (itemInOrbit._r <= MAIN_PLANET_MIN_R) itemInOrbit._small = true

      itemInOrbit._y = 0
      itemInOrbit.orbitsStar = true

      // If this item (or the previous object) has rings, account for that
      // by makign sure there is more horizontal space between objects so that
      // the rings won't overlap when drawn.
      const itemXSpacing = (itemInOrbit.rings && !USE_ICONS_FOR_PLANETS) ? itemInOrbit._r / RING_X_SPACING_FACTOR : X_SPACING
      itemInOrbit._x = star._xMax + itemXSpacing + itemInOrbit._r

      const newYmax = itemInOrbit._r + X_SPACING
      if (newYmax > star._yOffset) star._yOffset = newYmax

      // If object has children,
      let newXmax = (itemInOrbit.rings) ? itemInOrbit._x + itemInOrbit._r + itemXSpacing : itemInOrbit._x + itemInOrbit._r
      if (itemInOrbit._children.length > 0 && (newXmax - star._xMax) < MIN_LABEL_X_SPACING) newXmax = star._xMax + MIN_LABEL_X_SPACING
      if (newXmax > star._xMax) star._xMax = newXmax

      // Initialize Y max with planet radius
      itemInOrbit._yMax = itemInOrbit._r + (Y_SPACING / 2)

      // Get every object that directly or indirectly orbits this item
      itemInOrbit._children
        //.sort((a, b) => (a.distanceToArrival - b.distanceToArrival))
        .sort(compareBodyIds)
        .map(subItemInOrbit => {
          subItemInOrbit._r = (subItemInOrbit.radius || 0) / R_DIVIDER
          if (subItemInOrbit._r < SUB_MIN_R) subItemInOrbit._r = SUB_MIN_R
          if (subItemInOrbit._r > SUB_MAX_R) subItemInOrbit._r = SUB_MAX_R

          // Set attribute on smaller planets so we can select a different setting
          // on front end that will render them better
          if (subItemInOrbit._r <= SUB_MIN_R) subItemInOrbit._small = true

          // Use parent X co-ords to plot on same vertical plane as parent
          subItemInOrbit._x = itemInOrbit._x

          // Use radius of current object to calclulate cumulative Y pos
          subItemInOrbit._y = itemInOrbit._yMax + subItemInOrbit._r + Y_SPACING

          // New Y max is  previous Y max plus current object radius plus spacing
          itemInOrbit._yMax = subItemInOrbit._y + subItemInOrbit._r

          subItemInOrbit.orbitsStar = false

          return subItemInOrbit
        })

      if (itemInOrbit._yMax > star._yMax) star._yMax = itemInOrbit._yMax

      // previousItemInOrbit = itemInOrbit
      return itemInOrbit
    })
    // Used by UI
    // TODO Add number of stations orbiting star and outposts on surfaces
    star.numberOfPlanets = star._children
      .flatMap(child => [child, ...child._children])
      .filter(x => x._type === 'Planet' && !x.unresolved).length

    // If last item had rings, add padding to avoid clipping them on the edge
    // star._xMax += previousItemInOrbit?.rings ? previousItemInOrbit._r / RING_X_SPACING_FACTOR : X_SPACING
    star._xMax += X_SPACING
    star._yMax += Y_SPACING

    // This will be used to track the maxium number number of objects orbiting
    // it that any planet in the system has. This is useful for knowing how
    // to constrain the height (or not) when drawning maps.
    star._maxObjectsInOrbit = 0
    star._children.forEach(objectInOrbit => {
      if (objectInOrbit._children.length > star._maxObjectsInOrbit) { star._maxObjectsInOrbit = objectInOrbit._children.length }
    })

    star._yOffset += Y_LABEL_OFFSET
    star._viewBox = [
      0,
      parseInt(`-${star._yOffset}`),
      star._xMax + star._xOffset + 1500,
      star._yMax + star._yOffset
    ]
    return star
  }

  getBodyById (bodyId) {
    return this?.objectsInSystem?.filter(body => body.bodyId === bodyId)
  }

  // The objects on the map that orbit a star, body or barycentre, either only
  // directly or at any depth
  getChildren (targetBody, immediateChildren = true) {
    const orbits = (systemObject) => {
      const host = this.#hosts.get(systemObject)
      return host !== undefined && (host === targetBody || (!immediateChildren && orbits(host)))
    }
    return this.objectsInSystem.filter(orbits)
  }

  // For planets, don't include the system name in the (informal) label to save
  // screen space, but do include still include it in things like station names.
  // e.g "Colonia 5" is fine with the label "5" in the system map, but the name
  // "Colonia Outpost" should not be truncated to "Outpost".
  getSystemObjectLabelFromSystemObject (systemObject) {
    if (systemObject._type && systemObject._type === 'Planet') {
      return systemObject.name
        // Next line is special case handling for renamed systems in Witch Head
        // Sector, it needs to be ahead of the line that strips the name as
        // some systems in Witch Head have bodies that start with name name of
        // the star as well but some don't (messy!)
        .replace(/Witch Head Sector ([A-z0-9\-]+) ([A-z0-9\-]+) /i, '')
        .replace(new RegExp(`^${escapeRegExp(this.name)} `, 'i'), '')
        .trim()
    } else if (systemObject._type && systemObject._type === 'Star') {
      let systemObjectLabel = systemObject.name || ''
      // If the label contains 'Witch Head Sector' but does not start with it
      // then it is a renamed system and the Witch Head Sector bit is stripped
      if (systemObjectLabel.match(/Witch Head Sector/i) && !systemObjectLabel.match(/^Witch Head Sector/i)) {
       systemObjectLabel = systemObjectLabel.replace(/ Witch Head Sector ([A-z0-9\-]+) ([A-z0-9\-]+)/i, '').trim()
      }
      return systemObjectLabel
    } else {
      return systemObject.name
    }
  }

  getSystemObjectName (systemObjectName) {
    // If the name contains 'Witch Head Sector' but does not start with it
    // then it is a renamed system and the Witch Head Sector bit is stripped
    if (systemObjectName.match(/Witch Head Sector/i) && !systemObjectName.match(/^Witch Head Sector/i)) {
     return systemObjectName.replace(/ Witch Head Sector ([A-z0-9\-]+) ([A-z0-9\-]+)/i, '').trim()
    }
    return systemObjectName
  }
}

module.exports = SystemMap
