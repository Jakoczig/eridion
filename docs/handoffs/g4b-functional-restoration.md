# G4B functional restoration

Branch `go/g4b-functional-restoration`, based on `c044af2e828afe7d4db7139228587f99eedd4c9a`. Frontend `06a69635623c5bfacff51785a33fbb5f09948c9d`, backend ancestry `80f75b82e70c64736cf5ee8744ff110acce54f61`.

| Route | Compatibility and limits |
| --- | --- |
| `/exploration/route` | Original table receives scoped, provenance-checked hops and the witnessed current-system survey. The pinned fuel formula is reused for complete drive, mass, fuel and hop inputs, including matched Guardian boosters. Supercharge and incomplete fits omit a forecast. Route-wide external enrichment and biological valuations remain open. |
| `/exploration/system` | Original table receives live arrivals, survey and DSS observations. It reuses the pinned cartographic estimate where mass and applicable terraformability are witnessed, without discovery bonuses. |
| `/nav/map`, `/nav/list` | The actual legacy SystemMap layout algorithm runs in the original browser bundle. Go supplies scoped journal bodies and parents with exact decimal-string identifiers. Missing distances are tolerated. Remote station enrichment and full inspector detail remain gaps. |
| `/exploration/biologicals` | The adapter requires fresh, verified surface context and separates candidates from confirmed observations. The existing distance indicator accepts verified-cycle spacing from Go. The compatibility payload omits coordinates and exclusion overlays. Physical gameplay remains unverified. |
| `/eng/raw-materials`, `/eng/manufactured-materials`, `/eng/encoded-materials`, `/eng/xeno-materials` | Original data tables join the pinned catalogue against inventory from Go. Revision notifications refresh the inventory without forwarding raw journals. |
| `/eng/blueprints`, `/eng/engineers` | Original catalogue and grade/component contracts join observed materials, engineer progress and fitted engineering. The original page components remain in place. |
| `/eng/material-planner`, `/eng/wishlist` | Original planner, trader and wishlist logic now receives commander-scoped persisted state. Independent gameplay acceptance of the combined trader and planner workflow remains open. |
| `/ship/modules`, `/ship/status` | Previously adapted ship layout and inspector. Existing game-action controls require approved typed authority. |
| `/ship/cargo`, `/ship/inventory` | Scoped cargo and ship-locker reads reuse the original tables. The adapter excludes backpack location and raw mission identifiers. Full live refresh is unverified. |
| `/nav/route` | Existing verified route read. Original charge and arrival were exercised in the Exploration section. |
| `/exploration/inventory` | The original expandable inventory reads a bounded commander-scoped SQLite snapshot of scans and completed organics. Cartographic sale links mark witnessed sold observations. An ambiguous organic sale remains unconfirmed. Across all bodies, aggregate cartographic receipts are retained without inventing per-body prices. An explicitly confirmed organic receipt supplies the exact base-plus-bonus payout only when its matching line is unique. Death losses and incomplete chronology still limit inventory valuation. |
| `/mining/status`, `/mining/statistics`, `/mining/log` | Original panes receive scoped cargo, prospecting, refinement and limpet observations. The original default target and 10% classification applies to known prospect percentages. Mining slot attribution, live prices, and statistics requiring a complete lifetime of the mining session remain open. |
| `/mining/rings` | Reads scoped live and historical DSS hotspot counts matched to scanned ring names. Unmapped rings still use the original empty-slot wording. |
| `/missions/powerplay` | Reads the latest witnessed pledge, rank and absolute merit balance from SQLite without inheriting a previous power's rank. Nearby sources use the existing Spansh client, read consent and SQLite cache. Results require a verified current system and pledge. Distances, power and large-pad alternatives are filtered before delivery. |
| `/controls/keybinds` | Windows custom preset enumeration and XML parsing are read-only under the fixed ED Bindings directory. Built-in discovery uses the Windows Steam registry and Steam library files, with the original Steam/Epic fallbacks. Custom files take precedence. Physical game installs and controller button labels still need checking. |
| `/controls/log` | Original journal log panels render a 100-row commander-scoped projection with allowlisted event names and timestamps. Full raw-event inspection and device input capture remain outside this compatibility contract. |
| `/media/music` | The native Windows bridge uses the pinned original WinRT transport helper with fixed action enums, a deadline and bounded output. Physical main and paired playback, album art and visualizer parity remain open. |
| `/media/galnet` | Galnet list and reader use the fixed public Frontier feed with a short refresh cooldown and cached article retrieval. |
| `/media/video` | Removed from the canonical build and navigation with maintainer approval. |
| Root and section index routes | Original navigation source retained. The G3L launcher remains the owner-management entry point. |
| `/test`, `/test/codex`, `/test/status` | Inherited development routes, outside gameplay acceptance. |
| Sixteen Coming Soon routes | Inherited. See the decision register for each exact path. |

