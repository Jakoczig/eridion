# Releases

How an ERIDION release is made, signed and published. **Nothing here has been published, and nothing publishes by itself.** The open decisions are in [blockers.md](blockers.md).

| Document | Content |
| --- | --- |
| [installers.md](installers.md) | Installers, portable files, supported systems, what an installation consists of |
| [update-architecture.md](update-architecture.md) | How updates are found, verified, installed and undone |
| [key-ceremony.md](key-ceremony.md) | Creating, using, rotating, revoking and recovering the signing keys |
| [authenticode.md](authenticode.md) | Windows publisher signatures, which are something else than update signatures |
| [hosting.md](hosting.md) | The static download site and its update repository |
| [verification.md](verification.md) | What is tested, where, and what is not |
| [blockers.md](blockers.md) | Release blocker register and decisions for the maintainer |

## Who may do what

| Step | Where | Authority |
| --- | --- | --- |
| Build a candidate from a reviewed commit | GitHub Actions, **Release candidate**, started by hand | Anyone who may run workflows. It has read access only and no secrets. |
| Sign the Windows programs (Authenticode) | Maintainer's signing computer | Holder of the publisher certificate |
| Approve the release (`targets` role) | Maintainer's signing computer, offline | Holder of the targets key |
| Keep the repository fresh (`snapshot`, `timestamp`) | Maintainer's computer | Holder of those keys |
| Change any key (`root` role) | Offline | Two of three root key holders |
| Copy the prepared site to the web server | Maintainer | Access to the server |

The web server and GitHub hold no signing key. Taking over either of them is not enough to make an installation accept anything.

## Making a release

1. **Candidate.** Merge or choose the reviewed commit, and run *Release candidate* on its branch with the full commit SHA and a candidate number. A pull request that changes the release tooling runs the same workflow as a rehearsal. GitHub offers *Run workflow* only for workflows that are on the default branch, so starting it by hand works after this work has been merged to `main`.
2. **Test** the files of the artifact `release-candidate-<commit>` physically.
3. **Sign the Windows programs**, if there is a certificate ([authenticode.md](authenticode.md)). This changes the files, so the packages and installers are assembled again from the signed programs.
4. **Describe and approve** on the signing computer, with a clean checkout of the same commit (`go build ./cmd/eridion-release`) and the previous repository folder:

   ```sh
   eridion-release targets --repository updates --released 2027-01-31 --notes notes.md \
     --add eridion-V-windows-amd64.update.zip --add eridion-V-linux-amd64.update.zip
   eridion-release sign    --repository updates --file N.targets.json --key targets.key
   eridion-release refresh --repository updates --snapshot-key snapshot.key --timestamp-key timestamp.key
   eridion-release verify  --repository updates --root go/internal/update/trust/root.json
   ```

   `verify` reads the folder exactly as an installation does and opens every package.
5. **Prepare the site** in a staging folder and look at it:

   ```sh
   node scripts/release/site.cjs --files FILES --notes notes.md --date 2027-01-31 --repository updates --out site
   ```
6. **Publish** ([hosting.md](hosting.md)):

   ```sh
   node scripts/release/publish.cjs --site site --target MOUNTED_WEB_FOLDER --approve-production V
   ```

**Every 14 days** the timestamp expires. Run `refresh`, `verify` and `publish` again before that, also when nothing was released. Late refreshing harms nobody: installations keep working and say that the update information has expired.

## Withdrawing a release

`eridion-release targets --remove V`, then sign, refresh and publish. Installations stop offering the version. Those that already installed it stay on it: ERIDION never goes back to an older version because a server says so. Publish a corrected, higher version for them.

## Version numbers

Candidates are `2.2.0-rc.N`. `2.2.0` is inherited from DAEDALUS Terminal's `package.json`, not a choice for the first ERIDION release. The tools refuse to build anything but candidates until the maintainer has chosen the version scheme (`MILESTONE` in `scripts/build/go-build-identity.cjs` and the check in `scripts/release/assemble.cjs`). Whatever is chosen must be higher than every published candidate by semantic versioning, or candidates will not update to it.
