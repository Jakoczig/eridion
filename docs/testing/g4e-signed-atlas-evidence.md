# G4E signed atlas acceptance

The Linux devbox ran two opt-in read-only tests against the public Galaxy Painter atlas on 2026-11-29 UTC. The standard Go client verified the published metadata with its pinned Ed25519 key (key ID `d679ccea38ac5d02`) and accepted only bounded HTTPS responses from the configured publisher. The tests used disposable local storage, with requests limited to public signed metadata and atlas assets. The EDSM dump URL is source provenance in the signed distribution. The client made no request to it. [Density pointer](https://eridion.fitoserver.org/atlas/latest.json) · [Spatial pointer](https://eridion.fitoserver.org/atlas/spatial/latest.json)

```sh
ERIDION_ATLAS_LIVE=1 ERIDION_SPATIAL_LIVE=1 go -C go test -v -count=1 \
  -run '^(TestLivePublisherAcceptance|TestSpatialLiveSignedRelease)$' ./internal/atlas
```

| Acceptance | Observed evidence |
| --- | --- |
| Signed density and Grade 7 Fine | Release `8207cdfe6be22603c1f18b06`. The view across all three projections verified and opened 12 visible level-7 tiles. Detail and catalog transfer was 2,020,125 bytes. The populated density cache was 31,086,367 bytes. |
| Density recovery and restart | Locally truncated a real overview response at 8,192 bytes. The installer rejected it, retained the installed release, and successfully served the verified cached tiles. A fresh manager reopened the profile and served the cached view with network prohibited. |
| Signed Local Volume | Release `f5eca8346b2e637325449c1a` traced to EDSM-2026-11-21 at 1/32 LY coordinate resolution. Distribution SHA-256 `e18aa936370dcbb443b491ba7e60c0881321fb205d32818e2119fa521a7dec6a`. Spatial manifest SHA-256 `288802a6f1396d5197d210572ec873388669fcc597f162e2d0a1a24575eec6f1`. |
| Offline Bubble | The verified 350 LY Bubble contains 248,264 reported positions in a 3,144,891-byte archive. SHA-256 `c486fb3124df68417c3a9fd1d1b79a2d459d24d4793e9632024676e59049053a`. |
| Spatial replication offline | A separate run installed the signed index and confirmed the exact Bubble size and digest. Total online atlas transfer was 7,734,574 bytes. After enabling offline mode and closing the first manager, a fresh manager produced the same 9,238 positions, in the same order, for the Sol-centered bounds `[-100,-50,-100]` to `[100,50,100]` LY. The query read eight blocks and 1,159,264 decoded bytes. The restart and view attempted zero network requests and transferred zero bytes. |

The spatial restart check used a disposable Go test overlay. To repeat it, use the setup in `TestSpatialLiveSignedRelease`, install the index with `Update(ctx, false)`, confirm the advertised digest and size with `StartBubble`, and wait for installation. Query the Sol bounds, persist `SpatialPreferences{Downloads: true, Offline: true}`, and close the manager. Reopen the same cache with a transport that records and rejects every network attempt. Compare every returned XYZ value and verify both the attempt counter and the new manager's download count stay at zero. The standard offline CI test `TestSpatialSignedInstallOfflineRestartAndViewerNoNetwork` also covers this lifecycle with the frozen signed fixture.

The production checks validate attribution, signature and content verification, and offline reuse on these sampled views. Geometry, touch and browser resource measurements use the separately labelled synthetic canonical browser fixture. Physical gameplay acceptance is tracked in the G4E handoff.
