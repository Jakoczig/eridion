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
| `/exploration/inventory` | The original expandable inventory reads a bounded commander-scoped SQLite snapshot of scans and completed organics. Cartographic sale links mark witnessed sold observations. An ambiguous organic sale remains unconfirmed. Aggregate sale receipts, death losses and organism reward allocation still need complete chronology and pricing rules. |
| `/mining/status`, `/mining/statistics`, `/mining/log` | Original panes receive scoped cargo, prospecting, refinement and limpet observations. The original default target and 10% classification applies to known prospect percentages. Mining slot attribution, live prices, and statistics requiring a complete lifetime of the mining session remain open. |
| `/mining/rings` | Reads scoped live and historical DSS hotspot counts matched to scanned ring names. Unmapped rings still use the original empty-slot wording. |
| `/missions/powerplay` | Reads the latest witnessed pledge, rank and absolute merit balance from SQLite without inheriting a previous power's rank. Nearby sources still need the Spansh search allowlist, consent, station matching and verification. |
| `/controls/keybinds` | Windows custom preset enumeration and XML parsing are read-only under the fixed ED Bindings directory. Built-in installation discovery and device button labels remain open. |
| `/controls/log` | Device input log remains open. No unscoped keyboard capture is added. |
| `/media/music` | The native Windows bridge uses the pinned original WinRT transport helper with fixed action enums, a deadline and bounded output. Physical main and paired playback, album art and visualizer parity remain open. |
| `/media/video`, `/media/galnet` | Video search, bounded acquisition/streaming and the Galnet feed remain unimplemented. Paired video download permission is recorded. |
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
- Unported route contracts remain listed above. The maintainer approved playback controls and downloads on paired displays. The Windows bridge now reuses the pinned Windows Runtime helper. The video pipeline uses yt-dlp and optionally FFmpeg, which the Go preview does not bundle. Acquisition and streaming still need bounded URLs, storage and command parameters. Raw key logs retain their existing privacy boundary. Exploration inventory separates proven sale evidence from unallocated or ambiguous receipts.
- Windows WSL reports no installed Linux distribution. Linux verification needs a native Linux host or runner with the repository workflow's GTK/WebKit libraries and display setup, followed by the native smoke and Linux race checks.

### Remaining verification

- The established workflow is `.github/workflows/go-desktop.yml`. No remote branch publication was authorized for this batch. On an authorized Linux runner install `build-essential pkg-config libgtk-4-dev libwebkitgtk-6.0-dev xvfb dbus-x11`, build the pinned compatibility assets on that runner, run `cd go && go test -race -count=1 -timeout=4m ./...`, then run the synthetic native companion smoke using `xvfb-run -a dbus-run-session`. The shipped build is Windows only.
- The original Node reference returned the Ship Modules HTML under the shared synthetic journal but did not return the fitted FSD in its status read. A delayed status probe timed out. That fails the module-workflow readiness comparison. Headed three-way process-tree, CPU, startup and paired overhead remain unmeasured. The candidate synthetic browser measured 79 ms from the DSS fixture append request to the hotspot appearing, 111 ms from navigation to the inventory group appearing, and 168 ms from the sale append request to the sold badge appearing. These are single-run observations, including the harness polling delay.
- Verify music playback, next/previous and pause from the paired browser against a disposable Windows media session. Separately test custom bindings with a local fixture and then the installed game. The preview has no approved yt-dlp/FFmpeg packaging, download manager or video streaming route.

## Physical acceptance

Use a disposable profile and authorized paired display. Check FSD cancellation and arrival, the same BioScan genus across body changes, the Log/Sample/Analyse sequence and spacing, paired wishlist reload and concurrent edits, and asteroid filtering on a live prospector result. Compare a conventional route and a witnessed enabled Guardian booster route against the original. Check expected unknown states for incomplete drives and supercharged hops.
