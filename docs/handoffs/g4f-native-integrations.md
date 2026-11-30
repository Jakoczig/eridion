# G4F native integrations and exploration corrections

This branch is stacked on draft PR #38 at `85e72845a3f44d1e28906b4f45b23bec2e162053`. It keeps the original DAEDALUS routes, Go journal ingestion, SQLite writer, signed Galaxy Painter atlas, provider settings and media controls. The maintainer's priority correction brief supersedes device pairing for the canonical LAN server.

## Integration ledger

| Integration | Implementation | Remaining evidence |
| --- | --- | --- |
| Spansh route planning | Native, deliberate submission, shared host budget, one commander job, bounded result polling, cancellation, typed steps and reviewed itinerary activation. Galaxy Map draws a separate planned line. Route shows the game target and game NavRoute destination independently. | Automated runs use fixed synthetic responses. Exact, Fleet Carrier and Trade stay on the official website/CSV workflow pending complete, permitted input and result contracts. Verify the supported modes in physical gameplay. |
| LandingPad | The original overlay consumes the witnessed assigned pad and verified layouts. Unproven outpost, planetary and settlement diagrams display the reported pad with layout unknown. | Physical orientation and pad alignment checks. [Layout provenance](../integrations/landing-pad.md) |
| Button Pane | Binding-aware Windows AMD64 pilot for landing gear and preparing a next system in the Galaxy Map. Fresh Status or exact matching NavRoute can confirm the result. Linux retains binding inspection and manual plotting. | The pilot performs search/select/plot in game. Native input is local-only in the canonical LAN profile. Physical Windows foreground, key release and game-state verification remain open. [Control contracts](../integrations/g4f-host-controls.md) |
| Local activity | Owner-scoped evidence in Missions, Local Activity and Powerplay. Category, faction, system address, journal observation, amount, evidence qualifier and verified tick or UTC period remain separate. The owner can explicitly export the bounded page. | No outbound BGS-Tally reporting or causal estimate of influence change. Granting new paired-equivalent private history, if ever approved, would require a distinct read-only scope for the selected commander, bounded filters and revocation. Keep exports and unrestricted queries on the host. [BGS-Tally reference at its pinned revision](https://github.com/aussig/BGS-Tally/tree/3a15d9738fee2cddcc2bb0ddc0823cf10615ae66) |
| Modern Overlay | Reviewed against the roadmap's later presentation entry. LandingPad uses its established native event and original display overlay. | A possible separate overlay would show timed docking, next-itinerary and contextual BioScan cards using existing Go events. Scope approval is still needed. The proposal requires zero hidden polling and separate platform windows. [Upstream reference](https://github.com/SweetJonnySauce/EDMCModernOverlay) |
| Trade and community | Exact fresh buy/sell quotes remain the Two-market comparison. The official Spansh trade site remains the multi-stop workflow. Public links remain for FCOC and PTN. | Native multi-stop trade needs an exact station/market, pad, freshness, supply, demand, cargo and cost contract. Public references revealed no supported, permitted live feed. [Spansh trade](https://spansh.co.uk/trade) · [FCOC](https://inara.cz/elite/squadron/7636/) · [PTN](https://pilotstradenetwork.com/) |
| Astronomical data | A single exact-ID SQLite cache stores bounded normalized fields with separate body rows and provenance. The host can read cached records after restarts, including stale astronomy. Market and faction expiry remain independent. Cache settings expose 1, 5 and 20 GB plus explicit unlimited mode. | The limit measures serialized normalized data. SQLite may retain reusable free pages inside the shared database, so file length also reflects private data, indexes, reusable pages and WAL. Automatic production whole-route enrichment remains gated on provider limits and cache permissions. [Provider comparison](../integrations/g4f-exploration-sources.md) |
| Exploration and surface tracking | System renders the same native criteria as Biologicals, with separate witnessed species, plausible and uncertain predictions. This can run using Scan evidence before landing. Local region and nebula criteria use pinned references. Active surface radar uses validated coordinates, body radius, heading and correlated sample locations. | A journal sample does not contain its own exact coordinate. The tracker uses time-adjacent Status evidence where proven and omits spacing across evidence gaps. Physical sample movement, resumed sessions and all surface transitions remain to be checked. |
| LAN displays | Disabled by default. Local launcher can bind the display service to a selected private IPv4 interface. Browsers on that subnet connect directly. Existing TLS material and old pairing settings stay intact. Disable closes existing sockets. | The LAN transport uses HTTP and is intended for a trusted private network. The host performs game input and all sensitive management locally. Verify two physical devices and the host firewall before use. |

## Spansh planning contracts

The public OpenAPI documents system, body and station references. Planner jobs are a separate contract observed in first-party website code and corroborated with pinned community clients. No provider jobs were submitted while developing this branch. Current public terms do not publish a stable planner quota or SLA.

| Mode | Implementation |
| --- | --- |
| Neutron Router | POST `/api/route` with origin, destination, range, efficiency, multiplier and optional via systems |
| Galaxy / Exact Plotter | Website/CSV |
| Fleet Carrier | Website/CSV |
| Trade | Website/CSV |
| Tourist | POST `/api/tourist/route` with ordered waypoints, optional destination and return flag |
| Road to Riches | POST `/api/riches/route` with bounded discovery controls |
| Ammonia Worlds | Same richness family, explicit ammonia class |
| Earth-like Worlds | Same richness family, explicit Earth-like class |
| Rocky / Metal Worlds | Same richness family, rocks and high-metal-content classes |
| Exobiology | POST `/api/exobiology/route`, typed objectives and exact body identity where supplied |
| Colonisation | POST `/api/colonisation/route`, bounded origin/destination results |

Results use the shared fixed-host `GET /api/results/{job}` operation. The host locally cancels polling and suppresses superseded results. The website and imported CSV remain available independent of launcher consent. [Spansh OpenAPI](https://docs.spansh.co.uk/) · [SpanshTools technical reference](https://github.com/wuuthradd/EDMC-SpanshTools/blob/c64ee2b8480b521e0c633b212133b81188d8b8ff/SpanshTools/plotters.py) · [HUDnopy technical reference](https://github.com/AlonsoLP/HUDnopy/wiki/Spansh-and-Commander-Tools)

First-party planner request evidence was retrieved on 2026-11-30 from the official website [JavaScript asset](https://spansh.co.uk/assets/elite-dangerous-gui-ed88bd8e177ecf4fc6b6480eae2d0277.js), SHA-256 `0c3e7c734c30724ff2afd2d07701120894a73388eccc4d7f5e20dc7f49ceca15`. The shipped adapter implements validated request and result shapes independently. No upstream web or plugin code is bundled.

## Platform and permission matrix

| Capability | Launcher | Main display | Canonical LAN gameplay |
| --- | --- | --- | --- |
| Provider/account setup, cache clearing and LAN server controls | Local owner | Hidden | Denied |
| Consented public system lookup and deliberate Spansh planning | Sets consent | Shared host jobs | Shared host jobs |
| Game NavRoute, active itinerary, docking and current exploration | Module settings | Scoped gameplay | Scoped gameplay |
| Private BGS activity, exports and arbitrary history | Administration plus bounded owner views | Owner views | Denied |
| Surface position and sample evidence | Enable LAN explicitly | Current tracked body and cycle | Current tracked body and cycle |
| Native input | Separate opt-in and cancel | Windows AMD64 gated pilot, Linux read-only | Disabled |

The CI artifacts attach native Windows/Linux build identities, hashes and synthetic browser screenshots to the exact PR head. Physical acceptance is tracked separately. [Gameplay checklist](../testing/g4f-physical-gameplay.md)
