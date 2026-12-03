# G4G performance audit

The comparison uses identical synthetic gameplay on one Linux devbox. It measures each real service and its frontend in Chromium, including a second display connected over HTTP through an isolated private IPv4 interface. The original DAEDALUS desktop wrapper and ERIDION's native WebViews were outside the timed path. Windows, Linux WebKitGTK and a separate physical LAN device remain open for timing and gameplay acceptance.

The compact G4G transport cut application payload received by the two Route displays by **75.7%**. The Go service starts faster with a reused profile and consumes less private memory on the tested route. The original starts faster with an empty profile. The initial G4G build missed intermediate BioScan updates. The corrected build displayed all ten updates in each run.

## Revisions and environment

| Build | Source |
| --- | --- |
| DAEDALUS 2.2.0 | Original frontend and Node service at `06a69635623c5bfacff51785a33fbb5f09948c9d` |
| G4F | Canonical frontend and Go service at `e53b5d15047926fb8159893394f19d4bfd5bc4a7` |
| G4G before compact navigation transport | Canonical frontend and Go service at `0afd57f4cb58ad3985728075ead6c031e22e5603` |
| G4G compact navigation transport | Canonical frontend and Go service at `bba7f336530dda258571ff04274d53fc7cdffa10` |

Linux x86_64 `7.0.0-44-generic`, Ryzen 5 9600X with eight visible threads, about 10 GiB RAM, Node 24.22.1, Go 1.26.10, Chromium 141.0.7390.37 and Playwright Core 1.56.1. The source fixture contains 10,000 fabricated events from `perf-journal-fixture.cjs`, with SHA-256 `799fe3298ac0d36b5893fc58c4877e9222a47c5b410360901202ebf46e22c90d`. The runner shifts the journal timestamps into the original service's seven-day startup window and adds a shared system, surface scan and approach. Every run creates disposable profiles. [Raw profile samples](../benchmarks/native-performance/g4g/profiles.jsonl), [raw astronomy samples](../benchmarks/native-performance/g4g/astronomy.jsonl), [raw transport samples](../benchmarks/native-performance/g4g/compact-dual-display.jsonl). Network namespaces have a loopback interface and one dummy private interface with no external route. Each port serves the real application's UI and protocol.

The original uses its pinned static export and production-mode Node entry point. The Go binaries embed their canonical exports and run the canonical service options behind the test entry point in `g4g-perf-host.go`. The original's Axios adapter and Go community HTTP transport return controlled synthetic EDSM replies. Journal, UI, normalization, rendering, cache, database, and protocol handling follow their usual paths. Astronomy consent stays off during the baseline gameplay workloads. The route enrichment run enables consent and advances the Go test clock through the provider cooldown. The timing measures computation and data flow with immediate mock replies. Real provider throughput and policy remain pending. [Provider policy and evidence](../integrations/g4g-provider-policy.md)

## Startup, idle, navigation and active BioScan

The G4G column uses the pre-compact revision. The later revision is measured in the focused astronomy and dual-display sections.

Cold startup is process launch to the fixture system visibly appearing on Navigation Route with an empty profile. Warm repeats the process using the same profile and a new browser context. Chromium is already running at the start of both measurements. The original uses an in-memory journal database and rereads the source at restart. G4F and G4G resume from SQLite. Both use the normal OS file cache.

Idle and active windows last 10 seconds, sampled once per second. CPU is summed Linux user and system time for the service and browser process trees, expressed as CPU seconds. Private memory sums `Private_Clean` and `Private_Dirty` from `smaps_rollup`. PSS is also in the raw rows. Browser figures include its renderer, compositor and utility processes. Trials run sequentially with alternating build order. The devbox also ran development and verification workloads. Short windows, scheduler noise and Chromium process churn limit the precision of small differences. Tables report the median and range across repetitions. For latency workloads, each repetition contributes its own median. Focused astronomy and transport runs each used fixed two-thread CPU affinity.

