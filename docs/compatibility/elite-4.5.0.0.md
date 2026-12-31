# Elite Dangerous 4.5.0.0 (Law & Disorder): compatibility matrix

Internal record of the 4.5 compatibility update. Reviewed on 10 December 2026, one day after the release of 9 December 2026. Reviewed again on 31 December 2026 for ERIDION 1.0.2; see the next section.

Status values: **implemented** (changed and tested), **unaffected** (checked, nothing to change), **awaiting upstream** (a provider or data project has not published what is needed), **awaiting game evidence** (no real record seen yet).

## Second review: 31 December 2026

The newest Live version is 4.5.0.2. No later update or hotfix was announced up to this date.

| Version | Released | Catalogue changes in the official notes |
| --- | --- | --- |
| 4.5.0.0 | 9 December 2026 | New ship, new modules, Kill Warrant Scanner removed |
| 4.5.0.1 | 15 December 2026 | None |
| 4.5.0.2 | 17 December 2026 | None. Illegal commodities sell for more in higher security markets, but ERIDION uses reported prices. |

The notes were read through Steam's public news feed, because the official site refuses automated reading. SHA-256 prefixes of the feed's text: `43363ceeafb7` (4.5.0.0), `ef4c269668eb` (4.5.0.1), `e495b754fe74` (4.5.0.2).

EDCD/FDevIDs now lists the ship and all modules of the update, so the rows below marked `awaiting upstream` for these identities are done. The details are in the [1.0.2 data report](data-refresh-1.0.2.md).

## Evidence (first review)

