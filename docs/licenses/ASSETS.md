# Pictures, icons and fonts

Licensing review for 1.0.0, 23 December 2026. The record is [`assets.json`](assets.json); `tests/build/asset-licences.test.cjs` fails if a distributed picture or font is not in it. `THIRD-PARTY-NOTICES.txt` in every package is made from it.

| Asset | Origin | Right to distribute | Kept |
| --- | --- | --- | --- |
| ERIDION emblem, application icons, galaxy density | Made for ERIDION | Own work, GPL-3.0 | Yes |
| Jura | The Jura Project Authors | SIL Open Font License 1.1 | Yes |
| 41 controller drawings | EDRefCard, recoloured by DAEDALUS | **MIT.** Its licence covers the whole repository | Yes |
| Textures of planets and stars, noise, lines, grid, pointer | Iain Collins (ICARUS Terminal), 2021 to 2023 | **ISC** | Yes |
| Icon font | ICARUS and DAEDALUS; partly after edassets.org and symbols of the game | ISC and GPL-3.0; the game's symbols belong to Frontier | Yes, see below |
| Lock picture | DAEDALUS, made in GIMP | GPL-3.0 | Yes |
| **38 engineer portraits** | Pictures of the game, through Odyssey Materials Helper | Belong to **Frontier** | Yes, see below |
| **13 Powerplay portraits** | Frontier's artwork, probably through Inara | Belong to **Frontier** | Yes, see below |
| **Galaxy background** | Picture of the game's sky, by ICARUS | Belongs to **Frontier** | Yes, see below |
| **Mission category and mining icons** (5) | Symbols of the game, source not recorded | Belong to **Frontier** | Yes, see below |

An earlier version of the register said that portraits and drawings had no recorded origin. That was wrong: the credits of DAEDALUS Terminal name the source of the engineer portraits, and a script beside the drawings names EDRefCard.

Not distributed any more: the voice recordings, `noise.png`, and six Python scripts that were in the programs beside the drawings.

## Pictures of the game

These files belong to Frontier Developments. No licence of a fan project can give rights in them, and they are not under the GPL. What allows fan projects to use them is Frontier's own published rule for media of the game: not commercially, with a credit, without suggesting an endorsement ([Frontier support](https://customersupport.frontier.co.uk/hc/en-us/articles/4404292442642-How-can-I-use-Elite-Dangerous-media)).

**Decided on 26 December 2026: the pictures stay.** The maintainer has reviewed Frontier's media policy and considers this use permitted. That is the maintainer's assessment. The repository holds no written permission from Frontier, and nothing in ERIDION may claim one. What was found beforehand is in [decisions-o3-o7.md](../release/decisions-o3-o7.md#o3-pictures-of-the-game).

What has to stay with the pictures:

- "ERIDION uses imagery from Elite Dangerous, which is copyright Frontier Developments plc. It is not endorsed by nor reflects the views or opinions of Frontier Developments and no employee of Frontier Developments was involved in the making of it." It is in Credits, the README, both installers and `THIRD-PARTY-NOTICES.txt`. The website has the first sentence and says that ERIDION is not affiliated with or endorsed by Frontier Developments.
- The distinction from the GPL-covered code, in the same places and in the licence column above.
- Non-commercial use: donations are voluntary and unlock nothing.

If Frontier ever objects, these replacements are possible; they are not made:

| Asset | Proposal |
| --- | --- |
| Engineer and Powerplay portraits | The approved placeholder of the commander page: the emblem's line style, with initials and the power's colour |
| Galaxy background | A generated star field in the emblem's colours, from a script in the repository, like the density pictures |
| Category and mining icons | Five new line icons in the style of the icon font |

## Smaller notes

- 40 controller drawings contain photographs of the devices. EDRefCard does not say who took them. If a manufacturer objects, the affected drawing can be removed; the page then lists its controls as text.
- The pictures from which the ICARUS textures were made are not recorded. The author published the results under ISC.
- `edassets.org` shows its terms only with scripts, so they could not be read here. The site is credited.
- The licence text of Odyssey Materials Helper (MIT, according to DAEDALUS) is not in the repository. ERIDION takes only pictures from it, which are Frontier's.
- LandingPad is a reference; none of its code or files is included. A search result names its author differently from ERIDION's Credits ("Bernd Gollesch", not "Bernd Lohmüller"). Please check the project page.
- `resources/data/fandom` (Elite Dangerous Wiki, CC BY-SA) is in the source archive with its notice. No program contains it.
- Screenshots in `resources/images` show the inherited application and are not distributed.
