import { useEffect, useRef, useState } from 'react'

// 19 December (maintainer report): Navigation › Route placed its stop list
// at fixed offsets (top 11rem, left 5rem, right 1rem, bottom 4.5rem). Any
// taller header (ERIDION's active planned route and Clear planned route,
// long system names wrapping, narrow screens, zoom) slid under the list, and
// the summary ignored the real content edges. The list and the summary now
// follow the measured header separator, content edges and summary. When too
// little height is left for a usable list, both return to the page flow and
// the panel scrolls as a whole.

export const ROUTE_MIN_LIST = 96 // px of list height kept usable in place
const ORIGINAL = { position: 'fixed', top: '11rem', bottom: '4.5rem', left: '5rem', right: '1rem' }

// routeBox computes the list and summary placement from measured edges in
// CSS pixels (pure; tested).
export function routeBox ({ separatorBottom, contentLeft, contentRight, summaryTop, viewportWidth, viewportHeight }) {
  const left = Math.max(0, contentLeft)
  const right = Math.max(0, viewportWidth - contentRight)
  const bottom = Math.max(0, viewportHeight - summaryTop)
  const flow = viewportHeight - separatorBottom - bottom < ROUTE_MIN_LIST
  if (flow) return { flow: true, list: { position: 'static' }, summary: { position: 'static' } }
  return {
    flow: false,
    list: { position: 'fixed', top: separatorBottom + 'px', bottom: bottom + 'px', left: left + 'px', right: right + 'px' },
    summary: { position: 'fixed', bottom: '.8rem', left: left + 'px', right: right + 'px' }
  }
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
      if (!hr) return
      // The terminal scales its content (CSS zoom on a container, not
      // always <html>). A fixed probe in the list's own container gives the
      // factor between measured pixels and style pixels.
      const host = hr.parentElement
      const probe = document.createElement('div')
      probe.style.cssText = 'position:fixed;left:0;top:100px;width:100px;height:0;visibility:hidden;pointer-events:none'
      host.appendChild(probe)
      const scale = (probe.getBoundingClientRect().top / 100) || 1
      host.removeChild(probe)
      const r = hr.getBoundingClientRect()
      const foot = summary.current
      // The summary's own top in the page flow is not its fixed position;
      // its fixed edge sits .8rem plus its height above the viewport bottom.
      const rem = parseFloat(window.getComputedStyle(document.documentElement).fontSize) || 16
      const height = foot ? foot.getBoundingClientRect().height / scale : 2.75 * rem
      const marginBottom = foot ? parseFloat(window.getComputedStyle(foot).marginBottom) || 0 : 0
      const viewportHeight = window.innerHeight / scale
      const next = routeBox({
        separatorBottom: r.bottom / scale,
        contentLeft: r.left / scale,
        contentRight: r.right / scale,
        summaryTop: viewportHeight - 0.8 * rem - marginBottom - height,
        viewportWidth: window.innerWidth / scale,
        viewportHeight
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
