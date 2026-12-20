# Frontier CAPI and OAuth

Labels: **[Official]** provider documentation · **[Community]** community-maintained documentation · **[Observed]** behaviour ERIDION observed or probed · **[ERIDION]** an ERIDION implementation decision, not a provider rule.

## Contract summary

### Official Frontier documentation

From the Developer Zone at <https://user.frontierstore.net/developer/docs>, a signed-in page dated 2019-01-22, saved manually on 2026-12-05 (`manual` copy):

- **[Official] Auth service:** standard OAuth2 with the authorization code grant. PKCE is supported for client-side applications.
  - The access token is short-lived, a JWE-encrypted JWT, and sent as `Authorization: Bearer <token>`.
  - **The refresh token is replaced every time a new access token is requested, and may itself expire.** Users must then re-authorize.
  - Errors return to the callback URL as the specification describes.
- **[Official] Endpoints on `https://auth.frontierstore.net`:**
  - `/auth` (authorize);
  - `/token`;
  - `/decode` (user details with the full JWT claims; `iss` is always `https://auth.frontierstore.net`, and `iat`/`exp` are UTC timestamps);
  - `/me` (user details only).
- **[Official] `audience` on `/auth`:** `xbox`, `psn`, `steam` and `frontier`, comma-separated, or `all` (the default).
- **[Official] `scope`:** space-separated and additive. `auth` (the default) gives email, first and last name, third-party user ID and platform; `capi` gives Companion API access.
- **[Official] PKCE details:** the challenge is the SHA-256 **binary** digest of the verifier, Base64URL-encoded. The verifier must be URL-safe random bytes, Base64URL-encoded.
- **[Official] Client secret:** never send it from a user's browser.
- **[Official] Personal data:** Frontier treats real names, email addresses and in-game identities (commander names, gamertags and similar) as personal data. API services need a separate consent step that tells players what is used and why. "Your API key SHOULD NOT be included in your open source code"; anyone running an instance of a project needs their own key.

### Community documentation

- **[Community]** CAPI hosts and endpoints: `companion.orerve.net` (Live) and `legacy-companion.orerve.net`, with `/profile`, `/market`, `/shipyard`, `/fleetcarrier` (204 without a carrier), `/communitygoals`, `/journal` (206 for a partial day) and `/visitedstars`. Field descriptions are in `vendor/fd-api/docs/FrontierDevelopments-CAPI-endpoints.md`.
- **[Community]** "Try not to issue more than one query a minute." Frontier publishes no CAPI quota.

### ERIDION today

- **[ERIDION]** ERIDION authorizes with `audience=frontier`, `scope=auth capi`, PKCE (S256) and no client secret.
  - It stores the rotated refresh token from each refresh, keeping the previous one only if a reply omits it.
  - It reads `profile` first, and requires it to match the journal-verified commander before any other endpoint.
- **[ERIDION]** See [service contracts](../../integrations/service-contracts.md#frontier-companion-api) and the [website return protocol](../../protocols/eridion-frontier-website-return.md).
- **[Observed]** Sanitised structural fixtures are in `go/internal/providers/testdata/`.
- **[ERIDION]** Global Community Goals (19 December): the host reads `/communitygoals` itself when the last read for the commander is older than 30 minutes, only with Frontier read consent and a stored authorization, within the shared one-minute Frontier budget, and at most once per 10 minutes after an attempt. A display's Refresh waits (at most 70 seconds) for ERIDION's own spacing instead of failing at once; a wait Frontier asked for is reported, not waited out. Displays tell a fresh check with no running goal ("No active community goals") from goals not checked yet or out of date.
- **[Undocumented]** The format of `activeCommunityGoals[].expiry` is not in the vendored documents. ERIDION reads RFC 3339 and `YYYY-MM-DD HH:MM:SS`, treating the latter as UTC, and keeps any other text unchanged (such a goal is not shown as active, because its deadline is unknown). Confirm against a live response.

## Findings for future development

1. **Embedded client identifier.** `go/internal/providers/types.go` commits a public PKCE client identifier, while Frontier's FAQ says an API key "SHOULD NOT be included in your open source code" and that other operators need their own. The FAQ is written for projects run as a service. Whether it applies to a desktop PKCE client ID, which is not a secret, is a maintainer decision to confirm with Frontier.
2. **Identity endpoints.** ERIDION verifies identity through CAPI `/profile`, not `/decode` or `/me`. That is consistent with the documentation, but `/decode` would give token expiry claims without a CAPI call.
3. **Refresh token expiry.** Handled: a failed refresh asks the owner to reconnect, as the documentation expects.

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
  - Source: <https://user.frontierstore.net/developer/docs>; version `page dated 2019-01-22`; retrieved 2026-12-05
  - Licence: Frontier developer agreement; copy: unavailable
  - Manual copy: captured 2026-12-05, imported 2026-12-05, `5f82f53eefe9` (37482 bytes), kept in `.cache/manual/frontier-developer-docs/` (Git-ignored). Provenance: Supplied by the repository owner in Downloads.zip (2026-12-05) as a browser 'save page' copy; only the HTML document was imported, browser resources (scripts, trackers, styles) were discarded. Identified by its title and saved-from URL; tracking query parameters were removed from the recorded URL. Saved while signed in to the Frontier developer portal; checked to contain no account data beyond the page's own documentation examples.
  - Limitations: Requires a signed-in Frontier developer account, so it cannot be retrieved automatically. A manually saved copy (saved while signed in; checked to contain no account data beyond the page's own examples) is recorded under `manual` and kept in the Git-ignored cache.

**Coverage**

- Missing: The Developer Zone needs a signed-in developer account, so updates need a new manual import
- Open questions: Frontier says API keys should not be in open-source code; ERIDION commits a public PKCE client identifier (maintainer decision); Rate limits for CAPI endpoints are not published; ERIDION's one-minute spacing is local policy
<!-- END GENERATED: documents -->
