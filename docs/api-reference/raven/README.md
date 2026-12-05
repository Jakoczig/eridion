# Raven Colonial

Labels: **[Official]** provider documentation · **[Community]** community-maintained documentation · **[Observed]** behaviour ERIDION observed or probed · **[ERIDION]** an ERIDION implementation decision, not a provider rule.

## Contract summary

- **[Official]** The About page describes build projects keyed by `buildId`, lower-case language-agnostic commodity names, and the project and commander endpoints. It links the complete OpenAPI 3.1.1 document at `/openapi/v1.json`. Both are cached; no licence is stated.
- **[Observed]** `GET /api/system/{id64}`, which ERIDION reads, is **not** in the published OpenAPI document; only `/api/system/{id64}/{marketId}/...` writes are listed. Treat the read as observed behaviour.
- **[ERIDION]** ERIDION reads only `system`, `project`, `project/{id}/last` and `project/{id}/stats`, keeps project progress fields only, and never reads commander or contributor lists. Writes are disabled.

## Documents and coverage

<!-- BEGIN GENERATED: documents -->
**ERIDION integration**

- `go/internal/providers/community_reference.go`: system and project reads

**Reference documents** (from `manifest.json`)

- **Raven Colonial About page** (`raven-about`, official)
  - Source: <https://ravencolonial100-awcbdvabgze4c5cq.canadacentral-01.azurewebsites.net/About>; version `unknown`; retrieved 2026-12-05
  - Licence: no licence statement; copy: cache-only (`.cache/pinned/raven-about/`, `59f96c459d49`)
  - Limitations: Describes the service, not a full API reference.
- **Raven Colonial OpenAPI document** (`raven-openapi`, official)
  - Source: <https://ravencolonial100-awcbdvabgze4c5cq.canadacentral-01.azurewebsites.net/openapi/v1.json>; version `see document info.version`; retrieved 2026-12-05
  - Licence: no licence statement; copy: cache-only (`.cache/pinned/raven-openapi/`, `477065ddcd5a`)
  - Limitations: Linked from the About page as the complete request definitions. No licence statement.

**Coverage**

- Missing: GET /api/system/{id64}, which ERIDION reads, is not in the published OpenAPI document; No licence or rate-limit statement
- Open questions: Canonical host and write authentication model (writes are disabled)
<!-- END GENERATED: documents -->
