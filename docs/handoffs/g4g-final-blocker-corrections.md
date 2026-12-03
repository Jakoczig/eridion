# G4G final blocking defect corrections

This batch follows Codex's final targeted verification of `d87c2141cb04c012696b395b80a1eeef629cb833`. That verification found two blockers, B2 and B4, and one non-blocking persistence defect. The work continues on `go/g4g-final-acceptance` and draft PR #40.

This batch makes no architecture change, adds no features, and changes no interface or Galaxy Painter code. No provider gate is bypassed. All transports in the tests are mocks. Physical gameplay acceptance is not claimed.

| Item | Value |
| --- | --- |
| Baseline | `d87c2141cb04c012696b395b80a1eeef629cb833` |
| Verification report (preserved) | `/srv/workspace/eridion-dev/final-audit-g4g-d87c214/report/ERIDION-final-targeted-verification-d87c214.md` |
| Its reproductions (preserved, run unchanged) | `/srv/workspace/eridion-dev/final-audit-g4g-d87c214/evidence/` |
| Correction evidence | `/srv/workspace/eridion-dev/impl3/evidence/` |
| Previous ledgers | [g4g-reaudit-corrections.md](g4g-reaudit-corrections.md), [g4g-audit-corrections.md](g4g-audit-corrections.md) |

Both blockers were reproduced on the unmodified baseline before any change. The evidence is in `baseline-blockers.log`, 3 of 3 runs each.

## B2 · Same-second sample attribution

- **Defect:** A sample took the newest fix "at or before" its game time. Timestamps have one-second resolution, so a fix written after the sample, within the same second, became the sample's position.
- **Correction:** The trail and the timestamp correlation are gone. The position now needs causal evidence: a Status observation that started after the sample record was committed.
  - Status.json holds only the latest snapshot, and it is rewritten on every change.
  - If a post-commit read still holds a fix whose game time is strictly earlier than the sample's second, nothing was written between that fix and the sample, so the commander stood there.
- **Implementation:** `go/internal/gamestate/bio_surface.go` and `service.go`.
  - Each committed live Log or Sample becomes a pending sample. It carries its exact record (`BioEventRef`), its game time, its context generation and a witness number.
  - Right after the commit, `resolveBioCommittedLocked` reads Status.json once. If the bytes equal the snapshot already applied, that snapshot is post-commit evidence, and the pending samples resolve immediately.
  - Any other content goes through a forced Status poll within 15 ms: a newer write, a write in progress, or an unreadable file. `pollSnapshots` notes the witness number before reading and calls `resolveBioPendingLocked`, which resolves only samples committed before that read started.
  - A sample is located only when every condition holds:
    - the snapshot is valid, on the surface and current;
    - it is on the sample's body and in its generation;
    - its game time is strictly before the sample.
  - Otherwise the position stays unknown, and the sample keeps its witnessed progress. With an unlocated sample in the cycle, no circle and no spacing are drawn.
  - There is no tolerance window, and no fallback to an older fix across movement, a gap or a context change. Stationary sampling, dismissal, hops, restart recovery and stored positions are unchanged.
- **Tests:** in `go/internal/gamestate/bio_causal_test.go`.
  - `TestBioSameSecondStatusReadFirstStaysUnknown` and `TestBioSameSecondStatusReadAfterStaysUnknown` cover both arrival orders.
  - `TestBioDelayedJournalUsesEstablishedFix` covers an established fix with late journal processing.
  - `TestBioBatchLocatesOnlyProvenSamples` covers a batch where the Log is ambiguous and the Sample is proven. No exclusion is drawn.
  - `TestBioMovementAfterSampleNeverBecomesItsPin` runs five times.
  - `TestBioPositionsBindToExactRecords` now uses a fix one second before the Log. Its earlier same-second variant encoded the defect.
- **Before / after:** `TestIndependentSameSecondLaterStatusRemainsUnknown`, run unchanged:

  | Revision | Result |
  | --- | --- |
  | `d87c214` | Failed 3/3: visible pins=1, persisted pins=1 |
  | After | Passes 3/3 and under race |

  `TestIndependentPendingCannotCrossGeneration` passes before and after. The first audit's stationary case, `TestAuditSampleWithoutAdjacentStatus`, still locates its samples.
