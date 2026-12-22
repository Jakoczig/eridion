# Release blocker register

State: 22 December 2026, release-infrastructure candidate on top of `36c798b`. **Blocker**: must be settled before any public release. **Decision**: the maintainer chooses; both answers can be released. **Accepted risk?**: proposed to be accepted and published as a limit.

## 1. Policy and permissions

| # | Item | Kind | What is known | Needed |
| --- | --- | --- | --- | --- |
| P1 | **Frontier's rules on automation** and *Route to next stop* / *Auto-target* | **Blocker** | Both press several keys after one action. Frontier's EULA restricts automation software. A moderator statement, known only from search results, calls more than one in-game action per button press automation. They are off by default, Windows only, and announced as unsettled in the first launch. | A written answer from Frontier; **or** a release without the feature; **or** the maintainer's explicit decision to carry the risk for players' accounts |
| P2 | **Frontier's client ID in public source** | **Blocker** | ERIDION embeds a public PKCE client ID (not a secret). Frontier's FAQ says an API key should not be in open-source code; it is written for services. Whether the application is approved for public distribution is not recorded in the repository. | Frontier's confirmation, or a build in which every player enters an own ID |
| P3 | **Inara** application approval | **Blocker** for Inara only | The host treats Inara as needing an approved application name. The approval is not recorded. | The approval on record, or Inara switched off in the release |
| P4 | **Spansh and EDSM** automatic lookups for every route stop, stored and shown offline and on LAN displays | **Blocker** or explicit risk | Neither publishes limits or terms for this. ERIDION uses its own careful spacing. The two inquiries in `docs/integrations/g4g-provider-policy.md` were never sent. Many installations multiply the load. | Send the inquiries; decide what a release does until they are answered |
| P5 | Spansh planner endpoints, EDAstro, Canonn (`getSystemPoi`), Raven Colonial, GalNet | Decision | Used as observed, not as a promised interface. No terms published. | Contact, or accept that they may end without notice |
| P6 | EDDN, EDSM, Inara, EDAstro **uploads by the public** | Decision | Only during a game session the player shares. Data accepted by a service cannot be taken back. Live acceptance was limited to the maintainer's tests. | Confirm for public use; tell EDDN's maintainers the software name |

## 2. Licences and attribution

