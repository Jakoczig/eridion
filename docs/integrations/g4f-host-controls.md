# G4F host game controls

The launcher enables game actions for the host. Opt-in defaults to off. The launcher lets the owner select an installed ship bindings preset or enter an explicit supported physical key override. This only changes ERIDION settings. It never modifies Elite’s binding files. Supported bindings are single unmodified keyboard letters, digits and function keys. Joystick-only, modifier chords, and conflicting bindings need a different configured key.

The main display and authenticated paired displays use the same typed gameplay actions, one executor and a single permission policy. Each action needs explicit acknowledgment and a host-issued ticket for the same live commander and flight context. Tickets are one-use for an action after a potential native side effect. Repeating the same operation ID returns its current result. Focus gain has a six-second deadline. Settings changes, changes in account, loss of game focus, invalid flight state, disconnect, revocation and the launcher’s emergency cancel stop an operation. An action sends at most one key-down/key-up pair.

The Windows AMD64 driver accepts the foreground Elite executable in an existing discovered Steam or Epic installation. It compares the executable path and window/process identity again immediately before input, checks the held binding key, modifiers and Windows keys, sends physical scan codes, and attempts to release its own key if Windows accepts only the down event. Windows input integrity can prevent an otherwise supported configuration from working. Linux and other builds keep the manual workflow. [Windows SendInput](https://learn.microsoft.com/en-us/windows/win32/api/winuser/nf-winuser-sendinput) · [Keyboard state](https://learn.microsoft.com/en-us/windows/win32/api/winuser/nf-winuser-getasynckeystate)

| Action | Host behavior | Confirmation |
| --- | --- | --- |
| Toggle landing gear | Sends the explicitly configured binding in freshly witnessed normal-space main-ship flight with no game panel open. | Requires a new live Status observation with the opposite gear flag after input. A timeout is unconfirmed. |
| Prepare next target in game | Reserves the next active itinerary stop and copies the host-resolved system to the host clipboard. Sends the configured Galaxy Map key when Status shows the map is closed. The pilot searches and plots in the game UI. | A fresh, correlated game NavRoute with the exact waypoint system address can confirm the plot. Otherwise ERIDION reports that the pilot must finish or verify the plot manually. A selected intermediate target cannot confirm the route. |

The planned route remains separate from the game's observed route. The workflow ends at the manual game UI. It has no generic input, external commands, route advancement on copy or selection, or flight automation.

Automated verification uses a fake input and tests duplicate requests, simultaneous display requests, denied launcher permissions, binding validation, focus loss, account and route changes, revocation, emergency stop, stale Status and verified route evidence. Windows was cross-compiled on Linux. Physical gameplay acceptance is separate.