- **Residual:**
  - A sample taken in the same game second as the commander's last Status write has no position. Its progress is kept. This is the conservative side of the one-second ambiguity, and it applies most often to a sample taken right after stopping.
  - A newer write that is still in progress at commit time defers the decision to the poll. That poll then sees the newer fix and leaves the sample unlocated.

## B4 · Automatic publication of restored journals

- **Defect:** The re-audit correction made a newly discovered newest journal live for gameplay. Publication relied on that phase plus game-time freshness. A journal restored or copied under the newest name, with fresh timestamps, therefore published (mock outbound 1).
- **Correction:** Gameplay phase and publication eligibility are now separate.
  - `journal.Record` has a new field, `Publishable`.
  - The reader sets a publication watermark per file, `cursor.publishFrom`. It is the file's size when this run first observed it: at startup, on discovery, on rollover, and on a reset after replacement or truncation.
  - A record is publishable only when both hold:
    - its gameplay phase is Live;
    - it starts at or after the watermark, so it is a whole record appended to a source already established in this run.
  - Initial contents of any file are never publishable, whether at startup, newly discovered, a genuine rollover, restored, copied, replaced or truncated. A partial record spanning the watermark is not publishable either.
  - `gamestate.CommitRecords` passes the providers `Live` only for publishable records and `Replay` for everything else (`publicationPhase`). The non-durable `apply` path always passes `Replay`. Gameplay keeps the reader's phase, so BioScan, navigation and the clock-behind fix still use rollover contents live.
  - Freshness (−5 s to +2 min), consent, the commander and account match, and the publication policy are unchanged and still apply.
- **Provider paths reviewed:**
  - **Journal-triggered EDDN:** `history.Candidate` requires `Live`.
  - **Station (Market, Shipyard, Outfitting) from sidecars:** `ObserveSidecar` publishes only against a `Docked` marker and a Market, Shipyard or Outfitting marker. Both are set only for `Live` journal events, so restored contents cannot arm them.
  - **Account activation from `LoadGame`:** it requires `Live`. A `LoadGame` in a file's initial contents no longer switches the provider account. For the same commander nothing changes. For a different commander, publication stays blocked as a mismatch until a verified `LoadGame` append or a manual selection.
- **Tests:** all transports are mocked.
  - `go/internal/journal/reader_publication_test.go` checks the watermark:
    - startup content, a record spanning the watermark, and a verified append;
    - a rollover's contents and then its append;
    - a restored newest-name journal and a copied older journal;
    - catch-up after a restart, then an append;
    - a replaced file.
  - `go/internal/gamestate/publication_eligibility_test.go` uses the production provider manager with live EDDN travel consent, and counts outbound requests:

    | Scenario | Requests |
    | --- | --- |
    | Restored newest-name journal with fresh timestamps | 0 |
    | Genuine rollover, initial contents | 0 |
    | Verified append after rollover registration | 1 |
    | Verified append, game clock 30 s behind | 1 |
    | Verified append, game clock 30 s ahead (outside freshness) | 0 |
    | Copied older journal | 0 |
    | Duplicate of the startup journal | 0 |
    | Commander change in a live append | 0 |
    | Append without consent | 0 |
    | Catch-up after a restart | 0 |
    | Append after the restart | 1 |

  - `TestJournalPhaseUsesFileEvidence` now expects a rollover's initial contents to reach providers as `Replay`, and an append to that rollover as `Live`.
- **Before / after:** `TestIndependentPublicationFromDiscoveredFiles`, run unchanged:

  | Revision | `copied-newest` | Other scenarios |
  | --- | --- | --- |
  | `d87c214` | Failed: hook=live, outbound=1 | Pass; `genuine-append` outbound=1 |
  | After | Passes 3/3: hook=replay, outbound=0 | Pass; `genuine-append` still outbound=1 |

