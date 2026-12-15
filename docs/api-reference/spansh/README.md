# Spansh

Labels: **[Official]** provider documentation · **[Community]** community-maintained documentation · **[Observed]** behaviour ERIDION observed or probed · **[ERIDION]** an ERIDION implementation decision, not a provider rule.

## Contract summary

- **[Official]** `api.openapi.json` (API version 3.5.0, server `https://spansh.co.uk/api`, reviewed 2026-12-10) documents:
  - lookups: `GET /dump/{id64}`, `/system/{id64}`, `/body/{id64}`, `/station/{marketId}`;
  - searches: `/systems`, `/stations`, `/search`, `/nearest` and the searchable and sortable field lists;
  - route planners: `POST /route`, `/tourist/route`, `/riches/route`, `/exobiology/route`, `/colonisation/route` and others, as `application/x-www-form-urlencoded`;
  - results: `GET /results/{job}`. An expired route is queued again under the same job.
- **[Official] Planner limits ERIDION follows:** `range` from 10 LY, at most 10 `via` systems, `max_results` 1 to 1000, `max_distance` more than 0 and left out for no limit, `final_destination` and `to` left out when there is none.
- **[Observed]** The Powerplay search `POST /api/systems/search` is not in the document. Its shape is enforced by `go/internal/providers/powerplay.go`.
- **[Observed]** On 2026-12-10 stations listed the raw service token `UnderworldContact` beside "Interstellar Factors Contact", and systems mixed `Anarchy` with raw `$GALAXY_MAP_SECURITY_…_criminal;` tokens. ERIDION reads only the exact `UnderworldContact` as a Record Cleaner.
- **[ERIDION]** Responses must carry the exact requested identity (`id64`/`market_id`). Lookups share one durable budget of one request per minute, and HTTP 429 `Retry-After` is honoured. Route astronomy (`/api/dump/{id64}`, G4I) has its own budget with 6 s spacing; it shares the 429 backoff. Since 16 December 2026 the route planner (submission and result polls) has its own budget without local spacing: one calculation runs at a time, an identical request reuses the stored one, and a calculation is refused only while Spansh's 429 `Retry-After` wait (in memory or durable) is in force (`go/internal/providers/spansh_plan.go`).

### Neutron supercharge multiplier (12 December, final round)

- **[Official]** Spansh API 3.5.0 documents `supercharge_multiplier` for the neutron plotter (see `vendor/`).
- **[Official]** Frontier's Caspian Explorer update notes state that the Mk II supercruise overcharge (SCO) frame shift drive gets a ×6 neutron and white-dwarf boost; conventional and first-generation SCO drives keep ×4 ([forum thread 643685](https://forums.frontier.co.uk/threads/643685/)).
- **[Community]** EDCD FDevIDs `outfitting.csv`: the Mk II SCO drive is `int_hyperdrive_overcharge_size8_class5_overchargebooster_mkii` (id 129038968). The community wiki pages for the drives refused automated reading (HTTP 402) and were not used.
- **[ERIDION]** The planner proposes the multiplier from the fitted frame shift drive of the verified last loadout, never from the hull name: 6 for that item, 4 for any other `int_hyperdrive_*` item (conventional or SCO), none when the loadout is unverified or the item is unknown (the planner then defaults to 4 and never silently to 6). It follows ship and drive changes; a value the player chose stays. `providers.TestSuperchargeMultiplierIsTransmitted` checks the parameter in the request form.

### Planner request fields observed in Spansh's own web client

- **[Observed]** Read on 2026-12-05 from the public `spansh.co.uk` web application bundle. No job was submitted.
  - The client posts `application/x-www-form-urlencoded`, with arrays as repeated keys (`via=A&via=B`).
  - A system may be given as a name or as an id64.
- **[Observed]** Fields per endpoint:

  | Endpoint | Fields |
  | --- | --- |
  | `/api/route` (neutron) | `range`, `from`, `to`, `via` (repeated), `supercharge_multiplier` (4, or 6 for overcharge) |
  | `/api/tourist/route` | `range`, `source`, `final_destination`, `destination` (repeated), `loop` (0/1) |
  | `/api/riches/route` | `radius`, `range`, `from`, optional `to`, `max_results`, `max_distance`, `min_value`, `use_mapping_value` (0/1), `avoid_thargoids` (0/1), `loop` (0/1) |
  | `/api/riches/route` (Ammonia, Earth-like, Rocky/HMC) | the same, with `min_value=1` and repeated `body_types`, without `use_mapping_value` |
  | `/api/exobiology/route` | `radius`, `range`, `from`, optional `to`, `max_results`, `max_distance`, `min_value`, `avoid_thargoids` (0/1), `loop` (0/1) |
  | `/api/colonisation/route` | `source_system`, `destination_system` |

- **[Observed]** Replies:
  - A queued job answers `{"status":"queued","job":…}`.
  - An error answers `{"status":"error","error":…}` or a non-2xx status with a body.
- **[Observed] `efficiency` (resolved in G4I follow-up):** the current web client sends no `efficiency` parameter. The word does not occur anywhere in the first-party application bundle (`elite-dangerous-gui-7da3a87ed2a536a18714b3049b234f9c.js`, SHA-256 `215659dce0b1a44dcd775b0cec9c0e12d85eb219e029599a844515915b4f6c95`, re-checked 2026-12-05).
  - ERIDION no longer sends it. It is still accepted from older displays and ignored.
  - The regression test now expects the four-field neutron form.
