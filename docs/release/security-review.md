# Security review for 1.0.0

23 December 2026, on the source of 1.0.0-rc.1. Repeated scans: `npm audit` (npm 11) and `govulncheck` 1.11.0 with Go 1.27.5. The review was made by the assistant that wrote much of this code; nobody independent has looked at it.

## Result

| Surface | Before this round | Now |
| --- | --- | --- |
| **Distributed programs** (Go) | 0 known vulnerabilities in called code | 0. One is in a required module that is not called. |
| **Distributed interface** (static files from Next.js 12) | 17 advisories, all about Next's server | The same; none applies ([below](#nextjs-12)) |
| **Release build** | **55 packages with advisories** were installed, twice, with their install scripts running | **3 packages** (Next, and `glob` with `minimatch`), no install script runs |
| Inherited Node service, not distributed | `ws` (high) and others | `glob`/`minimatch` (moderate) with fixed patterns |

## What was found and changed

1. **The release build installed more than it used.** The tools of the DAEDALUS packaging and icon generation brought most advisories, and the pinned interface was built with its *own* old lock file, a second full set. Being development dependencies did not make them harmless: they ran on the computer that makes the release. The packaging scripts are removed, the generators have a manifest of their own that no build installs, both interfaces are built with one audited lock file, and `npm ci` runs with `--ignore-scripts` everywhere.
2. **PostCSS and nanoid inside Next.js** are set to fixed versions (8.5.34 and 3.3.20). PostCSS runs in the release build. The styles and scripts it produces are byte for byte the same as before.
3. **`ws`** 8.23.1 (memory exhaustion). Used by tests and the inherited service.
4. **The log page inserted journal text as markup.** Names in a journal come from other players. In ERIDION this could not be used: the host sends that page event types and numbers only (`legacy_transition.go`, `legacy_gameplay_log.go`). The inherited service sent whole entries. The text is now escaped in both; `log-format.test.js`.
5. **Workflows:** every action at a fixed revision, read-only rights stated in each file. A test keeps both.
6. **Missing licence notices**: see the [register](blockers.md#closed).

Packages are at least 14 days old, except where a fix needed a newer one (none did).

## Next.js 12

Next.js 12.3.7 is unsupported: no more fixes. `npm audit` lists 17 advisories. They concern the image optimizer (8), middleware and its redirects (4), rewrites (2), and the server's cache and responses (3).

**None of this is in ERIDION.** The evidence:

- `next export` writes files. The programs contain `go/internal/frontend/dist`: HTML, CSS, scripts, pictures. No Node.js, no `node_modules`, no Next server.
- A Go server delivers them. It has no image optimizer (`/_next/image` is answered with 404), no middleware, no rewrites.
- The source uses none of the affected features: no `next/image`, no middleware, no `getServerSideProps` or `getStaticProps`, no rewrites. The text `_next/image` in one script is Next's default setting.
- Known script-injection advisories of Next's client part begin with version 13. One database (Snyk) names 12.2 for one of them, GitHub's 13.0; it needs `beforeInteractive` scripts, which ERIDION does not have.
- In the build, Next reads only this repository's files. `next dev` and `next start` are not used in a release.

**So a migration is not needed for 1.0.0.** It is needed for maintenance: an advisory in the client part would get no fix.

Proposed as a separate step after 1.0.0: move to a supported static build. Next 16 with `output: 'export'` needs React 18 or later and changes the build's file layout, which the staging scripts rely on. A plain bundler for the about 60 pages is the alternative. Either needs the complete picture suites and a physical check, so it should not be mixed with a release.

## Targeted review

| Topic | Looked at | Result |
| --- | --- | --- |
| Stored sign-ins | `vault_windows.go`, `vault_linux.go` | DPAPI; AES-GCM with a key in the Secret Service; no fallback in plain text (`TestG2HLinuxVaultHasNoPlaintextFallback`). The label "DAEDALUS provider vault v1" is part of the encryption and must never be renamed. |
| Redaction | `diaglog.go`, diagnostics export | By field name, by pattern and by length; user names in paths too (`TestDiagnosticsExportKeepsSecretsAndIdentityOut`) |
| Consent and accounts | `adapters.go`, `publication` | Off without permission; per commander; per shared session; a changed commander invalidates what is under way (`TestAccountSecretsConsentAndInflightGenerationAreIsolated`, `TestAuditCommanderSwitchInvalidatesMainDisplay`) |
| Launcher and displays | `rpc_authority.go`, `lan_remote.go` | A display may call what is on one list. Settings, sign-ins, permissions and updates are not on it, `/owner`, `/launcher` and `/auth` answer 403, `Host` and `Origin` must match, addresses must be private and in the subnet. A paired display may use the game controls that the player enabled; that is the approved design. |
| Update authenticity | `internal/update` | go-tuf 2.6.0; trust only from the embedded root; programs that trust test keys are refused by the packaging and the site |
| **Renewal** (new) | `releasetool/renew.go` | Verifies everything published before it writes; keeps the list of releases byte for byte; a new list needs the release key's signature, all packages, and a person who names its number (`renew_test.go`, `hosting-e2e.cjs`) |
| **Change of numbers** (new) | `update/renumber.go` | Only the installer has this rule, only for 2.2.0 development builds made before 2027, only when asked. The updater still offers nothing with a lower number. |
| Rollback | `apply.go`, `downgrade.go` | Unchanged; the real-program test repeats it |
| Publication | `publish.cjs`, `site.cjs` | Checked against the build's record; published names never change; staging copies are refused for production |

## Known limits

- **Paired displays use HTTP.** Whoever can watch the network can read the traffic and take over a display's session, including the game controls that are enabled. Accepted by the maintainer for trusted networks; no migration to TLS is planned here.
- **Another program of the same user** can reach the local service and the profile. ERIDION treats the computer as trusted.
- **No Content Security Policy** in the program's own pages. They need inline scripts of the pinned interface. It would be a second line of defence and belongs to the interface migration.
- **The update keys on CT 111** can keep old information alive or stop updates if the container is taken over. They cannot offer another program.

## Recommended repository settings

The maintainer's to change; nothing was changed. The reasons and the order for *Actions* are in [actions-permissions.md](actions-permissions.md). *Settings* on GitHub:

| Where | Setting |
| --- | --- |
| Rules › Rulesets, branch `main` | Require a pull request; require the checks `desktop (windows-latest)`, `desktop (ubuntu-24.04)`, `regression-tests` (both) and `build / collect`; require the branch to be up to date; block force pushes and deletion; no bypass |
| Rules › Rulesets, tags `v*` | Only the maintainer may create; block changes and deletion |
| Actions › General | Allow only actions of GitHub, at full revisions ("Require actions to be pinned to a full-length commit SHA"); workflow permissions "Read repository contents"; do not let Actions create or approve pull requests; approval for all outside contributors |
| Security | Private vulnerability reporting (on since 30 December), secret scanning with push protection, Dependabot alerts (not automatic updates) |
| Environments | None needed: no workflow signs, publishes or deploys |
| Account | Two-factor authentication with a hardware key or passkey |

**Artifacts of a public repository can be downloaded by every signed-in GitHub user** until they expire (14 days). Candidates are therefore not secret. They say on their pages that they are not a release.
