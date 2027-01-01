/**
 * Engineering calculation utilities.
 *
 * - aggregateMaterialRequirements  — total materials needed across a wishlist
 * - calculateTradeSuggestions      — greedy multi-source trade algorithm
 * - getTradeRatio                  — offer/receive ratio for a single trade
 * - getTradeType                   — classify the trade direction/kind
 *
 * Ported from EDOMH HorizonsTradeSuggestion.calculateTradeFactor() with the
 * key difference that calculateTradeSuggestions() uses a greedy algorithm
 * that can combine multiple partial source materials to cover a single
 * shortfall (EDOMH only allows a single source material per suggestion).
 */

// ---------------------------------------------------------------------------
// Trade constants
// ---------------------------------------------------------------------------

export const TradeType = Object.freeze({
  DOWNTRADE: 'DOWNTRADE',       // same category, higher grade → lower grade (best deal: 1 : 3^n)
  UPTRADE: 'UPTRADE',           // same category, lower grade  → higher grade (worst deal: 6^n : 1)
  CROSS_DOWNTRADE: 'CROSS_DOWNTRADE',  // cross-category, higher or same grade → lower grade
  CROSS_UPTRADE: 'CROSS_UPTRADE',      // cross-category, lower grade → higher grade
  IMPOSSIBLE: 'IMPOSSIBLE'             // different broad type (Raw/Encoded/Manufactured)
})

// Preference order for trade sorting — lower is better
// CROSS_UPTRADE is worst (6^(n+1):1, e.g. 36:1 for n=1) vs plain UPTRADE (6^n:1, e.g. 6:1 for n=1)
const TRADE_PREFERENCE = {
  [TradeType.DOWNTRADE]: 1,
  [TradeType.CROSS_DOWNTRADE]: 2,
  [TradeType.UPTRADE]: 3,
  [TradeType.CROSS_UPTRADE]: 4
}

// ---------------------------------------------------------------------------
// Trade ratio helpers
// ---------------------------------------------------------------------------

/**
 * Classify the trade kind from `from` material to `to` material.
 *
 * The material's `type` field  (e.g. 'Raw' / 'Encoded' / 'Manufactured')
 * is the broad class; `category` is the sub-category element group.
 *
 * @param {{ type: string, category: string, grade: number }} from
 * @param {{ type: string, category: string, grade: number }} to
 * @returns {string} A TradeType value
 */
export function getTradeType (from, to) {
  // Normalise for case-insensitive comparison
  const fromType = (from.type ?? '').toLowerCase()
  const toType = (to.type ?? '').toLowerCase()
  if (fromType !== toType) return TradeType.IMPOSSIBLE

  const sameCategory = (from.category ?? '') === (to.category ?? '')
  const gradeDiff = from.grade - to.grade  // positive = downgrading (from is higher)

  if (sameCategory) {
    return gradeDiff >= 0 ? TradeType.DOWNTRADE : TradeType.UPTRADE
  } else {
    return gradeDiff >= 0 ? TradeType.CROSS_DOWNTRADE : TradeType.CROSS_UPTRADE
  }
}

/**
 * Calculate the trade ratio (offer, receive) when trading `from` for `to`.
 *
 * Returns `{ offer: number, receive: number }` — i.e. you give `offer` units
 * of `from` and receive `receive` units of `to`.
 *
 * Returns `null` if the trade is IMPOSSIBLE (different broad type).
 *
 * @param {{ type: string, category: string, grade: number }} from
 * @param {{ type: string, category: string, grade: number }} to
 * @returns {{ offer: number, receive: number }|null}
 */
export function getTradeRatio (from, to) {
  const tradeType = getTradeType(from, to)
  if (tradeType === TradeType.IMPOSSIBLE) return null

  const n = Math.abs(from.grade - to.grade)
  const gradeDiff = from.grade - to.grade  // positive = downgrading

  if (tradeType === TradeType.DOWNTRADE) {
    if (n === 0) return { offer: 1, receive: 1 }
    return { offer: 1, receive: Math.pow(3, n) }
  }

  if (tradeType === TradeType.UPTRADE) {
    return { offer: Math.pow(6, n), receive: 1 }
  }

  if (tradeType === TradeType.CROSS_DOWNTRADE) {
    if (n === 0) return { offer: 6, receive: 1 }
    return { offer: 2, receive: Math.pow(3, n - 1) }
  }

  // CROSS_UPTRADE
  // gradeDiff is negative here so n = |diff|
  return { offer: Math.pow(6, n + 1), receive: 1 }
}

// ---------------------------------------------------------------------------
// Aggregate material requirements
// ---------------------------------------------------------------------------

/**
 * Aggregate total material requirements across all wishlist items.
 *
 * @param {Array}  wishlist       — wishlist items (type 'engineering' only for now)
 * @param {Array}  blueprints     — result of getBlueprints() service call
 * @param {Array}  materials      — result of getMaterials() service call
 * @returns {Array} Per-material objects: { symbol, name, type, category, grade,
 *                  required, owned, shortfall, maxCount }
 */
