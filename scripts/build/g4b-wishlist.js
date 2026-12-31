let snapshot
let channel
let writes = Promise.resolve()
let hydration
let pending = 0

export function resetWishlist () {
  channel = undefined
  snapshot = undefined
  hydration = undefined
  writes = Promise.resolve()
  pending = 0
}

export async function hydrateWishlist (socket, send) {
  if (channel !== socket) {
    resetWishlist()
    channel = socket
  }
  hydration ||= send('getEngineeringWishlist').then(data => {
    if (channel === socket) snapshot = data
    return data
  }).catch(() => null)
  const view = await hydration
  return channel === socket ? view?.shipId : undefined
}

export const wishlistStorage = {
  getItem (key) {
    const value = snapshot?.data[key]
    return value === undefined ? null : key === 'daedalus_active_ship_id' ? value : JSON.stringify(value)
  },
  setItem (key, value) {
    change(key, key === 'daedalus_active_ship_id' ? value : JSON.parse(value))
  },
  removeItem (key) {
    change(key, undefined)
  }
}

let sendWishlists
export function setWishlistTransport (send) { sendWishlists = send }

function change (key, value) {
  if (!snapshot || !channel) return
  if (JSON.stringify(snapshot.data[key]) === JSON.stringify(value)) return
  const active = snapshot
  const socket = channel
  if (value === undefined) delete active.data[key]
  else active.data[key] = value
  const data = { ...active.data }
  pending++
  writes = writes.then(async () => {
    if (channel !== socket || snapshot !== active || socket.readyState !== window.WebSocket.OPEN) return
    try {
      const saved = await sendWishlists('saveEngineeringWishlist', { revision: active.revision, data })
      if (channel === socket && snapshot === active) active.revision = saved.revision
    } catch {
      if (channel === socket && snapshot === active) window.location.reload()
    } finally {
      if (channel === socket && snapshot === active) pending--
    }
  })
}

export async function refreshWishlist (socket) {
  if (channel !== socket || pending || socket?.readyState !== window.WebSocket.OPEN) return
  const current = snapshot
  const revision = current?.revision
  const view = await sendWishlists('getEngineeringWishlist').catch(() => null)
  if (view && channel === socket && snapshot === current && !pending && current?.revision === revision && (view.revision !== revision || view.shipId !== current?.shipId)) {
    window.location.reload()
  }
}
