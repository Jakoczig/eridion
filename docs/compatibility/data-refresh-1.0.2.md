# Game data in ERIDION 1.0.2: coverage report

Comparison of every game-data catalogue in ERIDION 1.0.1 (`be5af76d`) with maintained sources. Reviewed on 31 December 2026 against Elite Dangerous Live **4.5.0.2** of 17 December 2026, the newest version announced up to that date.

Unknown values stay unknown. Nothing here was estimated or copied from a similar item.

## Before and after

| Catalogue | 1.0.1 | 1.0.2 | Result |
| --- | ---: | ---: | --- |
| Ships and variants | 49 | 50 | Copperhead now in the pinned list |
| Modules (core, optional, hardpoint, utility, Merc Gear) | 1,243 | 1,260 | 17 added, 8 changed, none removed |
| Stock mass and power by module ID | 908 | 921 | 13 added, none changed |
| Drives and Guardian boosters for the jump range | 66 | 71 | Five size 8 SCO drives added |
| Engineering blueprints | 80 | 80 | 77 with new or corrected engineers |
| Blueprint grades | 385 | 386 | One missing grade added, two recipes corrected |
| Engineer entries in blueprints | 246 | 381 | Now by module type where that matters |
| Raw, manufactured and encoded materials | 137 | 137 | Up to date |
| Odyssey assets, goods, data and consumables | 196 | 196 | Up to date |
| Commodities | 270 | 270 | Up to date |
| Engineers (ship and on foot) | 38 | 38 | Up to date |
| Biological species | 118 | 118 | One credit value corrected, see [BioScan conformance](../testing/bioscan-conformance.md) |
| Experimental effects by ship module | 21 lists | 21 lists | Lists unchanged. 17 standard modules had a wrong list or none, now corrected |
| Suits, on-foot weapons, their upgrades and modifications | none | none | No reliable source, see the next section |

## What is current, what is not, and what has no source

"Current" means equal to the newest revision of the named source on 31 December 2026. It does not mean complete: the third column says what the source itself does not have.

**Current**

| Data | Source | What is still missing |
| --- | --- | --- |
| Ships: 50, by name and ID | FDevIDs, December 2026 | Hull, shield and speed figures. ERIDION shows what the journal reports about the commander's own ships |
| Ship modules: 1,260, by name, size and rating | FDevIDs, December 2026 | AX missile racks with symbols ending in `_refined` |
| Stock mass and power | Coriolis, April 2026 | 339 of the 1,260 modules |
| Drives and Guardian boosters for the jump range: 71 | Coriolis, April 2026 | Nothing known |
| Ship engineering: 80 blueprints, 386 grades, 25 engineers | Coriolis, April 2026 | Older than update 4.5. Two new blueprint families have no published materials |
| Experimental effects by ship module: 21 lists | Inherited, equal to Coriolis and EDSY except where noted below | Names only, without materials or figures |
| Raw, manufactured and encoded materials, commodities, Odyssey assets, goods, data and consumables | FDevIDs, December 2026 | About 30 Odyssey symbols and 38 commodities of the old Powerplay |
| All 38 engineers: system, base and steps to unlock | Compared with EDDI and the Odyssey Materials Helper | What the 13 on-foot engineers modify, see below |
| Biological species | BioScan and ExploData | Eight Thargoid organisms |

**Not current, or not verified**

| Data | State |
| --- | --- |
| Descriptions of 672 modules, `modules.json` | Inherited from an unrecorded revision of Coriolis. Used as text only. Newer modules have no description |
| Material traders, places to find materials, stations that sell what engineers ask for | Inherited lists without a maintained source, see *Not verified* |
| Engineering of the modules added with update 4.5 | Coriolis does not have them. EDSY says that the mine launcher cannot be engineered. ERIDION assigns no engineer to them. Merc Gear variants share the symbol of the standard module and are treated like it |
| Nomad and Rhino | Identified from journals and community sources, not from a catalogue |

**No reliable source, so ERIDION has no catalogue**

