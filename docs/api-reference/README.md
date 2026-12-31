# ERIDION API reference library

This library holds versioned, locally readable API contracts for every service ERIDION integrates with. Coding agents and maintainers should **read these documents before browsing provider websites**, and should cite them when changing integration code.

The library is documentation only. It is never compiled into ERIDION or shipped in application packages (see [Not shipped](#not-shipped)).

## How to use it

1. Find the service in the [coverage matrix](#coverage-matrix) and open its page (for example [`eddn/README.md`](eddn/README.md)). Each page lists:
   - the ERIDION code that uses the service;
   - the reference documents, each with its version, retrieval date, licence and location;
   - a contract summary with labelled claims;
   - missing documents and open questions.
2. Read the committed upstream documents under `<service>/vendor/` directly. They work offline.
3. For **cache-only** sources (no licence to redistribute), run `npm run docs:api-reference -- restore` once. It downloads them into the Git-ignored `.cache/pinned/` and keeps only files that match the pinned checksums.
4. If the local documentation is outdated, incomplete or contradicted by observed behaviour, check the newer authoritative source and say so in your change. Never present an undocumented assumption as a confirmed contract. Record it as **[Observed]** or as an open question.

### Labels

| Label | Meaning |
| --- | --- |
| **[Official]** | The provider's own documentation, specification or source |
| **[Community]** | Documentation maintained by the community (for example EDCD or plugin authors) |
| **[Observed]** | Behaviour ERIDION saw in probes, fixtures or physical tests; not a published contract |
| **[ERIDION]** | An ERIDION implementation decision or local policy, not a provider rule |

In `manifest.json`, the same distinction is the `classification` field: `official`, `community`, `observed` or `eridion`.

### Copy status

| Status | Meaning |
| --- | --- |
| `committed` | The licence permits redistribution. The document is in `<service>/vendor/` with its licence file. |
| `cache-only` | Redistribution is not authorised or is unclear. Only the source link, checksum and notes are committed; `restore` fills the local cache. |
| `link-only` | Linked for reference; not downloaded (no licence, or not useful to pin). |
| `unavailable` | The source cannot be retrieved automatically: it needs a login, or the site refuses automated requests. Read it in a browser. |

## Layout

```
docs/api-reference/
  README.md            this index (tables generated from manifest.json)
  manifest.json        machine-readable manifest: every source, checksum, licence and location
  <service>/README.md  contract notes and the integration map for one service
  <service>/vendor/    redistributable upstream documents, unmodified, with their licences
  .cache/              Git-ignored: pinned cache-only copies, refresh downloads and reports
```

## Coverage matrix

Generated from `manifest.json` (`npm run docs:api-reference -- render`).

<!-- BEGIN GENERATED: coverage -->
| Service | ERIDION integration | Local documentation | Missing | Open questions |
| --- | --- | --- | --- | --- |
| [Frontier CAPI and OAuth](frontier/README.md) | `go/internal/providers/oauth.go`<br>`go/internal/providers/read.go`<br>`go/internal/providers/capi_snapshots.go`<br>`go/internal/providers/types.go`<br>`docs/protocols/eridion-frontier-website-return.md` | Official Frontier Developer Zone (manual copy, Git-ignored, checksummed); Community CAPI and OAuth notes (Athanasius/fd-api, MIT, committed); ERIDION website return protocol; Sanitised live structural fixtures in go/internal/providers/testdata | The Developer Zone needs a signed-in developer account, so updates need a new manual import | Frontier says API keys should not be in open-source code; ERIDION commits a public PKCE client identifier (maintainer decision); Rate limits for CAPI endpoints are not published; ERIDION's one-minute spacing is local policy |
| [Elite Dangerous Journal and sidecar files](journal/README.md) | `go/internal/journal`<br>`go/internal/sidecar/snapshots.go`<br>`go/internal/gamestate` | Frontier Journal Manual v38 (current) and v37 (cited by the code), cache-only; Community JSON Schemas for every journal event and sidecar (jixxed/ed-journal-schemas, Apache-2.0, committed); EDDN journal schemas (see eddn) | Frontier publishes no machine-readable schema; No manual describes game update 4.5 yet (v39-v41 return 404 on 2026-12-10) | ERIDION polls a Materials.json sidecar; check whether the current manual defines one; Frontier's PDF has no explicit redistribution licence, so it stays cache-only; Ship notoriety, Status.json values and prison events in 4.5: no real record seen (docs/compatibility/elite-4.5.0.0.md) |
| [Inara](inara/README.md) | `go/internal/providers/read.go`<br>`go/internal/providers/diagnostics.go`<br>`go/internal/providers/manager.go` | Official API overview, developer guide, documentation and SLEF pages (manual copies, Git-ignored, checksummed); ERIDION contract notes (service-contracts.md) | No automated retrieval: Inara refuses automated requests, so updates need a new manual import; No numeric rate limit is published | ERIDION pairs results positionally and does not use eventCustomID; commanderFrontierID is optional and not sent; isBeingDeveloped is false in the publishing build |
| [EDSM](edsm/README.md) | `go/internal/community/community.go`<br>`go/internal/providers/edsm_reference.go`<br>`go/internal/providers/read.go`<br>`go/internal/providers/edsm_receipts.go`<br>`src/service/lib/edsm.js` | Official Systems, System, Logs, Journal, Commander and Status API pages (manual copies, Git-ignored, checksummed); ERIDION contract notes (service-contracts.md) | No automated retrieval: EDSM refuses automated requests, so updates need a new manual import; The Journal API page shows no example of the per-event reply structure | No documented reset time after msgnum 429; ERIDION's 10-minute backoff is local policy; Rate limits are documented only for get-logs (360 per hour per user) |
| [EDDN](eddn/README.md) | `go/internal/providers/station.go`<br>`go/internal/providers/manager.go` | EDDN README, Developers guide and every live schema with its README (EDCD/EDDN live branch, BSD-3-Clause, committed) | — | The upload gateway's rate limiting is described only informally |
| [Spansh](spansh/README.md) | `go/internal/providers/reference.go`<br>`go/internal/providers/spansh_plan.go`<br>`go/internal/providers/spansh_astronomy.go`<br>`go/internal/providers/spansh_nearest.go`<br>`go/internal/providers/spansh_contract.go` | Published OpenAPI document and the galaxy and systems JSON Schemas (cache-only); Spansh documentation index (cache-only) | No licence or redistribution statement for the documentation; The Powerplay search (POST /api/systems/search) is not in the published OpenAPI document | Rate limits are not published; Service, security and government names mix old words and new 4.5 tokens (10 December 2026) |
| [EDAstro](edastro/README.md) | `go/internal/providers/read.go`<br>`go/internal/providers/manager.go` | EDAstro API information and details pages (cache-only); Sanitised GEC structural fixture (go/internal/providers/testdata) | No licence or redistribution statement | Rate limits and caching expectations for the GEC JSON |
| [Canonn](canonn/README.md) | `go/internal/providers/community_reference.go`<br>`go/internal/providers/diagnostics.go` | EDMC-Canonn source at a pinned commit (GPL-3.0, cache-only): README, POI_API.md and canonn/codex.py; EDMC-Canonn 7.4.1 release page (retirement of api.canonn.tech); Observed probe results (2026-12-05) | Canonn publishes no API documentation, rate limits, caching terms or attribution text for getSystemPoi; No supported per-system source for generation ships | Whether getSystemPoi is a supported public contract or plugin-internal; Permitted caching and attribution wording |
| [EliteBGS](elitebgs/README.md) | `go/internal/providers/community_reference.go`<br>`go/internal/history/ticks.go` | Served Swagger 2.0 document (V5 5.0.0) and the Apache-2.0 source it is generated from: swagger definitions and v5 routes at a pinned commit (committed) | The documentation site is a client-rendered app; its text is not separately archived | The Swagger TickTimesV5 definition (last_tick/history) contradicts the route source, which returns {time, updated_at} records; On 2026-12-05 the data routes accepted TLS but sent no reply; the live tick reply could not be observed; Rate limits are not published |
| [Raven Colonial](raven/README.md) | `go/internal/providers/community_reference.go` | Raven Colonial About page and OpenAPI 3.1.1 document (cache-only) | GET /api/system/{id64}, which ERIDION reads, is not in the published OpenAPI document; No licence or rate-limit statement | Canonical host and write authentication model (writes are disabled) |
| [GalNet](galnet/README.md) | `go/internal/providers/galnet.go` | ERIDION notes on the observed endpoint | Frontier publishes no documentation for the GalNet CMS endpoint | The endpoint, its fields and its retention are observed behaviour only |
| [EDCD FDevIDs and related catalogues](fdevids/README.md) | `go/internal/catalog`<br>`resources/data/edcd/fdevids`<br>`upstream-sources.lock.json`<br>`go/cmd/upstream-sources` | FDevIDs README and Frontier API notes at the pinned revision (cache-only; no licence file); Existing pins in upstream-sources.lock.json and go/internal/catalog/PROVENANCE.md | FDevIDs has no licence file; only attribution is possible | Redistribution status of the CSV data beyond the existing bundled copies |
| [Community models and plugins](community-catalogues/README.md) | `go/internal/catalog/PROVENANCE.md`<br>`go/internal/history/modules.go`<br>`go/internal/fieldops/bioconvert/convert.go`<br>`docs/licenses/g2k` | Pinned revisions and licences already recorded in the repository | — | — |
| [ERIDION's own services and protocols](eridion-services/README.md) | `go/internal/atlas/protocol.go`<br>`docs/protocols/eridion-frontier-website-return.md` | Repository documents (ERIDION-specific) | — | — |
| [Integrations of the legacy reference service](legacy-service/README.md) | `src/service/lib/event-handlers/mining.js`<br>`src/service/lib/edsm.js`<br>`src/service/lib/video-manager.js` | Ardent API source and README at a pinned commit (AGPL-3.0, cache-only) | These integrations belong to the bundled reference service, not the Go canonical build | Ardent rate limits and terms |
| [Elite Dangerous binding files](game-bindings/README.md) | `go/internal/webapp/game_bindings.go`<br>`go/internal/webapp/targeting_bindings.go`<br>`go/internal/gamecontrol/keys.go` | Community catalogue of binding element names (EDRefCard bindingsData.py, link-only); Community automation tool reading .binds key names and DirectInput codes (EDAPGui EDKeys.py and directinput.py, link-only) | Frontier publishes no binding file format or element list; Frontier's EULA refuses automated retrieval (HTTP 403) | Which StartPreset line holds the Galaxy Map camera and UI panel controls: ERIDION uses line 1 (General); physically confirm with mixed General and Ship presets; Whether the game accepts a custom preset named ERIDION as the General preset: physically confirm; Frontier's terms restrict automation, and a reported moderator statement defines it as more than one in-game action per button press: review before any public distribution |
<!-- END GENERATED: coverage -->

## Source index

<!-- BEGIN GENERATED: sources -->
| Source | Service | Class | Version | Retrieved | Licence | Copy | Location | SHA-256 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| [fdapi-docs](https://github.com/Athanasius/fd-api/tree/5781f61b4a17758cb0a84789b67616d0c8e33883/docs) | frontier | community | git:Athanasius/fd-api@5781f61b4a17758cb0a84789b67616d0c8e33883 | 2026-12-05 | MIT for changes after 2021-05-28; earlier revisions CC-BY-4.0 (both permit redistribution with attribution; see LICENSE.md) | committed | `frontier/vendor/fd-api` | 6 files |
| [fdevids-frontier-api](https://github.com/EDCD/FDevIDs/tree/c7c29f7a13df543d4bc8b947eab29f88e06100fa/Frontier%20API) | frontier | community | git:EDCD/FDevIDs@c7c29f7a13df543d4bc8b947eab29f88e06100fa | 2026-12-05 | none (no licence file) | link-only | — | — |
| [frontier-developer-docs](https://user.frontierstore.net/developer/docs) | frontier | official | page dated 2019-01-22 | captured 2026-12-05 | Frontier developer agreement | unavailable (manual copy) | manual: `.cache/manual/frontier-developer-docs/` | `5f82f53eefe9` |
| [journal-manual-v38](https://hosting.zaonce.net/community/journal/v38/Journal_Manual_v38.pdf) | journal | official | v38 | 2026-12-05 | Frontier Developments copyright; no redistribution licence | cache-only | cache: `.cache/pinned/journal-manual-v38/` | `931b7d3a75b8` |
| [journal-manual-v37](https://hosting.zaonce.net/community/journal/v37/Journal_Manual_v37.pdf) | journal | official | v37 | 2026-12-05 | Frontier Developments copyright; no redistribution licence | cache-only | cache: `.cache/pinned/journal-manual-v37/` | `9570a379c27e` |
| [journal-schemas](https://github.com/jixxed/ed-journal-schemas/tree/1d8bf3d2b9d6e4591e59ec43afdc8ef232693c55) | journal | community | git:jixxed/ed-journal-schemas@1d8bf3d2b9d6e4591e59ec43afdc8ef232693c55 | 2026-12-10 | Apache-2.0 | committed | `journal/vendor/ed-journal-schemas` | 281 files |
| [inara-api-docs](https://inara.cz/elite/inara-api-docs/) | inara | official | unknown | captured 2026-12-05 | Inara terms; no redistribution licence | unavailable (manual copy) | manual: `.cache/manual/inara-api-docs/` | `6c449c339cfe` |
| [inara-api-devguide](https://inara.cz/elite/inara-api-devguide/) | inara | official | unknown | captured 2026-12-05 | Inara terms; no redistribution licence | unavailable (manual copy) | manual: `.cache/manual/inara-api-devguide/` | `a4e13c1f5079` |
| [inara-api-overview](https://inara.cz/elite/inara-api/) | inara | official | undated | captured 2026-12-05 | Inara terms; no redistribution licence | unavailable (manual copy) | manual: `.cache/manual/inara-api-overview/` | `addd84b8e05c` |
| [inara-slef](https://inara.cz/elite/inara-impexp-slef/) | inara | official | undated | captured 2026-12-05 | Inara terms; no redistribution licence | unavailable (manual copy) | manual: `.cache/manual/inara-slef/` | `0942becb47ec` |
| [edsm-api-v1](https://www.edsm.net/en/api-v1) | edsm | official | last revision Oct 6, 2020 | captured 2026-12-05 | EDSM terms; no redistribution licence | unavailable (manual copy) | manual: `.cache/manual/edsm-api-v1/` | `a275e0aa82bf` |
| [edsm-api-system-v1](https://www.edsm.net/en/api-system-v1) | edsm | official | last revision Mar 20, 2019 | captured 2026-12-05 | EDSM terms; no redistribution licence | unavailable (manual copy) | manual: `.cache/manual/edsm-api-system-v1/` | `f5260af32063` |
| [edsm-api-logs-v1](https://www.edsm.net/en/api-logs-v1) | edsm | official | last revision Nov 14, 2019 | captured 2026-12-05 | EDSM terms; no redistribution licence | unavailable (manual copy) | manual: `.cache/manual/edsm-api-logs-v1/` | `dafab1c24611` |
| [edsm-api-journal-v1](https://www.edsm.net/en/api-journal-v1) | edsm | official | last revision Nov 30, 2022 | captured 2026-12-05 | EDSM terms; no redistribution licence | unavailable (manual copy) | manual: `.cache/manual/edsm-api-journal-v1/` | `568d03cd1c26` |
| [edsm-api-commander-v1](https://www.edsm.net/en/api-commander-v1) | edsm | official | last revision Mar 21, 2019 | captured 2026-12-05 | EDSM terms; no redistribution licence | unavailable (manual copy) | manual: `.cache/manual/edsm-api-commander-v1/` | `6424b853b9f6` |
| [edsm-api-status-v1](https://www.edsm.net/en/api-status-v1) | edsm | official | last revision Dec 17, 2018 | captured 2026-12-05 | EDSM terms; no redistribution licence | unavailable (manual copy) | manual: `.cache/manual/edsm-api-status-v1/` | `6638742244c3` |
| [eddn-docs-and-schemas](https://github.com/EDCD/EDDN/tree/4ad669bb7bbe1eae080e4c354e786dca4db91f35) | eddn | official | git:EDCD/EDDN@4ad669bb7bbe1eae080e4c354e786dca4db91f35 | 2026-12-05 | BSD-3-Clause | committed | `eddn/vendor/EDDN` | 41 files |
| [spansh-openapi](https://docs.spansh.co.uk/api.openapi.json) | spansh | official | see document info.version | 2026-12-10 | no licence statement | cache-only | cache: `.cache/pinned/spansh-openapi/` | `8d074186cde5` |
| [spansh-galaxy-schema](https://docs.spansh.co.uk/galaxy.schema.json) | spansh | official | unknown | 2026-12-10 | no licence statement | cache-only | cache: `.cache/pinned/spansh-galaxy-schema/` | `3d1bc08c5a8c` |
| [spansh-systems-schema](https://docs.spansh.co.uk/systems.schema.json) | spansh | official | unknown | 2026-12-10 | no licence statement | cache-only | cache: `.cache/pinned/spansh-systems-schema/` | `819ae0a1228f` |
| [spansh-docs-index](https://docs.spansh.co.uk/) | spansh | official | unknown | 2026-12-10 | no licence statement | cache-only | cache: `.cache/pinned/spansh-docs-index/` | `acc84f9501e7` |
| [spansh-schemas-repo](https://github.com/spansh/elite_dangerous_schemas/tree/9355a09c054ebf0975a1e662a62dec46b303e990) | spansh | community | git:spansh/elite_dangerous_schemas@9355a09c054ebf0975a1e662a62dec46b303e990 | 2026-12-05 | none (no licence file) | link-only | — | — |
| [edastro-api-info](https://edastro.com/api-info.html) | edastro | official | unknown | 2026-12-10 | no licence statement | cache-only | cache: `.cache/pinned/edastro-api-info/` | `e86cd8b349a5` |
| [edastro-api-details](https://edastro.com/api-details.html) | edastro | official | unknown | 2026-12-10 | no licence statement | cache-only | cache: `.cache/pinned/edastro-api-details/` | `c9869d95dede` |
| [edastro-edmc-core](https://github.com/EDCD/EDMarketConnector/blob/main/plugins/edastro_core.py) | edastro | community | unpinned | 2026-12-05 | GPL-2.0 (EDMarketConnector) | link-only | — | — |
| [canonn-plugin-source](https://github.com/canonn-science/EDMC-Canonn/tree/472820fbb14dd6b41dffc483369baad7b161e098) | canonn | community | git:canonn-science/EDMC-Canonn@472820fbb14dd6b41dffc483369baad7b161e098 | 2026-12-05 | GPL-3.0 (cache-only by conservative project choice; the licence permits redistribution under its terms) | cache-only | cache: `.cache/pinned/canonn-plugin-source/` | 4 files |
| [canonn-release-7.4.1](https://github.com/canonn-science/EDMC-Canonn/releases/tag/7.4.1) | canonn | community | 7.4.1 | 2026-12-10 | GitHub page; GPL-3.0 project | cache-only | cache: `.cache/pinned/canonn-release-7.4.1/` | `2ace32173960` |
| [elitebgs-swagger](https://elitebgs.app/api/ebgs/v5/api-docs.json) | elitebgs | official | info.version 5.0.0 | 2026-12-05 | Apache-2.0 (generated from the elite-kode/elitebgs source) | committed | `elitebgs/vendor/api-docs.json` | `38e5d422c2c5` |
| [elitebgs-source](https://github.com/elite-kode/elitebgs/tree/d458e6fc2709e178b0d05bf89169de6d8f71717d) | elitebgs | official | git:elite-kode/elitebgs@d458e6fc2709e178b0d05bf89169de6d8f71717d | 2026-12-05 | Apache-2.0 | committed | `elitebgs/vendor/elitebgs` | 28 files |
| [raven-about](https://ravencolonial100-awcbdvabgze4c5cq.canadacentral-01.azurewebsites.net/About) | raven | official | unknown | 2026-12-05 | no licence statement | cache-only | cache: `.cache/pinned/raven-about/` | `59f96c459d49` |
| [raven-openapi](https://ravencolonial100-awcbdvabgze4c5cq.canadacentral-01.azurewebsites.net/openapi/v1.json) | raven | official | see document info.version | 2026-12-10 | no licence statement | cache-only | cache: `.cache/pinned/raven-openapi/` | `ee7b462444b3` |
| [galnet-cms-endpoint](https://cms.zaonce.net/en-GB/jsonapi/node/galnet_article) | galnet | observed | observed | 2026-12-05 | Frontier Developments content | link-only | — | — |
| [fdevids-readme-and-notes](https://github.com/EDCD/FDevIDs/tree/c7c29f7a13df543d4bc8b947eab29f88e06100fa) | fdevids | community | git:EDCD/FDevIDs@c7c29f7a13df543d4bc8b947eab29f88e06100fa | 2026-12-05 | none (no licence file) | cache-only | cache: `.cache/pinned/fdevids-readme-and-notes/` | 6 files |
| [ardent-api-source](https://github.com/iaincollins/ardent-api/tree/8531e4cea1043c02465adc2430d980035ed8d43c) | legacy-service | community | git:iaincollins/ardent-api@8531e4cea1043c02465adc2430d980035ed8d43c | 2026-12-05 | AGPL-3.0 (cache-only by conservative project choice; the licence permits redistribution under its terms) | cache-only | cache: `.cache/pinned/ardent-api-source/` | 10 files |
| [edrefcard-bindings-data](https://github.com/richardbuckle/EDRefCard/blob/master/www/scripts/bindingsData.py) | game-bindings | community | branch master, read 2026-12-13 | 2026-12-13 | see repository | link-only | — | — |
| [edapgui-edkeys](https://github.com/SumZer0-git/EDAPGui/blob/main/EDKeys.py) | game-bindings | community | branch main, read 2026-12-13 | 2026-12-13 | see repository | link-only | — | — |
| [edapgui-directinput](https://github.com/SumZer0-git/EDAPGui/blob/main/directinput.py) | game-bindings | community | branch main, read 2026-12-13 | 2026-12-13 | see repository | link-only | — | — |
| [frontier-ed-eula](https://frontierstore.net/ed-eula) | game-bindings | official | unknown | 2026-12-13 | Frontier terms | unavailable | — | — |
<!-- END GENERATED: sources -->

## Refresh workflow

The refresh command is bounded, explicit and read-only towards providers:

```sh
npm run docs:api-reference -- check            # offline: manifest, committed checksums, structural checks, generated tables
npm run docs:api-reference -- restore          # fill .cache/pinned/ with the pinned cache-only documents
npm run docs:api-reference -- fetch [ids...]   # download approved sources and write a change report
npm run docs:api-reference -- accept <ids...>  # pin the reviewed results of the last fetch, named one by one
npm run docs:api-reference -- import <id> <file> --captured YYYY-MM-DD --provenance "..."   # record a manually saved copy
npm run docs:api-reference -- render           # regenerate the tables in the README files
```

What the tool guarantees (`scripts/docs/api-reference.cjs`):
- **Approved sources only:** GET requests over HTTPS to hosts in `manifest.json` → `approvedHosts`. Redirects are followed only to approved hosts.
- **Bounded:** 30-second timeout, 25 MiB per document, at most 400 files per Git collection.
- **No credentials:**
  - no credentials, cookies or authorization headers are sent;
  - URLs carrying credential-like query parameters (`key`, `apikey`, `token`, `password`, `code`, `cmdr`, …) are refused;
  - Git listings run with credential helpers disabled.
  - It never performs authenticated requests or provider uploads.
- **Nothing replaced silently:** `fetch` writes only to `.cache/runs/<time>/`, with `report.md` (readable) and `run.json` (machine-readable). Pinned documents and the manifest change only when `accept` names each reviewed source ID; there is no "accept everything" shortcut.
- **Verified, all-or-nothing acceptance:**
  - Before writing anything, `accept` checks every selected download against the SHA-256 and byte count the fetch recorded, repeats the structural check, and confirms each committed collection still contains its licence file.
  - If any selected source fails, nothing is written, not even the sources that passed.
  - Files are then replaced atomically, with backups, and the manifest is written last. A failure part-way restores every previous file.
- **Incomplete collections cannot be accepted:** if a file listed in a successful upstream tree listing fails to download, the collection is reported as `incomplete`, never as a removal. Only files absent from a successful listing count as removed upstream.
- **Change detection:**
  - changed and newly available documents;
  - removed documents (HTTP 404/410);
  - unreachable sources, with refusals by sites that block automation named as such;
  - for Git collections: moved upstream branches, and added, changed, removed or failed files.
- **Structural checks, not conformance:**
  - Every JSON document must parse.
  - An OpenAPI/Swagger document must be a JSON object declaring `openapi` or `swagger` with a `paths` object.
  - A JSON Schema document must be a JSON object with at least one schema keyword.
  - These checks catch truncated, malformed or wrong-type downloads (including `null`, arrays and scalars) without crashing, but they do **not** validate full OpenAPI or JSON Schema conformance. Treat a passing check as "structurally plausible", not "valid against the specification".
- **Scope:** writes only inside `docs/api-reference/` and never modifies application code. Sources marked `refresh: false` (blocked sites, login-only pages, link-only references) are reported as skipped.

### Reviewing and committing an update

1. Run `fetch` for the sources to refresh and read `.cache/runs/<time>/report.md`.
2. For each change, compare the new document with the pinned one: open the downloaded file next to the committed or restored copy. For Git collections, read the upstream diff between the pinned and new commits.
3. Check that the licence still permits the copy status. If a licence changed, update `license`, `licenseFile` and `redistribution` in the manifest first.
4. Run `accept <id> [<id>...]` naming only the reviewed sources, then `render` and `check`. An `incomplete`, `invalid`, `removed`, `unreachable` or `error` outcome cannot be accepted: fix the cause and fetch again.
5. Update the affected service page: the contract summary, contradictions, open questions, and corrections to ERIDION notes such as `docs/integrations/service-contracts.md`.
6. Commit the manifest, vendor files and pages together, in one commit per service where practical, with the upstream versions in the message. Never commit `.cache/`.

### Adding a source

Add an entry to `manifest.json` with `id`, `provider`, `title`, `classification`, `canonicalUrl`, `version`, `license`, `redistribution`, `limitations`, and either `url` (single document) or `git` (`repo`, `ref`, `commit`, `include` patterns). Add its host to `approvedHosts` only after checking that it is the provider's own documentation host. Then run `fetch <id>`, review, and `accept <id>`.

### Importing manually saved documentation

EDSM and Inara refuse automated requests, and that refusal must not be worked around. When their documentation is needed offline:

1. Open the page in a normal browser, **signed out**, so the copy contains no account or commander data. Save it (for example *Save Page As → HTML only*, or *Print → PDF*).
2. Record it:

   ```sh
   npm run docs:api-reference -- import edsm-api-logs-v1 ~/Downloads/api-logs-v1.html \
     --captured 2026-12-05 --provenance "Saved signed out from https://www.edsm.net/en/api-logs-v1 with Firefox, HTML only"
   ```

   The copy goes to `.cache/manual/<id>/`, which is Git-ignored and never committed. The manifest gains a `manual` record: file name, SHA-256, byte count, capture date, import date, provenance and canonical URL. The source's copy status stays `unavailable`.
3. Run `render` and `check`, then commit the manifest and page changes. `check` verifies the local copy against its recorded checksum whenever the copy is present.

Do not import pages saved while signed in, pages showing API keys, or private correspondence.

## Licensing and security

- Committed upstream documents are unmodified and keep their licence file next to them:
  - EDDN: BSD-3-Clause;
  - jixxed/ed-journal-schemas: Apache-2.0;
  - elite-kode/elitebgs: Apache-2.0;
  - Athanasius/fd-api: MIT, with earlier revisions under CC-BY-4.0.
- Documents without a redistribution licence are cache-only or link-only: Frontier's Journal manual, Spansh, EDAstro, Raven Colonial and FDevIDs.
- The GPL-3.0 EDMC-Canonn and AGPL-3.0 Ardent sources are cache-only by a **conservative project choice**, not because those licences forbid redistribution. Both permit redistribution under their terms. They are reference code, not documentation, and committing them would add copyleft notice and source-offer obligations to the library for little benefit. A maintainer may commit them later with their licences if that trade-off changes.
- Committed vendor files are marked `-text` in `.gitattributes`, so Windows checkouts keep their pinned bytes (no line-ending conversion).
- The library contains no API keys, OAuth tokens, commander data, authenticated responses or private correspondence. Committed sources were scanned for credentials and personal data before they were pinned. Live structural fixtures elsewhere in the repository are sanitised (`go/internal/providers/testdata/README.md`).
- No galaxy databases or data dumps are downloaded. Only their schemas are referenced.

## Not shipped

- The canonical binary embeds only the built frontend (`go/internal/frontend/dist`).
- The preview archives copy named documents from `docs/handoffs`, `docs/testing`, `docs/integrations` and `docs/maintenance`, never `docs/api-reference`.
- `tests/build/api-reference.test.cjs` checks the packaging configuration, and the delivery notes for this library record a built-binary check.