export function aggregateMaterialRequirements (wishlist, blueprints, materials) {
  // Build a required-count map from all wishlist items
  const requiredMap = {}  // symbol → count

  for (const item of wishlist) {
    if (item.type !== 'engineering') continue

    const blueprint = blueprints.find(
      b => b.symbol.toLowerCase() === item.blueprintSymbol.toLowerCase()
    )
    if (!blueprint) continue

    const gradeEntry = blueprint.grades.find(g => g.grade === item.grade)
    if (!gradeEntry) continue

    const qty = item.quantity ?? 1
    for (const component of gradeEntry.components) {
      const sym = component.symbol ?? component.name.toLowerCase().replace(/\s+/g, '')
      requiredMap[sym] = (requiredMap[sym] ?? 0) + component.cost * qty
    }
  }

  // Build the full result list — only include materials that are required
  const result = []
  for (const [symbol, required] of Object.entries(requiredMap)) {
    const material = materials.find(
      m => m.symbol.toLowerCase() === symbol.toLowerCase()
    )
    if (!material) continue

    const owned = material.count ?? 0
    result.push({
      symbol: material.symbol,
      name: material.name,
      type: material.type,
      category: material.category,
      grade: material.grade,
      maxCount: material.maxCount,
      required,
      owned,
      shortfall: Math.max(0, required - owned)
    })
  }

  // Sort: shortfall first, then by grade descending (hardest to get first)
  result.sort((a, b) => {
    if (b.shortfall !== a.shortfall) return b.shortfall - a.shortfall
    return b.grade - a.grade
  })

  return result
}

// ---------------------------------------------------------------------------
// Trade suggestion calculation
// ---------------------------------------------------------------------------

/**
 * Greedy algorithm that attempts to cover a material shortfall by combining
 * multiple source materials (unlike EDOMH which only uses a single source).
 *
 * @param {{ symbol: string, type: string, category: string, grade: number }} targetMaterial
 * @param {number}  shortfall   — units of targetMaterial still needed
 * @param {Array}   allMaterials — full getMaterials() result
 * @param {Object}  shortfallMap — map of symbol → { required } from aggregateMaterialRequirements()
 *                                 used to protect reserved materials from being traded away
 * @returns {{ trades: Array, fullyResolved: boolean, stillNeeded: number }}
 */
export function calculateTradeSuggestions (targetMaterial, shortfall, allMaterials, shortfallMap) {
  const contributors = []

  for (const material of allMaterials) {
    if (material.symbol === targetMaterial.symbol) continue

    // Guardian / Thargoid / Xeno materials cannot be traded
    const typeLower = (material.type ?? '').toLowerCase()
    if (typeLower === 'xeno' || typeLower === 'guardian' || typeLower === 'thargoid') continue

    const ratio = getTradeRatio(material, targetMaterial)
    if (!ratio) continue  // IMPOSSIBLE

    // Only use surplus units — don't trade away what's reserved by other blueprint needs
    const reserved = shortfallMap[material.symbol]?.required ?? 0
    const surplus = Math.max(0, material.count - reserved)
    if (surplus === 0) continue

    const fullBatches = Math.floor(surplus / ratio.offer)
    const maxReceivable = fullBatches * ratio.receive
    if (maxReceivable === 0) continue

    const tradeType = getTradeType(material, targetMaterial)

    contributors.push({
      material,
      surplus,
      ratio,
      maxReceivable,
      tradeType
    })
  }

  // Sort by preference (best trade type first), then by most yield within same type
  contributors.sort((a, b) => {
    const prefDiff = (TRADE_PREFERENCE[a.tradeType] ?? 99) - (TRADE_PREFERENCE[b.tradeType] ?? 99)
    if (prefDiff !== 0) return prefDiff
    return b.maxReceivable - a.maxReceivable
  })

  // Greedy fill
  let remaining = shortfall
  const trades = []

  for (const contributor of contributors) {
    if (remaining <= 0) break

    const wantToReceive = Math.min(remaining, contributor.maxReceivable)
    let batchCount = Math.ceil(wantToReceive / contributor.ratio.receive)
    // Cap at what the surplus actually allows
    batchCount = Math.min(batchCount, Math.floor(contributor.surplus / contributor.ratio.offer))

    const give = batchCount * contributor.ratio.offer
    const receive = batchCount * contributor.ratio.receive
    if (give === 0 || receive === 0) continue

    trades.push({
      from: contributor.material,
      give,
      receive,
      tradeType: contributor.tradeType
    })
    remaining -= receive
  }

  return {
    trades,
    fullyResolved: remaining <= 0,
    stillNeeded: Math.max(0, remaining)
  }
}

// ---------------------------------------------------------------------------
// Global surplus allocation (for Smart Route)
// ---------------------------------------------------------------------------

/**
 * Run trade suggestions for multiple shortfalls while correctly allocating
 * the shared surplus pool — so the same surplus material isn't promised to
 * two different target materials.
 *
 * Processes targets in priority order: highest grade first (most expensive
 * to collect).
 *
 * @param {Array}  allRequirements — full result of aggregateMaterialRequirements() including
 *                                   entries with shortfall === 0 (needed for protected-quantity tracking)
 * @param {Array}  allMaterials    — full getMaterials() result
 * @returns {Array} Only entries from allRequirements where shortfall > 0, each augmented with
 *                  { trades, fullyResolved, stillNeeded }.
 */
