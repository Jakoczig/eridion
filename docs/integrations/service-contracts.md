# External service contracts

This file records what ERIDION actually sends to and accepts from each external service, and how well each contract has been verified. The pinned upstream documentation for each service, with versions, licences and open questions, is in the [API reference library](../api-reference/README.md). It describes the code at G3I (`go/internal/providers`). Adding an endpoint, parameter or permission means changing `allowedEndpoint` (`adapters.go`), the capability table (`types.go`) and this document in the same change.

## Rules shared by every service

| Rule | Implementation |
| --- | --- |
| Endpoint allowlist | `allowedEndpoint`: HTTPS only, no user-info or fragment, exact host and path. A request to any other URL fails before it is sent. Redirects are not followed. |
| Transport | 8 s timeout per request; `User-Agent: ERIDION/<version>`; replies above 2 MiB are rejected. |
| Rate limiting | A `429` sets a per-host cooldown from `Retry-After`. The seconds form is honoured as given, capped at 1 h; the HTTP-date form is clamped to 1 min–1 h; the default is 1 min. During the cooldown no request goes to that host. Each capability also has a minimum interval (`IntervalSeconds`). |
| Upload retries | Only an explicit `429`/`503` is retried, at most 3 times with exponential backoff (2, 4, 8 min plus jitter). After that the outcome is terminal `failed`. A timeout or transport error is `unknown_delivery` and is never retried silently, so an event cannot be delivered twice. |
| Consent | Uploads are off by default. They are enabled per provider and per category, only for the commander the live journal has witnessed, and consent is stored in the history database. Read lookups run only when the owner asks for them. |
| Credentials | API keys and tokens are kept in the OS vault (`vault_*.go`). They are never logged, never echoed into status, and never sent to any host but their own. |
| Source priority | Fresh Frontier data first, then the journal, then third-party services, which all rank equally (D0; `history/source_priority.go`). Third-party values never override the journal. |

Verification status:

- **live-verified**: checked against the real service by the owner.
- **fixture-verified**: covered by synthetic transport tests only.
- **source-verified**: the contract was read in the service's published code or specification.

No status below is live-verified. Automated tests never call production services.

## Frontier (Companion API)

| Item | Contract |
| --- | --- |
| Endpoints | `https://auth.frontierstore.net/auth` (browser) and `/token`. `GET https://companion.orerve.net/{profile,market,shipyard,fleetcarrier,communitygoals}`. |
| Auth | OAuth2 authorization code with PKCE. Redirect `https://eridion.org/auth/frontier/callback`; bearer access token. Refresh happens 30 s before expiry; a failed refresh asks the owner to reconnect. |
| Gate | Needs Frontier developer approval of the client. Read-only: there are no write endpoints. |
| Identity | `profile` must be read and match the selected, journal-witnessed commander (FID and name) before any other endpoint is used. CAPI module IDs are applied to the journal loadout only after commander, ship ID and slot are all verified, and the ship binding is rechecked on every use (G3I Task 16). A verified ID the catalogue does not know leaves the module unresolved. |
| Freshness | Snapshots carry the fetch time and outrank the journal while fresh (D0). |
| Errors | A non-200 reply or a failed refresh leaves the previous state in place, with a status reason. |
| Pagination | None. |
| Evidence | EDCD/FDevIDs `Frontier API` notes. **fixture-verified**; live use waits for application approval. |

## EDSM

