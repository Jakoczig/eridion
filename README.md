<p align="center">
  <img src="https://raw.githubusercontent.com/Jakoczig/eridion/e6f7d9cb894fa57b34ac018e81d6a45e0af168e0/resources/branding/eridion-logo.svg" alt="ERIDION stellar river emblem" width="220">
</p>

<h1 align="center">ERIDION Terminal</h1>
<p align="center"><strong>Your ship. Your journey. Your second screen.</strong></p>
<p align="center">A free, open-source native companion for Elite Dangerous.</p>

<p align="center">
  <a href="https://github.com/Jakoczig/eridion/pull/43"><img alt="Development preview" src="https://img.shields.io/badge/status-development%20preview-fa9600?style=flat-square"></a>
  <img alt="Windows and Linux" src="https://img.shields.io/badge/platform-Windows%20%7C%20Linux-8ccfe9?style=flat-square">
  <a href="LICENSE"><img alt="GPL-3.0-or-later" src="https://img.shields.io/badge/license-GPL--3.0--or--later-fa9600?style=flat-square"></a>
</p>

<p align="center">
  <a href="#try-eridion">Preview downloads</a> ·
  <a href="#features">Features</a> ·
  <a href="#external-services">Integrations</a> ·
  <a href="#build-from-source">Development</a> ·
  <a href="#support-eridion">Support ERIDION</a>
</p>

ERIDION (ERID) brings navigation, exploration, exobiology, ship and commander information, engineering, and field tools together in an immersive interface designed for use alongside Elite Dangerous. Run the native desktop application on your game computer, open additional terminal windows, or pair a laptop, tablet, or phone as a dedicated second screen.