export function allocateTradeSuggestions (allRequirements, allMaterials) {
  // Work with a mutable copy of inventory counts
  const mutableInventory = allMaterials.map(m => ({ ...m }))

  // Build shortfallMap from ALL required materials — including those we already have enough of.
  // This prevents their inventory from being offered as trade surplus for other targets.
  const shortfallMap = {}
  for (const r of allRequirements) {
    shortfallMap[r.symbol] = { required: r.required }
  }

  // Only generate trade suggestions for materials we're actually short on
  const shortfalls = allRequirements.filter(r => r.shortfall > 0)

  // Sort by grade descending (highest grade first = hardest to collect gets first pick of surplus)
  const prioritised = [...shortfalls].sort((a, b) => b.grade - a.grade)

  const results = {}

  for (const shortfallEntry of prioritised) {
    const target = mutableInventory.find(
      m => m.symbol.toLowerCase() === shortfallEntry.symbol.toLowerCase()
    )
    if (!target) continue

    const suggestion = calculateTradeSuggestions(
      shortfallEntry,
      shortfallEntry.shortfall,
      mutableInventory,
      shortfallMap
    )

    // Subtract the allocated 'give' quantities from the mutable inventory pool
    for (const trade of suggestion.trades) {
      const src = mutableInventory.find(m => m.symbol === trade.from.symbol)
      if (src) src.count = Math.max(0, src.count - trade.give)
    }

    results[shortfallEntry.symbol] = {
      ...shortfallEntry,
      ...suggestion
    }
  }

  // Return in the original order with suggestions attached (shortfall-only entries)
  return shortfalls.map(s => results[s.symbol] ?? s)
}

// ---------------------------------------------------------------------------
// Per-item shortfall (for WishlistItem status badges)
// ---------------------------------------------------------------------------

/**
 * Count how many distinct materials are short for a single wishlist item.
 * Returns the count of materials where owned < required*quantity, not the
 * total unit deficit (which scales arbitrarily with grade and quantity).
 *
 * @param {object} item       — wishlist item
 * @param {Array}  blueprints — result of getBlueprints()
 * @param {Array}  materials  — result of getMaterials()
 * @returns {number} Count of materials with a shortfall for this item
 */
export function computeItemShortfall (item, blueprints, materials) {
  if (item.type !== 'engineering') return 0
  const blueprint = blueprints.find(
    b => b.symbol.toLowerCase() === (item.blueprintSymbol ?? '').toLowerCase()
  )
  if (!blueprint) return 0
  const gradeEntry = blueprint.grades.find(g => g.grade === item.grade)
  if (!gradeEntry) return 0

  const qty = item.quantity ?? 1
  let shortCount = 0
  for (const component of gradeEntry.components) {
    const sym = component.symbol ?? component.name?.toLowerCase().replace(/\s+/g, '')
    const material = sym
      ? materials.find(m => m.symbol?.toLowerCase() === sym.toLowerCase())
      : null
    const have = material?.count ?? 0
    const need = component.cost * qty
    if (have < need) shortCount++
  }
  return shortCount
}

// ---------------------------------------------------------------------------
// Route planning utilities (Phase 4 — Smart Route)
// ---------------------------------------------------------------------------

/**
 * 3D Euclidean distance between two [x,y,z] positions (Ly).
 */
export function calculateDistance (posA, posB) {
  if (!posA || !posB) return Infinity
  try {
    const dx = posA[0] - posB[0]
    const dy = posA[1] - posB[1]
    const dz = posA[2] - posB[2]
    return Math.sqrt(dx * dx + dy * dy + dz * dz)
  } catch (_) {
    return Infinity
  }
}

/**
 * Find the nearest material trader of the given type to the current position.
 *
 * @param {Array}  traders        — material-traders.json `traders` array
 * @param {string} type           — "Raw" | "Encoded" | "Manufactured"
 * @param {Array}  currentPos     — [x, y, z]
 * @returns {{ name, coords, station, distance }|null}
 */
export function findNearestTrader (traders, type, currentPos) {
  if (!traders?.length || !currentPos) return null

  let best = null
  let bestDist = Infinity

  for (const trader of traders) {
    if ((trader.station?.type ?? '').toLowerCase() !== type.toLowerCase()) continue
    const pos = trader.coords ? [trader.coords.x, trader.coords.y, trader.coords.z] : null
    const dist = calculateDistance(pos, currentPos)
    if (dist < bestDist) {
      bestDist = dist
      best = { ...trader, distance: parseFloat(dist.toFixed(1)) }
    }
  }
  return best
}

/**
 * Nearest-neighbour TSP heuristic.
 *
 * Takes an array of stops (each with a `position` field) and returns them
 * in the order produced by the nearest-neighbour heuristic starting from
 * `startPosition`. Stops without a position are appended at the end in
 * original order.
 *
 * @param {Array} stops          — array of RouteStop objects
 * @param {Array} startPosition  — [x, y, z] of starting point
 * @returns {Array} reordered stops
 */
export function nearestNeighbourSort (stops, startPosition) {
  const located = stops.filter(s => s.system?.position)
  const unlocated = stops.filter(s => !s.system?.position)

  const result = []
  const remaining = [...located]
  let current = startPosition

  while (remaining.length > 0) {
    let bestIdx = 0
    let bestDist = Infinity
    for (let i = 0; i < remaining.length; i++) {
      const dist = calculateDistance(current, remaining[i].system.position)
      if (dist < bestDist) {
        bestDist = dist
        bestIdx = i
      }
    }
    const next = remaining.splice(bestIdx, 1)[0]
    result.push({ ...next, distanceFromPrev: parseFloat(bestDist.toFixed(1)) })
    current = next.system.position
  }

  return [...result, ...unlocated]
}

/**
 * 2-opt TSP improvement pass.
 *
 * Runs a single pass of 2-opt swaps over the sorted stops array and returns
 * the improved order if any swap reduces total distance. Skips stops that
 * have `mustPrecede` constraints (unlock steps that must come before a
 * specific other stop).
 *
 * @param {Array} stops         — ordered RouteStop array (each with system.position)
 * @param {Array} startPosition — [x, y, z] starting point
 * @returns {Array} stops with improved order and updated distanceFromPrev values
 */
