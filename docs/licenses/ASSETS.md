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

## Open question: pictures of the game

These files belong to Frontier Developments. No licence of a fan project can give rights in them, and they are not under the GPL. What allows fan projects to use them is Frontier's own published rule for media of the game: not commercially, with a credit, without suggesting an endorsement ([Frontier support](https://customersupport.frontier.co.uk/hc/en-us/articles/4404292442642-How-can-I-use-Elite-Dangerous-media)). **That page refuses automated readers, so its wording was seen only through a search engine and is not verified.** The consent the maintainer reports covers automation, targeting and the CAPI; pictures were not mentioned.

Please open the page in a browser and check three things:

1. Do the rules cover pictures inside a free program, not only videos and websites?
2. Are voluntary donations on the website compatible with "non-commercial"?
3. Does Frontier ask for a certain sentence? ERIDION now shows the sentence of ICARUS Terminal in Credits and in the notices. The search engine quoted this one as preferred: "… was created using assets and imagery from Elite Dangerous, with the permission of Frontier Developments plc, for non-commercial purposes." It claims a permission, so it was not adopted without a check.

If you are in contact with Frontier anyway, one sentence asking about these pictures settles it.

### If the answer is no

Proposed replacements, not made, because they change the approved appearance:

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