| Metric | DAEDALUS (n=3) | G4F (n=3) | G4G (n=3) |
| --- | ---: | ---: | ---: |
| Cold startup, ms | 964 (842–1,208) | 1,550 (1,540–1,560) | 1,540 (1,535–1,546) |
| Warm startup, ms | 844 (836–1,549) | 170 (162–224) | 150 (145–160) |
| Idle host CPU, s per 10 s | 0.01 (0.01–0.02) | 0.01 (0.01–0.02) | 0.01 (0.01–0.02) |
| Idle browser CPU, s per 10 s | 0.48 (0.43–0.52) | 0.53 (0.52–0.84) | 0.55 (0.50–0.68) |
| Idle host private memory, MiB | 113.7 (113.4–138.6) | 31.9 (31.6–32.6) | 31.1 (16.2–31.6) |
| Idle browser private memory, MiB | 79.7 (78.9–87.2) | 109.8 (103.2–130.7) | 134.0 (78.0–151.1) |
| Single display live jump p50, ms | 63.0 (62.8–65.0) | 42.5 (42.5–46.4) | 34.0 (33.8–43.9) |
| Dual display live jump p50, main, ms | 13.9 (12.6–19.6) | 46.3 (42.8–55.8) | 31.6 (31.2–36.9) |
| Dual display live jump p50, remote, ms | 13.9 (13.2–19.5) | 46.3 (42.8–57.6) | 32.1 (31.3–37.4) |
| Dual display host CPU, s per 10 s | 0.08 (0.06–0.08) | 0.04 (0.04–0.05) | 0.04 (0.04–0.05) |
| Dual display browser CPU, s per 10 s | 1.58 (1.26–1.59) | 1.21 (1.14–1.79) | 1.21 (1.19–1.27) |
| Dual display host private memory, MiB | 121.5 (120.7–147.2) | 33.5 (33.0–33.6) | 33.0 (32.5–33.2) |
| Dual display browser private memory, MiB | 145.1 (144.6–155.2) | 149.9 (142.4–164.4) | 143.1 (134.7–164.1) |
| Dual display received WS payload, KiB | 24.2 (24.2–24.2) | 79.5 (79.5–79.5) | 79.5 (79.5–79.5) |
| BioScan distinct positions shown out of 10 | 9 (9–10) | 6 (6–6) | 6 (5–6) |
| BioScan observed position p50, ms | 3.5 (2.5–13.6) | 756.3 (754.5–774.6) | 737.3 (375.4–756.0) |
| BioScan host CPU, s per 10 s | 0.20 (0.06–0.21) | 0.07 (0.07–0.07) | 0.07 (0.07–0.08) |
| BioScan browser CPU, s per 10 s | 2.06 (2.02–2.57) | 1.56 (1.50–1.63) | 1.61 (1.49–2.02) |
| BioScan host private memory, MiB | 167.7 (166.4–175.7) | 34.4 (34.0–34.5) | 33.5 (29.9–35.3) |
| BioScan browser private memory, MiB | 151.9 (150.7–166.2) | 197.8 (196.6–206.3) | 154.2 (128.2–211.8) |

Live jump latency starts before the synthetic journal append and ends when the new location is visible in the Route heading. Each repetition emits twelve distinct FSD jumps. The two-display run emits five further jumps at two-second intervals. Both displays must show each jump. The LAN client uses a separate Chromium browser context and connects to the selected private address. On the canonical listener, the benchmark disables access and verifies that the address stops accepting requests.

BioScan records one `ScanOrganic` event, requires the visible species and radar, then writes a distinct position and heading once per second. Latencies end when the corresponding longitude is visible. The observed count records short-lived positions that made it to the UI. A missed intermediate position can occur when a newer one supersedes it before a safety poll. The baseline canonical frontend used the host's authoritative radar state and waited for the two-second survey poll. Coordinate, distance and safety behavior have separate fixture and physical tests. [Physical gameplay checklist](g4g-physical-gameplay.md)

## BioScan correction

The matching rerun uses the same pinned fixture, headless Chromium, ten one-second Status changes and file-write-to-visible measurement as the profile above. The baseline uses the runtime at `53589ce1d0d308209e7418413e7f8b36c9fab476`. Three interleaved before and pilot runs use the same host and benchmark driver. One additional run verifies the final code after the disconnect and exact-body UI guards. Medians use all visible positions. Missed positions count toward coverage and have no latency sample.

| Build | Runs | Median visible latency | Positions shown | Full survey reads per movement window |
| --- | ---: | ---: | ---: | ---: |
| G4G baseline, two-second polling | 3 | 771.2 ms | 18/30 | 5–5 |
| Change-driven pilot | 3 | 23.4 ms | 30/30 | 0–0 |
| Final correction code | 1 | 30.8 ms | 10/10 | 0–0 |

