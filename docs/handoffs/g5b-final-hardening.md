# G5B — Final release hardening for ERIDION 1.0.0

23 December 2026, on the branch of draft PR #44, on top of the approved `877b8d8`. Candidate **1.0.0-rc.1**. Nothing is merged, published, signed or deployed; no production key exists.

Start with the [blocker register](../release/blockers.md) and the [release documents](../release/README.md).

## Changed

| Area | What |
| --- | --- |
| Version | Own numbers from 1.0.0. The version told to services (EDDN, EDSM, Inara) is now the build's own; it was fixed at 2.2.0. One-time replacement of 2.2.0 builds by the installer. |
| Names | Window titles, launcher heading, package, file and artifact names without "experimental" and "preview"; README and BUILD.md describe ERIDION |
| Removed | Voice recordings (302 files), DAEDALUS packaging scripts and the tools only they used |
| Licences | A recorded origin for every distributed picture and font. **The ISC notice of ICARUS Terminal and the notices of EDRefCard and SrvSurvey were missing from all earlier builds** and are back. |
| Security | One audited set of build tools, no install scripts, fixed PostCSS, escaped journal text, pinned actions |
| Repeatable builds | Build ID and file times come from the commit; two builds on one computer give identical files |
| Hosting | `deploy/ct111`, with a renewal service that cannot publish |
| Privacy | One notice for launcher and website, a draft |

Visible differences for approval: the **Privacy** tab in the launcher's Settings, the website's privacy page, one line at the foot of the download pages, the text about unsigned files, new entries in Credits.

## Corrections of earlier statements

- The register said that engineer portraits and controller drawings had no recorded origin. Both have one: the credits of DAEDALUS Terminal, and a script beside the drawings.
- It said 47 drawings. There are 41; six files were scripts.
- "Development tools only" was too kind for the release build: it installed 55 packages with advisories, twice, and ran install scripts.

## Tests changed

| Test | Why |
| --- | --- |
| `release-tools.test.cjs`: final version numbers could not be built | The maintainer chose 1.0.0. Now: only on request, and not without trust root and approved privacy notice. |
| `go-build-identity`, `package-go-preview`: artifact names | "experimental-unsigned-preview" is gone; development builds say "development" |
| `g2p-visual.cjs`, `g2g-visual.cjs`: list and number of settings tabs | The new Privacy tab |
| `gameplay_parity_test.go`: the text by which it finds the list of requests | The message no longer says "offline preview" |
| `updates` tests and pictures: 2.2.0 and 2.3.0 | New numbers, same checks |
| `apply_test.go`, `update_test.go`: last argument of `Install` | `true`/`false` became three named answers |
| Removed: none | |

## Noticed, not changed

- The main window's display settings (theme, visible tabs) are kept in the web view under an address whose port is new at every start. From reading the code, they may not survive a restart of ERIDION on the main display; paired displays have a fixed address. This is how the accepted build works. Not verified, and not part of this round.
- The home page and `/docs.html` of the website still describe preview builds ([ct111.md](../release/ct111.md)).
