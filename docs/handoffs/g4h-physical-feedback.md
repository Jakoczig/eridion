# G4H physical gameplay feedback corrections

This batch addresses the defects and requests from the maintainer's physical testing of the G4G candidate `50748ddf2e3548992082b977f28a612704427215`.

- **Branch:** `go/g4h-physical-feedback`, as a draft pull request stacked on PR #40. The verified G4G candidate is unchanged.
- **Out of scope:** no interface redesign, no reopened architecture, no unrelated features, no production uploads, no merge, release or deployment.
- **Unchanged:** publication stays unavailable, and the accepted B2, persistence and performance implementations are untouched apart from added log statements.

| Item | Value |
| --- | --- |
| Baseline | `50748ddf2e3548992082b977f28a612704427215` |
| Evidence | `/srv/workspace/eridion-dev/impl5/evidence/` |
| Before and after launcher screenshots | `/srv/workspace/eridion-dev/impl5/shots/` (`before-*`, `after-*`; 100 %, 125 % and 150 % at the native default window size) |

## 1. Launcher layout

**Reproduced** on the canonical launcher at the native default size (1440 × 810, and the 125 % and 150 % equivalents): `before-100-tab-general.png`.

| Defect | Cause | Correction |
| --- | --- | --- |
| Unreadable General text, and a large switch in the middle of the panel | "Low latency" used the original terminal's `label.checkbox` switch. Its CSS gives the label a fixed `height: 5rem` and absolutely positions the switch (`bottom: 0`, centred). The long help text overflowed onto the next rows, and the switch floated mid-panel. | A standard checkbox row with its help text below it. Same stored `lowLatency` value. |
| Settings running together | The launcher's flex rule applied to some labels but not others | One `go-setting-row` per setting, with launcher-scoped spacing and font sizes. The Galaxy Map tab gets a heading. |
| Journal path shown in capitals | The original input style uppercases text, which misrepresents case-sensitive paths | Inputs keep their real case inside the launcher |
| Commander card fields run together | The card had no launcher layout | Vertical card layout |

- **Checks on every tab at all three sizes:** no horizontal overflow, no oversized checkbox, no text below 4.5:1 contrast. The `after-metrics.json` file records the measured fonts.
- **Stored values:** settings and their stored values are unchanged.

## 2. Advanced as a diagnostic workspace

- **Layout:** Advanced now opens with **Diagnostics**. The previous tools (Data/History, system cache, built-in modules, detailed provider controls, Key Controls) are unchanged under **Maintenance tools**.
- **Per service** (EDSM system information, Frontier, Inara, EDSM account, EDSM public reference, Spansh, EDAstro, EDDN, EliteBGS, Canonn, Raven Colonial):
  - capability and consent state;
  - credential presence;
  - last success and last failure, recorded from real requests;
  - the last test with an actionable message;
  - a **Test** button.
- **Test all services** runs on the host in the background, so the launcher stays responsive.
- **Tests:** each test is one real, supported read (`providers/diagnostics.go`, `community/evidence.go`). A request carries only constants (Sol) or what the owner typed (API key, account name). **No journal-derived data is sent.** Inara's test asks for the key owner's own profile with no `searchName`, and identity is compared locally with the journal commander.
- **Outcomes:** each test reports one of these, checked in this order:

  | Outcome | Meaning |
  | --- | --- |
  | Not configured | Required account details are not stored |
  | Disabled by you | The service is paused |
  | Missing consent | Read is not enabled |
  | Blocked by application policy | A capability gate applies |
  | Publication unavailable | The service only receives uploads, which this build does not send |
  | Authentication rejected | 401/403, EDSM 203, or Inara status 400 |
  | Network unavailable | DNS, connection or timeout failure |
  | Rate limited | HTTP 429, or the local request budget is spent |
  | Provider error | Another status or an unusable reply |
  | Successful read | The read worked |

- **Logging controls:** Verbose logging toggle, a readable log view with a level filter, Copy diagnostics, Export sanitized log (native save dialog, or a browser download in the preview), and Open log folder (native only).
- **Host-local only:** every diagnostics request is launcher-only. LAN and gameplay displays are refused (`TestDiagnosticsAreLauncherOnly`).
- **Evidence:**
  - `TestServiceTestClassification` covers every outcome on mocked transports and asserts that the Inara request contains no journal data.
  - `TestConnectionTestChecksExactIdentity`.
  - In the canonical launcher, Test all services against the synthetic profile stopped every service at its local pre-check. Nothing was sent. See `after-100-tab-advanced-services.png` and `launcher-after.log`.

## 3. Verbose logging

