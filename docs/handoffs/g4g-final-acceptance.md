# G4G final correctness and acceptance

The independent pre-release audit of `59c0694` and its corrections are recorded in [G4G independent audit corrections](g4g-audit-corrections.md). The re-audit of `be0d0ca` and its corrections are recorded in [G4G state identity and lifecycle corrections](g4g-reaudit-corrections.md).

G4G starts from draft PR #39 at `e53b5d15047926fb8159893394f19d4bfd5bc4a7`. The pinned original DAEDALUS interface remains the gameplay frontend. The preview uses the existing Go service, journal reader, SQLite writer, provider scheduler and signed Galaxy Painter atlas.

| Capability | Acceptance state | Evidence or dependency |
| --- | --- | --- |
| Route progress and cached astronomy | Implemented and fixture-tested | Exact-ID progress covers every verified stop. It distinguishes available, partial, explicitly unrecorded, temporarily unavailable, rate limited and unavailable for automatic lookup. The existing background worker handles 105 stops in the mocked full-route mode. Cached past stops remain usable, and a past stop can be selected explicitly. |
| Automatic production whole-route enrichment | External dependency blocked | Public system and body requests were verified. Sustained lookup, concurrency and persistent local retention remain unverified. Production continues bounded current and user-selected lookups, and marks other uncached stops as unavailable for automatic lookup. Provider inquiries are drafted. [Public evidence and drafts](../integrations/g4g-provider-policy.md) |
| Inara registration | Whitelist confirmed by the maintainer. Preview contract verified with mocks. | Canonical builds identify as `ERIDION` with `isBeingDeveloped: true`. Personal authentication and category-specific synchronization await separate live checks. Uploads start off. [Service contract and acceptance procedure](../integrations/service-contracts.md#inara) |
| Automatic publication | Unavailable in the physical gameplay preview (fail-closed) | Journal monitoring cannot establish that the game wrote a record. This build submits no journal-derived data, at the final outbound boundary including queued work, retries and station sidecars. Stored consent and credentials are kept, and reads, planning and local station evidence still work. Reactivation needs maintainer approval of a trust model. [Trust model](../integrations/publication-trust-model.md) · [Ledger](g4g-publication-safety.md) |
| Exploration and BioScan | Implemented, fixture-tested and corrected after the independent audit | Route and System use the same normalized source for signals on identified current-system bodies. Witnessed observations have precedence. Biologicals takes position, heading and exclusion range from a shared change-driven Go projection. That projection has no wall-clock expiry: an unchanged Status stays current, and context events, body changes and invalid telemetry invalidate it. Liftoff, ship dismissal and ship hops keep the sampling cycle. Sample positions use the latest continuous surface fix. A restart restores the active cycle. The page shows the original empty state off the surface. Movement leaves historical evidence and inference on the survey path. [Audit corrections](g4g-audit-corrections.md) · [Pinned reference evidence](../integrations/g4f-exploration-sources.md) · [Performance audit](../testing/g4g-performance.md) |
| SQLite astronomy cache | Implemented and fixture-tested | Exact system/name/body joins retain useful omitted fields and their source. An explicitly reported zero remains a value. Restart, outage, invalid responses, rate limits, LRU trimming, active-route protection and clearing have coverage. The launcher shows logical normalized data separately from the shared database, WAL and reusable pages. |
| Direct private LAN | Implemented and fixture-tested | The canonical listener defaults to off, binds to the selected private IPv4 interface and verifies network and HTTP origin. Tests exercise gameplay reads, scoped mock planning, witnessed docking and socket shutdown. Launcher, input, private history, financial and market ledgers, and host media controls stay local. [Configuration and migration](../integrations/lan-remote-displays.md) |
| Native Spansh planning | Eight modes implemented and fixture-tested | Exact, Fleet Carrier and Trade remain on the official site with user CSV import where applicable. Trade market detail remains on the official site and in its export. Public endpoint evidence is recorded. [Contract review](../integrations/g4g-provider-policy.md) |
| Navigation transport | Implemented and fixture-tested | Regular canonical pages subscribe to compact flight state. The same connection requests full geometry when Galaxy Map opens, then resumes compact flight updates on leaving. Map entry and return keep the existing flight episode and exact prior page. [Performance audit](../testing/g4g-performance.md) |
| Modern Overlay expansion | Deliberately deferred | LandingPad uses the original overlay. G4G adds no overlay framework. |
| Physical acceptance | Pending | No actual commander profile, game input or production upload was used. Run the separate [physical checklist](../testing/g4g-physical-gameplay.md) before release acceptance. |

## Preview and migration notes

Use the archive whose build identity matches the draft PR head. Compare its SHA-256 checksums before running. The Windows and Linux builds are unsigned maintenance previews.

This preview changes the exploration reducer's cache format. On first start with an existing profile, ERIDION rebuilds its derived views from the retained journal history once, which applies the corrected sampling semantics to recorded history. Back up the current ERIDION data directory before launching a preview with an existing profile. Use the same supported per-platform storage settings and preserve the original journal path. A separate data directory and synthetic journals allow installation checks without updating an existing profile. Keep the backup available for rollback, including a consistent copy of the SQLite database and journal checkpoint.

The astronomy setting limits normalized payload bytes. History, user plans and confirmed discoveries are separate from astronomy eviction. Clearing astronomy removes downloaded system and body cache rows. The shared database can reuse pages after eviction, and its file or WAL can temporarily exceed the configured cache payload target.

The optional LAN display serves HTTP on a trusted private network. Keep it off by default and enable it only for the intended private interface. The old pairing and certificate files remain available to legacy builds. The canonical listener uses the current account epoch when opening a connection, so switching commanders disconnects old displays.

## Cache measurement

Linux fixture with 105 systems, 4,200 bodies and a fresh database. The normalized cache held 3,013,080 bytes. The SQLite database grew from 4,096 to 3,543,040 bytes and its WAL from 1,062,992 to 4,198,312 bytes at the sample. The cache-hit benchmark uses a single 40-body system. It allocates about 135 KB per decoded hit, which is an allocation metric. Browser and process memory are reported separately. [Performance audit](../testing/g4g-performance.md)

| Operation | Measured range | Allocated bytes per operation |
| --- | ---: | ---: |
| 105 individual metadata queries | 0.618–0.655 ms | 121 KB |
| One exact-ID query for the same route | 0.154–0.171 ms | 51 KB |
| One cached 40-body system decode | 0.311–0.373 ms | 135 KB |

A batched route read reuses one SQLite snapshot and performs no upstream requests. Warm cache tests check the request count directly. The benchmark can be rerun with `go -C go test ./internal/history -run '^$' -bench '^BenchmarkAstronomyRouteCache$' -benchtime=350ms -count=3 -v`.