The existing journal directory watcher now wakes the same validated Status reader. The shared Go projection emits only exact body identity, timestamp, position, radius, heading and exclusion range. Sample pins are used only for a continuous, committed live cycle. A malformed or expired Status removes live spacing, and a body, commander or source change discards the old cycle. The page reads historical progress and environmental inference on relevant events and during 15-second recovery checks. Ordinary movement performs no biological survey reads. The browser test verifies the same host frame on both displays, and the Linux measurements are synthetic. [Raw position timings and frame counts](../benchmarks/native-performance/g4g/bioscan-responsiveness.jsonl)

## Independent audit corrections (BioScan lifecycle)

The G4G independent audit (`59c0694`) found that the radar disappeared 2 s after the last Status write while the commander stood still, and that the page stayed on its loader off the surface. The correction removes the wall-clock expiry. Invalidation is now event-driven: context boundary, body change, malformed or off-surface Status, commander or source change. The shared change-driven telemetry and its journal-store access pattern are unchanged: SQLite is read only for a sample correlation or the first surface fix of a body after start.

Linux, loopback plus the selected private interface, headless Chromium 141, perf-test host built from each revision, 10,000-event synthetic journal. Each run uses the main display and one LAN display. Ten Status position changes are written one second apart, followed by a 10 s hold without any Status write, then an off-surface page entry. Driver: `bioscan-probe-v2.cjs` (kept with the audit-correction evidence, see the [ledger](../handoffs/g4g-audit-corrections.md)). Three runs per build.

| Metric (main / LAN) | Audit baseline `59c0694` | Corrected build |
| --- | ---: | ---: |
| Median visible movement latency, all 30 positions | 27 / 27 ms | 28 / 28 ms |
| Latency range | 25–142 / 25–142 ms | 25–35 / 26–35 ms |
| Positions shown | 30/30 / 30/30 | 30/30 / 30/30 |
| Full survey reads during the movement window, per run | 0, 0, 1 / 0, 0, 1 | 0, 0, 0 / 0, 0, 0 |
| Radar visible during the 10 s stationary hold (seconds, per run) | 0, 1, 0 / 0, 0, 0 | 10, 10, 10 / 10, 10, 10 |
| Off-surface entry: loader opacity after 4 s, original empty state | 0.75, no | 0, yes |

The baseline's single survey read in run 3 falls on the 15 s recovery timer. Movement does not cause it. The corrected build keeps the measured movement responsiveness. The Go regression `TestBioRadarPersistsWhileStationary` also checks that a stationary commander produces no new frame at all (unchanged revision).

## State identity and lifecycle corrections

The re-audit corrections (context generations, Status observation identity, exact-record attribution, Analyse matching, live classification from file evidence, media snapshot revisions) keep the change-driven telemetry path. Ordinary movement still does no journal-store work. The new identity checks are in-memory comparisons. Same host, driver and fixture as above. Three runs, main display plus one LAN display.

| Metric (main / LAN) | Result |
| --- | ---: |
| Median visible movement latency, all 30 positions | 27.5 / 27.5 ms (range 25–41 / 25–42 ms) |
| Positions shown | 30/30 / 30/30 |
| Full survey reads during movement, per run | 0, 0, 0 / 0, 0, 0 |
| Radar visible during the 10 s stationary hold, per run | 10, 10, 10 / 10, 10, 10 |
| Off-surface entry | loader opacity 0, original empty state, on both displays |

The re-audit's own frame-comparison probe, run unchanged, matched all 10 host telemetry frames between the displays: 27 ms median, 10/10, zero survey reads. The resource probe (10,000-event journal, one display) measured:

- route visible after 1.73 s cold and 0.75 s warm;
- 0.00–0.02 CPU-s per 10 s idle;
- 31–34 MiB PSS;
- file descriptors back from 21 to 14 after disconnect;
- shutdown in 12–42 ms.

## Final blocker corrections

The causal sample attribution adds one bounded Status.json read when a Log or Sample is committed. A second read follows only if the bytes changed, as a forced Status poll within 15 ms. Ordinary movement still does no journal-store work. Same host, driver and fixture as above, main display plus one LAN display.

| Metric (main / LAN) | Result |
| --- | ---: |
| Median visible movement latency, three runs | 27, 28, 27 ms / 27, 28, 27 ms |
| Positions shown | 30/30 / 30/30 |
| Full survey reads during movement, per run | 0, 0, 0 / 0, 0, 0 |
| Radar visible during the 10 s stationary hold | all runs / all runs |
| Off-surface entry | loader opacity 0, original empty state |

