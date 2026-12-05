# Frontier CAPI and OAuth

Labels: **[Official]** provider documentation · **[Community]** community-maintained documentation · **[Observed]** behaviour ERIDION observed or probed · **[ERIDION]** an ERIDION implementation decision, not a provider rule.

## Contract summary

- **[Community] Authentication:** OAuth2 authorization code with PKCE. Authorize at `https://auth.frontierstore.net/auth` with `audience=frontier`, `scope=auth capi`, `response_type=code`, `client_id`, a SHA-256 `code_challenge` and a `state` value. Exchange at `https://auth.frontierstore.net/token`. Access tokens report `expires_in` (observed 14400 s, 4 hours), and refresh uses `grant_type=refresh_token`. Client IDs need Frontier's approval through <https://user.frontierstore.net/>. (`vendor/fd-api/docs/FrontierDevelopments-oAuth2-notes.md`)
- **[Community] Hosts:** `companion.orerve.net` serves the Live galaxy, `legacy-companion.orerve.net` the Legacy galaxy, and beta builds have had their own host. (`vendor/fd-api/docs/FrontierDevelopments-CAPI-endpoints.md`, "Available CAPI hosts")
- **[Community] Endpoints:** `/profile`, `/market`, `/shipyard`, `/fleetcarrier` (204 when no carrier is owned), `/communitygoals`, `/journal` (206 for a partial day) and `/visitedstars`. Field-level descriptions are in the same document.
- **[Community] Request frequency:** "try not to issue more than one query a minute". Frontier has said rate limiting may apply above that. There is no published quota.
- **[Official]** Frontier's developer documentation at <https://user.frontierstore.net/developer/docs> needs a signed-in developer account. It is not in this library.
- **[ERIDION]** ERIDION reads `profile` first and requires the profile to match the journal-verified commander before using any other endpoint. It refreshes tokens 30 seconds before expiry and stores tokens only in the OS credential vault. See [service contracts](../../integrations/service-contracts.md#frontier-companion-api) and the [website return protocol](../../protocols/eridion-frontier-website-return.md).
- **[Observed]** Sanitised structural fixtures of every endpoint ERIDION reads are in `go/internal/providers/testdata/` (no personal data).

## Documents and coverage

<!-- BEGIN GENERATED: documents -->
**ERIDION integration**

- `go/internal/providers/oauth.go`: OAuth2 PKCE sign-in and token refresh against auth.frontierstore.net
- `go/internal/providers/read.go`: CAPI reads: /profile, /market, /shipyard, /fleetcarrier, /communitygoals
- `go/internal/providers/capi_snapshots.go`: CAPI snapshot normalisation
- `go/internal/providers/types.go`: Frontier capability declaration and the registered return URL
- `docs/protocols/eridion-frontier-website-return.md`: ERIDION's website return protocol (ERIDION-specific)

**Reference documents** (from `manifest.json`)

- **Frontier CAPI and OAuth notes (Athanasius/fd-api docs)** (`fdapi-docs`, community)
  - Source: <https://github.com/Athanasius/fd-api/tree/5781f61b4a17758cb0a84789b67616d0c8e33883/docs>; version `git:Athanasius/fd-api@5781f61b4a17758cb0a84789b67616d0c8e33883`; retrieved 2026-12-05
  - Licence: MIT for changes after 2021-05-28; earlier revisions CC-BY-4.0 (both permit redistribution with attribution; see LICENSE.md); copy: committed (`frontier/vendor/fd-api`, 6 files)
  - Limitations: Community notes by an EDCD maintainer, not Frontier documentation. The endpoint list reflects the author's observations at the pinned commit. docs/TODO.md (the author's to-do list) is excluded: the repository ignores TODO*.md files.
- **EDCD FDevIDs 'Frontier API' notes (cited by ERIDION's CAPI fixtures)** (`fdevids-frontier-api`, community)
  - Source: <https://github.com/EDCD/FDevIDs/tree/c7c29f7a13df543d4bc8b947eab29f88e06100fa/Frontier%20API>; version `git:EDCD/FDevIDs@c7c29f7a13df543d4bc8b947eab29f88e06100fa`; retrieved 2026-12-05
  - Licence: none (no licence file); copy: link-only
  - Limitations: Same author and content family as fd-api; FDevIDs has no licence file, so the MIT-licensed fd-api copy is the committed reference.
- **Frontier developer documentation (CAPI and OAuth)** (`frontier-developer-docs`, official)
  - Source: <https://user.frontierstore.net/developer/docs>; version `unknown`; retrieved 2026-12-05
  - Licence: Frontier developer agreement; copy: unavailable
  - Limitations: Requires a signed-in Frontier developer account; not retrieved.

**Coverage**

- Missing: Frontier's official developer documentation needs a signed-in developer account and cannot be retrieved here
- Open questions: Rate limits for CAPI endpoints are not published by Frontier; ERIDION's one-minute spacing is local policy; Retention and redistribution terms for CAPI data beyond the developer agreement
<!-- END GENERATED: documents -->
