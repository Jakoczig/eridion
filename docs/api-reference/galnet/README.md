# GalNet

Labels: **[Official]** provider documentation · **[Community]** community-maintained documentation · **[Observed]** behaviour ERIDION observed or probed · **[ERIDION]** an ERIDION implementation decision, not a provider rule.

## Contract summary

- **[Observed]** ERIDION reads GalNet articles from Frontier's CMS JSON:API endpoint (`go/internal/providers/galnet.go`) and links articles to `community.elitedangerous.com/galnet/uid/` with images from `hosting.zaonce.net`.
- **[Official]** Frontier publishes no documentation for this endpoint. Field names and retention are observed behaviour and may change without notice.
- The feed is content, not documentation, and is not stored in this library.

## Documents and coverage

<!-- BEGIN GENERATED: documents -->
**ERIDION integration**

- `go/internal/providers/galnet.go`: GalNet news through Frontier's CMS JSON:API endpoint

**Reference documents** (from `manifest.json`)

- **GalNet CMS JSON:API endpoint (observed)** (`galnet-cms-endpoint`, observed)
  - Source: <https://cms.zaonce.net/en-GB/jsonapi/node/galnet_article>; version `observed`; retrieved 2026-12-05
  - Licence: Frontier Developments content; copy: link-only
  - Limitations: No published documentation. The feed itself is data, not documentation, and is not downloaded.

**Coverage**

- Missing: Frontier publishes no documentation for the GalNet CMS endpoint
- Open questions: The endpoint, its fields and its retention are observed behaviour only
<!-- END GENERATED: documents -->
