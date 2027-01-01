# ERIDION 1.0.2: correctness and game data

Corrections and a data refresh. No new features, no changed dependencies, and the production trust root is the one of 1.0.0. **Not published.** Prepared on 31 December 2026 from `main` `be5af76d`, the commit of 1.0.1.

## Contents

| # | Finding in 1.0.1 | Correction | Tests |
| --- | --- | --- | --- |
| B01 | **Confirmed.** The active charge (jet cone or FSD injection) was known and used for Spansh and route estimates. Ship Status and its live telemetry never read it | The host multiplies the whole ordinary range once and names the charge. A charge of unknown strength, or one the fitted drive cannot give, is reported and not applied | `supercharged_range_test.go`, `g4j-display-visual.cjs` |
| B02 | **Confirmed.** Module and ship lists were those of before game update 4.5. The blueprint list came from an unrecorded revision of 2022: engineers missing in 77 of 80 blueprints, two wrong recipes, one missing grade | New pinned revisions and a reproducible generator. Everything that changed, stays unknown or is disputed: [data report](../compatibility/data-refresh-1.0.2.md) | `supplement_test.go`, `fsdrange_test.go`, `engineering-data.test.cjs`, `update45-visual.cjs` |
| B03 | **Nothing newer upstream.** BioScan and ExploData are unchanged. One credit value was wrong | The algorithm and its criteria stay. Concha Biconcavis is corrected: [review](../testing/bioscan-conformance.md) | `bio_test.go`, `corrections_test.go` |

### Findings of the independent review of `8ddc4563`

