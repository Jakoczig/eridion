import { CommanderOverview, CommunityGoals, SessionSummary, WingCrew } from './commander'
import { ButtonPane, ExplorationLog, LocalActivity, Missions, NeutronPlotter } from './field'
import { FleetCarrier, FleetManager, ShipStatistics } from './ships'
import { CommunityReference, Trade } from './trade'
import { styles, useAccountEpoch } from './shared'

const pages = {
  '/cmdr/overview': ['Commander overview', CommanderOverview],
  '/cmdr/session': ['Session Summary', SessionSummary],
  '/cmdr/community-goals': ['Community Goals', CommunityGoals],
  '/cmdr/wing': ['Wing & Crew', WingCrew],
  '/controls/button-pane': ['Custom Button Pane', ButtonPane],
  '/exploration/log': ['Exploration Log', ExplorationLog],
  '/missions/overview': ['Missions', Missions],
  '/missions/local-activity': ['Local Activity Advisor', LocalActivity],
  '/nav/neutron-plotter': ['Neutron Route Plotter', NeutronPlotter],
  '/ship/carrier': ['Fleet Carrier', FleetCarrier],
  '/ship/fleet': ['Fleet Manager', FleetManager],
  '/ship/stats': ['Ship Stats', ShipStatistics],
  '/trade/commodities': ['Commodities', Trade],
  '/trade/routes': ['Trade Routes', Trade, { comparison: true }],
  '/trade/fcoc': ['FCOC Integration', CommunityReference, { kind: 'fcoc' }],
  '/trade/ptn': ['PTN Integration', CommunityReference, { kind: 'ptn' }]
}

export default function G4DPanel ({ route }) {
  const epoch = useAccountEpoch()
  const [title, Content, props] = pages[route]
  return (
    <section className={styles.page} data-g4d-route={route}>
      <h2>{title}</h2>
      <Content key={epoch} {...props} />
    </section>
  )
}
