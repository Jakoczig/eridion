# ERIDION: development recovery and release audit

24 December 2026. Audited: `integration/1.0.0` at `05340f91d7e28a8fba54ef60325fd443a36cd6dc` (PR #47), `eridion-website` #1 and #2, `Eridion-Galaxy-Painter` #1 to #4, and the public website as seen from outside.

Nothing was merged, closed, committed, pushed, deployed or signed during the audit. No defect was fixed.

> **About this copy.** The complete report, kept with the corrections that followed from it (G5D). Findings, evidence, severities and recommendations are as delivered. Three things differ from the delivered text:
>
> 1. **How independent the audit was.** The delivered report said that #45 to #47, the website and the Galaxy Painter changes had been checked by somebody who had not written them. **That was wrong.** The maintainer has stated that the same developer wrote the domain migration and the integration, and the rest has no known other author. The section below is corrected: all of it is self-review.
> 2. **Details of the maintainer's own network and of the live servers** are described in general terms, because this repository is public. These places are marked *[general]*.
> 3. **Notes in italics that begin with "G5D"** say what happened to a finding afterwards.
>
> It contains no credentials, addresses of private systems or personal data.

## Result in short

- **PR #47 is safe to integrate into `main`, with a merge commit, after the four steps in section 10.** The conflicts are resolved correctly, nothing that belongs in is missing, and the tested tree is the tree a merge gives.
- **ERIDION 1.0.0 is not ready to be released.** One user-visible defect should be corrected first (D1), the new domain has two address problems (D2, D4), and the permission for automatic route plotting is recorded as settled although it is not (D3).
- No way was found to bypass the update signatures, upload consent, sign-in protection or limits of paired displays.

## How independent this audit is

**It is a self-review. Nothing in it is independently verified.** The auditor, Claude Code, is also the developer of what was audited: the program, the update system and the installers (#44 and earlier), the domain migration (#45), the release-day documents (#46), the integration (#47), the website changes (#1, #2) and the Galaxy Painter changes (#1 to #4). An author who reads their own work critically can still overlook the same mistake twice.

| Kind of evidence | What it is worth | What it covers here |
| --- | --- | --- |
| **Self-review** | The author's reading and judgement | Every finding D1 to D18, every "no defect found", the assessments in sections 2, 4 and 6, and the recommendations |
| **Reproduced by running it** | The result is a fact that anybody can repeat, but the author chose what to run and wrote most of the tests | The table "verified by running" below |
| **CI evidence** | Ran on GitHub's computers, outside the author's control. The tests are the author's. | Everything on Windows, the browser suites, install, update and rollback, the hosting rehearsal |
| **Statements of others** | Facts from systems the author does not control | Public DNS and web answers, GitHub's settings, the vulnerability databases behind `npm audit` and `govulncheck` |
| **Independent verification** | Somebody else checks the work and the conclusions | **None.** Neither a person outside the project nor another reviewer has checked any part. |

An independent review is still missing, above all for the update system, the sign-in, the integration #47 and the upload consent.

## What the evidence is worth

| Class | Items |
| --- | --- |
| **Verified by running, by the author** | Ancestry and contents of all pull requests; the merge repeated; 261 service tests, 138 build tests, all Go tests, `go vet`, lints; the Go race detector over all packages, without a race; `govulncheck` (no called vulnerability); 53 Galaxy Painter tests; a Linux build of my own compared with CI; refusal of a stable build; the website helper run against a stand-in server; public answers of the website over IPv6 |
| **CI evidence only** | Everything on Windows: tests, build, installer, native window. Browser suites. Install, update and rollback from end to end. The hosting rehearsal. |
| **Could not be verified** | Whether `eridion.org` can be reached from outside over IPv4; proxy log settings; the inside of the server containers; the callback registered with Frontier |
| **Needs the maintainer or live systems** | Real Frontier sign-in, physical Windows and Linux checks, key ceremony, O3, O7, privacy notice |

---

## 1. Development since the last checkpoint

| Commit | PR | What |
| --- | --- | --- |
| `c9749a0` | #44 | Checkpoint: release hardening, candidate 1.0.0-rc.1 |
| `0ccb98c`, `9881138`, `e401737` | #45 | Move to `eridion.org`; a document count; a test for Windows line endings |
| `ba7a0eb` | #46 | Release-day checklist and draft notes. Documents only. |
| `ac1153f` | #47 | Merge of the development line with `main` (`722e1f58`) |
| `05340f9` | #47 | One browser suite waits until the launcher is connected |

`main` had five commits of its own since May: documents, cleaning up, package data, workflows. All are included.

From the checkpoint to #47, 67 files changed. In the program itself only the address, its tests and the dates and names in the privacy notice changed. Against `main` it is 612 commits and 2,104 files.

#44 is no longer marked as a draft. I did not change that.

## 2. Assessment of the work after the checkpoint

**Good.**

- The address exists once in the program (`go/internal/site/site.go`). The sign-in uses the same value for authorization and code exchange. A test lists every file that may still name the old domain.
- The old host keeps working, and redirects between the hosts are refused, as the existing builds need.
- The merge kept the stricter side of each conflict: pinned actions, `--ignore-scripts`, exact source commits, time limits.
- It found and closed two real CI gaps: the desktop workflow did not run for `main`, and pull requests into unlisted branches were skipped silently.
- The change in `05340f9` corrects a race in the test. It removes no check.
- Open decisions were left open in the documents, except for D3.

**Not good.**

- #46 ran without any CI. Its content was tested later as part of #47.
- The warning in `main`'s README that automated targeting is "not approved for public release" was left out in the merge while the question was still open (D3).
- The redirect of `www.eridion.org` was described as existing but not checked; it does not exist (D4).

**Tests.** I compared all tests since the physically accepted commit `36c798b`. I found no assertion weakened to hide a defect. The changed ones are documented: a 1-pixel tolerance for window sizes, a transition measurement, the number of settings tabs, names and domain texts. In my local runs four tests were skipped: the Linux password store, two live atlas checks and a performance baseline.

## 3. Defects and security findings

Severity: **P0** stops publication, **P1** correct before 1.0.0, **P2** correct around the release, **P3** later.

No P0 defect was found in the code. What stops publication are the open decisions and keys in section 7.

### P1

**D1. Display settings are lost at every restart of ERIDION.**
- Affected in ERIDION's own windows: theme colours, visible tabs, notification switches, LandingPad switch, automatic exploration switching, last page. Accounts, routes, wish lists and history are stored elsewhere and are not affected.
- Evidence: `scripts/build/g4j/display-prefs.js:73` keeps them in the browser's `localStorage`, which belongs to one address including its port. `go/internal/webapp/server.go:141` opens a random port at each start. Two starts with the same profile gave ports 45585 and 37171.
- `docs/handoffs/g4i-final-corrections.md` promises that they survive "host or ERIDION restarts". The test for it (`scripts/testing/g4j-display-visual.cjs`) reopens windows against the same running server and cannot notice this.
- I could not watch it in a real window here. **To confirm:** change a theme colour, quit ERIDION, start it again.
- Paired displays use a fixed port and are not affected.
- Correction: remember the port in the profile and try it first, or keep these settings in the profile. Add a test with a real restart.
- *G5D: confirmed in the real window, corrected and tested. Two further causes were found: [G5D](../../handoffs/g5d-audit-remediation.md).*

**D2. `eridion.org` has no IPv6 address, and it could not be reached from the network of the audit.** *[general]*
- Evidence: public DNS gives one A record and no AAAA for `eridion.org`; the old host has both.
- Effect: where only IPv6 leads to the server, new builds cannot open the page that returns from the Frontier sign-in, load maps or look for updates. A sign-in test there would fail for network reasons.
- Whether other people can reach it over IPv4 is **unknown**.
- Correction: add the AAAA record and keep it current as for the old host. Then test from a mobile network, with IPv4 and IPv6.

**D3. The permission for automatic route plotting is recorded as settled.**
- Evidence: `docs/release/blockers.md`, "Closed", P1: "Frontier's consent, Maintainer confirmed". `docs/release/decisions-o3-o7.md` says no copy exists and its scope is unknown, and your present message calls it unresolved.
- The first launch still says that the policy is not settled, while `README.md`, `docs/release/notes-1.0.0.md` and website #2 describe the feature without that remark.
- Correction: reopen P1 in the register, tied to O7, and make all four texts follow your decision. The feature stays; it is off until a player sets it up.
- *G5D: P1 is open again and the warning is back in the README. The wording waits for the decision.*

### P2

**D4. `https://www.eridion.org` does not redirect.** It answers 200 and serves the site itself. `docs/release/domain-migration.md` expects 301 or 308. The sign-in is not affected. Correction: a redirect in the proxy, only for `www`. The old host must not be redirected.

**D5. The GitHub repository is not protected.**
- `main` has no protection and there are no rulesets.
- The default workflow token may write, and Actions may approve pull requests. The present workflows limit themselves to reading, but a new one without that line could write.
- Correction: the settings in `docs/release/security-review.md`, before the merge.
- *G5D: proposal in [actions-permissions.md](../../release/actions-permissions.md). No setting was changed.*

**D6. Private security reports are switched off.** `README.md` and the new website send people to "Report a vulnerability", which GitHub does not offer here. Correction: switch on *Private vulnerability reporting*.

**D7. The proxy may log sign-in codes.** The callback address contains a short-lived code. The website itself turns logging off; the proxy in front could not be checked. A code alone is of little use, because the program's PKCE secret is also needed. Correction: compare both proxy hosts as described in `domain-migration.md`, step 1.

**D8. The website repository has no CI.**
- Its deployment helper decides what goes live, but no automated test covers it. I ran the helper of #2 against a stand-in: it refused a draft notice, restored the old site when downloads were missing, deployed, and rolled back correctly.
- Correction: keep these four cases as a test, and make sure that the server uses this version of the helper before the release-day deployment. *[general]*

**D9. Unsupported parts of the build.** `npm audit` reports 1 critical (Next.js 12) and 3 moderate entries (axios, glob, minimatch). Next.js only writes files here; no Next server is distributed. axios belongs to the inherited service. Accepted for 1.0.0; plan a replacement.

### P3

| # | Finding | Evidence | Correction |
| --- | --- | --- | --- |
| D10 | `npm run clean` calls a script that no longer exists | `package.json` | Remove it. *G5D: removed; a test checks all scripts.* |
| D11 | Every pull request builds "1.0.0-rc.1", so several different builds have the same number | `release-candidate.yml`, job `request` | Name the commit in all acceptance records; use 2 or higher next |
| D12 | If the map settings file is damaged, the date of the newest map seen is forgotten. An older signed map that has not expired would then be accepted. The "preserved" file is overwritten at the next save. | `go/internal/atlas/manager.go`, `newManager`, `Check` | Keep a copy; take the date from the installed map |
| D13 | If the installed program is damaged and an update is interrupted at one moment, recovery takes the older previous version before the verified new one. *From reading.* | `go/internal/update/apply.go`, `exchange`, `repair` | Prefer the new version when the current one was set aside as damaged |
| D14 | Hashes of some build inputs differ between Windows and Linux because of line endings | Provenance files of the candidate | Hash the content stored in git |
| D15 | ERIDION's own pages have no content security policy; the website sends no HSTS header | `go/internal/webapp`, public answers | After 1.0.0 |
| D16 | The inherited Windows shell looks for updates of the original DAEDALUS and can download them without a signature | `src/app/updater.go:20` | It is not distributed. Say so, or switch the check off. |
| D17 | The bundled wiki archive appears to contain e-mail addresses of its authors. It is public in the repository. | `resources/data/fandom/…-current.xml` | Decide whether the full archive is still needed |
| D18 | Small outdated statements: state of the register, GitHub's website field, #47 not named | `docs/release/blockers.md`, `domain-migration.md`, `release-day.md` | Correct with D3. *G5D: corrected.* |

### Areas read without a new defect

- **Frontier sign-in:** PKCE, single-use random state compared in constant time, five-minute limit, return only to this computer, tokens in the system's password store.
- **Updates:** signatures, expiry, fixed file list, sizes and hashes checked before and after unpacking; no lower version; no redirect to another host; automatic return to the previous version.
- **Uploads:** nothing leaves without the permission and a confirmation for that game session. Old or replayed records, another commander, a wrong clock or 15 minutes without activity stop it.
- **Paired displays:** only fixed lists of commands, checked against what the server knows. Settings, keys and consent stay in the launcher. Ten pairing attempts per minute.
- **Auto-routing and ship switches:** one operation at a time; checks focus, commander, ship, system and key bindings before each input; stops on any change; never a flight control.
- **Sources:** Frontier, then journal, then others, as you decided. **Journal:** old records are never treated as live.
- **Secrets:** none found in the integrated tree. One private key in `tests/fixtures/tls` is test data.

## 4. Architecture and technical debt

1. **The interface is assembled by patches.** `scripts/build/*-stage.cjs` changes the original DAEDALUS pages by text replacement. It is tested and fails loudly, but few people could maintain it. This is the largest debt.
2. **Two applications in one repository:** the Go program and the inherited Node service with its shell. Keeping the second one is your decision; it costs dependencies and CI time.
3. **Next.js 12** has no support and is tied to point 1.
4. **Any program on the same computer can act as the owner** through the local address. This is documented (AUD-12) and also applies to other users of a shared computer.
5. **Paired displays use HTTP.** Accepted by you and stated publicly.
6. The branch lists in the workflows no longer have a function since `'**'` exists.

## 5. Missing or weak tests

| Gap | Evidence |
| --- | --- |
| Settings after a real restart (D1) | Only reopening against the same server |
| Native window code | 28.9 % statement coverage for `internal/desktop`; otherwise only smoke tests |
| Ship state, remote TLS, private files | 55.6 %, 58.0 % and 62.7 % by their own package tests; other packages' tests may cover more |
| Linux password store with a real service | Skipped; only the failure without the service is tested |
| Real answers of Frontier and other services | Imitated in all tests |
| Game input in the real game | Only your physical checks |
| Website and its helper (D8) | No CI |
| Real systems CT 111, proxy, second host | Only a rehearsal on a CI computer |

## 6. Risks of integration and deployment

| Check | Result |
| --- | --- |
| Conflicts | Repeated: exactly the seven named files, resolved as described |
| Pull requests contained | #2 and #4 to #46, except #20 |
| #1 and #3 left out | Correct: documents only |
| #20 left out | Plausible: a first attempt at the galaxy map, replaced by the signed atlas of #21 and #22. I compared purpose and files, not every function. |
| Tested tree equals merge result | Yes, because `main` is already an ancestor. True only while `main` does not move. |
| CI on `05340f91` | All 11 jobs successful in the first attempt |
| Inherited application | Tests pass, its service starts and answers here, the Windows shell builds and starts in CI |
| Release gates | No trust root exists and the notice is a draft. A stable build refuses both. |
| What a merge starts | Two workflows for `main`. No release, no deployment. |

Risks that remain:

- **Squash is allowed** in the repository. A squash would destroy the link to the 612 commits on which tests and checkouts rely.
- GitHub will not close #4 to #46 by itself, because they target other branches.
- `main`'s public README changes at the moment of the merge (D3).
- Builds that already exist can probably not start a *new* Frontier sign-in, because the registered address changed. Existing sign-ins should continue. Not verified.
- Files of CI runs can be downloaded by any signed-in GitHub user until they expire.

## 7. Release readiness

| Area | State |
| --- | --- |
| Code, tests and builds | Ready after D1 |
| Frontier sign-in with the new address | **Not proven** |
| Domain and proxy | **Not ready**: D2, D4, D7 |
| O3, pictures of the game | **Open, yours** |
| O7, automatic route plotting | **Open, yours** |
| Privacy notice | **Open, yours**: operator, contact, proxy logs, error logs, legal basis, authority |
| Keys | **Open, yours**: none exist. The rehearsal comes first. |
| CT 111 for downloads and updates | Prepared, not installed |
| Physical checks | Accepted at `36c798b`. Not done for 1.0.0, the installers or the new domain. |

**Overall: not ready for publication; ready for integration.**

## 8. Remediation plan, for your approval

| Priority | What | Who |
| --- | --- | --- |
| **P0** | O3, O7, privacy notice, key ceremony, setting up CT 111 | You |
| **P1** | D1 with a restart test, as its own small pull request | Developer |
| **P1** | D2, then the sign-in test from outside your network | You |
| **P1** | D3 and D18: correct the register and texts after your decision on O7 | You decide, developer writes |
| **P2** | D4 to D7: redirect, repository protection, security reports, proxy logs | You |
| **P2** | D8: test for the website helper | Developer |
| **P2** | Outside review of the update system | You |
| **P3** | D10 to D17, debt of section 4, D9 | Developer, after 1.0.0. D10 can go with D1. |

All of this fits the feature freeze.

## 9. Order of integration and release

1. Correct the GitHub settings (D5, D6) and tag `722e1f58`.
2. Merge **#47 into `main` with a merge commit**. Wait until both workflows pass on `main`.
3. Close #1, #3, #20 and the contained pull requests. Do not delete branches before that.
4. Website #1 can be merged at any time. Painter: change the target of #4 to `main`, merge it, close #1 to #3. Leave the checkouts on CT 112 where they are.
5. Correct D2, D4 and D7. Test the sign-in with a build that uses the new address.
6. Merge separately into `main`: D1, the results of O3 and O7 with D3, and the approved privacy notice.
7. Key rehearsal, ceremony, then the trust root in a pull request of its own.
8. Build a candidate with number 2 or higher; physical checks on Windows and Linux.
9. Release day by `docs/release/release-day.md`: downloads, updates, then website #2.

The old host answers by itself throughout.

## 10. Recommendation on PR #47

**Yes, integrate it, if:**

1. `main` is still at `722e1f58`. Otherwise merge it into the branch and run everything again.
2. `722e1f58` has a tag and the branch protection is set.
3. It is a merge commit, never a squash or rebase.
4. You accept that the public README then describes auto-routing without the earlier warning, or have that sentence put back first.

D1 to D4 do not have to hold up the merge, because it publishes no program. They do hold up the release.

## Notes on the method

- While testing the website helper, my first attempt still used the helper's built-in destination, a system in the maintainer's network. One read request went to it and got no answer. Nothing was changed; the later runs used a local stand-in. *[general]*
- Coverage was measured on Linux, per package, without `webapp`, `history` and `gamestate`.
- The Windows results are those of GitHub's computers. I have no Windows computer here.