- **Unchanged probes from the verification evidence:**
  - Codex's survey causality probe: three runs, 27–28 ms, 10/10 on both displays, zero survey reads during movement.
  - The re-audit frame comparison: 10/10 matching frames.
- **Read timing:** three instrumented runs recorded full survey reads only at page mount and at the sample's reconcile, none during movement.
- **Resource probe:** route visible after 1.77 s cold and 0.72 s warm; idle about 0.01 CPU-s per 10 s; 31–34 MiB PSS; file descriptors back from 21 to 14 after disconnect; shutdown in 43–45 ms.

## Long route and astronomy cache

The offline route timing ends when the last of 105 stops is visible. The full mock astronomy timing ends when all 105 stops show community results. The original is checked for 105 complete body status badges. Its journal-backed current system is already in memory, leaving 104 mock body requests. Canonical ERIDION shows the `Community systems 105 / 105` counter and retrieves 105 mock body records. Each stop has one synthetic stellar record. Warm timing uses a page reload in the same service process. Request savings count the difference in intercepted body endpoint calls. The Go clock advances one simulated minute per mock response. The cold canonical reading includes the wait for the background worker to observe newly enabled consent. On a quiet route its normal recheck is five seconds. Production still limits uncached automatic lookups to current and selected stops while provider permissions are outstanding.

| Metric | DAEDALUS (n=3) | G4F (n=3) | G4G (n=3) |
| --- | ---: | ---: | ---: |
| Offline last row, ms | 169 (151–23,570) | 154 (105–361) | 159 (135–195) |

| Metric | DAEDALUS | G4F | G4G | G4G compact |
| --- | ---: | ---: | ---: | ---: |
| Full mock enrichment, ms | 247 (232–270) | 5,247 (5,223–5,362) | 5,218 (5,216–5,388) | 5,299 (5,207–5,344) |
| Body requests, cold | 104 (104–104) | 105 (105–105) | 105 (105–105) | 105 (105–105) |
| Warm route reload, ms | 152 (145–154) | 177 (159–184) | 158 (146–159) | 159 (152–169) |
| Body requests, warm | 0 (0–0) | 0 (0–0) | 0 (0–0) | 0 (0–0) |

One original offline route trial took 23.6 seconds. The other two were below 170 ms.

The compact G4G host used 36.5 MiB (36.1–36.7) private resident memory before the 105-stop lookup and 36.4 MiB (35.7–38.7) immediately after the final row updated. These are endpoint samples for one body per stop.

A separate 105-system, 4,200-body SQLite benchmark measured 3,013,080 logical astronomy bytes, with the shared database growing from 4,096 to 3,543,040 bytes and its WAL from 1,062,992 to 4,198,312 bytes at the sample. G4G's batched lookup reads all 105 route statuses in 0.154–0.171 ms with about 51 KB allocated per operation. Individual reads for the same statuses took 0.618–0.655 ms with about 121 KB allocated. Decoding the cached astronomy for a 40-body system took 0.311–0.373 ms with about 135 KB allocated, which measures allocation rather than process memory. [Benchmark source](../../go/internal/history/astronomy_benchmark_test.go)

## Galaxy Map

The original exposes an in-system orbital map. Galaxy Map is a distinct canonical feature, so it has a G4F/G4G comparison. The script waits for the XZ SVG projection to show, then alternates the actual zoom controls twice per second. This run uses the route projection with the atlas unavailable in the disposable profile. Density tile rendering, renderer rates on a GPU and separate Windows WebView timing remain open. The next animation-frame pair measures scheduling through two Chromium callbacks after input. [Galaxy Map visual and atlas checks](../handoffs/g4e-canonical-galaxy-map.md)

| Metric | G4F (n=3) | G4G (n=3) |
| --- | ---: | ---: |
| XZ projection visible, ms | 113 (98–137) | 112 (92–310) |
| Two animation frames p50, ms | 23.0 (22.0–24.0) | 23.0 (21.0–23.0) |
| Host CPU, s per 10 s | 0.03 (0.01–0.03) | 0.03 (0.02–0.04) |
| Browser CPU, s per 10 s | 1.60 (1.57–1.60) | 1.61 (1.59–2.68) |
| Host private memory, MiB | 34.6 (34.6–34.7) | 33.3 (27.6–34.3) |
| Browser private memory, MiB | 214.7 (206.7–231.7) | 175.9 (150.2–195.2) |

