# G4E Galaxy Map in the canonical DAEDALUS frontend

G4E is stacked on draft PR #37 at `c1f54c0a2e209612d6fe2714e4d2189302863fbc`. The canonical frontend still comes from the original pinned DAEDALUS revision `06a69635623c5bfacff51785a33fbb5f09948c9d`. Galaxy Map is the sole new destination and opens from the original Navigation panel. The original system map remains available. [G4D Navigation before integration](../testing/g4e-g4d-navigation-before.png)

## Map and navigation

- Builds the existing atlas, spatial canvas and projection components into the canonical page. The existing launcher retains renderer preferences and download consent. Galaxy Map has one system search form, zoom, Fit Route and Local XYZ controls.
- The three fixed rectangles use the G3F 100:8 layout. The main X/Z projection uses equal light-years per pixel across X and Z. The side strips show the same exact coordinates and intentionally compress Y. XYZ controls change the selection volume while retaining the X/Z camera. Empty regions remain empty.
- The Go navigation snapshot supplies the verified current position, ordered route coordinates and bounds across all remaining legs. The browser never joins points around a missing leg or an omitted stretch. Up to 192 route points are displayed, with up to 16 preceding points. Earlier legs are dashed. The destination and full remaining extent survive that display limit. If the player is off-route, the map draws the verified route independently of the player marker.
- Automatic framing ignores earlier legs. Local entry, exit and zoom retain the existing physical hysteresis and require a verified, complete spatial response for the selected volume. Missing or over-budget detail falls back to permitted density data with a coverage message. Manual pan, axis changes and zoom survive routine journal updates. Fit Route resumes automatic framing. Returning to the map within the same display retains its inspection while the selected commander is unchanged.
- The original socket and router still own page switching. The launcher’s map-on-jumping setting selects Galaxy Map for a fresh Go flight episode on authorized displays. A cancellation or arrival restores the prior screen when restoration is enabled. Explicit navigation wins within the same episode. Original exploration switching remains active when the Galaxy Map flight branch is ineligible.

## Atlas and shared search

Cached verified positions and density tiles use the existing pin, signatures, expected hashes, Bubble files, last-known-good recovery and bounds. Browsers fetch atlas tiles from the local authenticated server. Owner atlas installation and regional download settings remain in the launcher. The signed spatial positions are anonymous. Search resolves names with the selected commander’s known systems and shared EDSM cache, then uses the existing consented scheduler when needed. Main and authenticated paired displays use the same credentials-free gameplay request. The scheduler shares provider limits and results, bounds per-display work, and suppresses obsolete requests. [Live, read-only signed atlas verification](../testing/g4e-signed-atlas-evidence.md)

## Verification and previews

The desktop workflow exercises the G4C original-interface regressions, all 16 G4D pages, and the canonical G4E map on Windows and Linux. It runs the same canonical assets in Chromium or Edge against synthetic journal data and substitutes only the deterministic atlas viewport replies and tile images for geometry captures. Those screenshots are synthetic. The independent signed atlas check uses published data.

- `scripts/testing/g4e-visual.cjs` asserts fixed rectangles and isotropic X/Z, aligned side-strip coordinates, camera invariance under XYZ edits, actual touch input, original navigation, known and unknown position, automatic and manual route behavior, Fine vs Local transitions, and FSD switching with and without a route. The suite captures 16:9, portrait and compact sizes and several zoom levels.
- The native companion smoke uses the actual canonical executable and checks that its authenticated loopback server serves the map page and returns the fixture’s verified route. The browser suite exercises the same embedded export and backend contracts.
- The report includes Chromium heap and main-thread task time over 1.25-second settled samples, canvas dimensions and point counts, stable atlas read and paint counts, observed HTTP encoded bytes, and real WebSocket payload bytes. Injected responses have a separate byte counter. These are scoped samples on the fixture and do not establish Wails process memory, real-world throughput or a speedup.
- The Go paired TLS checks exercise consent gating, concurrent display reads during a provider lookup, one shared upstream lookup and cache reuse. A local 30-read fixture sample per display returned 12,920 response-message bytes each. It took 3.24 ms total on loopback main and 2.84 ms on paired TLS in that run. Those small synthetic timings do not compare device or network performance.

The canonical workflow artifacts contain the Windows and Linux executables, checksums, exact build identity and browser reports, including the before screenshot and G4E after screenshots.

## Physical gameplay acceptance

- [ ] On a 16:9 main display, then on a compact and portrait touch display, open Galaxy Map from Navigation. Check that heading, navigation and controls remain reachable, and all three rectangles retain their geometry across zoom, Local, Galaxy and XYZ edits.
- [ ] Inspect a known region at wide and close zooms. Compare true distances and the aligned projection markers. Check a sparse region for an honest coverage message and absence of invented points.
- [ ] Plot short and long routes. Follow a jump, cancel a charge and arrive. Repeat without a route. Verify earlier/upcoming legs, fit, manual inspection, manual navigation during the jump and prior-screen restoration.
- [ ] Verify the three launcher presentation settings independently from atlas download consent. Restart offline with a verified Bubble and inspect a cached region without authorizing traffic.
- [ ] Pair a second display, search a cached and then an uncached system, and revoke EDSM consent in the launcher. Verify result sharing, privacy, device scope and inability to change launcher settings from the paired display.

## G4F carry-forward

Button Pane gameplay execution still requires approved action support. Native Spansh planning and remaining approved G4D integrations remain separate from this map. FCOC and PTN retain public reference links until an approved provider exists. New private exploration-history and BGS views continue to require the main display pending an explicit maintainer decision. Physical gameplay acceptance is separate from the automated evidence.
