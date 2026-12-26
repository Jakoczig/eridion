# Release day: ERIDION 1.0.0

One list for the application, the website, the atlas, the signed files, the updates and the way back. Prepared on 24 December 2026; nothing here has been done. The linked documents have the details. **Stop at any line that does not give the expected result.**

Pull requests: application [#44](https://github.com/Jakoczig/eridion/pull/44) and [#45](https://github.com/Jakoczig/eridion/pull/45) (domain), both contained in the integration [#47](https://github.com/Jakoczig/eridion/pull/47), and the audit corrections on top of it (G5D); website `eridion-website` #1 (domain, at any time) and #2 (**only in step D**), atlas `Eridion-Galaxy-Painter` #4.

## A. Before the day

**Decisions, only yours**

- [ ] Privacy notice: six answers and approval ([privacy.md](privacy.md)). A stable version cannot be built without them.
- [ ] Pictures of the game (O3) and automatic route plotting (P1 and O7): [decisions-o3-o7.md](decisions-o3-o7.md). First launch, README, release notes and website then say the same.
- [ ] Release notes: read and correct [notes-1.0.0.md](notes-1.0.0.md). At most 12 lines of 240 characters.
- [ ] Release date. Not the 2nd of a month: the atlas is generated that night.

**Infrastructure and sign-in, by the maintainer**

- [ ] Both host names answer as [domain-migration.md](domain-migration.md#deployment) says; callback queries are not logged.
- [ ] A real Frontier sign-in with a build of #45 succeeds.
- [ ] CT 111 is set up ([ct111.md](ct111.md), steps 1 to 3 without the timers), with a tried alert and a tried restore.

**Keys** ([key-ceremony.md](key-ceremony.md))

- [ ] Rehearsal, then the ceremony. Every copy of every key was opened once.
- [ ] `go/internal/update/trust/root.json` is in a reviewed pull request of its own. The fingerprint was compared on two computers.

**Merge into `main`** ([integration-1.0.0.md](integration-1.0.0.md#order-of-merging))

- [ ] Tag the last state of `main` before the merge, and set the branch rules.
- [ ] Merge the integration pull request with a merge commit, all checks green on Windows and Linux. The conflicts are resolved in it.
- [ ] The push to `main` ran *CI* and *ERIDION Go desktop* again, green.
- [ ] Afterwards the results of O3 and O7, the privacy notice and the trust root, each as a small pull request into `main`.
- [ ] *Actions* now offers **Release candidate** › *Run workflow*; before the merge it cannot.

**Last candidate**

- [ ] Run it on `main` with the full SHA and the next candidate number (rc.1 exists, so 2 or higher). It contains the production root.
- [ ] Physical checks ([verification.md](verification.md#physical-checks)) on Windows and Linux. **Leave this candidate installed on both**: in step C it proves the update to 1.0.0.
- [ ] From here on nothing changes in `main` until the release is built.

## B. Build and sign

- [ ] Run **Release candidate** on `main` with the full SHA of the tested commit and `release` instead of a number. Note SHA and run.
- [ ] Download `release-candidate-<SHA>` and `maintainer-tools-<SHA>` the same day; they expire. Compare all checksums. Keep a copy outside GitHub.
- [ ] `provenance-windows.json` and `provenance-linux.json` name version 1.0.0, this SHA, and `as embedded in this revision` for the trust.
- [ ] Install the final files once on Windows and Linux. The version is 1.0.0 without an addition.
- [ ] Windows publisher signature: decided as **unsigned** ([authenticode.md](authenticode.md)). The download page says so by itself. With a certificate, sign before the next line.
- [ ] On the signing computer, offline, with `DATE` as the day of release:

  ```sh
  eridion-release targets --repository updates --released DATE --notes docs/release/notes-1.0.0.md \
    --add files/eridion-1.0.0-windows-amd64.update.zip --add files/eridion-1.0.0-linux-amd64.update.zip
  eridion-release sign --repository updates --file N.targets.json --key targets.key
  node scripts/release/site.cjs --files files --notes docs/release/notes-1.0.0.md --date DATE --repository updates --out site
  ```
- [ ] Put the `targets` key away again. No root or `targets` key ever goes to a container.
- [ ] Look at a staging copy ([ct111.md](ct111.md#4-publish-a-release)): both systems, checksums, "not signed by a publisher", sources, notes.

## C. Downloads, then updates

- [ ] Snapshot or backup of CT 111. It is for accidents with the container, not the way back for a release (see E).
- [ ] Copy `site/` to `incoming/`, then in CT 111 as root:

  ```sh
  node scripts/release/publish.cjs --site /srv/eridion-release/incoming/site --target /srv/eridion-release/site --approve-production 1.0.0
  ```
- [ ] From outside, `https://eridion.org/releases/1.0.0/` opens; download every file and compare it with `SHA256SUMS`. The former address serves the same page without a redirect.
- [ ] **Offer the version to installations:**

  ```sh
  systemctl start eridion-accept@N && systemctl start eridion-check && systemctl status eridion-check --no-pager
  systemctl enable --now eridion-renew.timer eridion-check.timer; systemctl list-timers 'eridion-*'
  ```
- [ ] The installed candidate finds 1.0.0, downloads, installs, restarts and says so. On Windows **and** Linux. This is the first proof of the live update path.
- [ ] A new installation of 1.0.0 says that it is up to date. A portable candidate opens the download page.
- [ ] The outside check of [ct111.md](ct111.md#5-what-runs-by-itself) runs daily on another computer.

## D. Website and repository

- [ ] In `eridion-website` #2, `site/privacy.html` is generated again from the released commit. The command must print `approved; open: nothing`.
- [ ] In the same pull request, name the approved release. On the signing computer, from the `site/` folder of step B and **not** from the server; then compare `revision` in its `release.json` with the SHA of step B:

  ```sh
  ( cd site && sha256sum releases/1.0.0/SHA256SUMS releases/1.0.0/release.json ) > approved-release.sha256   # commit as deploy/approved-release.sha256
  ```
- [ ] Merge #1 (if still open, with a merge commit), then #2.
- [ ] In CT 111, install the helper **of #2** by hand, then deploy. It refuses a draft notice, checks under both names that exactly the approved release can be downloaded complete before it changes anything, prints its revision, and restores the old site if a later check fails:

  ```sh
  git -C /opt/eridion-website fetch origin main
  git -C /opt/eridion-website show FETCH_HEAD:deploy/eridion-web-deploy > /root/eridion-web-deploy.new
  sha256sum /root/eridion-web-deploy.new     # as reviewed
  install -m 755 /root/eridion-web-deploy.new /usr/local/sbin/eridion-web-deploy
  /usr/local/sbin/eridion-web-deploy
  ```
- [ ] Home page, both download buttons, documentation and privacy page, on a computer and a phone. Then one more Frontier sign-in.
- [ ] Tag `v1.0.0` on the exact SHA of step B. No workflow reacts to it.
- [ ] README: remove "No stable version has been published yet" in a small pull request. GitHub › *About*: `https://eridion.org/`.
- [ ] Close the merged milestone pull requests that GitHub did not close by itself. Repository settings: [security-review.md](security-review.md#recommended-repository-settings).

## Galaxy Painter

Nothing is published or changed for the release. The atlas has its own key, schedule and way back.

- [ ] On the Proxmox host, from a copy of #4, for both names. Not from the pinned checkouts in CT 112, and do not move those:

  ```sh
  bash deploy/pve-accept-static-hosting.sh && bash deploy/pve-accept-spatial-hosting.sh
  ERIDION_HOST=eridion.fitoserver.org bash deploy/pve-accept-static-hosting.sh
  ERIDION_HOST=eridion.fitoserver.org bash deploy/pve-accept-spatial-hosting.sh
  ```
- [ ] `expires_at` in `/atlas/latest.json` and `/atlas/spatial/latest.json` is well after the release. A pointer lasts 62 days; an expired one stops new downloads, while installed maps stay usable.
- [ ] `systemctl list-timers eridion-atlas.timer` in CT 112 shows the next 2nd at 03:00, and the last run succeeded.
- [ ] A new 1.0.0 installation downloads the Galaxy Map and one local region.

## E. The way back

Decide by what is wrong. A published version number is never used again: the correction is 1.0.1.

| Problem | Do |
| --- | --- |
| Found in A or B | Nothing is public. Correct, build again with the same number. |
| 1.0.0 must not spread | 1. `eridion-web-deploy --rollback` 2. `eridion-release targets --repository updates --remove 1.0.0`, sign, copy the new `N.targets.json`, `systemctl start eridion-accept@N` 3. `mv /srv/eridion-release/site/releases /srv/eridion-release/releases.withdrawn` 4. Tell people. Those who have it keep it until 1.0.1. |
| 1.0.0 does not start for a player | The program restores the previous version by itself; by hand `ERIDION.exe --restore-previous` or `eridion-launcher --restore-previous`. After a new installation there is no previous version: install the correction over it. Data is kept. |
| Website wrong, program good | `eridion-web-deploy --rollback`. Downloads and updates are not touched. |
| Updates unreachable or unverifiable | Installations keep working and say so. `systemctl status eridion-check eridion-renew`. **Do not restore old metadata**: installations refuse lower numbers. If a backup had to be restored, continue above the last number with `renew --beyond` ([ct111.md](ct111.md#6-backup-and-recovery)). |
| A key is lost or stolen | [key-ceremony.md](key-ceremony.md#if-a-key-is-lost-or-stolen), at once for `targets` or two `root` keys |
| A bad atlas | Signed rollback in CT 112 with `production_publisher.py rollback` or `spatial_distribution.py rollback`. Never edit `latest.json`. |
| Frontier sign-in fails | Game data still comes from the journal. Compare the registered callback; do not change the website's return page in a hurry. The former callback works only if it is registered again. |
| Domain | Both names stay. Never redirect the former one. |

## F. Afterwards

- [ ] After 1 day: alerts, disk, both timers, GitHub issues. After 14 days: the timestamp was renewed by itself.
- [ ] In the calendar: sign the release list again within **180 days**, the root within **1 year**.
- [ ] Backup of `site/` outside the container; keys and passphrases back in their places.
