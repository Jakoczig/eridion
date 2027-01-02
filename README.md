# ERIDION Terminal

<img alt="ERIDION" src="resources/branding/eridion-logo.svg" height="120">

A companion terminal for [Elite Dangerous](https://www.elitedangerous.com/) on Windows and Linux: navigation, exploration, exobiology, ship and fleet, engineering and trade, in windows of its own and on other displays in your network.

## Downloads

<!-- downloads -->
**ERIDION 1.0.2** (2027-01-01) for Windows and Linux:

| | File | Size |
| --- | --- | --- |
| Windows, installer | [eridion-1.0.2-windows-amd64-setup.exe](https://github.com/Jakoczig/eridion/releases/download/v1.0.2/eridion-1.0.2-windows-amd64-setup.exe) | 62.4 MiB |
| Windows, portable | [eridion-1.0.2-windows-amd64-portable.zip](https://github.com/Jakoczig/eridion/releases/download/v1.0.2/eridion-1.0.2-windows-amd64-portable.zip) | 63.9 MiB |
| Linux, installer | [eridion-1.0.2-linux-amd64-installer.tar.gz](https://github.com/Jakoczig/eridion/releases/download/v1.0.2/eridion-1.0.2-linux-amd64-installer.tar.gz) | 67.4 MiB |
| Linux, portable | [eridion-1.0.2-linux-amd64-portable.tar.gz](https://github.com/Jakoczig/eridion/releases/download/v1.0.2/eridion-1.0.2-linux-amd64-portable.tar.gz) | 63.6 MiB |

The same files, with their checksums, are at https://eridion.org/releases/1.0.2/. [All files, source archives and release notes](https://github.com/Jakoczig/eridion/releases/tag/v1.0.2). The Windows files are not signed by a publisher, so Windows may warn before the first start. Do not switch any protection off: compare the checksum first.
<!-- /downloads -->

## What it does

- Follows the journal files of the game and keeps your history on your computer.
- Shows your route, the systems on it, bodies, biological signals and sampling distances, your ship, modules, materials and engineers, and your carrier and activities.
- Plans routes with Spansh. On Windows it can also plot the next stop in the game's Galaxy Map (auto-routing). It is off until you set it up. **Frontier's rules restrict automation in the game, and turning auto-routing on is your own decision.** ERIDION plots routes only: it does not fly your ship or start hyperspace jumps.
- Runs on a second screen, tablet or phone that you pair with a code. The connection is not encrypted: use it only in a network you trust.
- Works with Frontier, EDSM, Inara, EDDN, EDAstro, Spansh, EliteBGS, Canonn and Raven Colonial, each only if you allow it. What is read and what is shared is in the privacy notice (Settings › Privacy).
- Looks for new versions and installs one only when you approve it.

## Installing

Windows 10 or 11 (64-bit), or Linux with glibc 2.39, GTK 4 and WebKitGTK 6.0. [Installers and portable files](docs/release/installers.md) explains both. The Windows files are not signed by a publisher, so Windows may warn before the first start; compare the checksum first.

## A second screen

In the launcher, open *Remote Display Server*, choose your private network, and enter the pairing code on the other device. The connection is unencrypted HTTP: pairing controls access, it does not encrypt. Never expose the port to the internet. More: [paired displays](docs/integrations/lan-remote-displays.md).

## What is sent

Reading and writing are separate permissions for each service. Events from your game are sent only after you choose *Share this game session*, and again for each new session. Earlier history is not sent. Services see your internet address, as with any request. What this can and cannot guarantee is in the [publication trust model](docs/integrations/publication-trust-model.md).

## Building and contributing

[BUILD.md](BUILD.md), [CONTRIBUTING.md](CONTRIBUTING.md), [AGENTS.md](AGENTS.md). Please report a security problem privately, through GitHub's *Report a vulnerability*, not in an issue. In a bug report, name the installed version, your system and the steps, and remove private data; never include keys or sign-in codes. Questions about privacy go to `privacy@eridion.org`, not into an issue.

## Support ERIDION

ERIDION is free and open source. If you find it useful and would like to support its continued development, voluntary donations are appreciated. Donations are entirely optional and do not unlock features or confer special access.

### Bitcoin (BTC on-chain)

Bitcoin mainnet address (Taproot, compatible with Bitcoin Core and other Taproot-capable wallets):

```text
bc1pf2ukcljllwmscdzfml6us6lae2suy2pqvjtsvwhgezpx0wqnwccsel4wac
```

### Bitcoin Lightning Network

**[Hungary]Privacyiscoolnow**

[View the Lightning node on Amboss](https://amboss.space/node/0284e3ca3753632c51a7d9a156370161ce2a19af41dbf4966eecf74bf3f7ba0a79)

Node public key:

```text
0284e3ca3753632c51a7d9a156370161ce2a19af41dbf4966eecf74bf3f7ba0a79
```

This is a Lightning node identifier, not a payment invoice or Lightning address. Use a compatible payment method supported by your wallet and the receiving node.

### Ethereum (ETH)

Ethereum mainnet address:

```text
0x08852aa729393d2996db5c7E6455e9191Ad7b017
```

Please verify the destination and network in your wallet before sending. Cryptocurrency payments may be irreversible.

## Credits

ERIDION continues two projects and would not exist without them. **DAEDALUS Terminal** is a fork of [ICARUS Terminal](https://github.com/iaincollins/icarus), and ERIDION is a native successor of DAEDALUS Terminal.

- **[DAEDALUS Terminal](https://github.com/Varzeki/daedalus)** by Varzeki and contributors (GPL-3.0)
- **[ICARUS Terminal](https://github.com/iaincollins/icarus)** by Iain Collins and contributors ([ISC](docs/licenses/ICARUS-LICENSE.txt)). Its name was suggested by [SpaceNinjaBear](https://www.reddit.com/user/SpaceNinjaBear).

It also builds on the work of these people and communities:

- **[SrvSurvey](https://github.com/njthomson/SrvSurvey)** by njthomson: species criteria, exploration values and settlement pad positions (GPL-3.0)
- **[Elite Dangerous Odyssey Materials Helper](https://github.com/jixxed/ed-odyssey-materials-helper)** by jixxed: engineering workflow, and the pictures of the engineers (MIT; the pictures are the game's)
- **[EDRefCard](https://github.com/richardbuckle/EDRefCard)** by Richard Buckle and contributors: controller drawings and binding names ([MIT](docs/licenses/EDRefCard-LICENSE.txt))
- **[EDMC-BioScan](https://github.com/Silarn/EDMC-BioScan)** and **[ExploData](https://github.com/Silarn/EDMC-ExploData)** by Jeremy Rimpo (Silarn): species rules and distances (GPL)
- **[BGS-Tally](https://github.com/aussig/BGS-Tally)** and **[Neutron Dancer](https://github.com/dwomble/EDMC-NeutronDancer)**: references for the activity log and for itineraries
- **[Serge Zaitsev](https://github.com/zserge)**: foundational WebView work used by the inherited Windows application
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

ERIDION uses imagery from Elite Dangerous, which is copyright Frontier Developments plc. It is not endorsed by nor reflects the views or opinions of Frontier Developments and no employee of Frontier Developments was involved in the making of it. ERIDION is unofficial community software, not affiliated with or endorsed by Frontier Developments.
