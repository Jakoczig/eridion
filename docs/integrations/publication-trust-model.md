# Publication trust model

Status: **proposal awaiting maintainer approval.** The physical gameplay preview submits no journal-derived data. That boundary stays closed until a model is approved; see [Current build](#current-build).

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

**Recommendation:** approve B for EDDN, EDSM, Inara and EDAstro, with the residual risk stated in the consent text. Optionally add C later for EDSM and Inara. Until a decision is recorded here, the preview stays on A.

## Current build

- **Final outbound boundary:** `go/internal/providers/publication_boundary.go` has `publicationApproved = false`. It applies at the final outbound step (`Manager.dispatch`):
  - queued work from a previously enabled profile, and retries, are held with "Not sent: automatic publication is unavailable in this test build" and never resent;
  - live journal events, station sidecar snapshots and confirmed historical selections are never queued and never become publication candidates, so restoring publication later cannot submit them.
- **Preserved:**
  - stored credentials, consent, categories and publication policies;
  - provider reads, including the registered Inara identity `ERIDION`;
  - explicitly requested planning;
  - local station, market, shipyard and outfitting evidence, which no longer depends on publication eligibility.
- **Launcher:** each provider that offers uploads shows "Automatic publication is temporarily unavailable in this test build…", and an upload-only provider is shown as inactive.
- **Reactivation:** set `publicationApproved = true` only after the maintainer approves a model above and its implementation passes an independent review. The journal publication watermark (`journal.Record.Publishable`) remains in place as one layer of any approved model.
