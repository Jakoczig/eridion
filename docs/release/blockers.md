# Release blocker register

State: 24 December 2026, integration branch of ERIDION 1.0.0 ([#47](https://github.com/Jakoczig/eridion/pull/47)) with the corrections of G5D. **Blocker**: must be settled before 1.0.0 is published. **Closed**: settled. **Limit**: accepted by the maintainer and stated publicly.

Two kinds of evidence are kept apart:

- **Maintainer confirmed**: the maintainer says so (G5B instructions, 23 December 2026). The repository holds no copy of the permission. Keep the original messages; they are the proof if somebody asks.
- **Verified**: checked in the source, a file, a licence text or a test, as named.

## Open before publication

| # | Item | Who | What to do |
| --- | --- | --- | --- |
| **O1** | **Production keys** do not exist | Maintainer | [Key ceremony](key-ceremony.md). A stable build refuses to run without the trust root: 1.0.0 could never update itself. |
| **O2** | **Privacy notice** is a draft with six open points | Maintainer | Fill them in and approve it: [privacy.md](privacy.md). A stable build refuses a draft. |
| **O3** | **Pictures of the game**: 38 engineer portraits, 13 Powerplay portraits, the galaxy background and some symbols | Maintainer | Confirm that Frontier's rules for fan projects cover them, or that Frontier's consent does: [ASSETS.md](../licenses/ASSETS.md#open-question-pictures-of-the-game). |
| **O4** | **CT 111** is prepared, not set up | Maintainer | [ct111.md](ct111.md), including the facts about the container and the proxy that cannot be seen from here |
| **O5** | **Physical acceptance** of 1.0.0-rc.1 | Maintainer | [Checklist](verification.md#physical-checks) |
| **P1** | **Approval of automation and automatic targeting. Reopened on 24 December.** It had been closed as "Frontier's consent, maintainer confirmed". The repository holds no copy, and it is not known whether the consent covers automatic route plotting by every user of a public version. The maintainer calls the question unresolved. The feature stays in the program, off by default. | Maintainer | Together with O7: [decisions-o3-o7.md](decisions-o3-o7.md#o7-the-sentence-about-frontiers-policy). Until then the README says that automated targeting is not approved for public release. |
| **O7** | **What the program and the pages say about automatic route plotting.** The first launch says "Frontier's policy is not settled for this feature." The [draft release notes](notes-1.0.0.md) and the website's #2 describe the feature without that remark. | Maintainer | Decide P1 first, then one wording for all four places: first launch, README, release notes, website. Options: [decisions-o3-o7.md](decisions-o3-o7.md#o7-the-sentence-about-frontiers-policy). |
| **O6** | **Final authorization** to merge, tag, build 1.0.0, deploy and activate updates | Maintainer | After O1 to O5, O7 and P1 |

## Closed

| # | Item | Settled by | Evidence |
| --- | --- | --- | --- |
| P2 | Public CAPI integration, client ID in public source | Frontier's consent | **Maintainer confirmed.** The ID is a public PKCE client without a secret (verified: `go/internal/providers/types.go`). |
| P3–P6 | Inara, Spansh, EDSM, EDDN, EDAstro, EliteBGS, Canonn, Raven Colonial | The providers' consent | **Maintainer confirmed**, for all providers together. Which provider agreed to what, and whether limits were named, is not recorded here. ERIDION keeps its own careful spacing either way. |
| L2 | 41 controller drawings (the register said 47; six of those files were scripts) | MIT licence of EDRefCard | **Verified.** Source and licence: [ASSETS.md](../licenses/ASSETS.md) |
| L1a | Textures, pointer, lines | ISC licence of ICARUS Terminal | **Verified** in the history |
| L4 | Game voice recordings | Removed | **Verified:** not in the tree, the builds or either source archive. They remain in the Git history, which is not rewritten. |
| L6 | Notices | Corrected | **Verified:** the ISC notice of ICARUS Terminal, lost in the April 2026 fork, and the notices of EDRefCard and SrvSurvey were missing from every earlier build. A test keeps them. |
| H2 | Publisher signature | First release unsigned | **Maintainer decision.** Stated on the download page; see [authenticode.md](authenticode.md). |
| H5 | Version | 1.0.0 | **Maintainer decision.** [Version numbers](README.md#version-numbers) |
| H3, H4 | Hosting and renewal | CT 111 | **Maintainer decision.** Tested with synthetic keys in the candidate workflow. |
| S1 | Go vulnerabilities | Go 1.27.5 | [Security review](security-review.md) |
| S5 | Workflow actions and rights | Pinned, read-only | Verified by a test. The [repository settings](security-review.md#recommended-repository-settings) are the maintainer's to change; the proposal for Actions is in [actions-permissions.md](actions-permissions.md). |
| — | Appearance | Approved | **Maintainer confirmed** for installer, Updates section and download pages. New since then: a *Privacy* tab and the website's privacy page. |

## Accepted limits

| # | Limit | Stated in |
| --- | --- | --- |
| S3 | LAN displays use HTTP without encryption, for trusted networks only | Privacy notice, website, [LAN displays](../integrations/lan-remote-displays.md) |
| S2 | Next.js 12 gets no more fixes. None of its known vulnerabilities is in what ERIDION distributes. | [Security review](security-review.md#nextjs-12) |
| S6 | Builds are not proven to be reproducible elsewhere. Built twice on the same CI computer, all six files are identical. | [README](README.md#can-a-build-be-repeated) |
| S4 | Nobody outside the project has reviewed the update system | Here |
| C3 | Copies of the database before a conversion are kept until the player deletes them | Privacy notice |
| L3 | FDevIDs and Coriolis data: identifiers and numbers of the game, attributed, no licence file at the source | `upstream-sources.lock.json` |
| L5 | "ERIDION" has not been searched for as a trademark | Here |

The maintainer was asked to replace an Inara key that was visible in a screenshot on 22 December.
