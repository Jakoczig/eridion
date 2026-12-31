import SystemMapObject from 'components/panels/nav/system-map/system-map-object'

// A barycentre is known by its number only: a line along the objects around it
function SystemMapBarycentre ({ barycentre: { bodyId, name, _x1, _x2, _y1, _y2, _labelY }, vertical = false }) {
  return (
    <g className='system-map__barycentre' data-barycentre={bodyId} pointerEvents='none'>
      <path
        d={vertical ? `M${_x2} ${_y1}H${_x1}V${_y2}H${_x2}` : `M${_x1} ${_y2}V${_y1}H${_x2}V${_y2}`}
        fill='none'
        stroke='var(--color-system-map-line)'
        strokeWidth='50'
        opacity='0.5'
      />
      <text className='system-map__planet-distance-text' x={_x1} y={_labelY}>{name}</text>
    </g>
  )
}

export default function SystemMapStar ({ star, setSystemObject }) {
  if (star.type === 'Null' && (!star._children || star._children.length === 0)) return null

  let useLargerViewBox = false
  if (star.rings) useLargerViewBox = true
  if (star.subType === 'Neutron Star') useLargerViewBox = true
  if (star?.subType?.startsWith('White Dwarf')) useLargerViewBox = true
  if (star.subType === 'Black Hole') useLargerViewBox = true

  // Modify subType to include full spectral class where known and matches
  // e.g. display 'B7 (Blue-White) Star' instead of just 'B (Blue-White) Star'
  let starDescription = star?.description ?? star?.subType
  if (star?.subType && star?.spectralClass && String(star?.subType?.charAt(0) + star?.subType?.charAt(1)).trim() === star?.spectralClass?.charAt(0)) {
    starDescription = <>{star.subType.replace(star.subType.charAt(0), star.spectralClass)}</>
  }

  // A group around a barycentre, or of objects whose orbit is not known, has no
  // star to show
  const hasIcon = star.type !== 'Null'

  return (
    <div
      className='system-map__planetary-system'
      data-stellar-objects-horizontal={star._children.length}
      data-stellar-objects-vertical={star._maxObjectsInOrbit}
    >
      <div
        onClick={() => { if (star.type !== 'Null') setSystemObject(star) }}
        className={`system-map__planetary-system-star ${hasIcon ? 'system-map__planetary-system-star--icon' : ''}`}
      >
        {hasIcon &&
          <div className='system-map__planetary-system-star-icon'>
            <svg viewBox={useLargerViewBox ? '-4500 -4500 8500 8000' : '-2500 -2500 5000 5000'} preserveAspectRatio='xMinYMid meet'>
              <SystemMapObject systemObject={star} setSystemObject={setSystemObject} labels={false} />
            </svg>
          </div>}
        <h2>
          <span className='fx-animated-text' data-fx-order='5'>
            {star.type !== 'Null'
              ? '' // <i className='icon daedalus-terminal-star' />
              : <i className='icon daedalus-terminal-system-bodies' />} {star.name}&nbsp;&nbsp;
          </span>
        </h2>
        <h3>
          <span className='fx-animated-text text-primary' data-fx-order='6'>
            {starDescription}{star.type === 'Star' && star._orbits && `${starDescription ? ', ' : ''}orbits ${star._orbits}`}
          </span>
        </h3>
        {star.numberOfPlanets > 0 &&
          <h4>
            <span className='fx-animated-text text-primary' data-fx-order='7'>
              {star.numberOfPlanets === 1 ? '1 orbiting body found' : `${star.numberOfPlanets} orbiting bodies found`}
            </span>
          </h4>}
        {star.numberOfPlanets === 0 &&
          <h4>
            <span className='fx-animated-text text-primary text-muted' data-fx-order='7'>
              No orbiting bodies found
            </span>
          </h4>}
      </div>
      {star._children && star._children.length > 0 &&
        <div className='system-map__planetary-system-map' style={{ opacity: 1 }}>
          <svg
            viewBox={star._viewBox.join(' ')}
            preserveAspectRatio='xMinYMid meet'
          >
            {!star.nonspatial &&
              <line
                x1={star._children[0]._x}
                y1={star._children[0]._y}
                x2={star._children[star._children.length - 1]._x}
                y2={star._children[star._children.length - 1]._y}
                stroke='var(--color-system-map-line)'
                strokeWidth='125'
                opacity='0.25'
              />}
            {star._barycentres?.map(barycentre => <SystemMapBarycentre key={`${barycentre.level}_${barycentre.first}`} barycentre={barycentre} />)}
            {star._children.map((systemObject, i) =>
              <g key={`system-map-object_${star.name}_${star.id ?? star.bodyId ?? 'star'}_${systemObject.id ?? systemObject.bodyId ?? i}`}>
                {systemObject._children && systemObject._children.length > 0 &&
                  <line
                    x1={systemObject._x}
                    y1={systemObject._y}
                    x2={systemObject._children[systemObject._children.length - 1]._x}
                    y2={systemObject._children[systemObject._children.length - 1]._y}
                    stroke='var(--color-system-map-line)'
                    strokeWidth='75'
                    opacity='0.25'
                  />}
                {systemObject._barycentres?.map(barycentre => <SystemMapBarycentre key={`${barycentre.level}_${barycentre.first}`} barycentre={barycentre} vertical />)}
                <SystemMapObject systemObject={systemObject} setSystemObject={setSystemObject} parentSystemObject={star} />
                {(systemObject?._children ?? []).map((itemInOrbit, j) =>
                  <SystemMapObject key={`system-map-object_${itemInOrbit.id ?? itemInOrbit.bodyId ?? j}`} systemObject={itemInOrbit} setSystemObject={setSystemObject} />
                )}
              </g>
            )}
          </svg>
        </div>}
    </div>
  )
}
