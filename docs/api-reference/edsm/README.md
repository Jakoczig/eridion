# EDSM

Labels: **[Official]** provider documentation · **[Community]** community-maintained documentation · **[Observed]** behaviour ERIDION observed or probed · **[ERIDION]** an ERIDION implementation decision, not a provider rule.

## Contract summary

Written from the official pages saved manually on 2026-12-05 (`manual` copies; revision dates in the manifest). EDSM refuses automated requests, so these copies are the only local source.

### General

- **[Official]** Responses are JSON. Most queries are documented as GET and "should also be compatible with POST". The private endpoints need `commanderName` plus an `apiKey`, which the user generates under *Settings → My API Key*.
- **[Official]** Common `msgnum` codes:

  | Code | Meaning |
  | --- | --- |
  | 100 | OK |
  | 201 | Missing commander name |
  | 202 | Missing API key |
  | 203 | Commander name/API key not found |
  | 429 | Rate limit exceeded (documented for `get-logs`) |

### Rate limits

- **[Official]** `api-logs-v1/get-logs` allows **360 requests per hour per user** ("around 1 request every 10 seconds"), with `msgnum` 429 "Rate limit exceeded" when exceeded.
- **[Official]** No other saved page states a rate limit or rate-limit headers.

### Systems API v1 (`/api-v1/...`)

- **[Official]** `GET /api-v1/system`: `systemName`* plus `showId`, `showCoordinates`, `showPermit`, `showInformation`, `showPrimaryStar`, `includeHidden`.
- **[Official]** `GET /api-v1/systems`: `systemName` (array form), `startDateTime`/`endDateTime` with a **3-day** maximum interval, and coordinate filters.
- **[Official]** `GET /api-v1/sphere-systems`: `systemName`*, `minRadius`, `radius` (maximum **100 ly**).
- **[Official]** `GET /api-v1/cube-systems`: `systemName`*, `size` (maximum **200 ly**).

### System API v1 (`/api-system-v1/...`)

- **[Official]** `bodies`, `estimated-value`, `stations`, `factions` (`showHistory`), `traffic` and `deaths` take `systemName`*, with `systemId` to pick among systems that share a name.
- **[Official]** `stations/market`, `stations/shipyard` and `stations/outfitting` take `marketId`*, or `systemName`* with `stationName`.

### Commander logs API v1 (`/api-logs-v1/...`)

- **[Official]** `get-logs`: `commanderName`*, `apiKey`*, optional `systemName`, `startDateTime`/`endDateTime` (together or alone, maximum interval **1 week**) and `showId`. Codes 100, 201, 202, 203, 302 (system not in database), 303 (system probably non-existent) and 429.
- **[Official]** `get-position` (`apiKey` optional for public profiles; `showId`, `showCoordinates`).
- **[Official]** Comment endpoints `set-comment`, `get-comment` and `get-comments`.

### Commander API v1 (`/api-commander-v1/...`)

- **[Official]** `get-ranks`: `apiKey` optional; ranks are returned only for public profiles without it. Codes 100, 201, 203, 207 (no ranks stored).
- **[Official]** `get-credits`: `apiKey`* and `period` (`7DAY`, `1MONTH`, `3MONTH`, `6MONTH`). Codes 100, 201, 203, 208.
- **[Official]** `get-materials`: `type`. Codes 100, 201, 203, 204 (wrong type).
- **[ERIDION]** ERIDION does not use the Commander API.

### Journal API v1

