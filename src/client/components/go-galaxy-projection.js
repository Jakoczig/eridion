import { useRef } from 'react'
import { AtlasTiles, atlasExtents } from './go-atlas'
import { project } from '../lib/go-display-controller'
import { SpatialCanvas } from './go-spatial'
// These maps mount after the client bootstrap (React 17); IDs remain unique across overlays.
let projectionSerial = 0
const validPoint = p => p?.coordinates?.length === 3 && p.coordinates.every(v => Number.isFinite(v) && Math.abs(v) <= 1e6)
export function routeFrame (current, destination, full = atlasExtents) {
  if (!validPoint(current) || !validPoint(destination)) return full
  return Object.fromEntries(['x', 'y', 'z'].map((axis, i) => { const a = current.coordinates[i]; const b = destination.coordinates[i]; const span = Math.max(100, Math.abs(a - b) * 1.3); const center = (a + b) / 2; return [axis, [center - span / 2, center + span / 2]] }))
}
export function zoomFrame (frame, factor) { return Object.fromEntries(Object.entries(frame).map(([axis, [a, b]]) => { const half = Math.max(5, Math.min(1e6, (b - a) * factor / 2)); const center = (a + b) / 2; return [axis, [center - half, center + half]] })) }
export function panFrame (frame, axes, dx, dy) { const out = { ...frame }; for (const [axis, fraction] of [[axes[0], -dx], [axes[1], dy]]) { const [a, b] = frame[axis]; out[axis] = [a + (b - a) * fraction, b + (b - a) * fraction] } return out }
// Canonical density layout: fixed 100:8 edge panels, independent of selection.
export const projectionUnits = Object.freeze({ x: 100, y: 8, z: 100 })
export function panelLayout (width, height) {
  const { x, y, z } = projectionUnits
  const unit = Math.max(0.01, Math.min((width - 6) / (x + y), (height - 6) / (z + y)))
  return { width: unit * (x + y) + 6, height: unit * (z + y) + 6, gridTemplateColumns: `${x}fr ${y}fr`, gridTemplateRows: `${z}fr ${y}fr` }
}
export function fittedFrame (frame) {
  const unit = Math.max(...Object.entries(projectionUnits).map(([axis, units]) => (frame[axis][1] - frame[axis][0]) / units))
  return Object.fromEntries(Object.entries(projectionUnits).map(([axis, units]) => {
    const center = (frame[axis][0] + frame[axis][1]) / 2; const half = unit * units / 2
    return [axis, [center - half, center + half]]
  }))
}

