export const amount = value => /^[0-9]+$/.test(value ?? '') ? BigInt(value) : null

export function tradeEstimate (buy, sell, capacity, cargo) {
  if (!buy || !sell || buy.market === sell.market) return null
  const cost = amount(buy.buy)
  const price = amount(sell.sell)
  const supply = amount(buy.stock)
  const demand = amount(sell.demand)
  if (!cost || !price || !supply || !demand) return null
  const spread = price - cost
  const spare = Number.isSafeInteger(capacity) && Number.isSafeInteger(cargo) && capacity >= cargo && cargo >= 0
    ? BigInt(capacity - cargo)
    : null
  const units = spare != null && buy.largePad === true && sell.largePad === true
    ? [supply, demand, spare].reduce((a, b) => a < b ? a : b)
    : null
  return { spread: spread.toString(), units: units?.toString(), gross: units == null ? null : (units * spread).toString() }
}