- **[Observed] Physical HTTP 400, cause still unverified:** physical tests on G4H saw HTTP 400 from `POST /api/route` at 2026-12-04 13:12:09 and 13:13:14 UTC. The G4H log has no reply body.
  - The rejected request still sent `efficiency`. The current client's other fields and serialization (form-urlencoded, repeated `via`) match ERIDION's.
  - Systems unknown to Spansh are a second candidate. The web client resolves names through its own search before plotting; ERIDION sends the typed name.
  - Since G4I the local log records Spansh's `error` text and the submitted field shapes (never values), and the planner shows the reason.
- **Physical test procedure** (no credentials involved):
  1. Enable verbose logging in the launcher.
  2. Plan a neutron route between two well-known systems (for example Sol to Colonia) at a realistic jump range.
  3. If it is rejected, read the planner's reason and the `spansh.planner` record in the exported diagnostics.
  4. Repeat once with an intentionally misspelled origin to see Spansh's unknown-system reply.

- **[Observed]** 2026-12-11, 18:49 UTC, physical session: `POST /api/route` answered HTTP 400 with `{"error":"Could not find starting system"}` for a system the commander was in. Spansh's `/api/dump` had no record of it either (HTTP 404). This is a legitimate provider limitation, not a malformed request.
- **[ERIDION]** For that reply ERIDION asks `GET /api/nearest?x=&y=&z=` (official, API 3.5.0) with the system's journal coordinates and offers the known system it returns as a starting point. Only the three coordinates are sent; nothing is substituted until the player chooses. Since 16 December 2026 that one click (Start from / Finish at) accepts the suggestion and submits the recalculation at once. These reads have their own spacing of 2 s (10 s until 16 December); a lookup inside it waits its turn instead of being refused. They share Spansh's HTTP 429 backoff, and a 429 on this endpoint is recorded for every Spansh budget (`go/internal/providers/spansh_nearest.go`).

## Unresolved

Rate limits are not published. The planner contract has been published since API 3.5.0; the field table above was read earlier from the web client and agrees with it. The cause of the G4H HTTP 400 is open; `efficiency` is no longer sent (see above).

## Documents and coverage

<!-- BEGIN GENERATED: documents -->
**ERIDION integration**

- `go/internal/providers/reference.go`: system, body, station and dump lookups
- `go/internal/providers/spansh_plan.go`: Route planner jobs
- `go/internal/providers/spansh_astronomy.go`: Bounded astronomy dump read
- `go/internal/providers/spansh_nearest.go`: Known system nearest a position (alternative planner origin)
- `go/internal/providers/spansh_contract.go`: Response validation

**Reference documents** (from `manifest.json`)

- **Spansh API OpenAPI document** (`spansh-openapi`, official)
  - Source: <https://docs.spansh.co.uk/api.openapi.json>; version `see document info.version`; retrieved 2026-12-10
  - Licence: no licence statement; copy: cache-only (`.cache/pinned/spansh-openapi/`, `8d074186cde5`)
  - Limitations: API 3.5.0 documents lookups, searches, route planners and results. The Powerplay search endpoint ERIDION uses is not in it.
- **Spansh galaxy dump JSON Schema** (`spansh-galaxy-schema`, official)
  - Source: <https://docs.spansh.co.uk/galaxy.schema.json>; version `unknown`; retrieved 2026-12-10
  - Licence: no licence statement; copy: cache-only (`.cache/pinned/spansh-galaxy-schema/`, `3d1bc08c5a8c`)
  - Limitations: Schema only; the dumps themselves are not downloaded.
- **Spansh systems dump JSON Schema** (`spansh-systems-schema`, official)
  - Source: <https://docs.spansh.co.uk/systems.schema.json>; version `unknown`; retrieved 2026-12-10
  - Licence: no licence statement; copy: cache-only (`.cache/pinned/spansh-systems-schema/`, `819ae0a1228f`)
  - Limitations: Schema only.
- **Spansh documentation index** (`spansh-docs-index`, official)
  - Source: <https://docs.spansh.co.uk/>; version `unknown`; retrieved 2026-12-10
  - Licence: no licence statement; copy: cache-only (`.cache/pinned/spansh-docs-index/`, `acc84f9501e7`)
  - Limitations: HTML page; content may change without notice.
- **spansh/elite_dangerous_schemas** (`spansh-schemas-repo`, community)
  - Source: <https://github.com/spansh/elite_dangerous_schemas/tree/9355a09c054ebf0975a1e662a62dec46b303e990>; version `git:spansh/elite_dangerous_schemas@9355a09c054ebf0975a1e662a62dec46b303e990`; retrieved 2026-12-05
  - Licence: none (no licence file); copy: link-only
  - Limitations: No licence file; linked only.

**Coverage**

- Missing: No licence or redistribution statement for the documentation; The Powerplay search (POST /api/systems/search) is not in the published OpenAPI document
- Open questions: Rate limits are not published; Service, security and government names mix old words and new 4.5 tokens (10 December 2026)
<!-- END GENERATED: documents -->