// The face-on camera uses a true 1:1 X/Z light-year scale, independent
// of Y slice thickness. The thin edge panels represent the full Y slice
// at their own labeled axis scale (rather than shrinking the main camera).
export function mapCameraFrame (selection) {
  const span = Math.max(selection.x[1] - selection.x[0], selection.z[1] - selection.z[0])
  const result = { ...selection }
  for (const axis of ['x', 'z']) {
    const center = (selection[axis][0] + selection[axis][1]) / 2
    result[axis] = [center - span / 2, center + span / 2]
  }
  return result
}
export function Projection ({ axes, current, destination, searched, route = [], onSelect, frame, onPan, layers = [], atlas, showRoute = true, pixels = 320, pixelHeight, spatial = null, routeSegments = null, localGeometry = false, selectionFrame = null, clipSelection = true, keepNavigation = false }) {
  const drag = useRef(null); const clipID = useRef(null)
  if (!clipID.current) clipID.current = `galaxy-clip-${++projectionSerial}`
  const height = localGeometry ? 100 * (frame[axes === 'xy' ? 'y' : 'z'][1] - frame[axes === 'xy' ? 'y' : 'z'][0]) / (frame.x[1] - frame.x[0]) : axes === 'xy' ? 8 : 100
  const width = axes === 'yz' ? localGeometry ? 100 * (frame.y[1] - frame.y[0]) / (frame.x[1] - frame.x[0]) : 8 : 100
  const low = selectionFrame && project(['x', 'y', 'z'].map(a => selectionFrame[a][0]), axes, frame)
  const high = selectionFrame && project(['x', 'y', 'z'].map(a => selectionFrame[a][1]), axes, frame)
  const position = p => project(p?.coordinates, axes, frame)
  const markerPosition = p => !selectionFrame || (validPoint(p) && p.coordinates.every((v, i) => v >= selectionFrame['xyz'[i]][0] && v <= selectionFrame['xyz'[i]][1])) ? position(p) : null
  const linePoints = values => values.filter(Boolean).map(p => `${p.x * width},${p.y * height}`).join(' ')
  const clip = clipSelection && selectionFrame
  const markers = [['destination', destination, '#ffc631'], ['searched', searched, '#55e5ff'], ['current', current, '#39ff69']]
  function startDrag (event) {
    if (event.target.closest('[role="button"]')) return
    drag.current = { x: event.clientX, y: event.clientY }
    event.currentTarget.setPointerCapture?.(event.pointerId)
  }
  function endDrag (event) {
    if (!drag.current) return
    const rect = event.currentTarget.getBoundingClientRect()
    onPan?.(axes, (event.clientX - drag.current.x) / rect.width, (event.clientY - drag.current.y) / rect.height)
    drag.current = null
  }
  return (
    <figure className={`go-galaxy-plane go-galaxy-${axes}`}>
      <figcaption>{axes[0].toUpperCase()} / {axes[1].toUpperCase()}</figcaption>
      <svg
        data-projection={axes} viewBox={`0 0 ${width} ${height}`} preserveAspectRatio='xMidYMid meet'
        role='img' aria-label={`Galaxy ${axes.toUpperCase()} projection`}
        onPointerDown={startDrag} onPointerUp={endDrag} onPointerCancel={() => { drag.current = null }}
      >
        {clip && (
          <defs><clipPath id={clipID.current}><rect x={low.x * width} y={high.y * height} width={(high.x - low.x) * width} height={(low.y - high.y) * height} /></clipPath></defs>
        )}
        <g clipPath={clip ? `url(#${clipID.current})` : undefined}>
          {spatial
            ? <SpatialCanvas points={spatial} axes={axes} frame={frame} width={width} height={height} />
            : <AtlasTiles atlas={atlas} axes={axes} frame={frame} width={width} height={height} pixels={pixels} pixelHeight={pixelHeight} />}
          {showRoute && (
            <g className='go-galaxy-route' pointerEvents='none'>
              {(routeSegments || [null]).map((segment, i) => {
                const completed = segment?.completed === true
                const planned = segment?.planned === true
                const pairs = Array.isArray(segment) ? segment : segment?.points
                const line = linePoints(pairs ? pairs.map(coordinates => position({ coordinates })) : route.map(position))
                return (
                  <g key={i} data-route-leg={planned ? 'planned' : completed ? 'completed' : 'upcoming'}>
                    <polyline points={line} fill='none' stroke='#000' strokeOpacity='.45' strokeWidth='2.8' vectorEffect='non-scaling-stroke' />
                    <polyline points={line} fill='none' stroke={planned ? '#ffad44' : '#9fb8c9'} strokeOpacity={completed ? '.32' : '.65'} strokeDasharray={planned ? '5 4' : completed ? '3 3' : undefined} strokeWidth='1.1' vectorEffect='non-scaling-stroke' />
                  </g>
                )
              })}
              {route.slice(0, 256).map((point, i) => {
                const p = markerPosition(point)
                return p && <circle key={i} data-marker='waypoint' data-axes={axes} data-position={`${p.x},${p.y}`} cx={p.x * width} cy={p.y * height} r='.22' fill='none' stroke='#b8cbd5' strokeWidth='.7' vectorEffect='non-scaling-stroke' />
              })}
            </g>
          )}
          {layers.map((point, i) => {
            const p = markerPosition(point)
            return p && (
              <g key={i} role='button' tabIndex={0} aria-label={point.name} onClick={() => onSelect(point)} onKeyDown={e => { if (e.key === 'Enter') onSelect(point) }}>
                <circle cx={p.x * width} cy={p.y * height} r={axes === 'xz' ? 0.45 : 0.4} fill={point.category === 'nebula' ? '#b988ff' : '#55dfff'} />
                <title>{point.name} · {point.source}</title>
              </g>
            )
          })}
          {markers.map(([kind, point, color]) => {
            const p = keepNavigation && kind !== 'searched' ? position(point) : markerPosition(point)
            return p && (
              <g key={kind} data-marker={kind} data-axes={axes} data-position={`${p.x},${p.y}`} role='button' tabIndex={0} aria-label={`${kind}: ${point.name}`} onClick={() => onSelect?.(point)} onKeyDown={e => { if (e.key === 'Enter') onSelect?.(point) }}>
                <circle cx={p.x * width} cy={p.y * height} r={kind === 'current' ? 1.1 : 0.8} fill={color} stroke='#000' strokeWidth='.2' />
                <title>{point.name} · {point.source}</title>
              </g>
            )
          })}
        </g>
      </svg>
    </figure>
  )
}
