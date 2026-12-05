# Spansh

Labels: **[Official]** provider documentation · **[Community]** community-maintained documentation · **[Observed]** behaviour ERIDION observed or probed · **[ERIDION]** an ERIDION implementation decision, not a provider rule.

## Contract summary

- **[Official]** `api.openapi.json` (OpenAPI 3.1.0, API version 3.3.0, server `https://spansh.co.uk/api`) documents `GET /dump/{id64}`, `/system/{id64}`, `/body/{id64}` and `/station/{marketId}`. The galaxy and systems dump JSON Schemas describe the dump formats; the dumps are never downloaded. All are cache-only, since no licence is stated.
- **[Observed]** The route planner endpoints are **not** in the published document:
  - jobs posted to `/api/route`, `/api/riches/route`, `/api/exobiology/route`, `/api/tourist/route` and `/api/colonisation/route`;
  - results polled at `/api/results/{job}`;
  - the Powerplay search `POST /api/systems/search`.

  Treat their shapes as observed behaviour, enforced by `go/internal/providers/spansh_contract.go`.
- **[ERIDION]** Responses must carry the exact requested identity (`id64`/`market_id`). Lookups share one durable budget of one request per minute, and HTTP 429 `Retry-After` is honoured.

## Unresolved

Rate limits are not published. The planner contract is undocumented.

## Documents and coverage

<!-- BEGIN GENERATED: documents -->
**ERIDION integration**

- `go/internal/providers/reference.go`: system, body, station and dump lookups
- `go/internal/providers/spansh_plan.go`: Route planner jobs
- `go/internal/providers/spansh_astronomy.go`: Bounded astronomy dump read
- `go/internal/providers/spansh_contract.go`: Response validation

**Reference documents** (from `manifest.json`)

- **Spansh API OpenAPI document** (`spansh-openapi`, official)
  - Source: <https://docs.spansh.co.uk/api.openapi.json>; version `see document info.version`; retrieved 2026-12-05
  - Licence: no licence statement; copy: cache-only (`.cache/pinned/spansh-openapi/`, `410cfab139c9`)
  - Limitations: Covers the documented lookup endpoints; the route planner endpoints ERIDION uses are not in it.
- **Spansh galaxy dump JSON Schema** (`spansh-galaxy-schema`, official)
  - Source: <https://docs.spansh.co.uk/galaxy.schema.json>; version `unknown`; retrieved 2026-12-05
  - Licence: no licence statement; copy: cache-only (`.cache/pinned/spansh-galaxy-schema/`, `beb1189091ef`)
  - Limitations: Schema only; the dumps themselves are not downloaded.
- **Spansh systems dump JSON Schema** (`spansh-systems-schema`, official)
  - Source: <https://docs.spansh.co.uk/systems.schema.json>; version `unknown`; retrieved 2026-12-05
  - Licence: no licence statement; copy: cache-only (`.cache/pinned/spansh-systems-schema/`, `759a496d8bc3`)
  - Limitations: Schema only.
- **Spansh documentation index** (`spansh-docs-index`, official)
  - Source: <https://docs.spansh.co.uk/>; version `unknown`; retrieved 2026-12-05
  - Licence: no licence statement; copy: cache-only (`.cache/pinned/spansh-docs-index/`, `8d2487df2801`)
  - Limitations: HTML page; content may change without notice.
- **spansh/elite_dangerous_schemas** (`spansh-schemas-repo`, community)
  - Source: <https://github.com/spansh/elite_dangerous_schemas/tree/9355a09c054ebf0975a1e662a62dec46b303e990>; version `git:spansh/elite_dangerous_schemas@9355a09c054ebf0975a1e662a62dec46b303e990`; retrieved 2026-12-05
  - Licence: none (no licence file); copy: link-only
  - Limitations: No licence file; linked only.

**Coverage**

- Missing: No licence or redistribution statement for the documentation; Route planner, results and Powerplay search endpoints are not in the published OpenAPI document
- Open questions: Rate limits are not published; Planner job and result endpoints are observed behaviour
<!-- END GENERATED: documents -->
