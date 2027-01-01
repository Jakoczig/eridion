import materialCatalog from '../../service/data/edcd/fdevids/material.json'
import materialUses from '../../service/data/material-uses.json'
import engineerCatalog from '../../service/data/engineers.json'
import blueprintCatalog from '../../service/data/edcd/coriolis/blueprints.json'
import traders from '../../service/data/material-traders.json'
import sources from '../../service/data/material-sources.json'
import prerequisites from '../../service/data/engineer-prerequisites.json'
import unlockStations from '../../service/data/engineer-unlock-stations.json'

const grades = ['', 'Very Common', 'Common', 'Standard', 'Rare', 'Very Rare']
// Game update 4.5 removed the Kill Warrant Scanner. A recorded one keeps its
// name and engineering on the ship pages; no blueprint offers it any more.
const retiredModules = new Set(['Kill warrant scanner', 'KWS'])
const normalize = value => value?.trim().toLowerCase()
const byName = (a, b) => a.name.localeCompare(b.name)

function materials (snapshot) {
  const counts = new Map((snapshot?.items ?? []).map(item => [normalize(item.name), item.count]))
  const uses = new Map(Object.values(materialUses).map(entry => [normalize(entry.symbol), entry.blueprints]))
  return Object.values(materialCatalog).map(item => ({
    symbol: item.symbol,
    name: item.name,
    type: item.category === 'None' ? 'Xeno' : item.type,
    category: item.category === 'None' ? item.type : item.type === 'Raw' ? 'Category ' + item.category : item.category,
    grade: item.rarity,
    rarity: grades[item.rarity],
    count: counts.get(normalize(item.symbol)) ?? (snapshot?.state === 'known' && !snapshot.truncated ? 0 : null),
    maxCount: grades[item.rarity] ? 350 - 50 * item.rarity : null,
    blueprints: uses.get(normalize(item.symbol)) ?? []
  })).sort(byName)
}

// 12 December (final round): engineers are matched by the game's
// EngineerID, by name otherwise. Without a full roster from the game an
// engineer it did not mention is 'Not reported', never Locked; with one, an
// engineer missing from it is unknown to the commander ('Unknown', Locked).
function engineers (data) {
  const rows = Array.isArray(data) ? data : (data?.engineers ?? [])
  const reported = Array.isArray(data) || data?.reported === true
  const byID = new Map(rows.filter(item => item.id).map(item => [String(item.id), item]))
  const named = new Map(rows.map(item => [normalize(item.name), item]))
  return engineerCatalog.map(item => {
    const observed = byID.get(String(item.id)) ?? named.get(normalize(item.name))
    const status = observed?.progress || (reported && !observed ? 'Unknown' : 'Not reported')
    return {
      id: item.id,
      name: item.name,
      description: item.description,
      system: { address: item.systemAddress, name: item.systemName, position: item.systemPosition },
      marketId: item.marketId,
      progress: { status, rank: observed?.rank ?? 0, rankProgress: observed?.rankProgress ?? 0 },
      unlockRequirements: item.unlockRequirements ?? []
    }
  }).sort(byName)
}

const moduleTypes = blueprintCatalog.map(item => Object.entries(item.moduleTypes).map(([type, pattern]) => [type, new RegExp(pattern)]))
const typeOf = (types, symbol) => types.find(([, pattern]) => pattern.test(symbol))?.[0]
const words = value => ' ' + (value ?? '').toLowerCase() + ' '
// Where a module goes: on a hardpoint or utility mount, or inside the ship.
const mount = symbol => /(?:^|\^)(hpt|int)_/.exec(symbol)?.[1]

// Whether a blueprint fits a fitted module: the type of the module, false, or
// null when that is not known. The symbol decides. A name alone does not: an
// interdictor is a 'Frame Shift Drive Interdictor'. But a module that is new to
// the catalogue, or named like one the blueprint is for, is not refused, unless
// it goes elsewhere: the 'FSD Destabiliser Mine Launcher' is no drive.
function fit (blueprint, types, module) {
  const symbol = normalize(module.symbol) ?? ''
  const type = typeOf(types, symbol)
  if (type) return type
  if (moduleTypes.some(other => typeOf(other, symbol)) || symbol.includes('guardian')) return false
  if (mount(symbol) && !types.some(([, pattern]) => mount(pattern.source) === mount(symbol))) return false
  return module.class == null || blueprint.modulename.some(name => words(module.name).includes(words(name))) ? null : false
}

function blueprints (snapshot) {
  const inventory = new Map(materials(snapshot.materials).map(item => [normalize(item.name), item]))
  const people = new Map(engineers({ engineers: snapshot.engineers, reported: snapshot.engineersReported }).map(item => [normalize(item.name), item]))
  return blueprintCatalog.map((blueprint, index) => {
    const [module, upgrade] = blueprint.symbol.split('_')
    const providers = {}
    for (const [name, value] of Object.entries(blueprint.engineers)) {
      const person = people.get(normalize(name))
      if (person) providers[name] = { ...value, system: person.system.name, location: person.system.position, rank: person.progress.rank, progress: person.progress.status }
    }
    const fitted = {}
    for (const item of Object.values(snapshot.ship.modules)) fitted[item.slot] = { module: item.name || item.symbol, type: fit(blueprint, moduleTypes[index], item) }
    return {
      symbol: blueprint.symbol,
      name: (upgrade + ' ' + module).replace(/([a-z])([A-Z])/g, '$1 $2').replace('Misc', 'Utility').trim(),
      originalName: blueprint.name,
      grades: Object.entries(blueprint.grades).map(([grade, value]) => ({
        grade: Number(grade),
        features: value.features,
        components: Object.entries(value.components).map(([name, cost]) => ({ ...(inventory.get(normalize(name)) ?? { name }), cost }))
      })),
      modules: blueprint.modulename.filter(name => !retiredModules.has(name)),
      appliedToModules: Object.values(snapshot.ship.modules).filter(item => item.engineering?.symbol === blueprint.symbol),
      // The modules say something only about the ship they were read from.
      fitted,
      fittedShip: snapshot.shipId,
      engineers: providers
    }
  }).sort(byName)
}

const flatSources = Object.fromEntries(Object.entries(sources).flatMap(([key, value]) => {
  if (key === '_comment' || key === '_schema') return []
  if (value && typeof value === 'object' && !value.sources) return Object.entries(value)
  return [[key, value]]
}))

export const engineeringContracts = {
  getMaterials: materials,
  getEngineers: engineers,
  getBlueprints: blueprints,
  getMaterialTraders: () => traders,
  getMaterialSources: () => flatSources,
  getEngineerPrerequisites: () => prerequisites,
  getEngineerUnlockStations: () => unlockStations
}
