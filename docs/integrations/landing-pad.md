# LandingPad docking guidance

LandingPad shows the canonical DAEDALUS pad overlay for the selected commander. There is no host setting: the header button on each display is the only switch for that display's overlay (on by default). The existing Go journal reader supplies witnessed, live `DockingGranted` events. The main display and each authenticated paired display receive the same station label, pad number and verified layout. A reconnect receives an assignment only while it remains current.

`DockingRequested` alone shows nothing. A grant shows the layout and pad at once and stays through the approach; Status snapshots, the docking computer's music and unrelated events do not affect it. A replacement grant updates it. The host clears the assignment on `Docked`, `DockingCancelled`, `DockingDenied`, `DockingTimeout`, travel, shutdown, death, and session or commander changes. There is no time limit.

Until 13 December 2026, a hidden host module switch (disabled by default, with its control only in the Maintenance tools) blocked every grant, and a grant expired after two minutes. Both are removed. A disabled record stored by an older profile is ignored. The local diagnostics log records each accepted grant (layout and pad), each grant that is not shown (with the reason), and each clearing (with the reason), without the station name.

| Journal evidence | Diagram |
| --- | --- |
| `Bernal`, `Coriolis`, `Orbis`, `AsteroidBase`, `Ocellus`, `Dodec` | Canonical starport interior, pads 1–45. |
| `FleetCarrier` | Fleet carrier, pads 1–16. The pinned reference classifies a four-character callsign as a squadron carrier. ERIDION accepts that shape only for uppercase ASCII letters and digits. |
| `SquadronCarrier` or the supported squadron callsign shape on `FleetCarrier` | Squadron carrier, pads 1–32, ordered across two bays. |
| `ColonisationShip`, or `SurfaceStation`/`Unknown`/missing type with a documented colonisation ship symbol or MarketID | Colonisation ship, pads 1–16. Its numbering differs from a fleet carrier for pads 14–16. |
| Outpost, planetary port, settlement, other station type, or pad outside the verified layout | The recorded pad is shown when available, with **Docking layout unknown**. A generic outpost or settlement type gives no reliable pad arrangement. |

The behavior and numbering reference is Bernd Lohmüller and contributors’ [LandingPad v2.6.0](https://github.com/bgol/LandingPad/releases/tag/v2.6.0), published 2026-10-11. The tag and default HEAD were both verified on 2026-11-30 at `3029c0a4c9eda80fc32da7aaa56f308463d2e7d6`. The project publishes [GPL v2 terms](https://github.com/bgol/LandingPad/blob/3029c0a4c9eda80fc32da7aaa56f308463d2e7d6/LICENSE). The integration uses the inherited DAEDALUS renderer and the reference's observable pad numbering and layout facts. The upstream program and assets are absent from the build and runtime.

| Evidence reviewed | SHA-256 of raw bytes |
| --- | --- |
| [Journal handling and station classification](https://github.com/bgol/LandingPad/blob/3029c0a4c9eda80fc32da7aaa56f308463d2e7d6/load.py) | `d312f9fc37ef77c5941c838a1fa00a40ac68f60d1682ab42fa60fd96daa28595` |
| [Carrier pad arrangements](https://github.com/bgol/LandingPad/blob/3029c0a4c9eda80fc32da7aaa56f308463d2e7d6/lpads/fleetcarrier.py) | `ec3ca7cf22a238e2cfbc69604155bc3a68cc39a93eb9eed7ad4d2930ca53401b` |
| [Starport pad arrangement](https://github.com/bgol/LandingPad/blob/3029c0a4c9eda80fc32da7aaa56f308463d2e7d6/lpads/starport.py) | `bfb510f2f2e382de0ce0a136a7c65881d8459ca6eef06118709849de372b56a8` |
| [License](https://github.com/bgol/LandingPad/blob/3029c0a4c9eda80fc32da7aaa56f308463d2e7d6/LICENSE) | `ead06c5e9b243275923928f60659a759507ab7ce56abebdefbcf6fcd22dba96c` |

Automated coverage exercises the physical Ray Gateway and Kolmogorov City sequences of 13 December, live-versus-replayed evidence, clearing transitions, unsupported geometry and main/paired display agreement. Physical gameplay acceptance covers orientation and assigned pad alignment in the supported classes, along with the fallback on outposts and settlements.
