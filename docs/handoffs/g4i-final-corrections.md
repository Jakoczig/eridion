# G4I final gameplay corrections and publication qualification

Continues draft PR #43 from `5c6bc53`. Physical evidence: the maintainer's diagnostics export of 12 December (session from 14:42:14 UTC, revision `5c6bc53e6388`). No physical acceptance is claimed here; every result below is from automated tests with synthetic data and mocked transports.

## 1. Native controls: "Waiting for the game's ship status"

**Cause.** Two defects:

- The input check accepted a Status only when its game timestamp was no more than 2 s ahead of this PC's clock. In the 12 December session the game's clock ran about 13 s ahead of the PC's, so every fresh Status was rejected for its first 11–15 s and the controls showed "Waiting for the game's ship status" (14:51:31, 14:51:45; no unreadable Status was logged). Confirmation compared game time with PC time the same way.
- A briefly empty or partial Status read erased the displayed ship status (`paritystate`), so a transient write also withdrew the controls.

**Correction.** Status is ordered by the host's acceptance order (`StatusSeq`); an older Status after a newer one, or one from before the session or loadout boundary, is rejected. Transient reads keep the last accepted Status and mark the telemetry uncertain; before input the host waits up to 1.5 s for certainty, then cancels with a precise reason. Confirmation needs a Status accepted after the key with the flag changed. A clock difference is logged once (`game.status`). The 30 s age limit is not reintroduced. Routine messages no longer appear beneath the buttons. See [host controls](../integrations/g4f-host-controls.md).

**Tests.** `gamestate.TestNativeControlsThroughStatusIngestion` writes real Status files: atomic, empty-then-valid, partial-then-valid and older-after-newer, with the game clock 13 s ahead, equal and 13 s behind; 20 consecutive cycles each, plus stationary and ignored-key cases. The ±13 s cases fail on `5c6bc53`. Two expectations changed with in-place notes (an older Status is rejected, not erased; a Status ahead of the PC clock keeps the controls).

## 2. Spansh supercharge multiplier

