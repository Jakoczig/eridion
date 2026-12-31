# G4C canonical frontend

G4C starts from PR #35 at `7ab81342ae2e8afe0a32b54e083afcf6bea31564`. [Desktop CI](https://github.com/Jakoczig/eridion/actions/runs/46232419126) · [Legacy and security CI](https://github.com/Jakoczig/eridion/actions/runs/46232418964)

## Build

Install the pinned dependencies with `npm ci`. Build the canonical assets with `npm run build:go-assets`, then build the native app from `go/cmd/daedalus`. Windows requires WebView2. Linux requires GTK 4 and WebKitGTK 6.0. The asset build stages the original DAEDALUS source from `06a69635623c5bfacff51785a33fbb5f09948c9d`, with the historical dashboard components and the native management launcher. The embedded asset manifest includes the pinned frontend provenance. Windows and Linux CI exercise the original-browser interactions and canonical native executable. `npm run build:go-reference-assets` prepares the G3L regression interface.

Video is an approved removal. Music and Galnet remain in the canonical frontend.

## Gameplay correctness

- Main and authenticated paired displays use the same Go provider paths. The EDSM queue keeps one waiting selection per authenticated display, shares matching work and results, and uses the existing persisted EDSM read budget. Work loses eligibility when its consent, grant, commander, origin or route scope changes. Spansh Powerplay and Frontier goals share identical in-flight requests through the existing provider manager. Provider controls remain in the launcher.
- The original Exploration Route prioritizes an explicit selection or the next two verified stops. Journal body counts win over fresh EDSM community counts. Biology figures are base subtotals for witnessed species, with analysed data identified separately. Confirmed links to sale receipts are counted independently and the receipt retains its payout. Predictions stay on the BioScan screen and unobserved systems have no biological value estimate.
- Conventional and ordinary SCO fits use separate pinned attributes. Main fuel supplies hyperspace and reservoir fuel contributes to mass. A journal charge applies to the next hyperspace jump only. The route labels optional neutron and injection scenarios separately. It assumes an enabled scoop fills the tank at later scoopable stops. Incomplete engineering, conflicting charge evidence and unsupported fits keep their corresponding results unknown.
- The original mining display shows the recent witnessed prospect, fitted refinery and controller slots, verified stock capacities, refined output and rate, and attributed journal sale receipts. Actual controller assignment, live bin contents and active limpet occupancy are unknown where the journal omits those fields. The market estimate covers witnessed output at a single independently identified current-system station with enough demand and market observations less than one hour old. It uses the enabled EDSM reference cache and carries station, source and observation time.
- The stock-statistics audit and regeneration commands are in the [catalogue provenance](../../go/internal/catalog/PROVENANCE.md). The [acceptance checklist](../testing/g4c-gameplay-acceptance.md) tracks physical checks separately. Windows retirement remains a manual maintainer task.

## Journal latency sample

On Windows x64, a synthetic journal-reader benchmark measured ten arrivals per case. The 500 ms fallback timer produced a 352 ms median (79–499 ms). Native notification plus a 25 ms coalescing delay produced a 26.7 ms median (26.3–33.0 ms) when the writer closed the journal after every append. The median was 349 ms with a continuously open write handle, which continued to use fallback polling. These measurements cover append to Go dispatch. Physical game write behavior, browser paint latency, process-level private working sets and paired-device steady-state utilization remain unverified.

Run the benchmark with `go -C go test ./internal/journal -run '^$' -bench '^BenchmarkArrivalDispatch$' -benchtime=10x`. The existing reader remains the only ingestion path. Native notifications from pinned fsnotify v1.10.1 wake it early. [fsnotify v1.10.1](https://github.com/fsnotify/fsnotify/releases/tag/v1.10.1)

The original inspector accepts witnessed stellar mass, orbital properties and atmosphere. Unknown stellar mass and atmosphere retain explicit unknown states. Mining fill and refined output rates are available when the corresponding observations are present.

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