| Item | Contract |
| --- | --- |
| Upload | `POST https://www.edsm.net/api-journal-v1` with commander name, API key and a batch of the allowed journal events (travel, exploration, loadout, materials, ranks). |
| Read (account) | `POST /api-logs-v1/get-logs` for the last 24 h flight log. |
| Read (public) | `GET /api-v1/sphere-systems` (`systemName`, `radius`, `showId`, `showCoordinates`), `GET /api-system-v1/stations?systemName=` and `/api-system-v1/stations/{market,shipyard,outfitting}?marketId=`. These run only for the owner-selected system, with no fan-out. |
| Auth | A personal API key bound to the commander. Public reads send no key. |
| Receipts | The top-level `msgnum` is 1xx OK, 2xx batch refused, or 5xx saved for later (`accepted_for_later`). Each event pairs positionally with a per-event reply: 1xx confirmed, 2xx/3xx rejected, 4xx rejected as an ignorable discard. Unreadable or uncorrelatable replies are `unknown_delivery`. Only confirmed events count as sent (`edsm_receipts.go`). |
| Rate limits (G4H follow-up) | ERIDION keeps one shared local budget, `edsm`, for every EDSM request: account flight log, public reference and community system information. It allows one request per minute, stored durably. An HTTP 429 (with `Retry-After`) and a JSON `msgnum` 429 are provider rate limits, recorded as a durable backoff for the shared budget. Without a `Retry-After` header, the JSON form waits 10 minutes, a conservative local choice. Diagnostics report a busy local slot as `local_cooldown`/`local_spacing` (no request is made or recorded), a remembered provider wait as `provider_backoff`, and fresh refusals as `provider_http_429` or `provider_api_429`. |
| Attribution | Outcomes are recorded per service and operation (`get-logs`, `stations`, `system`), not per host. An account success requires an accepted authenticated request (`msgnum` 1xx); an HTTP 200 carrying `msgnum` 203 or 429 is a failure. |
| Evidence | EDSM journal API as cited by the EDMC EDSM plugin. The EDSM documentation pages refuse automated fetches. The official pages were later saved manually and recorded in the [API reference library](../api-reference/edsm/README.md), which documents 360 requests per hour per user for `get-logs` and lists findings where this implementation differs (5xx labelling, the discard list, transient state). The shared one-minute budget is unchanged. **fixture-verified**. |

## EDDN

| Item | Contract |
| --- | --- |
| Upload | `POST https://eddn.edcd.io:4430/upload/`. Schemas: `journal/1`, `commodity/3`, `outfitting/2` and `shipyard/2`, validated locally against the bundled EDCD schemas (BSD-3, pinned in `upstream-sources.lock.json`). |
| Auth | None. An anonymous per-installation `uploaderID`. |
| Acceptance | Any 2xx is accepted (the relay returns no per-message receipt). |
| Station stock | MarketID is kept exactly. Complete-or-suppressed: each item is classified by exact FDevIDs numeric ID (`catalog.ClassifyInventory`). Ordinary stock is published in full. Items that depend on the commander, rank, PowerPlay, Guardian unlocks or tech-broker unlocks are omitted, as the outfitting/2 and shipyard/2 schemas require. An item that is unknown, has an ambiguous symbol or has an unreviewed entitlement suppresses the whole snapshot, and the reason is shown in the provider status. Only a reviewed item is ordinary stock: its ID and symbol are in `inventory-reviewed.csv`, or it has a decision in `inventory-id-review.csv`. An entitlement alone never makes a new item public. Shared symbols: the outfitting/2 list carries symbols, not IDs, so a published symbol can stand for any of its variants. |
| Evidence | EDCD/EDDN `live` schemas. **fixture-verified**: synthetic fixtures only, no production uploads in tests. |

## Inara