- **Design:**
  - The Go service had no logging architecture: only `perfstats` counters and two HTTP servers that discarded their error logs.
  - `internal/diaglog` uses the standard library's structured logging conventions.
  - Records are JSON lines in `<profile>/logs/eridion.log`, rotated at 4 MiB with three older files kept (16 MiB at most).
  - An in-memory ring of 600 records feeds the launcher view.
  - Warnings, errors and lifecycle records are always kept. Debug records are kept only while Verbose logging is on (default off, stored as `verboseLogging` in `companion.json`).
- **Redaction:** applied before storage and again on export.
  - Attributes whose names suggest secrets (keys, tokens, passwords, authorization, cookies, codes) are redacted.
  - Bearer and basic credentials inside text are redacted.
  - Sensitive URL query values are redacted.
  - Long hexadecimal strings, such as EDSM API keys, are redacted.
  - Commanders are logged as a short hash, never the Frontier ID. URLs are logged as scheme, host and path. Home directories appear as `~`.
- **Coverage:**

  | Area | What is logged |
  | --- | --- |
  | App lifecycle | Startup and shutdown |
  | Journal | Directory selection, service state transitions (on change only), derived rebuilds |
  | Commander | Live session transitions |
  | Credentials | Vault availability and stored credentials (presence only) |
  | Provider requests | Provider, endpoint, status, latency and failure class, for every request including Spansh astronomy |
  | Publication | The boundary, held queue entries, and suppressed events (debug) |
  | Community lookups | Lookups, fallbacks, outcomes, retry delays and first evidence |
  | Route enrichment | Replacement, cancellation and scheduling |
  | LAN | Display connect and disconnect |
  | BioScan | Samples witnessed, located or left unknown with the reason, and live context boundaries |

  Historical replay, idle polling and telemetry frames are not logged per record.
- **Evidence:**
  - `TestRedactionNeverStoresSecrets` (file and export) and `TestVerboseGatesDebugOnly`.
  - `TestRotationIsBounded`: four files, each 4 MiB or less, and exports cut to whole lines.
  - `TestRingKeepsNewestAndChangesSuppressRepeats`.
- **Cost** (BioScan dual-display probe ×3 and resource probe; `perf.log`, `bioscan-probe-verbose-*.json`, `resource-probe-verbose-*.json`, `perf-log-stats-*.jsonl`):

  | Measure | Verbose off | Verbose on |
  | --- | --- | --- |
  | Movement latency (median, 60 updates) | 27 ms | 28 ms |
  | Positions shown / survey reads during movement | 60/60 / 0 | 60/60 / 0 |
  | Route visible, cold / warm | 1.74 s / 0.75 s | 1.75 s / 0.76 s |
  | Idle CPU per 10 s | 0.01–0.02 s | 0–0.01 s |
  | PSS | 32–36 MiB | 33–35 MiB |
  | Log written per probe session | about 2 KB | about 3 KB |

  A first measurement found 792 boundary records from historical replay. They are now logged only for live records.

## 4. Inara and EDSM diagnostics

- **Publication:** the launcher's diagnostics, its provider cards and the log (`publication.boundary`, `publication.held`, `publication.suppressed`) all say plainly that automatic publication is unavailable in this test build, and why. Publication is not reactivated.
- **Inara identity:** `ERIDION` is preserved and named in the Inara test result.
- **Read tests:** they verify the key (EDSM 203 or Inara status 400 means authentication rejected) and compare the reported or stored account name locally with the journal commander ("matches the journal commander" or "differs from …").

## 5. ERIDION branding

- **Canonical terminal:** header, title bar, two settings texts and the web manifest. These use an anchor-guarded staging stage (`scripts/build/g4h-branding-stage.cjs`) that changes only visible text.
- **Launcher and reference client:** the loading text ("Connecting to ERIDION…"), the pairing instructions, an Operations note, the original launcher and header headings, and the LAN certificate download name (`eridion-display-ca.crt`).
- **Desktop:** the Linux keyring label. Window titles and tray menu were already ERIDION.
- **Windows executable metadata:** a new version resource (ProductName and FileDescription ERIDION, versions from the build identity). It is generated by `scripts/build/windows-version-resource.cjs` with the standard library only, and CI checks it with PowerShell `VersionInfo`.
- **Verified locally:** a MinGW cross-build parsed back to `ProductName = ERIDION`, `ProductVersion = 2.2.0-g4h+…`.
- **Deliberately unchanged:**
  - **Internal identifiers:** icon classes `daedalus-terminal-*`, storage keys, event names, the vault's AEAD string and `application daedalus` lookup attribute.
  - **Attribution and history:** "DAEDALUS contributors", "Bundled DAEDALUS reference", upstream links, historical documents, and the developer-only performance console report.

