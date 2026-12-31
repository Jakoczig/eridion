# ERIDION 1.0.1: reliability hotfix

Corrections of defects inherited from ICARUS Terminal, found by the audit of its open issues. No new features, no changed dependencies, and the production trust root is the one of 1.0.0. **Not published.** Prepared on 31 December 2026 from `main` `b3ebefe3`.

## Findings

| # | Finding in 1.0.0 | Correction | Tests |
| --- | --- | --- | --- |
| 1 | **Confirmed.** A station record without `otherServices` stopped the system map with a `TypeError` | Missing optional fields are accepted; unknown services stay unknown | `system-map.test.js`, `system-map-view.test.js`, browser suite |
| 2 | **Confirmed.** All barycentres were drawn as one group, and one between a body and its star or planet was dropped | One group for each that orbits no star or planet. Beneath a star or planet, bodies stay where they were, and each barycentre is a named line along its bodies on the map and a heading above them in the list. Nesting is kept | the same, and `corrected-files.test.cjs` |
| 3 | **Confirmed.** A scanned moon disappeared while its planet was not scanned | The planet is shown as not scanned, without invented properties, until its scan takes that place | the same |
| 4 | **Confirmed.** Stations were given a parent by their distance alone | Stations have a group without an orbit | the same |
| 5 | **Confirmed.** Navigation Map and List did not refresh after `CarrierJump`, `SAAScanComplete`, `FSSDiscoveryScan` or `FSSAllBodiesFound`. A late answer could bring an older system back, a hyperspace jump closed a system the player had opened, and the exit control never appeared | Both pages listen to the notices that the host already sends and read its local records again. One reader decides which system is shown and drops outdated answers | `system-view.test.cjs`, `legacy_navigation_state_test.go`, browser suite |
| – | **Not present.** Dependence on EDSM in undiscovered systems, or when it is off, empty, slow or down | None needed; now tested | `navigation_refresh_test.go`, browser suite |

The browser suite is `scripts/testing/navigation-visual.cjs`. The journal events of finding 5 are deliberately not added to the entries that the host passes on to pages: its notice `g4aSurveyChanged` covers them, also for a display that was hidden meanwhile.

Three visible details follow from the corrections. Stars around a common barycentre name it (*orbits barycentre 0*), and the bodies around both stars stand under *Barycentre 0* instead of *Additional Objects*. The percentage on the map is now the journal's, scanned bodies of those the system reported, and says *SCAN* instead of *EDSM*. A system the player opened stays open on arrival elsewhere; before, a hyperspace jump closed it.

## What only the maintainer can check

The tests simulate the game, EDSM and both displays. In the real game, with the candidate of the reviewed commit:

- [ ] **Carrier jump while docked.** Main window on Navigation › Map, a paired display on List. Both show the new system after the jump, without a touch, and nothing is plotted or typed in the game.
- [ ] The same with two windows on two monitors, one of them minimised during the jump: it shows the new system when it is restored.
- [ ] **Undiscovered system.** Honk, FSS until complete, map one body. Map and List fill by themselves; the map ends with *System scanned*.
- [ ] A moon scanned before its planet is visible, and the planet's place says *Not scanned* until its scan.
- [ ] A system with several stars and barycentres looks right compared with the game's system map: which stars, planets and moons form pairs. The numbers of barycentres are those in the game's journal.
- [ ] **Populated system** with EDSM's permission on: plot a route to one and search for it before the jump. The map draws, and stations are in their own group.
- [ ] A searched system stays during a jump; the exit button leads back to the current one.
- [ ] Unplug the network, or switch EDSM off: everything above except stations still works.
- [ ] **The update** from an installed 1.0.0 to 1.0.1, on Windows and Linux. It is the first update between two stable versions.

## Publishing it

[release-day.md](release-day.md), parts B to D, with 1.0.1 in place of 1.0.0. What differs:

- No key ceremony and no change of `trust/root.json`. Its SHA-256 stays `6f00a35546704e0c61a2c182bed2394506c5abbca1688dc0b03187be883dfc4f`.
- The release notes are [notes-1.0.1.md](notes-1.0.1.md).
- The new `targets` list is made in the **current** updates folder, so that its number is above every list that was ever accepted.
- The README, and `PUBLISHED` in `tests/build/release-statements.test.cjs`, name 1.0.1 only in the pull request after the publication.
- Services are told the new version number. An approval at Inara or EDDN may be bound to a version.

## Known limits

- While only one body around a barycentre is known, the planets after it can stand slightly further to the right, to leave room for the name. Otherwise planets keep their places. Rows with barycentres are taller, and the bodies around one barycentre always stand next to each other.
- The host's own lookup of the current system reads bodies only. Stations appear for a system that was searched before the host had looked it up.
- Stations without a known distance, and types the map has no symbol for (fleet carriers, construction sites), are not drawn.
- The surveys of the last eight systems are kept for looking back.
- Engineering, ship and mining pages still refresh on arrivals by jump or login only.