export function twoOptImprove (stops, startPosition) {
  // Only work with the stops that have a position (skip activity stops etc.)
  if (stops.length < 4) return stops

  // Build a flat list of candidate stops with positions
  const withPos = stops.map((s, i) => ({ ...s, _origIdx: i, _hasPos: Boolean(s.system?.position) }))

  let improved = true
  let route = [...withPos]

  while (improved) {
    improved = false
    // Standard 2-opt: check whether reversing segment [i..j] reduces total distance.
    // Removes edges (i-1→i) and (j→j+1); reconnects as (i-1→j) and (i→j+1).
    outerLoop:
    for (let i = 1; i < route.length - 1; i++) {
      for (let j = i + 1; j < route.length; j++) {
        if (!route[i]._hasPos || !route[j]._hasPos) continue
        // Skip if constrained by mustPrecede
        if (route[i].mustPrecede || route[j].mustPrecede) continue

        const posIPrev = route[i - 1].system?.position
        const posI = route[i].system.position
        const posJ = route[j].system.position
        const posJNext = j + 1 < route.length ? route[j + 1].system?.position : null

        if (!posIPrev || !posI || !posJ) continue

        // Compare cost of edges being removed vs edges being added after reversal
        const before = calculateDistance(posIPrev, posI) +
                       (posJNext ? calculateDistance(posJ, posJNext) : 0)
        const after = calculateDistance(posIPrev, posJ) +
                      (posJNext ? calculateDistance(posI, posJNext) : 0)

        if (after < before - 0.1) {
          // Reverse the segment [i..j] and restart the pass from the beginning
          const segment = route.slice(i, j + 1).reverse()
          route = [...route.slice(0, i), ...segment, ...route.slice(j + 1)]
          improved = true
          break outerLoop
        }
      }
    }
  }

  // Recompute distanceFromPrev
  return route.map((stop, idx) => {
    if (idx === 0) return { ...stop, distanceFromPrev: parseFloat(calculateDistance(startPosition, stop.system?.position ?? null).toFixed(1)) }
    const prev = route[idx - 1]
    return { ...stop, distanceFromPrev: parseFloat(calculateDistance(prev.system?.position, stop.system?.position).toFixed(1)) }
  })
}

/**
 * Group shortfall materials into collection stops by their best source system.
 * Materials without a known source entry, or whose method is not enabled, are
 * grouped into a single "unknown source" stop.
 *
 * @param {Array}  shortfalls     — materials with shortfall > 0 (from allocateTradeSuggestions)
 * @param {Object} sources        — flat getMaterialSources() result keyed by symbol
 * @param {Set}    enabledMethods — set of enabled collection method keys
 * @returns {Array} collection RouteStop objects
 */
export function groupCollectionsBySystem (shortfalls, sources, enabledMethods) {
  const systemMap = new Map()  // system name → stop

  for (const sfEntry of shortfalls) {
    const stillNeeded = sfEntry.stillNeeded ?? sfEntry.shortfall
    if (stillNeeded <= 0) continue

    const source = sources?.[sfEntry.symbol.toLowerCase()]
    const enabledHotspot = source?.hotspots?.length > 0 &&
      source.methods?.some(m => enabledMethods.has(m))
      ? source.hotspots[0]
      : null

    if (enabledHotspot) {
      const key = enabledHotspot.system
      if (!systemMap.has(key)) {
        systemMap.set(key, {
          type: 'collection',
          system: { name: enabledHotspot.system, position: enabledHotspot.position },
          materials: []
        })
      }
      systemMap.get(key).materials.push({
        symbol: sfEntry.symbol,
        name: sfEntry.name,
        type: sfEntry.type,
        grade: sfEntry.grade,
        amountToCollect: stillNeeded,
        method: source.methods?.[0] ?? 'unknown',
        instructions: enabledHotspot.instructions ?? ''
      })
    } else {
      // No enabled source — add to the "unknown" bucket for this material
      const genericKey = `__unknown__${(sfEntry.type ?? '').toLowerCase()}`
      if (!systemMap.has(genericKey)) {
        systemMap.set(genericKey, {
          type: 'collection',
          system: { name: 'Unknown Location', position: null },
          materials: [],
          noSource: true
        })
      }
      systemMap.get(genericKey).materials.push({
        symbol: sfEntry.symbol,
        name: sfEntry.name,
        type: sfEntry.type,
        grade: sfEntry.grade,
        amountToCollect: stillNeeded,
        method: 'unknown',
        instructions: source?.sources?.[0] ?? genericCollectionHint(sfEntry.type)
      })
    }
  }

  return Array.from(systemMap.values())
}

function genericCollectionHint (type) {
  const t = (type ?? '').toLowerCase()
  if (t === 'raw') return 'Mine on planetary surfaces with SRV'
  if (t === 'encoded') return 'Scan ships, data ports, and signal sources'
  if (t === 'manufactured') return 'Combat bounties, mission rewards, ship salvage'
  return 'Collect from in-game sources'
}

/**
 * Build prerequisite route stops for a non-unlocked engineer based on their
 * incomplete unlock stages.  Returns only the steps that still need doing.
 *
 * @param {object} eng            — engineer entry from getEngineers()
 * @param {object} prerequisites  — getEngineerPrerequisites() result
 * @param {object} unlockStations — getEngineerUnlockStations() result
 * @returns {Array} route stop objects (activity or commodity_purchase)
 */
