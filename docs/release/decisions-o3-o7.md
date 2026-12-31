# Decisions O3 and O7

**Both were decided by the maintainer on 26 December 2026.** The evidence and options below are those of 24 December, kept as the record of what was known. Not legal advice.

| | Decision | Basis | Done |
| --- | --- | --- | --- |
| **O3** | The pictures stay (option C). | The maintainer has reviewed Frontier's media policy and considers this use permitted. No written permission is in the repository, and none is claimed. | Attribution, non-affiliation and the distinction from the GPL-covered code in both installers, README, website, Credits and notices ([ASSETS.md](../licenses/ASSETS.md#pictures-of-the-game)) |
| **O7, P1** | Auto-routing is part of 1.0.0, unchanged: Windows only, off by default, with the existing checks (option B). | The maintainer's decision. No approval by Frontier is claimed. The risk for a player's account remains; a notice does not remove it. | One wording in the first launch, both installers, both read-me files, README, release notes and website |

The wording:

> Frontier's rules restrict automation in the game, and turning auto-routing on is your own decision. ERIDION plots routes only: it does not fly your ship or start hyperspace jumps.

`tests/build/release-statements.test.cjs` compares the places, and fails if one of them claims an approval or permission by Frontier. The message at the end was not sent; nobody contacts Frontier without the maintainer's order.

Sources below were read on 24 December 2026; Frontier's pages through a search engine or a stored copy.

## O3: Pictures of the game

**What it is about.** 38 engineer portraits, 13 Powerplay portraits, the galaxy background and 5 mission and mining icons ([ASSETS.md](../licenses/ASSETS.md)).

**Wording now**, in Credits and at the end of the README:

> ERIDION uses imagery from Elite Dangerous, which is copyright Frontier Developments plc. It is not endorsed by nor reflects the views or opinions of Frontier Developments and no employee of Frontier Developments was involved in the making of it.

`THIRD-PARTY-NOTICES.txt` adds that these files are not under the GPL and "may be used only as Frontier Developments allows, not commercially".

**Evidence**

- Frontier's [media rules](https://customersupport.frontier.co.uk/hc/en-us/articles/4404292442642-How-can-I-use-Elite-Dangerous-media) allow non-commercial use and name fan pages, community sites, news, articles, fan art and fan videos. **Software is not named.** For other uses they ask people to write to `community@frontier.co.uk`.
- They ask for a credit that names Frontier's permission and the non-commercial purpose. ERIDION's sentence says neither.
- They say nothing about donations. ERIDION's website and README ask for voluntary donations.
- Other free tools show the requested sentence, for example EDSY, which refers to these rules. That shows what is usual, not that it is allowed for ERIDION.
- The consent that the maintainer reports covers automation, targeting and the CAPI, not pictures.

| Option | Effect |
| --- | --- |
| **A. Ask, then keep** | One message, which names a free GPL program, these pictures, their being in a public repository, and voluntary donations. With a yes, use Frontier's credit. The release waits for the answer. |
| B. Replace the pictures | No permission needed. The approved appearance changes: placeholders in the emblem's style, a generated star field, five new icons. They remain in the Git history. |
| C. Keep and publish without asking | Fastest. Rests on a reading that the rules do not state. |

**Recommendation then: A, with B as the way out** if there is no answer by the date you choose. Not C.

With a written yes, Frontier's own form would be: "ERIDION was created using assets and imagery from Elite Dangerous, with the permission of Frontier Developments plc, for non-commercial purposes", followed by the second sentence above.

## O7: The sentence about Frontier's policy

**Wording then**, first launch, page "Plot the next stop.", Windows only (`src/client/components/go-first-run.js`):

> **Optional automation.** Frontier’s policy is not settled for this feature. ERIDION assists route plotting only — it never flies your ship or performs jumps.

**Evidence**

- The [licence of the game](https://www.frontier.co.uk/legal/eula) forbids "automation software". It binds the player, not only ERIDION.
- Frontier's customer support has written in its [forum](https://forums.frontier.co.uk/threads/ai-copilot-system-chatgpt-style-for-immersive-gameplay.639289/) that automation is not permitted, and that it means **more than one action in the game per button press**.
- Auto-routing does that: it opens the Galaxy Map, enters the system and plots the route. The five ship switches send one key each.
- The register recorded Frontier's consent as "maintainer confirmed" (P1) and closed the question. The repository holds no copy, and it is not known here whether it covers this sequence of keys, and all players of a public program. **P1 is open again since 24 December.**
- `main`'s README says that automated targeting is "not approved for public release". The integration had left the sentence out without being authorized to; it is back.

| Option | Wording or effect | Right if |
| --- | --- | --- |
| **A. Remove the sentence** | "**Optional automation.** ERIDION assists route plotting only — it never flies your ship or performs jumps." | You hold a written consent that covers this feature for all players |
| B. Say it more clearly | "**Optional automation.** Frontier's rules restrict automation, and using this is your own decision. ERIDION assists route plotting only — it never flies your ship or performs jumps." | You want to publish without such a text. The risk for players' accounts remains; a warning does not remove it. |
| C. Leave as it is | Unchanged | Only for candidates |
| D. 1.0.0 without auto-routing | The feature stays out until the consent is clear. Routes, copying the next stop and the ship switches remain. A small change with tests. | The consent does not cover it or cannot be found |

**Recommendation then: look at the message from Frontier first.** If it names automatic plotting of routes and a public release, choose **A**. If it does not, choose **D**, and ask Frontier in the same message as for O3. Do not claim an approval in the program or on the website in either case, unless Frontier agrees to be named.

The website's text about auto-routing (`eridion-website` #2) has to follow the choice.

## A message to Frontier (not sent)

> I maintain ERIDION, a free, open-source (GPL-3.0) companion program for Elite Dangerous, and plan its first public release. The website accepts voluntary donations, which unlock nothing. May I ask you to confirm two points in writing?
>
> 1. Pictures: the program and its public source code contain engineer and Powerplay portraits, a galaxy background and a few icons from the game, with your credit line. Is this covered by your media rules?
> 2. Route plotting: if the player switches it on for a route, one press lets ERIDION open the Galaxy Map, enter the next system and plot the route with the player's own key bindings. It never flies the ship or starts a jump. Is this permitted for all players who use the public version?
