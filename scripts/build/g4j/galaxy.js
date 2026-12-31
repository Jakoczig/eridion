import { useEffect, useState } from 'react'
import { eventListener, getFlightNavigationContext } from 'lib/socket'

// 19 December (maintainer request): whether the host offers the Galaxy Map
// (launcher › Galaxy Map › Enable Galaxy Map). With the map off every
// terminal hides the Galaxy Map subpage, leaves it, never opens it
// automatically and greys out its flight options; Navigation itself stays.
// Until the first navigation context arrives nothing is hidden on a guess.
export const galaxyPath = '/nav/galaxy'

export function galaxyAvailable (context = getFlightNavigationContext()) {
  return context?.policy?.galaxyMap !== false
}

export function isGalaxyItem (item) {
  const url = typeof item?.url === 'string' ? item.url : item?.url?.pathname
  return url === galaxyPath
}

export function useGalaxyAvailable () {
  const [available, setAvailable] = useState(true)
  useEffect(() => {
    setAvailable(galaxyAvailable())
    return eventListener('goNavigationContextChanged', context => setAvailable(galaxyAvailable(context)))
  }, [])
  return available
}
