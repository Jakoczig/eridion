# Releases

How an ERIDION release is made, signed and published. **Nothing here has been published, and nothing publishes by itself.** What is still open is in [blockers.md](blockers.md).

| Document | Content |
| --- | --- |
| [installers.md](installers.md) | Installers, portable files, supported systems, what an installation consists of |
| [update-architecture.md](update-architecture.md) | How updates are found, verified, installed and undone |
| [key-ceremony.md](key-ceremony.md) | Creating, using, rotating, revoking and recovering the signing keys |
| [authenticode.md](authenticode.md) | Windows publisher signatures, which are something else than update signatures |
| [hosting.md](hosting.md) | The static download site and its update repository |
| [ct111.md](ct111.md) | Installing and running both in the existing container |
| [domain-migration.md](domain-migration.md) | `eridion.org` as the only official domain: references, separating the former address, deployment and rollback |
| [privacy.md](privacy.md) | The approved privacy notice, and the decision about an address |
| [security-review.md](security-review.md) | Dependencies, targeted review, repository settings |
| [ASSETS.md](../licenses/ASSETS.md) | Origin and licence of every picture and font |
| [actions-permissions.md](actions-permissions.md) | What the workflows may do, and a proposal for the fewest rights |
| [verification.md](verification.md) | What is tested, where, and what is not |
| [blockers.md](blockers.md) | Release blocker register |
| [integration-1.0.0.md](integration-1.0.0.md) | Joining the development line and `main`: contents, conflicts, order of merging |
| [decisions-o3-o7.md](decisions-o3-o7.md) | Pictures of the game and automatic route plotting: the maintainer's decisions, with the evidence and options before them |
| [release-day.md](release-day.md) | Checklist for 1.0.0, from the decisions to the way back |
| [hotfix-1.0.1.md](hotfix-1.0.1.md) | The corrections of 1.0.1, what is left to check in the game, and what differs when it is published |
| [correctness-1.0.2.md](correctness-1.0.2.md) | The corrections and data of 1.0.2, what is left to check in the game, and defects that were found and not changed |

## Who may do what

| Step | Where | Authority |
| --- | --- | --- |
| Build a candidate from a reviewed commit | GitHub Actions, **Release candidate**, started by hand | Anyone who may run workflows. It has read access only and no secrets. |
| Sign the Windows programs (Authenticode) | Maintainer's signing computer | Holder of the publisher certificate |
| Approve the release (`targets` role) | Maintainer's signing computer, offline | Holder of the targets key |
| Keep the repository fresh (`snapshot`, `timestamp`) | CT 111, by itself | The renewal service. It cannot offer a new program. |
| Make a signed release list visible | CT 111, by hand | `root` of the container |
| Change any key (`root` role) | Offline | Two of three root key holders |
| Copy the prepared site to the container | Maintainer | Access to the container |

GitHub holds no key. The container holds the two renewal keys, which the web server cannot read. Taking over GitHub, the web server or the whole container is not enough to make an installation accept a program.

## Making a release

1. **Candidate.** Merge or choose the reviewed commit, and run *Release candidate* on its branch with the full commit SHA and a candidate number. A pull request that changes the release tooling runs the same workflow as a rehearsal. GitHub offers *Run workflow* only for workflows that are on the default branch, so starting it by hand works after this work has been merged to `main`.
2. **Test** the files of the artifact `release-candidate-<commit>` physically.
3. **Sign the Windows programs**, if there is a certificate ([authenticode.md](authenticode.md)). This changes the files, so the packages and installers are assembled again from the signed programs.
4. **Describe and approve** on the signing computer, with a clean checkout of the same commit (`go build ./cmd/eridion-release`) and the previous repository folder:

   ```sh
   eridion-release targets --repository updates --released 2027-01-31 --notes notes.md \
     --add eridion-V-windows-amd64.update.zip --add eridion-V-linux-amd64.update.zip
   eridion-release sign    --repository updates --file N.targets.json --key targets.key
   ```
5. **Prepare the site** in a staging folder and look at it:

   ```sh
   node scripts/release/site.cjs --files FILES --notes notes.md --date 2027-01-31 --repository updates --out site
   ```
6. **Publish** in the container, and accept the signed list by its number ([ct111.md](ct111.md#4-publish-a-release)).
7. **Offer the same files at GitHub**, then the website and the README ([release-day.md](release-day.md#d-github-release-website-and-readme)). Artifacts of workflow runs expire after 14 days and are never linked.

The container renews the dates every day. **Every 180 days** the release list must be signed again, also when nothing was released, and once a year the root. If that is late, installations keep working and say that the update information has expired.

## Withdrawing a release

`eridion-release targets --remove V`, then sign, copy and accept. Installations stop offering the version. Those that already installed it stay on it: ERIDION never goes back to an older version because a server says so. Publish a corrected, higher version for them.

## Version numbers

ERIDION has its own semantic versions since 23 December 2026: `1.0.0-rc.N` for candidates, `1.0.0` for the first stable release, `MAJOR.MINOR.PATCH` after it. The base is `version` in `package.json`; `-gXY` marks development builds.

**From 2.2.0 to 1.0.0.** Development builds carried DAEDALUS Terminal's 2.2.0, which compares as newer. None of them was published, and none can update itself (they have no trust root), so the change needs a new installer once. It recognises such a build by its number, its build record and its date (before 2027), asks *Replace the development build?*, and keeps the profile, which both use in the same format. `install.sh` asks too, or takes `--replace-development`. The updater has no such rule: nothing with a lower number is ever offered. The portable program is simply replaced. An old 2.2.0 *installer* started afterwards would install itself over 1.0.0, because it cannot know the new numbers: delete old installers.

**A stable version** is built with the word `release` instead of a candidate number, started by hand. It stops while the production trust root or an approved privacy notice is missing.

## Can a build be repeated?

Partly, and it is not claimed further. Every candidate run builds twice on the same computer, the second time without a cache, and lists which files are identical (`reproducibility/result.txt` in the evidence). In the runs for 1.0.0-rc.1 **all six files were identical on both systems**: installers, portable files and update packages. That was the same computer, compiler and system libraries each time. A different computer, compiler or system library can give other bytes, above all for the programs, which contain compiled C code. The checksums on the download page show that a file arrived unchanged; they do not prove from which source it was made. The provenance record says how it was made and is not signed.
