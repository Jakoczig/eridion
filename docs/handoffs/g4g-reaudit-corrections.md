# G4G state identity and lifecycle corrections

This batch implements the correction brief that followed the independent Codex re-audit of draft PR #40. The re-audit returned a NO-GO for `be0d0caa851cb8b03d1ee11f836461fc8c2221c7`. The work continues on `go/g4g-final-acceptance`. There are no new features, no interface redesign, no Galaxy Painter change and no provider restriction bypass. Production whole-route enrichment stays provider-gated. Physical gameplay acceptance is not claimed.

| Item | Value |
| --- | --- |
| Baseline | `be0d0caa851cb8b03d1ee11f836461fc8c2221c7` |
| Re-audit report (preserved) | `/srv/workspace/eridion-dev/re-audit-g4g-be0d0ca/report/ERIDION-independent-reaudit-be0d0ca.md` |
| Re-audit reproductions (preserved, run unchanged) | `/srv/workspace/eridion-dev/re-audit-g4g-be0d0ca/evidence/` |
| First audit and its evidence (preserved) | `/srv/workspace/eridion-dev/audit-g4g-59c0694/` |
| Correction evidence | `/srv/workspace/eridion-dev/impl2/evidence/` |
| Previous correction ledger | [g4g-audit-corrections.md](g4g-audit-corrections.md) |
| Final revision, CI and previews | Recorded on PR #40: the description and the delivery comment for this batch |

## Identities now kept apart

| Identity | Where | Meaning |
| --- | --- | --- |
| Commander and source | `gamestate` `active`, `activeSource`; surface view `fid`/`source` | A change of either clears the surface and starts a new context generation. |
| Game session | journal `LoadGame`/`Fileheader`; `explorestate` `contextState.session` and `organismState.session` (source and record position) | A delayed Analyse completes an organism only in its own session. |
| System and body | context boundaries `FSDJump`, `CarrierJump`, `Location`, `ApproachBody`, `LeaveBody` | Each one starts a new generation. The trail is keyed by system, body and generation. |
| Context generation | `surfaceState.generation` (`gamestate/bio_surface.go`) | Increased by every boundary and source change. Pending samples and trail fixes belong to one generation. |
| Status observation | `Service.bioObservation` and `bioStatusObservation` (`gamestate/service.go`, assigned in `g2b.go`) | Each Status change delivered by the sidecar reader (which emits only on content or state change) gets the next number. A boundary records `invalidObs`. An observation delivered before it is current only if its game time is strictly after the boundary, and re-evaluating it never revives it. |
| Sampling cycle | `surfaceState.cycle`, `points`, `pending` | Ended by a boundary, a body change, or a new Log or Sample. A matching Analyse completes it; an unrelated Analyse leaves it. |
| Committed sample record | `history.BioEventRef`: source, record sequence, byte offset, system, body, stage and organism | The pending position is written to that exact record only. |
| Live versus replay | `journal.Reader` startup byte watermarks | Live means appended after the first directory listing, or a new newest journal (rollover). Publication additionally requires its own −5 s to +2 min freshness. |

## Finding-by-finding resolution

### B1 · High · Superseded Status could become current again (AUD-01, AUD-05)

- **Root cause:** A boundary only moved a timestamp barrier, and a snapshot was rejected only when strictly older. With one-second game timestamps, a Status from the departed body or the ended session that tied the boundary second came back on any re-evaluation (`BioModuleChanged`, going live).
- **Correction:**
  - `bioBoundaryLocked` starts a new context generation and invalidates every observation delivered so far.
  - `statusCurrentLocked` decides each observation conservatively:
    - **Older than the boundary:** rejected.
    - **Delivered before the boundary:** current only if its game time is strictly later.
    - **Delivered after it in the same second:** accepted as a genuinely new observation, unless it still names the body a `LeaveBody` departed, or names a different body than an `ApproachBody` approached.
  - After a boundary batch is applied, the latest Status is re-evaluated once (`recapture` in `persistence.go`). A Status written after the boundary but read before the journal line stays current.
  - There is still no wall-clock expiry, and stationary telemetry persists while its context is valid.
- **Regression tests:**
  - `TestBioInvalidatedObservationStaysInvalid`: Shutdown, LoadGame and Location in the same second, three re-evaluations, then a genuinely new same-second Status.
  - `TestBioDepartureTieIsConservative`.
  - `TestBioStatusWrittenAfterBoundaryReadFirst`.
- **Before / after:**
  - Re-audit `TestReauditStaleStatusTiedWithBoundary` and `TestReauditEndedSessionOldStatusCannotBecomeCurrent` failed on `be0d0ca` and pass 3/3 after.
  - Evidence: `baseline-reaudit-reproductions.log` and `interim-bio-reproductions.log`.