## Navigation transfer

The baseline dual-display trace showed that `goNavigationContextChanged` can account for most application-state transfer while Route is open. The G4G compact subscription omits map points and route details from ordinary pages. The Galaxy Map and charge-triggered entry request the full context. All workload comparisons use the same WebSocket frame accounting. Byte counts are decoded application payload lengths, and exclude headers and ping/pong overhead.

| Metric | G4G full (n=3) | G4G compact (n=3) |
| --- | ---: | ---: |
| Navigation-context messages, both displays | 10 (10–10) | 10 (10–10) |
| Navigation-context payload, KiB | 63.57 (63.57–63.57) | 3.68 (3.68–3.68) |
| Total received WS payload, KiB | 79.11 (79.10–79.11) | 19.21 (19.21–19.22) |
| Main display live jump p50, ms | 39.2 (24.2–45.8) | 37.9 (33.6–40.1) |
| Remote display live jump p50, ms | 39.5 (24.3–46.0) | 40.1 (35.4–46.7) |
| Host CPU, s per 10 s | 0.03 (0.03–0.04) | 0.03 (0.02–0.04) |
| Browser CPU, s per 10 s | 1.10 (1.10–1.12) | 1.06 (1.02–1.09) |

The context portion dropped by 94.2% with the same ten delivered context messages. Every synthetic jump appeared on both displays, and all six runs confirmed listener closure after disabling access. Host CPU and journal-to-visible ranges overlap. The full browser regression also checks automatic Galaxy entry, manual entry and restoring the previous route.

## Reproduce

Run in two disposable repositories or detached worktrees for the Go revisions and one disposable directory for the original. Build assets in each revision's own tree. The original commit object is already used by the canonical frontend build and must be present in the repository.

```bash
# Run from the G4G source checkout with its pinned dependencies installed.
repo=$PWD
scratch=$(mktemp -d)
original=06a69635623c5bfacff51785a33fbb5f09948c9d
mkdir "$scratch/original"
git archive "$original" | tar -xf - -C "$scratch/original"
(cd "$scratch/original" && npm ci --ignore-scripts && NEXT_TELEMETRY_DISABLED=1 npm run build:client)

build_host () {
  label=$1
  revision=$2
  git worktree add --detach "$scratch/$label" "$revision"
  (cd "$scratch/$label" && npm ci --ignore-scripts && NEXT_TELEMETRY_DISABLED=1 npm run build:go-assets)
  mkdir "$scratch/$label/go/cmd/g4g-perf-host"
  cp "$repo/scripts/testing/g4g-perf-host.go" "$scratch/$label/go/cmd/g4g-perf-host/main.go"
  go -C "$scratch/$label/go" build -o "$scratch/$label-host" ./cmd/g4g-perf-host
}
build_host g4f e53b5d15047926fb8159893394f19d4bfd5bc4a7
build_host g4g 0afd57f4cb58ad3985728075ead6c031e22e5603
build_host compact bba7f336530dda258571ff04274d53fc7cdffa10
node scripts/testing/perf-journal-fixture.cjs "$scratch/journal" 10000 10000
npm --prefix "$scratch/tools" install --save-exact playwright-core@1.56.1

# Supply an installed Chromium 141 headless executable path.
run_perf () {
  unshare -Urn sh -c '
    ip link set lo up &&
    ip link add testlan type dummy &&
    ip addr add 192.168.244.1/24 dev testlan &&
    ip link set testlan up &&
    exec "$@"
  ' sh node scripts/testing/g4g-perf.cjs \
    --fixture "$scratch/journal" --lan 192.168.244.1 \
    --playwright "$scratch/tools/node_modules/playwright-core" --chromium "$chromium" "$@"
}
run_perf --focus profile --original "$scratch/original" --g4f "$scratch/g4f-host" \
  --g4g "$scratch/g4g-host" --seconds 10 --out "$scratch/profile.jsonl"
run_perf --focus astronomy --original "$scratch/original" --g4f "$scratch/g4f-host" \
  --g4g "$scratch/g4g-host" --g4g-compact "$scratch/compact-host" --out "$scratch/astronomy.jsonl"
run_perf --focus dual --g4g "$scratch/g4g-host" --g4g-compact "$scratch/compact-host" \
  --seconds 10 --out "$scratch/compact-dual-display.jsonl"
```
