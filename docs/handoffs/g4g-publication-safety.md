# G4G publication safety and physical test candidate

This batch follows Codex's blocker verification of `5cbcbc75475416a368b63d7d76816a5d9458ed3f`. The baseline is `5287b279d26960546a4becf6dbc1fffad3d07ec5`, which adds the maintainer's Inara registration. The work continues on `go/g4g-final-acceptance` and draft PR #40.

The verification accepted B2, persistence and performance, and those implementations are unchanged. It left one blocker and one regression:

- **Blocker:** a progressively copied journal still published, through both the journal path and the station-sidecar path.
- **Regression:** local market quotes were lost for a new file's initial contents.

This batch adds no features and does no broad refactoring. It sends no provider uploads (all transports are mocked) and makes no merge, release or deployment.

| Item | Value |
| --- | --- |
| Verification report (preserved) | `/srv/workspace/eridion-dev/blocker-audit-g4g-5cbcbc7/report/ERIDION-final-blocker-verification-5cbcbc7.md` |
| Its reproductions (run unchanged) | `/srv/workspace/eridion-dev/blocker-audit-g4g-5cbcbc7/evidence/` |
| Evidence | `/srv/workspace/eridion-dev/impl4/evidence/` |
| Trust model (for maintainer approval) | [publication-trust-model.md](../integrations/publication-trust-model.md) |

## Acceptance status

| Track | Status |
| --- | --- |
| **Physical gameplay candidate** | Ready for the [physical checklist](../testing/g4g-physical-gameplay.md). Gameplay, BioScan, LAN, media, local station information and provider reads are unaffected by the publication boundary. |
| **Automatic publication** | **Not accepted. Unavailable in this build.** Reactivation needs maintainer approval of a [trust model](../integrations/publication-trust-model.md) and an independent review of its implementation. |

## 1. Fail-closed publication boundary

**Why.** A backup copied into the journal folder in two writes produces the same file observations as the game appending. The B4 watermark keeps a file's initial contents private, but a restore in progress is still indistinguishable from play. No further timestamp, size or delay rule was added.

**What.** `go/internal/providers/publication_boundary.go` sets `publicationApproved = false`. The existing provider pipeline enforces it at four points:

| Point | Effect |
| --- | --- |
| `Manager.dispatch`, the final outbound step for every upload | Queued work, including work from a profile enabled in an earlier build, and retries are held with the reason "Not sent: automatic publication is unavailable in this test build". They are never resent. |
| `Manager.Observe` upload gate | Live journal events are not queued and create no publication candidate |
| `publishStationLocked` | Station sidecars (Market, Shipyard, Outfitting) are not queued |
| `Manager.Historical` confirmation | Refused with the notice. The preview of a selection still works and makes no network request. |

- **Nothing suppressed is sent later.** Events seen while publication is unavailable never become queued or candidates, so turning publication on in a later build has nothing to send.
- **Preserved:**
  - stored credentials, consent, categories and publication policies (no migration);
  - provider reads, including the registered Inara identity `ERIDION` (`appName`, `isBeingDeveloped`);
  - explicitly requested planning.

  Outside providers, every outbound request is a GET read, so `dispatch` is the only path for journal-derived data.
- **Launcher.**
  - Provider status gains `publicationAvailable` and `publicationNotice`.
  - Both the compact and the diagnostic provider views show: "Automatic publication is temporarily unavailable in this test build. Nothing is sent. Your credentials, consent and categories are kept, and events observed now will not be sent later."
  - An upload-only provider's health is shown as inactive.
  - The Inara purpose line no longer says it awaits approval.
- **Kept as a layer:** the journal publication watermark (`journal.Record.Publishable`) is unchanged and is still tested.

## 2. Local station and market information

- **Defect:** The local quote was saved only inside the provider's publication path, which needed a Live (publishable) `Docked` and marker. A dock and Market marker in a new file's initial contents therefore produced no local quote, even with uploads off.
- **Correction** (`go/internal/providers/station.go`): the station session now separates local evidence from publication eligibility.
  - A `Docked` and its Market, Shipyard or Outfitting markers establish the local station in either phase.
  - A quote is still saved only when all of these hold:
    - the marker is fresh;
    - the sidecar is fresh, with exactly the marker's timestamp;
    - the MarketID, station name and system match exactly;
    - the marker is the committed journal record (`SaveSidecar` checks the source event and line hash, with source `journal-sidecar`).
  - Publication additionally needs a Live dock and marker and an open boundary.

## 3. Trust model

[publication-trust-model.md](../integrations/publication-trust-model.md) records what file observations can and cannot establish. It also records the investigation of writer attribution on Windows and Linux:

- no unprivileged, supported mechanism attributes a write to the game;
- Frontier's server-side CAPI `/journal` is not real-time.

It proposes options A–D for maintainer decision and recommends B, owner-attested live sessions, for review. Publication stays off until a decision is recorded.

## Tests

| Test | Covers |
| --- | --- |
| `providers.TestPreviewPublicationBoundary` | The build constant is false. Work queued by a previously enabled profile is held, not sent. New live events are not queued. Status and notice are correct, and stored consent is unchanged. An Inara profile read still succeeds with `ERIDION`. Re-enabling later sends nothing. |
| `providers.TestLocalStationEvidenceWithoutPublication` | A local quote from Replay dock and marker plus an exact sidecar, with no request. Historical confirmation is refused. |
| `gamestate.TestProgressiveRestoreNeverPublishes` | A journal copied in two parts. Its tail reaches providers as Live (the documented limitation), and nothing is sent. |
| `gamestate.TestProgressiveRestoreStationSidecarKeepsLocalQuoteOnly` | Markers copied in a restore's tail: local quote recorded, nothing sent |
| `gamestate.TestLocalMarketQuoteFromInitialContents` | Codex's local-market case with uploads off |
| `gamestate.TestAutomaticPublication*` | Each scenario's provider phase (watermark) is still asserted, and every scenario now sends 0 |
| `tests/service/g2p-launcher.test.js` | Upload-only provider health is inactive while publication is unavailable |

