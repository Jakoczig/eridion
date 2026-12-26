ERIDION @VERSION@

A companion terminal for Elite Dangerous.

Your settings, history, portraits, maps, sign-ins and paired displays are not
in this folder. They are in ERIDION's profile, which updates, repairs and the
uninstaller leave alone:

  Windows   %APPDATA%\eridion-go
  Linux     ~/.config/eridion-go

Updates: Launcher > Settings > General. ERIDION looks for new versions, but
downloads and installs one only when you approve it. The version before an
update is kept in "app.previous" and comes back by itself if a new one does
not start. To go back yourself:

  Windows   ERIDION.exe --restore-previous
  Linux     eridion-launcher --restore-previous

Auto-routing (Windows) is off until you set it up. Frontier's rules restrict
automation in the game, and turning auto-routing on is your own decision.
ERIDION plots routes only: it does not fly your ship or start hyperspace
jumps.

License: GNU General Public License, version 3 (LICENSE.txt). Components of
others are listed in THIRD-PARTY-NOTICES.txt. The complete source code of this
version is offered beside the downloads:

  https://eridion.org/releases/

ERIDION is not affiliated with or endorsed by Frontier Developments. It uses
imagery from Elite Dangerous, which is copyright Frontier Developments plc.