- **Residual:** At companion start, a Status written in exactly the same game second as the latest context boundary is not trusted until the next Status write. This is the conservative side of the same ambiguity.

### B2 · High · A later fix could become an earlier sample pin (AUD-03)

- **Root cause:**
  - A forward 2-second tolerance attached the first fix after a sample to it, even after a known telemetry gap.
  - The database write took "the newest ScanOrganic" rather than the witnessed record.
- **Correction:**
  - `correlateBioLocked` uses only the newest surface fix at or before the sample, on a continuous trail of the same body and generation. The forward fallback is removed.
  - A pending sample is abandoned once a newer observation's game time is past the sample (`abandonPendingLocked`); the sidecar never delivers an older Status after a newer one. Otherwise a fix written at or before the sample but read late can still attribute it.
  - `history.RecordBioPosition(fid, BioEventRef, …)` writes only to the exact record. It re-checks commander, source, record sequence, byte offset, system, body, stage, organism and the verified current session.
  - Every live ScanOrganic after a batch's last boundary is witnessed in journal order (`persistence.go`), so samples committed together each keep their own record.
  - An unlocated sample keeps its witnessed progress. Its cycle shows no exclusion circle or distance.
- **Regression tests:**
  - `TestBioAttributionRequiresContinuousEarlierFix`: gap, sample, fix 0.5 s later; progress kept; no exclusion for a cycle with an unlocated sample; pins never move with the commander.
  - `TestBioPositionsBindToExactRecords`: two samples in one batch; a delayed fix lands on the exact Log after an unrelated, newer Analyse record.
  - The history identity checks in `TestBioSnapshotsRequireCurrentCorrelatedBodyAndDoNotInventReplayLocations`.
- **Before / after:** Re-audit `TestReauditLaterFixCannotLocateEarlierSample` failed (the fix at 0.070 became the pin) and passes 3/3 after. The first audit's `TestAuditSampleWithoutAdjacentStatus` still passes (stationary sample located).

### B3 · High · An unrelated Analyse corrupted the active cycle and the survey (H-01)

- **Root cause:**
  - The live handler cleared pins for any ScanOrganic.
  - The reducer created or located an organism by the reported body, interrupted the current one and marked the reported one complete.
- **Correction:**
  - **Reducer:** `explorestate.(*Model).analyse` completes only an organism that meets all of these:
    - on the reported body;
    - same genus and species, with a compatible variant;
    - stage `sampled` with at least two witnessed samples;
    - in the same journal session.
    Otherwise nothing changes, and the raw event stays in the journal history. An Analyse never creates an organism or interrupts one. A new Log no longer interrupts an organism that already has three samples and is only waiting for Analyse.
  - **History:**
    - `ActiveOrganicEvent` ignores Analyse.
    - `ActiveBioSamples` treats a cycle as completed only by an Analyse of the same organism (session, source, genus, species, variant).
    - `bioPrefix` and `bioCycleContinuous` skip another organism's Analyse instead of treating it as an interruption.
  - **Live projection:** an Analyse re-reads the active cycle (`reloadActiveBioLocked`) and never carries a position.
  - **Canonical adapter:** `legacyBiology` skips an Analyse the reducer did not accept.
- **Regression tests:**
  - `TestBioUnrelatedAnalyseChangesNothing`: wrong body, wrong species, both; the cycle then continues.
  - `TestBioDelayedAnalyseCompletesOnlyItsOwnCycle`: a delayed matching Analyse after the next Log; a duplicate Analyse; no Analyse pins.
  - `TestBioAnalyseRequiresSameSession`.
  - `TestBioFourEventSequence`.
  - Reducer test `TestG2COrganicPhasesAreNotAdditiveAndAreIsolated`: an Analyse after a bare Log stays unresolved.
- **Before / after:** Re-audit `TestReauditDelayedAnalyseWithWrongBody` failed (pins 1 → 0, body 6 complete) and passes 3/3 after. `TestReauditDelayedMatchingAnalyse` passes before and after.
- **Persistence:** The reducer gained session fields, so `go run scripts/build/generate-go-persistence.go` changed `explorestate.CacheFormat`. Existing profiles rebuild their derived views from journal history once on first start, applying the corrected Analyse semantics to recorded history. The same regeneration also persisted two fields that had drifted out of the generated code, so they were lost on every cache restore: `navstate.sessionState.boost` and the `activitystate` mining-ring fields.

### B4 · Medium · Clock-behind startup prevented pin capture (H-03)