All three new gamestate regressions fail on `5287b27`: 1 request, 1 request, and no quote (`new-regressions-on-baseline.log`). Providers-package tests of the existing upload contract run with publication enabled through `TestMain`, so the contract stays tested for a future approved build.

## Verification

### Codex's reproductions, run unchanged

| Reproduction | `5287b27` | This revision |
| --- | --- | --- |
| `TestIndependentPublicationFromInProgressRestore/chunked-restore` | Fail 3/3: hook=live, outbound=1 | Pass 3/3: hook=live, outbound=0 |
| `TestIndependentStationSidecarRejectsInProgressRestore` | Fail 3/3: 1 request | Pass 3/3 |
| `TestIndependentRolloverRetainsLocalMarketQuote` | Fail 3/3: initial quotes=0 | Pass 3/3: initial quotes=1, append quotes=1, outbound=0 |
| `TestIndependentRetainAndRecoverAllEighteen` | Pass | Pass |
| Twenty previous reproductions | Pass | All pass except two positive controls (below) |

**Intended change.** Two positive publication controls assert that a genuine append sends exactly one request:

- `TestIndependentPublicationFromDiscoveredFiles/genuine-append`;
- `TestIndependentStationSidecarRequiresVerifiedMarkers`.

Both now record `hook=live` (still eligible) and send 0, because of the preview boundary. Every other subtest of those reproductions passes. This is the specified behaviour ("zero automatic outbound submissions"), not a regression.

Logs: `baseline-*` and `interim-*`/`final-*` `-blocker-reproductions.log`, `-previous-reproductions.log` and their `-race` variants.

### Suites and performance

- **Go:** `go vet`, the full suite and the full `-race` run pass.
- **JavaScript:** `npm test` 219/219, the security and asset lints, and the Go asset tests 57/57 pass.
- **Browser:** all seven canonical suites and the LAN page operations pass.
- **Launcher:** an owner-only capture of Settings → External Services → EDDN shows the publication notice. Captures: `launcher-shot/launcher-eddn-publication-notice.png`, and `baseline-launcher-eddn.png` for `5287b27`. The "Service status unavailable" line above the list appears on `5287b27` too and is unrelated.
- **BioScan, unchanged:**
  - three dual-display probes: 27–29 ms median, 10/10 positions per display, radar visible throughout the stationary hold, zero survey reads during movement;
  - Codex's causality probe ×3: 27–28 ms, zero reads during movement;
  - three read-timing runs: zero reads during movement;
  - frame comparison: 10/10 matching frames.
- **Resource probe:** route visible after 1.74 s cold and 0.75 s warm, 31–34 MiB PSS.
- **CI and previews:** recorded on PR #40 for the exact revision.

### CI findings during this batch

- **G2H provider visual:** The check expected the page to contain "application approval required", which was Inara's gate text. The maintainer's registration (`5287b27`) cleared that gate, and Frontier's gate was already cleared, so the step failed on `5287b27` itself, on both platforms. The assertion now checks the current state: no approval gate is shown for the registered Inara application, the publication notice is shown, and all consent stays off by default.
- **Windows BioScan harness start:** Older BioScan tests timed out at harness start on a loaded Windows runner, with the service still in `RESTORING_CACHE` or `INITIAL_IMPORT` after 3 s. This also happened in an earlier batch. Only the harness's two startup waits now allow 15 s; every behavioural wait keeps 3 s. Test-only change.
- **Windows webapp fixture start:** `TestWishlistCommanderSwitchRejectsBoundWriter` timed out once with "journal replay not ready" while opening its fixture. Three webapp fixtures still used a 3 s startup deadline. They now use the package's existing 15 s `fixtureReadyTimeout`, like the other fixtures. Test-only change.
- **Windows BioScan harness timestamps:** `TestBioFourEventSequence` once left a Sample unlocated on Windows. The harness writes a Status stamped with `time.Now()`, then the sample stamped with `time.Now()`. Windows advances the wall clock in timer ticks, so both can carry the identical instant. Under the accepted B2 rule, a fix that is not strictly earlier than the sample leaves it unlocated, so the product behaved correctly and the test's intent ("after this fix") was not met. The harness now moves an event 1 ms later only when its stamp exactly equals the last Status it wrote. Deliberate same-second, earlier and future timestamps are unchanged, and all reproductions still pass. Test-only change.
- **Publication rig start (Windows):** The same Windows startup stall reached the new `TestProgressiveRestoreNeverPublishes` once, inside `startPublicationRig`. The rig's startup waits now allow 15 s, like the BioScan harness. Test-only change.
- **G2N fleet card (Windows):** The script waited for the "Fleet view" label, which is part of the toolbar and renders before the fleet rows load, and then opened the "Fixture Explorer" card immediately. On Windows CI that lookup sometimes ran before the rows arrived. This batch does not touch the fleet data path (`getGoOperations` fleet). The script now waits until the card exists before opening it. It passed 5/5 locally before the change and 3/3 after. Test-only change.
- **G2K (Linux, no change):** One push run failed "Volatile Status snapshots refetched static statistics"; the pull-request run of the same commit passed it. This path is not touched by this batch.