function buildUnlockPrereqStops (eng, prerequisites, unlockStations) {
  const prereq = prerequisites[String(eng.id)]
  if (!prereq) return []

  const status = (eng.progress.status ?? '').toLowerCase()
  const learnDone = status !== 'unknown' && status !== ''
  const inviteDone = status === 'invited' || status === 'unlocked'
  const unlockDone = status === 'unlocked'

  const stops = []

  if (prereq.learn && !learnDone) {
    stops.push({
      type: 'activity',
      forEngineer: eng.name,
      unlockStage: 'learn',
      description: prereq.learn.description,
      system: null
    })
  }

  if (prereq.invite && !inviteDone) {
    stops.push({
      type: 'activity',
      forEngineer: eng.name,
      unlockStage: 'invite',
      description: prereq.invite.description,
      system: null
    })
  }

  if (prereq.unlock && !unlockDone) {
    if (prereq.unlock.type === 'commodity') {
      const stationData = (unlockStations ?? {})[prereq.unlock.symbol]
      stops.push({
        type: 'commodity_purchase',
        forEngineer: eng.name,
        unlockStage: 'unlock',
        commodity: {
          symbol: prereq.unlock.symbol,
          name: prereq.unlock.name,
          amount: prereq.unlock.amount
        },
        system: stationData ? { name: stationData.system, position: stationData.position } : null,
        station: stationData ? { name: stationData.station, distanceToArrival: stationData.distanceToArrival } : null
      })
    } else {
      stops.push({
        type: 'activity',
        forEngineer: eng.name,
        unlockStage: 'unlock',
        description: prereq.unlock.description ??
          `Provide ${prereq.unlock.amount ?? '?'}× ${prereq.unlock.name ?? prereq.unlock.symbol}`,
        system: null
      })
    }
  }

  return stops
}

/**
 * Grades an engineer makes, per module type. Some blueprints are shared by
 * module types (a cannon and a beam laser, for example) that different
 * engineers modify. Empty for a blueprint with one list for all.
 */
export function moduleGrades (engineerInfo) {
  return Object.entries(engineerInfo?.modules ?? {}).sort(([a], [b]) => a.localeCompare(b)).map(([type, grades]) => {
    const [low, high] = [Math.min(...grades), Math.max(...grades)]
    return `${type} ${low === high ? low : `${low}–${high}`}`
  }).join(', ')
}

/** Text for one blueprint of an engineer stop, with the module types meant. */
export function routeBlueprintLabel (bp) {
  return `${bp.name} G${bp.grade}${bp.moduleTypes?.length ? ` (${bp.moduleTypes.join(', ')})` : ''}`
}

/**
 * Module types an engineer modifies at `grade`; null when the blueprint has
 * one list of engineers for all its modules.
 */
function engineerTypes (engineerInfo, grade) {
  if (!engineerInfo.modules) return null
  return Object.keys(engineerInfo.modules).filter(type => engineerInfo.modules[type].map(String).includes(String(grade))).sort()
}

/** Blueprints for the wishlist of one ship: without the modules of another. */
export function blueprintsForShip (blueprints, shipId) {
  return blueprints.map(bp => shipId && bp.fittedShip === shipId ? bp : { ...bp, fitted: {} })
}

/**
 * Module types a goal is for: that of the module in its slot or, without a
 * slot, those of every fitted module the blueprint fits. Another slot is never
 * used in place of the goal's own.
 *
 * @returns {{ types?: string[], refused?: string, unknown?: string, inSlot?: boolean }}
 */
function goalModules (item, bp) {
  const fitted = bp.fitted ?? {}
  const reported = Object.keys(fitted).length > 0
  if (!item.moduleSlot) {
    const types = [...new Set(Object.values(fitted).map(entry => entry.type).filter(Boolean))].sort()
    if (types.length > 0) return { types }
    return { unknown: reported ? 'No fitted module takes this blueprint' : 'The modules of this ship are not known' }
  }
  const entry = fitted[item.moduleSlot]
  if (entry?.type) return { types: [entry.type] }
  if (entry?.type === false) return { refused: `${entry.module} does not take this blueprint` }
  if (entry) return { unknown: `It is not known whether ${entry.module} takes this blueprint`, inSlot: true }
  if (reported) return { unknown: 'No module is reported in this slot', inSlot: true }
  return { unknown: 'The modules of this ship are not known' }
}

/**
 * Choose one engineer for each blueprint goal of the wishlist. The routes and
 * the planner's warnings both use this decision, so they cannot disagree.
 *
 * Only an engineer who does the goal's module type is chosen; without one,
 * `engineer` is null and `note` says why. `note` with an engineer: the module
 * is not known, so whether this engineer does it is not confirmed.
 * Prefer unlocked engineers, then known/invited, then any; within tier, pick nearest.
 *
 * @returns {Array} [{ item, symbol, name, grade, slot, engineer, moduleTypes, moduleName, note }]
 */