- **Residual:** A game session's first records are not published when the companion first sees its new journal only after they were written. Examples are a `Docked` at login, or a `Market` opened in the first seconds. This is the conservative choice the brief requires.

## Persistence · Collector-limpet tally and other reducer inputs

- **Defect:** `history.relevant` stored some event kinds only as `{}`, although the derived reducers read their payloads. A derived-cache rebuild therefore lost those inputs.
  - Codex found this for the `LaunchDrone` subtype. The `Collection` limpet count then rebuilt as 0.
  - The broader check found 18 kinds affected:
    - mining: `LaunchDrone`, `ProspectedAsteroid`, `AsteroidCracked`;
    - missions: `MissionRedirected`;
    - engineering: `EngineerContribution`, `EngineerLegacyConvert`, `TechnologyBroker`;
    - micro-resources and items: `TradeMicroResources`, `SearchAndRescue`, `UseConsumable`, `CollectItems`, `DropItems`;
    - on-foot and SRV: `Embark`, `Disembark`, `LaunchSRV`, `DockSRV`, `Resurrect`;
    - other: `Music`.
  - The durable journal history itself was intact.
- **Correction:**
  - **Retention:** `go/internal/history/normalize.go` lists the 18 kinds in `replayInputKinds`, and they are now stored. No schema change and no migration.
  - **Verified recovery:** `go/internal/history/replay_recovery.go`. Before a derived rebuild, `RecoverReplayPayloads` re-reads each `{}` row of those kinds from its verified source's original journal, at the recorded offset and length. The rebuild is in `gamestate.rebuildDerived`, which already runs once when the cache format changes.
    - A row is accepted only when both the line hash and the event type match.
    - Unavailable, changed and quarantined sources are skipped.
    - Only `raw_relevant_json` of those rows changes. Private history, sample positions, receipts and commander state are untouched.
    - A database error takes the existing rebuild failure path: the previous cache is kept and the stage is `DB_ERROR`.
  - **No invented data:** A `LaunchDrone` that still has no subtype makes the mining session `partial` (`activitystate`). The canonical adapter then omits `limpets.used`, and the mining panel shows "—" instead of a count. This uses an anchor-guarded staging patch in `g4c-view-patches.cjs`. The marker clears with the next mining session.
- **Tests:**
  - `TestReplayPayloadRetentionAndVerifiedRecovery` covers retention, verified recovery, idempotence, a changed original, an unavailable original and a quarantined source.
  - `TestMiningLaunchWithoutRetainedSubtypeIsPartial`.
  - `TestLegacyMiningOmitsIncompleteLimpetTally`.
  - The staging anchor count in `g4a-preview.cjs`.
- **Before / after:** The older-format profile was seeded with `be0d0ca` code in the same way as Codex's seed. The original journal file identity was kept. Logs: `persist-before.log` and `persist-after.log`.

  | Case | `d87c214` | After |
  | --- | --- | --- |
  | Original journal available | Rebuild: limpets=0. One more collector launch: 1 | Rebuild: limpets=1, recovered and verified. One more launch: 2 |
  | Original journal unavailable | Rebuild: limpets=0, shown as a confirmed 0 | Rebuild: evidence `partial`, shown as "—" |

  Boost, refined commodities, the completed organism and the single rebuild count are preserved in every case. Codex's unchanged `verify-old-profile_test.go` asserts the old `limpets=0` after rebuild. It now fails only on that assertion when the journal is available, because the count is recovered.
- **Residual:**
  - In a session marked `partial`, the "good rocks" summary is also withheld until the next mining session.
  - Kinds whose originals are gone stay incomplete. Nothing is guessed.

## Verification

