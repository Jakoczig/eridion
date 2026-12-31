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

Two kinds of data have no catalogue in ERIDION, so there was nothing to refresh:

- **Odyssey suits, weapons, upgrades and modifications.** Pages show the names from the game's own journal.
- **Synthesis recipes.** An injection's effect on the jump range comes from the journal event, not from a list.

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
| FSD Destabiliser Mine Launcher, category | as in FDevIDs, `internal` | a hardpoint in the game |
| Combat bonds for Juri Ishmaak | 1,000,000 credits | 100,000 credits in some community descriptions |
| Radicoida Unicus | 119,037 credits (BioScan) | 952,296 credits (EDDI) |

A value that only the maintainer or a player can settle needs one real record: a Loadout with the module, or the engineer's page in the game.

## Checked and equal

- 901 of 906 stock records that EDSY also has. The other five are in the table above.
- 60 of 61 drives and all five Guardian boosters against EDSY. The range model gives the game's own `MaxJumpRange` for about 46 stock ships.
- Materials of 272 blueprint grades, all 38 engineers with system and base, all 50 ships with pad size, 270 commodity IDs and 196 Odyssey items against EDDI. EDDI lacks only Slaves and Imperial Slaves.
- Names of Odyssey items and engineers' unlock steps against the Odyssey Materials Helper. The unlock steps may share an origin with ERIDION's, so this is not independent proof.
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
