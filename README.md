# ERIDION Terminal

<img alt="ERIDION" src="resources/branding/eridion-logo.svg" height="120">

A companion terminal for [Elite Dangerous](https://www.elitedangerous.com/) on Windows and Linux: navigation, exploration, exobiology, ship and fleet, engineering and trade, in windows of its own and on other displays in your network.

**No stable version has been published yet.** 1.0.0 is being prepared; see [docs/release](docs/release/README.md).

## What it does

- Follows the journal files of the game and keeps your history on your computer.
- Shows your route, the systems on it, bodies, biological signals and sampling distances, your ship, modules, materials and engineers, and your carrier and activities.
- Plans routes with Spansh and, if you switch it on, selects the next stop in the game. It never flies the ship or triggers a jump.
- Runs on a second screen, tablet or phone that you pair with a code. The connection is not encrypted: use it only in a network you trust.
- Works with Frontier, EDSM, Inara, EDDN, EDAstro, Spansh, EliteBGS, Canonn and Raven Colonial, each only if you allow it. What is read and what is shared is in the privacy notice (Settings › Privacy).
- Looks for new versions and installs one only when you approve it.

## Installing

Windows 10 or 11 (64-bit), or Linux with glibc 2.39, GTK 4 and WebKitGTK 6.0. [Installers and portable files](docs/release/installers.md) explains both. The Windows files are not signed by a publisher, so Windows may warn before the first start; compare the checksum first.

## Building and contributing

[BUILD.md](BUILD.md), [CONTRIB.md](CONTRIB.md), [AGENTS.md](AGENTS.md). Please report a security problem privately, through GitHub's *Report a vulnerability*, not in an issue.

## Credits

ERIDION continues two projects and would not exist without them. **DAEDALUS Terminal** is a fork of [ICARUS Terminal](https://github.com/iaincollins/icarus), and ERIDION is a native successor of DAEDALUS Terminal.

- **[DAEDALUS Terminal](https://github.com/Varzeki/daedalus)** by Varzeki and contributors (GPL-3.0)
- **[ICARUS Terminal](https://github.com/iaincollins/icarus)** by Iain Collins and contributors ([ISC](docs/licenses/ICARUS-LICENSE.txt))

It also builds on the work of these people and communities:

- **[SrvSurvey](https://github.com/njthomson/SrvSurvey)** by njthomson: species criteria, exploration values and settlement pad positions (GPL-3.0)
- **[Elite Dangerous Odyssey Materials Helper](https://github.com/jixxed/ed-odyssey-materials-helper)** by jixxed: engineering workflow, and the pictures of the engineers (MIT; the pictures are the game's)
- **[EDRefCard](https://github.com/richardbuckle/EDRefCard)** by Richard Buckle and contributors: controller drawings and binding names ([MIT](docs/licenses/EDRefCard-LICENSE.txt))
- **[EDMC-BioScan](https://github.com/Silarn/EDMC-BioScan)** and **[ExploData](https://github.com/Silarn/EDMC-ExploData)** by Jeremy Rimpo (Silarn): species rules and distances (GPL)
- **[EDCD](https://github.com/EDCD)**: FDevIDs, Coriolis data and EDDN
- **[LandingPad](https://github.com/bgol/LandingPad)**: reference for docking pads
- **[EliteDangerousRegionMap](https://github.com/klightspeed/EliteDangerousRegionMap)** by Ben Peddell (MIT)
- **[Canonn Research Group](https://canonn.science/)**: species observations and codex pictures
- **[Spansh](https://spansh.co.uk/)**, **[EDSM](https://www.edsm.net/)**, **[EDAstro](https://edastro.com/)**, **[EliteBGS](https://elitebgs.app/)**, **[Inara](https://inara.cz/)**, **[Raven Colonial](https://ravencolonial100-awcbdvabgze4c5cq.canadacentral-01.azurewebsites.net/About)**: services
- **[Elite Observatory BioInsights](https://edjp.colacube.net/observatory)**, **[Elite Dangerous Exploration Buddy](https://www.panostrede.de/EDEB/)**, **[EDDB](https://eddb.io/)**: references of the inherited project
- Icons: original ones, some inspired by the game, some based on [edassets.org](https://edassets.org). The first loading animation was by [James Panter](http://codepen.io/jpanter/pen/PWWQXK).
- The **[Jura](https://fonts.google.com/specimen/Jura)** typeface (SIL Open Font License)

The origin of every distributed picture and font is in [docs/licenses/ASSETS.md](docs/licenses/ASSETS.md). Each package contains the licences of everything in it.

## Licence

ERIDION as a whole is under the [GNU General Public License, version 3](LICENSE) or later. Pictures of the game are not: they belong to Frontier Developments.

ERIDION uses imagery from Elite Dangerous, which is copyright Frontier Developments plc. It is not endorsed by nor reflects the views or opinions of Frontier Developments and no employee of Frontier Developments was involved in the making of it.
