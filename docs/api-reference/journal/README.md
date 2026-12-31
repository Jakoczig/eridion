# Elite Dangerous Journal and sidecar files

Labels: **[Official]** provider documentation · **[Community]** community-maintained documentation · **[Observed]** behaviour ERIDION observed or probed · **[ERIDION]** an ERIDION implementation decision, not a provider rule.

## Contract summary

- **[Official]** The Player Journal manual (PDF) is the authoritative description of every event and sidecar file. v38 is current ("Changes for Odyssey up to update 26"); ERIDION's code still cites v37. Both are in the cache, not committed: Frontier grants no redistribution licence.
- **[Official] Sidecar files defined by v38:** `Status.json`, `NavRoute.json`, `Market.json`, `Shipyard.json`, `Outfitting.json`, `Cargo.json`, `ModulesInfo.json`, `Backpack.json`, `ShipLocker.json` and `FCMaterials.json`.
- **[Community]** `vendor/ed-journal-schemas/schemas/<Event>/<Event>.json` holds a JSON Schema for each journal event and sidecar, with shared definitions in `schemas/common`. Apache-2.0, maintained from the manual and observed journals; it can lag behind game updates.
- **[Community]** EDDN's journal and per-event schemas (see [EDDN](../eddn/README.md)) describe what may be republished, which is a subset of the journal.
- **[ERIDION]** Discovery, parsing, replay and live handling are in `go/internal/journal` and `go/internal/gamestate`. Sidecars are polled by `go/internal/sidecar/snapshots.go`.

### Game update 4.5 (Law & Disorder)

The full record is in the [compatibility matrix](../../compatibility/elite-4.5.0.0.md).

- **[Community]** Crimes carry `Jurisdictions[]`: `Type` (`Faction` or `Power`), `Name`, `FactionID` or `PowerID`.
  - `CommitCrime` and `CrimeVictim` give `Bounty`, `Fine`, `Confirmed` and `Hostile` per jurisdiction. The old top-level `Faction`, `Bounty` and `Fine` are gone.
  - `CrimeConfirm` (new) gives `ConfirmedBounty` and `ConfirmedFine`.
  - `CrimeBountyPayoff` gives `CrimeTier`, `Bounty` and `Fine`.
- **[Observed]** Records of game version 4.5.0.0 relayed by EDDN on 2026-12-10:
  - `SystemGovernment` is still `$government_Anarchy;` for criminal systems;
  - `SystemSecurity` has the new values `$GALAXY_MAP_SECURITY_low_criminal;`, `$GALAXY_MAP_SECURITY_medium_criminal;` and `$GALAXY_MAP_SECURITY_high_criminal;`;
  - `$GAlAXY_MAP_INFO_state_anarchy;` occurs only with `$government_None;`;
  - `StationServices` has the new value `UnderworldContact` and no `facilitator`.
- **[ERIDION]** Names shown to the player come from `go/internal/catalog/system_terms.go`. Stored records are not rewritten. Crime records are listed as reported, without a computed balance.

### Body signal lists (`FSSBodySignals`, `SAASignalsFound`)

- **[Community]** The schemas describe `Signals[]` with `Type` and `Count`: the number of surface signals per type found by the Full Spectrum Scan, or by the Detailed Surface Scan. Neither they nor the manual says what a type missing from the list means.
- **[Observed]** Game version 4.5.0.0, 2026-12-11: `$PlanetaryMiningLocation_Name;` ("Planetary Mining Location") is a signal type of its own. Bodies that list only this type after a full Detailed Surface Scan also have an empty `Genuses`. In 274 scan and signal pairs relayed by EDDN, 76 bodies listed no biological signals at all; the game writes no entry with a count of 0.
- **[ERIDION]** A complete, well-formed list without `$SAA_SignalType_Biological;` is read as "no biological signals". A missing, null or malformed list, or one that names a genus, leaves the count unknown. The surface scan takes precedence over the system scan, and the player's own lists over community data.

### Rank names

- **[Official]** Journal manual v38, appendix 15.1 "Ranks", names the combat, trade, exploration, Federation, Empire, CQC, Military (Mercenary) and Exobiologist ranks by number. ERIDION's names come from there (`scripts/build/g4d/ranks.js`). The manual spells trade rank 1 "Mostly Pennliess"; ERIDION shows "Mostly Penniless".
- **[ERIDION]** A rank number the manual does not name is shown as "Rank N". The Alliance has no naval rank.

### Key binding presets

Not part of the journal. What ERIDION reads, and on what evidence, is in [G4F host controls](../../integrations/g4f-host-controls.md).

## Unresolved

- What `ConfirmedBounty` contains when a jurisdiction already has a confirmed bounty (the new amount or the total).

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
  - Limitations: Newest version found (v39-v41 return 404 on 2026-12-10). Written before game update 4.5. PDF only; no machine-readable schema.
- **Elite Dangerous Player Journal manual v37 (cited by ERIDION code)** (`journal-manual-v37`, official)
  - Source: <https://hosting.zaonce.net/community/journal/v37/Journal_Manual_v37.pdf>; version `v37`; retrieved 2026-12-05
  - Licence: Frontier Developments copyright; no redistribution licence; copy: cache-only (`.cache/pinned/journal-manual-v37/`, `9570a379c27e`)
  - Limitations: Superseded by v38; kept because go/internal/catalog/PROVENANCE.md cites it.
- **Elite Dangerous journal JSON Schemas (jixxed/ed-journal-schemas)** (`journal-schemas`, community)
  - Source: <https://github.com/jixxed/ed-journal-schemas/tree/1d8bf3d2b9d6e4591e59ec43afdc8ef232693c55>; version `git:jixxed/ed-journal-schemas@1d8bf3d2b9d6e4591e59ec43afdc8ef232693c55`; retrieved 2026-12-10
  - Licence: Apache-2.0; copy: committed (`journal/vendor/ed-journal-schemas`, 281 files)
  - Limitations: Community-maintained; written from the Frontier manual and observed journals. Where it disagrees with the manual or with observed records, record the disagreement in journal/README.md.

**Coverage**

- Missing: Frontier publishes no machine-readable schema; No manual describes game update 4.5 yet (v39-v41 return 404 on 2026-12-10)
- Open questions: ERIDION polls a Materials.json sidecar; check whether the current manual defines one; Frontier's PDF has no explicit redistribution licence, so it stays cache-only; Ship notoriety, Status.json values and prison events in 4.5: no real record seen (docs/compatibility/elite-4.5.0.0.md)
<!-- END GENERATED: documents -->
