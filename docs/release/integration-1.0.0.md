# Integration with main for ERIDION 1.0.0

24 December 2026, branch `integration/1.0.0`. It joins `docs/release-day-1.0.0` (`ba7a0eb5`, the end of the development line) and `main` (`722e1f58`) in one merge commit with both as parents. Nothing here is released, signed or deployed.

**The program did not change by the merge.** `go`, `src`, `deploy`, `tests`, `scripts/release`, `scripts/build` and the installers are those of the development line, except for three `.bak` files that `main` had deleted, one test added here, and one browser suite that waits correctly (below). All 391 locked packages are the audited ones.

## What it contains

The line is one chain. Every pull request from #4 to #46, except #20, builds on one before it and is contained completely, and so is #2 at the bottom. `go/g4a-original-frontend-trial` has no pull request of its own and is contained too.

| Not contained | Why | Proposal |
| --- | --- | --- |
| #20 `go/g2n-real-data-galaxy` (1 commit) | An earlier attempt at the galaxy atlas. The line continued from its sibling #21; #22 brought the signed atlas from Galaxy Painter instead. It also names the former callback. | Close without merging |
| #1 `docs/maintenance-first-design` (3 commits), #3 `docs/performance-first-native-modules` (10 commits) | Design documents of 11 to 13 November for a plan that was carried out since. No code. | Close; the branches keep them |

`main` had five commits of its own since `06a69635` (5 May): a README for the preview, the cleaning up of inherited files, corrected package data, safer inherited workflows, and the plans of 22 November. All five are parents of this merge.

## The seven conflicts

| File | Development line | `main` | Resolution and reason |
| --- | --- | --- | --- |
| `.github/workflows/ci.yml` | Tests on both systems, security lint, `--ignore-scripts`, actions at fixed revisions, the exact source commit | Time limits, no stored credentials, cancelled duplicates, installation never skipped by a cache, a check that manifest and lockfile agree, fixed tool versions | **Both.** All jobs and protections of either side. Lint findings in inherited files are shown and do not block; before, `\|\| true` hid that there were any. Job names stay, because the recommended branch rules name them. |
| `.github/workflows/release.yml` | Deleted | Changed: no longer publishes, builds an unsigned installer of the inherited application | **Deleted.** The scripts it runs were removed in G5B, so it could only fail. It also ran install scripts and actions without fixed revisions, which a release test forbids. It remains complete in `main` at `722e1f58`. |
| `BUILD.md` | Building ERIDION from this tree, Go 1.27.5 | Building G3F from another branch, Go 1.26.10; much about the inherited application | **Development line, with what only `main` had:** needs at run time, separate profile and journal folder, start checks, the sandbox note for Ubuntu, running the inherited service, and where its installer can still be built. |
| `CONTRIB.md` | Kept, with a note on top | Replaced by `CONTRIBUTING.md` | **`CONTRIBUTING.md`, rewritten.** GitHub shows a file of that name. `main`'s text described G3F as another branch and listed as future what is done; its structure, rules and reasons are kept. The old file named the wrong place for the navigation. |
| `README.md` | ERIDION 1.0.0 in preparation | Development preview of 14 December, donations, more credits | **Development line, with** `main`'s donations (unchanged, compared by script), the credits it had and the other lacked, pairing, and sharing. Left out: links to the preview `e6f7d9c`. The remark that automated targeting is "not approved for public release" was left out as well, without authorization; G5D put it back ([decisions](decisions-o3-o7.md)). |
| `package.json` | 1.0.0, `eridion.org`, only the tools that are used | 2.2.0, GitHub as home page, Node.js `>=24 <25`, scripts of the inherited installer | **Development line, with `main`'s Node.js range.** All workflows use 24, and the earlier readiness review wanted the range adopted at this point. |
| `package-lock.json` | Audited, 391 packages | Inherited, 946 packages | **Development line**, with the same range in its header. No package differs. |

## What git joined silently and was wrong

| Place | Problem | Now |
| --- | --- | --- |
| `go-desktop.yml` | **Never ran for `main` after a merge.** Its `push` list has no `main`. | `main` is in the list |
| `ci.yml`, `go-desktop.yml`, `release-candidate.yml` | **A pull request into a branch that is not listed is skipped without a word.** This happened to #46. | `'**'`: any target. A test keeps it. |
| `resources/data/fandom/README.md` | Named `scripts/build/build-data.js`, which moved | `scripts/assets` |
| `docs/maintenance/development-tools.md` | Said that `@xmldom/xmldom` is in the lockfile; it is not | Corrected |
| `.env-example` | Offered signing options for a removed script | Only what the inherited service reads |
| `docs/maintenance/package-and-workflows.md`, `inherited-files-audit.md`, `docs/plans/README.md` | Describe `main` before the merge | A note on top |

## Found by CI on the candidate

The first full run (`ac1153ff`) passed on Linux and failed on Windows in `g2e-visual.cjs`: "Cannot read properties of undefined (reading 'click')". The program was not at fault. The suite saw the launcher's Settings button and pressed it in a second step; the launcher is replaced once while it connects, and in that moment the button did not exist. G5A had corrected the same mistake in the other suites (`fac780e2`), but this one had its own copy of the wait. It now uses the shared one, which waits for "SERVICE READY". No check was weakened or removed.

Noticed here and removed by G5D: `npm run clean`, which called a script that G5B had removed.

## The inherited application

Kept: the Node service, the Windows shell, their tests on both systems, and the check that the shell builds and starts. Not here any more, as decided in G5B: its packaging and the voice recordings. They remain in `722e1f58`. **Before merging, put a tag on that commit** (proposal: `legacy-daedalus-2.2.0`), so that nobody has to search for it.

## Gates that stay closed

- The production trust root (`trust/root.json`) is a pull request of its own, [#50](https://github.com/Jakoczig/eridion/pull/50). Without it a stable build refuses.
- Privacy notice: open until 30 December, then [approved](privacy.md).
- No workflow has a secret, a right to write, or a step that signs, publishes or deploys. Tests check it.
- Rollback protection, refusal of redirects and the update transaction are untouched.

## Order of merging

Use **merge commits everywhere**, never squash or rebase. The checkouts on CT 112 and the upgrade tests are bound to exact commits, and a squash would make the contained pull requests look unmerged.

**`eridion`**

1. Tag `722e1f58`. Set the branch rules for `main` ([security-review.md](security-review.md#recommended-repository-settings)), but "up to date" only after step 4.
2. Merge the integration pull request into `main`. It replaces merging #2 and #4 to #46 one by one. If one of them changes before, merge its branch into `integration/1.0.0` and run everything again.
3. Close what GitHub leaves open of #2 to #46, with a link to the integration. Delete no branch before that: GitHub would change the target of the next one.
4. Then #48, #49 (it contains the decisions on O3 and O7 and the approved privacy notice) and last, alone, #50 with the trust root. Each was made on top of the one before: change its target to `main` first ([release-day.md](release-day.md#a-before-the-day)).
5. `main` must then be the same as the head of #50, file for file. A trial of the four merges in a copy of the repository (30 December) gave exactly that. Go on with [release-day.md](release-day.md).

**`eridion-website`**

1. #1 at any time, independently.
2. #2, then #3 (change its target to `main` first), only on release day, after the downloads are online.

**`Eridion-Galaxy-Painter`** (not needed for the release)

1. #1 to #4 are one chain on top of `main`, without conflicts. Change the target of #4 to `main` and merge it; it contains the others. Then close #1 to #3.
2. Do not delete the branches, and do not move the checkouts on CT 112.