| # | Finding | Correction | Tests |
| --- | --- | --- | --- |
| R01 | **Confirmed.** The corrosion resistant cargo racks 128957069 and 128957070 counted as ordinary stock for EDDN. Their IDs are lower than the highest one reviewed earlier, so the rule for new IDs passed them | Only an item that is on a reviewed list counts as ordinary stock, whatever its ID. The two racks were community goal rewards and are excluded: [evidence](../../go/internal/catalog/PROVENANCE.md). A refresh that adds an item without a review fails a test. Of 1,310 ships and modules, only these two changed | `inventory_review_test.go`, `public_inventory_test.go`, `station_test.go` |
| R02 | **Confirmed.** The planner took any engineer of a blueprint when none of the suitable ones was available | The module's type and its slot decide. A goal that no suitable engineer can do is listed as not assignable, with the reason. An unknown module is marked as not confirmed. Both routes and the warnings use the same decision | `engineering-planner.test.cjs`, `engineering_ship_test.go`, `update45-visual.cjs` |
| R03 | **Confirmed.** The data report did not say plainly what is missing | [What is current, what is not, and what has no source](../compatibility/data-refresh-1.0.2.md#what-is-current-what-is-not-and-what-has-no-source). There is no catalogue of Odyssey engineering. The category of the FSD Destabiliser Mine Launcher is wrong upstream and has no effect here | `engineering-experimentals.test.cjs`, `supplement_test.go` |
| R04 | Windows CI timeouts left no evidence | A browser suite that fails now prints its open and failed requests, refused browser commands, the host's exit status and error output, and times. Test code only. [Details](../maintenance/development-tools.md#diagnostics-of-the-browser-suites) | `browser-diagnostics.test.cjs` |

Three related defects were found during this work and corrected:

- **Goals of several ships in one list.** The wishlist kept the first ship it ever saw as the active one. Goals made while flying another ship were saved with the first, and were compared with the wrong modules. Goals now belong to the ship that is flown. Nothing is moved or deleted: older goals stay with the ship they were saved under, and the ship selector shows them.
- **Goals from the Blueprints page** had no type, and the planner ignored them. They count now, also those saved earlier.
- **Experimental effects.** Burst lasers were offered the effects of pulse lasers, seeker missile racks those of dumbfire racks, and torpedo pylons none.

What stays as it was: the ordinary range with fuel, cargo and engineering, the requests to Spansh (ordinary range and multiplier apart), provider consent and rate limits, and the wording that keeps predicted biology apart from confirmed finds.

## What only the maintainer can check

The tests simulate the game. In the real game, with the candidate of the reviewed commit:

Jump range
- [ ] **Neutron star.** Ship Status before the cone, after it, and after the jump. After the cone the range is four times the ordinary one (six times with the Caspian Explorer's own SCO drive) and close to the reach that the Galaxy Map shows. After arrival it is the ordinary range.
- [ ] A paired display shows the same three numbers without a touch.
- [ ] **White dwarf**, if one is near: 1.5 times, or three times with that Caspian drive.
- [ ] **FSD injection** of one grade: 25, 50 or 100 percent more, until the jump.
- [ ] Charge the drive, close ERIDION and open it again: the charge is still there. Log out of the game instead: it is gone.
- [ ] Change the ship while charged: the other ship has its ordinary range.
- [ ] Spansh, neutron plotter: the filled-in range is the ordinary one, also while charged.

Game data
- [ ] A ship with a stock size 8 SCO drive has a jump range that equals the game's.
- [ ] A Copperhead, or a ship with a module of the 4.5 update, shows the names of the game.
- [ ] **Blueprint of a weapon.** The engineers differ by weapon type and equal the engineer's own list in the game for one or two of them.
- [ ] Rapid charge shield cell bank grade 4 and blast resistant armour grade 3: the materials equal the game's.
- [ ] Material planner: a wishlist made with 1.0.1 is still there, if need be under another ship in the selector, and its engineer route is plausible.
- [ ] **Two ships.** Set a goal for a module of each ship. After changing ships in the game, the wishlist and the planner show the goals and modules of the ship that is flown. The goals of the other ship are still there when it is selected.
- [ ] A goal for a weapon that is no longer fitted in that slot is listed under "Cannot be assigned to an engineer" or as not confirmed, with the reason.
- [ ] Board a Nomad, if there is one: the planner keeps the modules of the ship it belongs to.
- [ ] Wishlist page, a burst laser, a seeker missile rack or a torpedo pylon: the offered experimental effects equal those at an engineer.

Biology
- [ ] Predicted species still say *possible* until they are sampled.
- [ ] If a Concha Biconcavis is sold: the base value of the receipt is 19,010,800 credits.

Update
- [ ] The update from an installed 1.0.1, on Windows and Linux.

## Publishing it

As for [1.0.1](hotfix-1.0.1.md#publishing-it), with 1.0.2 in its place and [notes-1.0.2.md](notes-1.0.2.md). No key ceremony and no change of `trust/root.json`; its SHA-256 stays `6f00a35546704e0c61a2c182bed2394506c5abbca1688dc0b03187be883dfc4f`.

## Known limits

- The multiplier of a charge comes from the journal's `BoostValue` or the kind of injection. ERIDION does not read the game's screen, so a charge from before the first journal entry of the session is unknown.
- Statistics of Merc Gear, materials of two new blueprint families and some symbols are unknown. The data report lists them.
- A goal without a slot, for a blueprint that several types of module share, goes to an engineer for a type that is fitted. The planner names the possible types. If none is fitted, it says that the module is not confirmed.
- A goal for another ship cannot be compared with that ship's modules, because ERIDION knows only those of the ship that is flown. Where it matters, the planner says so.
- A station list that contains a module without a review is not published to EDDN. That applies to the new 4.5 modules and the two cargo racks.
- There is no catalogue of suits, on-foot weapons and their modifications.

## Found and not changed

These are older than 1.0.2 and outside its purpose. They are listed for the maintainer to order.

| Finding | Where |
| --- | --- |
| **Two timeouts in Windows CI**, both directly after a test restarted its host: the launcher stayed on "Connecting to ERIDION…". The cause is unknown and the test was not changed. The new diagnostics should show it the next time | `scripts/testing/g4i-first-run-visual.cjs`, runs 52913948646 and 53042731533 |
| **One Go test timed out in Windows CI**: while the shared test fixture switched on the access for other devices, the answer took longer than the 3 seconds of the test's client. That request writes three files to disk and waits for each. This branch does not change that code, and the test passed 20 of 20 times on a busy Linux computer. The cause is unknown; the limit was not raised | `TestShipTelemetryMatchesFuelWarningAndSpansh`, run 53061207002 |
| The terminal's request for a session has no time limit, the launcher's has 10 seconds | `scripts/build/g4a-preview.cjs` |
| The module cards of the wishlist choose blueprints by name. They can offer one that the planner then refuses, such as a drive blueprint on an interdictor | `src/client/pages/eng/wishlist.js` |
| The Blueprints and Engineers pages notice a change of ship only after the wishlist or the planner was open | `src/client/pages/eng/` |
| Engineering, ship and mining pages do not refresh after a carrier jump | pages of the inherited client |
| Stations appear only for a system that was searched before the host had looked it up | `docs/release/hotfix-1.0.1.md`, known limits |
| The planner's lists of material traders and sources are fixed and unverified | data report |
| `upstream-sources diff` ends with a Go panic for a source without a bundled copy | `go/cmd/upstream-sources/main.go` |
| `TestRemoteCleanRestartAndPrivateHashes` can fail with `EOF` on a very busy computer | `go/internal/webapp/remote_test.go` |
| Old Node.js data files that the application does not contain are out of date | `src/service/data/edcd/fdevids/` |
