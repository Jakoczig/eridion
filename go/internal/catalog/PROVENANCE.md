# Bundled reference data

These bundled references describe item identities, stock equipment and historical labels. G4C uses the pinned numerical facts documented below. The catalogue loads embedded data.

- `shipyard.csv`, `outfitting.csv`, `material.csv`, `microresources.csv`, `commodity.csv` are exact
  copies of the corresponding `resources/data/edcd/fdevids/` source files.
- `modules.json` selects `symbol`, `ukName` (as `name`), `class`, `rating`, `mass`,
  `power`, and `ukDiscript` (as `description`) from every JSON file under
  `resources/data/edcd/coriolis/modules/`. Missing values remain null. Generation
  used the repository's existing bundled data; no network source was fetched.
- The historical `bundled_edcd_coriolis_reference` label predates G4C. Identified modules with pinned statistics now carry `pinned_edcd_coriolis_stock`. Journal engineering values remain separate from stock statistics.

The bundled snapshots may omit newer modules or labels. Unknown item symbols are
preserved; absent reference fields remain unknown.

G2M-A adds only the exact existing bundled `shipyard.csv` for human ship labels; it does not fetch or synthesize hull performance or license new ship imagery. Existing EDCD/FDevIDs attribution and repository third-party licensing continue to apply.

## G3I refresh (24 November 2026)

