# Canonn

Labels: **[Official]** provider documentation · **[Community]** community-maintained documentation · **[Observed]** behaviour ERIDION observed or probed · **[ERIDION]** an ERIDION implementation decision, not a provider rule.

## Contract summary

- **[Community] Retirement:** EDMC-Canonn 7.4.1 notes "Removed API calls for api.canonn.tech". ERIDION observed on 2026-12-05 that the host no longer accepts connections.
- **Licence note:** the plugin source is GPL-3.0 and is kept cache-only by a conservative project choice. The GPL permits redistribution under its terms.
- **[Community] Current per-system read:** Canonn's plugin (`canonn/codex.py` at the pinned commit) calls `GET https://us-central1-canonn-api-236217.cloudfunctions.net/query/getSystemPoi?system=<name>&odyssey=<Y|N>&cmdr=<name>`.
- **[Observed]** The reply contains `system` (an echo of the requested name), `odyssey`, `cmdrName`, `codex[]`, `ScanOrganic[]` and `SAAsignals[]`, with `hud_category` values such as `Guardian`, `Thargoid`, `Biology`, `Geology` and `Ring`. Two probes (Sol, Synuefe EU-Q c21-10) confirmed it.
- **[ERIDION]** ERIDION never sends `cmdr`, requires the echoed name to match, keeps one request per minute and a one-hour cache, and marks generation ships unavailable. See [service contracts](../../integrations/service-contracts.md#canonn).

## Unresolved

Canonn publishes no documentation, terms, limits or attribution text for `getSystemPoi`. Treat it as a community contract that may change.

## Documents and coverage

<!-- BEGIN GENERATED: documents -->
**ERIDION integration**

- `go/internal/providers/community_reference.go`: query/getSystemPoi reads for Guardian, Thargoid and biology codex reports
- `go/internal/providers/diagnostics.go`: Read test with Sol

**Reference documents** (from `manifest.json`)

- **EDMC-Canonn README, POI_API.md and canonn/codex.py** (`canonn-plugin-source`, community)
  - Source: <https://github.com/canonn-science/EDMC-Canonn/tree/472820fbb14dd6b41dffc483369baad7b161e098>; version `git:canonn-science/EDMC-Canonn@472820fbb14dd6b41dffc483369baad7b161e098`; retrieved 2026-12-05
  - Licence: GPL-3.0 (cache-only by conservative project choice; the licence permits redistribution under its terms); copy: cache-only (`.cache/pinned/canonn-plugin-source/`, 4 files)
  - Limitations: Plugin source, not API documentation. The getSystemPoi URL pattern is read from codex.py.
- **EDMC-Canonn release 7.4.1 ('Removed API calls for api.canonn.tech')** (`canonn-release-7.4.1`, community)
  - Source: <https://github.com/canonn-science/EDMC-Canonn/releases/tag/7.4.1>; version `7.4.1`; retrieved 2026-12-05
  - Licence: GitHub page; GPL-3.0 project; copy: cache-only (`.cache/pinned/canonn-release-7.4.1/`, `742a2afa1bb2`)
  - Limitations: HTML page; its checksum changes with GitHub's page markup.

**Coverage**

- Missing: Canonn publishes no API documentation, rate limits, caching terms or attribution text for getSystemPoi; No supported per-system source for generation ships
- Open questions: Whether getSystemPoi is a supported public contract or plugin-internal; Permitted caching and attribution wording
<!-- END GENERATED: documents -->
