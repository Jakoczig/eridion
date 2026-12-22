# Verification

## What runs where

| Test | Where | Covers |
| --- | --- | --- |
| `go/internal/update` | Unit tests, Windows and Linux | Every kind of wrong metadata and package, interruption before and after each step, rollback, converted data, one installation at a time |
| `go/internal/history` (`downgrade_test.go`) | Unit tests | A database converted by a later version, and the way back |
| `go/internal/webapp` (`updates_test.go`) | Unit tests | Only the local launcher reaches the updater |
| `tests/build/release-tools.test.cjs` | Unit tests | Assembly, site, publication order, workflow rules, no DAEDALUS branding |
| `scripts/testing/release-e2e.cjs` | **Real programs**, Windows and Linux, in the *Release candidate* workflow | The table below |
| `scripts/testing/installer-shots.cjs` | Real installer, Windows | Every page of the installer and uninstaller by hand, with pictures; the candidate starts and contacts nothing |
| `scripts/testing/g5a-updates-visual.cjs` | Rendered launcher | Every state of the Updates section and the download pages, with pictures |
| All earlier suites | *Go desktop*, *legacy compatibility* | Gameplay, first launch, LAN displays, branding |

## End to end

The accepted portable build (`36c798b`) sets up a profile with a commander, settings, a stored synthetic key, atlas data and a paired display. After every step the test compares them: files unchanged, the key still readable, the display still paired and still refused by the updater.

| Case | Windows | Linux |
| --- | --- | --- |
| Install over the portable build; refused while it runs | ✓ | ✓ |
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

## Physical checks

1. Windows: run the setup file over your portable build. Pages, Start menu, no administrator question, everything as before, LAN displays (Windows may ask once).
2. Settings › General: Updates is first. A candidate says that updates are not set up.
3. A play session, because the compiler changed: journals, route targeting, uploads of a shared session, first launch with a new `--data-dir`.
4. Uninstall, check `%APPDATA%\eridion-go`, install again.
5. Linux: `./install.sh --check`, install, menu entry, start, `--uninstall`.
6. Later, with test keys and a staging host: one update from candidate to candidate on your own computer.
