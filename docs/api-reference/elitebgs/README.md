# EliteBGS

Labels: **[Official]** provider documentation · **[Community]** community-maintained documentation · **[Observed]** behaviour ERIDION observed or probed · **[ERIDION]** an ERIDION implementation decision, not a provider rule.

## Contract summary

- **[Official]** `vendor/api-docs.json` is the Swagger 2.0 document the service serves (V5 5.0.0, base `/api/ebgs/v5`). It lists `systems`, `factions`, `stations` (paged: `docs`, `total`, `limit`, `page`, `pages`) and `ticks` (`timeMin`, `timeMax` in epoch milliseconds, checked against `updated_at`).
- **[Official] Source:** `vendor/elitebgs/backend/routes/elite_bgs_api/v5/tick_times.js` shows that without parameters `/ticks` returns **only the latest tick**. With only `timeMin` or only `timeMax`, it returns a seven-day window.
- **[Official] Contradiction:** the tick model stores `{time, updated_at}`, so the route returns an array of `{_id, time, updated_at, __v}`. The Swagger `TickTimesV5` definition (`last_tick`, `history`) does not match the route. ERIDION accepts both shapes.
- **[Observed]** On 2026-12-05 the data routes accepted TLS but sent no reply within 25 s, while the specification route answered in 0.17 s.
- **[ERIDION]** ERIDION requests an eight-day tick window and sends only `name` and `page` for current lookups. See [service contracts](../../integrations/service-contracts.md#elitebgs).

## Correction to the G4H follow-up notes

The follow-up called the old diagnostic an "unbounded tick-history request". The source above shows that a parameterless `/ticks` returns a single record, so it was never a large request. That agrees with the follow-up's conclusion: the timeouts came from the data API not answering.

## Documents and coverage

<!-- BEGIN GENERATED: documents -->
**ERIDION integration**

- `go/internal/providers/community_reference.go`: v5 systems, factions, stations and bounded ticks
- `go/internal/history/ticks.go`: Tick storage

**Reference documents** (from `manifest.json`)

- **EliteBGS V5 Swagger 2.0 document (served)** (`elitebgs-swagger`, official)
  - Source: <https://elitebgs.app/api/ebgs/v5/api-docs.json>; version `info.version 5.0.0`; retrieved 2026-12-05
  - Licence: Apache-2.0 (generated from the elite-kode/elitebgs source); copy: committed (`elitebgs/vendor/api-docs.json`, `38e5d422c2c5`)
  - Limitations: Served output of the deployed API. Compare with the pinned source when they disagree.
- **EliteBGS swagger definitions and v5 routes (elite-kode/elitebgs)** (`elitebgs-source`, official)
  - Source: <https://github.com/elite-kode/elitebgs/tree/d458e6fc2709e178b0d05bf89169de6d8f71717d>; version `git:elite-kode/elitebgs@d458e6fc2709e178b0d05bf89169de6d8f71717d`; retrieved 2026-12-05
  - Licence: Apache-2.0; copy: committed (`elitebgs/vendor/elitebgs`, 28 files)
  - Limitations: Source code, not prose documentation; the deployed service may run a different revision.

**Coverage**

- Missing: The documentation site is a client-rendered app; its text is not separately archived
- Open questions: The Swagger TickTimesV5 definition (last_tick/history) contradicts the route source, which returns {time, updated_at} records; On 2026-12-05 the data routes accepted TLS but sent no reply; the live tick reply could not be observed; Rate limits are not published
<!-- END GENERATED: documents -->