export function planEngineeringGoals (wishlist, blueprints, engineers, currentPos) {
  return wishlist.filter(item => item.type === 'engineering').map(item => {
    const bp = blueprints.find(b => b.symbol.toLowerCase() === (item.blueprintSymbol ?? '').toLowerCase())
    const goal = { item, symbol: bp?.symbol, name: bp?.name ?? item.blueprintName ?? item.blueprintSymbol, grade: item.grade, slot: item.moduleSlot, engineer: null, moduleTypes: [] }
    if (!bp) return { ...goal, note: 'There is no blueprint with this name' }
    const { types, refused, unknown, inSlot } = goalModules(item, bp)
    if (refused) return { ...goal, note: refused }

    // Engineers who make this grade, with the module types they make it for.
    const does = new Map()
    for (const [engineerName, engineerInfo] of Object.entries(bp.engineers ?? {})) {
      const eng = engineers.find(e => e.name === engineerName)
      if (eng && (engineerInfo.grades ?? []).map(String).includes(String(item.grade))) does.set(eng, engineerTypes(engineerInfo, item.grade))
    }
    const byType = Object.values(bp.engineers ?? {}).some(engineerInfo => engineerInfo.modules)
    const candidates = [...does.keys()].filter(eng => !types || !does.get(eng) || types.some(type => does.get(eng).includes(type)))
    if (candidates.length === 0) {
      return { ...goal, note: `No known engineer makes grade ${item.grade}${byType && types ? ` for ${types.join(' or ')}` : ''}` }
    }

    const unlocked = candidates.filter(e => (e.progress.status ?? '').toLowerCase() === 'unlocked')
    const notUnknown = candidates.filter(e => (e.progress.status ?? '').toLowerCase() !== 'unknown')
    const pool = unlocked.length > 0 ? unlocked : notUnknown.length > 0 ? notUnknown : candidates
    const engineer = pool.reduce((best, eng) =>
      calculateDistance(currentPos, eng.system.position) < calculateDistance(currentPos, best.system.position) ? eng : best
    )

    const moduleTypes = does.get(engineer) ?? []
    const others = byType && types ? types.filter(type => !moduleTypes.includes(type)) : []
    return {
      ...goal,
      engineer,
      moduleTypes,
      moduleName: Array.isArray(bp.appliedToModules?.[0]) ? bp.appliedToModules[0] : bp.appliedToModules?.[0] ?? '',
      note: unknown
        ? (byType || inSlot ? unknown : undefined)
        : others.length > 0 ? `Fitted: ${types.join(' and ')}. This engineer does not do ${others.join(' or ')}` : undefined
    }
  })
}

/**
 * Engineers to visit for a wishlist, with the blueprints each one applies.
 *
 * @returns {Object} engineerId → [{ symbol, grade, name, moduleName, moduleTypes, note }]
 */
function resolveEngineerAssignments (wishlist, blueprints, engineers, currentPos) {
  const assignments = {}
  for (const item of wishlist) {
    if (item.type !== 'engineer_unlock') continue
    const eng = engineers.find(e => String(e.id) === String(item.engineerId) || e.name === item.engineerName)
    if (eng) assignments[eng.id] ??= []
  }
  for (const { engineer, symbol, name, grade, moduleTypes, moduleName, note } of planEngineeringGoals(wishlist, blueprints, engineers, currentPos)) {
    if (engineer) (assignments[engineer.id] ??= []).push({ symbol, name, grade, moduleTypes, moduleName, note })
  }
  return assignments
}

/**
 * Compute total material costs for a list of blueprint items.
 * Returns { symbol → amount }.
 */
function computeMaterialsForBlueprintList (bpItems, blueprints) {
  const result = {}
  for (const bpItem of bpItems) {
    const bp = blueprints.find(b => b.symbol.toLowerCase() === bpItem.symbol.toLowerCase())
    if (!bp) continue
    const gradeData = bp.grades?.find(g => g.grade === bpItem.grade)
    if (!gradeData) continue
    for (const comp of gradeData.components ?? []) {
      if (!comp.symbol) continue
      result[comp.symbol] = (result[comp.symbol] ?? 0) + comp.cost
    }
  }
  return result
}

/**
 * Determine which engineers from `engineers` (getEngineers() result) are
 * required to apply the wishlist blueprints, and return them sorted by
 * distance from `currentPos` using nearest-neighbour ordering.
 *
 * For each blueprint item, exactly ONE engineer is chosen:
 *   - Among engineers who support the requested grade, prefer unlocked ones.
 *   - Among the preferred tier, pick the nearest by Euclidean distance.
 * When a non-unlocked engineer is chosen (no unlocked alternative exists),
 * their pending unlock prerequisite steps are inserted before their stop.
 *
 * @param {Array}  wishlist       — wishlist items
 * @param {Array}  blueprints     — getBlueprints() result
 * @param {Array}  engineers      — getEngineers() result
 * @param {Array}  currentPos     — [x, y, z]
 * @param {object} prerequisites  — getEngineerPrerequisites() result (optional)
 * @param {object} unlockStations — getEngineerUnlockStations() result (optional)
 * @returns {Array} route stop objects ordered nearest-first, prereq stops inserted before their engineer
 */
export function buildEngineerRoute (wishlist, blueprints, engineers, currentPos, prerequisites = {}, unlockStations = {}) {
  const assignments = resolveEngineerAssignments(wishlist, blueprints, engineers, currentPos)

  if (Object.keys(assignments).length === 0) return []

  // Build engineer stops
  const engineerStops = Object.entries(assignments).map(([engId, bps]) => {
    const eng = engineers.find(e => String(e.id) === String(engId))
    if (!eng) return null
    return {
      type: 'engineer',
      engineerId: eng.id,
      engineerName: eng.name,
      system: { name: eng.system.name, position: eng.system.position },
      unlockStatus: eng.progress.status,
      rank: eng.progress.rank,
      rankProgress: eng.progress.rankProgress,
      blueprints: bps
    }
  }).filter(Boolean)

  // Sort engineer stops nearest-neighbour
  const sortedEngineers = nearestNeighbourSort(engineerStops, currentPos)

  // Interleave: insert prerequisite stops immediately before each non-unlocked engineer
  const result = []
  for (const engStop of sortedEngineers) {
    const isUnlocked = (engStop.unlockStatus ?? '').toLowerCase() === 'unlocked'
    if (!isUnlocked) {
      const eng = engineers.find(e => String(e.id) === String(engStop.engineerId))
      if (eng) {
        const prereqStops = buildUnlockPrereqStops(eng, prerequisites, unlockStations)
        result.push(...prereqStops)
      }
    }
    result.push(engStop)
  }

  return result
}