## 6. First-logged credit estimates

- **Shared model:** `fieldops.Valuate`, used by Route, System and Biologicals.
- **What is valued:** witnessed organisms only. Predictions are never summed, and a duplicate observation is counted once.
- **What it reports:** base value; potential first-logged bonus (4× base); potential total (5× base for eligible organisms, 1× for the others); analysed but unsold value; and confirmed sale value and bonus, which come only from owner-confirmed journal receipt lines (`history.RouteOrganicSaleTotals`).
- **Eligibility per organism:**
  1. The game's own `WasDiscovered` on the commander's Scan of its body. It predates any upload by the commander, so it wins.
  2. Otherwise the **first conclusive** community answer for the system, stored in `community-evidence.json`:
     - "not recorded" in the checked providers makes the bonus possible;
     - a recorded system without this body makes it possible;
     - a recorded body leaves it unknown.
  3. A timeout, a disabled service, a policy restriction, an incomplete reply or an empty cache is never evidence. Eligibility stays unknown and no bonus is shown.
  4. A later record never replaces an earlier "not recorded".
- **Display:** a compact "+X Cr if first logged" with the basis as a tooltip in the existing Route value cell, System header and species rows, and Biologicals values. Route also shows "First-logged bonus unknown" and confirmed sales. No new pages.
- **Evidence:**
  - `TestFirstLoggedValuation`: known, unrecorded and unavailable provider evidence; journal precedence both ways; mixed eligibility; sold and analysed values; no double counting.
  - `TestFirstLoggedWiringAgreesAcrossPages`.
  - `TestDiscoveryEvidencePersistsAndIsNeverUpgraded`.

## 7. Automatic route enrichment

**Reproduced** on the canonical server path with the production policy (`route-baseline.log`, on `50748dd`):

- the current system loads;
- a selected stop that hits a network failure shows "unavailable" and is **never retried**;
- every other uncached stop shows "Automatic lookup unavailable" until **Look up** is pressed.

| Cause | Correction |
| --- | --- |
| Every failure became a flat 5-minute `unavailable` with no retry | Failures are classified as `offline` or `failed`, with automatic bounded retry (30 s, then 1, 2, 4 and 8 minutes, at most 15 minutes). Rate limits follow the provider's retry time. |
| Spansh and the EDSM fallback shared one 8-second budget | Spansh gets 6 s and EDSM the rest of a 16-second lookup |
| Policy-limited stops were labelled as unavailable | They show "Select to look up". Selecting a row, by click or Enter, is the explicit selection the policy allows. The force-poll **Look up** button is removed. |
| "No record" was forgotten on restart | The first conclusive answer is stored. Unrecorded systems are not requested again for 24 hours, including after a restart. |
| No pending or loading distinction | Statuses are queued, looking up, cached, partial, unrecorded, offline, failed, rate limited and policy-limited, with a loading notification to displays |

- **Unchanged and verified:**
  - exact system identity matching;
  - cached stops populate automatically;
  - main and LAN displays share host lookups;
  - superseded route work is cancelled.