- **[Official]** `POST /api-journal-v1`. Parameters can be a raw JSON body or form/multipart; "GET request will not be followed".
- **[Official] Required parameters:** `commanderName`, `apiKey`, `fromSoftware`, `fromSoftwareVersion`, `fromGameVersion`, `fromGameBuild` (mandatory since 2022-11-29; **only the Live game version is accepted**), and `message`.
- **[Official] Batching:** `message` is one unmodified journal line, or a list of lines for batching. When events are sent one by one, transient-state fields carry the game state: `_systemAddress`, `_systemName`, `_systemCoordinates`, `_marketId`, `_stationName`, `_shipId`.
- **[Official] Caching:** each event is cached for about 300 seconds to stop several programs submitting the same event (code 103).
- **[Official] Discarded events:** `GET /api-journal-v1/discard` returns the current list of discarded event names. The page describes the list as dynamic, so software need not change when events are added.
- **[Official] Codes:**

  | Range | Codes |
  | --- | --- |
  | 1xx | 100 OK, 101 already stored, 102 older than stored, 103 duplicate request, 104 crew session |
  | 2xx | 201–208: missing commander, missing key, not found, software not found, blacklisted software, cannot decode JSON, game/build not found, game/build too old |
  | 3xx | 301 message not found, 302 cannot decode message, 303 missing timestamp/event, **304 discarded event** |
  | 4xx | 401 category unknown, 402 item unknown, 451 system probably non-existent, 452/453 an entry for the same system just before/after the visit |
  | 5xx | 500 "Exception: %%", 501 "%%" |

  The saved page shows no example of the per-event reply structure.

### Status API v1

- **[Official]** `GET /api-status-v1/elite-server` returns `lastUpdate`, `type` (`success`/`warning`/`danger`), `message` and `status`.
- **[ERIDION]** ERIDION does not use the Status API.

### ERIDION today

