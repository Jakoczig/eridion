# G4A compatibility trial

**Decision: hold full Option B restoration.** The trial proves that the original Ship Modules interface can read Go projections and that the original FSD charge switch can receive a Go Status event. The destination pages, other workflows, and performance gates still need evidence.

- Trial branch `go/g4a-original-frontend-trial`
- [DAEDALUS v2.2.0 frontend](https://github.com/Varzeki/daedalus/tree/06a69635623c5bfacff51785a33fbb5f09948c9d), `06a69635623c5bfacff51785a33fbb5f09948c9d`
- [ERIDION G3L backend](https://github.com/Jakoczig/eridion/tree/80f75b82e70c64736cf5ee8744ff110acce54f61), `80f75b82e70c64736cf5ee8744ff110acce54f61`

## Contracts and files

| Contract | Mapping and limits |
| --- | --- |
| Original WebSocket transport | The build copies the exact original source into a disposable staging directory. Only its socket opener performs same-origin session exchange and selects WS or WSS. Original components, CSS, pages, navigation, and switch logic come from the pinned source. |
| `getShipStatus` | Scoped Go loadout, known status and catalogue values. The original inspector renders fitted engineering evidence. Ship names and identifiers, complete inventory and raw journal data are excluded from the adapter. |
| `getCmdrStatus`, `getPreferences` | Allowlisted flight flags and an empty legacy preferences object. Existing launcher authority remains the entry point for Go provider and profile management. |
| `getNavRoute`, `getSystem` | Current system and typed route metadata. No nested orbital hierarchy or inferred objects. The original map can show its telemetry-unavailable state. |
| `gameStateChange` | Allowlisted Status fields sent from the existing projection stream for current authenticated sessions. The original FSD charge branch is exercised. Other journal-context transitions still need contracts. |

`scripts/build/g4a-preview.cjs` exports and embeds static pages alongside the G3L management launcher. `go/cmd/daedalus/main.go` enables compatibility only for the separately linked binary, which requires explicit profile and journal paths. `go/internal/webapp/legacy_trial.go`, `socket.go`, `rpc_authority.go`, `server.go` and `gamefeed.go` contain the opt-in dispatch and projections. `go/cmd/visual-fixture`, the Go compatibility test and `scripts/testing/g4a-visual.cjs` exercise the synthetic paths. Windows preview packaging uses the synthetic launcher script and checked-in G2E fixtures.

The journal, history, credentials, source reconciliation, provider and atlas packages remain on their G3L implementations. No additional journal reader is created and there is no Node runtime in the trial binary. New RPCs are read-only and gated on authenticated gameplay sessions, account epoch and trial opt-in. Tests used synthetic data, local mocks and paired HTTPS with certificate validation.

## Evidence and remaining gates

| Original route | Trial evidence |
| --- | --- |
| `/ship/modules` | Edge at 1366×768. Focused the FSD row. The original inspector showed the matching Go catalogue entry and fitted modifier. |
| `/ship/status` | Original layout displayed synthetic fuel and cargo totals. Complete instrumentation and game controls are outside the proven contract. |
| `/exploration/biologicals` | Original page loaded. Updated Go predictions and sample workflows are unverified through this screen. |
| `/nav/map` | Original telemetry-unavailable branch is expected for a system with no compatible orbital tree. No map interaction parity claim. |
| `/eng/wishlist` | Original screen loaded. Blueprint, inventory reconciliation and interactive workflow support are incomplete. |
| `/ship/fleet` | Original Coming Soon page preserved. |
| `/controls/keybinds` | Original screen loaded. Win32 binding discovery remains unresolved. |
| FSD charge auto-switch | Synthetic Status changed the original browser path to `/exploration/route`. That destination reported missing exploration data. Jump, cancel, arrival, body approach and LandingPad actions remain unverified. |
| Main and paired | Go integration test reaches the same scoped ship payload through local auth and separately paired HTTPS. Legacy game controls and launcher provider-management reads are denied. Physical tablet, touch and pairing UI parity remain unverified. |

The original and candidate captures are provided as separate sets. The original reference is a rendering capture, while the candidate Ship Modules image shows an actual inspector selection. These screenshots are visual-reference evidence with differing selected states.

The Windows native companion smoke passed launcher bootstrap, authenticated dashboard RPC, separate window closure and continued background navigation service. The original launcher is outside the candidate's verification scope. The G3L launcher remains available without redesign.

## Performance

| Windows configuration | Observed trial evidence |
| --- | --- |
| A · Original v2.2.0 | One earlier probe reported 5.957 s to first HTTP, 79,630,336 bytes Node root working set, and no recorded CPU delta over two seconds. Shell setup was included and Chromium was excluded. The Win32 smoke checked WebView2 initialization only. |
| B · G3L | Native companion smoke mean 1,815.2 ms fresh profile and 1,838.5 ms reused profile, with three successful samples each. |
| C · Original frontend with Go | Native companion smoke mean 1,501.0 ms fresh profile and 1,569.9 ms reused profile, with three successful samples each. |

B and C used the same small synthetic journal, alternated launch order, and timed the full launcher/dashboard/close/service/quit smoke. B waited for the G3L dashboard's native workspace readiness and C for the original map's authenticated system RPC. Those are distinct work thresholds. There was no OS cache reset, no paired display and other local verification ran concurrently.

No performance advantage is established. Equivalent-workload cold/warm runs, journal catch-up, live-to-visible and navigation latency distributions, CPU and memory for the whole process tree, and paired overhead remain unmeasured. An equivalent seven-page workload cannot yet be run because several candidate contracts are missing. For a narrower follow-up comparison, use the same Ship Modules path with matched replay, cached state, display resolution and paired workload, then report any extra G3L persistence work separately.

## Maintainer preview

Extract the archive on Windows x64 with WebView2 Runtime installed, verify the supplied SHA-256 manifest, then run `start-g4a-preview.ps1` from the extracted directory. The script stages a fresh disposable profile and synthetic journal. Use **Open Dashboard**, then **Ship → Modules** and select the Frame Shift Drive. Close through the launcher. Use only the packaged synthetic profile for this trial.

To rebuild after installing the pinned package dependencies, run `npm run build:go-assets`, then `node scripts/build/g4a-preview.cjs` from a clean trial checkout with the original Git commit available locally.

See the [decision register](g4a-decision-register.md) for backend data without an original destination and outstanding compatibility decisions.
