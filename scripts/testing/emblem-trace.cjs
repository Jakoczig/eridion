// 15 December: the rendered position of the animated emblem during a page
// change, measured on every animation frame (not from screenshots taken
// once the layout has settled). Used by g4i-motion-visual (main display)
// and g4g-lan-visual (paired display).

// tracer runs in the page: it starts sampling, performs the click, and
// samples every frame for ms. Each visible emblem (outside the startup
// presentation) is recorded with its centre, size, effective opacity (the
// product of its ancestors' opacities) and container.
const tracer = `(async (click, ms) => {
  const frames = []
  const opacity = element => {
    let o = 1
    for (let n = element; n && n.nodeType === 1; n = n.parentElement) {
      const s = getComputedStyle(n)
      if (s.display === 'none' || s.visibility === 'hidden') return 0
      o *= Number(s.opacity)
    }
    return o
  }
  const sample = () => {
    const items = []
    for (const e of document.querySelectorAll('svg.eridion-loader')) {
      if (e.closest('.eridion-startup')) continue
      const r = e.getBoundingClientRect()
      const o = opacity(e)
      if (o > 0.02 && r.width > 0) items.push({ cx: r.left + r.width / 2, cy: r.top + r.height / 2, w: r.width, h: r.height, o: Math.round(o * 100) / 100, where: e.closest('#loader') ? 'loader' : e.closest('.eridion-transition') ? 'transition' : 'other' })
    }
    frames.push({ t: Math.round(performance.now()), path: location.pathname, transition: !!document.querySelector('.eridion-transition'), items })
  }
  // The overlay's lifetime is taken from the document's own changes (release
  // preparation, 22 December): frames alone lose up to one frame at each end,
  // and a dropped frame of 52 ms made a transition of about 1000 ms look
  // like 949 ms. The limit is unchanged.
  const lifetime = { on: null, off: null }
  const changes = new MutationObserver(() => {
    const on = !!document.querySelector('.eridion-transition')
    if (on && lifetime.on === null) lifetime.on = performance.now()
    if (on) lifetime.off = null; else if (lifetime.on !== null && lifetime.off === null) lifetime.off = performance.now()
  })
  changes.observe(document.documentElement, { childList: true, subtree: true })
  let running = true
  const loop = () => { if (!running) return; sample(); requestAnimationFrame(loop) }
  requestAnimationFrame(loop)
  const start = Math.round(performance.now())
  click()
  await new Promise(resolve => setTimeout(resolve, ms))
  running = false; changes.disconnect()
  const transitionMs = lifetime.on === null ? 0 : Math.round((lifetime.off ?? performance.now()) - lifetime.on)
  return { start, frames, transitionMs }
})`

// contentCentre is where the emblem belongs: the centre of the terminal
// content area below the header and navigation.
const contentCentre = '(() => { const r = document.querySelector(".layout__main").getBoundingClientRect(); return { cx: r.left + r.width / 2, cy: r.top + r.height / 2 } })()'

// analyse summarises a trace against the requirements; failures lists
// what is wrong (empty when the presentation was stable).
function analyse (trace, centre) {
  const visible = trace.frames.filter(f => f.items.length)
  const all = visible.flatMap(f => f.items)
  const distinct = items => items.reduce((groups, i) => groups.some(g => Math.abs(g.cx - i.cx) <= 2 && Math.abs(g.cy - i.cy) <= 2 && Math.abs(g.w - i.w) <= 2) ? groups : [...groups, i], []).length
  const span = list => list.length ? list[list.length - 1].t - list[0].t : 0
  let gap = 0
  for (let i = 1; i < visible.length; i++) gap = Math.max(gap, visible[i].t - visible[i - 1].t)
  const summary = {
    frames: trace.frames.length,
    visibleFrames: visible.length,
    centre,
    maxDistinct: Math.max(0, ...visible.map(f => distinct(f.items))),
    dx: all.length ? Math.max(...all.map(i => Math.abs(i.cx - centre.cx))) : null,
    dy: all.length ? Math.max(...all.map(i => Math.abs(i.cy - centre.cy))) : null,
    widths: all.length ? [Math.min(...all.map(i => i.w)), Math.max(...all.map(i => i.w))] : null,
    transitionMs: trace.transitionMs, // the overlay's lifetime, its fade-in and fade-out included
    presentationMs: span(visible),
    largestGapMs: gap,
    containers: [...new Set(all.map(i => i.where))]
  }
  const failures = []
  if (!visible.length) failures.push('no emblem shown')
  if (summary.maxDistinct > 1) failures.push('two emblems visible at once')
  if (summary.dx > 2 || summary.dy > 2) failures.push('emblem off the content centre by ' + summary.dx?.toFixed(1) + ', ' + summary.dy?.toFixed(1) + ' px')
  if (summary.widths && summary.widths[1] - summary.widths[0] > 2) failures.push('emblem size changed ' + summary.widths.join(' to '))
  if (summary.transitionMs < 950) failures.push('transition shorter than one cycle: ' + summary.transitionMs + ' ms')
  if (summary.largestGapMs > 120) failures.push('presentation interrupted for ' + summary.largestGapMs + ' ms')
  return { summary, failures }
}

module.exports = { tracer, contentCentre, analyse }
