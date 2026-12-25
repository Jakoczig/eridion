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

## Final corrections, 13 December

Physical evidence: diagnostics export of 13 December (session from 07:02:05 UTC, revision `54f9e4bc39d4`) and the matching journal. Accepted physically and frozen: the five ship switches, exploration auto-switching, biological exploration, Spansh planning and import, the 6× multiplier, itinerary removal. LandingPad is still pending.

### Galaxy Map (Route to next stop)

- **Evidence:** ten consecutive ship-switch taps were confirmed (07:08:08–07:08:30). Both route attempts (07:11:02 and 07:11:13) armed, copied the right stop, sent B and saw no map within the window. Status and the journal agree whenever the map really opens: when it was opened by hand, Status reported a panel at 07:11:10.6 and closed at 07:11:12.6, matching GalaxyMap music at 07:11:09 and Exploration at 07:11:12, seven seconds after ERIDION's first key and outside any operation. Map recognition (GuiFocus 6) and binding detection have no defect.
- **Cause:** the Windows driver inserted key-down and key-up in one `SendInput` call, with no hold. The ship toggles accept that, but the map-opening action did not register a press that never stayed down across the game's input polling. Established Elite Dangerous automation holds keys for 200 ms by default (EDAPGui `key_def_hold_time = 0.2`).
- **Correction:** for the Galaxy Map only, the key is held for 150 ms and always released (a deferred release, retried up to three times; release even if focus changes). The ship switches keep their accepted tap. Binding, foreground, commander and session checks, cancellation and at-most-once input are unchanged. An open map is never toggled, and an unconfirmed press is never repeated. The confirmation window is 5 s (was 3 s): on 13 December Status reported the opened map about 1.6 s after the music event. Tests: `gamecontrol.TestGalaxyMapKeyIsHeldOnceAndSwitchesStillTap`, `TestGalaxyMapKeyIsNeverRepeated`. Windows behaviour needs the physical retest.

### Production publication

- Publication is a normal feature. With consent (and credentials for EDSM and Inara), uploads run automatically while the owner shares the game session. Per-provider readiness, endpoints and contracts are in [the trust model](../integrations/publication-trust-model.md#provider-readiness-13-december-production-qualification). Fixed in this round:
  - EDDN `horizons`/`odyssey` flags, which the contract makes mandatory;
  - EDDN public system facts;
  - EDSM unmodified lines with transient state, the discard list, and 5xx recorded as uncertain;
  - Inara `isBeingDeveloped: false`.
- **Diagnostics now agree:** the export header, Advanced diagnostics, the launcher and the provider status use the same fields.
  - Publication: enabled, disabled, waiting for sharing or sharing.
  - Delivery: no uploads yet, delivered, delivery failed or delivery uncertain.
  - An upload-only service is reported as "upload only", never as unavailable.
- **Session expiry:** an expired session is no longer revived by the next journal event (the activity was refreshed before the expiry check), and a timer ends it after 15 minutes without game activity, cancelling its outbound context. Test: `providers.TestExpiredSessionIsNotRevived` (fails without the fix).

### External services

- **Frontier CAPI `/profile`:** it answered 200 at 2026-12-11 16:29 UTC and HTTP 500 in every session since 18:47 the same day. No change touched the request path between those revisions, and token renewals keep succeeding (a rejected token gives 401/422). This is Frontier's service failing for this account; ERIDION keeps the sign-in and last-known data, and the journal is unaffected. Two ERIDION defects on the path were fixed:
  - a renewal dropped the verified commander, blocking other CAPI reads until `/profile` answered;
  - concurrent renewals could invalidate the rotating refresh token.

  The diagnostic now reads "sign-in is valid; Frontier's profile service answered HTTP 500". Test: `providers.TestFrontierRenewalAndServerErrors`.
- **EliteBGS:** the website answers, but every v5 API route accepts the connection and never replies. This was reproduced independently from the development network on 13 December. No alternative tick source is documented. The local BGS Tally needs no remote tick: activity is grouped by UTC day, and is never classified against an unverified tick boundary. Test: `history.TestBGSTallyWithoutRemoteTicks`.

### Remaining physical checks

1. Route to next stop opens the Galaxy Map, leaves it open and releases the controls; with the map already open it only copies.
2. LandingPad: off before requesting docking shows nothing; on shows the assignment; dismiss and reopen work on each display.
3. Share the game session once with uploads consented; the launcher shows each service as delivered after the first real upload. No per-provider test is needed.

## ERIDION visual identity and Frontier sign-in chains, 13 December

### Approved emblem

The maintainer approved `eridion-branding-final.zip` ("Stellar River", variant 2) as ERIDION's visual identity. `resources/branding/eridion-logo.svg` is the vector master; its README lists every derivative, where each surface gets the emblem, and the provenance of the generated sizes.

- **Launcher, main and paired terminal headers, commander portrait placeholder:** the master as an image, at the place and size of the former glyph. It is not the monochrome icon-font glyph, so nothing tints it.
- **Startup / loading screen:** the loader draws the master's fifteen parts (six wing feathers, the river, seven stars, Achernar) in their own colours. It keeps the original `loader__arrow-blink` keyframes, 1 s period and staggered negative delays, which now flow down the river. The glow is a blur of each part in its own colour, replacing the former `--color-primary` drop shadow.
- **Favicon and manifest:** `/favicon.ico` is the approved multi-size ICO, `/icons/*` the approved PNGs, and `/eridion-logo.svg` is also linked as an SVG favicon.
- **Windows:** the executable now carries the approved ICO as icon group 3 next to its version resource. Before this change it had no icon resource. Wails loads this group for the window and taskbar, and Explorer shows it.
- **Linux:** the window icon and tray icon are the approved images. Before, the tray drew an orange circle. The Linux bundle ships `eridion.png` and `eridion.desktop`, both covered by SHA256SUMS.
- **Audit:** `resources/icons/logo.svg` feeds only the upstream icon font, built by the inactive `build-assets.js`, so replacing it would have changed nothing that ships. The canonical build's pinned frontend gets the emblem through `scripts/build/g4i-emblem-stage.cjs`, which stops the build if a pinned anchor changes. The launcher comes from the repository's own frontend.
- **Attribution:** the DAEDALUS attribution is kept and made explicit. The launcher's Credits list DAEDALUS Terminal and ICARUS Terminal, and the README and licence are unchanged. Storage keys, event names and the icon font keep their upstream identifiers.

Evidence: `tests/build/g4i-emblem.test.cjs` covers the stage, the loader geometry and colours, and the served bytes. `tests/build/g4h-windows-resource.test.cjs` checks the COFF icon group against the ICO. CI runs `scripts/testing/g4i-branding-visual.cjs`, which captures the launcher, both terminals, four loader frames and the small icons, and asserts approved colours and bytes. CI also extracts the built executable's icon on Windows.

### Frontier sign-in chains (narrow)

Each Frontier authorization is now a chain. A new sign-in starts a chain; a token renewal continues it. The verified commander belongs to its chain:

- A renewal keeps the chain's verification.
- A new authorization, including one for a different Frontier account, must verify its own commander through `/profile` before any other account read.
- A renewal that was outstanding when a new sign-in completed cannot overwrite it. The caller gets the newer credential instead.
- A verification only applies to the chain it read with.
- A profile HTTP 500 keeps a legitimately verified chain.
- Stored credentials from before this change count as one chain.

Tests: `go/internal/providers/frontier_chain_test.go`, mocked transport only. The OAuth callback and production publication paths are unchanged.

## Spansh auto-targeting and publication admission, 13 December (later)

Physical evidence: the diagnostics of 09:24 UTC and the journal of the 08:48 session, tested at `14325e4`. Accepted and frozen: Galaxy Map opening (150 ms key hold), the native clipboard copy and the five ship switches.

### Route to next stop and Auto-target

- **Launcher, General › Key Controls › Set up Spansh auto-targeting.** This is the owner's explicit authorization to edit the game's General preset (line 1 of `StartPreset.4.start`).
  - It moves Galaxy Map translate forward, backward, left and right to the arrow keys, replacing or clearing only a WASD slot that is also a UI panel key.
  - Controller slots and every other binding are kept byte for byte.
  - A built-in preset is never written. ERIDION derives a custom preset `ERIDION` and selects it on the General line only.
  - It refuses while Elite Dangerous runs, backs up first, writes beside the file, reads it back and renames it over the original.
  - It verifies the resulting bindings before reporting success, and repeating it changes nothing.
  - Conflicts are reported, never resolved silently: an arrow already used by another camera control, or a translation with no free slot.
  - **Restore my bindings** reverses only ERIDION's slot changes. A slot the player changed since is kept.
- **Availability.** Targeting is available only while the game's current General preset is the one set up and its bindings are compatible. A later change makes it unavailable again.
- **Route to next stop.** Before setup it is greyed out but clickable, says "Set up in launcher first." and sends nothing. Afterwards it copies the next waypoint to the gaming PC clipboard and runs the sequence below with the game's own keys:

  | Step | Input |
  | --- | --- |
  | 1 | Galaxy Map Open (held 150 ms), then a wait for the Status to report the map |
  | 2 | UI Panel Up |
  | 3 | UI Panel Select, then 1 s |
  | 4 | Delete |
  | 5 | Ctrl+V |
  | 6 | Enter, then 1.5 s |
  | 7 | Galaxy Camera Yaw Right (brief) |
  | 8 | UI Panel Right |
  | 9 | UI Panel Down ×7 |
  | 10 | UI Panel Select, then 1 s |
  | 11 | Galaxy Map Open, only after a **new NavRoute whose last system (SystemAddress) is the waypoint** |

  - The timing is in one place: `gamecontrol.DefaultTargetTiming`.
  - Before every input it rechecks focus, commander, session, ship, system, itinerary, bindings, panel, danger and the frame shift drive. On any change it stops, releases what it pressed and leaves the map open.
  - It never retries and never forces the game to the foreground. It refuses to start with the map already open, and needs no input when the route already ends at the waypoint.
  - Ctrl+V uses the game window's keyboard layout. Every key ERIDION pressed is released in reverse order, also on failure; keys the player holds are never touched.
- **Auto-target** (formerly Auto copy). It is off by default, host-owned and shared by both terminals, and needs the setup. After a live FSDJump at the next planned waypoint it waits for the itinerary to record it, then at least 5 s, revalidates and runs the same operation once.
  - Skipped: intermediate jumps, history, reconnections, duplicates, a completed itinerary, a route that already ends at the waypoint, and an unsuitable game state. It never retries later.
  - Turning it off, a route change or a commander change cancels a pending arrival and an automatic operation.
- **Frontier's terms.** The EULA restricts automation software. A reported moderator statement (unverified; Frontier's pages refused automated retrieval) defines automation as more than one in-game action per button press, which these features are. They are opt-in. **Review this before any public distribution**; it is not presented as approved. See `docs/api-reference/game-bindings`.

