# Release day: ERIDION 1.0.0

One list for the application, the website, the atlas, the signed files, the updates and the way back. Prepared on 24 December 2026, last revised on 30 December. A ticked line is done; nothing else has been done. The linked documents have the details. **Stop at any line that does not give the expected result.**

Pull requests: application [#47](https://github.com/Jakoczig/eridion/pull/47) (integration, contains #44 and #45), [#48](https://github.com/Jakoczig/eridion/pull/48), [#49](https://github.com/Jakoczig/eridion/pull/49) and [#50](https://github.com/Jakoczig/eridion/pull/50) (trust root only), each on top of the one before; website `eridion-website` #1 (domain, at any time), #2 and #3 (**only in step D**), atlas `Eridion-Galaxy-Painter` #4.

## One build, three places

1.0.0 is built **once**, in step B. Every place gets files of that one run; nothing is built, packed or signed again for a place.

| Place | Gets | Tied to the build by |
| --- | --- | --- |
| Update server, `eridion.org/updates/` | The two `.update.zip` | The list signed with the `targets` key names size and SHA-256 of both; step B compares them with the run's `SHA256SUMS` |
| Official website, `eridion.org/releases/1.0.0/` | 11 files and their page | `publish.cjs` makes the page again from `release.json` and checks every file |
| GitHub release `v1.0.0` | The same 11 files | Step D compares both places from outside |
| Pages of the website | Links only | The helper reads `deploy/approved-release.sha256` and refuses if either place offers anything else |

The update packages hold the same program as the installers and portable files, in another wrapping. `approved-release.sha256` is made in step D from the real files. **It does not exist before, and nobody writes one in advance**: without it the helper refuses, as it should.

## A. Before the day

**Decisions, only yours**

- [x] Privacy notice approved on 30 December, without a postal address ([privacy.md](privacy.md)).
- [x] Pictures of the game (O3) and automatic route plotting (P1 and O7), decided on 26 December: [decisions-o3-o7.md](decisions-o3-o7.md). First launch, installers, README, release notes and website say the same; a test compares them.
- [x] GitHub: *Issues* and *Private vulnerability reporting* are on (O8, 30 December).
- [ ] Release notes: read and correct [notes-1.0.0.md](notes-1.0.0.md). At most 12 lines of 240 characters.
- [ ] Release date. Not the 2nd of a month: the atlas is generated that night.

**Infrastructure and sign-in, by the maintainer**

- [ ] `eridion.org` answers and `www.eridion.org` redirects to it as [domain-migration.md](domain-migration.md#deployment) says; callback queries are not logged.
- [ ] CT 111 reaches the internet by HTTPS: `curl -sSo /dev/null -w '%{http_code}\n' https://github.com/Jakoczig/eridion` prints 200. In step D the website's helper loads the release from GitHub, which redirects to a storage host of its own.
- [ ] A real Frontier sign-in with a build of #45 succeeds.
- [x] CT 111 is set up with the reviewed program and units and both renewal keys; the trial opened both ([ct111.md](ct111.md), steps 1 to 3; maintainer confirmed, 30 December). The timers stay off until step C.
- [ ] A restore from a backup of CT 111 was tried.

**Keys** ([key-ceremony.md](key-ceremony.md))

- [x] Rehearsal, then the ceremony. Every copy of every key was opened once. (Maintainer confirmed, 30 December.)
- [x] `trust/root.json` is in a pull request of its own (#50) and was reviewed. Its SHA-256 is `6f00a35546704e0c61a2c182bed2394506c5abbca1688dc0b03187be883dfc4f`, the same as the ceremony's `1.root.json`.

**Merge into `main`** ([integration-1.0.0.md](integration-1.0.0.md#order-of-merging)), after the final authorization (O6)

- [ ] Tag the last state of `main`, and set the branch rules, but **not yet** "require the branch to be up to date": GitHub would ask to update #48 to #50 after each merge, and their reviewed commits would change.
- [ ] #47, #48, #49, #50, in this order and each **with a merge commit**: the head is the reviewed commit and its checks are green; *Ready for review*; for #48 to #50 change the target to `main` first; merge. Delete no branch before all four are in.
- [ ] `main` is now exactly what was reviewed. The first command must print nothing, the second the SHA-256 above:

  ```sh
  git fetch origin && git diff --stat HEAD_OF_50 origin/main
  git show origin/main:go/internal/update/trust/root.json | sha256sum
  ```
- [ ] The push to `main` ran *CI* and *ERIDION Go desktop* again, green for the last commit. Now switch on "require the branch to be up to date".
- [ ] *Actions* now offers **Release candidate** › *Run workflow*; before the merge it cannot.

**Last candidate**

- [x] Windows: 1.0.0-rc.1 of `6b457ea0`, with the production root, is installed and passed the checks given to the maintainer. It says that updates cannot be checked, because the repository is still empty (404 for `timestamp.json`). That is expected.
- [ ] Linux: files, build record and `./install.sh --check` passed. **Still open: the program on a Linux desktop** ([verification.md](verification.md#results-for-the-last-candidate)).
- [ ] **Leave this candidate installed on both**: in step C it proves the update to 1.0.0.
- [ ] Since that candidate only documents, tests, the release notes and the state and date of the privacy notice changed. This must list `src/client/data/privacy-notice.json` and nothing else; otherwise build and try a candidate with the number 2 from `main` first:

  ```sh
  git diff --stat 6b457ea0 origin/main -- go src scripts resources deploy package.json package-lock.json ':!*_test.go'
  ```
- [ ] From here on nothing changes in `main` until the release is built.

## B. Build and sign

- [ ] Run **Release candidate** on `main` with the full SHA of its last commit and `release` instead of a number. This way of starting it is new: it could not be tried before the merge. If it fails, nothing is public; correct it and start again. Note SHA and run.
- [ ] Download `release-candidate-<SHA>` and `maintainer-tools-<SHA>` the same day; they expire. Compare all checksums. Keep a copy outside GitHub.
- [ ] `provenance-windows.json` and `provenance-linux.json` name version 1.0.0, this SHA, and `as embedded in this revision` for the trust.
- [ ] Install the final files once on Windows and Linux. The version is 1.0.0 without an addition.
- [ ] Windows publisher signature: decided as **unsigned** ([authenticode.md](authenticode.md)). The download page says so by itself. With a certificate, sign before the next line.
- [ ] On the signing computer, offline, in a checkout of that SHA, with `DATE` as the day of release. `updates/` is the folder of the ceremony and holds only `metadata/1.root.json`, so the first list has the number **N = 1**:

  ```sh
  eridion-release targets --repository updates --released DATE --notes docs/release/notes-1.0.0.md \
    --add files/eridion-1.0.0-windows-amd64.update.zip --add files/eridion-1.0.0-linux-amd64.update.zip
  eridion-release sign --repository updates --file N.targets.json --key targets.key
  node scripts/release/site.cjs --files files --notes docs/release/notes-1.0.0.md --date DATE --repository updates --out site
  ```
- [ ] The update packages are those of the run. This must print two lines, and the folder must hold two files:

  ```sh
  V=1.0.0
  grep "  eridion-$V-.*\.update\.zip$" files/SHA256SUMS | while read -r sum name; do
    cmp "files/$name" "site/updates/targets/releases/$V/$sum.$name" && echo "$name: same build"
  done
  ls site/updates/targets/releases/$V
  ```
- [ ] Put the `targets` key away again. No root or `targets` key ever goes to a container.
- [ ] Look at a staging copy ([ct111.md](ct111.md#4-publish-a-release)): both systems, checksums, "not signed by a publisher", sources, notes.

## C. Downloads, then updates

- [ ] Snapshot or backup of CT 111. It is for accidents with the container, not the way back for a release (see E).
- [ ] The program and units in CT 111 stay as they are if this prints nothing. Otherwise install both from `maintainer-tools-<SHA>` first ([ct111.md](ct111.md#2-install)):

  ```sh
  git diff --stat 6b457ea0 SHA -- go/cmd/eridion-release go/internal/releasetool go/internal/update go/go.mod deploy/ct111 ':!*_test.go'
  ```
- [ ] Copy `site/` to `incoming/`, and beside it `scripts/` and `package.json` of the released commit: `publish.cjs` needs them. Then in CT 111 as root (`node --version`: 20 or later):

  ```sh
  cd /srv/eridion-release/incoming
  node scripts/release/publish.cjs --site /srv/eridion-release/incoming/site --target /srv/eridion-release/site --approve-production 1.0.0
  ```
- [ ] From outside, `https://eridion.org/releases/1.0.0/` opens; download every file and compare it with `SHA256SUMS`.
- [ ] **Offer the version to installations:**

  ```sh
  systemctl start eridion-accept@N && systemctl start eridion-check && systemctl status eridion-check --no-pager
  systemctl enable --now eridion-renew.timer eridion-check.timer; systemctl list-timers 'eridion-*'
  ```
- [ ] What is offered is the released commit. Two lines, Windows and Linux, both with 1.0.0 and the first 12 digits of the SHA:

  ```sh
  /usr/local/lib/eridion-release/eridion-release verify --repository /srv/eridion-release/site/updates --root /etc/eridion-release/root.json
  ```
- [ ] The installed candidate finds 1.0.0, downloads, installs, restarts and says so. On Windows **and** Linux. This is the first proof of the live update path.
- [ ] A new installation of 1.0.0 says that it is up to date. A portable candidate opens the download page.
- [ ] `journalctl -p err -t eridion-alert` is empty. Alerts are not sent anywhere: put a weekly look into the calendar ([ct111.md](ct111.md#5-what-runs-by-itself)).

## D. GitHub release, website and README

In this order: no page may link to a file that is not there yet.

- [ ] Tag `v1.0.0` on the exact SHA of step B. No workflow reacts to it.
- [ ] Prepare the texts from the `site/` folder of step B, in a checkout of that commit. It stops unless files, `SHA256SUMS`, `release.json`, both records and the page describe exactly one release, and the page and the list are exactly those that follow from `release.json`:

  ```sh
  node scripts/release/github.cjs --site site --version 1.0.0 --out github --readme README.md
  ```
- [ ] Create the release as a **draft** with the text `github/release.md` and the **11 files** that the command printed: everything in `site/releases/1.0.0/` except `index.html`. Not the workflow's artifact, which also has the update packages. For example:

  ```sh
  cd site/releases/1.0.0
  gh release create v1.0.0 -R Jakoczig/eridion --draft --verify-tag --title "ERIDION 1.0.0" --notes-file ../../../github/release.md SHA256SUMS release.json provenance-*.json eridion-1.0.0-*
  ```
- [ ] Look at the draft, then publish it. If the repository offers *immutable releases*, switch that on first.
- [ ] Both places offer the same files. On any computer, in an empty folder, without being signed in:

  ```sh
  ( set -e; V=1.0.0
  for at in "eridion.org/releases/$V" "github.com/Jakoczig/eridion/releases/download/v$V"; do
    mkdir "${at%%/*}"; cd "${at%%/*}"
    curl -fsSLO "https://$at/SHA256SUMS"
    for name in release.json $(cut -c 67- SHA256SUMS); do curl -fsSLO "https://$at/$name"; done
    sha256sum --check --strict --quiet SHA256SUMS; cd ..
  done
  diff -r eridion.org github.com && echo "both places have the same files" )
  ```
- [ ] `site/privacy.html` in `eridion-website` #3 was already made from the approved text. Make it again from the released commit; the command must print `approved; open: nothing`, and `git diff` in the website must show nothing:

  ```sh
  node scripts/release/privacy.cjs --out ../eridion-website/site/privacy.html
  ```
- [ ] In the same pull request, name the approved release. On the signing computer, from the `site/` folder of step B and **not** from the server; then compare `revision` in its `release.json` with the SHA of step B. The four lines are the two records, the page and the list of releases:

  ```sh
  ( cd site && sha256sum releases/1.0.0/SHA256SUMS releases/1.0.0/index.html releases/1.0.0/release.json releases/index.html ) > approved-release.sha256   # commit as deploy/approved-release.sha256
  ```
- [ ] Merge #1 (if still open), then #2, then #3, each with a merge commit. #3 is on top of #2: change its target to `main` after #2 is in.
- [ ] In CT 111, install the helper **of #3** by hand, then deploy. It refuses a draft notice and every link to another version or to a workflow artifact, checks that `eridion.org` and the GitHub release offer exactly the approved files before it changes anything, prints the revision, and restores the old site if a later check fails:

  ```sh
  git -C /opt/eridion-website fetch origin main
  git -C /opt/eridion-website show FETCH_HEAD:deploy/eridion-web-deploy > /root/eridion-web-deploy.new
  sha256sum /root/eridion-web-deploy.new     # as reviewed
  install -m 755 /root/eridion-web-deploy.new /usr/local/sbin/eridion-web-deploy
  /usr/local/sbin/eridion-web-deploy
  ```
- [ ] Home page, both download buttons, documentation and privacy page, on a computer and a phone. Then one more Frontier sign-in.
- [ ] README: replace it by `github/README.md` in a small pull request. Only the list of downloads differs. GitHub › *About*: `https://eridion.org/`.
- [ ] Close the merged milestone pull requests that GitHub did not close by itself. Repository settings: [security-review.md](security-review.md#recommended-repository-settings).

## Galaxy Painter

Nothing is published or changed for the release. The atlas has its own key, schedule and way back.

- [ ] On the Proxmox host, from a copy of #4. Not from the pinned checkouts in CT 112, and do not move those:

  ```sh
  bash deploy/pve-accept-static-hosting.sh && bash deploy/pve-accept-spatial-hosting.sh
  ```
- [ ] `expires_at` in `/atlas/latest.json` and `/atlas/spatial/latest.json` is well after the release. A pointer lasts 62 days; an expired one stops new downloads, while installed maps stay usable.
- [ ] `systemctl list-timers eridion-atlas.timer` in CT 112 shows the next 2nd at 03:00, and the last run succeeded.
- [ ] A new 1.0.0 installation downloads the Galaxy Map and one local region.

## E. The way back

Decide by what is wrong. A published version number is never used again: the correction is 1.0.1.

| Problem | Do |
| --- | --- |
| Found in A or B | Nothing is public. Correct, build again with the same number. |
| 1.0.0 must not spread | 1. `eridion-web-deploy --rollback`, and set the GitHub release back to *draft*, which ends its links (an immutable one has to be deleted) 2. `eridion-release targets --repository updates --remove 1.0.0`, sign, copy the new `N.targets.json`, `systemctl start eridion-accept@N` 3. `mv /srv/eridion-release/site/releases /srv/eridion-release/releases.withdrawn`, and take the downloads out of the README 4. Tell people. Those who have it keep it until 1.0.1. |
| 1.0.0 does not start for a player | The program restores the previous version by itself; by hand `ERIDION.exe --restore-previous` or `eridion-launcher --restore-previous`. After a new installation there is no previous version: install the correction over it. Data is kept. |
| Website wrong, program good | `eridion-web-deploy --rollback`. Downloads and updates are not touched. |
| Updates unreachable or unverifiable | Installations keep working and say so. `systemctl status eridion-check eridion-renew`. **Do not restore old metadata**: installations refuse lower numbers. If a backup had to be restored, continue above the last number with `renew --beyond` ([ct111.md](ct111.md#6-backup-and-recovery)). |
| A key is lost or stolen | [key-ceremony.md](key-ceremony.md#if-a-key-is-lost-or-stolen), at once for `targets` or two `root` keys |
| A bad atlas | Signed rollback in CT 112 with `production_publisher.py rollback` or `spatial_distribution.py rollback`. Never edit `latest.json`. |
| Frontier sign-in fails | Game data still comes from the journal. Compare the registered callback; do not change the website's return page in a hurry. |
| Domain | `eridion.org` is the only one. If it fails, nothing else serves the project: repair DNS, certificate or proxy. Installations keep working and say that updates cannot be reached. |

## F. Afterwards

- [ ] After 1 day: the journal (`eridion-alert`), disk, both timers, GitHub issues. After 14 days: the timestamp was renewed by itself.
- [ ] In the calendar: sign the release list again within **180 days**, the root within **1 year**.
- [ ] Backup of `site/` outside the container; keys and passphrases back in their places.
