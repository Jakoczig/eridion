# Inara

Labels: **[Official]** provider documentation · **[Community]** community-maintained documentation · **[Observed]** behaviour ERIDION observed or probed · **[ERIDION]** an ERIDION implementation decision, not a provider rule.

## Contract summary

Written from the official pages saved manually on 2026-12-05 (`manual` copies). Inara refuses automated requests, so these copies are the only local source.

### Transport and format

- **[Official]** One endpoint: `POST https://inara.cz/inapi/v1/` with uncompressed JSON in and JSON out. Both directions have a `header` block and an `events` block. "The data returned are always in the order as they were sent."
- **[Official] Header input:**
  - required: `appName`, `appVersion` and `APIkey` (a personal key, or a generic application key for read-only events);
  - optional: `isBeingDeveloped` (skips global events such as `setCommunityGoal`; new applications have it set server-side by default, "but don't rely on it");
  - `commanderName`: the in-game name from journals or cAPI, recommended whenever a personal key is used;
  - `commanderFrontierID` (`F123456` or `123456`), sent only when known.
- **[Official] Event input:** `eventName`* and `eventTimestamp`* (ISO 8601, the event's own time), optional `eventCustomID` (echoed back to help pair results), and `eventData`.
- **[Official] Status codes** (header and per event):

  | Code | Meaning |
  | --- | --- |
  | 200 | OK |
  | 202 | Warning; OK, but there may be multiple results |
  | 204 | Soft error; formally OK but no results |
  | 400 | Error: the event was skipped, or the **whole batch cancelled on failed authorization** |

  `eventStatusText` explains errors and warnings.

### Usage rules (developer guide)

- **[Official]** Register the application name exactly as it will be sent. Send data only from the Live game, never from Legacy (3.8) or beta.
- **[Official]** Batch events at a reasonable rate, for example on session start or end and on `Docked`/`FSDJump`. Cache data on your side, and do not resend the same events.
- **[Official]** There is **no numeric rate limit**, but "excessive amount of requests in a short time may lead to the API key invalidation". Keys of apps with persistent errors or misuse may be disallowed.

### Events ERIDION uses

Required properties are marked `*`, as marked in red on the official page.

| Event | Properties |
| --- | --- |
| `getCommanderProfile` | `searchName` (optional). With a personal key and no `searchName`, it returns **the key owner's own profile**. A name without an exact in-game match falls back to an Inara user-name search and returns the first result. `commanderName` appears in the output only on an exact match; otherwise `otherNamesFound` lists up to 20 names. |
| `getCommunityGoalsRecent` | No properties, but `eventData` is required. Output fields include `communitygoalName`, `starsystemName`, `stationName`, `goalExpiry`, `tierReached`, `tierMax`, `contributorsNum`, `contributionsTotal`, `isCompleted` and `lastUpdate`. |
| `addCommanderTravelFSDJump` | `starsystemName`*, `starsystemCoords`, `jumpDistance`, `shipType`, `shipGameID`, `isTaxiShuttle`, `isTaxiDropship` |
| `setCommanderInventoryMaterials` | `itemName`* and `itemCount`* per array item. Replaces the whole materials inventory. |
| `setCommanderRankPilot` | `rankName`* (`combat`, `trade`, `explore`, `cqc`, `soldier`, `exobiologist`, `federation`, `empire`), `rankValue` (0–13 Pilots Federation, 0–14 Navy) and `rankProgress` (0–1); at least one of value or progress. Accepts an array. A newer stored value wins. |
| `setCommanderShipLoadout` | `shipType`*, `shipGameID`*, `shipLoadout` |
| `setCommanderCredits` | `commanderCredits`*, `commanderAssets`, `commanderLoan`. Warning: send only values you are sure are correct, and not every minor change. |

### SLEF (Ship Loadout Exchange Format)

- **[Official]** A `[{header, data}]` list for exchanging loadouts between applications. `header` needs `appName` and `appVersion`, with optional `appURL` and `appCustomProperties`. `data` needs `Ship`, `Modules[].Slot` and `Modules[].Item`, plus `Engineering.BlueprintName`, `Level`, `Quality` and `ExperimentalEffect` when engineered. A full journal `Loadout` event may be used as `data`.
- **[ERIDION]** ERIDION does not import or export SLEF today.

### ERIDION today

- **[ERIDION]** The header sends `appName` `ERIDION`, `appVersion`, `isBeingDeveloped: false` and `APIkey`, plus `commanderName` when known. Uploads batch up to 16 events at least 60 s apart, only during a game session the owner shares (publication trust model, option B).
- **[ERIDION]** Only 200/202 confirm an event; 204 and 400 do not. A header 400 is an authentication rejection. Profile reads require an exact `commanderName` match. See [service contracts](../../integrations/service-contracts.md#inara).
- **[ERIDION]** Clock comparison before sharing a session (21 December, clean installation): with Inara Write as the only usable service, ERIDION sends a bodiless `GET https://inara.cz/inapi/v1/`. Only the reply's `Date` header is read; no data is sent, and the reply to this request is not a documented contract.

## Findings for future development

1. **Result pairing.** ERIDION pairs results positionally, which the documentation supports ("always in the order as they were sent"). It does not send `eventCustomID`, which Inara offers for more robust pairing.
2. **`commanderFrontierID`** is optional and not sent. The journal provides the FID; whether to share it is a privacy decision for the maintainer.
3. **`isBeingDeveloped`.** Resolved 13 December: the publishing build sends `false` (global events are skipped while it is `true`).
4. **Optional FSD jump fields.** `jumpDistance`, `shipType` and `shipGameID` are documented for `addCommanderTravelFSDJump` and available in the journal, but not sent.
5. **Community Goals source (19 December).** `getCommunityGoalsRecent` is documented and read under its own consent, but ERIDION keeps its result as a reference summary only. The global goal cards come from Frontier `/communitygoals`; wiring Inara in as a fallback for owners without Frontier is left for a later round (it needs a mapping from `goalExpiry`, `isCompleted` and `lastUpdate` to the card fields, and a precedence rule).
6. **Consistent with the documentation:**
   - exact-name profile verification;
   - the diagnostic's own-profile read without `searchName`;
   - Live-only uploads;
   - batching;
   - credits sent only from the session's `LoadGame`;
   - rank ranges and names.

## Documents and coverage

<!-- BEGIN GENERATED: documents -->
**ERIDION integration**

- `go/internal/providers/read.go`: getCommanderProfile and getCommunityGoalsRecent reads
- `go/internal/providers/diagnostics.go`: Read-only key and identity test
- `go/internal/providers/manager.go`: Upload dispatch (uploads only during a game session the owner shares; see the publication trust model)

**Reference documents** (from `manifest.json`)

- **Inara API documentation** (`inara-api-docs`, official)
  - Source: <https://inara.cz/elite/inara-api-docs/>; version `unknown`; retrieved 2026-12-05
  - Licence: Inara terms; no redistribution licence; copy: unavailable
  - Manual copy: captured 2026-12-05, imported 2026-12-05, `6c449c339cfe` (247367 bytes), kept in `.cache/manual/inara-api-docs/` (Git-ignored). Provenance: Supplied by the repository owner in Downloads.zip (2026-12-05) as a browser 'save page' copy; only the HTML document was imported, browser resources (scripts, trackers, styles) were discarded. Identified by its title and saved-from URL; tracking query parameters were removed from the recorded URL. Saved signed out.
  - Limitations: HTTP 503 anti-bot page for automated requests on 2026-12-05. A manually saved copy is recorded under `manual` and kept in the Git-ignored cache; the contract summary in inara/README.md is written from it.
- **Inara API developer guide** (`inara-api-devguide`, official)
  - Source: <https://inara.cz/elite/inara-api-devguide/>; version `unknown`; retrieved 2026-12-05
  - Licence: Inara terms; no redistribution licence; copy: unavailable
  - Manual copy: captured 2026-12-05, imported 2026-12-05, `a4e13c1f5079` (30188 bytes), kept in `.cache/manual/inara-api-devguide/` (Git-ignored). Provenance: Supplied by the repository owner in Downloads.zip (2026-12-05) as a browser 'save page' copy; only the HTML document was imported, browser resources (scripts, trackers, styles) were discarded. Identified by its title and saved-from URL; tracking query parameters were removed from the recorded URL. Saved signed out.
  - Limitations: HTTP 503 anti-bot page for automated requests on 2026-12-05. A manually saved copy is recorded under `manual` and kept in the Git-ignored cache; the contract summary in inara/README.md is written from it.
- **Inara API overview (applications and disclaimer)** (`inara-api-overview`, official)
  - Source: <https://inara.cz/elite/inara-api/>; version `undated`; retrieved 2026-12-05
  - Licence: Inara terms; no redistribution licence; copy: unavailable
  - Manual copy: captured 2026-12-05, imported 2026-12-05, `addd84b8e05c` (26856 bytes), kept in `.cache/manual/inara-api-overview/` (Git-ignored). Provenance: Supplied by the repository owner in Downloads.zip (2026-12-05) as a browser 'save page' copy; only the HTML document was imported, browser resources (scripts, trackers, styles) were discarded. Identified by its title and saved-from URL; tracking query parameters were removed from the recorded URL. Saved after signing out; commander links on the page are public tool authors.
  - Limitations: HTTP 503 anti-bot page for automated requests on 2026-12-05. A manually saved copy is recorded under `manual` and kept in the Git-ignored cache; the contract summary in inara/README.md is written from it.
- **Inara SLEF (Ship Loadout Exchange Format) data format** (`inara-slef`, official)
  - Source: <https://inara.cz/elite/inara-impexp-slef/>; version `undated`; retrieved 2026-12-05
  - Licence: Inara terms; no redistribution licence; copy: unavailable
  - Manual copy: captured 2026-12-05, imported 2026-12-05, `0942becb47ec` (25899 bytes), kept in `.cache/manual/inara-slef/` (Git-ignored). Provenance: Supplied by the repository owner in Downloads.zip (2026-12-05) as a browser 'save page' copy; only the HTML document was imported, browser resources (scripts, trackers, styles) were discarded. Identified by its title and saved-from URL; tracking query parameters were removed from the recorded URL. Saved signed out.
  - Limitations: HTTP 503 anti-bot page for automated requests on 2026-12-05. A manually saved copy is recorded under `manual` and kept in the Git-ignored cache; the contract summary in inara/README.md is written from it.

**Coverage**

- Missing: No automated retrieval: Inara refuses automated requests, so updates need a new manual import; No numeric rate limit is published
- Open questions: ERIDION pairs results positionally and does not use eventCustomID; commanderFrontierID is optional and not sent; isBeingDeveloped is false in the publishing build
<!-- END GENERATED: documents -->