### Publication: why nothing was sent

- The two FSDJumps (09:12, 09:13) fell after a new LoadGame ended sharing (09:01:05), so their exclusion was correct. This was not an EDSM rejection.
- During the shared period (08:50:01–09:01:05) the journal has publishable records: SAASignalsFound and Scan (08:53:48), FSSDiscoveryScan (08:54:44), Location, SAASignalsFound and Loadout (08:58:52). No upload was attempted, and no gate said why.
- **Most probable cause (from the code; the attachments do not record the setting):** every commander's publication timing starts as **Never** (`publication_policy`, set during history normalization; a restored backup resets it). Under Never every live event is held as "private by default", silently, even with upload consent, categories and a shared session.
  - The control is under Settings › Advanced › Maintenance tools, labelled "Exploration publication policy", although it gates every upload.
  - Nothing was changed for the owner. The launcher now says "Nothing is sent: this commander's publication timing is Never…" next to Share this game session, and that section explains that it applies to every upload.
- **New diagnostics.** The diagnostics header shows the selected commander's publication timing. Each service line shows `admission=[reason=count …]`, with one log line per change of reason. Reasons include:
  - no shared session, policy Never or After sale, category not selected, credentials, recipient discard, unsupported event, invalid payload, duplicate, queued;
  - waiting for the request budget, expired or session ended before dispatch;
  - accepted, rejected, uncertain, recipient unreachable, recipient server error.

  Counters are bounded per recipient, and nothing private is logged.
- When a new LoadGame ends sharing, the launcher says the new game session needs confirmation. The old grant is never restored.

### Physical acceptance checklist

1. With Elite Dangerous closed: Settings › General › Key Controls › Set up Spansh auto-targeting.
   - Check that the game's Galaxy Map translation shows the arrow keys and nothing else changed.
   - With a built-in General preset, check that the game lists the preset `ERIDION`.
2. Mixed presets (General and Ship different): set up, then check that the Galaxy Map still opens with the Ship preset's key and the sequence navigates.
3. Before setup, on both terminals: Route to next stop is greyed out and says "Set up in launcher first."; no input.
4. In flight with an imported Spansh route and the map closed, click Route to next stop.
   - Check the 11 steps against the in-game map, and that the map closes after the route is plotted.
   - The NavRoute's last system must be the waypoint; a multi-jump route is expected.
5. Failure cases, each leaving the map open with a reason and no further input:
   - alt-tab away during the sequence;
   - a mistyped search (no route);
   - a manual change of bindings during it.
6. Auto-target on, then jump to the next waypoint. Check that targeting starts at least 5 s after arrival, exactly once.
   - An intermediate jump of a longer in-game route does nothing.
   - A route already ending at the waypoint is skipped ("game route already targets the next stop").
7. Restore my bindings with the game closed, then check the original bindings in the game.
8. Publication:
   - Read the launcher's timing note. If you choose Live (your decision), share the session and play a Scan or FSDJump.
   - Export diagnostics and check `admission=[…]` per service and the delivery state.

## Binding compatibility, Live publication and the Advanced page, 13 December (second round)

Physical acceptance was blocked by two issues: the setup rejected existing bindings, and the publication timing could not be found.

### Spansh binding compatibility

- **Compatibility decides.** Readiness is now computed from the active General and Ship presets alone.
  - Any keyboard key, primary or secondary, that nothing else in the Galaxy Map uses can serve the sequence. Combinations are searched before the bindings are declared incompatible.
  - The arrow-key requirement and the setup record are gone.
  - Compatible bindings are ready at once: no button, no file change, no new preset, no restart. Deliberate game input must still be allowed, and Auto-target must still be switched on.
- **Set up Spansh auto-targeting is a repair.**
  - On compatible bindings it answers "No changes are necessary."
  - Otherwise it moves only the translation slots that hold a key the sequence needs, preferring the arrow keys.
  - Impossible repairs name the control, the key, its slot and what it collides with.
- **Why your bindings may have been rejected.** These are candidates found in the code; without your binding XML this is not a diagnosis.
  1. The arrow keys were required.
  2. A setup record was required.
  3. For any non-English keyboard layout, W, A, Q, Z, Y, M and 0 were discarded. On a QWERTZ layout such as Hungarian, that removes UI Panel Up's W while its arrow secondary collides with arrow translation.
  4. The typed keys (Delete, Enter, Ctrl, V) were rejected whenever a Galaxy Map camera control used them, which they do not need to avoid.
- **Narrow corrections.**
  - Auto-target skips if the game is not in the foreground when its cooldown ends; it no longer inherits the manual six-second wait.
  - Restore keeps a derived ERIDION preset the player changed since: it stays selected and only ERIDION's slots are reversed. A derived preset still used by another control context is not deleted.

### Publication: Live is the standard

- **No timing setting.** The Never, Live and After sale selection is gone, from the interface and from the backend. `Candidate` no longer reads a timing.
  - New commanders start Live.
  - A versioned migration turns existing Never and After sale commanders into Live and lapses the old live exceptions.
  - Backup restoration no longer recreates a Never blocker.
- **Unchanged:** provider upload consent, categories, credentials, the active commander, owner sharing of the current session, freshness, the durable ledger, account isolation, session expiry and uncertain-delivery handling.
- **Held candidates stay held.** A held or previously handled candidate is never released or re-evaluated into eligibility.
- **New authorization after the upgrade.** Sessions are not stored, so the first run after it requires a new Share this game session.
- **Disclosure.** The share confirmation now says that eligible live observations are uploaded automatically to the enabled services in the selected categories.

### Advanced page

- **Diagnostics and troubleshooting only.** Advanced now shows service availability, delivery and upload decisions, Test all services, Copy diagnostics, Export sanitized log, Open log folder, verbose logging and the log.
- **Removed from the interface:** Maintenance tools (data history, publication timing, astronomy cache, built-in modules, detailed provider controls). The databases, ledger, automatic cache limits, migration backups and recovery are unchanged.
- **Moved:** the community EDSM lookups switch is now under External Services.

### Terminal emblem

The header emblem sat about 13 px too low and crossed the header line. It is now 4.4 rem, centred on the title and inside the header band. CI asserts the position on both terminals and saves a zoomed header shot.

### Physical acceptance additions

1. With your current bindings, open Settings › General › Key Controls.
   - If they are compatible, Spansh auto-targeting says "ready" without pressing anything.
   - Otherwise its note names the conflicting control and key. Please send that note and your `StartPreset.4.start` and General preset if it is not ready.
2. After upgrading, share the game session again and check Advanced › service rows for upload decisions (accepted, rejected and so on).

## Current jump range and LandingPad, 13 December (third round)

The physical test on `6a45bed` (diagnostics 20261213-144343, the journal, Status, ModulesInfo and ShipLocker) found that both the planner and Ship Status used the theoretical maximum, and that LandingPad never appeared.

### Current jump range

- **One model.** `go/internal/fsdrange` computes the current, unboosted single-jump range. `scripts/build/g4b-route.js` uses the same reference data and formula for reachability.
  - The fuel for the jump is the lesser of the main tank and the drive's maximum fuel per jump.
  - The mass is the game-reported unladen mass plus main tank fuel plus cargo. The reserve tank is not counted.
  - The engineered optimal mass and maximum fuel per jump are the journal's effective values, applied once.
  - An enabled, working Guardian FSD booster adds its range, scaled like the drive when the jump has less than full fuel.
- **Physical validation.** The model reproduces the game's MaxJumpRange (86.3369 LY) and the fuel of ten ordinary jumps within 0.33 %. Six- and three-times supercharged jumps match within 1 % when the whole range, booster included, is multiplied.
- **Mk II SCO drive.** The size 8 Mk II drive (`int_hyperdrive_overcharge_size8_class5_overchargebooster_mkii`, 129038968) uses its own constants: optimal mass 4670 t, 6.8 t per jump, multiplier 0.011, exponent 2.5025. They come from the pinned coriolis-data revision (`0db9234`, still its current head), with the identity from the pinned FDevIDs row, and are confirmed by the game's reported range. No size 7 or ordinary SCO values are assumed.
- **Supercharge.** The Mk II reports neutron ×6 and white dwarf ×3. Both are recognised; the neutron estimate uses ×6 for this drive and ×4 for the others. The multiplier is kept separate from the range.
- **Ship Status.** "Max jump dist" is now **Jump range**, updated from live Status and the verified loadout.
- **Planner.** Every range mode uses the current range, resolved from fresh host evidence when you press Calculate. A typed range overrides it; **Use current range** clears the override.
- **Unknown evidence.** When the evidence is missing (for example the Status.json shutdown snapshot with Flags 0), the range shows "unavailable" and a manual range is required; it is never treated as zero.
- No claim is made about later jumps: the range is for the next jump at the ship's present fuel and cargo.

### LandingPad

- **Root cause.** A hidden host module switch, disabled by default, was checked on every grant. Its only control was in the Maintenance tools, so every grant was discarded. A grant also expired after two minutes.
- **Corrected.**
  - The host switch is removed, and an older profile's disabled record is ignored.
  - The header button on each display is the only switch for that display's overlay. Switched off, the display shows nothing; switched back on, it shows the current assignment.
  - The two-minute lifetime is removed. The physical approaches took 64 and 84 s.
- **Lifecycle.**
  - DockingRequested alone shows nothing.
  - DockingGranted shows the layout and pad at once and keeps them through the approach.
  - Docked, a cancellation, a denial or a timeout removes them, and a new grant replaces them.
  - Status snapshots, the docking computer's music and unrelated events leave the assignment in place.
  - Travel, shutdown, death, and session or commander changes still clear it. Manual dismiss and reopen are unchanged.
- **Diagnostics.** One local line per accepted grant (layout and pad), per grant not shown (reason), and per clearing (reason), without the station name.
- **Coverage.**
  - The Ray Gateway (pad 10) and Kolmogorov City (pad 40) sequences are Go regression fixtures.
  - They are also replayed in the canonical rendered interface on the main and paired terminals.
  - Neither path uses the former host RPC.

