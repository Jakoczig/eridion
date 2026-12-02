# G4G independent audit corrections

This batch implements the correction brief that followed the independent pre-release audit of draft PR #40. The work continues on `go/g4g-final-acceptance` from the audited revision. Scope is limited to the confirmed findings. There are no new features, no frontend redesign, no Galaxy Painter change, and no merge, release or deployment. Production whole-route enrichment stays provider-gated.

| Item | Value |
| --- | --- |
| Audited baseline | `59c0694277a11973b048664853af5f5cfa1cc107` |
| Audit report (devbox, preserved unchanged) | `/srv/workspace/eridion-dev/audit-g4g-59c0694/report/ERIDION-final-audit-59c0694.md` |
| Audit reproductions (preserved unchanged) | `/srv/workspace/eridion-dev/audit-g4g-59c0694/evidence/` |
| Correction evidence (devbox) | `/srv/workspace/eridion-dev/impl/evidence/` |
| Final revision, CI runs and previews | Recorded on PR #40 (see [Delivery](#delivery)) |

## Evidence on sampling semantics

| Question | Evidence | Decision |
| --- | --- | --- |
| Does `Liftoff` end a sampling cycle? | Original DAEDALUS (`src/service/lib/event-handlers/exploration.js` at the pin) keeps sample positions per body and species until `Analyse` and has no Liftoff reset. Upstream [EDMC-BioScan `src/load.py`](https://github.com/Silarn/EDMC-BioScan/blob/master/src/load.py) clears only the ship position on `Liftoff`, ignores `PlayerControlled:false` for location state, and resets scans on hyperspace jumps. | `Liftoff` is no longer a BioScan boundary. Unmanned dismissal, recall and player ship hops on the same body keep the cycle. |
| What ends a cycle? | Game progress belongs to one organism on one body. A new species starts with `Log`. | A different organism's `ScanOrganic`, `LeaveBody`, `ApproachBody`, `FSDJump`, `CarrierJump`, `Location`, `LoadGame`, `Shutdown`, `Fileheader`, a body change, and a commander or source change. Game restart (`LoadGame`/`Location`) remains conservative; the physical checklist records whether the game keeps progress across relog. |
| Real `ScanOrganic` sequence | [dseelinger/d47 #1819](https://github.com/dseelinger/d47/issues/1819): the game writes `Analyse` "on its own a few seconds after the third `Sample`". In one commander's journals, 162 of 166 arrived within 6 s. [EDCD/EDDN #230](https://github.com/EDCD/EDDN/pull/230/files) (`scanorganic-README.md`): Analyse "triggers when you have the scan tool out for a long enough duration following your third scan". It can fire later, "in another system entirely", and may report incorrect data; EDDN excludes it. | Supported sequences: Log → Sample → Sample → Analyse (game), plus the earlier fixture form Log → Sample → Analyse. The third sample counts 3/3. Analyse completes the organism, carries no position, and is never used for distances. |
| How is a sample located without coordinates? | Status.json is rewritten only when a value changes (journal manual). Upstream uses the latest Status lat/long without any age check. | Use the newest surface fix at or before the sample, provided no surface gap occurred since. Otherwise use the first fix within 2 s after it. Otherwise the position stays unknown. |

## Finding-by-finding resolution ledger

Source references are to the final revision. Tests named below run in the normal suites.

### AUD-01 · High · Radar removed 2 s after the last Status write

- **Root cause:** Freshness was judged by the Status timestamp compared with the host clock: a 2 s expiry, plus `|now − status| ≤ 2 s` at acceptance.
- **Correction:**
  - `go/internal/gamestate/bio_surface.go`: the `surfaceState` comment and `captureBioLocked` (line 194) remove all wall-clock expiry. `BioSurfaceSignal` (line 115) always returns a zero deadline.
  - Invalidation is event-driven:
    - a context boundary (`bioBoundaryLocked`, line 156) with a monotonic barrier;
    - a Status older than that barrier;
    - a malformed or missing Status;
    - a Status without a surface position, which hides the radar only;
    - a commander or source change, the module being disabled, the game stopped, or an import.
  - `go/internal/fieldops/bio.go` `ParseStatus` (line 379) validates a snapshot without the host clock. This also removes the H-03 clock-offset sensitivity.
  - `sameBioView` (line 273) suppresses identical frames. A Status write that changes only oxygen or temperature publishes nothing.
- **Regression:** `TestBioRadarPersistsWhileStationary`: radar, exclusion and revision are unchanged after 3 s without a write; the deadline is zero.
- **Before / after:**
  - Audit reproduction `TestAuditStationaryRadarExpires`: before, the radar cleared after 2.0 s. After, it is still present after 5 s (`after-audit-reproductions.log`).
  - Browser probe, 10 s stationary hold on main and LAN: before, the radar was visible 0–1 of 10 seconds; after, 10 of 10 in all three runs.

### AUD-02 · High · `Liftoff` destroyed the active sampling cycle

- **Root cause:** `Liftoff` appeared in three boundary lists: the live projection, `ActiveOrganicEvent` and `bioCycleContinuous`.
- **Correction:**
  - `bioContextBoundary` (`bio_surface.go:146`) and `history/bioscan.go` `bioCycleBoundaries` (line 226) drop `Liftoff`. That one list now feeds both `ActiveOrganicEvent` and `bioCycleContinuous`.
  - `surfaceState` separates telemetry (trail, view) from the cycle (points, pending).
  - A Status without a surface position, such as the ship flying or a temporary gap, clears only the radar.
- **Regression:**
  - `TestBioCycleSurvivesShipDismissalAndHop`: unmanned `Liftoff`; then `Embark`, player `Liftoff`, a telemetry gap, `Touchdown` 600 m away and `Disembark`; then `Sample`. Distance and spacing continue.
  - History case `ship liftoff between samples` in `TestHistoricalBioDistancesRequireVerifiedCycleAndSession`.
  - `TestBioDepartureAndCommanderChangeEndCycle` checks that `LeaveBody` and a commander change still end the cycle.
- **Before / after:** `TestAuditDismissedShipBreaksCycle`: before, spacing was `nil`; after, 2 points with spacing. The control `TestAuditControlCycleWithoutLiftoff` passes in both.

### AUD-03 · Medium · Samples without a Status within ±2 s had no position

- **Root cause:** `StatusPosition(status, body, sample, now)` required the Status within 2 s of the sample and processing within 5 s of the host clock.
- **Correction:**
  - `bio_surface.go` keeps a bounded trail of up to 32 surface fixes for the current body. A gap, a body change or a boundary clears it.
  - `correlateBioLocked` (line 296) picks the newest fix at or before the sample. Otherwise it picks the first fix within 2 s after the sample (game time only). If the trail has already moved more than 2 s past the sample, the position stays unknown.
  - `history.RecordBioPosition` (`bioscan.go:40`) now stores a position correlated by the caller. It still checks commander, system, body, verified session and the Log/Sample stage. It stores the evidence label `BioPositionLatest` or `BioPositionAdjacent`.
- **Regression:** `TestBioSampleCorrelationUsesLatestContinuousFix`:
  - A fix 20 s old with no movement locates the sample, with the stored evidence label checked.
  - An off-surface gap before the sample, followed by a fix 5 s after it, leaves the position unknown.
  - `TestBioSnapshotsRequireCurrentCorrelatedBodyAndDoNotInventReplayLocations` covers the store's identity checks.
- **Before / after:** `TestAuditSampleWithoutAdjacentStatus`: 0 points before, 1 after.

### AUD-04 · Medium · Restart mid-cycle hid committed exclusion points

- **Root cause:** Points were loaded only during a pending live correlation.
- **Correction:**
  - `captureBioLocked` calls `loadActiveBioLocked` (line 329) once per body and cycle when no points are held. It uses persisted history and the current live context: same source, verified session, the latest relevant event being `ScanOrganic`, and an unbroken journal sequence.
  - The source becoming live re-evaluates the last Status (`service.go:628`), so an unchanged Status after start resolves.
  - A companion restart restores the cycle. A game restart (`LoadGame`) or departure does not.
- **Regression:**
  - `TestBioRestartRestoresActiveCycle`: 2 points and spacing after restart, without a new Status write.
  - `TestBioBodyChangeAndInvalidTelemetry`: a body change without a departure restores the cycle; a departed body does not.
- **Before / after:** `TestAuditRestartMidCycleLosesExclusion`: 0 points before, 1 after.

### AUD-05 · Medium · Biologicals stayed on the loader off the surface

- **Root cause:**
  - The frontend returned `data = null` without a current body.
  - The backend resolved a body only from a fresh surface Status.
- **Correction:**
  - `scripts/build/g4g-bio-surface.cjs:9` returns an empty page model without a body, so the original page renders its own empty state. The `loader={!data}` condition and layout are unchanged.
  - The backend resolves the current body from any valid Status `BodyName` (`bio_surface.go`, `!status.Surface` branch, line 228). This includes orbit before landing, so predictions appear with the original "Radar activates when on the surface."
  - A Status at startup is accepted when it is not older than the latest context boundary.
- **Regression:**
  - `TestBioOffSurfaceAndStaleStatus`: body in orbit without radar; deep space with no body; a Status older than `LeaveBody` is never adopted.
  - `tests/build/g4g-audit-staging.test.cjs` checks the staged empty-model branch.
- **Before / after:**
  - Browser probe, off-surface entry on main and LAN: before, loader opacity 0.75 and no empty state in 3 of 3 runs; after, opacity 0 and the original "Land on a body with biological signals…" text in 3 of 3.
  - `TestAuditStaleStatusAtStartup`: body `""` before, `"5"` with radar after.

### H-01 · Sample sequence (confirmed: four events)

- **Correction:**
  - `explorestate/g2c.go:365` counts a second `Sample` as 3/3.
  - `history/bioscan.go` `bioPrefix` (line 78) and `bioCycleContinuous` (line 284) accept Log, Sample, [Sample], [Analyse], with at most two Samples and Analyse only after a Sample.
  - `ActiveBioSamples` (line 232) returns up to three points.
  - `webapp/legacy_trial.go` `legacyScanProgress` (line 115) keeps the original three pips. Analyse marks the third pip, so the counter never shows "4 / 3".
- **Regression:**
  - `TestBioFourEventSequence`: 3 points, organism count 3, Analyse clears spacing and stores no position.
  - `TestLegacyScanProgressSequences`.
  - History cases `third sample is a second Sample`, `four-event completed cycle`, `fourth Sample without new Log` and `Analyse twice`.

### AUD-06 · Medium · Windows media presses failed while a poll ran

- **Root cause:** A single non-blocking gate returned "Media service is busy" for any request made while a PowerShell helper ran.
- **Correction:** `go/internal/webapp/legacy_media.go`
  - Polls never fail while a helper runs. They return the latest snapshot.
  - Presses wait for the gate, bounded to 7 s, with a 5 s helper deadline. Commands are serialized.
  - Each press carries the application id from the snapshot the displays were shown.
  - Windows passes that id as an environment variable, never as program text. `legacy_media.ps1` (line 104) refuses when the current session belongs to another app (`session_changed`).
  - Linux compares the unique MPRIS player (`legacy_media_linux.go:49`).
  - Scope is unchanged: same five actions, no volume, no new player features.
- **Regression:**
  - `TestMediaTransportWaitsForRunningPoll` (press during a running helper succeeds and acts once on the displayed app; a concurrent poll gets the snapshot).
  - `TestMediaTransportRefusesChangedSession`, `TestMediaTransportRequiresDisplayedSession` and `TestMediaTransportQueueIsBounded`.
  - **Real Windows execution:** `TestWindowsMediaHelperExecutesAndRefusesForeignSession` (`legacy_media_windows_test.go`) runs the actual PowerShell/WinRT helper on the Windows CI runner. A get succeeds and a press for a foreign application is refused. Its timing log is in the Windows job output.
- **Limitation:** Physical playback with real players remains a checklist item.

### AUD-07 · Low · LAN could page financial and market ledgers

- **Correction:** `webapp/rpc_authority.go` `lanOperationKinds` (line 106) and `socket.go:1112`.
  - LAN gets only the histories behind canonical LAN pages: goals, wing, crew, squadron, carrier, carrier history, fleet, loadouts, stored modules and ownership history. Each keeps its own paging.
  - Trades, markets, commodities, mining sales, Powerplay and module events are refused. The main display is unchanged.
- **Regression:** The `getGoOperations` loop in `TestLANDisplaysConnectWithoutPairingAndStopImmediately`.
- **Docs:** [LAN displays](../integrations/lan-remote-displays.md).

### AUD-08 · Low · Developer pages in the canonical build

- **Correction:** `scripts/build/g4a-preview.cjs:59-61` removes `pages/test` before the canonical export. The export check rejects `test.html`, `test/index.html`, `test/status.html` and `test/codex.html` (line 285). The legacy Node build is untouched; no test used these pages.
- **Regression:** `TestCanonicalExportOmitsRemovedPages` (embedded export) and `tests/build/g4g-audit-staging.test.cjs`.

### AUD-09 · Low · Unchecked staging replacements; explicit zero shown as a biological signal

- **Correction:**
  - `scripts/build/lib/anchored-patch.cjs` asserts the exact anchor count for every chained replacement in `g4a-preview.cjs`: orbital inspector, System, Inventory, Biologicals and Controls log. The mining statistics defaults are asserted at 7 matches.
  - The mis-targeted `Number.isInteger(body.bioSignals)` patch is removed. The Route `Number.isInteger(entry.valuableBiologicals)` patch (`g4c-view-patches.cjs:24`) becomes an assertion of the original `> 0`. An explicit zero now shows neither a plant indicator nor a count, as in the original.
- **Regression:** `tests/build/g4g-audit-staging.test.cjs`. The canonical asset build itself fails on any anchor drift.

### AUD-10 · Low · Locale-dependent assertions and the Node timeout

- **Locale:** `scripts/testing/g2d-visual.cjs` `browser()` pins `Emulation.setLocaleOverride('en-US')`, `--lang=en-US` and the browser process locale. The seven canonical suites pass on this `hu_HU` host without changing `LANG`.
- **Node timeout:**
  - Cause: `tests/helpers/go-panel-harness.cjs` Babel-transformed the entire import graph again for every `harness()` call. Four `go-terminal` harnesses cost 1,742 ms idle, and the test reached 21.8 s under parallel build load.
  - Fix: the transform output is cached per process, keyed by file content (line 15), while module instances stay per harness. Four harnesses now take 679 ms.
  - Result: `npm test` (219 tests) finished in about 5 s instead of 29 s, and the 15 s timeout is unchanged.
  - Evidence: `node-harness-cost-before.json` and `node-harness-cost-after.json`.

### AUD-11 · Low · Migration-backup accumulation

Documented only, with no deletion code: [migration backups](../maintenance/migration-backups.md). This sets a manual, owner-performed retention policy. Any automatic cleanup requires maintainer approval.

### AUD-12 · Low · Local owner session on loopback (pre-existing)

Documented as the local threat model in [LAN displays](../integrations/lan-remote-displays.md). No behavior change.

### H-02 · Map-during-FSD auto-switch

Opt-in only, and the default is off. This remains a maintainer decision. No change was made.

### H-03 · Host clock offset

Resolved by AUD-01 and AUD-03: BioScan no longer compares game timestamps with the host clock.

## Performance

The before/after BioScan measurements are in [g4g-performance.md](../testing/g4g-performance.md#independent-audit-corrections-bioscan-lifecycle). Targets met on both displays in three runs:

- Median visible movement latency 28 ms (target < 100 ms).
- 30 of 30 positions shown.
- Zero full survey reads during movement.

Re-run with `node scripts/testing/g4g-bioscan-probe.cjs <perf-host> <journal-fixture> <workdir> <chromium> <playwright-core> <label>`. Build the perf host as described in the performance document.

## Delivery

A commit cannot name the CI runs that verify it. The exact head revision, the two consolidated workflow runs ("Go desktop foundation" and "ERIDION legacy compatibility CI") and the SHA-256 identities of the Windows and Linux previews are therefore recorded in the PR #40 description and its correction comment. Each canonical preview archive (`eridion-canonical-unsigned-<OS>-<head SHA>`) contains this ledger, `BUILD-IDENTITY.json` and `SHA256SUMS` for its executable.

## Remaining physical acceptance

See the updated [physical gameplay checklist](../testing/g4g-physical-gameplay.md). The new items cover:

- standing still, stationary sampling, ship dismissal and hops;
- departure, ERIDION restart and game restart mid-cycle;
- the real `ScanOrganic` sequence;
- Biologicals empty states;
- Windows music presses during polling and after a player switch.
