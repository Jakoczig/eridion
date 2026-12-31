# Contributing to ERIDION

ERIDION continues DAEDALUS Terminal and ICARUS Terminal as a native Go application. You are free to fork it and to make your own application from it; see [LICENSE](LICENSE). Keep the licences, credits and origins of what you change.

How it is built is in [BUILD.md](BUILD.md). The rules for work on external services, for people and coding agents alike, are in [AGENTS.md](AGENTS.md). A green build is not a permission to publish: releases are the maintainer's ([docs/release](docs/release/README.md)).

## Where things are

| Concern | Place |
| --- | --- |
| Journal, game state, history | `go/internal/journal`, `gamestate` and its projections, `history` |
| External services | `go/internal/providers`: shared consent, identity, spacing and storage of answers |
| ERIDION's own website address | `go/internal/site`, and nowhere else |
| Requests of the interface | `go/internal/webapp`; `rpc_authority.go` says what a paired display may ask |
| Updates | `go/internal/update`, `go/cmd/eridion-launcher` |
| Interface | `src/client`: `go-*` components are ERIDION's; the inherited pages are adapted by `scripts/build` |
| Navigation | `src/client/components/primary-navigation.js`, `src/client/lib/navigation-items.js` |

A new page in `src/client/pages` or a handler in the Node service alone does not make a feature of ERIDION: the data comes from the Go service.

## A new workspace

1. Extend the existing projection or a bounded history query. Do not add a second journal reader or do accounting in the browser.
2. Offer it through a checked request in `webapp`, and decide what paired displays may do.
3. Add navigation and page.
4. Test the selected commander, a change of commander, a paired display, a reconnection, and the empty, unknown and offline states.

## Rules that hold everywhere

- Live facts of Frontier come first, then the journal and status files, then all other services equally.
- Unknown stays unknown. Never show a guess or a zero instead.
- Nothing is sent without the permission for it and a shared game session. Tests contact no service.
- An action in the game follows an explicit choice of the player. ERIDION never flies the ship or triggers a jump.
- Settings, sign-ins and permissions belong to the launcher on the game computer.

## Checks

Run what fits the change; the commands are in [BUILD.md](BUILD.md#checks). Every pull request, into any branch, runs all suites on Windows and Linux. Add a test that fails without your change. Use invented data: never put a real journal, key or answer of an account into the repository.

Note the source, version and licence of every rule or data set you bring in ([docs/licenses](docs/licenses/ASSETS.md)).

## The inherited application

`src/service` and `src/app` are kept as a reference. Their handlers offer `getHandlers()` and are registered in `src/service/lib/event-handlers.js`. If you change a shared component, check ERIDION and this service separately.
