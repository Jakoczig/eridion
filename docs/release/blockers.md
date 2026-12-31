# Release blocker register

State: 30 December 2026, after the maintainer's approval of the privacy notice and the preparation of CT 111 ([#49](https://github.com/Jakoczig/eridion/pull/49), on top of #47 and #48). Everything that is left before the release day is O1, the rest of O5, and O6. **Blocker**: must be settled before 1.0.0 is published. **Closed**: settled. **Limit**: accepted by the maintainer and stated publicly.

Two kinds of evidence are kept apart:

- **Maintainer confirmed**: the maintainer says so (G5B instructions, 23 December 2026, and the dates named below). The repository holds no copy of the permission. Keep the original messages; they are the proof if somebody asks.
- **Verified**: checked in the source, a file, a licence text or a test, as named.

## Open before publication

| # | Item | Who | What to do |
| --- | --- | --- | --- |
| **O1** | **Production trust root** is not in `main` yet. The keys exist: six, with twelve verified copies (maintainer confirmed, 30 December). The root was reviewed and accepted | Maintainer | Merge [#50](https://github.com/Jakoczig/eridion/pull/50), which adds only `trust/root.json`, as the last one. A stable build refuses to run without it: 1.0.0 could never update itself. |
| **O5** | **Physical acceptance, the rest.** Windows: the candidate of `6b457ea0` is installed and passed the checks that the maintainer was given. Linux: its files, its build record and `install.sh --check` passed; **nobody has looked at the program on a Linux desktop yet** | Maintainer | [What passed and what is left](verification.md#results-for-the-last-candidate) |
| **O9** | **Release at GitHub** does not exist. The website and the README will link to its files. | Maintainer | [release-day.md](release-day.md#d-github-release-website-and-readme). The website's helper refuses the pages until every file is there and is the approved one. |
| **O6** | **Final authorization** to merge, tag, build 1.0.0, deploy and activate updates | Maintainer | After O1 and O5; O9 belongs to the release day |

## Closed

| # | Item | Settled by | Evidence |
| --- | --- | --- | --- |
| O3 | Pictures of the game | They stay | **Maintainer decision, 26 December:** has reviewed Frontier's media policy and considers this use permitted. No written permission is documented or claimed. Attribution and non-affiliation in installers, website, README, Credits and notices. [ASSETS.md](../licenses/ASSETS.md#pictures-of-the-game) |
| P1, O7 | Automatic route plotting, and what is said about it | Part of 1.0.0, optional and off by default, with its safeguards unchanged | **Maintainer decision, 26 December.** One notice everywhere: Frontier's rules restrict automation, turning it on is the player's decision, it neither flies nor jumps. No approval by Frontier is claimed. A test compares the texts. [decisions-o3-o7.md](decisions-o3-o7.md) |
| O2 | Privacy notice | Approved, without a postal address | **Maintainer decision, 30 December.** The text is approved word for word. The maintainer refuses to publish a home or postal address, and closes the question as a decision. Whether Hungarian law asks this website for one was **not** answered: no exemption is confirmed or claimed. [privacy.md](privacy.md#the-decision-about-an-address) |
| O4 | CT 111 | Fully prepared | **Maintainer confirmed, 30 December:** the reviewed program and units are installed, and both renewal keys with a passphrase each. A trial with the sandbox of the real service opened both keys and ended with "nothing is published yet". Both timers are inactive and disabled; they start on the release day. The encrypted copies used for the transfer were removed. Not seen from this repository. |
| O4a | Earlier preparation of CT 111 | Done | **Maintainer confirmed, 26 December:** binaries, units, shared lock, private staging, firewall restrictions and HTTPS checked independently. Not seen from this repository. |
| O8 | GitHub's contact routes | *Issues* and *Private vulnerability reporting* are on | **Maintainer confirmed and verified, 30 December:** read back through GitHub's interface for programs. The README and the website send people there. |
| O2a | Facts of the privacy notice: operator, private address, logging and its rotation, legal basis, supervisory authority | Entered | **Maintainer confirmed, 26 December.** [privacy.md](privacy.md#confirmed-by-the-maintainer) |
| D1 | Official domain | `eridion.org` alone | **Maintainer decision, 26 December.** No build was given to others that needs the former address. Verified by tests in both repositories. [domain-migration.md](domain-migration.md) |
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
| — | Appearance | Approved | **Maintainer confirmed** for installer, Updates section and download pages. New since then: a *Privacy* tab, the website's privacy page, and one page of text in the Windows installer (the notice above). |

## Accepted limits

| # | Limit | Stated in |
| --- | --- | --- |
| S3 | LAN displays use HTTP without encryption, for trusted networks only | Privacy notice, website, [LAN displays](../integrations/lan-remote-displays.md) |
| S2 | Next.js 12 gets no more fixes. None of its known vulnerabilities is in what ERIDION distributes. | [Security review](security-review.md#nextjs-12) |
| S7 | A failed renewal or check is reported in the container's journal only. The maintainer declined delivery to the outside. Installations notice after 14 days without a new timestamp. | [ct111.md](ct111.md#5-what-runs-by-itself) |
| S6 | Builds are not proven to be reproducible elsewhere. Built twice on the same CI computer, all six files are identical. | [README](README.md#can-a-build-be-repeated) |
| S4 | Nobody outside the project has reviewed the update system | Here |
| O2 | The website names a person, an e-mail address and a GitHub account, but no postal address. Whether the law asks for one is unanswered. | [privacy.md](privacy.md#the-decision-about-an-address) |
| C3 | Copies of the database before a conversion are kept until the player deletes them | Privacy notice |
| L3 | FDevIDs and Coriolis data: identifiers and numbers of the game, attributed, no licence file at the source | `upstream-sources.lock.json` |
| L5 | "ERIDION" has not been searched for as a trademark | Here |

The maintainer was asked to replace an Inara key that was visible in a screenshot on 22 December.