### Physical acceptance additions

1. Ship Status shows **Jump range** close to the game's own value for your current fuel and cargo. It falls as you burn fuel or load cargo.
2. Plot a route with no range typed: the planner uses the current range.
3. Request docking: nothing appears until the grant. The pad then shows and stays until you dock.

## Native built-in modules always available, 13 December (fourth round)

BioScan, BGS Tally, itinerary, economy, fleet, carrier, commander operations and LandingPad are integral ERIDION features. A persisted activation record could switch each one off silently, and its only control was in the removed Maintenance tools. Those records are gone.

- **Migration.** A versioned, idempotent migration (`nativeModulesMigration`) reads which modules an older profile or a restored backup had disabled, then removes the records. It derives once what ingestion skipped while they were off:
  - BGS Tally: the field tally backfill.
  - Fleet, carrier, economy, commander operations: the operations backfill.
  - Ship swap, ship purchase, death and crew join and leave events that were processed for only one of their two modules get the other part.
  - Every write is idempotent, so nothing is duplicated and no history is deleted.
- **Nothing to rebuild.**
  - BioScan pins are live Status correlations and cannot be recreated; everything else in BioScan is computed on demand.
  - LandingPad derives nothing at ingest.
  - Itinerary progress is not replayed: past arrivals are not evidence for a route's current stop, and the route view offers a manual waypoint correction.
- **Unchanged.** External provider consent, publication session authorization, game input permission, Auto-target, the per-display LandingPad switch, exploration auto-switch and every other preference. Views are still prepared lazily, with the same limits and low-latency setting.
- **Retained.** Module metadata, provenance and licences (`getGoBuiltinModules`, `docs/licenses/g2k/`). The Credits page now also names LandingPad, whose credit was shown only in the removed module panel. `setGoBuiltinModule` refuses every change ("no host setting").
- **Tests.** `TestNativeModulesUpgradeBackfillsOnce` upgrades a profile with every module disabled and its skipped rows missing. It also covers a repeated migration and a restored backup. `TestNativeModulesUpgradeAddsNoRequestsOrInput` compares a fresh profile with an upgraded one: no HTTP request, key, paste or clipboard copy in either.

## Physical acceptance of 14 December: targeting, destinations, publication and terminal motion