- **Whole-route restriction:** retained. [The provider policy](../integrations/g4g-provider-policy.md#automatic-route-lookups-in-production-g4h) lists exactly which stops are looked up automatically and which are policy-limited.
- **Evidence:**
  - `TestRouteEnrichmentProductionPolicyAndRetry` (×5 and under race): the current system loads with no page open, a policy-limited stop sends nothing, and the selected stop goes offline and recovers on its own (Alpha 1 request, Beta 2).
  - `TestLookupFailuresRetryWithBoundedBackoff`.
  - `TestRouteEnrichmentClassifiesEveryStop`.

## Follow-up: launcher and provider diagnostics

This follow-up responds to the maintainer's physical diagnostics on `3fd321af83d616cb0b769b96e1499316f63a814e`. The accepted launcher and diagnostics layout is unchanged. Biological gameplay testing is still pending.

Evidence is in `/srv/workspace/eridion-dev/impl6/` (`evidence/`, `shots/`, `contracts/`). The `before-*` files are from `3fd321a`; the `after-*` files are from this follow-up.

### F1. EDSM diagnostic scheduling

**Reproduced** on `3fd321a` with mocked transports (`before-edsm-scheduling.log`):

| Step | Result on `3fd321a` |
| --- | --- |
| Community system information | Spends the shared `edsm` slot |
| EDSM account test, immediately after | `rate_limited` with no request sent; the local spacing reads like an EDSM limit |
| EDSM public reference, a minute later | Succeeds, and its success appears as the EDSM account's `lastSuccess` |
| EDSM account test again | Still `rate_limited` |
| EDSM `msgnum` 429 | `provider_error` |

| Cause | Correction |
| --- | --- |
| The three EDSM tests share ERIDION's durable one-request-per-minute `edsm` budget, and Test all ran them back to back | A launcher test queue groups tests by budget. Each budget runs one test at a time, when its slot frees. A busy slot returns `local_cooldown` with its retry time, and the queue waits and runs the test (at most five minutes per test). Repeated clicks on a queued test are ignored. |
| A local refusal and a provider limit gave the same status and message | Reasons are separate: `local_spacing` (ERIDION's spacing, no request), `provider_backoff` (a wait the provider asked for earlier), `provider_http_429` and `provider_api_429` (a refusal now). The launcher shows "Waiting for ERIDION request spacing · 58 s left (EDSM tests share one request per minute)" or "Waiting: the provider asked ERIDION to wait". |
| EDSM's JSON `msgnum` 429 was a generic provider error | It is a provider rate limit, recorded as a durable backoff on the shared budget: `Retry-After` if present, otherwise 10 minutes. The interactive account read does the same. |
| The slot was reserved before the in-memory provider wait was checked | Availability is checked first without writing anything (`history.ReadAvailability`, `Manager.TestSlot`). The slot is reserved only immediately before sending, so a refused test never extends a cooldown. |
| Outcomes were recorded by host, so public reference and system lookups counted as the EDSM account | Every request carries its service and operation (`get-logs`, `stations`, `system`, `upload`, `token`). An account success needs an accepted authenticated request: an HTTP 200 with `msgnum` 203 or 429, or a rejected Inara or Frontier profile, is a failure. |

- **Endpoint-specific limits:** EDSM's documentation pages refuse automated fetches, and the session's permissions block routes around that refusal. ERIDION therefore kept the shared conservative one-minute budget and did not loosen it (see the service contracts).
- **Evidence:**
  - `after-edsm-scheduling.log`, the same sequence after the fix;
  - `TestEDSMTestsShareTheBudgetWithoutFailingEachOther`, `TestEDSMAccountSuccessRequiresAnAcceptedAccount`, `TestEDSMMessage429IsAProviderRateLimit` and `TestHTTP429IsReportedAsTheProvidersLimit`;
  - `TestConnectionTestSeparatesLocalSpacingFromEDSMLimits`;
  - `TestDiagnosticsQueueRunsSharedBudgetTestsInTurn`: Test all on the server path, where the three EDSM tests succeed at least a minute apart, the waiting state is shown, and a duplicate click is ignored;
  - in the canonical launcher with the synthetic EDSM transport, a second test is shown as a queued wait with a countdown rather than a failure (`before-` and `after-diagnostics-queue.log`, `after-second-test.png`).

### F2. Canonn

- **Retirement confirmed:** EDMC-Canonn 7.4.1 notes "Removed API calls for api.canonn.tech". A public probe on 2026-12-05 found that the host resolves but does not accept connections (connection timed out after 25 s). Increasing the timeout would not help.
- **Current source:** Canonn's plugin now reads per-system points of interest from its cloud function `query/getSystemPoi`. Two public probes (Sol, and Synuefe EU-Q c21-10) confirmed the reply schema: `codex`, `ScanOrganic` and `SAAsignals` entries with `hud_category`, `body` and `english_name`, plus coordinates or counts.
- **Migration:**
  - Guardian, Thargoid and biology now read that endpoint by exact system name, with `odyssey=Y`. The commander parameter is never sent, and the allowlist refuses it.
  - The echoed system name must match.
  - These are community codex reports, not curated site records.
  - **Generation ships are marked unavailable.** Canonn publishes them only as a spreadsheet, with no per-system API. The launcher's provider card and diagnostics show the reason.
- **Limits, cache, attribution:** Canonn publishes no API documentation, limits, caching terms or attribution text for the function. ERIDION keeps its conservative rules: owner-initiated reads only, one request per minute, a one-hour bounded cache, read-only access, and attribution to "Canonn Research Group community codex reports".
- **Evidence:**
  - `contracts/canonn-*` (probe bodies, headers, timings);
  - `TestCanonnUsesTheCurrentEndpoint`: the retired host is never contacted, results are filtered by category, the cache lasts one hour, and generation ships are refused;
  - the updated `TestCommunityReferencesUseDocumentedBoundedReadContracts`.

### F3. EliteBGS

- **Investigated:** the published Swagger specification (`/api/ebgs/v5/api-docs.json`, V5 5.0.0) says `/ticks` takes `timeMin` and `timeMax` in milliseconds, checked against `updated_at`. On 2026-12-05, name lookup, TCP and TLS took under 0.1 s and the specification route answered in 0.17 s. But `/ticks` (bounded and unbounded) and `/systems?name=Sol` sent **no first byte within 25 s**. The physical timeouts therefore come from the data API not answering, not from the unbounded query.
- **Correction:**
  - The diagnostic and the tick adapter now request an eight-day window, and the allowlist refuses an unbounded or over-31-day `/ticks` request.
  - Replies are validated against the two documented shapes; anything else is a malformed reply.
  - Transport failures are classified as name lookup, TLS, connection refused, connection timed out, or connected-with-no-reply (`reply_timeout`, with an action naming an unresponsive service). HTTP 404 and 410 are endpoint retirement; other statuses are HTTP errors.
  - Timeouts were not increased.
- **Systems, factions and stations:** their parameters (`name`, `page`), page envelope and every field the adapter reads match the current specification.
- **Evidence:**
  - `contracts/elitebgs-*`;
  - `TestEliteBGSDiagnosticIsBoundedAndValidated`: both shapes, an empty window, malformed records and times, non-JSON, HTTP 410, 502 and DNS;
  - `TestTransportFailuresAreDistinguished`.

### F4. Launcher button highlighting

- **Reproduced** on `3fd321a` with real mouse and keyboard input (`before-launcher-buttons.log`):
  - Settings and the Advanced tab stayed highlighted 800 ms after closing;
  - keyboard focus looked like an open panel;
  - an open Maintenance panel had no open indicator.
- **Cause:** the terminal's `form/button.css` gives `button:focus` the same filled highlight as `:hover` and `:active`. A clicked button keeps focus, so it stays highlighted after its panel closes. The tabs had no real "open" style, so the highlight only looked right because opening another tab moved focus.
- **Correction** (launcher only; the gameplay terminal's buttons are unchanged):

  | Situation | Appearance |
  | --- | --- |
  | Inactive | Normal |
  | Pressed | Highlighted for about 500 ms |
  | Open panel (`aria-expanded`, now also on Settings and Pairing) | Persistent highlight |
  | Open native window (`data-active`) | Persistent highlight |
  | Open `<details>` | Persistent marker |
  | Hover | Thin outline |
  | Keyboard focus | Visible outline only |

- **Open Dashboard:** it opens or focuses a window rather than toggling one, so its active state comes from the real dashboard window visibility (`Controller.WindowState`: exists, visible and not minimised). It is refreshed by the action reply and the launcher's five-second poll.
- **Evidence:**
  - `after-launcher-buttons.log`: open → highlighted; closed → highlighted at 150 ms, normal at 800 ms; the previous tab is cleared; the details marker follows open and closed; keyboard focus shows an outline without the active fill;
  - screenshots `before-*` and `after-*` in `shots/`;
  - `TestLauncherReportsRealDashboardVisibility`.

### Follow-up verification

Recorded on the pull request for the exact revision: the full local suite, the earlier independent reproductions (unchanged), Windows/Linux CI and verified previews. Publication stays unavailable. Automated tests used only mocked transports. The only network contact was the limited public, unauthenticated contract probes listed above; there were no authenticated requests and no uploads.

## Verification

Local verification on the committed code (`verify-interim.log`):

- **Passed:**
  - the canonical asset build;
  - the JavaScript tests, security lint and asset lint and tests;
  - Go vet and race;
  - the canonical browser suites;
  - the BioScan dual-display probes (×3) with off-surface, resource, timing, frame, LAN page and causality probes;
  - the reference launcher suites touched here (G2E, G2H, G2J, G2P).
- **Go tests:** a single run of the full Go suite failed once, in `TestG2MCLegacyCacheRebuildNeverLooksComplete` (legacy cache restart). It did not reproduce:
  - 40 race runs on this branch;
  - 40 race runs on the baseline;
  - 4 runs under concurrent package load;
  - a full rerun (`go-test-rerun.log`, which passes).

  This batch only adds log statements to that path, so the failure is recorded as a load-timing flake that predates this batch.
- **Previous independent reproductions** (unchanged, ×3 and race; `interim-*-reproductions*.log`):
  - The results are identical to the accepted G4G candidate.
  - The only failures are the two intended positive-send controls, `TestIndependentPublicationFromDiscoveredFiles/genuine-append` and `TestIndependentStationSidecarRequiresVerifiedMarkers`. They fail because publication is unavailable.

Recorded on the pull request for the exact revision:

- Windows/Linux CI;
- verified preview archives.