| Source | Revision or date | What it gives |
| --- | --- | --- |
| [Official patch notes](https://www.elitedangerous.com/news/updates/4-5-0-0) | 4.5.0.0, read through Steam's public news feed (published 2026-12-09 14:22 UTC, text SHA-256 `7859b1830acd…`). The site and SteamDB refuse automated reading. | Rules, names, Copperhead core and optional slots. Nothing about the journal, Status, CAPI or bindings. |
| Later hotfixes | None found on 10 December 2026 | — |
| [Journal JSON Schemas](../api-reference/journal/README.md) (community, Apache-2.0) | `jixxed/ed-journal-schemas@1d8bf3d2b9d6` | Crime event changes, new `CrimeConfirm`, `ShipTargeted`, `Statistics` |
| Journal manual | v38; v39 to v41 are not published | No official 4.5 description yet |
| EDDN public relay (read only, documented consumer endpoint) | `tcp://eddn.edcd.io:9500/`, 10 December 2026 from 19:12 UTC, 21 minutes, 25,157 messages (24,730 from game version 4.5.0.0) | Real tokens, module symbols and IDs, station services |
| EDSY published ship data | 425009901, file date 2026-12-06 (before release; site code CC BY-NC 4.0, game facts are Frontier's) | Copperhead hull class, module mass and power. Its module IDs match the live ones. |
| EDCD/FDevIDs | `c7c29f7a13df` (unchanged) | No 4.5 rows yet |
| EDDN schemas | `4ad669bb7bbe` (unchanged) | 4.5 messages are accepted by the live relay |
| Coriolis | site build of 2026-11-25 | No Copperhead yet |
| Spansh | API document 3.5.0 (was 3.3.0) | Route planners are now documented |
| EDMC, EDDiscovery, EDDI | Seen publishing 4.5.0.0 journal records | Their source and release notes were not read (outside this session's repository access) |
| Inara, EDSM | Both refuse automated reading | Manual copies of 2026-12-05 still apply |

The relay client sent only the subscription. Uploader identifiers were dropped on arrival. A small set of system records is kept as a test fixture (`go/internal/navcontext/testdata/eddn-4.5.0.0-systems.json`). Every other 4.5 test record is synthetic and says so.

## Matrix

### Journal, Status and CAPI

| Finding | Component | Status |
| --- | --- | --- |
| `CommitCrime` and `CrimeVictim` lose `Faction`, `Bounty`, `Fine` and gain `Jurisdictions[]` | `history/crime.go` | Implemented for `CommitCrime`. `CrimeVictim` is accepted and not shown. |
| New `CrimeConfirm`; `CrimeBountyPayoff` uses `Jurisdictions[]` with `CrimeTier` | `history/crime.go` | Implemented from the schema; awaiting game evidence for the amounts' exact meaning |
| `Statistics.Crime` and `.Smuggling` change | `providers/adapters.go` | Unaffected: ERIDION reads only the bank balance from this event |
| `ShipTargeted` gains unconfirmed Power amounts | — | Unaffected: describes other ships, not used |
| `Loadout.Hot` removed | `history/fleet.go` | Unaffected: kept when present, never required |
| Unknown events and fields | journal, history, live pipeline | Implemented: tested on a running host and on a 45,000-event profile |
| `Status.json` fields, flags, `GuiFocus` | `paritystate` | Schema unchanged; `LegalState` now read. Awaiting game evidence for new values. |
| Key bindings file | `gamecontrol` | No change announced; awaiting game evidence |
| CAPI market, shipyard, outfitting | `providers` | Unaffected: live CAPI messages carry the new symbols in the same shape |
| CAPI profile crime or notoriety fields | `providers` | Awaiting game evidence; nothing is assumed |

### Copperhead and modules

| Finding | Component | Status |
| --- | --- | --- |
| Copperhead is `MediumSmuggler01` (`129051871`), medium pad | `catalog/shipyard.csv` | Implemented: name, armour, Ship pages, Fleet, telemetry. Pinned since 31 December. |
| Core PP6 Thr6 FSD5 LS4 PD7 Sens6 Fuel5; optional 6, 6, 5, 5, 5, 5, 4, 4, 2, 1 (one size 6 and one size 5 for cargo) | Ship pages show the game's own Loadout slots | Confirmed by the patch notes and EDSY. ERIDION has no outfitting planner, so there is nothing to restrict. |
| Hardpoints 2 large, 4 medium; 4 utility | — | EDSY only; not stated as fact in the app |
| Jump range and route fuel | `g4c-fsd-stock.json`, Loadout | Unaffected: uses the fitted drive, reported mass and tank |
| Hull heat, mass lock, acceleration | — | Awaiting upstream; nothing is shown |
| Ship image | — | Unaffected: ERIDION ships no hull images |
| Manifest Scan Neutraliser, Emissions Sink Stabiliser (Copperhead only), Scanner Scrambler, FSD Destabiliser Mine Launcher S/M/L | `catalog` | Implemented; IDs seen in live listings |
| Mk II Cargo Rack, size 5 | `catalog` | Implemented |
| Rapid Plasma Accelerator (`129055876`), Super Low Emissions Powerplant (`129055874` 5A, `129055873` 6A) | `catalog/resolve.go` | Implemented by numeric ID. They share the standard module's symbol: without an ID ERIDION shows the generic name and never guesses. Since 31 December the names come from the pinned list, which calls the power plants "Heat Efficient Power Plant". |
| Kill Warrant Scanner removed | blueprint lists, `catalog` | Implemented: no blueprint offers it. Recorded loadouts keep it unchanged. No live listing sells it. |
| Reimbursement for removed modules | — | No amount is calculated. A later real Loadout or balance is recorded as usual. |
| "Experimental Weapon Stabiliser" slot category is now "Experimental" | — | Unaffected: the category is not shown; the module keeps its name |
| AX missile racks ending in `_refined` seen in live listings | `catalog` | Awaiting upstream: shown by symbol, no statistics |
| Anaconda Mk II, Panther Clipper Mk II and Caspian Explorer need a large pad; Type-8 does not | `catalog.LargePad` | Implemented (Powerplay source suggestions used an older list) |
| Rhino SRV is `mev_rhino` | `catalog.VehicleKind` | Implemented: it is an SRV, never an owned ship. Community evidence. |
| Rhino minerals | `commodity.csv` | Unaffected: already in the pinned list |

### Crime and punishment

| Finding | Component | Status |
| --- | --- | --- |
| Legal status word | Commander page | Implemented: the game's own word; left out when not reported |
| Confirmed, unconfirmed and paid amounts per faction, Power or Pilots' Federation | Commander page | Implemented: newest records as reported. No balance is calculated, because the journal gives no opening balance. |
| Crime tier | Commander page | Implemented where reported (payments only) |
| Ship notoriety | — | Awaiting game evidence: no known field. Not shown, not derived. |
| Vouchers (income) and liabilities | BGS tally, Commander page | Unaffected: already separate |
| Commander notoriety, hot modules, impound fee, old clearing rules | — | Unaffected: ERIDION never modelled them |
| Surrender, prison, illegal passengers | — | Awaiting game evidence |

Crimes recorded by an earlier ERIDION build were stored without details. Rebuilding history restores them from the original journals.

### Systems, security and factions

| Finding | Component | Status |
| --- | --- | --- |
| Government token is still `$government_Anarchy;`, now called Criminal | `catalog/system_terms.go` | Implemented |
| `$GAlAXY_MAP_INFO_state_anarchy;` now appears only for systems without a government: Un-policed | same | Implemented. Confirmed on 11 December by the maintainer's journal: the game's own label is "Un-policed". |
| New tokens `$GALAXY_MAP_SECURITY_low_criminal;`, `_medium_criminal;`, `_high_criminal;` | same | Implemented |
| Records from before 4.5 | same | Implemented: they keep "Anarchy"; stored records are never rewritten |
| Faction government and state tokens | BGS pages | Unaffected: `Anarchy` and the state names are unchanged in real records. Provider pages show the provider's value. |
| Spansh mixes old words and new tokens | `providers` | Implemented: both are accepted. A bare "Anarchy" is not turned into a criminal level. |
| Galaxy Map | `atlas` | Unaffected: the signed dataset has no government or security classes |

### Services

| Finding | Component | Status |
| --- | --- | --- |
| Interstellar Factors (`facilitator`) | Nearest services | Unaffected: never offered. None of 1,557 live station records lists it. |
| Record Cleaner is `UnderworldContact` | Nearest services | Implemented: exact listing only. Evidence: 18 stations listed it. All were in criminal hands or engineer bases, and the 12 whose system level was also seen were in medium or high criminal systems, as the patch notes require; the journal's statistics call this payment "underworld". |
| Administrative Contact | — | Awaiting game evidence: no separate token; possibly part of `contacts` |
| Black market | — | Unaffected: shown as reported |
| Prison ships | — | Awaiting game evidence: docking records not seen |

### Providers

| Provider | Status |
| --- | --- |
| Spansh | Implemented: planner requests follow the published 3.5.0 limits (range from 10 LY; no zero distance limit; no empty final destination). Its ship list has no Copperhead yet. |
| EDDN | Unaffected. 4.5 items are not in the publication inventory, so a station snapshot that contains one is withheld. Publication stays disabled. |
| Inara, EDSM | Unaffected in code; awaiting upstream statements about 4.5 names |
| EDAstro, Canonn, Raven, EliteBGS, Frontier sign-in | Unaffected: only counts, page assets or added fields changed |

### Earlier G4I behaviour

| Finding | Status |
| --- | --- |
| Nomad to mothership: the game now keeps the plotted route | Unaffected: vessel events never cleared ERIDION's route, an explicit clear still does. Regression test added. |
| Auto plan | Implemented: renamed **Auto copy**. If the itinerary does not confirm the arrival in time, nothing is copied. |
| First start after an upgrade that rebuilds derived views | Implemented: the rebuilt view stays on display during the catch-up import. Before, a display could briefly read empty ranks and materials (an older defect, found by CI). |

## Evidence still needed from a real 4.5 session

On the gaming PC, in PowerShell. The first command copies only the listed event types and removes names; nothing is uploaded.

```powershell
$j = "$env:USERPROFILE\Saved Games\Frontier Developments\Elite Dangerous"
$out = "$env:USERPROFILE\Desktop\eridion-4.5"; New-Item -ItemType Directory -Force $out | Out-Null
$new = Get-ChildItem "$j\Journal.*.log" | Where-Object LastWriteTime -ge '2026-12-09'
$new | Get-Content | Where-Object { $_ -match '"event":"(CommitCrime|CrimeConfirm|CrimeBountyPayoff|CrimeVictim|PayFines|PayBounties|Died|Resurrect|ClearImpound|Loadout|Docked|LaunchSRV|Statistics|ModuleSell|ModuleSellRemote)"' } |
  ForEach-Object { $_ -replace '"(Commander|FID|Victim|Victim_Localised|KillerName|KillerName_Localised|ShipName|ShipIdent)":"[^"]*"', '"$1":"REMOVED"' } |
  Set-Content "$out\events.jsonl"
$new | Get-Content | ForEach-Object { if ($_ -match '"event":"(\w+)"') { $matches[1] } } | Group-Object | Select-Object Name, Count | Export-Csv "$out\event-names.csv" -NoTypeInformation
```

Copy `Status.json` from the journal folder to the same output folder, under a new name each time, while:

1. clean, in normal flight;
2. carrying an unconfirmed bounty;
3. after an authority scan has confirmed it;
4. silent running in a Copperhead with the Emissions Sink Stabiliser;
5. the Galaxy Map is open.

Most useful events, in this order: one crime from unconfirmed to confirmed to paid; a Loadout with an engineered or Merc Gear power plant; a dock at a station with a Record Cleaner; a dock at a prison ship; a login while driving the Rhino.
