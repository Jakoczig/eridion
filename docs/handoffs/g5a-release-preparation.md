# G5A — Release preparation

Branch `go/g5a-release-preparation`, stacked on #43 at `36c798b`, which the maintainer physically accepted on 22 December 2026. Draft. Nothing is merged, signed, published or deployed, and no final version number is chosen.

Start with [docs/release](../release/README.md). Decisions and blockers: [blockers.md](../release/blockers.md).

## What was built

| Area | Where |
| --- | --- |
| Signed updates (TUF), package format, transaction, rollback | `go/internal/update` |
| Launcher program: starts, installs, watches, restores; used by both installers | `go/cmd/eridion-launcher` |
| Maintainer's release program: keys, signing, audit | `go/cmd/eridion-release`, `go/internal/releasetool` |
| Going back after a database conversion | `go/internal/history/downgrade.go` |
| Launcher › Settings › General › Updates, and a line on the first page | `src/client/components/go-updates.js`, `go/internal/webapp/updates.go` |
| Windows installer (NSIS), Linux installer | `resources/installer` |
| Build, assembly, notices, sources, site, publication | `scripts/release` |
| Workflows *Release candidate* and *Release build* | `.github/workflows` |

## Changes to what was accepted

- **Go 1.27.5** instead of 1.26.10. go-tuf needs it, and it closes five `net/http` vulnerabilities that the accepted build has. The complete suites run on it.
- The application records the format of its settings (`data-format.json`) and refuses settings of a newer format instead of misreading them.
- An installed copy leaves its own folder as the current folder. Otherwise Windows does not let an update rename it.
- `release.yml` is gone. Started by hand, it would have published a DAEDALUS release. The DAEDALUS installer script and its pictures are gone too.
- Everything else, including the first launch, LAN displays and gameplay, is unchanged. The portable program behaves as before, with the Updates section added.

## Found on real systems

- **The update could not rename the folder on Windows.** The launcher program and the web view's processes had it as their current folder. The transaction gave up safely and restarted the old version. All of them now start elsewhere.
- **The new version did not say that it had been installed**, because the result is written after its start. It now reads it when asked.
- **Ending the launcher program during the trial start** left the next start unsure which version to keep. It now accepts a version that confirmed itself, waits for one that still runs, and restores the previous one otherwise.
- **LAN displays stay off after a crash** until the player allows them again. That is the accepted behaviour, not a fault of the update; pairings are kept.
- **An operation was shown as finished a moment before the next could begin.** Found by the race detector.

## Design decisions

- **The application path never changes** (`app/`), instead of a folder for each version. Windows firewall rules belong to a path, and LAN displays would otherwise need a new permission after every update.
- **A separate launcher program** verifies and installs. The application cannot replace itself safely, and it cannot recover itself when it does not start.
- **A trial start.** A version is accepted when its launcher has loaded and the history database is open.
- **No production trust root is embedded**, so candidates say that updates are not set up. That is on purpose: a root made in CI or by an assistant would not be the maintainer's.

## Tests changed, by mandate or on evidence

- `api-reference.test.cjs` checks the new workflows instead of `release.yml`.
- The package tests of the DAEDALUS installer path went with it.
- `emblem-trace.cjs` takes the length of a page transition from the document's changes instead of counted frames. A dropped frame made about 1000 ms look like 949 ms. The limit of 950 ms is unchanged.
- `g4i-native-first-launch.cjs` accepts one physical pixel of difference in size, not in place, between the windows of two starts. Windows and Wails round it at 125 %; the accepted build does the same.
- The first-launch test on a slow computer asks with growing pauses, because every 5 ms used up the session limit.
- `g2d-visual.cjs` waits for SERVICE READY before older suites press a launcher button. The title is already visible before the host connects, and the launcher is replaced once in between. The accepted build does the same.
- `bio_identity_test.go` gives an event after a Status a later time, as `event()` already did. Windows' clock advances in steps; with identical times the program rightly leaves the position unknown (reproduced).