A shared Go service, React interface, and local SQLite history keep the displays synchronized without running a separate journal reader for each device. The native application continues the work of [DAEDALUS Terminal](https://github.com/Varzeki/daedalus), itself a fork of [ICARUS Terminal](https://github.com/iaincollins/icarus) by Iain Collins.

## Project status

**Development preview — not a stable release.** As of 14 December 2026, the latest physically tested build described here is [`e6f7d9c`][tested-source]. Its Windows and Linux automated build and verification workflows passed; selected gameplay features have also been physically accepted on Windows.

The [active development branch][native-branch] and [draft PR #43][preview-pr] contain the ongoing G4I work. Final gameplay corrections, release qualification, and repository consolidation are still in progress. The default `main` branch retains the inherited application until the native stack is consolidated.

## Features

| Workspace | Native ERIDION capabilities |
| --- | --- |
| **Ship & commander** | Live ship telemetry, current mass- and fuel-dependent jump range, ship statistics, fitted modules, commander ranks, engineers, fleet, stored modules, and supported on-foot and vehicle information. |
| **Navigation** | Game-route tracking, system and station context, orbital and system maps, and a unified Galaxy Map with local XYZ views and cached galactic density data. |
| **Spansh itineraries** | In-app route planning, imported and saved itineraries, progress tracking, native clipboard assistance, nearest-known-origin fallback, and current jump range with fitted FSD supercharge multipliers. |
| **Exploration** | System and body analysis, scan progress, estimated values, exploration history, and context-sensitive page switching. |
| **Exobiology / BioScan** | Candidate species and estimated biological value, live sampling progress, surface radar, and sample separation circles where position evidence is available. Predictions are distinguished from confirmed observations. |
| **LandingPad** | Highlights the assigned pad on supported station layouts after docking permission is granted; remains available throughout the approach until docking or revocation. |
| **Engineering & inventory** | Blueprint and material information, wishlists, engineer progress, inventories, and supported engineering workflows. |
| **Field operations** | Journal-derived BGS Tally, trade and mining records, carrier information, community goals, and wing, crew, and squadron views where data is available. |
| **Multiple displays** | Native windows and persistent browser pairing on a trusted LAN, touch-friendly layouts, and independently controlled display preferences. |
| **Integrations** | Optional external reference services, Frontier account connection, and consent-based live journal publication. |

The approved orange-and-blue Stellar River emblem is used throughout the native application. The terminal includes an illuminated emblem loader, and the interface retains the original Elite-inspired visual style.

ERIDION provides selected native equivalents of useful community plugin workflows. It is not a general-purpose EDMC Python plugin host. Data coverage varies with the game, provider and available evidence; unsupported or unavailable information is not a guarantee of zero activity.

### Experimental game controls

The Windows preview includes deliberately enabled ship-control actions and an experimental Spansh route-targeting workflow. Full automatic map search and plotting still require physical acceptance. Automated targeting is **not approved for public release** pending clarification of Frontier's automation rules. Ordinary journal, route and clipboard assistance do not require automated game input. ERIDION does not fly the ship or initiate hyperspace jumps automatically.

## Try ERIDION

The following are **unsigned development builds**, not installers or stable releases.

| Platform | Verified preview `e6f7d9c` |
| --- | --- |
| Windows x64 | [Download Windows artifact][windows-preview] |
| Linux x64 | [Download Linux artifact][linux-preview] |

[Matching CI results][verified-ci] · [Latest development and acceptance report][preview-pr]

1. Download and extract the archive to a separate directory.
2. Check the included `SHA256SUMS` and `BUILD-IDENTITY.json` against the matching build revision.
3. Run `eridion-canonical.exe` on Windows or `eridion-canonical` on Linux.
4. Configure the Elite Dangerous journal location and only the external services you want to use.
5. Keep an existing profile backup when upgrading between experimental builds.

GitHub Actions artifacts may require sign-in and expire. If a link is no longer available, consult the delivery comments on the active preview PR for the latest verified build. Do not select an archive solely by a milestone label.

### Runtime requirements

| Platform | Requirements |
| --- | --- |
| Windows x64 | Windows 10/11 and Microsoft Edge WebView2 Runtime. |
| Linux x64 | GTK 4, WebKitGTK 6, and a graphical session with session D-Bus. Stored provider credentials additionally require an unlocked Secret Service and `secret-tool`. |

Linux native packaging and automated verification are available; physical acceptance is not equally complete on every platform. The preview targets the live PC game, not console or legacy-galaxy parity.

### Connect a second screen

Enable **Remote Displays** in the launcher on the game computer, select its private network interface, and open the displayed address on a second device on the same subnet. Use the launcher's pairing code to authorize the display. Paired devices can be renamed and revoked from the launcher and normally remain paired across restarts.

**Use direct LAN mode only on a trusted private network.** Its HTTP traffic is unencrypted; pairing is access control, not encryption. Do not expose the port to the internet or forward it through a router or public proxy. See the [LAN display and security guide][pairing-guide].

## External services

ERIDION's reference lookups and account integrations are optional. Read access is separate from upload consent.

| Service | Supported integration | Current qualification |
| --- | --- | --- |
| [Frontier](https://www.elitedangerous.com/) | OAuth and selected Companion API reads | Account connection implemented; individual endpoint availability varies. |
| [EDSM](https://www.edsm.net/) | System reference data and supported journal publication | Live publication and location updates confirmed. |
| [Inara](https://inara.cz/) | Supported commander and travel synchronization | Live publication and location updates confirmed. |
| [EDDN](https://eddn.edcd.io/) | Supported journal and station data messages | Successful live recipient responses confirmed. |
| [EDAstro](https://edastro.com/) | Supported organic scan and carrier observations; selected reference data | Adapter implemented; eligible live upload still awaiting physical acceptance. |
| [Spansh](https://spansh.co.uk/) | In-app route planning and astronomy lookups | Route calculation and import physically tested. |
| [Canonn](https://canonn.science/), EliteBGS and Raven | Selected research, tick and system reference capabilities | Coverage and external availability vary. |

Not every event type or provider capability is implemented. An authenticated account, successful availability check or HTTP response does not establish complete synchronization. Recent Frontier profile and EliteBGS tick requests have encountered external failures; local journal-based tools continue to operate without those services.

### Your data and consent

Journal history, derived game state and configuration are stored locally. Provider credentials use operating-system protection (Windows DPAPI or a Linux Secret Service-backed encrypted vault).

To publish supported live observations, enable uploads for the desired recipient, select the categories you want to share, supply credentials where required, and choose **Share this game session** in the launcher. Ordinary eligible uploads then proceed automatically. Sharing must be authorized again after a new game session. Historical imports and previously held publication candidates are not automatically sent. Durable duplicate prevention and conservative uncertain-delivery handling are part of the publication pipeline.

Depending on the chosen service and category, a request may include game information and commander identifiers. External recipients also receive ordinary connection metadata such as an IP address. Keep credentials and private journal content out of public bug reports.

See the [publication trust model][publication-model] and [provider capability definitions][provider-capabilities] for the boundaries and residual risks.

## Build from source

The current native implementation is on the [G4I development branch][native-branch]. The default branch's legacy build commands are not instructions for building the canonical Go preview.

The verified native build uses Go 1.26.10, Node.js 24.22.1, a native compiler for SQLite, and the relevant platform development libraries. Linux builds require GTK 4 and WebKitGTK 6 development packages. The [canonical desktop CI workflow][native-ci-source] records the pinned upstream interface checkout, asset staging, build identity, platform resources, native compilation, regression checks and artifact packaging.

For contributors, select the native branch or an exact source revision and use its documented prerequisites. The relevant verification commands include:

```sh
npm ci
npm test
npm run lint:security
npm run lint:go-assets
npm run test:go-assets
npm run build:go-assets
cd go
go test ./...
go vet ./...
```

The canonical asset build requires the pinned original frontend revision to be available locally; follow the workflow's checkout instructions. Use the workflow's platform-specific canonical build step rather than the inherited Windows installer workflow.

| Source location | Purpose |
| --- | --- |
| [go/][go-source] | Native host, journal processing, persistent history, providers and domain logic. |
| [src/client/][client-source] | React interface and gameplay presentation. |
| [scripts/build/][build-source] | Canonical asset preparation and packaging. |
| [docs/handoffs/][handoffs] | Development milestones and implementation notes. |
| [docs/testing/][testing] | Regression and physical acceptance guidance. |

The next milestone is release qualification: security and database-integrity review, dependency and performance checks, consolidation, final platform acceptance, and installation packaging.

For bug reports, include the build revision, operating system, affected view, expected behavior, and steps to reproduce. Use the sanitized diagnostics export in the launcher's Advanced page. Remove private data and never include API keys, OAuth tokens or other credentials.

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

ERIDION builds on years of work by the Elite Dangerous tools community:

- **[DAEDALUS Terminal](https://github.com/Varzeki/daedalus)** by Varzeki and **[ICARUS Terminal](https://github.com/iaincollins/icarus)** by Iain Collins — the project's foundation and inherited interface. The ICARUS name was suggested by [SpaceNinjaBear](https://www.reddit.com/user/SpaceNinjaBear).
- **[EDCD / FDevIDs](https://github.com/EDCD/FDevIDs)** and **[EDSM](https://www.edsm.net)** — game identifiers, community data, and stellar cartography.
- **[SrvSurvey](https://github.com/njthomson/SrvSurvey)**, **[Elite Observatory BioInsights](https://edjp.colacube.net/observatory)**, and **[Elite Dangerous Exploration Buddy](https://www.panostrede.de/EDEB/)** — inherited exploration and biological-analysis references.
- **[EDMC-BioScan](https://github.com/Silarn/EDMC-BioScan)** and **[EDMC-ExploData](https://github.com/Silarn/EDMC-ExploData)** — licensed reference rules and biological data used by the native field tools.
- **[BGS-Tally](https://github.com/aussig/BGS-Tally)** and **[Neutron Dancer](https://github.com/dwomble/EDMC-NeutronDancer)** — field-activity and itinerary workflow references.
- **[Elite Dangerous Odyssey Materials Helper](https://github.com/jixxed/ed-odyssey-materials-helper)** — inherited engineer imagery and engineering-workflow references.
- **[LandingPad](https://github.com/bgol/LandingPad)** — docking-layout templates and the reference for ERIDION's native docking assistant.
- **[Canonn Research Group](https://canonn.science/)**, **[Spansh](https://spansh.co.uk/)**, **[Inara](https://inara.cz/)**, and the historical **EDDB** project — community research, services, and reference material.
- **[James Panter](https://codepen.io/jpanter/pen/PWWQXK)** — the inherited loading animation; **[edassets.org](https://edassets.org)** — icon references; **[Jura](https://fonts.google.com/specimen/Jura)** — the bundled font under the Open Font License; **[Serge Zaitsev](https://github.com/zserge)** — foundational WebView work.

See the [native field-tool credits and retained notices][field-credits] for exact pinned sources, licenses, and integration limits. A reference or credit does not imply full feature parity or endorsement.

## License and game attribution

ERIDION is free, open-source software under **GPL-3.0-or-later**; see [LICENSE](LICENSE). The original ICARUS Terminal was released under the ISC License, and third-party components retain their respective licenses and notices.

Elite Dangerous is copyright Frontier Developments plc. ERIDION is an independent community project and is not affiliated with or endorsed by Frontier Developments. The software is provided without warranty as described in its license.

[native-branch]: https://github.com/Jakoczig/eridion/tree/go/g4i-physical-corrections
[preview-pr]: https://github.com/Jakoczig/eridion/pull/43
[tested-source]: https://github.com/Jakoczig/eridion/tree/e6f7d9cb894fa57b34ac018e81d6a45e0af168e0
[windows-preview]: https://github.com/Jakoczig/eridion/actions/runs/49165680472/artifacts/16702350724
[linux-preview]: https://github.com/Jakoczig/eridion/actions/runs/49165680472/artifacts/16699724438
[verified-ci]: https://github.com/Jakoczig/eridion/actions/runs/49165680472
[pairing-guide]: https://github.com/Jakoczig/eridion/blob/e6f7d9cb894fa57b34ac018e81d6a45e0af168e0/docs/integrations/lan-remote-displays.md
[publication-model]: https://github.com/Jakoczig/eridion/blob/e6f7d9cb894fa57b34ac018e81d6a45e0af168e0/docs/integrations/publication-trust-model.md
[provider-capabilities]: https://github.com/Jakoczig/eridion/blob/e6f7d9cb894fa57b34ac018e81d6a45e0af168e0/go/internal/providers/types.go
[native-ci-source]: https://github.com/Jakoczig/eridion/blob/e6f7d9cb894fa57b34ac018e81d6a45e0af168e0/.github/workflows/go-desktop.yml
[go-source]: https://github.com/Jakoczig/eridion/tree/go/g4i-physical-corrections/go
[client-source]: https://github.com/Jakoczig/eridion/tree/go/g4i-physical-corrections/src/client
[build-source]: https://github.com/Jakoczig/eridion/tree/go/g4i-physical-corrections/scripts/build
[handoffs]: https://github.com/Jakoczig/eridion/tree/go/g4i-physical-corrections/docs/handoffs
[testing]: https://github.com/Jakoczig/eridion/tree/go/g4i-physical-corrections/docs/testing
[field-credits]: https://github.com/Jakoczig/eridion/tree/e6f7d9cb894fa57b34ac018e81d6a45e0af168e0/docs/licenses/g2k