Physically accepted and left unchanged:
- The current jump range (about 0.01 LY from the game's value) and the Spansh planner using it.
- Automatic binding compatibility detection.
- Galaxy Map opening and the native clipboard.
- The LandingPad assistant and its docking lifecycle.
- EDSM and Inara production publication. The diagnostics also show EDDN production publication (8 accepted, one uncertain after a transport failure).

EDAstro is still waiting for an eligible organic scan or carrier observation; nothing artificial is sent to demonstrate it.

### Spansh targeting: Enter

- **Evidence.** In six attempts, every typed input passed its checks. The Galaxy Map then closed after the final UI Panel Select, with no new route. The journal shows the map closing about 6 s after opening, so the search was most probably not submitted by Enter.
- **Change.** Enter now has its own hold (`EnterHold`, 150 ms), like the Galaxy Map key, whose 50 ms press the game had also ignored. Every other hold and pause is unchanged. All of them are in one `TargetTiming` table, applied by one ordered step list.
- **Not established.** Whether the hold, or the search field's readiness 120 ms after Ctrl+V, was the cause is not established; the next physical test will show it. No retry or second Enter is sent.
- **Diagnostics.** Each typed input logs its role, configured hold, whether Windows inserted it, and the Galaxy Map state seen before it. "Inserted" is not evidence that the game acted on it.
- **Messages.** A stop says the Galaxy Map is left open only while the game still reports it open. The map that closed before the route was confirmed is now described as no longer open.

### Spansh unknown destination

- **Offer.** When Spansh answers "Could not find finishing system", the planner offers `Finish at [system] · [distance] LY`. This is the known system nearest the intended destination, from the existing nearest-system read and its budget.
- **No substitution.** Nothing is substituted. The choice keeps the original destination as plan metadata (`intendedDestination`, never sent to Spansh), shown on the plan and in the saved plan list.
- **Coordinates.** They come only from the journal, the navigation context and the game's verified route, or EDSM under the existing community consent. Without them, the player is told the nearest system cannot be determined, and Spansh is not asked.
- **Both endpoints unknown.** Spansh names the start first; the destination follows after the next calculation (one a minute).

### Publication diagnostics

- **Problem.** Docked passed the shared travel category for EDDN and Inara, whose adapters never encode it, and was counted as `payload_invalid`.
- **Change.** One table of the event types each adapter encodes is checked before the category consent and encoding. Admission now distinguishes:
  - an unsupported event type;
  - a supported event outside the selected categories;
  - a supported event with invalid data.
- **Unchanged.** Contracts, consent, sessions, freshness and duplicate prevention.

### Terminal motion (approved concept)

- **One emblem.** `components/loader.js` exports `EridionEmblem`: the approved geometry, colours, glow and 1 s staggered illumination. The disconnected-host loader, the startup presentation and the page transitions all render it.
- **Page transitions.**
  - On each actual page change (manual, automatic exploration and Galaxy Map changes), one cycle of the emblem shows over the new page content, which is briefly dimmed. The header and navigation stay visible.
  - Redirect stubs (the index and the section roots), the same page again, status updates and rerenders do not trigger it.
  - It never takes input, delays data, navigation or the connection, or covers the LandingPad assistance.
  - A newer page change replaces the running one; nothing queues.
- **Startup presentation.**
  - Once per freshly loaded terminal document: the animated emblem, ERIDION TERMINAL and INITIALIZING for at least 2 s.
  - Then the illuminated emblem, SUCCESS and "Welcome back, Commander" with the host's verified commander for 1.5 s, then a fade into the terminal.
  - SUCCESS needs an authenticated connection and the commander projection. Without a host it keeps the looping emblem and "Waiting for host"; without a verified commander it says "Connected to ERIDION".
  - A pairing request ends it at once, so the pairing prompt is never hidden.
  - Reconnects never replay it.
- **Presentation.** The startup markup is in the exported pages, so no header shows before it. It follows the reduced-motion preference and fits small touch displays.
- **Tests.**
  - `tests/build/g4i-motion.test.cjs` covers the rules.
  - `scripts/testing/g4i-motion-visual.cjs` covers the main display: startup, host unavailable, reconnect, transitions, LandingPad, reduced motion and five display sizes.
  - `g4g-lan-visual` covers a freshly paired display.
- **Automation.** The other browser suites set `window.ERIDION_AUTOMATION_NO_MOTION` before any page script, so their evidence shows the terminal itself. It is not a setting.

### Physical acceptance additions

1. Route to next stop: does the Galaxy Map search run after Enter now? The diagnostics list each input with its hold.
2. Plan to a destination Spansh does not know: choose "Finish at …"; the plan shows where to continue.
3. Open a paired terminal: the startup presentation, then one short emblem cycle on each page change.

## Physical acceptance of 15 December: animation position and targeting timings

The unknown-destination fallback passed. The animations are accepted except for a vertical jump, and Enter still did not submit the Galaxy Map search reliably.

### Animation position

- **Measured cause.** The emblem's rendered rectangle was measured on every frame (`scripts/testing/emblem-trace.cjs`) while Engineering and Navigation were entered from other tabs: first visits through the section stubs, remembered subpages and deliberately delayed data, at three display sizes. On both platforms two emblems were visible at once.
  - The page's own loader appeared first. It sat 35 px above the content centre, because of `top: 50 %` of the window, `zoom 1.5` and its own margin.
  - The transition's emblem then faded in at the centre, and the loader faded out.
  - Engineering and Navigation prepare their data asynchronously, so their loader shows at every entry.
- **Correction.**
  - In the terminal, the page loader now shows the emblem exactly where the transition does: centred in the content area, at the same size (168 px, or 140 px on small displays), never zoomed.
  - Every emblem's illumination starts at the document timeline's origin, so two emblems show the same moment of the cycle.
  - Once the transition has faded in, the loader's copy is hidden.
  - When a page still prepares its data at the end of the one-second cycle, the transition keeps its emblem in place until the page is ready.
  - Ordinary transitions still last one second. Header, navigation, LandingPad, the startup presentation and the disconnected-host loader are unchanged.
- **Tests.** The motion suite (main display) and the LAN suite (paired display) require, frame by frame: one emblem, at the content centre, at one size, at least one cycle, and no gap.

### Targeting timings

- **New defaults.** A dedicated `BeforeEnter` of 200 ms runs from releasing Ctrl+V to pressing Enter. It replaces the ordinary 120 ms gap after Ctrl+V. Enter is held 50 ms. Every other value is unchanged:

| Parameter | Default (ms) |
| --- | ---: |
| MapHold | 150 |
| MapSettle | 600 |
| Press | 50 |
| Gap | 120 |
| AfterSelect | 1000 |
| BeforeEnter | 200 |
| EnterHold | 50 |
| AfterSearch | 1500 |
| Yaw | 150 |
| MapOpen | 5000 |
| Plot | 8000 |
| MapClose | 5000 |

- **Spansh targeting timings** (Launcher, Settings, Advanced, below Verbose logging).
  - **Visibility.** The section shows only while the host's verbose logging is on. It edits every value in whole milliseconds, grouped as key hold durations, delays between inputs and confirmation timeouts, with Save and Restore defaults.
  - **Host checks.** The host refuses both calls unless they come from the launcher owner and verbose logging is on.
  - **Validation.** Values are whole numbers within bounded ranges; holds are limited to the input driver's 250 ms. A refused configuration leaves the working one in effect.
  - **Storage.** The values are stored on the host (`targeting-timings.json`), survive a restart, and stay in effect when verbose logging is off. Restore defaults removes the file. A profile without it uses the defaults.
  - **Snapshot.** Each targeting operation takes one immutable snapshot, so a change applies to the next operation.
- **Diagnostics.**
  - The export shows the effective timings.
  - Each attempt logs its snapshot, and each input logs its role, hold, the configured delay after it, and whether Windows inserted it. Insertion is not the game's recognition.

### Physical acceptance additions

1. Enter Engineering and Navigation from other tabs: the emblem stays in one place.
2. Route to next stop with the new defaults. If the search still does not run, turn on verbose logging, adjust the timings under Advanced, and send the exported diagnostics.

## Maintainer refinements of 16 December: targeting, Spansh, notifications and displays

The previously accepted gameplay, branding and terminal animations are unchanged. Frontier's automation policy remains an unresolved public-distribution consideration. PR #43 stays a draft; nothing is merged, released or deployed.

### Targeting sequence and timings

- **Sequence.** Enter is no longer pressed. After Ctrl+V and the paste-to-result-selection delay, the resolved UI Panel Down highlights the first search result and the resolved UI Panel Select chooses it; the search result delay follows (it is not combined with the delay after UI Select). The rest is unchanged: camera yaw, UI Panel Right, seven UI Panel Down, UI Panel Select, verification of the plotted destination from the game's NavRoute, then Galaxy Map Close. There are no retries and no flight controls, and the 5 s Auto-target cooldown stays.
- **Bindings.** Enter is no longer one of the keys the sequence types; UI Panel Down and UI Panel Select come from the resolved bindings, as before.
- **Defaults and ranges** (Restore defaults and every profile without customised timings):

| Setting | Default (ms) | Range (ms) |
| --- | ---: | --- |
| Galaxy Map key hold | 50 | 10–250 |
| Ordinary key hold | 25 | 10–250 |
| Camera yaw hold | 50 | 10–250 |
| Map initialization delay | 100 | 10–5000 |
| Ordinary input delay | 40 | 20–2000 |
| Delay after UI Select | 100 | 10–5000 |
| Paste-to-result-selection delay | 1000 | 20–5000 |
| Search result delay | 100 | 10–10000 |
| Map opening timeout | 5000 | 1000–30000 |
| Route confirmation timeout | 8000 | 1000–30000 |
| Map closing timeout | 5000 | 1000–30000 |

- **Migration.** A stored `targeting-timings.json` without a schema version (15 December) is migrated at start-up, never refused as a whole:
  - a customised value within its new range is kept;
  - `beforeEnter` becomes the paste-to-result-selection delay;
  - `enterHold` is discarded;
  - a value still at the old default, missing or out of range takes the new default.

  The file is rewritten with `"version": 2`, and the log names the kept values.
- **Controls.** The hidden controls stay under Advanced, launcher owner only, while verbose logging is on.

### Spansh

- **One click.** Start from … / Finish at … accepts the nearest known system, updates the endpoint and submits at once. The request passes the new endpoint explicitly and keeps every other input: range (current or manual), planner, supercharge multiplier, constraints and the intended destination.
- **Both endpoints unknown.** They are accepted in turn: the start first, then the destination after the next reply.
- **No substitution.** Nothing is substituted without the press. A suggestion is discarded when the request, the endpoint or the commander changes.
- **Cooldown removed.** The planner's one-minute spacing is gone. Its submissions and polls use their own budget (`spansh-planner`) without local spacing, so a route lookup or a poll no longer holds back the next calculation.
- **Safeguards kept.**
  - One calculation at a time.
  - Reuse of an identical request.
  - Cancellation.
  - Spansh's HTTP 429 `Retry-After`, in memory and durable across restarts.
- **Nearest-system lookups.**
  - They keep their own budget. Their spacing is now 2 s (was 10 s), and a lookup within it waits its turn instead of being refused, so the second unknown endpoint is not blocked.
  - A 429 on this endpoint is now recorded for every Spansh budget.
  - The audit of `AuthorizeRead` found no other equivalent restriction: route lookups keep their one-minute budget, and astronomy keeps its 6 s budget.

### Itinerary notice

The permanent "No auto-targeting. Copies use the gaming PC native clipboard. Fuel/range safety remains unknown." notice is removed, and nothing replaces it. It had also surfaced as the status line after route actions. Temporary errors and the Auto-target tooltip remain.

### Insufficient fuel for a full jump

- **Condition.**
  - The host evaluates, from live evidence only, whether the main tank holds less fuel than the fitted drive's maximum fuel per jump. It uses the same calculation as the current jump range (`rangeEvidence`, `fsdrange.Current`) with the current cargo.
  - It is not a percentage of the tank, and not a comparison with the reported maximum range.
  - The range with sufficient fuel is that ship and cargo with exactly the maximum fuel per jump. Neutron and synthesis supercharges are not included.
  - Missing, stale or replayed telemetry, the SRV, fighters, on foot, taxis and multicrew make it unavailable, never zero.
- **Lifecycle.**
  - A host watcher evaluates it whether or not a display is open: within a second of a new game Status or session, and at least every ten seconds.
  - Each occurrence has an identifier. It stays while the condition lasts, so Status updates only refresh the values.
  - Refuelling clears it. Low fuel again starts a new occurrence.
  - A ship, commander or session change starts afresh. A telemetry loss suppresses it without re-arming it.
  - A display that connects later receives the current state.
- **Overlay** (prototype `eridion-display-notifications-concept.html`, terminal colours):
  - INSUFFICIENT FUEL, with the available jump range and the range with sufficient fuel side by side.
  - A bar showing the ratio of the two ranges (not the tank capacity).
  - Main tank and the fuel required for a full jump, in tonnes.
  - "Refuel to restore full jump capability." and Dismiss.
- **Placement.**
  - The overlay covers only the page content; the header and its navigation stay usable.
  - LandingPad has priority: the warning waits while the assigned pad is shown, and while Settings is open.
  - A dismissal is kept per display for that occurrence, also across reloads. It is advisory only.

### Terminal Notifications and the Notifications button

- **Settings page.** Terminal Settings has a Notifications page with the only notification type, "Insufficient fuel for a full jump" (on by default, per display). Further types add a row to `NOTIFICATION_TYPES`.
- **Status bar button.**
  - The Notifications button is back as this display's master switch. Off shows no warning; on (or switching the type on) evaluates the current state again.
  - COVAS audio stays out of the status bar, and there is no audio.
- **Retired notification stream.** The original stream (arrival, departure, scans, docking, trade and mission toasts) stays retired. Its block is removed from the staged `lib/socket.js`, and its old saved setting is no longer read. The audit found no other path that raises it.
- **Scope.** The launcher shows none of this.

### Visible tabs

- **Controls.** Terminal Settings › Theme, directly beneath the colour and contrast controls: one checkbox per primary tab, from the primary navigation's own registry (`NAV_BUTTONS`, now exported; no second list).
- **Defaults and guards.** Every tab is visible by default and changes apply at once. The last visible tab cannot be hidden, and Show all restores every tab. Removed tabs (Controls) never return.
- **Layout.** Hidden tabs take no space; the others keep their order and share the width. With four tabs or fewer, narrow touch displays show full names.
- **Navigation rules.**
  - The number keys and arrows count visible tabs only.
  - Hiding the current tab opens the first visible tab.
  - A page reached in a hidden section returns to the page shown before.
  - Automatic exploration switching and the Galaxy Map during FSD (with its restoration) never open a hidden section; the display stays where it is.
  - Remembered subpages and the start page respect visibility.
- **Scope.** Hiding is presentation only; the host is unaffected.

### Per-display preferences

- **What is kept per display.** Theme colours and contrast, visible tabs, the notification switches and dismissals, the LandingPad switch, automatic exploration switching with the Galaxy Map during FSD and its restoration, the last page and each tab's remembered subpage.
- **Persistence.** All of these survive refresh, browser close, host or ERIDION restarts, and reconnects. *Correction, 24 December: this was not true for ERIDION's own windows, which lost them at every restart until [G5D](g5d-audit-remediation.md). It was true for paired displays.*
- **Identity.**
  - Windows of one origin share localStorage, so each display has a stable identity and its own namespace (`lib/g4j-display-prefs.js`).
  - An explicit `?display=<name>` gives a fixed identity. Otherwise a window takes the lowest display slot no other open window holds; it keeps the slot across reloads and announces it with a heartbeat. A closed window's slot becomes free, so reopened windows get their preferences back.
  - Corrected on 17 December (below): named displays now survive navigation, and duplicated tabs no longer share a slot.
- **Migration and recovery.**
  - The first use of a display copies the preferences saved before (`color-settings`, `daedalus-socket-options`, the LandingPad switch, remembered subpages); the retired notification setting is not carried over.
  - Damaged preferences recover field by field to their defaults.
- **Start page.**
  - A display opened at the root starts on its last page.
  - A freshly opened desktop terminal window, which starts on Route, returns to it as well.
- **Theme sync.** It stays an explicit action (Sync theme settings), separate from tab visibility and notifications.
- **What stays on the host.** Credentials, publication consent, game input permission and every other security-sensitive setting.

### Tests

- **Go.**
  - Exact defaults, ranges and migration, and Down and Select replacing Enter (input order, holds, delays, destination verification).
  - Planner without local cooldown; 429 backoff (in memory, durable, and from nearest-system lookups); immediate recalculation; both endpoints unknown.
  - No itinerary notice.
  - Fuel condition with and without cargo; missing telemetry and other vehicles; occurrence lifecycle.
  - A live host with main, paired and reconnecting displays, refuel, re-arm, SRV and a ship change.
- **Node.**
  - Display identity for two windows, reload, browser close and stale slots.
  - Named displays, migration and recovery.
  - Flight switching with hidden sections.
- **Browser** (`g4j-display-visual.cjs`).
  - The fuel warning with host values, LandingPad priority, dismiss across reloads, refuel and re-arm, SRV, the master switch and the Notifications page.
  - Two independent displays, Visible tabs layout, keyboard navigation, hiding the active tab, the last-tab guard, Show all and narrow touch.
  - Persistence after reopening both windows, and recovery of damaged preferences.
- **Changed assertions.** The g4f planner suite no longer waits 61 s and accepts the suggestion with one press, also for both endpoints unknown. The LandingPad and presentation suites expect the Notifications button.

### Physical acceptance additions

1. **Targeting.** Route to next stop with the new defaults: after the paste, UI Panel Down and UI Panel Select pick the first result.
2. **Spansh.** With an unknown start or destination, one press of Start from / Finish at recalculates at once.
3. **Fuel warning.** Burn fuel below one jump's requirement: the warning shows once, can be dismissed, clears on refuel and returns when low again.
4. **Displays.** Two displays with different visible tabs and notification settings keep them after closing and reopening ERIDION.

## Review corrections of 17 December: live Ship Status range and stable display identity

The targeting sequence, timing defaults, Spansh recalculation, notification design, LandingPad and terminal animations are unchanged.

### Live Ship Status range

- **Cause.** Ship › Status set the fuel level from each raw Status broadcast and kept the current jump range and cargo of its last full read. In the synthetic fuel-warning run it showed 67.66 LY (the range with an earlier full tank) beside 1.8 t of fuel.
- **Correction.**
  - The host evaluates fuel, reservoir, Status cargo and the current jump range from one parity view. This is the same evaluation as the insufficient-fuel warning and the same calculation as `getShipStatus` and Spansh (`currentJumpRange`); no range is computed in the terminal.
  - Displays read it with `getGoShipTelemetry` and receive `goShipTelemetryChanged` only when a value changes. A high-frequency Status therefore no longer costs every display a full ship read.
  - The watcher re-evaluates within 250 ms of a new Status, journal event (Loadout, modules, engineering, cargo) or session, and at least every ten seconds.
- **Page (`lib/g4j-live-ship.js`).**
  - The full read (modules, cargo inventory, statistics) is coalesced: one in flight and one following.
  - It is repeated when the ship, the session or the piloted vehicle changes. Reads started before a disconnect, such as a commander change, are discarded.
  - Missing evidence shows no range, with its reason, and never zero. The Nomad view is left as read. Only the pips still follow the raw Status.
- **Tests.**
  - A live-host Go test covers fuel consumption, scooping into and out of the fuel-limited condition, refuelling, cargo changes, an engineering change without a new Status, the SRV and a ship change. It checks that the telemetry pushed to a display equals `getShipStatus`, the fuel warning's available range and Spansh's current range.
  - The display suite checks the same on the page.

### Stable display identity

- **Named displays.**
  - `?display=<name>` is kept for the window (sessionStorage) and written back into the address after every navigation (manual, automatic, redirects). Reloads, internal navigation and a bookmark keep the named display.
  - Named displays are the deterministic way to give a particular screen its own settings. `?display=` (empty) returns the window to an automatic slot.
- **Automatic slots.**
  - Slots are numbered in the order windows are opened. They do not identify a physical screen, so windows reopened in another order exchange their settings.
  - A slot is held with a Web Lock for the page's lifetime; the heartbeat claim is only the hint used to choose a slot, and the fallback without Web Locks.
- **Audit.**
  - **Simultaneous creation and duplicated tabs.** A window waits up to 3 s for its slot's lock, so a reload keeps its slot while the previous document lets go. A window whose lock another window keeps longer moves to a free slot and reloads; a duplicated tab also gets its own window token.
  - **Background timer throttling.** The stale period is 90 s instead of 15 s, because a background tab may run timers only once a minute. Without Web Locks, the newer of two live claims yields.
  - **Expired heartbeats.** A closed or crashed window's slot is reused after the stale period; with Web Locks, as soon as the window is gone.
  - **Exhaustion.** When all 32 slots are taken, the window uses a temporary display kept only for that window, never another display's preferences.
  - **Repeated collisions.** After three moves a window stops moving and uses a temporary display.
- **Unchanged.** Existing preferences keep their keys.

### Physical acceptance additions

1. **Ship › Status.** Burn fuel, scoop and refuel: the fuel figure and Jump range change together and match the fuel warning and the Spansh planner's current range.
2. **Named display.** Open a display as `…/nav/route?display=bridge`, change its tabs, navigate and reload: it stays the named display. Reopen it from the same address.


## Final functional round of 19 December: bindings, fuel reserve, Ship Status, Community Goals, launcher, Galaxy Map, Route, diagnostics

Continues from `a86cc89`. Accepted behaviour is unchanged:

- targeting sequence, timings, cooldown and verification;
- Spansh recalculation and the unknown-endpoint fallback;
- current jump range and live Ship Status range;
- display configurations, preferences and visible tabs;
- the insufficient-fuel notification, LandingPad and publication.

All results are from automated tests with synthetic data and mocked transports; no physical acceptance is claimed.

### Spansh targeting bindings

- **Setup.** UI navigation (up, down, left, right) goes on the arrow keys. They go into a free slot, or a keyboard slot whose key no other Galaxy Map control uses. Camera translation, UI Select, controller and joystick slots stay.
- **Compatibility and conflicts.** Compatible configurations are ready without setup. An arrow used by another Galaxy Map control is reported by name.
- **Migration.** Runs only in an explicit setup. It returns ERIDION's earlier camera-translation changes only where they still match, keeps the original pre-ERIDION values, and never overwrites later player changes. Updating ERIDION edits no file.
- **Safeguards and launcher.** Authorization, the game-closed requirement, backups, atomic writes and Restore are unchanged. The visible Cancel active game action button is gone; the function remains.
- **Physical suite.** It now expects the arrow keys. The fixture names them.

### Fuel reserve notifications

- **Levels.** 25 % (warning colour) and 10 % (danger colour) of the fitted main tank, from main-tank fuel only. This is independent of the jump range. Missing telemetry is never zero.
- **Lifecycle.**
  - Separate occurrences, re-armed with 2 % hysteresis. Dismissing 25 % does not suppress 10 %.
  - One at a time: critical, then insufficient fuel, then 25 %. LandingPad stays on top.
- **Settings and display.** Three independent per-display notification types (the new ones default on), under the master switch. Layout as in the approved prototype.

### Ship Status

- Total mass and Fuel reservoir are gone without gaps.
- **Targeting mode** shows Analysis or Combat from a known Status (`hudInAnalysisMode`), and a dash when unknown.
- **Heading.** The ship's own name and identifier (same ship only); the model is the heading when there is no name. No "Unknown" placeholders.

### Community Goals

- **Cause.** Global goals were read only on Refresh. That press was refused at once when the startup profile read had used the shared one-minute Frontier budget.
- **Host reads.** The host now reads `/communitygoals` itself:
  - when the goals are older than 30 minutes;
  - only with Frontier read consent and a stored authorization;
  - at most once per 10 minutes after an attempt;
  - never during a wait Frontier asked for.
- **Refresh.** Waits up to 70 s for ERIDION's own spacing.
- **Deadlines.** `YYYY-MM-DD HH:MM:SS` deadlines are read as UTC; an unknown deadline is not shown as active.
- **Empty page.** It says "No active community goals" only after a fresh check; otherwise "not checked yet" or "out of date · last checked …".
- **Inara.** `getCommunityGoalsRecent` stays a reference read (documented as the possible fallback).
- **Endpoints.** No undocumented endpoint and no scraping.

### Launcher

- **Live Services.** No sentence while uploads wait for a game session.
- **One EDSM permission.** EDSM public reference's Read permission (per commander) now controls the system map's EDSM lookups; the separate switch is gone.
  - The one-time migration never widens a permission. Read stays on only where the map switch was also on, and EDSM public reference says so once.
  - Budgets were already shared. The startup round, Test all and diagnostics check EDSM once.
- **Status dots.** They follow the host's service round:
  - green: verified in this run;
  - amber: checking, deferred, rate limited or waiting;
  - red: unavailable, sign-in or account details missing, or failed;
  - grey: disabled.

  The tooltip gives the state, reason and time. Opening the panel starts no check.
- **Spansh.** The expanded Spansh settings show the system information cache as "used / limit · systems", with limits of 1, 5, 20 GB or Unlimited. The journal database is not shown as its usage.

### Galaxy Map

- **Switches.** Two: Enable Galaxy Map, and Enable detailed local atlas. The detailed local atlas is greyed out and inactive while the map is off.
- **Removed launcher rules.** Show Map During FSD, Return, Open local dashboard and the LAN or paired-display rules are gone from the launcher. Their stored values stay in the profile and reach no display in the desktop build; this includes the experimental terminal, which keeps them only in a build without the canonical terminal.
- **Map off.** Every terminal:
  - hides the Galaxy Map subpage and leaves it;
  - never opens it automatically;
  - greys out Show Map During FSD and Return After Jump (their values are kept).

  The host also stops every map download and check. The launcher then offers to delete the downloaded map data, naming the Galaxy atlas and the Spatial atlas parts. Cancel keeps it; other data is never touched.
- **Galaxy atlas.**
  - Installed without a separate step while the map is on (desktop build only; tests and fixtures never install).
  - Check for updates only checks; Update now installs a newer verified atlas.
  - The second enable switch, Clear, Restore previous, Clear unused tiles and technical details are gone from the launcher.
  - High-resolution tiles follow the detailed local atlas. They are bounded by the 128 MiB working-set target and its fixed maximum, and fetched only for the visible area; the launcher says so while the target is exceeded.
- **Spatial atlas.**
  - Index, metadata and the 350 LY Bubble install automatically; regional data downloads on demand.
  - Regional cache limit: 64 MiB (default), 128, 256 or 512 MiB, or 1 GiB.
  - A check is separate from Update now.
  - The old network-blocking Offline mode becomes the metered pause, without a download.
- **Offline mode (new).** Confirmed with the signed `assets_total_bytes` and a free-space check (download plus 10 % plus 256 MiB). It downloads every index and block of the installed release into a separate permanent store.
  - Two requests at a time, with the shared spacing and retries with backoff.
  - Progress, Cancel and Resume.
  - Every file is verified against its signed hash, and a damaged file is fetched again.
  - Activated only when complete; afterwards no regional request is made.
  - A new release downloads only new files. Indexes are read one root at a time.
- **Deletion and security.** Turning offline mode off asks whether to delete its files. Signature verification, pinned hosts, path checks and redirect rules are unchanged.

### Verified map storage and download requirements (production, 20 December)

Spatial release `6f40e0f6b974821ec9bd7a32` (pointer issued 2 December, valid to 2 February), signed metadata only:

| Item | Size |
| --- | --- |
| Spatial manifest (index of 38,346 roots; hash matches) | 4,590,089 bytes |
| Root indexes | 8,009,940 bytes |
| 350 LY Bubble (248,265 systems) | 3,145,059 bytes |
| Blocks | 50,314 |
| `assets_total_bytes` (full offline download as published) | 711,101,231 bytes (678.2 MiB) |
| Free space checked before offline mode | download + 10 % + 256 MiB (≈ 1.0 GiB from empty) |

- **Requests.** About 88,660 requests from empty, limited by ERIDION's spacing.
- **Bubble.** Whether `assets_total_bytes` includes the Bubble is not stated by the protocol; it is presented as the full download.
- **Galaxy atlas.** The size comes from the signed index at install time; the overview was about 13.9 MiB.
- **CI.** Tests use only the bounded synthetic signed fixture (four roots, four blocks).

### Route

- **Cause.** Navigation › Route placed its stop list at fixed offsets (top 11rem, left 5rem, bottom 4.5rem). ERIDION's planned-route header, wrapped long names, narrow screens and zoom made the header taller, so the list covered it.
- **Correction.** The list and summary now follow the measured header separator, content edges and summary. With too little height, they return to the page flow.
- **Test.** The display suite checks four routes (1, 2, 12 and 40 stops; names of 13–72 characters) at six sizes, including a phone and a 420 px-high window. It keeps `route-before` (the old offsets reproduced) and `route-after` images.

### Diagnostics

- **Export contents.** The sanitized export adds:
  - game version, journal and Status handling with live event types, and session;
  - ship type and tank capacity, telemetry, and the fuel notifications;
  - targeting setup state;
  - map switches, both atlases, offline state and downloads;
  - the system cache;
  - the service round as shown, and the Community Goals state;
  - the latest Trade, Mining and Missions request errors.
- **Value kinds.** Every value is either a real value (zero included) or marked as missing, unavailable, failed, sign-in needed or stale. Lists are bounded.
- **Redaction.** It now also removes key=value credentials in free text and the account name in home-directory paths. The regression test found the first case.
- **Privacy.** No commander, ship name, identifier, path or preset name is exported. The export is owner-only and nothing is uploaded.

### Decisions made without explicit guidance

1. **EDSM migration.** Both permissions end off where only one was on; the launcher says so once. Enabling Read restores both.
2. **Detail tiles.** The removed high-resolution option now follows the detailed local atlas, which defaults on (previously opt-in).
3. **Initial installs.** They respect the metered pause. Update now works as the first install too.
4. **Cache limit choices.** Regional cache choices follow the written specification (up to 1 GiB). The prototype also showed 4 GiB.
5. **Offline file handling.** Turning offline mode off keeps the files unless deletion is confirmed. Kept files are still used while they match the installed release.
6. **Community Goals source.** The source stays Frontier. Inara is documented, not wired.
7. **Hidden FSD rules.** In the desktop build, hidden launcher FSD rules reach no display, also not the experimental terminal.

### Tests changed by mandate (noted in place)

- **Visual suites.**
  - g4d: Community Goals empty-state wording.
  - g2e: EDSM switch now Read.
  - g2h: EDSM Read expected checked in the community fixture.
  - g2o and g2p: Galaxy Map launcher; atlas detail default.
  - g4i physical: arrow keys.
- **Go tests.**
  - G3D renderer independence.
  - G4I experimental policy.
  - Diagnostics queue: no separate community check.
  - Deferred EDSM check: edsm-reference, a cached commander, the fake clock advanced between runs.
  - Route and enrichment fixtures: seed the merged permission.
- **JS tests.** Launcher `providerHealth` was replaced by the service round; the Galaxy atlas heading follows the prototype.

### Carried forward

- **Frontier's automation policy** for desktop CAPI clients (the embedded public client identifier) remains an unresolved public-distribution consideration.
- **Earlier review findings** in this handoff and on PR #43 remain as stated there.
- **Scope.** Trade, Mining and Missions were not expanded.
- **Manual workload probe.** `scripts/testing/g4i-workload-probe.cjs` still seeds only the old map switch, so its EDSM lookups stay off after the merge.

### Physical acceptance additions

1. **Targeting.** Set up with a preset that used the old camera-key setup: the camera keys return, UI navigation is on the arrows, and Route to next stop works. Set up again: nothing changes. Restore gives the original file.
2. **Fuel reserve.** Burn below 25 % and 10 %: one notification at a time, in the right colour. Dismissing 25 % still shows 10 %; refuelling above 27 % re-arms.
3. **Ship Status.** Toggle the HUD mode: Targeting mode follows. A named and an unnamed ship show the correct heading.
4. **Community Goals.** With Frontier connected, the page lists the active goals within a minute of starting, without Refresh.
5. **Launcher.**
   - EDSM public reference Read turns the system map's EDSM data on and off.
   - The dots match the service round tooltip.
   - The Spansh cache shows its usage and limit.
6. **Galaxy Map.**
   - Turn it off: the subpage disappears on every display, nothing downloads, and the deletion offer names the sizes.
   - Turn it on: both atlases install by themselves.
   - Offline mode: confirm, cancel, resume, finish; then no regional download.
7. **Route.** Plot a long route with long names on a phone and a desktop display: the list never covers the header.
8. **Diagnostics.** Export: the context is present, and no commander or ship name, key or user path appears.

## Review corrections of 21 December: offline atlas, service status and EDSM consent

Continues from `c8a9044`. The accepted gameplay behaviour and the approved designs are unchanged. All results come from automated tests with synthetic data and mocked transports.

### Offline atlas

- **Atomic updates.**
  - While a complete offline release is active, a newer release becomes *pending*. Its metadata, Bubble, indexes and blocks are stored beside the active files; the store is content-addressed, and nothing of the active release is removed.
  - One state save switches the installed release, the Bubble and the offline release together, and only after every file has been verified.
  - A failed, cancelled or interrupted update, or a restart, keeps the previous release complete and active, with no regional requests. The update resumes from the files already stored. Turning offline mode off drops the pending update.
- **Storage requirement.**
  - The requirement counts only the target release's own stored files. Indexes are hash-verified when planning. Blocks count by exact size, since only verified bytes are ever written to the store, and the installer re-hashes each block before relying on it.
  - Blocks of indexes not stored yet count as needed: the signed total minus everything known.
  - The requirement adds one 4 KiB allocation unit per new file, two files in staging and a margin (10 % plus 256 MiB). Nothing is assumed freed before the switch.
  - It is checked on start, resume and update, and every 256 roots during the download.
- **Missing files.**
  - A missing, truncated or damaged file of the active release ends its completion when it is read.
  - After a restart, a presence check of every index and block (by size) finds deleted or truncated files.
  - The owner's offline authorization repairs them; during the metered pause the repair waits.
- **Downloads.**
  - Every spatial request (regional cache, installs, Bubble, offline) honours Retry-After and a service-wide wait. The defaults are 60 s for 429 and 30 s for 503, capped at one hour; nothing is sent while the wait lasts.
  - The offline installer waits out up to 15 minutes. A longer wait stops it, and it continues afterwards by itself.
  - Two requests at a time with ERIDION's 50 ms spacing; cancellation stops it before the next request.
- **Duration.**
  - The nominal estimate is 12 requests and 4 MiB per second. For the production release (88,660 files, 711,101,231 bytes) that is about 2 hours 6 minutes.
  - The hard floor is 74 minutes, set by the 20 requests per second the spacing allows.
  - While running, the estimate uses the measured rate. The confirmation shows the estimate and the file count.
- **Future option (not done).** A consolidated distribution package (for example per-region archives, or one signed archive with a manifest of member hashes) would replace the roughly 88,660 requests with a few hundred. That needs a publisher change and is left for a later round.

### Service status

- The service round now shows the newest verified outcome of this run, whether from a gameplay request or a check. Checks record their outcome too, so a check is never overruled by an older request.
- **States:**
  - success → online;
  - 401 or 403, a rejected key, or a refused Frontier refresh (400 on the token endpoint) → sign-in needed;
  - a profile of another commander → account details missing;
  - 429 → rate limited;
  - other failures → unavailable.
- The system map's EDSM lookups count for EDSM public reference.

### EDSM consent

- **Gate.** The map lookups check EDSM public reference's Read permission of the active commander twice: when a lookup is admitted, and again just before every request (before taking the budget slot and before sending). The check is against a consent key that changes with every permission change, commander change and failed save.
- **Stale lookups.** A queued or in-flight lookup from an earlier consent never sends a request, independent of when the change notification arrives.
- **Change notification.** The notification drops queued lookups and turns the map flag, so the periodic follow-up is no longer what keeps lookups safe.
- **Failed saves.** A permission whose saving fails is not in force: the provider is disabled in memory.

### Tests

- **Offline atlas.**
  - A second release with a genuinely changed root (new index, new block, two systems instead of one).
  - A failed and an interrupted update keep the previous release offline and switch only when complete.
  - An update without space, and a cancelled update.
  - Files deleted or truncated while closed (including during the metered pause) and while running.
  - The storage plan, including an unrelated file in the store.
  - Retry-After, peak concurrency of two, and cancellation.
  - The production estimate.
- **Service status:** 401, 503 and 200 gameplay reads after the startup round, without a manual test; outcome classes.
- **EDSM consent:** withdrawal, commander change and save failure during a lookup, using a real provider manager.

### Tests changed by mandate (noted in place)

- The offline failure fixture uses HTTP 500, because 503 is now a requested wait.
- Tests that enabled the lookups without the permission grant it as the owner would.
- The round timings expect the deferred EDSM check, because the lookups now turn on at once.
- The deferred check test waits for the check's own request.
- The consent-change test withdraws the permission instead of switching the map flag.

## Review corrections of 22 December: offline atlas controls and confirmation

Continues from `1c56b1e`. The atomic installation, signed asset verification, permissions, offline availability and rate-limit handling are unchanged.

- **Pending update controls.**
  - The launcher distinguishes the first installation from a pending update.
  - A pending update has its own Cancel update and Resume update buttons. Cancel pauses it (persisted across restarts) while the installed offline atlas stays complete and in use, with offline mode on. Resume continues it.
  - The first installation keeps its accepted controls: Cancel download turns offline mode off, Resume download continues.
- **Confirmation bound to the target.**
  - `startGoSpatialOffline` carries the release it confirms (`release`), that release's signed `assets_total_bytes` (`bytes`) and the download size shown (`needed`).
  - The host refuses another target, another signed total or a larger download than confirmed. It plans again for the current target, and the owner confirms the new values.
  - A pending update is always checked against its own signed total, never the installed release's.
- **Confirmation readiness.**
  - Status reports the target release, its signed total and whether its storage plan is ready.
  - Offline mode and Resume are enabled only then, and the launcher shows no zero or fallback figures (the fallback requirement helper is removed).
  - A plan for a previous target is never shown or used.
- **Tests.**
  - An update whose signed total differs from the installed release, through the owner's spatial RPC: pause, restart, stale confirmations (old release, old total, smaller download, missing release), resume and switch. An atlas-level counterpart covers the same steps.
  - The launcher's confirmation and control helpers are tested too.
  - `internal/atlas/atlastest` builds the bounded signed fixture releases for tests outside the atlas package, and `atlas.NewSpatialWith` constructs a manager with a test transport and key.
- **Changed by mandate (noted in place).**
  - The launcher test of the removed fallback requirement.
  - The G2F test now uses the fixture's own EDSM client instead of replacing the started server's manager, which raced with consent notifications under the race detector.

## Clean installation acceptance blockers (21 December)

Continues from `2888e2e`. A physical test with a partly reset AppData profile (diagnostics of 21 December, 19:26) found three blockers. All results below come from automated tests with synthetic journals, synthetic adapters and mocked transports. No real credentials, authenticated provider requests or uploads were used.

### First-run setup

- **The screen.**
  - The launcher shows a setup screen in its own panel style until the host records a completed setup in `setup.json`.
  - It confirms the detected journal folder (or lets the owner choose one) and the commander. Commander choice uses the existing Commander profiles control.
  - It lists all ten external services with a short purpose and what each is allowed now.
- **Service permissions.**
  - Each service is set up with the same controls as External Services: separate Read and Write, the API key for EDSM and Inara, Frontier sign-in, and upload categories.
  - A service left alone stays off. Services wait until the commander is confirmed, because permissions belong to the commander.
- **Finishing.**
  - Finish needs the journal folder and the commander confirmed. If neither was found yet, for example before the first game session, Finish is available and the choice is made later in the launcher.
  - Finishing records the setup. The host then checks only the services the owner allowed; services left off send nothing.
  - The usual launcher follows and stays after a restart.
- **Upgrades and partial resets.**
  - `setup.json` holds only the completion. The journal folder, commander choice and permissions stay in their own files.
  - An upgraded profile, a partly reset one, or one with a damaged record shows the setup with its existing settings unchanged ("existing" profile), and the setup turns nothing on by itself.
  - A damaged record is reported and replaced only when the owner finishes again.
- **Host interface.** Two launcher-only RPCs: `getGoSetup` and `completeGoSetup` (`journalConfirmed`, `commanderConfirmed`; unknown fields refused).
- **Test fixtures.** The synthetic visual and performance hosts start as set-up profiles (`webapp.RecordFixtureSetup`), so the existing launcher suites are unchanged. `--first-run` starts the visual fixture without the record.

### Upload permission while the game is closed

- **Cause.** `Configure` compared the selected account with the live commander, which `Shutdown` clears, so allowing Write reported a false account mismatch.
- **Fix.**
  - Upload consent is stored for the verified selected commander (`consentIdentityLocked`), also while the game is closed.
  - A running game with another commander is still refused.
  - Upload admission and the shared game session still require the matching live commander. Nothing is shared automatically, and journal history is never sent.
- **Clock check for Write-only setups.**
  - The clock comparison before sharing ran the first uploading service's read test. Write-only consent refuses that test, so a setup with only EDAstro or EDSM uploads could never be shared.
  - EDDN and EDSM now use their bodiless or documented addresses (EDSM's discard list), and Read-enabled services use their own test.
  - Otherwise a Write-only EDAstro or Inara is asked for its upload address without a body. The API reference records these requests as ERIDION decisions, not provider contracts.

### LAN interface selection

- **Cause.** The launcher preselected the first private address, which was the Hyper-V `vEthernet (Default Switch)` (172.28.64.1) instead of Wi-Fi (192.168.1.203).
- **Enumeration (`internal/lannet`).**
  - Windows adapters are read with `GetAdaptersAddresses`: friendly name, description, type, state and default gateway. Linux uses `/proc/net/route` and sysfs.
  - Link-local and public addresses are left out.
  - Ranking puts physical adapters with the default gateway first, then other physical, VPN and virtual adapters (Hyper-V, WSL, Docker, VMware, VirtualBox, Bluetooth, tunnels).
  - Only a physical adapter with the default gateway is recommended and preselected. With none, nothing is preselected.
- **Choice.**
  - The launcher lists adapters as "name — address (kind, default gateway, recommended)", warns when a virtual or VPN adapter is chosen, and offers Refresh network adapters.
  - The choice is saved by friendly name (`lan-remote.json`, optional `interface`) and follows a DHCP address change with a notice.
  - A missing adapter is reported and the server stays off.
  - An address saved by an earlier version on a virtual adapter is not restarted. The recommended adapter is preselected with an explanation, and the owner enables it explicitly.
- **Binding.**
  - The listener still binds only the chosen private address, and only peers in its subnet are served. It never binds all interfaces.
  - The launcher shows the adapter, address, port and subnet it listens on, plus firewall and same-network advice.
  - Bind failures give actionable messages: port in use, address no longer assigned, or a port reserved by Hyper-V/WSL (with the `netsh … excludedportrange` hint).

### Diagnostics

The prerelease report adds the following:

- the first-run setup state (completed, when, new or existing profile, confirmations);
- the publication identity:
  - matching;
  - no live commander (game closed);
  - genuine mismatch;
  - no selected commander;
- the last refused upload permission and its reason;
- the LAN display server: the listening adapter, address, port and subnet, or the saved choice, plus the last bind error, the notice and the ranked adapters;
- the Status.json clock.

On the Status.json clock: the clock difference is now measured against the file's write time on this PC. A Status.json written more than two minutes ago is reported as stale (the game is not running) and never as a clock difference. The physical log's "clock differs … -436284" came from a five-day-old file.

### Tests

- **First-run setup.**
  - Host: a partly reset profile keeps its commander choice, and nothing is allowed by the setup. Only allowed services are checked, and only their host is contacted. The setup survives a restart, and a damaged record asks for review. A new profile is reported as new.
  - Launcher: services, purposes and existing permissions; confirmations and finishing without enabling anything; gating of the usual launcher.
  - Browser (CI, `g4i-first-run-visual.cjs`): a new profile at 1366 and 480 px wide, no horizontal scrolling, no external request, finish and reload.
- **Upload permission.**
  - Clean profile, historical journal ending in Shutdown, then a new game session. All four recipients are allowed while the game is closed. Nothing is sent from history or from an unshared session.
  - Once the owner shares the session, EDDN, EDSM, Inara and EDAstro receive uploads. Another commander in game is refused.
  - The same is tested through the host with a real journal. The Write-only clock check is tested for EDAstro, EDSM and EDDN.
- **LAN.**
  - The gaming PC's adapters: Wi-Fi is recommended over Hyper-V, and Bluetooth link-local is left out.
  - Wired before Wi-Fi; VPN, VMware, VirtualBox, WSL and Docker are never chosen.
  - Only a Hyper-V external switch: listed, but not chosen automatically.
  - Address change, missing adapter, legacy virtual address, and two addresses on one adapter.
  - Bind advice for the Windows and Linux error forms.
  - Through the owner API: preselection, missing adapter, moved address, port in use, binding only the chosen address (loopback refused), and the saved name. Restart follows the adapter, reports a missing one, and does not restart a legacy virtual address.
  - The launcher's labels, preselection, refresh, bind error and bound address.
- **Diagnostics.** Stale versus running Status clocks; the new report sections; the LAN lines before and after binding.

### Found by CI in this round

- **Startup round deferral.** `TestStartupServiceRoundTimings` failed under the race detector. It fails the same way on `2888e2e`, so the fault predates this round.
  - The round deferred the EDSM checks only after the system map had followed EDSM public reference's Read permission, and that follow-up is asynchronous. A round started just after consent therefore checked EDSM at once.
  - The permission itself now decides. The test is unchanged and passes in repeated race runs.

### Tests changed by mandate (noted in place)

- The diagnostics export test also requires the new sections.

### Physical checks for the maintainer

1. **Clean profile.**
   - Start with a new profile: the setup screen appears.
   - Confirm the journal folder and the commander. Allow EDSM Write with a key and one category while the game is closed: no mismatch.
   - Finish: only the allowed services are checked.
   - Start the game and share the session: uploads begin.
2. **Partial reset.** Delete only `setup.json`: the setup shows the existing permissions unchanged.
3. **LAN.**
   - Open Remote Display Server: Wi-Fi (192.168.1.203, default gateway, recommended) is preselected; vEthernet (Default Switch) is listed as virtual.
   - Enable it and open the shown address from the phone.
4. **Diagnostics.** With the game closed, export: Status.json clock says stale; publication identity says no live commander.

## First launch (22 December)

Continues from `9787eef`. The maintainer approved the concept and its specification, kept in [`docs/design/first-launch`](../design/first-launch/specification.md), with eight implementation points. This replaces the setup page of 21 December. All results come from automated tests with synthetic journals, installations and accounts and mocked transports. No real credentials, authenticated provider requests, uploads or map downloads were used.

### The pages

- `src/client/components/go-first-run.js` shows one page per question over the whole launcher window. `css/panels/go-first-launch.css` is the concept's own stylesheet, scoped to `.efl`; the prototype controls are left out.
- **Order:** checks, commander (only with several), portrait, services introduction, ten services, auto-routing, bindings, Galaxy Map, summary.
- **Emblem.** Seven stars and the radiant eighth ignite in river order (450 ms, then every 150 ms). The route and both wings appear together after the last one (1.7 s). The geometry is the page loader's, unchanged. It plays once per start; with reduced motion the emblem is complete at once.
- **Choices are saved when the player continues from their page**, through the same requests as Settings. An unchanged page causes no request. API keys stay in the component's memory until the page is left.
- **The host refuses completion** until the installation and journals are verified, the import has finished, a commander is chosen and the Galaxy Map question is answered. "Your choices are saved" appears only after the host has recorded the setup.
- **Interruption.** `setup-progress.json` holds only the page's name. A restart runs the checks again and continues there with everything chosen so far.

### Checks

- **Installation (`internal/gameinstall`).** Steam libraries (Windows registry, Linux native, Flatpak and Snap; Proton uses the same library folder), Epic manifests, the Frontier launcher's registration and default folders. A folder counts only when a product's `EliteDangerous64.exe` is in it. The verified folder is kept in `game-installation.json` and also serves game input and key presets.
- **States stay apart:** checking, verified, not found, failed. An unreadable location or a search that runs out of time (30 s) is "Check failed", never "not found". Journals do not prove an installation.
- **Journals (`journal.VerifyDir`).** At least one file with the journal's name must start with the game's `Fileheader`. This also applies to the journal folder in Settings.
- **Folder dialog.** Native, through Wails (`Controller.ChooseFolder`); the host verifies the choice.

### Map downloads and metered connections

- **`internal/netcost`** reads the connection cost every 10 s: Windows' Network List Manager, and NetworkManager's `Metered` property on Linux. NetworkManager's own guesses count as its answer, because it reports ordinary Ethernet and Wi-Fi as "guessed no". Other systems report "unknown".
- **"Pause on metered connection"** now follows that reading. Before, it paused every download while it was on. A new pause stops running transfers; an unmetered connection continues them, including the full offline atlas and the daily startup check.
- **Unknown cost.** Downloads wait, and Settings › Galaxy Map says so and offers "Download when the connection type is unknown" (`mapsUnknownCost`, off by default). The override never covers a connection reported as metered.
- **Nothing is downloaded before the Galaxy Map answer.** Before, a new profile started its map downloads at the first start.

### Auto-routing

- **Exact preview.** `previewG4FTargeting` plans the setup and writes nothing; it names every slot with its old and new key. `setupG4FTargeting` accepts the preview's digest and writes only those changes; bindings that changed since are refused. Settings uses the same preview.
- **Game input permission** is a separate Off/Allow choice that names the other ship controls it enables.
- **Per route.** Setup only prepares auto-routing. Auto-target is still switched on by the player for each route.
- Without game input support (Linux) the page says so and offers only Continue.

### EDDN categories

Commodities, Shipyard and Outfitting **stay**. The review of 22 December said that ERIDION had no upload for them; that was wrong. `station.go` sends them from the game's market, shipyard and outfitting files, validated against EDDN's schemas. `TestEveryOfferedCategoryIsSent` now checks that every offered category has an adapter. They are off until chosen, as before (since the final polish round below: preselected on a new profile's page, and sent only after Continue).

### Deviations from the approved concept

- **Welcome page.** A third line, "Commander · Reading journals", appears only while the import is still running. "Check failed" has Check again and Locate game below the checks.
- **Summary.** The concept said "Your choices are saved" before Finish setup; that sentence moved to the closing page.
- **Auto-routing.** The lead adds "You turn it on for each route." The binding page lists the exact changes in place of the "UI navigation" row, and shows the game input permission once the bindings are ready.
- **Commander page.** Each card shows the commander's last system instead of "Verified local journal" when it is known.
- **Text in the concept's words, new pages:** the nine states of the maintainer's fifth point use the centered composition.

### Tests

- **Host.** Slow, failed and empty checks; locating the game by hand (cancel, wrong folder, right folder); journal folders judged by content; a missing commander; several commanders without a silent choice; interruption and resume with nothing granted; a partly reset and a damaged profile; no map data before the answer; every connection change and the override.
- **Atlases.** A running transfer stops on a metered connection and completes on an unmetered one; the startup check waits; the full offline atlas pauses and continues.
- **Bindings and sign-in.** The preview is exact and writes nothing; stale previews are refused; conflict, unreadable, running game and built-in presets; declined, failed, expired, forged and successful Frontier returns.
- **Launcher (`first-run-setup.test.js`).** Every page and branch, no request for a declined service, a refused key kept for correction and dropped with the page, one save per page.
- **Rendered (`g4i-first-run-visual.cjs`, CI, Windows and Linux).**
  - Every page at 1366 × 768 and 480 × 860 without sideways scrolling; keyboard focus and Enter; reduced motion.
  - The ignition is checked frame by frame (every 40 ms) and recorded in `boot-animation.webm`.
  - Eight pages are compared with the concept in both windows: 14 style properties and the size of 38 kinds of element. Differences fail the run.
  - The screenshots are in the canonical artifacts under `temp/g4i-first-run-visual/`.

Changed by mandate (noted in place): the tests of the 21 December setup page, the journal folder test that accepted an empty folder, and the map state test that expected the setting alone to pause.

### Limits

- Write permission alone cannot be checked with EDSM or Inara before the first upload: their account check is a read. The page then says "Credentials saved".
- ERIDION spaces its checks (one per minute for EDSM). A corrected key may therefore wait; the page says so and lets the player continue.
- A damaged history database is shown as "Check failed" on the welcome page. Its recovery tools are in the launcher's settings, which a first launch does not reach.
- A profile that completed the setup of 21 December is not asked again. Deleting `setup.json` shows the first launch with every setting kept.

## Final polish (22 December)

Continues from `c2860f6`, whose first launch, LAN pairing and secondary displays the maintainer accepted after a physical test; they are unchanged. All results come from automated tests with synthetic journals and accounts, mocked transports, and the real Windows program on a CI machine. No real credentials, provider requests or map downloads were used.

### Service defaults of a new profile

- **Proposals, not permissions.** On a genuinely new profile each service page starts with every supported Read, Write and category selected, and asks for the sign-in or key it needs. The host only names the services to propose (`getGoSetup`, `proposals`). Nothing is stored, allowed or contacted until the player continues from that page.
- **What counts as new.** The profile folder is looked at before anything else opens it. Any file from an earlier version, a partial reset or an unknown source makes it a used profile, and its services then start as they are stored, or off.
- **Answers are kept.** Continue and Skip first record that the player has answered (`setup-progress.json`, per commander, by hash), then store the choice. An answered service is never proposed to that commander again, also after an interruption. A setup interrupted in `c2860f6` or earlier proposes nothing.
- **Opting out.** Off is on every page. **Skip service**, beside the account form, passes a service without credentials and leaves it off. A refused key is removed with it.
- **Checking a key or signing in stores only Read**, which the check needs. Write is stored by Continue.
- **Unchanged.** Policy gates, the separate sharing of each game session, and the rule that journal history is never sent. Auto-routing and game input are not preselected. Inara's separate community-goals consent is not named on the page, so it is not proposed.

### Welcome animation and alignment

- **Why the emblem stood still.** In the maintainer's screenshot the ring, which normally turns every eight seconds, is exactly at its starting angle. That is how the page looks when Windows asks for reduced motion (Settings › Accessibility › Visual effects › **Animation effects** off; remote desktop sessions also do this). The complete emblem is then the approved behaviour. The native test shows both: animation effects on, the ignition plays; off, the emblem is complete at once. The diagnostic log now says which one happened (`launcher.display`), with the window's size and scale.
- **The start is no longer lost.** The animation used to begin when the page loaded, whether or not the window showed it. Now the page is held at its first frame until it is visible, has painted twice and 250 ms have passed.
- **Centring.** The page had more space below than above, a scrollbar on one side and a drawing whose centre lies above the middle of its area. The composition is now centred as a whole, with room for all three checks from the start. It keeps the concept's sizes from 768 px of height and shrinks in lower windows; only below about 480 px does it scroll.
- **The window itself.** It was placed before the screen's size was known. On a small display its title bar was above the edge of the screen. It is now centred once its size is set.

### No console window

- The Windows program is a GUI executable (`-H windowsgui`), and the media helper is started without a window.
- **Nothing is lost.** Failures, Wails' own warnings and errors, and web view problems go to `logs/eridion.log`. A crash's trace goes to `logs/crash.log`; the next start keeps it as `crash-previous.log` and names it in the log. A start that fails shows a message with the reason and the log folder, also when ERIDION is already running.
- **Command line.** `--build-info`, the smoke tests and the Frontier diagnostic print as before, redirected or in the terminal they are started from. The application itself does not attach to that terminal, so closing the terminal does not end it.

### Advanced

Settings › Advanced shows only the Verbose logging switch while it is off, and all diagnostic tools at once when it is on. A log that cannot be written is reported in both cases. Hiding changes no value and stops nothing.

### One folder in AppData

- **What was found.** `%APPDATA%\eridion-go` holds everything ERIDION stores: settings, history, credentials, paired displays, portraits, atlases and logs. `%APPDATA%\eridion-canonical.exe` is not ERIDION's own: WebView2 creates a folder named after the program when it is given none. It holds the window's cookies, local storage and caches.
- **Now** the browser data is in `eridion-go\webview2`. Nothing else moves, so no database, credential or atlas is touched or downloaded again. With `--data-dir` it is inside that folder, separate for each profile; before, all profiles shared one.
- **Migration (`internal/webviewdata`).** The browser's settings and storage are copied without its caches to a staging folder, compared with their sources, and renamed into place in one step. Once a window has loaded with the copy it is confirmed. The start after that removes the old folder, but only if it holds nothing but browser data and nothing in it has changed since. Existing data in the new place is never overwritten. An interrupted copy starts again; a failed one keeps using the old folder and tries again at the next start.
- Going back to an older version after the clean-up only recreates the old folder.

### Tests

- **Host.** Proposals on a new profile, none on used ones, per commander, after an interruption and after a completed setup; nothing allowed or contacted by them. Startup failure and crash trace in the log. The migration's whole life, each interruption, failure and retry, existing data, a changed old folder.
- **Launcher.** Preselected pages, opt-out, Skip without and after a refused key, resuming; the animation's start; Advanced with verbose logging off and on.
- **Rendered (Windows and Linux).** The first-launch suite declines a preselected new profile, measures the centring in seven window sizes, and still compares eight pages with the concept.
- **The real Windows program (`g4i-native-first-launch.cjs`).** The distributed executable is started as Explorer does and filmed from before its first window. The film shows when each star lights. A second build of the same source, tag `nativeprobe`, opens the web view's debugging port for the measurements; the distributed program has no such port. Also checked: the console, reduced motion, the migration over three starts. The films are in the Windows artifact under `temp/g4i-native-first-launch/`.

  | Display | Window content | First to last star | Offset of the composition |
  |---|---|---|---|
  | 1366 × 768, 100 % | 1168 × 627 | 1.1 s | 0 px |
  | 1920 × 1080, 100 % | 1424 × 771 | 1.1 s | 0 px |
  | 1920 × 1080, 125 % | 1346 × 728 | 1.0 s | 0.2 px |
  | 1920 × 1080, 150 % | 1090 × 584 | 1.0 s | 0 px |

  The machine offered no display larger than 1920 × 1080, so 175 % and 200 % were not tested there.

Changed by mandate (noted in place): suites that expected services off on a new profile, and suites that used the Advanced tools without verbose logging.

### Physical checks for the maintainer

1. Windows Settings › Accessibility › Visual effects › Animation effects **on**, then a first launch with a new `--data-dir`: the stars light one after another, then route and wings.
2. The usual start: no console window. A second start while ERIDION runs shows a message.
3. Start twice with the usual profile, then look in `%APPDATA%`: only `eridion-go` remains; settings, displays, portraits and maps are as before.
4. Settings › Advanced with verbose logging off and on.