| # | Item | Kind | What is known | Needed |
| --- | --- | --- | --- | --- |
| L1 | **Pictures without recorded origin**: 39 engineer portraits, 13 Powerplay portraits, planet and star textures, `cursor.png` in the interface | **Blocker** | Added by DAEDALUS Terminal in April 2026 (`649c97f`, `c9af06b`) without a source or licence. The portraits look like Frontier's own artwork. | Origin and permission for each, or replacement |
| L2 | **47 controller drawings** (`device-svgs`, 69 MB, most of the program's size) | **Blocker** | The same commit, no source or licence. Similar drawings exist in EDRefCard. | As L1 |
| L3 | FDevIDs tables without a licence file; Coriolis statistics that are Frontier's data | Decision | Attributed; origins pinned in `upstream-sources.lock.json` | Ask EDCD, or accept with attribution as other community tools do |
| L4 | **Voice recordings** (`game_voicelines`, 71 MB) in the public repository | Decision | No ERIDION program contains them, and the source archives leave them out. They look like the game's own voice. | Remove from the repository, or clear them |
| L5 | Trademark and look | Decision | "ERIDION" has not been searched for as a mark. Every page says that Frontier does not endorse it. | A name search; Frontier's media rules for fan projects |
| L6 | GPL-3.0 as a whole | Met | Sources of the commit, the pinned interface and all libraries are offered beside the downloads. Third-party notices are made from what is really linked; a missing licence text stops the release. `@swc/helpers` publishes no licence text; its declared MIT terms are quoted. | Review `THIRD-PARTY-NOTICES.txt` once |
| L7 | Microsoft's WebView2 installer inside ERIDION's installer | Decision | Unchanged and signed by Microsoft, whose documentation describes this way of distributing it. | Confirm Microsoft's current terms |

## 3. Security

| # | Item | Kind | What is known | Needed |
| --- | --- | --- | --- | --- |
| S1 | Go 1.26.10 with five known `net/http` vulnerabilities, in the accepted build | **Fixed here** | Go 1.27.5 and `govulncheck`: none that ERIDION calls. | A physical check, because the compiler changed |
| S2 | **Next.js 12.3.7** (critical advisories) and PostCSS | Accepted risk? | They concern Next's server and builds with hostile input. ERIDION ships only static files made from its own source (`docs/maintenance/dependency-triage-2026-11.md`). Next 12 gets no more fixes. | Accept for the first release and plan the migration |
| S3 | **LAN displays use plain HTTP** | Accepted risk? | Somebody in the same network can read the traffic and take over a display's session. Displays cannot reach settings, sign-ins or updates, but can press the enabled game controls. | Accept and say so on the download page, or make encrypted displays the default first |
| S4 | No independent review of the update system | Decision | Written and tested here only. The cryptography is go-tuf's. | A second reader for `go/internal/update` and the key ceremony |
| S5 | `main` is unprotected; workflow actions are partly pinned to tags | Decision | Read access only, no secrets, but a changed action could alter a candidate. | Protect `main`, require checks, pin actions by commit |
| S6 | Candidates are not reproducible byte for byte | Accepted risk? | Archives are; the Windows installer and the linked C code are not proven to be. The provenance record is not signed. | Accept, or add GitHub attestations (public log entries) |
| S7 | Provider findings of the G3G and G4G audits | Closed there | The correction documents record each as fixed. | None known open. A final review of the whole release range is recommended. |

## 4. Credentials and privacy

| # | Item | Kind | What is known | Needed |
| --- | --- | --- | --- | --- |
| C1 | Sign-ins and keys | Met | Windows: DPAPI. Linux: AES-GCM with a key in the Secret Service; without one, nothing is stored. Never in logs, copies made before updates, or the browser. | — |
| C2 | **Privacy notice** | **Blocker** | There is none. The website will see addresses of players who check for updates (on by default) and load maps; each allowed service sees the address and the disclosed game data. | A short notice on the site and in the launcher |
| C3 | Copies of the database before each conversion are never deleted | Decision | They hold the full history and grow (`docs/maintenance/migration-backups.md`). | Keep, or offer to delete old ones |
| C4 | An Inara key was visible in a screenshot sent on 22 December | Maintainer | — | Create a new one |

## 5. Signing and hosting

| # | Item | Kind | Needed |
| --- | --- | --- | --- |
| H1 | **No production update keys** | **Blocker** for updates | Key holders, storage, [ceremony](key-ceremony.md), embedded root. Programs released before that can never update themselves. |
| H2 | **No code-signing certificate** | **Blocker**, or explicit acceptance of Windows' warnings | [authenticode.md](authenticode.md) |
| H3 | **Hosting** not prepared | **Blocker** | Space, bandwidth (about 70 MB for each update and player), the configuration in [hosting.md](hosting.md), a staging host, backups, monitoring of the 14-day timestamp |
| H4 | Who refreshes the timestamp every 14 days | Decision | A person or a separate computer. Longer validity is easier and hides an attack longer. |
| H5 | **Version number** of the first release | Decision | 2.2.0 comes from DAEDALUS. |
| H6 | Manual start of the candidate workflow | After merging | GitHub offers it only for workflows on `main` |

## 6. Physical acceptance

`36c798b` is physically accepted. This candidate changes the compiler, adds the updater and installs under a new path, so it needs its own acceptance. The list is in [verification.md](verification.md#physical-checks).

## Decisions requested

1. P1: automation in the public release: ask Frontier first, leave it out, or carry the risk?
2. P2–P4: may the inquiries be sent, and what does a release contain until they are answered?
3. L1, L2, L4: replace, clear or remove the pictures, drawings and recordings?
4. H1, H4: who holds which key, and who refreshes?
5. H2: certificate and published name, or an unsigned first release?
6. H3: where is staging, and who administers the site?
7. H5: the version scheme.
8. C2: text of the privacy notice.
9. S2, S3, S6: accept as published limits?
10. Appearance of the installers, the Updates section and the download pages.