| Data | What ERIDION does | Why there is no list |
| --- | --- | --- |
| Suits | Shows the commander's own suits, with the name and grade from the journal | FDevIDs does not list suits, and there is no official list |
| On-foot weapons | The same | The same |
| Upgrades of suits and weapons, and their materials | Shows a grade that the journal reports. No costs, no planning | The same |
| Modifications of suits and weapons, their materials, and which of the 13 on-foot engineers makes them | Shows the modifications of the commander's own equipment as the journal spells them. Nothing is planned or assigned | The same |
| Figures of suits and weapons | Shows none | The same |
| Merc Gear figures | Shows what the journal reports for a fitted module | No source ties them to the numeric ID in a way that a second one confirms |
| Synthesis recipes | Takes the effect of an FSD injection from the journal event | No list in the pinned sources |

**ERIDION 1.0.2 therefore has no comprehensive catalogue of Odyssey engineering, and the refresh did not add one.** Two community programs, the Odyssey Materials Helper and EDDI, carry their own tables of suits, weapons and modifications in their program code. They were not compared, verified or copied. Whether to build a catalogue from them is a decision for 1.1.0.

SRVs and fighters are not in FDevIDs. ERIDION only tells them apart from ships. EDDI and the Odyssey Materials Helper list the Nomad (`lander01`) as ERIDION does. For the Rhino (`mev_rhino`) there is still only community evidence.

## Additions

| ID | Item |
| --- | --- |
| 129051870 | Copperhead (`MediumSmuggler01`) |
| 129051872 to 129051876 | Its five armour types |
| 129051855 | Manifest Scan Neutraliser |
| 129051856 | Scanner Scrambler |
| 129051858, 129051857, 129051859 | FSD Destabiliser Mine Launcher, small, medium and large |
| 129055283 | Emissions Sink Stabiliser |
| 129055284 | Mk II Cargo Rack, size 5 |
| 129055873, 129055874 | Heat Efficient Power Plant 6A and 5A (Merc Gear) |
| 129055876 | Rapid Plasma Accelerator (Merc Gear) |
| 128957069, 128957070 | Corrosion Resistant Cargo Rack, sizes 5 and 6 |

ERIDION 1.0.1 already knew the first 15 modules from its own reviewed supplement. They now come from the pinned list, and the supplement keeps only mass, power and slot restrictions. The two corrosion resistant racks are new.

Stock mass and power were added for the size 8 SCO drives, the mining launchers and warhead, one corrosion resistant rack, the size 5 Experimental Weapon Stabiliser and the Agile Boost thrusters.

`FSDinterdictor_Expanded` gained its grade 5.

## Changed records

| Record | Before | After |
| --- | --- | --- |
| Kill Warrant Scanner, five IDs | sold | marked as removed from the game. Old loadouts still show it |
| Mk II passenger cabins 129043777, 129043778 | size 5 | size 6 |
| Experimental Weapon Stabiliser, size 3 (129019260) | no entitlement | Horizons entitlement |
| `ShieldCellBank_Rapid` grade 4 | Hybrid Capacitors, Precipitated Alloys, Sulphur (grade 3 repeated) | Chromium, Electrochemical Arrays, Thermic Alloys |
| `Armour_Explosive` grade 3 | Salvaged Alloys, Vanadium | Salvaged Alloys, Vanadium, Zirconium |
| Engineers of 77 blueprints | those around Colonia missing or incomplete | complete |
| 12 blueprints shared by module types | engineers of one module type only | engineers and grades by module type |
| Manifest scanner | sensor engineers | the engineers of the wake scanner |
| Overcharged weapons | multi-cannon engineers in a record the game never names | included, because the game writes `Weapon_Overcharged` for both |
| Concha Biconcavis | 16,777,215 credits | 19,010,800 credits |

The twelve shared blueprints are the nine weapon ones (efficient, focused, high capacity, lightweight, long range, overcharged, rapid fire, short range, sturdy) and three for utility modules (lightweight, reinforced, shielded).