Proposed from the fitted frame shift drive of the verified loadout: Mk II SCO 6×, other drives (conventional or SCO) 4×, unknown none (the planner defaults to 4, never silently 6). A value the player chose stays. Sources and identifiers: [Spansh reference](../api-reference/spansh/README.md#neutron-supercharge-multiplier-12-december-final-round). Tests: `webapp.TestSuperchargeFollowsTheFittedDrive` (6×, SCO 4×, Caspian with a conventional drive 4×, unverified, unknown), `providers.TestSuperchargeMultiplierIsTransmitted`.

## 3. Route to next stop and Remove route

Route to next stop depended on the same telemetry (fixed above); without native input it copies the next stop and says so, and never claims the map opened. **Remove route** suspends the active itinerary through the revision-checked lifecycle: the saved plan, its observed stops and the Spansh calculation stay, Saved plans › Import resumes it (Auto copy off), both terminals and the map follow on their next read.

**Auto copy final side effect (audit).** The last check and the clipboard write run under the lock that removal, import, edit, replacement, deletion, turning Auto copy off and a commander switch take first; the game's state is read before that lock (one lock order), and every route change bumps a generation, so no delayed copy reaches the clipboard after any of them. A first version took the game state under that lock and deadlocked with a commander switch published from the game; the race detector run found it and the lock order was corrected.

Tests: `webapp.TestRemoveRouteKeepsThePlanAndStopsAutoCopy` (removal and a commander switch arriving at the moment of the write; resume), the g4f browser suite (Remove route, map, resume).

## 4. Engineers

**Cause.** The game writes its EngineerProgress roster before `LoadGame`; ERIDION restores it from the startup batch, which rejected the whole roster when any `RankProgress` exceeded 1. The game reports a percentage (14 and 26 in the maintainer's profile), so every engineer disappeared.

**Correction.** `RankProgress` is accepted from 0 to 100. A roster whose rows each name one engineer is kept even when one value is unrecognised (that engineer shows no progress); duplicated rows still reject it. Engineers are matched by EngineerID, then name. Without a reported roster an engineer is "Not reported", never Locked. Tests: `gamestate.TestEngineerRosterSurvivesStartupRestartAndLiveUpdate` (fails on `5c6bc53`), `tests/build/engineers.test.cjs`, and both displays in the presentation suite. The physical fixture gained the game's `Commander` record, which the startup batch requires.

## 5. Status bar and LandingPad

Notifications and COVAS audio are hidden from the status bar; their settings and implementations stay. The LandingPad button is the display's own switch (stored per display, on by default), enabled whether or not a grant exists: a live DockingGranted shows the assignment at once when on; a dismissed assignment reopens with the button; off hides it on that display only. Grants, expiry, clearing and the launcher module are unchanged. Tests: g4f landing suite (off before the request, on during, reload, module off), LAN suite (per-display independence), presentation suite (both displays).

## 6. Publication (option B)

Approved by the maintainer and implemented: see [publication trust model](../integrations/publication-trust-model.md#current-build) for the safeguards, the historical exclusion, the duplicate-prevention audit, residual risks and provider readiness. The build allows uploads only during a game session the owner shares in the launcher. No attestation was recorded during development and no request reached a provider: every test uses a mocked transport and a synthetic commander.

Tests: `providers.TestNoPublicationWithoutAnAttestedSession`, `TestAttestedSessionPublishesOnlyLaterFreshRecordsOnce` (records before sharing, stale records, a repeated line, restart), `TestSharedSessionEnds` (shutdown, new session, new file, replayed record, inactivity, commander change, clock disagreement, stop; queued work held), `TestFreshnessUsesTheVerifiedClock` (PC 13 s slow), `TestDeliveryOutcomesAreDurableAndNotRepeated` (uncertain delivery not retried; refusal retried under the same claim), `TestPublicationLedgerClaimsOnce` (16 concurrent claims), `TestAttestationIsRequiredInTheProduct`; `gamestate.TestSharedSessionThroughJournalIngestion` (history and pre-sharing records not sent; a copied journal not resent; a restored journal ends the session); the earlier boundary and restore tests (`TestPreviewPublicationBoundary` with a note, `TestProgressiveRestore*`, `TestAutomaticPublication*`) still send nothing without a shared session.

## 7. Startup service checks

One round per process when the history (and consent) is ready, through the launcher's test queue: one real read per service enabled for reading, request spacing and `Retry-After` respected, nothing uploaded, upload-only services not tested, no request to a disabled service. The launcher opens at once with "Checking services", then a summary (online, unavailable, rate limited, authentication required, deferred). Gameplay terminals wait until every check has answered or is waiting for a slot, at most 15 s after the service started; waiting checks continue (Deferred). Test all joins the round. Opening or refreshing a terminal starts nothing. A check never takes a request slot that gameplay needs: while EDSM system information is on, EDSM's one-request-per-minute budget belongs to system lookups (found by the g2e browser suite in CI: a startup check delayed the first community lookup). EDSM system information, the EDSM account and the EDSM public reference are therefore deferred, low-priority checks: after terminals may open and a 30 s quiet period, each runs through the same test queue only while no system lookup is running or waiting and the shared budget has a free slot (`webapp.TestDeferredEDSMCheckWaitsForIdleLookupsAndTheBudget`). An upload-only service is listed as "delivery unverified" until a recipient confirms a real submission in this run. The launcher and Advanced diagnostics read the same test results.

Synthetic timings (`webapp.TestStartupServiceRoundTimings`, mocked transports, limit shortened to 1.5 s): all online (120 ms and 80 ms replies) 150 ms; offline 50 ms; one service hanging: the limit (1.5 s; 15 s in the product), the hanging check continues; provider cooldown 50 ms, Deferred; partial (one 503) 50 ms. The 50 ms floor is the round's polling interval.

## Limitations

- The game clock difference is now harmless for controls; it is still logged once per change above 2 s.
- Publication: the residual risks in the trust model; live acceptance by EDDN, EDSM, Inara and EDAstro is not established; ERIDION cannot deduplicate against other uploaders.
- Startup timings are synthetic; physical timings depend on the network.

## Physical retest checklist

1. Native controls: start the game, then toggle lights, night vision, landing gear and cargo scoop 20 times over several minutes, including while stationary and after a Galaxy Map visit. Expect no "Waiting for the game's ship status" while the game runs; a cancelled action names its reason in the tooltip.
2. Route to next stop with an imported itinerary: the map opens and stays open; without key controls the button copies the stop.
3. Remove route: the itinerary leaves both terminals and the map; Saved plans › Import resumes it at its progress with Auto copy off.
4. Spansh: a ship with the Mk II SCO drive proposes 6×, another drive 4×; changing ship updates the proposal; a chosen value stays.
5. Engineering › Engineers: unlocked engineers with their ranks, invited and known engineers, on both displays, after a restart and after a rank change.
6. Status bar: no Notifications or COVAS buttons; LandingPad off before requesting docking shows nothing, on shows the assignment, dismiss and reopen work, each display independently.
7. Startup: the launcher opens at once with "Checking services"; a gameplay terminal opened immediately waits at most 15 s; results appear as they arrive.
8. Publication (only if the maintainer chooses to): with upload consent for one service, Share this game session after loading the game; check one fresh event arrives at the service once; Stop sharing; reload the game and check sharing has ended.

## Review corrections (narrow)

- **Freshness at dispatch:** queued work keeps the record's game timestamp; freshness is checked again immediately before every send and retry, per recipient. Expired live observations are held, never sent; their ledger claim stays.
- **No remote retries:** no recipient guarantees that a refusal means "not processed" (see the trust model's retry table), so nothing that left the host is resent. 408 and 5xx are uncertain deliveries, 429 a refusal, other 4xx rejections. `Retry-After` holds later work. `TestDeliveryOutcomesAreDurableAndNotRepeated`, `TestG2HRetryIsBoundedAndErrorsAreNotSuccess` and `TestAuditRefusalExhaustion` previously expected retries; their expectations changed with notes.
- **Session-bound dispatch:** each submission is bound to the shared session's context. Authorization is rechecked immediately before the transport begins; ending the session (Stop sharing, commander, account or publication-setting change, expiry, clock disagreement) holds queued work and cancels an outstanding request; one already in flight is recorded as an uncertain delivery, never resent (`TestSessionRevocationDuringDispatch`: before the transport, Stop sharing while outstanding, commander switch while outstanding).
- **Deferred EDSM checks:** scheduled, low priority, as described above.
