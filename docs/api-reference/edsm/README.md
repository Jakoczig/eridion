# EDSM

Labels: **[Official]** provider documentation · **[Community]** community-maintained documentation · **[Observed]** behaviour ERIDION observed or probed · **[ERIDION]** an ERIDION implementation decision, not a provider rule.

## Contract summary

- **[Official]** EDSM's API pages (systems `api-v1`, system `api-system-v1`, logs `api-logs-v1`, journal `api-journal-v1`) are the authority. They answer automated requests with HTTP 403, so **no copy or checksum is in this library**. Do not work around the refusal: save the pages signed out in a browser and record them with `npm run docs:api-reference -- import edsm-api-logs-v1 <file> --captured YYYY-MM-DD --provenance "..."` (see the [library README](../README.md#importing-manually-saved-documentation)). The copy stays Git-ignored.
- **[ERIDION] Endpoints used:**
  - `GET /api-v1/system`, `/api-system-v1/bodies` and `/api-system-v1/stations` for community system information;
  - `GET /api-v1/sphere-systems` and `/api-system-v1/stations[/market|/shipyard|/outfitting]` for public reference;
  - `POST /api-logs-v1/get-logs` for the account flight log;
  - `POST /api-journal-v1` for uploads, which are unavailable in this build.
- **[Observed] msgnum:** 1xx is success, 203 means the commander name or API key was not found, and 429 is EDSM's API rate limit (the maintainer reports it is documented). Upload receipts are interpreted as the EDMC EDSM plugin does: 1xx confirmed, 2xx refused, 5xx saved for later.
- **[ERIDION]** All EDSM requests share one durable budget of one request per minute. A `msgnum` 429 without `Retry-After` causes a 10-minute backoff. See [service contracts](../../integrations/service-contracts.md#edsm).

## Unresolved

The official per-endpoint rate limits, the full `msgnum` list and the get-logs date-window limits must be re-read in a browser. Until then, keep ERIDION's conservative budget.

## Documents and coverage

<!-- BEGIN GENERATED: documents -->
**ERIDION integration**

- `go/internal/community/community.go`: Public system, bodies and stations lookups (api-v1/system, api-system-v1/bodies, api-system-v1/stations)
- `go/internal/providers/edsm_reference.go`: Public reference: sphere-systems, stations, market, shipyard, outfitting
- `go/internal/providers/read.go`: Account flight log (api-logs-v1/get-logs)
- `go/internal/providers/edsm_receipts.go`: Journal upload receipts (publication unavailable in this build)
- `src/service/lib/edsm.js`: Legacy reference service: bodies and estimated value

**Reference documents** (from `manifest.json`)

- **EDSM Systems API v1** (`edsm-api-v1`, official)
  - Source: <https://www.edsm.net/en/api-v1>; version `unknown`; retrieved 2026-12-05
  - Licence: EDSM terms; no redistribution licence; copy: unavailable
  - Limitations: HTTP 403 for automated requests; not retrieved. Do not work around the refusal; save the page signed out in a browser and record it with `import`.
- **EDSM System API v1 (bodies, stations, markets)** (`edsm-api-system-v1`, official)
  - Source: <https://www.edsm.net/en/api-system-v1>; version `unknown`; retrieved 2026-12-05
  - Licence: EDSM terms; no redistribution licence; copy: unavailable
  - Limitations: HTTP 403 for automated requests; not retrieved. Do not work around the refusal; save the page signed out in a browser and record it with `import`.
- **EDSM Commander logs API v1** (`edsm-api-logs-v1`, official)
  - Source: <https://www.edsm.net/en/api-logs-v1>; version `unknown`; retrieved 2026-12-05
  - Licence: EDSM terms; no redistribution licence; copy: unavailable
  - Limitations: HTTP 403 for automated requests; not retrieved. Do not work around the refusal; save the page signed out in a browser and record it with `import`.
- **EDSM Journal upload API v1** (`edsm-api-journal-v1`, official)
  - Source: <https://www.edsm.net/en/api-journal-v1>; version `unknown`; retrieved 2026-12-05
  - Licence: EDSM terms; no redistribution licence; copy: unavailable
  - Limitations: HTTP 403 for automated requests; not retrieved. Do not work around the refusal; save the page signed out in a browser and record it with `import`.

**Coverage**

- Missing: Every EDSM documentation page refuses automated fetches (HTTP 403); nothing could be retrieved or checksummed
- Open questions: Per-endpoint rate limits for public and log APIs; Full msgnum code list, including the documented 429; Get-logs date-window limits
<!-- END GENERATED: documents -->