- **Unchanged independent reproductions:** two B2, one B4 and one media reproduction from the final verification, ten from the re-audit and six from the first audit. Logs: `final-independent-reproductions.log` and `-race.log`.
- **Suites:**
  - Go vet, the full Go suite and the full race suite pass.
  - The JavaScript suite, the security and asset lints, and the Go asset tests pass.
  - All seven canonical browser suites pass. `g4f-exploration` timed out once at its first fixture wait in the combined run and passed on two isolated reruns and on the final head.
  - LAN page operations pass.
  - BioScan performance is in [g4g-performance.md](../testing/g4g-performance.md#final-blocker-corrections): 27–28 ms median, full coverage, and no movement-triggered full reads.
- **CI and previews:** recorded on PR #40 for the exact final revision.
- **Test adjustment found during verification:** The re-audit's `TestReauditClockBehindAtCompanionStartup` reads the pin right after the commit. The first version of this correction resolved samples only in the asynchronous poll, which made that test fail. The synchronous post-commit read described under B2 restored it without weakening the causal rule.
- **Pre-existing test race fixed:** The first Windows CI run of this batch failed `TestAuditGameplayDisplaysReceiveIdenticalData`. The two displays' `getGoWorkspace` replies differed only in `status.observedAt`, 00:35 versus 00:36.
  - **Cause:** The `g2eFixture` helper rewrites Status.json one second later, then waited only for a known Status. The original snapshot can satisfy that wait before the rewrite is applied.
  - **Evidence:** It reproduces on unmodified `d87c214` (each of three batches of 100 runs at `-cpu 1` failed). It is not caused by this batch.
  - **Fix:** The fixture now waits for the rewritten snapshot itself. After the fix, 500 runs at `-cpu 1` and 30 under race pass. This is a test-only change.
- **Browser fixture encoding the old attribution:**
  - **Failure:** `g4f-exploration-visual.cjs` failed once on Linux CI waiting for the sample's exclusion ("Move 500 m to clear zone").
  - **Cause:** While waiting for the surface, the script rewrites Status.json every 700 ms with a fresh timestamp, and it kept doing so when it sent the Log. When a rewrite lands between the Log and the post-commit read, the newest fix postdates the sample. Under B2 that sample correctly stays unlocated. A stationary commander's game does not rewrite Status like this.
  - **Fix:** The script now stops the refresh before sending the Log, the same correction as `TestBioPositionsBindToExactRecords`. After the fix the step passed 8/8 locally.
  - **Separate pre-existing flake:** In 2 of 12 local runs the same script timed out at its earlier prediction-row wait (line 72), right after the fixture's route and scan writes. That wait fails on unmodified `d87c214` as well (1 of 10). It is not changed here.
- **Stale-epoch race in `g4d-visual.cjs`:**
  - **Failure:** Windows CI failed once with "Commander changed; … Retry the action" while polling `getGoCommanderOverview` right after the commander switch.
  - **Cause:** A request in flight during the switch is refused by design. The account epoch follows the commander shown on the displays, which this batch does not change.
  - **Fix:** The poll now retries after that refusal. It passed 3/3 locally.
- **Windows BioScan startup stalls (environment):**
  - **Failure:** In one Windows CI run, five instances of older BioScan tests timed out during harness start. They were still at `RESTORING_CACHE` with 0 events read after the 3 s wait, all within one 30-second window.
  - **Assessment:** A fresh profile has no cache, so startup never reaches the derived rebuild or the new recovery. The same step passed in both earlier Windows runs of this code. No code change.
- **Survey-read window in `g4f-exploration-visual.cjs`:**
  - **Failure:** Linux CI failed once with "movement triggered a biological survey read": one extra read on each display.
  - **Cause:** An instrumented copy recorded every survey read relative to the Log. Both this batch (6 runs) and unmodified `d87c214` (4 runs) show the same pattern:
    - each display reads twice, a few ms apart, 130–530 ms after the Log: the Log's progress, then its resolved position;
    - no reads during movement.
  - **Why CI failed:** The script took its baseline count only 350 ms after the exclusion appeared. On a slow runner the queued second read lands after that baseline.
  - **Fix:** The script now waits until no survey read has been sent for 600 ms before measuring the movement window. The assertion is unchanged, and the step passed 6/6 locally. The timelines are in `survey-timeline-*.log`.
- **G3E map search (Windows, unrelated):** One Windows run timed out waiting for Galaxy Map search markers. That path is not touched by this batch, and the same step passed in the pull-request run of the same commit.
