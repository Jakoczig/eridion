# Verification

## What runs where

| Test | Where | Covers |
| --- | --- | --- |
| `go/internal/update` | Unit tests, Windows and Linux | Every kind of wrong metadata and package, interruption before and after each step, rollback, converted data, one installation at a time |
| `go/internal/history` (`downgrade_test.go`) | Unit tests | A database converted by a later version, and the way back |
| `go/internal/webapp` (`updates_test.go`) | Unit tests | Only the local launcher reaches the updater |
| `tests/build/release-tools.test.cjs` | Unit tests | Assembly, site, publication order, workflow rules, no DAEDALUS branding |
| `tests/build/release-inputs.test.cjs` | Unit tests | What the download site refuses: foreign, missing, extra, changed, swapped and test files |
| `tests/build/release-publish.test.cjs` | Unit tests | Publication: disk errors, a kill before and after every step, repeating, conflicts, two publishers, older versions. The kill and lock tests run on Linux, as the server does |
| `tests/build/release-statements.test.cjs` | Unit tests | The same notice about automation, pictures and affiliation in every place; the text and files of the GitHub release; the privacy notice stays blocked while a point is open |
| `tests/build/release-triggers.test.cjs` | Unit tests | Every direct input of a release starts the candidate workflow |
| `scripts/testing/release-e2e.cjs` | **Real programs**, Windows and Linux, in the *Release candidate* workflow | The table below |
| `go/internal/update/renew_test.go`, `renumber_test.go` | Unit tests | What the renewal service refuses; the one-time change from 2.2.0 |
| `scripts/testing/hosting-e2e.cjs` | **Real** systemd, nginx and release program, Linux, in the *Release candidate* workflow | CT 111: rights, publishing, renewal, refusals, alerts, restore, and that the existing website is unchanged |
| `tests/build/asset-licences.test.cjs` | Unit tests | A recorded origin for every distributed picture and font |
| `scripts/testing/installer-shots.cjs` | Real installer, Windows | Every page of the installer and uninstaller by hand, with pictures; the candidate starts and contacts nothing |
| `scripts/testing/g5a-updates-visual.cjs` | Rendered launcher | Every state of the Updates section and the download pages, with pictures |
| All earlier suites | *Go desktop*, *legacy compatibility* | Gameplay, first launch, LAN displays, branding |

## End to end

The accepted portable build (`36c798b`) sets up a profile with a commander, settings, a stored synthetic key, atlas data and a paired display. After every step the test compares them: files unchanged, the key still readable, the display still paired and still refused by the updater.

| Case | Windows | Linux |
| --- | --- | --- |
| Install over the portable build; refused while it runs | ✓ | ✓ |
| The approved 2.2.0 candidate (`877b8d8`, built from its commit) is installed, then replaced by 1.0.0; on Linux only after an answer | ✓ | ✓ |
| Clean start, automatic check, nothing downloaded | ✓ | ✓ |
| Interrupted download continues; tampered package refused and deleted | ✓ | ✓ |
| Update, restart, previous version kept | ✓ | ✓ |
| A version that does not start; rollback; warning when offered again | ✓ | ✓ |
| Invalid signature, replayed metadata, no repository, server error, offline | ✓ | ✓ |
| Installed, older, withdrawn and foreign versions not offered | ✓ | ✓ |
| Killed at six moments: while the package is verified and unpacked (four), during the trial start, after it. The renaming itself takes milliseconds and was not hit; the unit tests stop there | ✓ | ✓ |
| Disk too small | unit test | ✓ |
| Expired metadata, wrong platform, root rotation, revoked key | unit tests | unit tests |
| Repair, upgrade by installer, refusal of an older one | ✓ | ✓ |
| Uninstall refused while running; data kept; portable build still works | ✓ | ✓ |

The repository, its keys (three root holders, two sign) and all accounts are synthetic. No provider, player account or production server is contacted.

## Not covered

- A player's own Windows 10 or 11 computer (CI uses GitHub's Windows Server 2025 image), antivirus programs and SmartScreen (the installers are unsigned).
- Installing WebView2 where it is missing: the CI image has it.
- Debian, Fedora, Arch and openSUSE.
- A real power failure. The test ends processes; what the file system keeps after a power loss is not proven by it.
- An update across a real change of the database or settings format, because there is none yet.
- Authenticode signatures, the production trust root, the production website.

**Known, and not changed after the acceptance of the candidate:** before a lookup on EDSM for a stop of the route, ERIDION waits for its own spacing of 10 seconds. The computer's clock can read a moment before the end of that wait although the timer is over. The lookup is then not sent, the stop is shown as rate limited, and ERIDION asks again by itself 10 seconds later. Nothing is lost and no additional request is sent. This is in the program since 5 December; a slow Windows computer in CI showed it on 30 December. A correction is small, but it would change the accepted program, so the maintainer decides when.

## Results for the last candidate

1.0.0-rc.1 of commit `6b457ea0`, 30 December 2026, with the production trust root. Confirmed by the maintainer; the repository has no record item by item.

| | Passed | Not done, or not known here |
| --- | --- | --- |
| **Windows**, the maintainer's computer | Installed; the checks that the maintainer was given | Whether these were all eight points below. What was left out has to be done or accepted before the release |
| **Linux**, a development computer (Ubuntu) | Archives and checksums, the build record in the program, `./install.sh --check`. It named the AppArmor profile that Ubuntu 24.04 and later need ([installers.md](installers.md)), as intended | **Everything with a screen**: the profile set up, installed, menu entry, first launch, main window, Settings, restart, `--uninstall` |
| **Updates** | "Cannot be checked" on Windows: the repository is empty and answers 404 for `timestamp.json`. Expected | The update over the real server. It can only be tried on the release day, from this candidate to 1.0.0 |
| **CT 111** | Both renewal keys opened in the sandbox of the real service; "nothing is published yet" | A restore from a backup |

After this candidate the program changed in one file: the privacy notice is now marked as approved, with its date. CI tests the new commit; that is not a physical check.

## Physical checks

What a test cannot see. Please use the files of the final candidate and compare their checksums.

**Windows, on your own computer**

1. Run the setup file over your installed 2.2.0-rc.1. It names the development build and asks once. Afterwards: title "ERIDION", version 1.0.0-rc.1 in Settings › General, everything as before (commander, settings, sign-ins, portrait, maps, paired displays). Delete the old 2.2.0 installer.
2. The warning of Windows for unsigned files: does the text on the download page match what you see?
3. Settings › Privacy: readable, and true as far as you can judge.
4. A play session: journal and commander, route layouts, auto-routing and binding check, fuel messages, Galaxy Map, BioScan, commander and ship status.
5. A paired display: finds, pairs, keeps working after a restart of ERIDION.
6. One shared session with a service, because services are now told 1.0.0-rc.1 instead of 2.2.0. **Check Inara and EDDN**: an approval may be bound to a version.
7. The first launch with an empty `--data-dir`: animation, checks, one service with sign-in.
8. Uninstall (data kept), install again; the portable file.

**Linux**: `./install.sh --check`, on Ubuntu the AppArmor profile it names, install, menu entry, first launch, the main window with a journal, Settings › Privacy and Updates, close and start again, `--uninstall` (data kept).

**CT 111**, with throwaway keys before the ceremony: [ct111.md](ct111.md), steps 1 and 2, staging, a test entry of the alert in the journal, a restore from your backup.
