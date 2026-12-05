# Elite Dangerous Journal and sidecar files

Labels: **[Official]** provider documentation · **[Community]** community-maintained documentation · **[Observed]** behaviour ERIDION observed or probed · **[ERIDION]** an ERIDION implementation decision, not a provider rule.

## Contract summary

- **[Official]** The Player Journal manual (PDF) is the authoritative description of every event and sidecar file. v38 is current ("Changes for Odyssey up to update 26"); ERIDION's code still cites v37. Both are in the cache, not committed: Frontier grants no redistribution licence.
- **[Official] Sidecar files defined by v38:** `Status.json`, `NavRoute.json`, `Market.json`, `Shipyard.json`, `Outfitting.json`, `Cargo.json`, `ModulesInfo.json`, `Backpack.json`, `ShipLocker.json` and `FCMaterials.json`.
- **[Community]** `vendor/ed-journal-schemas/schemas/<Event>/<Event>.json` holds a JSON Schema for each journal event and sidecar, with shared definitions in `schemas/common`. Apache-2.0, maintained from the manual and observed journals; it can lag behind game updates.
- **[Community]** EDDN's journal and per-event schemas (see [EDDN](../eddn/README.md)) describe what may be republished, which is a subset of the journal.
- **[ERIDION]** Discovery, parsing, replay and live handling are in `go/internal/journal` and `go/internal/gamestate`. Sidecars are polled by `go/internal/sidecar/snapshots.go`.

## Unresolved

- `go/internal/sidecar/snapshots.go` polls `Materials.json`. The v38 manual defines no such file; the only materials file it mentions is `FCMaterials.json`. Materials come from the `Materials` journal event. The poll is harmless when the file is absent, but it is an undocumented assumption to resolve in a code change, not here.

## Documents and coverage

<!-- BEGIN GENERATED: documents -->
**ERIDION integration**

- `go/internal/journal`: Journal discovery, parsing and replay
- `go/internal/sidecar/snapshots.go`: Sidecar polling: Status, Cargo, Materials, NavRoute, Market, Shipyard, Outfitting
- `go/internal/gamestate`: Event handling and state projection

**Reference documents** (from `manifest.json`)

- **Elite Dangerous Player Journal manual v38** (`journal-manual-v38`, official)
  - Source: <https://hosting.zaonce.net/community/journal/v38/Journal_Manual_v38.pdf>; version `v38`; retrieved 2026-12-05
  - Licence: Frontier Developments copyright; no redistribution licence; copy: cache-only (`.cache/pinned/journal-manual-v38/`, `931b7d3a75b8`)
  - Limitations: Newest version found (v39-v42 return 404 on 2026-12-05). PDF only; no machine-readable schema.
- **Elite Dangerous Player Journal manual v37 (cited by ERIDION code)** (`journal-manual-v37`, official)
  - Source: <https://hosting.zaonce.net/community/journal/v37/Journal_Manual_v37.pdf>; version `v37`; retrieved 2026-12-05
  - Licence: Frontier Developments copyright; no redistribution licence; copy: cache-only (`.cache/pinned/journal-manual-v37/`, `9570a379c27e`)
  - Limitations: Superseded by v38; kept because go/internal/catalog/PROVENANCE.md cites it.
- **Elite Dangerous journal JSON Schemas (jixxed/ed-journal-schemas)** (`journal-schemas`, community)
  - Source: <https://github.com/jixxed/ed-journal-schemas/tree/6ec57e102fdd9a0b1acf9755b14d095e012a60e5>; version `git:jixxed/ed-journal-schemas@6ec57e102fdd9a0b1acf9755b14d095e012a60e5`; retrieved 2026-12-05
  - Licence: Apache-2.0; copy: committed (`journal/vendor/ed-journal-schemas`, 280 files)
  - Limitations: Community-maintained; written from the Frontier manual and observed journals. Where it disagrees with the manual or with observed records, record the disagreement in journal/README.md.

**Coverage**

- Missing: Frontier publishes no machine-readable schema
- Open questions: ERIDION polls a Materials.json sidecar; check whether the current manual defines one; Frontier's PDF has no explicit redistribution licence, so it stays cache-only
<!-- END GENERATED: documents -->
