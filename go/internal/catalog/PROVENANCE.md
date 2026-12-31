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

`inventory-id-review.csv` is a manual ERIDION record, not upstream data. Its
watermark (129001930) is the highest ID in the catalogue reviewed before the
G3I refresh. A blank or Horizons entitlement on a newer ID is not treated as
evidence of public stock: the refresh added Mk II reward modules and
pre-engineered variants that FDevIDs lists without an entitlement. Reviewed
rows: SCO frame shift drives sizes 2-7, ratings E-A, ordinary (Frontier Update
18.02 notes, https://www.elitedangerous.com/update-notes/4-0-18-02); Guardian
Nanite Torpedo Pylons and the Experimental Weapon Stabiliser excluded
(technology broker unlocks). Every other newer ID is unverified until reviewed.

## G4C stock-statistics audit (29 November 2026)

The Go catalogue uses `stock-stats.json` for 908 exact-ID module records. The generator compares the Coriolis journal symbol and numeric ID with the pinned FDevIDs row. It skips unmatched rows and IDs with conflicting numerical facts. The file covers 20 refinery bin capacities and 51 dedicated or multi-limpet controller capacities. An absent measurement stays unknown. Catalogue labels can still resolve through FDevIDs, and the inherited unpinned file supplies legacy descriptions and fallback labels only.

The route uses the independently generated `scripts/build/g4c-fsd-stock.json`. It contains 30 conventional drives, 30 regular SCO drives, the size 8 Mk II SCO drive and five Guardian FSD boosters. `go/internal/fsdrange/fsd-reference.json` is an exact copy for the host model. The runtime verifies the resolved numeric ID with the symbol before using any figures. The pinned revision lists the Mk II without an `edID`, so the generator takes its identity from the pinned FDevIDs outfitting row with the same symbol (13 December 2026); its constants were checked against ten physical jumps and the game's reported maximum range. Other size 8, prototype and pre-engineered variants without a verified matching stock record stay unknown. The pinned Coriolis source identifies underlying game data as Frontier intellectual property. The MIT license applies to the Coriolis code. G4C extracts numeric gameplay facts and identifiers and retains upstream attribution. [Coriolis revision](https://github.com/EDCD/coriolis-data/tree/0db9234b5b9ce8c939ea84133d7ce336eea88e27) · [Upstream licensing](https://github.com/EDCD/coriolis-data/blob/0db9234b5b9ce8c939ea84133d7ce336eea88e27/LICENSE.md)

Generate both files from the repository root and compare their SHA-256 digests to `upstream-sources.lock.json`. The generators use `git show` at the exact revision, so checkout branch changes do not affect the result.

```sh
node scripts/build/generate-fsd-reference.cjs /path/to/coriolis-data
node scripts/build/generate-stock-catalogue.cjs /path/to/coriolis-data
go -C go test ./internal/catalog -run TestUpstreamLockConformance
```

The range model uses EDSY's proportional fuel estimate and EDDI's documented Guardian and supercharge composition. Frontier's journal defines the event evidence and EDDI supplies a captured 4× neutron event and independent conventional/SCO data. Fuel forecasts remain estimates. Journal final engineering values take precedence. A missing final engineered FSD attribute leaves its forecast unknown. [EDSY model](https://github.com/taleden/EDSY/blob/bee2ebab24fd563b637c56a0a192a8b450887686/edsy.js#L818-L829) · [EDDI range model](https://github.com/EDCD/EDDI/blob/a3572ab7a3a541c4b1834738d1d85c6f69dd4202/DataDefinitions/Ship.cs#L728-L765) · [EDDI FSD attributes](https://github.com/EDCD/EDDI/blob/a3572ab7a3a541c4b1834738d1d85c6f69dd4202/DataDefinitions/Module.cs#L211-L298) · [Frontier journal](https://hosting.zaonce.net/community/journal/v37/Journal_Manual_v37.pdf)

## Game update 4.5 supplement (10 December 2026)

`supplement-4-5.csv` is a manual ERIDION record of the ship and modules added on 9 December 2026. The pinned EDCD/FDevIDs revision does not list them yet. It only identifies and labels items; EDDN publication does not read it. A pinned row with the same ID wins.

Evidence labels:

- `live-id`: the symbol and numeric ID were seen together in station listings of game version 4.5.0.0 on the public EDDN relay (10 December 2026).
- `live-symbol`: only the symbol was seen there. The ship's numeric ID is unknown and left blank.
- `patch-notes`: the official 4.5.0.0 notes name the item.
- `name-inferred`: the ID is real, the name is a conclusion. The notes announce two new Merc Gear items, a large plasma accelerator and a power plant; these are the only new IDs sold for Merc Coins.

Mass, power, class and rating of the new modules, and the pad size of each hull, are game facts read from EDSY's published data of 6 December 2026 (https://edsy.org, by taleden). Values it does not have stay blank.
