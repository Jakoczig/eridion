# Publication trust model

Status: **option B approved by the maintainer on 12 December 2026 and implemented.** Nothing journal-derived is sent unless the owner shares the current game session in the launcher; see [Current build](#current-build). Live uploads from the implementation have not been physically accepted yet.

## The question

Automatic publication sends journal events and station snapshots to EDDN, EDSM, Inara and EDAstro as they happen. Before sending, ERIDION would need to know that the game itself just wrote the record. If a backup restore, a sync client, an editor or another tool wrote it, the recipient would receive stale or altered data presented as current.

## What file observations can establish

ERIDION reads the journal folder: file names, sizes, contents and change notifications.

| Observation | What it establishes | What it does not establish |
| --- | --- | --- |
| Bytes appended to a file already known in this run | Something appended them after ERIDION first saw the file | Which program wrote them. A progressive copy, a sync client and the game all append. |
| A file's initial contents (at startup, a new or rollover file, a replaced or truncated file) | Nothing about when or by whom they were written | |
| File name ordering (newest journal) | The writer chose that name | Origin: anyone can choose a newer name |
| Event timestamps close to the host clock | The record claims to be recent | That it is recent. Timestamps are text in the file, and the host clock can be wrong. |
| File growth while the game process is running | Both happened at the same time | That the game caused the growth |
| A running process named like the game | A process with that name exists | That it wrote a given byte. Names and paths can be spoofed. |

The latest independent verification shows the consequence. A completed backup copied into the journal folder in two writes produces the same observations as the game appending. ERIDION discovers the file, and the rest of the copy then arrives as appends to an established source. No filename, timestamp, size or delay rule separates the two cases without also rejecting genuine play. The 5287b27 reproductions are in `/srv/workspace/eridion-dev/blocker-audit-g4g-5cbcbc7/evidence/`.

## Can the actual writer be identified?

Investigated for the supported platforms. None of these gives an unprivileged, supported way to attribute a write to the game.

| Platform | Mechanism | Result |
| --- | --- | --- |
| Windows | `ReadDirectoryChangesW` and change notifications (what ERIDION uses) | Report what changed, not who changed it |
| Windows | NTFS USN change journal | Records change reasons per file, not the writing process |
| Windows | Restart Manager (`RmGetList`) and open-handle enumeration | List processes that hold the file open, not which one wrote a byte range. A copier and the game can both hold handles. |
| Windows | Object-access auditing (SACL, Security log) and kernel file ETW providers | Can attribute writes to a process, but need administrator rights or system audit policy. Not acceptable for a companion app that runs as the user. |
| Windows | Code-signature check of the game executable (`WinVerifyTrust`) | Shows a Frontier-signed binary is running, not that it wrote the bytes |
| Linux (Proton/Wine) | inotify (what ERIDION uses) | No writer identity |
| Linux | fanotify with writer PID, Linux audit | Need `CAP_SYS_ADMIN` or root. Even with them, the writer is a Wine process, whose identity is only a command line. |
| Game | Journal format | No signature, MAC or sequence token. Frontier does not authenticate journal lines. |
| Frontier server | CAPI `GET /journal[/yyyy/mm/dd]` (OAuth, Live galaxy on `companion.orerve.net`) | Server-side copy of the commander's journal for a day. EDCD's documentation says it is not real-time: query it after a session, at most about once a minute, and it may return 206 Partial Content. Not usable for live publication. It could support after-session corroboration. [EDCD CAPI notes](https://github.com/EDCD/FDevIDs/tree/master/Frontier%20API) |

**Conclusion:** guaranteed writer attribution is not feasible for live publication on the supported platforms without administrator privileges. Even with privileges it identifies a process, not the authenticity of its data. Any live trust model must therefore accept documented residual risk.

## Threats, separated

| Threat | Example | What local evidence can do |
| --- | --- | --- |
| T1: accidental republication of genuine history | Restoring a backup or syncing a profile folder | Reject old data. Game timestamps older than the freshness window (2 minutes) are refused. The residual is a restore of data written in the last 2 minutes, which is current gameplay re-sent; it is limited by deduplication. |
| T2: altered or fabricated records | Editing a journal, or a tool generating events with fresh timestamps | Nothing local can prevent a user from fabricating data. That is equally true of every journal-based tool. Recipients validate. |
| T3: wrong host clock | The clock set back makes old records look fresh | Compare the host clock with a trusted time source, for example the `Date` header of a provider response, and refuse publication when the offset is large |
| T4: progressive copy during play | A sync client copying files while the game runs | Indistinguishable from appends. Mitigation is procedural: the owner attests the session. |

## Options for maintainer decision

| Option | Mechanism | Residual risk | Cost |
| --- | --- | --- | --- |
| **A. Keep publication off (current preview)** | Fail-closed boundary | None for publication. Users who want to share run another tool. | No sharing from ERIDION |
| **B. Owner-attested live sessions (recommended for review)** | Requires all of the following:<br>• an explicit "share this game session" confirmation in the launcher after the game's `LoadGame` is observed as an append;<br>• the existing initial-contents watermark;<br>• game-time freshness (2 minutes);<br>• a host-clock check against a provider `Date` header;<br>• the persisted dedupe ledger.<br>Attestation ends at `Shutdown`, at a commander change or after inactivity. | T2 and T4 during an attested session. T1 is limited to data under 2 minutes old. | Small. A single confirmation per session. |
| **C. Post-session corroboration (EDSM/Inara only)** | After the session, fetch Frontier CAPI `/journal` for the day and publish only records that match it byte for byte or field for field | Depends on Frontier's server copy; 206 partial days delay publication. EDDN is live-only and cannot use it. | OAuth for every sharing user, rate limits, delayed uploads |
| **D. Privileged writer attribution** | Windows audit or ETW, Linux fanotify, as administrator or root | Process identity, not data authenticity | Elevated install. Not proposed. |

**Decision (12 December 2026):** the maintainer approved B for EDDN, EDSM, Inara and EDAstro, to be enabled once qualified. C is not implemented.

## Current build

### Owner-attested live sessions (option B)

Implemented in `go/internal/providers/publication_session.go`; the build decision is `publicationApproved = true` in `publication_boundary.go`. A record is published only when all of these hold:

| Safeguard | Implementation |
| --- | --- |
| Launcher confirmation | The launcher shows **Share this game session** only when a service has upload consent and the game's `LoadGame` was observed as an append in this run. The owner confirms a dialog that states the residual risk. The RPCs (`shareGoPublicationSession`, `stopGoPublicationSession`) are launcher-only; gameplay and paired displays are refused. Nothing records an attestation automatically, and it is held in memory only: every run starts unshared. |
| Verified commander | The session's commander ID must have Frontier's shape (`F` and digits) and be the launcher's selected, verified commander. A commander change ends the session. |
| Initial-content watermark | Only records the journal layer marks Publishable (appended to an established file after ERIDION first saw it) reach providers as Live. Any other record, including a replaced, truncated, copied or imported file's contents, ends the session. |
| After the confirmation | Records appended to the same journal file after the confirmation, stamped in a later second than the confirmation by the verified clock. Records the game wrote just before the click are not sent even when read after it. |
| Freshness window | Two minutes against the verified clock (this PC's clock corrected by a provider's `Date` header), checked when a record is queued and again immediately before every send, from the record's own game timestamp kept in the queue. Every recipient gets live observations only (`recipientFreshness`); an observation that is no longer fresh is held, never sent. |
| Host clock agreement | A provider `Date` header from the last six hours must agree with this PC's clock within 60 s. Share asks a consenting service when no recent comparison exists (its connection test; for EDDN, which has no read, a body-less GET to its upload address: no data is sent). A later disagreement ends the session. |
| Session end | `Shutdown`, a new `LoadGame` or `Fileheader`, a different journal file, a replayed record, 15 minutes without game activity, a commander, account or publication-setting change, clock disagreement, or **Stop sharing**. Work queued under an ended session is held at once, never sent. Each submission is bound to the session: authorization and freshness are checked again immediately before the transport begins, and ending the session cancels an outstanding request where the transport still allows. A submission that had already left is recorded as an uncertain delivery (it may have been accepted and cannot be recalled) and is never resent. |
| Durable dedupe | See [Duplicate prevention](#duplicate-prevention). |
| Existing gates (unchanged) | Credentials in the OS vault, per-provider consent and categories, the commander publication policy (Never / After sale / Live, with live exceptions), pauses, the EDSM/Inara account-commander match, game version 4.x without letters, request spacing, `Retry-After`, history attribution of every record, provider schema validation (EDDN schemas are bundled and checked before upload). |

New installs publish nothing: upload consent is off by default, and the policy defaults to Never. Existing upload preferences are kept but are not permission: nothing is sent until the owner shares a session.

### Historical exclusion

Journal history is never published: startup and catch-up replays are not Live; records from before the confirmation are excluded by offset and timestamp; the history wizard's confirmation is refused ("Journal history is never published…"); queues are in memory and a restart marks queued and eligible candidates held (`HoldPending`) and their ledger claims held. Records suppressed while publication was unavailable never became candidates. Test fixtures and synthetic commanders (`SYNTHETIC-*`) cannot be shared (commander-ID shape), and automated tests use mocked transports only.

### Duplicate prevention

Audit result (12 December):

| Case | Before | Now |
| --- | --- | --- |
| Same record, same file, re-read | Candidate keyed by event; in-memory ledger for 10 minutes | Unchanged, plus the durable ledger |
| Same record under another file name (copy, sync client, rebuilt history) | New event ID: a second candidate | Ledger key is the record's content (JSON-compacted line) per recipient and account: claimed once |
| Restart | Ledger in `providers.json`, pruned after 10 minutes | `publication_ledger` table in the history database, never pruned |
| Several terminals | Only the host publishes | Unchanged |
| Duplicate callbacks, concurrent claims | — | The claim is an `INSERT … ON CONFLICT DO NOTHING` on (provider, account, logical key): exactly one wins (`TestPublicationLedgerClaimsOnce`) |
| Retries | 429/503 retried up to three times | **None.** No recipient documents a refusal that guarantees the submission was not processed (below), so nothing that left the host is resent: 408 and 5xx are uncertain deliveries, 429 is a refusal, other 4xx are rejections. A recipient's `Retry-After` holds later work, which is sent only while still fresh. Only work ERIDION's own cooldown kept from leaving the host stays queued, under the same claim, with its outcome recorded first |
| Ambiguous delivery (transport error, cancellation in flight, 408, 5xx) | `unknown_delivery`, not retried | The ledger row records it and the record is never sent again (no provider offers an idempotency key, so reconciliation is manual) |
| Abandoned delivery (expired, session ended) | — | Held; the claim stays, so the record is never sent later |
| Station snapshots | Content hash, 10 minutes | Ledger key is provider, kind, MarketID and game timestamp: a re-read snapshot is not resent; a later visit (new timestamp) is a separate record |
| Two genuinely separate events with identical lines | — | Treated as one (limitation; the game stamps events to the second) |

Recipient retry semantics (12 December, final round, review; from `docs/api-reference/`):

| Recipient | Documented | Consequence |
| --- | --- | --- |
| EDDN | **[Official]** `Developers.md`: wait at least a minute before retrying; never retry 400 or 426; 413 may be retried. The reverse proxy's 503 means the gateway is "not running, or not responding"; 408 is a proxy timeout. | No response guarantees the message was not processed: nothing is resent. |
| EDSM | **[Official]** `msgnum` codes; 429 is documented for `get-logs` only; a top-level 5xx is an "Exception". | Nothing is resent. |
| Inara | **[Official]** per-event 200/202/204/400; no rate-limit code; excessive requests may invalidate the key. | Nothing is resent. |
| EDAstro | No documented refusal semantics. | Nothing is resent. |

ERIDION cannot see what other applications send: running EDMC, EDDiscovery or another uploader for the same services at the same time duplicates reports. The consent text says so.

### Residual risks

- **T2/T4 during a shared session:** a program that appends fabricated or copied records with current timestamps to the shared journal file while the session is shared is reported as gameplay. The owner's confirmation is the mitigation.
- **T1:** a restore of data written in the last two minutes into the shared file is current gameplay re-sent; the ledger stops exact duplicates.
- **Clock:** a provider's `Date` header is trusted as the reference.
- **Provider acceptance:** schemas and payload contracts are tested with fixtures and mocks; live acceptance by each service has not been observed.

### Provider readiness (13 December, production qualification)

Uploads run automatically once the owner has given a service upload consent (and, for EDSM and Inara, stored the personal API key for the journal commander) and shares the game session. No per-provider acceptance test or developer switch is needed. Contracts were checked against `docs/api-reference/` and the reference clients; every automated test uses a mocked transport.

| Provider | Uploads | Contract checks | Status |
| --- | --- | --- | --- |
| EDDN | journal/1: FSDJump, Location, CarrierJump, Scan, SAASignalsFound; commodity/3, outfitting/2, shipyard/2 from Market, Outfitting and Shipyard snapshots | Production gateway `https://eddn.edcd.io:4430/upload/`; anonymous installation uploader ID; header `gameversion`/`gamebuild` from the journal; `horizons` and `odyssey` from LoadGame, only when reported (added 13 December); public system facts kept, personal faction fields and `_Localised` keys removed; StarSystem/StarPos augmentation with the location cross-check; every message validated against the bundled live schemas | Ready |
| EDSM | Journal API: travel, exploration, loadout, materials, ranks | `POST https://www.edsm.net/api-journal-v1`, personal key and account name matched to the journal commander; `fromSoftware`/`fromGameVersion`/`fromGameBuild` (live game only); the unmodified journal line with `_systemAddress`, `_systemName`, `_systemCoordinates`, `_marketId`, `_stationName`, `_shipId` (added 13 December); the dynamic discard list read daily when sharing starts (added); per-event receipts; a top-level 5xx is recorded as uncertain, not "saved for later" | Ready |
| Inara | travel (FSD jumps), ranks, credits, ship loadout, materials | `POST https://inara.cz/inapi/v1/`, registered application `ERIDION`, personal key, `commanderName`; `isBeingDeveloped: false` (13 December; it only skips global events); live game only; per-event receipts paired in order | Ready. Inara may still treat a newly registered application as in development server-side ("new applications have it set server-side by default"); that is Inara's decision, not an ERIDION blocker |
| EDAstro | ScanOrganic (biology), CarrierStats, CarrierJumpRequest | `POST https://edastro.com/api/journal`, one `[header, event]` array per event with the reference client's fields (EDMC `edastro_core.py`); JSON `status` 200 accepted, 401 "none accepted, no error" | Ready |

Exploration and biology reach EDDN (Scan, SAASignalsFound with signals and genuses), EDSM (Scan, SAASignalsFound, FSSDiscoveryScan) and EDAstro (ScanOrganic). Commander and ship information reaches Inara and EDSM where consented. EDDN's other schemas (codexentry, fssbodysignals, fssdiscoveryscan, navbeaconscan, scanbarycentre, approachsettlement, navroute, fcmaterials, dockinggranted/denied, fssallbodiesfound, fsssignaldiscovered) are not implemented; they are not claimed.

### Earlier preview boundary

`Manager.dispatch`, `Manager.Observe`, `publishStationLocked` and the history confirmation keep the fail-closed boundary: with publication switched off (`publicationEnabled = false`, used by tests) queued work and retries are held and nothing becomes a candidate. The journal publication watermark (`journal.Record.Publishable`) remains one layer of the model.