/**
 * Generate the full Smart Route from wishlist shortfalls, sources, and trades.
 *
 * Uses a phase-based, dependency-aware ordering:
 *   Phase A (per batch): Collect materials   (collection stops, sorted by distance)
 *   Phase B (per batch): Trade materials     (trade stops, sorted by distance)
 *   Phase C (per batch): Visit engineers     (engineer stops, prereqs interleaved)
 *
 * Engineers are grouped into batches based on material-cap constraints:
 * if the combined shortfall for a set of engineers would exceed any single
 * material's carry cap (using Elite Dangerous standard caps derived from
 * material.maxCount), a new batch is started so the player collects → trades →
 * engineers, then repeats for the next batch.
 *
 * @param {Array}  allocatedShortfalls — result of allocateTradeSuggestions()
 * @param {Array}  engineers           — getEngineers() result
 * @param {Array}  wishlist            — wishlist items
 * @param {Array}  blueprints          — getBlueprints() result
 * @param {Object} materialSources     — getMaterialSources() result (flat)
 * @param {Object} materialTraders     — getMaterialTraders() result
 * @param {Array}  currentPos          — [x, y, z]
 * @param {Set}    enabledMethods      — set of enabled collection method keys
 * @param {Object} prerequisites       — getEngineerPrerequisites() result (optional)
 * @param {Object} unlockStations      — getEngineerUnlockStations() result (optional)
 * @param {Array}  materials           — getMaterials() result (current inventory)
 * @returns {Array} ordered RouteStop array
 */
