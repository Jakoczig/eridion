# G4C canonical frontend

G4C starts from PR #35 at `7ab81342ae2e8afe0a32b54e083afcf6bea31564`. [Desktop CI](https://github.com/Jakoczig/eridion/actions/runs/46232419126) · [Legacy and security CI](https://github.com/Jakoczig/eridion/actions/runs/46232418964)

## Build

Install the pinned dependencies with `npm ci`. Build the canonical assets with `npm run build:go-assets`, then build the native app from `go/cmd/daedalus`. Windows requires WebView2. Linux requires GTK 4 and WebKitGTK 6.0. The asset build stages the original DAEDALUS source from `06a69635623c5bfacff51785a33fbb5f09948c9d`, with the historical dashboard components and the native management launcher. The embedded asset manifest includes the pinned frontend provenance. Windows and Linux CI exercise the original-browser interactions and canonical native executable. `npm run build:go-reference-assets` prepares the G3L regression interface.

Video is an approved removal. Music and Galnet remain in the canonical frontend.

## Work in progress

Live Cargo and Ship Locker changes use narrow invalidation messages and the existing trusted projections. The orbital view combines fresh identity-matched EDSM cache entries with journal bodies, with journal observations winning. The route reads cached body counts using verified hop addresses. These are passive reads of the existing consented cache. Route-wide biological valuation, mining slot attribution, broader catalogue corrections, and performance attribution remain open.

## Journal latency sample

On Windows x64, a synthetic journal-reader benchmark measured ten arrivals per case. The 500 ms fallback timer produced a 352 ms median (79–499 ms). Native notification plus a 25 ms coalescing delay produced a 26.7 ms median (26.3–33.0 ms) when the writer closed the journal after every append. The median was 349 ms with a continuously open write handle, which continued to use fallback polling. These measurements cover append to Go dispatch. Physical game write behavior, browser paint latency, process-level private working sets and paired-device steady-state utilization remain unverified.

Run the benchmark with `go -C go test ./internal/journal -run '^$' -bench '^BenchmarkArrivalDispatch$' -benchtime=10x`. The existing reader remains the only ingestion path. Native notifications from pinned fsnotify v1.10.1 wake it early. [fsnotify v1.10.1](https://github.com/fsnotify/fsnotify/releases/tag/v1.10.1)

The original inspector accepts witnessed stellar mass, orbital properties and atmosphere. Unknown stellar mass and atmosphere retain explicit unknown states. Mining fill and refined output rates are available when the corresponding observations are present. Market valuation and slot attribution remain open.

The original BioScan list reads exact species and variant IDs, and observed organisms use the pinned BioScan catalogue base value. Predictions stay separate and suppress exact species duplicates. No discovery bonus is inferred from an observation, and the displayed base estimate does not alter the recorded sale receipts.

The original BioScan exclusion map can use distance-preserving synthetic coordinates for a complete, currently verified sample cycle. The transport omits absolute surface coordinates and hides the coordinate label in that mode. The module inspector reads actual final Mass and PowerDraw modifiers when available. Unverified engineered attributes stay unknown.

## Windows dashboard sample

Four disposable original-dashboard sessions reached the fitted FSD before sampling. Private working sets came from the Windows process performance counters. CPU is a short steady-state sample and has limited resolution. The Go executable and native launcher host share a process. The launcher WebView and outside Edge dashboard have separate process trees.

| Process group | Private MiB, median and range | Idle CPU of one core, median and range |
| --- | ---: | ---: |
| Go host | 17.5 (17-18) | 0.0% (0-0%) |
| Launcher WebView | 96.0 (92-103) | 5.8% (2.9-7.8%) |
| Dashboard browser | 251.5 (245-253) | 12.2% (11.4-15%) |

Journal append through browser readiness measured 92 ms median (91-97 ms) with closed handles. The harness samples browser readiness at 75 ms intervals. The reader-only test above separates that delay from native notification. The short idle sample had no configured provider traffic. It cannot establish the cost of an enabled provider workload or a physical paired display.

## Gameplay acceptance

- Verify fresh Cargo and Ship Locker changes on the main and paired displays.
- Select a journal body and a cached station in the original orbital inspector. Confirm unknown fields remain unknown.
- Complete a BioScan sample cycle and check the relative radar, distance and disappearance after analysis or departure.
- Check a known engineered module and ordinary route against the game. Verify that unsupported neutron or injection projections remain unknown.
- Check mining fill and refinery rates against a known session.
## Linux development follow-up

The original route now shows catalogue base estimates for observed biological species from the active commander's retained route surveys. System identity uses exact addresses and matching names. The analysed subtotal excludes incomplete samples. Unobserved stops and unsupported species make no estimate, and neither estimate is a sale receipt. An explicit owner lookup of an unvisited verified route stop can populate the existing consented EDSM cache. Cache-only requests and paired viewers cause no provider traffic. Fixture tests checked consent, exact identity, cache sharing and commander isolation.

The devbox catalogue validation passed the upstream lock, numeric identity, inventory review, BioScan and ship-state checks. The public upstream check matched the pinned FDevIDs, EDDN, BioScan and ExploData revisions. The inherited Coriolis stock statistics have no upstream revision and could not be verified against upstream.

A synthetic Linux benchmark over ten arrivals per case measured median append-to-dispatch latency of 346.9 ms with 500 ms polling, 25.85 ms with native notifications and an open writer, and 26.36 ms with notifications and a closing writer. These are reader timings on the devbox. Browser paint and physical game writes remain separate measurements.

Whole-route background EDSM prefetch, complete biological valuation for unobserved stops, verified neutron/injection fuel projections, mining slot and market attribution, and physical gameplay verification remain open.

## Stock fuel reference

The canonical route build reads the generated `scripts/build/g4c-fsd-stock.json`. Regenerate it with `node scripts/build/generate-fsd-reference.cjs /path/to/coriolis-data`; the generator reads two files at the exact EDCD revision recorded in its source. It extracts 30 conventional drives and five Guardian boosters. All 35 IDs match the pinned FDevIDs catalogue, the test checks finite positive numerical fields, and variants without an exact upstream ID remain out of coverage. The reference models stock equipment and does not validate neutron, injection, SCO or pre-engineered fuel projections. Coriolis attributes the underlying game data to Frontier. [Pinned source](https://github.com/EDCD/coriolis-data/tree/0db9234b5b9ce8c939ea84133d7ce336eea88e27) · [Upstream terms](https://github.com/EDCD/coriolis-data/blob/0db9234b5b9ce8c939ea84133d7ce336eea88e27/LICENSE.md)

Paired displays remain passive for EDSM refresh. A future explicit lookup would need fair request budgeting across owner and paired devices while retaining verified route identity, active commander checks, revocation and owner read consent. The shared provider cooldown alone still allows a paired device to monopolize that budget.
