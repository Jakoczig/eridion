# G5D: corrections after the audit

Branch `go/g5d-audit-remediation` on top of the integration ([#47](https://github.com/Jakoczig/eridion/pull/47), `05340f91`). It corrects findings D1, D3 (the record, not the decision), D10 and D18 of the [audit](../audits/2026-12-24-05340f91/AUDIT-REPORT.md) and proposes a solution for D5. The feature freeze holds: nothing new for the player.

**This work and its review are by the same developer.** Nothing here has been verified independently.

## Display settings were lost at every restart

### Root cause

Each display keeps its settings in the storage of its browser or web view (`scripts/build/g4j/display-prefs.js`). That storage belongs to the *origin*: scheme, host **and port**. ERIDION's service for its own windows asked the system for any free port (`net.Listen("tcp4", "127.0.0.1:0")` in `go/internal/webapp/server.go`), and got another one at every start. So every start looked into an empty storage. Nothing was deleted: the settings of each earlier start stayed on disk under an address that never came back.

It went unnoticed because the test for it closed and reopened *windows* while the same service kept running. Paired displays were not affected; their address has a fixed port.

Two more causes appeared once the port was constant, both only visible in the real window:

| Cause | Effect |
| --- | --- |
| **Claims of a program that ended unexpectedly.** A window announces the display it uses in the storage. A killed program leaves the announcement behind for 90 seconds. | ERIDION started again within that time opened as display 3 instead of 1, with default settings. On WebKitGTK the correction needed a second one: a page that is reloading has its lock request aborted, which was taken for "display in use". |
| **A reload on the way to the last page.** The dashboard opens on Route and goes on to the last page. When the journal tells the ship, the wishlist reloads the page, often in between. | Route was stored as the last page, and the real one was lost. Depended on timing. |

### Correction

The existing way of storing settings stays, and there is no second one. The host now does what that way depends on.

- **The address stays the same** (`go/internal/webapp/local_port.go`). The profile remembers its port in `local-port.json`. It is chosen at random once, from 20000 to 32767, outside the ranges from which Windows and Linux hand out ports. The record is written only by the process that holds the profile, so a refused second start changes nothing.
- **If another program has the port,** a second one is chosen and remembered too. The order never changes: a lasting conflict settles on one replacement, a passing one returns to the first address and its settings. The log says so (`service.address`).
- **Updates** neither copy nor restore the record (`go/internal/update/profile.go`): it must stay with the web view's data, which are not copied either.
- **Pages are asked for again at every start** (`Cache-Control: no-cache`), because the address no longer changes with the version. Paired displays keep nothing at all, as before (`no-store`). The first version of this correction (`1b52dae6`) overwrote that header for them, and the browser suite of game update 4.5 failed at a display's fifth page. The likely reason is that Chrome then keeps the pages a display has left, with their connections, and the service accepts four per device. `lan_remote_test.go` now checks the header, and that suite loads more pages.
- **A window returns to its display** when no other window holds it, whatever the announcement says. The truth is the Web Lock, which ends with the process. A page moves once.
- **The way to the last page** is remembered for the window until it arrives, and asked for again if an attempt is lost. That happened once in about thirty starts under heavy load; the settings were intact, and what cancelled the attempt was not found.

### What is kept, and where

| Setting | Per display | Tested over restarts |
| --- | --- | --- |
| Primary and secondary colour with contrast | Yes | Through the controls, both displays and a paired one |
| Visible tabs | Yes | The same |
| Notifications: main switch, low, critical and insufficient fuel | Yes | The same |
| LandingPad switch, automatic exploration switching | Yes | The same |
| Galaxy Map during a jump and return after it | Yes | Stored together with the switch above |
| Dismissed warnings, last page of each tab | Yes | Compared as stored |
| Last page | Yes | The dashboard must open on it |
| Toolbar open or closed | All windows of the computer | Through the control |
| Sorting of the system page, methods of the material planner | All windows of the computer | Compared as stored |
| Window size, launcher settings, accounts, wishlists, permissions | In the profile, by the host | Not affected; existing tests |

### Evidence

| Test | What it shows |
| --- | --- |
| `go/internal/webapp/local_port_test.go` | Same address after closing, after killing the process, after a conflict and after a refused second start; damaged records; a profile with only this record still counts as new. All failed before the correction. |
| `tests/build/g4j-display.test.cjs` | Displays return after an unexpected end, one after another and both at once; a display in use is never taken; behaviour without Web Locks; the way to the last page |
| `scripts/testing/g5d-settings-restart.cjs` | **The real program, its window and its processes**, Windows (WebView2) and Linux (WebKitGTK): two windows and a paired display set up differently, then a new process each time after quitting, after killing the program, after a change and quitting at once, after killing all its processes, and after replacing it with another version. Against the service from before the correction it fails with "the address changed, and with it every setting". |
| `scripts/testing/release-e2e.cjs` | The installed program keeps its address over an update, a rollback, six kills during an update, a repair and a newer installer |

### Limits

- **Settings from before this version do not come back.** They were already lost at each start and lie under addresses that are not used again. ERIDION starts once with the defaults, and keeps what is set from then on. Paired displays keep theirs.
- **An older version** (up to the candidate of #47) still chooses another address at every start. After going back to one, the settings seem lost; the next version finds them again.
- **A computer that loses power** within a few seconds after a change can lose that change. The web view writes with a short delay.
- **Linux:** WebKitGTK keeps the storage in `~/.local/share/<name of the program>`, not in the profile. The installed program is always called `eridion`; a renamed portable file starts with defaults.
- Displays follow the order in which windows are opened, as before. For a fixed one: `?display=<name>`.

## Other corrections

| Item | Now |
| --- | --- |
| `npm run clean` | Removed. Nothing called it: no workflow, script or instruction. It called `build:clean`, which had gone with the inherited packaging. A test checks that every npm script finds what it calls. |
| Approval of automation (register P1) | Open again: [blockers.md](../release/blockers.md). The feature is unchanged. |
| Warning about automated targeting | Back in the [README](../../README.md), in the words of `main`. The first launch never lost its sentence. The draft release notes and the website's #2 never had it; they are named in the register under O7. |
| Rights of GitHub Actions | Audit and proposal: [actions-permissions.md](../release/actions-permissions.md). No setting was changed. |
| Audit report | [Complete, with a corrected statement about independence](../audits/2026-12-24-05340f91/AUDIT-REPORT.md) |