| Item | Contract |
| --- | --- |
| Endpoint | `POST https://inara.cz/inapi/v1/` (JSON `header` and `events`). |
| Auth | The maintainer confirmed the whitelist for the exact application name `ERIDION`. Preview requests send `appName`, `appVersion`, `isBeingDeveloped: true`, the personal key in `header.APIkey`, and the verified journal commander name when known. The owner stores the key through the launcher and the OS credential vault. |
| Read | `getCommanderProfile` (needs the verified local commander name) and `getCommunityGoalsRecent`. |
| Upload | Travel, loadout, materials, ranks (pilot 0–13, navy 0–14 with exact `rankProgress`), and credits (cash and loan from the same session's LoadGame; nothing is sent when either is unknown). |
| Batching and acceptance | The existing queue batches up to 16 events per request at a minimum 60-second interval. With a 200/202 header, a response must contain exactly one result per input event in request order. Individual 200/202 results confirm their own events. A rejected or ambiguous result does not confirm other entries in its place. |
| Material inventory | A replacement is sent only for a journal `Materials` snapshot with all three arrays (Raw, Manufactured and Encoded), valid counts and unique material names. Partial or malformed snapshots and incremental pickup events cannot issue a replacement. |
| Evidence | **Registration approved. Mock contract verified.** Personal authentication and live synchronization are pending. [API documentation](https://inara.cz/elite/inara-api-docs/) · [Developer guide](https://inara.cz/elite/inara-api-devguide/) |

### Maintainer live acceptance

1. After separately authorizing a read, start the verified preview with your own Live commander selected. In the launcher, store your personal Inara key and exact journal commander name. Enable **Read** and leave **Write** and public community-goal consent off.
2. In the launcher's provider diagnostics, choose Inara **Read profile** once. It uses the existing launcher-only `readGoProvider` action for `inara/profile`. A successful check shows a fresh Inara profile for the exact commander while the upload queue and confirmed upload count remain unchanged. Record the revision, time and result without recording the key. If existing Frontier data or current local facts defer the lookup, record it as deferred and retry only when the normal provider policy permits an Inara gap read.
3. Not possible in the physical gameplay preview, which submits nothing ([publication trust model](publication-trust-model.md)). In a later build that the maintainer has approved for publication: after successful read acceptance and a separate authorization for each category, enable one upload category at a time for the same commander and verify its resulting event on Inara. Generate a fresh witnessed event appended after journal discovery and check its individual confirmation in ERIDION. Confirm the corresponding remote travel, fitted loadout, materials, pilot rank or credit data as applicable. Use a complete journal materials snapshot before testing materials. Turn the category off after its check.

## EDAstro

| Item | Contract |
| --- | --- |
| Upload | `POST https://edastro.com/api/journal`, for selected public events only (`ScanOrganic`; carrier events, each category with its own opt-in). |
| Read | `GET /api/starsystem?q=` (one system name, up to 128 characters) and `GET /gec/json/rare`. |
| Auth | None. |
| Evidence | edastro.com API details page; the API is unversioned. **fixture-verified**. |

## EliteBGS

| Item | Contract |
| --- | --- |
| Endpoints | `GET https://elitebgs.app/api/ebgs/v5/{systems,factions,stations}?name=<exact>&page=<1..10>` and `/ticks?timeMin=<ms>&timeMax=<ms>`. |
| Ticks (G4H follow-up) | Always a bounded window: the last eight days, in epoch milliseconds, which the specification checks against `updated_at`. The allowlist refuses an unbounded `/ticks` request or a window longer than 31 days. Replies are validated: an array of tick records with an RFC 3339 `time`, or the specification's `TickTimesV5` shape (`last_tick` with a `history` of `{time}`), at most 32 ticks. Anything else is a malformed reply. |
| Current vs history | Current lookups send **only** `name` and `page`. On these routes `count` is "Number of history records" and switches the reply to history mode (it disables `timeMin`/`timeMax`). It is never sent for a current lookup (G3I Task 17). Historical lookups are not implemented. |
| Pagination | `page` is the server's page number. The reply envelope reports `page`, `pages` and `total`, which are surfaced as facts. Pages are capped at 10, with at most 32 docs per page. |
| Validation | Every returned doc must match the requested name, case-insensitively; otherwise the reply is refused. An empty `docs` list is a valid empty result. An error body or non-JSON reply is refused. |
| Auth | None. These are community observations, never treated as causal attribution, and nothing is uploaded. |
| Evidence | `elite-kode/elitebgs` `server/routes/elite_bgs_api/v5/{systems,factions,stations}.js` at `d458e6fc2709e178b0d05bf89169de6d8f71717d`. G4H follow-up: the published Swagger 2.0 specification `https://elitebgs.app/api/ebgs/v5/api-docs.json` (V5 5.0.0, fetched 2026-12-05) lists `name` and `page` for systems, factions and stations, the page envelope `docs`/`total`/`limit`/`page`/`pages`, and every field the adapter reads. `/ticks` takes only `timeMin` and `timeMax`. **specification-verified + fixture-verified**. |
| Live status (2026-12-05) | Name lookup, TCP and TLS complete in under 0.1 s, and the specification route answers in 0.17 s, but the data routes (`/ticks`, bounded or not, and `/systems?name=Sol`) sent no first byte within 25 s. The physical timeouts came from the data API not answering, not from the unbounded query. Diagnostics report this as "connected, no reply" (`reply_timeout`), separately from name lookup, TLS, connection, HTTP, retirement and malformed-reply failures. Timeouts were not increased. |

## Canonn

| Item | Contract |
| --- | --- |
| Retired (G4H follow-up) | `api.canonn.tech` (CAPIv2 collections `grsites`, `tssites`, `bmsites`, `gensites`) was retired. EDMC-Canonn 7.4.1 notes "Removed API calls for api.canonn.tech", and on 2026-12-05 the host resolved but did not accept connections. ERIDION no longer contacts it, and the allowlist refuses it. |
| Endpoint | `GET https://us-central1-canonn-api-236217.cloudfunctions.net/query/getSystemPoi?system=<exact name>&odyssey=Y`, the per-system read that Canonn's own EDMC plugin uses. ERIDION never sends the plugin's optional `cmdr` parameter, and the allowlist refuses it. One reply per system, with no pages. |
| Reply | `{system, odyssey, cmdrName, codex[], ScanOrganic[], SAAsignals[]}`. Codex and organic entries carry `body`, `english_name`, `entryid`, `hud_category`, `latitude`, `longitude`, `index_id` and `scanned`. Signal entries carry `body`, `count`, `english_name` and `hud_category`. Verified on Sol and on a known Guardian-ruins system. |
| Capabilities | **Guardian**, **Thargoid** and **biology** come from the entries whose `hud_category` is `Guardian`, `Thargoid` or `Biology`. They are community codex reports, not the curated site records the retired API held, with no site IDs and no verification flag. **Generation ships are unavailable**: Canonn now publishes them only as a spreadsheet, with no per-system API. The launcher shows this reason. |
| Validation | The reply identifies its system only by echoing the requested name, which must match (ignoring case); otherwise it is refused. `cmdrName` and `scanned` (commander-specific) are never read. Up to 2048 entries per list are parsed and 100 facts kept, and organic species already listed from the codex are not repeated. |
| Limits, cache, attribution | Canonn publishes no API documentation, rate limits, caching terms or attribution text for this function. ERIDION keeps its existing conservative rules: owner-initiated reads only, one request per minute, and a one-hour bounded reference cache. Attribution reads "Canonn Research Group community codex reports". |
| Auth | None; read-only, nothing is uploaded. |
| Evidence | EDMC-Canonn 7.4.1 release notes and master `canonn/codex.py` (the `getSystemPoi` URL pattern). Two public, unauthenticated probes on 2026-12-05 (Sol, and Synuefe EU-Q c21-10). **source-verified + probe-verified + fixture-verified**. |

## Raven Colonial

| Item | Contract |
| --- | --- |
| Endpoint | `GET /api/system/<id64>`, `/api/project/<uuid>` and `/api/project/<uuid>/{last,stats}` on the published Azure host. |
| Validation | Only project progress fields are kept, never commander or contributor lists. |
| Auth | None. Writes are unavailable until a canonical host and authentication model are approved. |
| Evidence | The Raven About page. **fixture-verified**. |

## Spansh

| Item | Contract |
| --- | --- |
| Endpoint | `GET https://spansh.co.uk/api/{system,body,station,dump}/<decimal id>`, with no query string. |
| Validation | The response entity must have the exact requested ID (`id64` or `market_id`). Body and station replies must carry a parent `system_id64`, and coordinates must be valid. |
| Route planner | Used by `spansh_plan.go`: jobs at `/api/route`, `/api/riches/route`, `/api/exobiology/route`, `/api/tourist/route` and `/api/colonisation/route`, results at `/api/results/{job}`, and the Powerplay search `POST /api/systems/search`. These endpoints are **not** in Spansh's published OpenAPI document; treat them as observed behaviour (see the [API reference library](../api-reference/spansh/README.md)). |
| Auth | None. |
| Evidence | docs.spansh.co.uk (OpenAPI). **fixture-verified**. |

## Not covered here

BioScan contracts (Tasks 6/18) are G3J. Live verification of any upload needs a deliberate, consented action by the owner, and none has been made.
