import { useEffect, useState } from 'react'
import { canReturnFromFlightMap, eventListener, getFlightAccountEpoch, getFlightNavigationContext, returnFromFlightMap, sendEvent, useSocket } from 'lib/socket'
import Layout from 'components/layout'
import Panel from 'components/panel'
import GoGalaxy from 'components/go-unified-galaxy'
import { useRead } from 'components/panels/g4d/shared'
import { NavPanelNavItems } from 'lib/navigation-items'
import styles from './g4e-galaxy.module.css'

const navigation = NavPanelNavItems('Galaxy Map').filter(item => item.type !== 'SEARCH')

// Canonical page transitions unmount the renderer. Keep manual inspection for
// this display only, and discard it when the host changes commander.
let inspection
let accountEpoch

export default function NavGalaxyPage () {
  const { connected, active, ready } = useSocket()
  const [flight, setFlight] = useState(null)
  const [epoch, setEpoch] = useState(accountEpoch)
  const activePlan = useRead('getGoFieldView')
  const planId = activePlan.data?.state !== 'module_disabled' ? activePlan.data?.plan?.id : undefined
  const itinerary = useRead('getGoItinerary', { id: planId }, !!planId)

  useEffect(() => {
    if (!connected) return
    function syncAccount (nextEpoch) {
      if (nextEpoch == null || nextEpoch === accountEpoch) return
      accountEpoch = nextEpoch
      inspection = undefined
      setEpoch(accountEpoch)
    }
    syncAccount(getFlightAccountEpoch())
    setFlight(getFlightNavigationContext())
    const offContext = eventListener('goNavigationContextChanged', setFlight)
    const offAccount = eventListener('accountEpoch', next => syncAccount(next?.epoch))
    return () => { offContext(); offAccount() }
  }, [connected])

  return (
    <Layout connected={connected} active={active} ready={ready}>
      <Panel className={styles.panel} navigation={navigation} layout='full-width'>
        <div className={styles.map} data-g4e-galaxy>
          {connected && flight && !flight.compact && (
            <GoGalaxy
              key={epoch}
              canonical
              itinerary={itinerary.data}
              context={flight.navigation}
              policy={flight.policy}
              sendEvent={sendEvent}
              inspection={inspection}
              onInspection={rememberInspection}
              onReturn={canReturnFromFlightMap() ? returnFromFlightMap : undefined}
            />
          )}
        </div>
      </Panel>
    </Layout>
  )
}

function rememberInspection (next) {
  const point = next.searched
  // Consent can change in the launcher while this route is unmounted.
  const community = point?.source === 'EDSM' || point?.coordinatesSource === 'EDSM'
  inspection = community ? { ...next, searched: null, searchedQuery: null } : next
}
