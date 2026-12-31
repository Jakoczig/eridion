# Update architecture

Code: `go/internal/update` (client, package, transaction), `go/cmd/eridion-launcher` (launcher program), `go/internal/webapp/updates.go` (requests of the launcher), `src/client/components/go-updates.js` (Settings › General › Updates).

## Parts

| Part | Does | Does not |
| --- | --- | --- |
| Application (`app/eridion`) | Checks, downloads, verifies, asks the player | Replace any program file while it runs |
| Launcher program (`ERIDION.exe`, `eridion-launcher`) | Verifies again, installs, watches the first start, restores | Contact the network |
| Release program (`cmd/eridion-release`) | Creates keys, signs, audits | Ship with ERIDION. A test makes sure no player program contains it. |

The application always runs from the same path. Windows firewall rules, shortcuts and pinned icons keep working after an update, and LAN displays do not need a new permission.

## Trust: The Update Framework

ERIDION uses [TUF](https://theupdateframework.io) through [go-tuf v2](https://github.com/theupdateframework/go-tuf) 2.6.0 (Apache-2.0, maintained by the TUF project). It defines no cryptography of its own. go-tuf 2.5 and later need Go 1.27, so this milestone moves from Go 1.26.10 to 1.27.5. That also closes five `net/http` vulnerabilities that `govulncheck` reports for the 1.26.10 build.

| Attack | What stops it |
| --- | --- |
| Changed package or metadata | Ed25519 signatures, length and SHA-256 of every file |
| Older metadata replayed | Accepted versions are kept on disk and never go down, also after a restart |
| A new release hidden (freeze) | The timestamp expires after 14 days |
| Files of different releases mixed | One signed snapshot; the description, the package's manifest and its build identity must agree on version, revision, system, processor and data format |
| Wrong platform, older or same version | The signed description names them. Only a higher version for this system is offered. |
| Endless or oversized replies | Limits before anything is read; a transfer without data for 30 seconds ends |
| Taken-over web server or CI | They have no key |
| A stolen online key | It can only shorten or extend freshness. Releases need the `targets` key, key changes two of three `root` keys. |

**Trust root.** `go/internal/update/trust/root.json` is embedded in the programs. No flag, setting or environment variable can replace it. New roots are accepted only as a chain from the embedded one, each signed by its predecessor. **There is no production root yet**: until the [key ceremony](key-ceremony.md), builds say that updates are not set up and contact nothing.

**Test trust.** Programs built with the tag `updatetest` take a root and a local address from the environment. Their keys are made for one CI run and deleted. The assembly refuses such a program for a candidate, and the site refuses its files.

**What this is not.** Update signatures prove that the maintainer approved a file for ERIDION's updater. They do not make Windows show a publisher; that is [Authenticode](authenticode.md).

## What the player sees

Settings › General starts with **Updates**: the installed version, Check for updates, and *Automatically check for updates on startup* (on). The automatic check runs once, ten seconds after the launcher has loaded and only after the first launch is completed. It asks for signed metadata only. Downloading and installing each need a press of their button, and installing a confirmation. A check sends nothing about the player; the server sees the IP address, as with any web request.

Every failure leaves gameplay untouched and is named: offline, server error, expired information, unverifiable information, no space, still busy.

**Before closing for an update** ERIDION refuses while it reads journals, operates a game control, or a game session is being shared. Everything else ends as with the ordinary Quit.

**Paired displays** and the gameplay terminal have no update request at all. They are launcher requests, refused by the host for every other connection.

**Portable copies** look for updates and open the download page. They never replace themselves.

## Package

`eridion-<version>-<os>-amd64.update.zip` holds a manifest and exactly the six (Linux: seven) files of the application folder. Anything else is refused: other names, paths that leave the folder, links, duplicates, scripts, programs of another system, a changed or missing file, an unknown manifest field.

## Installation as a transaction

```text
approved ──> swap ──> trial ──> done
                        └─────> rollback ──> done
```

1. **approved.** The application verifies the package again, copies the settings files to `backups/settings-before-…` in the profile, writes the transaction and starts the launcher program. Then it closes.
2. The launcher program takes the installation lock, waits until the application has released the profile, verifies metadata, expiry, package and content from its own trust root, and unpacks to `app.new`, which it reads back.
3. **swap.** `app` becomes `app.previous`, and `app.new` becomes `app`.
4. **trial.** The new version starts. It is accepted when its launcher has loaded *and* the player's history database is open.
5. If it ends before that, or has not confirmed in two starts, **rollback** puts `app.previous` back. The version is marked and shown with a warning if it is offered again. A version that still runs is never killed.

Each state is on disk before its step begins. The next start of ERIDION finishes or undoes an interrupted step; at every point one complete version exists. Two installations or updates cannot run at once. After a success, the launcher program itself is replaced in one step by the version's own copy.

`ERIDION.exe --restore-previous` goes back on request, `--verify` compares all files with the release.

## Player data and going back

The profile (`eridion-go`) is never moved, replaced or deleted by an update, a repair or the uninstaller's default.

- **Database.** A version opens its own and older schemas. Before each conversion ERIDION writes a verified full copy to `backups` (existing behaviour). Before a rollback, the previous version is asked whether it can use the data (`--check-data`). If not, it prepares the copy made since this update began. The converted database is kept in `backups`. Provider permissions in a restored copy are paused, as with every restore, and the launcher says so.
- **Settings** have a format number (`data-format.json`, now 1). It is raised only when an earlier version could no longer read them. A rollback across such a change puts the copied settings back and keeps the newer ones. Keys, pairings and sign-ins are never copied or put back.
- **No usable copy:** the new version stays, nothing is lost, and the player is told.
- `--restore-previous` never goes back over converted data.

**For developers:** raise `update.DataFormat` with an incompatible settings change, and never change a published migration.

## Limits

- The launcher program trusts the player's own account. A program running as the player can change their files; that is outside what an updater can prevent.
- A package is about 70 MB and is held in memory while it is verified.
- There are no delta updates.
- If a new version crashes after it has opened the remote display server, the restored version starts with remote displays off and says why, as after any crash. Pairings are kept.
- Metadata that expired while a download waited makes the installation refuse until the next successful check.
