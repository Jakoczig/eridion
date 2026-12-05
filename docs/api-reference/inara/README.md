# Inara

Labels: **[Official]** provider documentation · **[Community]** community-maintained documentation · **[Observed]** behaviour ERIDION observed or probed · **[ERIDION]** an ERIDION implementation decision, not a provider rule.

## Contract summary

- **[Official]** The API documentation (<https://inara.cz/elite/inara-api-docs/>) and developer guide (<https://inara.cz/elite/inara-api-devguide/>) are the authority. On 2026-12-05 both answered automated requests with HTTP 503, an anti-bot page, so **no copy is in this library**. Do not work around the refusal. A maintainer can save the pages signed out in a browser and record them with `npm run docs:api-reference -- import inara-api-docs <file> --captured YYYY-MM-DD --provenance "..."`. The copy stays Git-ignored, and the manifest records its checksum, capture date and provenance (see the [library README](../README.md#importing-manually-saved-documentation)).
- **[ERIDION]** ERIDION sends `POST https://inara.cz/inapi/v1/` with a JSON `header` (`appName` `ERIDION`, `appVersion`, `isBeingDeveloped`, `APIkey`, optional `commanderName`) and `events`. It reads `getCommanderProfile` and `getCommunityGoalsRecent`. Uploads batch up to 16 events at least 60 s apart, and are unavailable in the current build. Details: [service contracts](../../integrations/service-contracts.md#inara).
- **[Observed]** A header `eventStatus` of 400 means the request or key was rejected. Per-event statuses 200 and 202 confirm their own events.

## Before relying on a detail

Re-read the official pages for rate limits, batching limits and event schemas, because none of them is archived here.

## Documents and coverage

<!-- BEGIN GENERATED: documents -->
**ERIDION integration**

- `go/internal/providers/read.go`: getCommanderProfile and getCommunityGoalsRecent reads
- `go/internal/providers/diagnostics.go`: Read-only key and identity test
- `go/internal/providers/manager.go`: Upload dispatch (publication unavailable in this build)

**Reference documents** (from `manifest.json`)

- **Inara API documentation** (`inara-api-docs`, official)
  - Source: <https://inara.cz/elite/inara-api-docs/>; version `unknown`; retrieved 2026-12-05
  - Licence: Inara terms; no redistribution licence; copy: unavailable
  - Limitations: HTTP 503 anti-bot page for automated requests on 2026-12-05. Do not work around it; save the page signed out in a browser and record it with `import` (README, 'Importing manually saved documentation').
- **Inara API developer guide** (`inara-api-devguide`, official)
  - Source: <https://inara.cz/elite/inara-api-devguide/>; version `unknown`; retrieved 2026-12-05
  - Licence: Inara terms; no redistribution licence; copy: unavailable
  - Limitations: HTTP 503 anti-bot page for automated requests on 2026-12-05. Do not work around it; save the page signed out in a browser and record it with `import` (README, 'Importing manually saved documentation').

**Coverage**

- Missing: Inara's API documentation and developer guide answer automated requests with HTTP 503 (anti-bot page); a maintainer must save them from a browser
- Open questions: Current per-key rate limits and batching limits must be re-read from the official pages; Application registration identity ERIDION is preserved; its approval scope is outside this library
<!-- END GENERATED: documents -->
