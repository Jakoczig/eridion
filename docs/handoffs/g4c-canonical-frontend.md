# G4C canonical frontend

G4C starts from PR #35 at `7ab81342ae2e8afe0a32b54e083afcf6bea31564`. [Desktop CI](https://github.com/Jakoczig/eridion/actions/runs/46232419126) Â· [Legacy and security CI](https://github.com/Jakoczig/eridion/actions/runs/46232418964)

## Build

Install the pinned dependencies with `npm ci`. Build the canonical assets with `npm run build:go-assets`, then build the native app from `go/cmd/daedalus`. Windows requires WebView2. Linux requires GTK 4 and WebKitGTK 6.0. The asset build stages the original DAEDALUS source from `06a69635623c5bfacff51785a33fbb5f09948c9d`, with the historical dashboard components and the native management launcher. The embedded asset manifest includes the pinned frontend provenance. Windows and Linux CI exercise the original-browser interactions and canonical native executable. `npm run build:go-reference-assets` prepares the G3L regression interface.

Video is an approved removal. Music and Galnet remain in the canonical frontend.

## Work in progress

Live Cargo and Ship Locker changes use narrow invalidation messages and the existing trusted projections. The orbital view combines fresh identity-matched EDSM cache entries with journal bodies, with journal observations winning. The route reads cached body counts using verified hop addresses. These are passive reads of the existing consented cache. Route-wide biological valuation, BioScan guidance, mining evidence, catalogue corrections, and performance attribution remain open.

## Journal latency sample

On Windows x64, a synthetic journal-reader benchmark measured ten arrivals per case. The 500 ms fallback timer produced a 352 ms median (79–499 ms). Native notification plus a 25 ms coalescing delay produced a 26.7 ms median (26.3–33.0 ms) when the writer closed the journal after every append. The median was 349 ms with a continuously open write handle, which continued to use fallback polling. These measurements cover append to Go dispatch. Physical game write behavior, browser paint latency, process-level private working sets and paired-device steady-state utilization remain unverified.

Run the benchmark with `go -C go test ./internal/journal -run '^$' -bench '^BenchmarkArrivalDispatch$' -benchtime=10x`. The existing reader remains the only ingestion path. Native notifications from pinned fsnotify v1.10.1 wake it early. [fsnotify v1.10.1](https://github.com/fsnotify/fsnotify/releases/tag/v1.10.1)

The original inspector accepts witnessed stellar mass, orbital properties and atmosphere. Unknown stellar mass and atmosphere retain explicit unknown states. Mining fill and refined output rates are available when the corresponding observations are present. Market valuation and slot attribution remain open.

The original BioScan list reads exact species and variant IDs, and observed organisms use the pinned BioScan catalogue base value. Predictions stay separate and suppress exact species duplicates. No discovery bonus is inferred from an observation, and the displayed base estimate does not alter the recorded sale receipts.