No ID, symbol or record was removed. Stored commander history is not rewritten.

## Merc Gear and other pre-engineered modules

They share the journal symbol of the standard module and are told apart by numeric ID only. Without an ID, ERIDION shows the generic name and does not guess. Their own statistics are **not** included: no source ties them to the numeric ID in a way a second one confirms. For a fitted module ERIDION uses the engineered values that the game writes to the journal.

## Unresolved

| Item | What is missing |
| --- | --- |
| Blueprints *Thermal Plasma Conversion* (beam, pulse, burst) and *Scoop Rate Enhanced* | No published materials |
| AX missile racks with symbols ending in `_refined` | In no list. Shown by symbol |
| Statistics of Merc Gear | See above |
| Stock mass and power of 339 modules | Most (armour, Mk II cabins) are only in EDSY, whose licence does not allow copying. 28 are Merc Gear |
| Corrosion Resistant Cargo Rack, size 6 | Its mass is in one source only |
| About 30 Odyssey symbols (Powerplay, Operations and mission items) | No published numeric ID. The game's own name is shown |
| 38 commodities of the old Powerplay | Not in FDevIDs. The game's own name is shown |
| Eight Thargoid organisms | No permissively licensed credit value with a journal symbol |

### Which effect belongs to which module

The lists were right, but three of the rules that choose one used symbols that the game does not have. Burst lasers were offered the effects of pulse lasers, seeker missile racks those of dumbfire racks, and torpedo pylons none. This is corrected, and a test holds every list to the modules of the pinned catalogue. The chosen effect is a note in the wishlist: no materials or engineers depend on it.

### EDDN

New 4.5 modules stay out of the inventory that may be published to EDDN until each has been reviewed. The two corrosion resistant racks were community goal rewards and are left out as well ([evidence](../../go/internal/catalog/PROVENANCE.md)).

## Sources that disagree

ERIDION keeps the first value.

| Subject | ERIDION | Other source |
| --- | --- | --- |
| Chaff launcher, ammo capacity recipe | Mechanical Scrap, Niobium, Vanadium (Coriolis) | Mechanical Scrap only (EDDI) |
| Multi-servos on mine launcher and torpedo pylon | not offered (as in the Odyssey Materials Helper) | offered (Coriolis) |
| Petra Olmanova, armour | grade 5 (Coriolis) | not listed (EDDI) |
| Petra Olmanova, advanced missile rack | not listed (Coriolis) | "Missiles" (EDDI) |
| Power of 128671262, 128671282, 128777340 | 0.97 MW (Coriolis) | 0.72 MW (EDSY) |
| Mass of 128671323 | 2.5 t (Coriolis) | 2.6 t (EDSY) |
| Mass of 128793118 | 2 t (Coriolis) | 1 t (EDSY) |
| Power of 128915455 | unknown | 0.42 MW (Coriolis), 0.53 MW (EDSY) |
| Optimal mass of the 4D drive | 437.5 t (Coriolis) | 438 t (EDSY) |
| Merc Gear power plants | "Heat Efficient Power Plant" (FDevIDs) | "Super Low Emissions Powerplant" (official notes) |
| FSD Destabiliser Mine Launcher, category | a hardpoint weapon, see below | `internal` (FDevIDs) |
| Regeneration sequence on burst lasers, phasing sequence on multi-cannons, flow control on shield generators, auto loader on AX multi-cannons, incendiary rounds on mining lasers | not offered (as in Coriolis) | listed (EDSY). The first two also match the names of Merc Gear modules |
| Combat bonds for Juri Ishmaak | 1,000,000 credits | 100,000 credits in some community descriptions |
| Radicoida Unicus | 119,037 credits (BioScan) | 952,296 credits (EDDI) |

### The category of the FSD Destabiliser Mine Launcher

FDevIDs lists its three sizes (129051857, 129051858, 129051859) under `internal`. They are the only modules with an `Hpt_` symbol in that category; the ordinary mine launchers are under `hardpoint`. The entry is wrong:

- The official notes of 4.5.0.0 name small, medium and large *hardpoints* for it.
- Its symbol begins with `Hpt_`, as that of every weapon and utility module does.
- EDSY and EDDI both list it as a weapon with a fixed mount.

Nothing in ERIDION shows the wrong category. It reads that field only to recognise Merc Gear, and the slot in the journal decides where a module is shown. The pinned copy is not edited by hand, because it must stay equal to its source. A test names the three rows, so that a correction upstream, or another wrong row, is noticed. The mistake was not reported to FDevIDs; that is for the maintainer to decide.

The name did have an effect in the material planner: it begins with "FSD", so a goal for a frame shift drive on that hardpoint counted as possible. The planner now goes by the symbol.

A value that only the maintainer or a player can settle needs one real record: a Loadout with the module, or the engineer's page in the game.

## Checked and equal

- 901 of 906 stock records that EDSY also has. The other five are in the table above.
- 60 of 61 drives and all five Guardian boosters against EDSY. The range model gives the game's own `MaxJumpRange` for about 46 stock ships.
- Materials of 272 blueprint grades, all 38 engineers with system and base, all 50 ships with pad size, 270 commodity IDs and 196 Odyssey items against EDDI. EDDI lacks only Slaves and Imperial Slaves.
- Names of Odyssey items and engineers' unlock steps against the Odyssey Materials Helper. The unlock steps may share an origin with ERIDION's, so this is not independent proof.
- Experimental effects: 19 of the 21 lists have a counterpart in Coriolis. 17 are equal, and the other two differ only in multi-servos, where EDSY agrees with ERIDION. The two lists for missile racks together equal the one of EDSY. ERIDION's file names an older file of the Odyssey Materials Helper as its origin. That file no longer exists there, so the original revision is not known.
- Security and government terms against FDevIDs.

## Not verified

The material planner uses three inherited lists. No maintained source with a usable licence was found, and they are unchanged. The game moves such things rarely, but a trader or station may have closed.

- `material-traders.json`: 26 traders, a fixed list of 2025. The planner names the nearest one *of these*.
- `material-sources.json`: where materials are found.
- `engineer-unlock-stations.json`: where to buy what engineers ask for.

Of the Node.js files in `src/service/data/edcd/fdevids/`, the desktop application contains only `material.json`, which equals the pinned list. The others, and `coriolis/modules.json`, are older copies that it does not contain. They were not refreshed.

## Sources

All retrieved on 31 December 2026.

| Source | Revision | Licence | Use |
| --- | --- | --- | --- |
| Official update notes, through Steam's public news feed | 4.5.0.0, 4.5.0.1, 4.5.0.2 | Frontier Developments | What changed in the game |
| [EDCD/FDevIDs](https://github.com/EDCD/FDevIDs) | `87e3d7922bf335ac20006fa4c30717937a359033` | no licence file, see [PROVENANCE](../../go/internal/catalog/PROVENANCE.md) | Ships, modules, materials, commodities, Odyssey items: bundled |
| [EDCD/coriolis-data](https://github.com/EDCD/coriolis-data) | `0db9234b5b9ce8c939ea84133d7ce336eea88e27` (April 2026) | MIT for the code, data by Frontier | Stock statistics, drives, blueprints: bundled facts |
| [EDCD/EDDI](https://github.com/EDCD/EDDI) | `2dd21ee240ebd0a619ca053490d154ac4ae36e19` (27 December 2026) | Apache-2.0 | Comparison only |
| [jixxed/ed-odyssey-materials-helper](https://github.com/jixxed/ed-odyssey-materials-helper) | `86d39651355f4fa5f0d826a9a332d6ea68b6a082` | MIT | Comparison only |
| [EDSY](https://edsy.org/) | data file of 10 December 2026 | CC BY-NC 4.0 | Comparison only, nothing copied except the reviewed 4.5 figures named in PROVENANCE |

The public repositories were read anonymously and read-only. The commands that regenerate each file are in PROVENANCE. CI regenerates or hashes every bundled copy.