- **[ERIDION]** Route astronomy (G4I) uses the documented multi-system form of `api-v1/systems` (`systemName[]` with `showId=1`, up to 25 names per request) to learn which route systems EDSM knows. A name EDSM does not know is absent from the reply; the reply for no matches (`[]` or `{}`) is treated as "none known". It has its own budget, `edsm-astronomy`: one lookup per 10 s, at most two requests per lookup, honouring the `edsm` backoff. This is separate from the `get-logs` quota and from the interactive one-minute spacing.
- **[Observed]** `api-system-v1/bodies` replies carry `discovery.commander` and `isMainStar` on bodies, which the saved documentation example does not show. ERIDION uses the main star's discoverer only when present.
- **[ERIDION]** Endpoints used: `api-v1/system`, `api-v1/systems` (route metadata), `api-system-v1/bodies` and `stations` for community information; `api-v1/sphere-systems` (radius 1–100) and the `stations/*` reference reads; `api-logs-v1/get-logs` (24-hour window; the diagnostic uses one minute); and `api-journal-v1` uploads, sent only during a game session the owner shares (publication trust model, option B).
- **[ERIDION]** All of them share one durable budget of one request per minute. See [service contracts](../../integrations/service-contracts.md#edsm).
- **[ERIDION]** One public permission (19 December): the system map's community lookups (`api-v1/system`, `api-v1/systems`, `api-system-v1/bodies`, `stations`) and the public reference reads are controlled by EDSM public reference's Read permission, per commander; the separate map switch is gone. The one-time migration never widens a permission: Read stays on only where the map switch was also on, and the launcher says so once where it turned something off. The startup service round and Test all check EDSM public reference once (no separate "EDSM system information" check).

## Findings for future development

These are contradictions or gaps between the official pages and ERIDION's current code. They are recorded here, not changed.

1. **Upload batch code 5xx.** Resolved 13 December: a top-level 5xx is recorded as an uncertain delivery (EDSM documents an exception, not saving for later) and never resent.
2. **Per-event code families.** Officially the "discarded event" code is **304** (3xx); 4xx means unknown category or item, and 451–453 are system-history conflicts. ERIDION describes every 4xx as "discarded as an ignorable error". Both are treated as rejected, so only the wording differs. ERIDION counts every 1xx as confirmed, including 104 "Crew session", whose storage the page does not state.
3. **Dynamic discard list.** Resolved 13 December: `GET /api-journal-v1/discard` is read (at most daily) when the owner shares a session with EDSM uploads on; discarded event types are not queued.
   **[ERIDION]** 21 December (clean installation): with EDSM uploads allowed and no EDDN uploads, the same documented `GET /api-journal-v1/discard` also gives the `Date` header for the clock comparison before sharing a session; Write-only EDSM no longer needs Read for it.
4. **Transient state.** Resolved 13 December: each event is the unmodified journal line with `_systemAddress`, `_systemName`, `_systemCoordinates`, `_marketId`, `_stationName` and `_shipId` when known.
5. **Rate limit and backoff.** ERIDION's one-request-per-minute budget is far below the documented 360 per hour for `get-logs`. The 10-minute backoff after `msgnum` 429 without `Retry-After` is a local choice, since EDSM documents no reset time. Public endpoints have no documented limit, so the shared budget stays conservative.
6. **Duplicate system names.** EDSM offers `systemId` on the System API. ERIDION queries by `systemName` and verifies the returned id64, which fails safely for duplicate names but cannot resolve them.

## Documents and coverage

<!-- BEGIN GENERATED: documents -->
**ERIDION integration**

- `go/internal/community/community.go`: Public system, bodies and stations lookups (api-v1/system, api-system-v1/bodies, api-system-v1/stations) and the route metadata batch (api-v1/systems with systemName[])
- `go/internal/providers/edsm_reference.go`: Public reference: sphere-systems, stations, market, shipyard, outfitting
- `go/internal/providers/read.go`: Account flight log (api-logs-v1/get-logs)
- `go/internal/providers/edsm_receipts.go`: Journal upload receipts (uploads only during a game session the owner shares; see the publication trust model)
- `src/service/lib/edsm.js`: Legacy reference service: bodies and estimated value

**Reference documents** (from `manifest.json`)

- **EDSM Systems API v1** (`edsm-api-v1`, official)
  - Source: <https://www.edsm.net/en/api-v1>; version `last revision Oct 6, 2020`; retrieved 2026-12-05
  - Licence: EDSM terms; no redistribution licence; copy: unavailable
  - Manual copy: captured 2026-12-05, imported 2026-12-05, `a275e0aa82bf` (119595 bytes), kept in `.cache/manual/edsm-api-v1/` (Git-ignored). Provenance: Supplied by the repository owner in Downloads.zip (2026-12-05) as a browser 'save page' copy; only the HTML document was imported, browser resources (scripts, trackers, styles) were discarded. Identified by its title and saved-from URL; tracking query parameters were removed from the recorded URL. Saved signed out.
  - Limitations: HTTP 403 for automated requests; not retrieved automatically. A manually saved copy is recorded under `manual` and kept in the Git-ignored cache; the contract summary in edsm/README.md is written from it.
- **EDSM System API v1 (bodies, stations, markets)** (`edsm-api-system-v1`, official)
  - Source: <https://www.edsm.net/en/api-system-v1>; version `last revision Mar 20, 2019`; retrieved 2026-12-05
  - Licence: EDSM terms; no redistribution licence; copy: unavailable
  - Manual copy: captured 2026-12-05, imported 2026-12-05, `f5260af32063` (137195 bytes), kept in `.cache/manual/edsm-api-system-v1/` (Git-ignored). Provenance: Supplied by the repository owner in Downloads.zip (2026-12-05) as a browser 'save page' copy; only the HTML document was imported, browser resources (scripts, trackers, styles) were discarded. Identified by its title and saved-from URL; tracking query parameters were removed from the recorded URL. Saved signed out (the saved-from URL also carried a Cloudflare challenge token, not recorded).
  - Limitations: HTTP 403 for automated requests; not retrieved automatically. A manually saved copy is recorded under `manual` and kept in the Git-ignored cache; the contract summary in edsm/README.md is written from it.
- **EDSM Commander logs API v1** (`edsm-api-logs-v1`, official)
  - Source: <https://www.edsm.net/en/api-logs-v1>; version `last revision Nov 14, 2019`; retrieved 2026-12-05
  - Licence: EDSM terms; no redistribution licence; copy: unavailable
  - Manual copy: captured 2026-12-05, imported 2026-12-05, `dafab1c24611` (148397 bytes), kept in `.cache/manual/edsm-api-logs-v1/` (Git-ignored). Provenance: Supplied by the repository owner in Downloads.zip (2026-12-05) as a browser 'save page' copy; only the HTML document was imported, browser resources (scripts, trackers, styles) were discarded. Identified by its title and saved-from URL; tracking query parameters were removed from the recorded URL. Saved signed out.
  - Limitations: HTTP 403 for automated requests; not retrieved automatically. A manually saved copy is recorded under `manual` and kept in the Git-ignored cache; the contract summary in edsm/README.md is written from it.
- **EDSM Journal upload API v1** (`edsm-api-journal-v1`, official)
  - Source: <https://www.edsm.net/en/api-journal-v1>; version `last revision Nov 30, 2022`; retrieved 2026-12-05
  - Licence: EDSM terms; no redistribution licence; copy: unavailable
  - Manual copy: captured 2026-12-05, imported 2026-12-05, `568d03cd1c26` (204516 bytes), kept in `.cache/manual/edsm-api-journal-v1/` (Git-ignored). Provenance: Supplied by the repository owner in Downloads.zip (2026-12-05) as a browser 'save page' copy; only the HTML document was imported, browser resources (scripts, trackers, styles) were discarded. Identified by its title and saved-from URL; tracking query parameters were removed from the recorded URL. Saved signed out.
  - Limitations: HTTP 403 for automated requests; not retrieved automatically. A manually saved copy is recorded under `manual` and kept in the Git-ignored cache; the contract summary in edsm/README.md is written from it.
- **EDSM Commander API v1 (ranks, credits, materials)** (`edsm-api-commander-v1`, official)
  - Source: <https://www.edsm.net/en/api-commander-v1>; version `last revision Mar 21, 2019`; retrieved 2026-12-05
  - Licence: EDSM terms; no redistribution licence; copy: unavailable
  - Manual copy: captured 2026-12-05, imported 2026-12-05, `6424b853b9f6` (103298 bytes), kept in `.cache/manual/edsm-api-commander-v1/` (Git-ignored). Provenance: Supplied by the repository owner in Downloads.zip (2026-12-05) as a browser 'save page' copy; only the HTML document was imported, browser resources (scripts, trackers, styles) were discarded. Identified by its title and saved-from URL; tracking query parameters were removed from the recorded URL. Saved signed out.
  - Limitations: HTTP 403 for automated requests; not retrieved automatically. A manually saved copy is recorded under `manual` and kept in the Git-ignored cache; the contract summary in edsm/README.md is written from it.
- **EDSM Status API v1** (`edsm-api-status-v1`, official)
  - Source: <https://www.edsm.net/en/api-status-v1>; version `last revision Dec 17, 2018`; retrieved 2026-12-05
  - Licence: EDSM terms; no redistribution licence; copy: unavailable
  - Manual copy: captured 2026-12-05, imported 2026-12-05, `6638742244c3` (69189 bytes), kept in `.cache/manual/edsm-api-status-v1/` (Git-ignored). Provenance: Supplied by the repository owner in Downloads.zip (2026-12-05) as a browser 'save page' copy; only the HTML document was imported, browser resources (scripts, trackers, styles) were discarded. Identified by its title and saved-from URL; tracking query parameters were removed from the recorded URL. Saved signed out.
  - Limitations: HTTP 403 for automated requests; not retrieved automatically. A manually saved copy is recorded under `manual` and kept in the Git-ignored cache; the contract summary in edsm/README.md is written from it.

**Coverage**

- Missing: No automated retrieval: EDSM refuses automated requests, so updates need a new manual import; The Journal API page shows no example of the per-event reply structure
- Open questions: No documented reset time after msgnum 429; ERIDION's 10-minute backoff is local policy; Rate limits are documented only for get-logs (360 per hour per user)
<!-- END GENERATED: documents -->