## Wishlist storage

The maintainer approved a shared SQLite wishlist for main and paired gameplay displays. Migration 8 adds a commander-keyed snapshot and revision, using the existing writer and pre-migration backup path. Reads bind the connection to the verified host commander. Writes check that binding again and match the expected revision. The first accepted write wins. A stale display reloads the committed snapshot before another edit. The original wishlist and planner still perform calculations in the browser.

The engineering pages hydrate from SQLite before exposing a ship key to the original wishlist code. The key is scoped to the commander and ship. The browser bridge keeps transient state only and never imports the old browser-local wishlist or ship registry. Any future import needs an explicit owner export and commander/ship match.

The original automatic-switch handlers now also receive allowlisted live hyperspace, arrival and body transitions. Historical transitions and events from a different commander are suppressed. Cancellation uses the original Status flags, including the surface-position indicator, without exposing coordinates.

## Verification boundary and performance

The preview is unsigned and uses disposable synthetic data. The journal pipeline, provider services, consent, account management, database writer and signed atlas remain the native Go services. Compatibility reads use authenticated gameplay scopes and the existing epoch guard. Surface coordinates stay outside the compatibility payload. Launcher management keeps its existing authority.

Windows Edge exercised an FSD charge and waited for Fixture Beta in the original route table, changed systems live, focused the original orbital body and blueprint rows, and observed Iron update from 20 to 22 after a journal append. The evidence bundle includes the screenshots and full browser result. End-to-end comparison against the original Node service remains open.

The updated synthetic Windows browser run additionally exercised charge cancellation, arrival, body approach and departure, a recorded BioScan organism, and adding and reloading a SQLite wishlist entry. The planner loaded that same entry and generated a material trade and a Felicity Farseer stop for Long Range FSD. Only a user edit can persist the derived wishlist, so initial React renders do not overwrite a saved plan. Direct service tests cover database reopen, commander switching and stale-edit rejection across displays. The route tests run the pinned original formulas against the same qualified input and check that unsupported cases omit values. The remaining limitations include live physical paired-device interaction, BioScan distance acceptance, and both unsupported fuel models and provider-enriched route valuation.

Equivalent end-to-end comparisons remain unavailable while full route enrichment and supported workflows differ. Earlier Next exports reported 131 kB of shared first-load JS for original v2.2.0, 284 kB for G3L and 180 kB for the preceding G4B build. These are build-size observations. They do not measure startup, idle CPU, memory or paired-display overhead.

## Final-batch boundaries

- The original route formula supports a flat Guardian booster correction. G4B now applies it only when the fitted enabled booster and the pinned catalogue range both resolve. Missing or ambiguous fits omit the forecast. The original neutron branch caps fuel and assumes a charge from the preceding star class alone. Leave that behavior out until G4C validates charge and injection evidence. Original estimates also assume opportunistic scooping and the accuracy of the pinned FSD table.
- The BioScan screen accepts authoritative snapshots without merging a prior organism's local completion back in. Synthetic body-switch and observation evidence is separate from physical sample spacing and payout acceptance. Predictions remain separate from confirmed results.
- The Windows music bridge reuses the pinned Windows Runtime helper. The maintainer approved removing Video, including its route, styles and navigation. Legacy DAEDALUS retains its original source.
- The maintainer authorized a stacked draft PR and CI. The native workflow includes the compatibility build, actual original React interaction fixture, native launcher/dashboard smoke and SHA-256 manifest for Windows and Linux.

### Remaining verification

