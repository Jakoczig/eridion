# EDAstro

Labels: **[Official]** provider documentation · **[Community]** community-maintained documentation · **[Observed]** behaviour ERIDION observed or probed · **[ERIDION]** an ERIDION implementation decision, not a provider rule.

## Contract summary

- **[Official] Retrieval** (API details page, cached):
  - `GET https://edastro.com/api/starsystem?q=<name or id64>` returns one system, and a comma-separated list returns up to 10.
  - GEC endpoints include `https://edastro.com/gec/json/rare`.
  - Every retrieval endpoint is rate-limited to **100 requests per 15 minutes**, with counters in the HTTP headers.
- **[Official] Submission** (API information page, cached): `POST https://edastro.com/api/journal` for the low-volume journal events the API lists as wanted (carriers, codex, organic scans). Clients send only the requested event types.
- **[Community]** EDMC's `plugins/edastro_core.py` is a reference uploader.
- **[ERIDION]** ERIDION sends single-system `starsystem` lookups and reads the GEC rare layer with a 24-hour cache. Uploads are unavailable in this build.

## Documents and coverage

<!-- BEGIN GENERATED: documents -->
**ERIDION integration**

- `go/internal/providers/read.go`: GEC rare POI layer and starsystem lookup
- `go/internal/providers/manager.go`: Journal upload endpoint (publication unavailable in this build)

**Reference documents** (from `manifest.json`)

- **EDAstro API information** (`edastro-api-info`, official)
  - Source: <https://edastro.com/api-info.html>; version `unknown`; retrieved 2026-12-05
  - Licence: no licence statement; copy: cache-only (`.cache/pinned/edastro-api-info/`, `891a6656028a`)
  - Limitations: HTML page.
- **EDAstro API details** (`edastro-api-details`, official)
  - Source: <https://edastro.com/api-details.html>; version `unknown`; retrieved 2026-12-05
  - Licence: no licence statement; copy: cache-only (`.cache/pinned/edastro-api-details/`, `d264fa8ee4be`)
  - Limitations: HTML page.
- **EDMC EDAstro core plugin (reference client)** (`edastro-edmc-core`, community)
  - Source: <https://github.com/EDCD/EDMarketConnector/blob/main/plugins/edastro_core.py>; version `unpinned`; retrieved 2026-12-05
  - Licence: GPL-2.0 (EDMarketConnector); copy: link-only
  - Limitations: Linked for the upload contract; not pinned.

**Coverage**

- Missing: No licence or redistribution statement
- Open questions: Rate limits and caching expectations for the GEC JSON
<!-- END GENERATED: documents -->
