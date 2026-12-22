// G4I, 11 December: one client for the host's native game controls, shared
// by the Ship › Status switches and Route to next stop.
//
// The host runs one action at a time. This client follows a running action
// with short reads until the host reports it finished and released, then
// stops; the next game Status, a visible page or a new click starts it
// again. It never repeats an action. A reply that was asked for earlier than
// the one already shown is dropped, so an old view cannot undo a new one.
export const PENDING = ['waiting_focus', 'checking']
const FOLLOW_MS = 300
// The longest action is Route to next stop: focus, plot and map close.
const FOLLOW_LIMIT_MS = 45000

export function nativeControlsClient ({ read, run, onChange, visible = () => true, timers = globalThis, now = Date.now }) {
  let view = null
  let asked = 0
  let shown = 0
  let timer = null
  let followUntil = 0
  let stopped = false
  const pending = () => !!view && (view.busy === true || PENDING.includes(view.operation?.state))
  function show (order, next) {
    if (stopped || order < shown) return
    shown = order
    view = next
    onChange(view)
  }
  function follow () {
    timers.clearTimeout(timer)
    if (stopped || !visible() || !pending()) {
      followUntil = 0
      return
    }
    followUntil = followUntil || now() + FOLLOW_LIMIT_MS
    if (now() < followUntil) timer = timers.setTimeout(refresh, FOLLOW_MS)
  }
  async function refresh () {
    const order = ++asked
    try { show(order, await read()) } catch { /* the next Status, or the running follow, reads again */ }
    if (order === asked) follow()
  }
  // act sends one click with the ticket on display. The host's answer is
  // shown at once; the follow reads pick up the rest.
  async function act (action, id) {
    const order = ++asked
    const ticket = view?.ticket
    followUntil = 0
    try {
      const operation = await run({ id, action, ticket, acknowledge: true })
      show(order, { ...view, operation, busy: true, ticket: '' })
    } finally { refresh() }
  }
  function stop () {
    stopped = true
    timers.clearTimeout(timer)
  }
  return { refresh, act, stop }
}
