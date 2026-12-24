import { useEffect, useLayoutEffect, useRef } from 'react'

// Startup and loading indicator: the approved ERIDION emblem (13 December
// 2026, resources/branding/eridion-logo.svg). Its parts keep their own
// colours; the original loader's blink keyframes, 1 s period and staggered
// negative delays are retained, flowing down the stellar river. The glow is
// a blur of each part in its own colour, never a tint.
export const MIRROR = 'translate(1000 0) scale(-1 1)'
export const WINGS = [
  ['M 70 174 C 223 194 362 257 426 372 L 446 408 L 405 475 C 342 374 239 329 145 290 Z', 174],
  ['M 151 326 C 251 359 337 421 390 496 L 351 561 C 306 490 245 446 195 422 Z', 326],
  ['M 226 466 C 284 502 320 552 338 598 L 303 658 C 282 595 249 550 226 466 Z', 466]
]
export const RIVER = '514,245 454,321 497,391 526,435 508,504 465,563 491,644 500,747'
export const STARS = [[514, 245, 17], [454, 321, 14], [497, 391, 14], [526, 435, 17], [508, 504, 14], [465, 563, 14], [491, 644, 14]]
export const ACHERNAR = 'M 500 699 L 513 734 L 548 747 L 513 760 L 500 795 L 487 760 L 452 747 L 487 734 Z'

// A part at height y (viewBox units) peaks y/1000 of a period after the top.
const delay = y => ({ animationDelay: (-y / 1000).toFixed(3) + 's' })

// Every emblem shares one illumination phase (15 December): its parts'
// animations start at the document timeline's origin, so the page loader
// and the page transition, when one hands over to the other, show the same
// moment of the same 1 s cycle (the keyframes, period and stagger are
// unchanged).
const useBeforePaint = typeof window === 'undefined' ? useEffect : useLayoutEffect
function useSharedPhase (ref) {
  useBeforePaint(() => {
    try {
      for (const part of ref.current?.querySelectorAll('.eridion-loader__part') || []) {
        for (const animation of part.getAnimations?.() || []) animation.startTime = 0
      }
    } catch {}
  }, [])
}

// EridionEmblem is the one animated emblem of the terminal (14 December):
// the startup presentation, the disconnected-host loader and the page
// transitions all render it, so they cannot diverge. still shows it fully
// illuminated (no animation); id keeps each instance's glow filter apart.
export function EridionEmblem ({ id = 'eridion-loader-glow', still = false, className = '' }) {
  const ref = useRef(null)
  useSharedPhase(ref)
  return (
    <svg ref={ref} className={'eridion-loader' + (still ? ' eridion-loader--still' : '') + (className ? ' ' + className : '')} viewBox='0 0 1000 1000' aria-hidden='true' focusable='false'>
      <defs>
        <filter id={id} x='-20%' y='-20%' width='140%' height='140%'>
          <feGaussianBlur stdDeviation='36' result='glow' />
          <feMerge><feMergeNode in='glow' /><feMergeNode in='SourceGraphic' /></feMerge>
        </filter>
      </defs>
      <g filter={'url(#' + id + ')'}>
        {WINGS.map(([d, y]) => <path key={'l' + y} className='eridion-loader__part' d={d} fill='#FA9600' style={delay(y)} />)}
        {WINGS.map(([d, y]) => <path key={'r' + y} className='eridion-loader__part' d={d} fill='#FA9600' transform={MIRROR} style={delay(y)} />)}
        <polyline className='eridion-loader__part' points={RIVER} fill='none' stroke='#8CCFE9' strokeWidth='19' strokeLinecap='round' strokeLinejoin='round' style={delay(245)} />
        {STARS.map(([cx, cy, r]) => <circle key={cy} className='eridion-loader__part' cx={cx} cy={cy} r={r} fill='#D9F6FF' style={delay(cy)} />)}
        <path className='eridion-loader__part' d={ACHERNAR} fill='#D9F6FF' style={delay(747)} />
      </g>
    </svg>
  )
}

export default function Loader ({ visible = true }) {
  return (
    <div id='loader' style={{ opacity: visible ? 0.75 : 0 }}>
      <EridionEmblem />
    </div>
  )
}
