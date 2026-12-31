# EDCD FDevIDs and related catalogues

Labels: **[Official]** provider documentation · **[Community]** community-maintained documentation · **[Observed]** behaviour ERIDION observed or probed · **[ERIDION]** an ERIDION implementation decision, not a provider rule.

## Contract summary

- **[Community]** EDCD/FDevIDs maps Frontier identifiers (ships, modules, commodities, materials, ranks, economies and more) to names. The CSVs ERIDION uses are already bundled in `resources/data/edcd/fdevids/` and pinned, with hashes, in `/upstream-sources.lock.json`. `go/internal/catalog/PROVENANCE.md` explains the refresh and review rules.
- **[Community]** The README and "Frontier API" notes are cached here at the revision named below. FDevIDs has no licence file, so attribution is kept and nothing more is redistributed.
- **[ERIDION]** Refresh the bundled catalogues only with `go run ./cmd/upstream-sources` (see `docs/testing/upstream-conformance.md`), never with this library's tool.
- **[ERIDION]** Since 2026-12-31 the bundled CSVs come from revision `87e3d7922bf335ac20006fa4c30717937a359033`, which lists the ship and modules of game update 4.5. `go/internal/catalog/supplement-4-5.csv` only adds reviewed mass, power and slot restrictions to those rows. The README and notes cached here come from the earlier revision `c7c29f7a13df`; the two are identical upstream.

## Documents and coverage

<!-- BEGIN GENERATED: documents -->
**ERIDION integration**

- `go/internal/catalog`: Ship, module, commodity and material identities
- `resources/data/edcd/fdevids`: Bundled FDevIDs CSV copies
- `upstream-sources.lock.json`: Pinned revision and hashes of the bundled copies
- `go/cmd/upstream-sources`: Lock refresh tool

**Reference documents** (from `manifest.json`)

- **EDCD FDevIDs README and 'Frontier API' notes** (`fdevids-readme-and-notes`, community)
  - Source: <https://github.com/EDCD/FDevIDs/tree/c7c29f7a13df543d4bc8b947eab29f88e06100fa>; version `git:EDCD/FDevIDs@c7c29f7a13df543d4bc8b947eab29f88e06100fa`; retrieved 2026-12-05
  - Licence: none (no licence file); copy: cache-only (`.cache/pinned/fdevids-readme-and-notes/`, 6 files)
  - Limitations: The CSV catalogues are already bundled and pinned (upstream-sources.lock.json); they are not duplicated here.

**Coverage**

- Missing: FDevIDs has no licence file; only attribution is possible
- Open questions: Redistribution status of the CSV data beyond the existing bundled copies
<!-- END GENERATED: documents -->
