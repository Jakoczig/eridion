# Integrations of the legacy reference service

Labels: **[Official]** provider documentation · **[Community]** community-maintained documentation · **[Observed]** behaviour ERIDION observed or probed · **[ERIDION]** an ERIDION implementation decision, not a provider rule.

The bundled reference service (`src/service`) predates the Go canonical build and keeps a few integrations of its own. They are listed so agents do not mistake them for canonical-build contracts.

- **[Community]** The Ardent Insight API v2 (`https://api.ardent-insight.com/v2`), used by `src/service/lib/event-handlers/mining.js`. The README and routes are cached at a pinned commit (AGPL-3.0; cache-only by a conservative project choice, since the licence itself permits redistribution under its terms).
- **[ERIDION]** EDSM bodies and estimated value are read by `src/service/lib/edsm.js` (see [EDSM](../edsm/README.md)).
- Media links (YouTube) are used by `src/service/lib/video-manager.js`. There is no API contract; links only.

## Documents and coverage

<!-- BEGIN GENERATED: documents -->
**ERIDION integration**

- `src/service/lib/event-handlers/mining.js`: Ardent Insight API v2 (commodity and market data)
- `src/service/lib/edsm.js`: EDSM bodies and estimated value
- `src/service/lib/video-manager.js`: Media links (YouTube)

**Reference documents** (from `manifest.json`)

- **Ardent API README and routes (iaincollins/ardent-api)** (`ardent-api-source`, community)
  - Source: <https://github.com/iaincollins/ardent-api/tree/8531e4cea1043c02465adc2430d980035ed8d43c>; version `git:iaincollins/ardent-api@8531e4cea1043c02465adc2430d980035ed8d43c`; retrieved 2026-12-05
  - Licence: AGPL-3.0 (cache-only by conservative project choice; the licence permits redistribution under its terms); copy: cache-only (`.cache/pinned/ardent-api-source/`, 10 files)
  - Limitations: Used only by the legacy reference service.

**Coverage**

- Missing: These integrations belong to the bundled reference service, not the Go canonical build
- Open questions: Ardent rate limits and terms
<!-- END GENERATED: documents -->