- **Root cause:** `journal.Reader` classified records whose game timestamp was before the host start time as replay.
- **Correction:** `go/internal/journal/reader.go` records each journal's size at the first directory listing (`startupSizes`). `watermark` decides each file:
  - present at startup: the bytes it had then replay;
  - appearing later as the newest journal (rollover): live from its first byte;
  - appearing later with an older name (copied or restored): its content replays;
  - replaced or truncated: its content replays.

  Records completed beyond the watermark are live. No event timestamp is compared with the host clock. Gameplay uses this classification. Publication keeps its separate requirement, `phase == Live` and game time within −5 s to +2 min of the host (`history.Candidate`, provider station logic), so historical or ambiguous records never become eligible for upload because they were found after startup. Exactly-once processing (durable checkpoints) and consent are unchanged.
- **Regression tests:**
  - `TestReaderOlderJournalAppearingLaterReplays`, `TestReaderRolloverIsLiveRegardlessOfTimestamps`, `TestReaderPartialLineSpanningStartup` and `TestReaderReplacedJournalReplaysExistingContent`.
  - `TestJournalPhaseUsesFileEvidence`, durable: startup history with a future timestamp; appends with the game clock −30 s and +30 s; a copied older journal is never live; rollover; companion restart with catch-up, delivering nothing twice.
  - `TestBioClockOffsetsKeepAppendedSamplesLive`.
  - `TestPublicationDefaultNeverAndLiveIsCommanderScoped`: live-classified records with historical or future game time never become eligible.
- **Before / after:** Re-audit `TestReauditClockBehindAtCompanionStartup` failed (pins = 0) and passes 3/3 after. The existing startup, rotation, truncation and restart reader tests are unchanged and pass.
- **Test adjustment:** `TestPerfDomainRevisionDemand` appended a record with a 2026-11-24 game time. That record is now correctly live, and the first live event ends the cached state once and republishes every domain. The test now goes live before measuring demand; its assertion is unchanged.

### M1 · Medium · A press could target a player never shown to the pressing display (AUD-06)

- **Root cause:**
  - The press target came from the process-wide latest snapshot, which another display may have refreshed.
  - A concurrent cold poll returned "Media service is busy".
- **Correction:** `go/internal/webapp/legacy_media.go`.
  - Each helper result is published as an immutable `snapshotRevision`.
  - A bounded table (32 revisions) maps each revision to the session it showed: the Windows AppUserModelId, or the MPRIS player name plus its unique D-Bus owner.
  - The Music page sends the revision it rendered. This is an anchor-guarded staging patch in `g4a-preview.cjs`; the same three lines are in the reference page `src/client/pages/media/music.js`.
  - A press without a known revision is refused ("media view is out of date"). The helper then verifies, at execution time, that the intended session is still current:
    - Windows refuses `session_changed`, and refuses `session_ambiguous` when several sessions of the same application exist.
    - Linux compares name and unique owner.
  - Concurrent polls share one in-flight helper run, and all callers receive its snapshot or a bounded failure.
  - Serialized execution, the bounded queue, cancellation, timeouts, the five actions and LAN denial are unchanged.
- **Regression tests:**
  - `TestMediaPressTargetsTheInitiatingDisplaysSnapshot`, `TestMediaConcurrentColdPollsShareOneRun`, `TestMediaQueuedPressRefusedAfterSessionChange` and `TestMediaAmbiguousApplicationRefused`.
  - `TestMediaTransportWaitsForRunningPoll`, `TestMediaTransportRequiresDisplayedSession` and `TestMediaTransportQueueIsBounded`.
  - The Windows-only real-helper test runs on CI.
  - `tests/build/g4g-audit-staging.test.cjs` checks the page patch.
- **Before / after:** Re-audit `TestReauditSecondDisplayCanRetargetFirstDisplayPress` (press reached `next@Player B`) and `TestReauditFirstConcurrentMediaPoll` ("Media service is busy") failed and pass 3/3 after (`interim-media-reproductions.log`).
- **Limitation:** Real players and real session switching remain a physical check.

### Earlier findings

AUD-02, AUD-04 and AUD-07 to AUD-12 keep their corrections from [the previous batch](g4g-audit-corrections.md). The first audit's six reproductions pass unchanged.

## Performance

Measured with the same probes as the previous batch. The figures are in [g4g-performance.md](../testing/g4g-performance.md#state-identity-and-lifecycle-corrections), and the raw JSON is in the correction evidence folder.

## Remaining physical acceptance

These are in the [physical checklist](../testing/g4g-physical-gameplay.md):

- whether the real Analyse can name another body or arrive in another session;
- Status write cadence around login and departures;
- same-second ordering of journal events and Status writes;
- Windows player switching and multiple sessions of one application;
- clock offset between game and host on a real installation.
