# G4F exploration sources

Public comparison run 2026-11-30 UTC. Five systems span a populated reference, a remote hub, an ordinary exploration system and two systems with documented biology. The reads sent an exact public system address to Spansh and a public system name to EDSM. There was no commander data, token, request submission, private profile or upload. No full galaxy data was downloaded.

| System | Endpoint | Bytes | Reported / returned bodies | Bodies with biological / geological keys | Atmosphere composition / materials / body timestamps |
| --- | --- | ---: | --- | --- | --- |
| Sol, 10477373803 | Spansh dump | 1,892,968 | 40 / 41 | 0 / 6 | 10 / 28 / 41 |
| | Spansh system | 50,548 | 40 / 40 | 0 / 0 | 0 / 0 / 0 |
| | EDSM bodies | 39,693 | 40 / 41 | 0 / 0 | 10 / 28 / 41 |
| Colonia, 3238296097059 | Spansh dump | 2,587,524 | 32 / 34 | 0 / 5 | 12 / 17 / 34 |
| | Spansh system | 136,124 | 32 / 32 | 0 / 0 | 0 / 0 / 0 |
| | EDSM bodies | 32,217 | 32 / 32 | 0 / 0 | 12 / 17 / 32 |
| Dryaa Blou CW-V d2-491, 16880605435035 | Spansh dump | 22,775 | 19 / 20 | 0 / 3 | 2 / 15 / 20 |
| | Spansh system | 7,466 | 19 / 19 | 0 / 0 | 0 / 0 / 0 |
| | EDSM bodies | 19,386 | 19 / 19 | 0 / 0 | 2 / 15 / 19 |
| HIP 87621, 147882789259 | Spansh dump | 121,313 | 24 / 28 | 3 / 7 | 14 / 13 / 28 |
| | Spansh system | 12,322 | 24 / 24 | 0 / 0 | 0 / 0 / 0 |
| | EDSM bodies | 25,208 | 24 / 24 | 0 / 0 | 14 / 13 / 24 |
| Prie Aod EE-I c26-0, 128615100898 | Spansh dump | 47,830 | 40 / 45 | 2 / 8 | 12 / 26 / 45 |
| | Spansh system | 13,625 | 40 / 40 | 0 / 0 | 0 / 0 / 0 |
| | EDSM bodies | 42,019 | 40 / 40 | 0 / 0 | 12 / 26 / 40 |

Counts reflect field presence in returned rows. The compact Spansh records use `updated_at` on the system record and had no timestamp for individual body rows. The dump had a top-level `date` plus exact body-level and signal-level timestamps. EDSM returned body `updateTime` and an HTTP `Last-Modified` on the selected replies. Reported counts and row counts can differ because reference entries such as barycentres or rings may be present. A missing signal key remains unknown.

## Request contracts and policy

- Spansh OpenAPI 3.3.0 lists fixed-host `GET /api/dump/{id64}` and `GET /api/system/{id64}`, with unsigned exact IDs and 200/404 responses. The small system call contains identity, system coordinates and estimates. The dump is the preferred source when body signals and composition are needed. Both reads were public with one request each and no credentials. This sample found no cache/rate headers, published rate commitments or bulk/long-term cache policy. The desktop uses a bounded individual request for current or explicitly selected systems when the launcher permits both the exploration lookup and Spansh reads. [Spansh OpenAPI](https://docs.spansh.co.uk/)
- EDSM documents repeated `systemName[]` filters for `/api-v1/systems`. A bounded multi-name identity request returned multiple named systems from one request. The body endpoint is separate and documents a single system. Ordinary route collection uses one exact-identity body call per stop with no additional station or market request. Explicit orbital lookups can still add system and station calls. Sample body replies advertised `Cache-Control: max-age=86400` and `Last-Modified`. EDSM's published per-hour limit on private log endpoints does not establish a quota on public system and body endpoints. ERIDION's one-minute spacing is a local policy. [EDSM Systems API](https://www.edsm.net/en/api-v1) · [EDSM Bodies API](https://www.edsm.net/en/api-system-v1) · [EDSM Logs API](https://www.edsm.net/en/api-logs-v1)
- Whole-route activation in the production app requires documented or direct provider confirmation of sustained limits and local retention policy. The test harness exercises more than 100 stops at an accelerated clock with a mock transport. Current and selected requests stay consented and bounded. Stale data retained locally has explicit freshness and source. No provider policy or permission is inferred from a missing response header.
- EDAstro remains a source for specialized, compact reference products such as Codex/rare objects and the existing signed atlas infrastructure. Its galaxy-scale downloads are outside the desktop correction. [EDAstro specialized files](https://edastro.com/mapcharts/files.html) · [EDAstro Codex charts](https://edastro.com/mapcharts/codex.html)
- Galactic region coordinates use the MIT-licensed raster at `6c1191a58e1e593966f44f16235ab39d1ad24d84`. The pinned BioScan source remains `fc6b85c3de48c8fb79fa9e4f79ad780e48f56629`, ExploData `fd4e188defd6405e46398fb0a54ac8669c9e2189`. BioScan's `reference_stars.py` is parsed as literal data. The criteria use sector names, a strict 150 LY radius from large references, and a strict 100 LY radius from planetary references for the `all` scope. The singular `region` key has no upstream handler and remains unknown. Bundle hashes and license paths are in the upstream lock. [Region raster](https://github.com/klightspeed/EliteDangerousRegionMap/blob/6c1191a58e1e593966f44f16235ab39d1ad24d84/RegionMapData.json) · [BioScan reference stars](https://github.com/Silarn/EDMC-BioScan/blob/fc6b85c3de48c8fb79fa9e4f79ad780e48f56629/src/bio_scan/nebula_data/reference_stars.py) · [ExploData](https://github.com/Silarn/EDMC-ExploData/tree/fd4e188defd6405e46398fb0a54ac8669c9e2189)
