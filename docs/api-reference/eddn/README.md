# EDDN

Labels: **[Official]** provider documentation · **[Community]** community-maintained documentation · **[Observed]** behaviour ERIDION observed or probed · **[ERIDION]** an ERIDION implementation decision, not a provider rule.

## Contract summary

- **[Official]** `vendor/EDDN/docs/Developers.md` (EDCD/EDDN, `live` branch) covers:
  - uploads to `https://eddn.edcd.io:4430/upload/` over HTTPS only, with optional gzip (`Content-Encoding: gzip`);
  - `$schemaRef`, with `/test` schemas for testing;
  - the required `header` (`uploaderID`, `softwareName`, `softwareVersion`, `gameversion`, `gamebuild`);
  - a rule against commander-specific data in messages;
  - server responses: 400 and 426 must not be retried, and 413 may be retried with a smaller message.
- **[Official]** Each schema and its README are under `vendor/EDDN/schemas/`. ERIDION uses `journal-v1.0.json`, `commodity-v3.0.json`, `outfitting-v2.0.json` and `shipyard-v2.0.json`.
- **[ERIDION]** The runtime embeds its own copies of the four schemas in `go/internal/providers/schemas/`, pinned in `/upstream-sources.lock.json` (EDCD/EDDN `153e624…`). On 2026-12-05 they were byte-identical to the copies here (`live` at `4ad669bb…`).
- **[ERIDION]** Messages are validated locally against the bundled schemas before any upload. Uploads happen only during a game session the owner shares (publication trust model, option B). See [service contracts](../../integrations/service-contracts.md#eddn) and [publication trust model](../../integrations/publication-trust-model.md).
- **[Observed]** The public relay (`tcp://eddn.edcd.io:9500/`, described in `Developers.md`) carried 4.5.0.0 messages under the unchanged schemas on 2026-12-10. It was read without publishing anything. Items added in 4.5 are not in ERIDION's publication inventory, so a station snapshot with one is withheld.

## Documents and coverage

<!-- BEGIN GENERATED: documents -->
**ERIDION integration**

- `go/internal/providers/station.go`: commodity/3, outfitting/2 and shipyard/2 messages
- `go/internal/providers/manager.go`: journal/1 messages and the upload gateway (uploads only during a game session the owner shares; see the publication trust model)

**Reference documents** (from `manifest.json`)

- **EDDN README, developer guide and live schemas** (`eddn-docs-and-schemas`, official)
  - Source: <https://github.com/EDCD/EDDN/tree/4ad669bb7bbe1eae080e4c354e786dca4db91f35>; version `git:EDCD/EDDN@4ad669bb7bbe1eae080e4c354e786dca4db91f35`; retrieved 2026-12-05
  - Licence: BSD-3-Clause; copy: committed (`eddn/vendor/EDDN`, 41 files)
  - Limitations: Pinned to the live branch (what the gateway runs); the default branch may be ahead.

**Coverage**

- Missing: nothing known
- Open questions: The upload gateway's rate limiting is described only informally
<!-- END GENERATED: documents -->
