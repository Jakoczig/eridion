# Direct LAN displays

Use the canonical ERIDION launcher on the game computer to enable Remote Displays. Select the private IPv4 address of the interface shared by your devices and choose an unoccupied port from 1024 through 65535. Allow inbound TCP on that port for the private network in the game computer's firewall. Open the exact `http://address:port` URL shown by the launcher in a browser on the same subnet.

**Pairing (since 12 December 2026).** A display is paired once: choose **Pair a display** in the launcher's Remote Display Server panel and enter the six-character code on the display within five minutes. The display then keeps an HttpOnly, same-site cookie and stays paired across restarts of ERIDION and of the listener, for up to 180 days. Each paired display is listed in the launcher and can be renamed or revoked; revoking closes its open connections at once. An unpaired device gets the pairing prompt only: no gameplay data, no socket. Pairing reuses the device records, code rate limit and commander binding of the HTTPS display mode; grants follow the commander the host selects.

Use this feature on a **trusted private network**. The connection is **unencrypted HTTP**. Pairing keeps unpaired devices out, but it does not protect against someone who can watch or tamper with the network traffic: they can read gameplay data and could copy a display's cookie. Paired displays see current gameplay, including exploration, BioScan and docking, the exploration history and the Local Activity page. Keep the port off public networks and do not forward it through a router or proxy. The game computer remains the authority for launcher settings, credentials, private exports, operating-system media controls and game input. Available Spansh planners use the host's provider settings and display an input confirmation before submission.

Disable Remote Displays in the launcher to close the listener and disconnect open displays. A clean restart can restore a previously enabled listener on the saved address and port. After an interrupted exit, enable it explicitly. If the interface address changes, choose the new address in the launcher and update the browser bookmark.

The canonical launcher stores the LAN endpoint separately in `lan-remote.json`. Earlier direct LAN settings carry forward. Old HTTPS bookmarks, paired-device records and trust material belong to the legacy pairing workflow. The canonical app leaves `remote.json` and TLS files in place for legacy use. Keep the existing private Go profile when upgrading so journal history, discoveries and other local settings remain available.

## What a LAN display can read

A LAN display gets the gameplay reads of the canonical pages. Of the journal operation histories, it reads only those that power a LAN page:

- Community Goals
- Wing, Crew and Squadron
- Carrier status and carrier history
- Fleet, Loadouts, Stored modules and Ownership history

Each history keeps the page's own paging. The trade, market, commodity, mining-sale, Powerplay and module-event ledgers have no LAN gameplay page and are refused with "This history is available on the main display". Since 12 December a paired display also reads the exploration history (paged) and the Local Activity page. Exports, launcher settings and credentials stay on the game computer. Source: `go/internal/webapp/rpc_authority.go` (`lanOperationKinds`, `lanPrivateRPC`). Regressions: `TestLANDisplaysPairOnceAndStopImmediately`, `TestLANPairingPersistsAndIsRevocable`.

The canonical executable does not ship the original developer pages `/test`, `/test/status` and `/test/codex`. The canonical build removes them, and `TestCanonicalExportOmitsRemovedPages` checks the embedded export.

## Local owner sessions (threat model)

The main display and launcher run on `127.0.0.1` with a port that is chosen at random once for each profile and kept (`local-port.json`), because the web view stores the display's settings under the address. Until G5D it changed at every start; it was never a secret or a protection. Any loopback client that sends the exact `Host` and `Origin` of that port can obtain an owner session. Websites cannot do this: browsers do not let a page forge `Origin`, and the exact `Host` check blocks DNS rebinding. A process or another operating-system user on the same computer can. ERIDION therefore treats the local computer as trusted. Do not run it on a shared computer where other local users are not trusted. This design predates G4G and is otherwise unchanged; the G4G independent audit recorded it as AUD-12.
