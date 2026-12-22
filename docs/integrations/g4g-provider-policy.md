# G4G provider policy and planner acceptance

Reviewed on 2026-12-01 UTC. The review used public documentation, read-only browser pages and site assets, archive headers, and one public body lookup per provider. The inquiries below are drafts pending maintainer approval.

## Whole-route enrichment

| Provider | Verified in public sources | Production activation blocked on |
| --- | --- | --- |
| Spansh | OpenAPI 3.3.0 documents single-ID GETs for `/api/dump/{id64}`, `/api/system/{id64}`, `/api/body/{id64}`, and `/api/station/{marketId}`, each with 200 and 404 responses. The dump supplies body data. The specification provides no batch system/body operation, rate schedule, or cache license. The sampled dump had no cache or rate headers. [Spansh OpenAPI](https://docs.spansh.co.uk/api.openapi.json) | Confirmation of sustained and burst allowances for automatic per-stop reads, allowed concurrency, retry/backoff behavior, and whether a supported body-rich batch exists. Confirmation of persistent normalized storage, offline reuse and LAN presentation, including retention, refresh and attribution. |
| EDSM | The public systems API documents repeated `systemName[]` filters for system metadata. The public bodies API documents a single system lookup, with `systemId` to disambiguate duplicates. The sampled bodies reply supplied the Elite `id64` for identity verification, `Cache-Control: max-age=86400` and `Last-Modified`. The latter headers describe HTTP freshness and say nothing about persistent normalized reuse. Limits in the commander logs documentation apply to those endpoints. [Systems API](https://www.edsm.net/en/api-v1) · [Bodies API](https://www.edsm.net/en/api-system-v1) · [Logs API](https://www.edsm.net/en/api-logs-v1) | Confirmation of sustained and burst allowances for public bodies and systems calls, concurrency and backoff, preferred exact-address lookup or batch-body API, and permitted limits for system-name arrays. Confirmation of persistent normalized storage, offline reuse and LAN presentation, including retention, refresh and attribution. |

One read of HIP 87621 returned matching Elite address `147882789259` from both providers. Spansh returned 121,313 bytes and 28 body entries against a reported body count of 24. EDSM returned 25,208 bytes and 24 body entries against a reported count of 24. The Spansh dump exposed biological signal counts and genus evidence for body IDs 1, 3 and 6. The EDSM reply exposed body update times, atmosphere and orbital data, and had no `signals` field on those bodies. The coverage difference illustrates why callers must merge field-level evidence and preserve unknown values. Reported counts and row counts can use different conventions, such as barycentre entries. [G4F five-system comparison and sample methodology](g4f-exploration-sources.md)

Production uses journal and exact-identity cache evidence for every verified stop and, since G4I, bounded automatic lookups for every stop (see below). A terminal result describes available evidence at the time of evaluation. `Available` means the stop has usable enrichment with its supported coverage satisfied. `Partial` means exact-identity evidence is present with gaps. `Unrecorded` requires a conclusive provider miss and applies to the consulted records. `Unavailable` covers an uncached stop when lookup is policy-gated or when offline, throttled, failed, or identity validation prevents using a reply. Such cases provide no evidence that the stop went unrecorded in the community. Before G4I the automated all-stop live enrichment gate was blocked pending policy confirmation; G4I enables it with ERIDION's own conservative spacing while the provider questions remain open. A synthetic route run can verify terminal accounting without establishing live coverage.

### Automatic route lookups in production (G4I)

G4I replaces the G4H restriction: ERIDION now checks every route stop automatically, with no page open, no selection and no manual poll. This is a change of the earlier gate ("automated all-stop live enrichment remains blocked pending policy confirmation"), made at the maintainer's request in G4I. Neither provider publishes a rate for public reads. The spacing below is ERIDION's own conservative choice, not a provider allowance, and the questions in the table above remain open.

| Stop | Automatic lookup |
| --- | --- |
| Every verified route stop: the current system, then the upcoming jumps in route order, then the stops already passed | Yes, one at a time |
| A system you open on the System or Navigation page | Yes, for that system |
| A stop already in the astronomy cache (fresh, partial or older) | Shown from the cache, no request (across routes, restarts and displays) |
| A stop with a conclusive "no record" answer in the last 24 hours | Shown as unrecorded, no request (also across restarts) |

- **Request spacing and budgets:**
  - One lookup runs at a time, at least 6 seconds after the previous one.
  - Route astronomy has its own durable budgets:
    - `spansh-astronomy`: one `/api/dump/{id64}` request per 6 s;
    - `edsm-astronomy`: one EDSM lookup per 10 s, with at most two requests (metadata, then bodies).
  - A request waits, bounded, for its own slot instead of failing.
  - The interactive one-minute spacing, the planner's spacing and the authenticated account quotas (for example EDSM `get-logs`, 360 per hour) are separate and are not consumed.
  - A provider HTTP 429 sets a backoff on the provider (`spansh` or `edsm`), which every budget honours.
- **Metadata batch:** one documented EDSM `api-v1/systems` request with `systemName[]` and `showId=1` covers up to 25 route stops without a fresh answer. A system EDSM does not list is not asked for bodies. If Spansh also has no record, the stop is conclusively unrecorded (both providers checked). A single system is never batched, since the bodies request answers presence as well.
- **Incomplete records:** a recorded system with no bodies, or fewer bodies than it reports, is incomplete, never "zero bodies". The complementary provider is tried and the two records are merged. The route reads "No bodies recorded" or "N/M recorded".
- **Route fields from the cache:**
  - a cartographic estimate of scanning and mapping the recorded bodies (the original DAEDALUS formulae, without discovery bonuses, since a provider record proves the bodies are known);
  - the number of valuable bodies;
  - community biological signal counts;
  - EDSM's first submitter of the main star (`discovery.commander`, an observed field that the saved documentation example does not show; never filled in when absent).
  - Journal evidence for the current system takes precedence.
- **Retries:**
  - **Offline (network unreachable or timeout) and failed (provider error, unusable or mismatched reply):** retried automatically after 30 seconds, then 1, 2, 4 and 8 minutes, at most 15 minutes apart.
  - **Rate limited:** retried after the provider's own retry time.
- **Shared and cancelled work:** main and LAN displays share the same host lookups. Route work that a new route or commander supersedes is cancelled.
- **Status names** in the route list: unrecorded, incomplete ("No bodies recorded", "N/M recorded"), complete ("N bodies"), plus lookup queued, looking up, offline, lookup failed, provider rate limited and older cached record while a lookup is pending. Detail is in tooltips.

## Downloadable reference data

Archive sizes below are compressed `Content-Length` from HTTPS HEAD responses. Coverage comes from the publishers’ catalogues and schemas.

| Reference | Size and coverage | G4G disposition |
| --- | --- | --- |
| Spansh `galaxy.json.gz` | 124,903,063,380 bytes (124.90 GB), last modified 2026-12-01 05:12:50 UTC. The largest candidate covers provider-recorded systems, bodies, and stations in one gzip stream. No exact-ID shard or index contract was found. [Dump catalogue](https://spansh.co.uk/dumps) · [Galaxy schema](https://docs.spansh.co.uk/galaxy.schema.json) | Useful body coverage for records present in Spansh. Its size, single compressed stream, and unresolved derived-data permissions rule it out for the desktop workflow. Byte ranges on the gzip object give byte offsets to compressed data, with no route-to-offset index. |
| Spansh recent and systems-only dumps | `galaxy_1day.json.gz` 1,080,445,525 bytes and `galaxy_7days.json.gz` 2,851,609,879 bytes cover recently updated systems. `systems.json.gz` 6,559,681,813 bytes omits bodies and stations. [Dump catalogue](https://spansh.co.uk/dumps) · [Systems schema](https://docs.spansh.co.uk/systems.schema.json) | Recent snapshots miss older route records. A systems-only reference can supply identity and position but cannot supply environmental or biological evidence. |
| EDSM nightly coordinates and body dumps | `systemsWithCoordinates.json.gz` 3,715,640,750 bytes, modified 06:27:15 UTC. `bodies7days.json.gz` 227,561,939 bytes, modified 08:26:57 UTC, covering bodies updated during the last seven days. The indexed official catalogue lists no current full body snapshot. [EDSM dump catalogue](https://www.edsm.net/es/nightly-dumps) | The coordinates snapshot supplies system references. The recent body feed lacks historical coverage required to assess an arbitrary route. |
| EDAstro file and Codex collections | Filtered exports for specialized classes, discoveries and other subsets, with scan-submission coverage and changing CSV columns. The reviewed catalogue carries an all-rights-reserved notice. [Files catalogue](https://edastro.com/mapcharts/files.html) · [Codex charts](https://edastro.com/mapcharts/codex.html) | The public collections can inform specific reference views but cannot serve as a general route body source. |

The inspected Spansh and EDSM catalogues and API materials yielded no published data grant covering distribution of normalized subsets, attribution requirements for those derivatives, or persistent offline reuse under an explicit retention policy. The Spansh schema repository describes format and schema versioning. The website footer credits the project maintainer and data contributors. Those sources establish format and credit, while permissions for dataset reuse remain unresolved. No archive meets the combined coverage, size and usage requirements for the G4G desktop. A future alternative could use a provider-published, licensed, body-rich exact-ID batch or bounded indexable subsets. Any such source needs known coverage and provenance, and explicit terms for local import, display and retention. [Spansh schema repository](https://github.com/spansh/elite_dangerous_schemas) · [Spansh credits](https://spansh.co.uk/thanks) · [EDSM dump catalogue](https://www.edsm.net/es/nightly-dumps)

## Exact, Fleet Carrier and Trade

The first-party forms render and the site asset establishes current client conventions. The public API specification contains no supported planner operations. Current website code submits form POSTs and fetches ordinary job results using `GET /api/results/{job}`. The asset also contains CSV rendering logic. This is read-only evidence of a website workflow and candidate fields. Third-party permission, support for the request shapes, and complete machine-readable results with failure and empty-result semantics remain unverified. Keep the official site and applicable local CSV import as the workflow. The import requires UTF-8 with a `System Name` or `system` column and is for waypoints with supported flags. Fuel and trade details remain available on the provider site or in its exported file. Trade’s current result template exposes a JSON download. For an ERIDION itinerary, a user can copy desired systems to a `System Name` CSV and import that file. [Spansh OpenAPI](https://docs.spansh.co.uk/) · [Reviewed first-party site asset](https://spansh.co.uk/assets/elite-dangerous-gui-7da3a87ed2a536a18714b3049b234f9c.js)

| Mode | First-party observations | Native acceptance dependency |
| --- | --- | --- |
| Galaxy / Exact | Website accepts a Coriolis JSON or EDSY SLEF ship build. The client calls `/api/generic/route` with source and destination, derived FSD and fuel parameters, cargo/reserve, algorithm, refuelling and boost controls. CSV code references fuel used, fuel remaining, refuelling and neutron fields. [Official Exact Plotter](https://spansh.co.uk/exact-plotter) | Supported loadout inputs, validation, units/defaults and bounds, plus exact ordered jump identities and per-leg boost, injection and fuel/refuel semantics with representative success, no-route and failure examples. |
| Fleet Carrier | The client calls `/api/fleetcarrier/route` with origin and ordered destinations, carrier mass/capacity and used capacity. It switches between calculating required fuel with optional refuel destinations and using explicit loaded/stored tritium. CSV code includes fuel used, fuel left, market tritium and mining indicators. [Official Fleet Carrier Router](https://spansh.co.uk/fleet-carrier) | Supported carrier variants, capacity and tritium units and bounds, optional ordered refuel inputs, and a complete result for exact jumps, tritium transfers/refuels, reserves and estimates. |
| Trade | The client calls `/api/trade/route` using source system and station names, starting capital, cargo, hop limits, arrival distance and market age, plus pad/access/permit/loop controls. Its result renderer references market IDs and timestamps, system addresses, amounts, buy/sell prices and profit. [Official Trade Planner](https://spansh.co.uk/trade) | Exact orderable station/market identities and timestamps, freshness, prices, supply/demand, quantities, units, costs/profit, pad and access constraints, and no-opportunity/failure examples. The native two-market comparison remains distinct from multi-stop planning. |

## Technical inquiries for maintainer approval

### Spansh draft

Hi Gareth,

ERIDION is an Elite Dangerous desktop companion. We would like to show community astronomy for every stop on a user’s plotted route, often 100 or more systems. Lookups would send only public system or body identifiers, and use local cache hits before requesting data.

- What sustained and burst limits should a desktop client use for `/api/dump/{id64}`, `/api/system/{id64}` and `/api/body/{id64}`? Do limits apply per installation, IP, or across the integration? What concurrency, backoff and retry rules do you recommend?
- Is there a supported exact-ID batch for systems with body data, or a smaller licensed reference subset suitable for route lookups?
- May we persist normalized astronomical fields in a user’s local cache across sessions and show those results offline or on their private LAN display? What retention, refresh, attribution and provenance terms apply? If derived subsets may be distributed, could you point us to those terms?
- Are Exact, Fleet Carrier and Trade supported for third-party clients? If so, could you share supported input and result schemas or representative examples, plus job limits and polling guidance?

Thanks.

### EDSM draft

Hi EDSM team,

ERIDION is an Elite Dangerous desktop companion. We would like to show community astronomy for every stop on a user’s plotted route, often 100 or more systems. Lookups would send only public identifiers, and use local cache hits before requesting data.

- What sustained and burst limits apply to public `/api-v1/systems` and `/api-system-v1/bodies` reads? Do limits apply per installation, IP, or across the integration? What concurrency, backoff and retry rules do you recommend?
- How many names should we include in one `systemName[]` query? Is there a supported batch-body lookup, direct Elite `id64` lookup, or a historical body reference in smaller subsets?
- May we persist normalized astronomical fields in a user’s local cache across sessions and show those results offline or on their private LAN display? What retention, refresh, attribution and provenance terms apply to both API and dump data? If derived subsets may be distributed, could you point us to those terms?

Thanks.

## Reproducing the public checks

The commands below retrieve two small public responses, the public schema and site asset, and archive headers. Open the three official planner links to inspect their inputs. Loading the forms and reading the asset is sufficient for the observations above.

```sh
curl -fsS https://docs.spansh.co.uk/api.openapi.json | jq '(.info, .paths) | keys'
curl -fsS -D spansh-headers.txt https://spansh.co.uk/api/dump/147882789259 -o spansh-hip87621.json
curl -fsS -D edsm-headers.txt 'https://www.edsm.net/api-system-v1/bodies?systemName=HIP%2087621' -o edsm-hip87621.json
for file in galaxy.json.gz galaxy_1day.json.gz galaxy_7days.json.gz systems.json.gz; do
  curl -fsSI "https://downloads.spansh.co.uk/$file"
done
curl -fsSI https://www.edsm.net/dump/systemsWithCoordinates.json.gz
curl -fsSI https://www.edsm.net/dump/bodies7days.json.gz
curl -fsS https://spansh.co.uk/assets/elite-dangerous-gui-7da3a87ed2a536a18714b3049b234f9c.js | sha256sum
```

Site asset SHA-256 `215659dce0b1a44dcd775b0cec9c0e12d85eb219e029599a844515915b4f6c95`. Search the asset for `plotGenericRoute`, `plotFleetCarrierRoute`, `plotTradeRoute` and `routeResults`. The EDSM documentation HTML returned HTTP 403 to direct scripted requests during review. The documentation evidence came from indexed first-party pages and the live sample and archive headers came from the public endpoints. A browser restricted to GET requests and with archive downloads blocked rendered the official Spansh forms and catalogue. Archive size came from direct HEAD requests because the restricted browser view did not populate archive availability.