- Verify the exact-head Go desktop workflow and legacy/security workflow on the stacked draft. The compatibility artifacts contain the unsigned binary, embedded build identity, checksums and synthetic evidence.
- Original v2.2.0 imports the shared synthetic journal, but the Ship Status RPC waits for EDSM through the Commander/System dependency. Blocking external sockets exercised the original retry path and made the earlier readiness probe time out. With a test-only EDSM HTTP 404 adapter, the unmodified original service imported 34 events and returned the fitted FSD, mining laser, shield generator and Asp Explorer. HTTP alone was ready around 302 ms in the diagnostic run. Full three-way process-tree, idle CPU, startup and paired overhead remain unmeasured. The candidate synthetic browser measured 79 ms from the DSS fixture append request to the hotspot appearing, 111 ms from navigation to the inventory group appearing, and 168 ms from the sale append request to the sold badge appearing. These are single-run observations, including the harness polling delay.
- Verify music playback, next/previous and pause from the paired browser against a disposable Windows media session. Separately test custom bindings with a local fixture and then the installed game.

## Physical acceptance

Use a disposable profile and authorized paired display. Check FSD cancellation and arrival, the same BioScan genus across body changes, the Log/Sample/Analyse sequence and spacing, paired wishlist reload and concurrent edits, and asteroid filtering on a live prospector result. Compare a conventional route and a witnessed enabled Guardian booster route against the original. Check expected unknown states for incomplete drives and supercharged hops.

## Outstanding closure batch

| Work | Implementation | Regression and acceptance |
| --- | --- | --- |
| Exploration allocation | `history/exploration_inventory.go` joins commander-scoped confirmations to receipt lines. Multiple claims, duplicate receipt lines and incomplete amounts remain unknown. System-level cartographic evidence remains separate from price allocation. | `TestLegacyOrganicReceiptAllocatesOnlyUnambiguousConfirmedLine` and the original inventory browser interaction. Validate bonuses and game sale chronology on a disposable profile. |
| Powerplay | `providers/powerplay.go`, `providers/read.go` and `webapp/legacy_powerplay.go` reuse consent, request cooldown and persistent cache. Lookup takes the live verified host system and current pledge. | `TestPowerplaySearchUsesConsentAndRejectsUnwitnessedResults` covers filter, consent and cache reuse. A public Sol reference returned HTTP 200 with 30 results (1,204,676 bytes). A filtered lookup confirmed the controlling-power field. The provider’s broader power list includes other powers in range and does not establish control. Physical paired-game acceptance remains pending. |
| Galnet | `providers/galnet.go` reads Frontier's fixed JSON feed. The original reader remains in place. Cached refreshes never carry account data. | `TestGalnetFixedPublicFeedAndRefreshCooldown` and the original reader browser interaction use synthetic transport. The public feed separately returned HTTP 200 and 24 article records. |
| Controls | `webapp/legacy_bindings.go` discovers installed/default presets, and `history/legacy_gameplay_log.go` supplies a scoped event list. | `TestLegacyBuiltInBindingsAndCustomOverride`, `TestLegacyGameplayLogKeepsOnlyScopedEvents` and original log browser interaction. Hosted keyboard/device input and raw journal inspector parity remain gaps. |
| Media | Existing Windows transport adapter remains available to authenticated main and paired displays within approved playback actions. | Native playback needs a physical Windows media session. Video is an approved removal. |

For the unsigned preview, use a new disposable directory with `--data-dir` and an explicit synthetic journal directory with `--journal-dir`. The operating-system launcher remains the point for pairing and provider consent.

### Media scope

Windows uses its existing WinRT transport. Music renders host metadata and progress in the original layout, with small JPEG/PNG thumbnails from the current session. Linux uses on-demand MPRIS requests to the sole identifiable player. Multiple players leave controls unavailable. Linux artwork paths and URLs are not fetched or forwarded.

Volume is disabled on both hosts. On Windows, WinRT supplies an application ID, while Core Audio supplies a process ID and can return a multi-process session. An executable-name match alone cannot safely identify the audio stream. Linux MPRIS exposes player volume, but this batch does not establish an independently verified player-to-audio-stream match. Neither backend writes mixer or master volume. [Core Audio session identity](https://learn.microsoft.com/en-us/windows/win32/api/audiopolicy/nf-audiopolicy-iaudiosessioncontrol2-getprocessid) · [MPRIS Player specification](https://specifications.freedesktop.org/mpris/latest/Player_Interface.html)