export function generateSmartRoute ({
  allocatedShortfalls,
  engineers,
  wishlist,
  blueprints,
  materialSources,
  materialTraders,
  currentPos,
  enabledMethods,
  prerequisites = {},
  unlockStations = {},
  materials = []
}) {
  // ── Build current inventory map (symbol → count, all lowercase keys) ─────
  const inventory = {}
  for (const mat of (materials ?? [])) {
    if (mat.symbol) inventory[mat.symbol.toLowerCase()] = mat.count ?? 0
  }

  // Build a per-symbol cap lookup from material maxCount (or grade-based fallback)
  const capBySymbol = {}
  for (const mat of (materials ?? [])) {
    if (mat.symbol) capBySymbol[mat.symbol.toLowerCase()] = mat.maxCount ?? (mat.grade >= 5 ? 100 : mat.grade >= 4 ? 150 : 300)
  }
  function capFor (sym) { return capBySymbol[sym.toLowerCase()] ?? 300 }

  // ── Resolve engineer assignments and visit order ──────────────────────────
  const assignments = resolveEngineerAssignments(wishlist, blueprints, engineers, currentPos)
  const sortedEngIds = nearestNeighbourSort(
    Object.keys(assignments).map(engId => {
      const eng = engineers.find(e => String(e.id) === String(engId))
      return { engineerId: engId, system: { position: eng?.system?.position ?? null } }
    }),
    currentPos
  ).map(s => s.engineerId)

  // ── Inner helper: build trade stops for a specific symbol set ─────────────
  function buildTradeStopsForSymbols (symbolSet, refPos) {
    const tradesByType = { Raw: [], Encoded: [], Manufactured: [] }
    for (const sfEntry of allocatedShortfalls) {
      if (!sfEntry.trades?.length || !symbolSet.has(sfEntry.symbol)) continue
      const t = (sfEntry.type ?? '').toLowerCase()
      const key = t === 'raw' ? 'Raw' : t === 'encoded' ? 'Encoded' : t === 'manufactured' ? 'Manufactured' : null
      if (!key) continue
      for (const trade of sfEntry.trades) {
        tradesByType[key].push({
          give: { ...trade.from, amount: trade.give },
          receive: { symbol: sfEntry.symbol, name: sfEntry.name, grade: sfEntry.grade, amount: trade.receive }
        })
      }
    }
    const traders = materialTraders?.traders ?? []
    const stops = []
    for (const [type, trades] of Object.entries(tradesByType)) {
      if (!trades.length) continue
      const nearest = findNearestTrader(traders, type, refPos)
      if (!nearest) continue
      stops.push({
        type: 'trade',
        system: { name: nearest.name, position: [nearest.coords.x, nearest.coords.y, nearest.coords.z] },
        station: { name: nearest.station.name, distanceToArrival: nearest.station.distanceToArrival },
        traderType: type,
        trades
      })
    }
    return stops
  }

  // ── Inner helper: flush one batch of engineers ────────────────────────────
  // Inserts: [collection stops] → [trade stops] → [engineer stops with prereqs]
  const result = []
  let routePos = currentPos

  function flushBatch (batchEngIds, batchNeededMaterials) {
    if (batchEngIds.length === 0) return

    // Determine shortfalls for this batch given current simulated inventory
    const shortfallSymbols = new Set()
    const batchShortfalls = {}
    for (const [sym, needed] of Object.entries(batchNeededMaterials)) {
      const have = inventory[sym.toLowerCase()] ?? 0
      if (needed > have) {
        batchShortfalls[sym] = needed - have
        shortfallSymbols.add(sym)
      }
    }

    if (shortfallSymbols.size > 0) {
      // Subset allocatedShortfalls to this batch's symbols (keep original trade/collection split)
      const batchAllocated = allocatedShortfalls
        .filter(sf => shortfallSymbols.has(sf.symbol))

      // Phase A: collection stops (skip materials with no known source)
      const collStops = groupCollectionsBySystem(batchAllocated, materialSources, enabledMethods)
        .filter(s => !s.noSource)
      const sortedColl = nearestNeighbourSort(collStops, routePos)
      if (sortedColl.length) {
        result.push(...sortedColl)
        routePos = sortedColl[sortedColl.length - 1].system?.position ?? routePos
      }

      // Phase B: trade stops (only for materials that have a trade path)
      const tradeStops = buildTradeStopsForSymbols(shortfallSymbols, routePos)
      const sortedTrade = nearestNeighbourSort(tradeStops, routePos)
      if (sortedTrade.length) {
        result.push(...sortedTrade)
        routePos = sortedTrade[sortedTrade.length - 1].system?.position ?? routePos
      }

      // Update simulated inventory after acquiring this batch's shortfalls
      for (const sym of shortfallSymbols) {
        const symL = sym.toLowerCase()
        inventory[symL] = (inventory[symL] ?? 0) + (batchShortfalls[sym] ?? 0)
      }
    }

    // Phase C: engineer stops with prereqs
    for (const engId of batchEngIds) {
      const eng = engineers.find(e => String(e.id) === String(engId))
      if (!eng) continue
      const bpItems = assignments[engId] ?? []

      const isUnlocked = (eng.progress.status ?? '').toLowerCase() === 'unlocked'
      if (!isUnlocked) {
        const prereqStops = buildUnlockPrereqStops(eng, prerequisites, unlockStations)
        // Skip this engineer entirely if any unfulfilled prerequisite has no known location
        if (prereqStops.some(s => !s.system?.position)) continue
        const commStops = nearestNeighbourSort(prereqStops.filter(s => s.type === 'commodity_purchase'), routePos)
        if (commStops.length) routePos = commStops[commStops.length - 1].system?.position ?? routePos
        result.push(...commStops)
      }

      result.push({
        type: 'engineer',
        engineerId: eng.id,
        engineerName: eng.name,
        system: { name: eng.system.name, position: eng.system.position },
        unlockStatus: eng.progress.status,
        rank: eng.progress.rank,
        rankProgress: eng.progress.rankProgress,
        blueprints: bpItems
      })

      // Consume materials from simulated inventory
      const engMats = computeMaterialsForBlueprintList(bpItems, blueprints)
      for (const [sym, amount] of Object.entries(engMats)) {
        const symL = sym.toLowerCase()
        inventory[symL] = Math.max(0, (inventory[symL] ?? 0) - amount)
      }
      routePos = eng.system.position ?? routePos
    }
  }

  // ── Group engineers into batches by material-cap constraint ───────────────
  // A new batch starts when adding the next engineer would require collecting
  // more of any single material than its carry cap in one trip.
  let batchEngIds = []
  let batchNeededMaterials = {}

  for (const engId of sortedEngIds) {
    const bpItems = assignments[engId] ?? []
    const engMats = computeMaterialsForBlueprintList(bpItems, blueprints)

    let wouldExceedCap = false
    if (batchEngIds.length > 0) {
      for (const [sym, needed] of Object.entries(engMats)) {
        const have = inventory[sym.toLowerCase()] ?? 0
        const alreadyNeeded = batchNeededMaterials[sym] ?? 0
        const totalShortfall = Math.max(0, needed + alreadyNeeded - have)
        if (totalShortfall > capFor(sym)) { wouldExceedCap = true; break }
      }
    }

    if (wouldExceedCap) {
      flushBatch(batchEngIds, batchNeededMaterials)
      batchEngIds = []
      batchNeededMaterials = {}
    }

    batchEngIds.push(engId)
    for (const [sym, amount] of Object.entries(engMats)) {
      batchNeededMaterials[sym] = (batchNeededMaterials[sym] ?? 0) + amount
    }
  }

  flushBatch(batchEngIds, batchNeededMaterials)

  // ── Fallback: if no engineers in wishlist, still generate collection/trade ─
  if (sortedEngIds.length === 0) {
    const collStops = groupCollectionsBySystem(allocatedShortfalls, materialSources, enabledMethods)
      .filter(s => !s.noSource)
    const tradesByType = { Raw: [], Encoded: [], Manufactured: [] }
    for (const sfEntry of allocatedShortfalls) {
      if (!sfEntry.trades?.length) continue
      const t = (sfEntry.type ?? '').toLowerCase()
      const key = t === 'raw' ? 'Raw' : t === 'encoded' ? 'Encoded' : t === 'manufactured' ? 'Manufactured' : null
      if (!key) continue
      for (const trade of sfEntry.trades) {
        tradesByType[key].push({
          give: { ...trade.from, amount: trade.give },
          receive: { symbol: sfEntry.symbol, name: sfEntry.name, grade: sfEntry.grade, amount: trade.receive }
        })
      }
    }
    const traders = materialTraders?.traders ?? []
    const tradeStops = []
    for (const [type, trades] of Object.entries(tradesByType)) {
      if (!trades.length) continue
      const nearest = findNearestTrader(traders, type, currentPos)
      if (!nearest) continue
      tradeStops.push({
        type: 'trade',
        system: { name: nearest.name, position: [nearest.coords.x, nearest.coords.y, nearest.coords.z] },
        station: { name: nearest.station.name, distanceToArrival: nearest.station.distanceToArrival },
        traderType: type,
        trades
      })
    }
    const sorted = nearestNeighbourSort([...collStops, ...tradeStops], currentPos)
    return twoOptImprove(sorted, currentPos)
  }

  // ── Recompute distanceFromPrev linearly ───────────────────────────────────
  return result.map((stop, idx) => {
    const prevPos = idx === 0 ? currentPos : result[idx - 1].system?.position
    const dist = parseFloat(calculateDistance(prevPos, stop.system?.position).toFixed(1))
    return { ...stop, distanceFromPrev: isFinite(dist) ? dist : undefined }
  })
}