- `shipyard.csv`, `outfitting.csv`, `commodity.csv`, `material.csv` and `microresources.csv` are byte-identical to EDCD/FDevIDs revision `c7c29f7a13df543d4bc8b947eab29f88e06100fa` (the repository's default head when checked). The same bytes are kept in `resources/data/edcd/fdevids/`. Hashes, revision, check date and licence notes are recorded in `/upstream-sources.lock.json`; `TestUpstreamLockConformance` fails if any bundled copy drifts.
- Coverage before → after: 38 → 49 hulls (adds Python MkII, Type-8 Transporter, Mandalay, Cobra MkV, Corsair, Panther Clipper MkII, Type-11 Prospector, Caspian Explorer, Kestrel Mk II, Lynx Highliner, Anaconda Mk II); 1,068 → 1,243 module IDs (175 added, none removed, 23 changed: 3 hangar and 1 limpet relabels, 1 xeno scanner name/class/rating, 18 PowerPlay entitlement renumbers); commodities 256 → 270; microresources 79 rows with placeholder IDs → 196 with real IDs.
- 22 module symbols are shared by several numeric IDs (a standard module plus newer pre-built variants). They are listed and reviewed in `collisions-reviewed.txt`; the catalogue indexes outfitting by numeric ID first and keeps a symbol-to-candidates index, so a shared symbol is never collapsed (`catalog.ResolveModule`).
- `entitlement-review.csv` is a manual, evidence-backed review of entitlement availability for EDDN station publication. It is not upstream data and the refresh tool never writes it.
- Refresh only through `go run ./cmd/upstream-sources` (see `docs/testing/upstream-conformance.md`). FDevIDs carries no licence file; attribution to EDCD is retained in the README and the lock.
- `modules.json` (Coriolis-derived stock statistics) was not refreshed; its upstream revision was never recorded (lock status `unpinned`). Identifying a module does not imply statistics coverage for it.

### G3I review: per-ID availability review (2026-11-24)

`inventory-id-review.csv` is a manual ERIDION record, not upstream data. Until
1.0.2 it had a watermark, the highest ID in the catalogue reviewed before the
G3I refresh; see "EDDN availability by item" below. A blank or Horizons entitlement on a newer ID is not treated as
evidence of public stock: the refresh added Mk II reward modules and
pre-engineered variants that FDevIDs lists without an entitlement. Reviewed
rows: SCO frame shift drives sizes 2-7, ratings E-A, ordinary (Frontier Update
18.02 notes, https://www.elitedangerous.com/update-notes/4-0-18-02); Guardian
Nanite Torpedo Pylons and the Experimental Weapon Stabiliser excluded
(technology broker unlocks). Every other newer ID is unverified until reviewed.

## G4C stock-statistics audit (29 November 2026)

The Go catalogue uses `stock-stats.json` for exact-ID module records (908 at the time, 921 since 1.0.2). The generator compares the Coriolis journal symbol and numeric ID with the pinned FDevIDs row. It skips unmatched rows and IDs with conflicting numerical facts. The file covers 20 refinery bin capacities and 51 dedicated or multi-limpet controller capacities. An absent measurement stays unknown. Catalogue labels can still resolve through FDevIDs, and the inherited unpinned file supplies legacy descriptions and fallback labels only.

The route uses the independently generated `scripts/build/g4c-fsd-stock.json`. It contains 30 conventional drives, 30 regular SCO drives of sizes 2 to 7, five size 8 SCO drives (since 1.0.2), the size 8 Mk II SCO drive and five Guardian FSD boosters. `go/internal/fsdrange/fsd-reference.json` is an exact copy for the host model. The runtime verifies the resolved numeric ID with the symbol before using any figures. The pinned revision lists the Mk II without an `edID`, so the generator takes its identity from the pinned FDevIDs outfitting row with the same symbol (13 December 2026); its constants were checked against ten physical jumps and the game's reported maximum range. Prototype and pre-engineered variants without a verified matching stock record stay unknown. The pinned Coriolis source identifies underlying game data as Frontier intellectual property. The MIT license applies to the Coriolis code. G4C extracts numeric gameplay facts and identifiers and retains upstream attribution. [Coriolis revision](https://github.com/EDCD/coriolis-data/tree/0db9234b5b9ce8c939ea84133d7ce336eea88e27) · [Upstream licensing](https://github.com/EDCD/coriolis-data/blob/0db9234b5b9ce8c939ea84133d7ce336eea88e27/LICENSE.md)

Generate both files from the repository root and compare their SHA-256 digests to `upstream-sources.lock.json`. The generators use `git show` at the exact revision, so checkout branch changes do not affect the result.

```sh
node scripts/build/generate-fsd-reference.cjs /path/to/coriolis-data
node scripts/build/generate-stock-catalogue.cjs /path/to/coriolis-data
go -C go test ./internal/catalog -run TestUpstreamLockConformance
```

The range model uses EDSY's proportional fuel estimate and EDDI's documented Guardian and supercharge composition. Frontier's journal defines the event evidence and EDDI supplies a captured 4× neutron event and independent conventional/SCO data. Fuel forecasts remain estimates. Journal final engineering values take precedence. A missing final engineered FSD attribute leaves its forecast unknown. [EDSY model](https://github.com/taleden/EDSY/blob/bee2ebab24fd563b637c56a0a192a8b450887686/edsy.js#L818-L829) · [EDDI range model](https://github.com/EDCD/EDDI/blob/a3572ab7a3a541c4b1834738d1d85c6f69dd4202/DataDefinitions/Ship.cs#L728-L765) · [EDDI FSD attributes](https://github.com/EDCD/EDDI/blob/a3572ab7a3a541c4b1834738d1d85c6f69dd4202/DataDefinitions/Module.cs#L211-L298) · [Frontier journal](https://hosting.zaonce.net/community/journal/v37/Journal_Manual_v37.pdf)

## Game update 4.5 supplement (10 December 2026, reduced 31 December 2026)

`supplement-4-5.csv` is a manual ERIDION record about the modules added on 9 December 2026. Until the refresh below it also identified and named them, because the pinned list did not have them. EDCD/FDevIDs now lists and names them all, so the file only adds what that list does not have: mass, power and the ships a module is restricted to. A row applies only when ID and symbol both match the pinned row. EDDN publication does not read it.

Evidence labels:

- `live-id`: the symbol and numeric ID were seen together in station listings of game version 4.5.0.0 on the public EDDN relay (10 December 2026).
- `patch-notes`: the official 4.5.0.0 notes name the item.
- `edsy-figures`: mass and power are game facts read from EDSY's published data (https://edsy.org, by taleden; read again on 31 December 2026, unchanged). Values it does not have stay blank.

The supplement also marks which variants of a shared symbol did not exist before the update, so an older record with the large plasma accelerator or the 5A or 6A power plant keeps its standard meaning.

## 1.0.2 refresh (31 December 2026)

- All five CSV files are byte-identical to EDCD/FDevIDs revision `87e3d7922bf335ac20006fa4c30717937a359033` (default head when checked, latest commit covering game update 4.5). Coverage before and after: 49 to 50 ships (Copperhead `129051871`), 1,243 to 1,260 module IDs (17 added, none removed, 8 changed). `commodity.csv`, `material.csv` and `microresources.csv` did not change upstream.
- Three new shared symbols were reviewed in `collisions-reviewed.txt`: the large plasma accelerator and the 5A and 6A power plants each gained one Merc Gear variant.
- EDDN availability was not reviewed for the new 4.5 IDs, so a station snapshot that contains one is still withheld. The two cargo racks are excluded; see "EDDN availability by item".
- The upstream name of the two new power plants is "Heat Efficient Power Plant". The official notes call the item "Super Low Emissions Powerplant". The pinned name is shown; the difference is recorded here.
- `stock-stats.json`: 908 to 921 records, additions only. The Coriolis revision `0db9234b5b9ce8c939ea84133d7ce336eea88e27` is still its newest. It lists some modules without a numeric ID; a reviewed list in `scripts/build/generate-fsd-reference.cjs` (`identifiedBySymbol`) names the ones whose symbol belongs to exactly one pinned ID. A symbol with several IDs is never identified this way.
- `g4c-fsd-stock.json` and its copy `fsd-reference.json`: 66 to 71 records. The five size 8 SCO drives (`129036576` to `129036580`) were added. Their constants agree with EDSY, and the computed range agrees with the `MaxJumpRange` the game wrote in published Caspian Explorer loadouts.
- 906 stock records were compared with EDSY: 901 are equal. The five that differ keep the Coriolis value and are listed in `docs/compatibility/data-refresh-1.0.2.md`.

### Engineering blueprints (31 December 2026)

`src/service/data/edcd/coriolis/blueprints.json` and `src/service/data/material-uses.json` were built once from an unrecorded Coriolis revision of 2022. They now come from Coriolis revision `0db9234b5b9ce8c939ea84133d7ce336eea88e27` through `scripts/build/generate-engineering-data.cjs`, are pinned in the lock and replace the inherited files in the canonical build (`scripts/build/corrected-files.cjs`).

```sh
node scripts/build/generate-engineering-data.cjs /path/to/coriolis-data
```

- **Corrected:** the old builder kept one list of engineers per blueprint and let the last module type overwrite the others. Twelve blueprints are shared by module types with different engineers (nine for weapons, three for utility modules), so most of their engineers were missing. Each engineer now carries the module types and grades. The game writes the same blueprint name for an overcharged cannon and an overcharged multi-cannon, so `Weapon_Overcharged` has the engineers of both.
- **Added:** the engineers around Colonia, who were missing or incomplete in 77 of 80 blueprints, and grade 5 of the expanded FSD interdictor.
- **Reviewed corrections of the pinned revision** (EDCD/EDDI and Inara's public pages agree with each other and not with Coriolis): `ShieldCellBank_Rapid` grade 4 repeated grade 3; `Armour_Explosive` grade 3 lacked Zirconium. The generator stops if the pinned value it replaces ever changes.
- **Manifest scanner:** Coriolis gives it the engineers of the ship's sensors. EDDI and the Alioth wiki list the same engineers as for the wake scanner, which ERIDION uses.
- **Left out:** `CargoRack_IncreasedCapacity`, a module sold finished, without recipe or engineer.
- **Kept, sources disagree:** the chaff launcher recipe (EDDI lists Mechanical Scrap only), Petra Olmanova's grade 5 armour (not in EDDI), and Petra Olmanova for advanced missile racks (EDDI yes, Coriolis no).

Comparison sources, read on 31 December 2026 and not copied: EDCD/EDDI `2dd21ee240ebd0a619ca053490d154ac4ae36e19` (Apache-2.0) and jixxed/ed-odyssey-materials-helper `86d39651355f4fa5f0d826a9a332d6ea68b6a082` (MIT).

### EDDN availability by item (31 December 2026)

The refresh added the size 5 and 6 corrosion resistant cargo racks (`128957069`, `128957070`). Their numbers are older than the watermark and their entitlement is the generic Horizons one, so they were classified as ordinary stock. An independent review of the draft release found this before publication. They were the only two items that ever got past the watermark: every other row was compared with the catalogue reviewed in November.

- **Now:** `inventory-reviewed.csv` lists the 991 ordinary items of that catalogue by ID and symbol. It was generated once from the revision before the G3I refresh and is a manual record from then on. An item that is neither there nor in `inventory-id-review.csv` is unverified. The Python Mk II and its armour, reviewed by entitlement before, have rows of their own.
- **The racks are excluded,** as rewards that depend on the commander. Evidence: Frontier's post about the Rhea Disaster community goal ([official account, 15 July 2024](https://x.com/EliteDangerous/status/1812792503776489745)) names the size 6 rack as the reward for all participants. The post was read as quoted by a search engine, because the site refuses automated reading. EDSY marks sizes 5 and 6 as community goal rewards, Coriolis has no price for either, and players say the same ([October 2025](https://steamcommunity.com/app/359320/discussions/0/596288191849465821/)). No official note from November 2022 to 4.5.0.2 mentions them on sale. No official text was found for the size 5 rack.
- `upstream-sources refresh` now refuses to write both files. `inventory-id-review.csv` was missing in its list although the documentation named it.
