# G4F host game controls

The host enables game actions in the launcher under Settings → General → Key Controls. Opt-in defaults to off. This only changes ERIDION settings. It never modifies Elite’s binding files.

**Keys.** Every action follows the game by default; a key chosen in the launcher wins. ERIDION reads:

- `StartPreset.4.start` (or the highest version present) in `%LOCALAPPDATA%\Frontier Developments\Elite Dangerous\Options\Bindings`. Players document its four lines as general, ship, SRV and on foot; only the ship line is used. `StartPreset.start` is the older single-preset form.
- The preset with that name: the highest `MajorVersion.MinorVersion` among the player's files, else the built-in file in the installation's `ControlSchemes`.

Changed files are noticed within five seconds, and the binding is read again immediately before a key is sent. If the selected preset is missing or malformed, no key is detected; another preset is never used instead. Supported keys are single unmodified letters, digits, function keys and the navigation cluster. Controller-only bindings, modifiers, unsupported keys, keys that move on a non-English layout, and keys shared by two actions are explained in the launcher and need a chosen key.

The main display and authenticated paired displays use the same typed gameplay actions, one executor and a single permission policy. Each action needs explicit acknowledgment and a host-issued ticket for the same live commander and flight context. A ticket is good for one click. The next one is issued together with the finished operation, so the player can click again at once; nothing is repeated without a new click. Elite writes Status only when something changes, so its age does not matter: the running session, the flight conditions and the focused game window decide. Repeating the same operation ID returns its current result. Focus gain has a six-second deadline. Settings changes, changes in account, loss of game focus, invalid flight state, disconnect, revocation and the launcher’s emergency cancel stop an operation. An action sends at most one key-down/key-up pair.

The Windows AMD64 driver accepts the foreground Elite executable in an existing discovered Steam or Epic installation. It compares the executable path and window/process identity again immediately before input, checks the held binding key, modifiers and Windows keys, sends physical scan codes, and attempts to release its own key if Windows accepts only the down event. Windows input integrity can prevent an otherwise supported configuration from working. Linux and other builds keep the manual workflow. [Windows SendInput](https://learn.microsoft.com/en-us/windows/win32/api/winuser/nf-winuser-sendinput) · [Keyboard state](https://learn.microsoft.com/en-us/windows/win32/api/winuser/nf-winuser-getasynckeystate)

| Action | Host behavior | Confirmation |
| --- | --- | --- |
| Ship lights, night vision | Main ship, no game panel open. Also docked, landed and in supercruise. | A Status written after the input with the opposite flag. A timeout is unconfirmed. |
| Landing gear, hardpoints | The same, but not in supercruise, docked or landed. | The same. |
| Cargo scoop | The same, but not in supercruise or docked. | The same. |
| Route to next stop | Copies the next unfinished stop of the active itinerary to the gaming PC clipboard. Sends the Galaxy Map key only when Status shows the map closed; an open map is left as it is. The key is held for 150 ms and always released (13 December: the map ignored a key-down and key-up inserted together, while the ship switches accept that). The map is never closed by ERIDION, and the press is never repeated. The pilot searches and plots in the game. | Finished when Status reports the Galaxy Map open (GuiFocus 6), or unconfirmed after 5 seconds. A plot is never awaited. |

**Ship status telemetry (12 December, final round).** Four things are kept apart:

- *What the pages show*: the last Status the host accepted. A Status file that is briefly empty, half written or being replaced does not erase it.
- *Whether input may be sent*: the session is running, the commander and ship are verified, and the latest accepted Status allows the action. Status is ordered by the host's acceptance order, not by comparing the game's clock with this PC's clock, so a game clock that differs from the PC's (13 s in the 12 December session) no longer withdraws the controls. An older Status read after a newer one is rejected; a Status from before the session or loadout boundary is rejected.
- *Temporary write uncertainty*: an unreadable or partial read marks the telemetry uncertain without erasing it. Before input the host waits up to 1.5 s for a valid current Status; if none arrives the action is cancelled with the reason shown in the tooltip, and the next click works again.
- *Confirmation*: only a Status accepted after the key was sent, with the flag changed, confirms an action. Re-reading unchanged data creates no event and confirms nothing. Uncertainty during confirmation is tolerated until the window ends. A second toggle is never sent automatically.

Cancellations are logged with a precise reason (launcher or setting change, display disconnected or revoked, commander changed, session or ship changed, game state not allowed, no current ship status, focus lost, binding changed, itinerary changed). Buttons carry their state and pending styling; routine messages are not printed beneath them.

Each operation keeps the key it was armed with. If the game's binding for the action changes before input, the operation is cancelled; immediately before input the binding files are read again and must still bind exactly that key.

The planned route remains separate from the game's observed route. The game has no key binding that clears its plotted route (Journal manual v38: `NavRouteClear` is only written when the player clears it), so **Clear planned route** on the Route page is local: ERIDION stops showing that plotted route until the game reports a new one. The game's own plot and `NavRoute.json` are untouched, and saved itineraries are a separate thing. The workflow ends at the manual game UI. It has no generic input, external commands, route advancement on copy or selection, or flight automation.

Automated verification drives the controls through the real Status ingestion (`gamestate.TestNativeControlsThroughStatusIngestion`: atomic, empty-then-valid, partial-then-valid and older-after-newer writes, with the game clock 13 s ahead of, equal to and 13 s behind the PC's, 20 consecutive cycles each; stationary and ignored-key cases). It also uses a fake input and tests duplicate requests, simultaneous display requests, denied launcher permissions, binding validation, focus loss, account and route changes, revocation, emergency stop, stale Status and verified route evidence. Windows was cross-compiled on Linux. Physical gameplay acceptance is separate.
