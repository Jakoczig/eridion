# ERIDION 1.0.2: correctness and game data

Corrections and a data refresh. No new features, no changed dependencies, and the production trust root is the one of 1.0.0. **Not published.** Prepared on 31 December 2026 from `main` `be5af76d`, the commit of 1.0.1.

## Contents

| # | Finding in 1.0.1 | Correction | Tests |
| --- | --- | --- | --- |
| B01 | **Confirmed.** The active charge (jet cone or FSD injection) was known and used for Spansh and route estimates. Ship Status and its live telemetry never read it | The host multiplies the whole ordinary range once and names the charge. A charge of unknown strength, or one the fitted drive cannot give, is reported and not applied | `supercharged_range_test.go`, `g4j-display-visual.cjs` |
| B02 | **Confirmed.** Module and ship lists were those of before game update 4.5. The blueprint list came from an unrecorded revision of 2022: engineers missing in 77 of 80 blueprints, two wrong recipes, one missing grade | New pinned revisions and a reproducible generator. Everything that changed, stays unknown or is disputed: [data report](../compatibility/data-refresh-1.0.2.md) | `supplement_test.go`, `fsdrange_test.go`, `engineering-data.test.cjs`, `update45-visual.cjs` |
| B03 | **Nothing newer upstream.** BioScan and ExploData are unchanged. One credit value was wrong | The algorithm and its criteria stay. Concha Biconcavis is corrected: [review](../testing/bioscan-conformance.md) | `bio_test.go`, `corrections_test.go` |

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
- [ ] Material planner: a wishlist made with 1.0.1 is still there, and its engineer route is plausible.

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
- The wishlist has no weapon type. For a shared weapon blueprint its engineer route may therefore name an engineer of another weapon type; the blueprint page and the fitted module show the right ones.
- New 4.5 modules are not in the inventory that may be published to EDDN.

## Found and not changed

These are older than 1.0.2 and outside its purpose. They are listed for the maintainer to order.

| Finding | Where |
| --- | --- |
| Engineering, ship and mining pages do not refresh after a carrier jump | pages of the inherited client |
| Stations appear only for a system that was searched before the host had looked it up | `docs/release/hotfix-1.0.1.md`, known limits |
| The planner's lists of material traders and sources are fixed and unverified | data report |
| `upstream-sources diff` ends with a Go panic for a source without a bundled copy | `go/cmd/upstream-sources/main.go` |
| `TestRemoteCleanRestartAndPrivateHashes` can fail with `EOF` on a very busy computer | `go/internal/webapp/remote_test.go` |
| Old Node.js data files that the application does not contain are out of date | `src/service/data/edcd/fdevids/` |
