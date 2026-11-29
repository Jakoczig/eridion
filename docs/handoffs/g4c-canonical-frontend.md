# G4C canonical frontend

G4C starts from PR #35 at `7ab81342ae2e8afe0a32b54e083afcf6bea31564`. [Desktop CI](https://github.com/Jakoczig/eridion/actions/runs/46232419126) · [Legacy and security CI](https://github.com/Jakoczig/eridion/actions/runs/46232418964)

## Build

Install the pinned dependencies with `npm ci`. Build the canonical assets with `npm run build:go-assets`, then build the native app from `go/cmd/daedalus`. Windows requires WebView2. Linux requires GTK 4 and WebKitGTK 6.0. The asset build stages the original DAEDALUS source from `06a69635623c5bfacff51785a33fbb5f09948c9d`, with the historical dashboard components and the native management launcher. The embedded asset manifest includes the pinned frontend provenance. Windows and Linux CI exercise the original-browser interactions and canonical native executable. `npm run build:go-reference-assets` prepares the G3L regression interface.

Video is an approved removal. Music and Galnet remain in the canonical frontend.

## Work in progress

Live Cargo and Ship Locker changes use narrow invalidation messages and the existing trusted projections. The orbital view combines fresh identity-matched EDSM cache entries with journal bodies, with journal observations winning. The route reads cached body counts using verified hop addresses. These are passive reads of the existing consented cache. Route-wide biological valuation, BioScan guidance, mining evidence, catalogue corrections, and performance attribution remain open.
