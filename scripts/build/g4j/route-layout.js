import { useEffect, useRef, useState } from 'react'

// 19 December (maintainer report): Navigation › Route placed its stop list
// at fixed offsets (top 11rem, left 5rem, right 1rem, bottom 4.5rem). Any
// taller header (ERIDION's active planned route and Clear planned route,
// long system names wrapping, narrow screens, zoom) slid under the list, and
// the summary ignored the real content edges. The list and the summary now
// follow the measured header separator, content edges and summary. When too
// little height is left for a usable list, both return to the page flow and
// the panel scrolls as a whole.
//
// The terminal scales and offsets its content (a zoomed or transformed
// ancestor is the containing block of fixed elements), so the placement is
// computed in rendered pixels and converted with the measured origin and
// scale of that containing block.

export const ROUTE_MIN_LIST = 96 // rendered px of list height kept usable in place
const ORIGINAL = { position: 'fixed', top: '11rem', bottom: '4.5rem', left: '5rem', right: '1rem' }

// routeBox (pure; tested): edges in rendered pixels, the containing block's
// origin and scale, and the summary's rendered height and bottom gap.
export function routeBox ({ separatorBottom, contentLeft, contentRight, viewportHeight, summaryHeight, summaryGap, origin = [0, 0], scale = [1, 1] }) {
  const summaryTop = viewportHeight - summaryGap - summaryHeight
  if (summaryTop - separatorBottom < ROUTE_MIN_LIST) return { flow: true, list: { position: 'static' }, summary: { position: 'static' } }
  const x = v => Math.round((v - origin[0]) / scale[0] * 100) / 100 + 'px'
  const y = v => Math.round((v - origin[1]) / scale[1] * 100) / 100 + 'px'
  const w = v => Math.round(v / scale[0] * 100) / 100 + 'px'
  const h = v => Math.round(v / scale[1] * 100) / 100 + 'px'
  return {
    flow: false,
    list: { position: 'fixed', top: y(separatorBottom), left: x(contentLeft), width: w(contentRight - contentLeft), height: h(summaryTop - separatorBottom) },
    summary: { position: 'fixed', top: y(summaryTop), left: x(contentLeft), width: w(contentRight - contentLeft) }
  }
}

// containingBlock measures where a fixed element inside host is drawn:
// origin and scale per axis, from two probes.
function containingBlock (host) {
  const probe = (left, top) => {
    const p = document.createElement('div')
    p.style.cssText = `position:fixed;left:${left}px;top:${top}px;width:0;height:0;visibility:hidden;pointer-events:none`
    host.appendChild(p)
    const r = p.getBoundingClientRect()
    host.removeChild(p)
    return [r.left, r.top]
  }
  const a = probe(0, 0)
  const b = probe(100, 100)
  const scale = [(b[0] - a[0]) / 100 || 1, (b[1] - a[1]) / 100 || 1]
  return { origin: a, scale }
}

export function useRouteLayout (deps = []) {
  const separator = useRef(null)
  const summary = useRef(null)
  const [box, setBox] = useState(null)
  useEffect(() => {
    if (typeof window === 'undefined') return
    let frame = 0
    const measure = () => {
      frame = 0
      const hr = separator.current
      if (!hr || !hr.parentElement) return
      const { origin, scale } = containingBlock(hr.parentElement)
      const r = hr.getBoundingClientRect()
      const foot = summary.current
      const rem = parseFloat(window.getComputedStyle(document.documentElement).fontSize) || 16
      const marginBottom = foot ? parseFloat(window.getComputedStyle(foot).marginBottom) || 0 : 0
      const next = routeBox({
        separatorBottom: r.bottom,
        contentLeft: r.left,
        contentRight: r.right,
        viewportHeight: window.innerHeight,
        summaryHeight: foot ? foot.getBoundingClientRect().height : 2.75 * rem * scale[1],
        summaryGap: (0.8 * rem + marginBottom) * scale[1],
        origin,
        scale
      })
      setBox(old => JSON.stringify(old) === JSON.stringify(next) ? old : next)
    }
    const request = () => { if (!frame) frame = window.requestAnimationFrame(measure) }
    request()
    const observer = typeof window.ResizeObserver === 'function' ? new window.ResizeObserver(request) : null
    if (observer) {
      observer.observe(document.documentElement)
      const header = separator.current?.parentElement
      if (header) for (const child of header.children) observer.observe(child)
    }
    window.addEventListener('resize', request)
    window.addEventListener('scroll', request, true)
    return () => {
      if (frame) window.cancelAnimationFrame(frame)
      if (observer) observer.disconnect()
      window.removeEventListener('resize', request)
      window.removeEventListener('scroll', request, true)
    }
  }, deps)
  return {
    separator,
    summary,
    flow: !!box?.flow,
    list: box ? box.list : ORIGINAL,
    summaryStyle: box ? box.summary : { position: 'fixed', bottom: '.8rem', left: '5rem', right: '1rem' }
  }
}
