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
| Prepare next target in game | Reserves the next active itinerary stop and copies the host-resolved system to the host clipboard. Sends the configured Galaxy Map key when Status shows the map is closed. The pilot searches and plots in the game UI. | A fresh, correlated game NavRoute with the exact waypoint system address can confirm the plot. Otherwise ERIDION reports that the pilot must finish or verify the plot manually. A selected intermediate target cannot confirm the route. |

The planned route remains separate from the game's observed route. The workflow ends at the manual game UI. It has no generic input, external commands, route advancement on copy or selection, or flight automation.

Automated verification uses a fake input and tests duplicate requests, simultaneous display requests, denied launcher permissions, binding validation, focus loss, account and route changes, revocation, emergency stop, stale Status and verified route evidence. Windows was cross-compiled on Linux. Physical gameplay acceptance is separate.
