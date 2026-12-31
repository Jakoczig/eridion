# Elite Dangerous binding files

Labels: **[Official]** provider documentation · **[Community]** community-maintained documentation · **[Observed]** behaviour ERIDION observed or probed · **[ERIDION]** an ERIDION implementation decision, not a provider rule.

## Contract summary

- **[Community]** Presets are XML files with a `Root` element (`PresetName`, `MajorVersion`, `MinorVersion`), a `KeyboardLayout` and one element per control with `Primary` and `Secondary` slots (`Device`, `Key`, optional `Modifier`). An unused slot is `Device="{NoDevice}" Key=""`.
- **[Community]** Element names used by ERIDION: `GalaxyMapOpen` (ship); `UI_Up`, `UI_Down`, `UI_Left`, `UI_Right`, `UI_Select`, `UI_Back` (UI panel); `CamTranslateForward`, `CamTranslateBackward`, `CamTranslateLeft`, `CamTranslateRight`, `CamTranslateUp`, `CamTranslateDown`, `CamYawLeft`, `CamYawRight`, `CamPitchUp`, `CamPitchDown`, `CamZoomIn`, `CamZoomOut`, `GalaxyMapHome` (Galaxy Map camera) — EDRefCard `bindingsData.py`; EDAPGui reads `UI_*`, `GalaxyMapOpen`, `CamTranslateForward` and `CamTranslateRight` from real files.
- **[Community]** Keyboard key names: `Key_UpArrow`, `Key_DownArrow`, `Key_LeftArrow`, `Key_RightArrow`, `Key_Enter`, `Key_Numpad_Enter`, `Key_Delete`, `Key_Backspace`, `Key_Space`, `Key_LeftControl`, `Key_RightControl`, `Key_V` (EDAPGui `directinput.py`).
- **[Observed]** `Options\Bindings\StartPreset.4.start` holds four lines; ERIDION reads line 1 as the General preset and line 2 as the Ship preset. A custom preset is stored as `<Name>.<major>.<minor>.binds`. Built-in presets are in the installation's `ControlSchemes` folder.
- **[Observed]** Maintainer, 13 December 2026: with the default WASD Galaxy Map translation, UI Panel Up moves the galaxy instead of selecting the search bar; moving the four translations to the arrow keys fixes it, and the 11-step search-and-plot sequence then works.
- **[ERIDION]** Compatibility (13 December, second round): the sequence's keys come from the active presets. Every unmodified keyboard key of UI Panel Up, Select, Right, Down and Galaxy Map camera yaw right is a candidate, primary or secondary. A key is usable only when no other control the game answers in the Galaxy Map uses it (UI panel and Galaxy Map camera controls, and the Galaxy Map key); combinations are searched for five distinct keys. The translation does not need the arrow keys. Compatible bindings are ready without any setup or file change.
- **[ERIDION]** Keyboard layouts: on QWERTZ layouts only Y and Z (Hungarian also 0) are treated as moved, on AZERTY A, Q, W, Z and M, on known QWERTY layouts none; an unknown layout keeps the earlier conservative set. This rule applies to the targeting keys; the ship switches keep their accepted rule.
- **[Observed]** Maintainer, 17 December 2026: putting UI navigation (`UI_Up`, `UI_Down`, `UI_Left`, `UI_Right`) on the arrow keys, instead of the translations, also fixes it and keeps the player's Galaxy Map camera keys.
- **[ERIDION]** Since 17 December the repair puts the four UI navigation controls on the arrow keys (an empty slot first; otherwise a keyboard slot whose key another Galaxy Map control answers; never a controller or joystick slot) and reports an arrow another Galaxy Map control already uses. An earlier translation repair is undone during the next explicit setup, only where a slot still holds what ERIDION wrote; the record keeps the original values across setups. The repair never writes a built-in preset (it derives a custom preset named `ERIDION`), never writes while the game runs, backs up first, replaces files atomically and restores only its own slot changes; a derived preset the player changed later stays selected, and one still used by another control context is not deleted.
- **[Official, unverified here]** Frontier's EULA restricts automation software. Its page refused automated retrieval; a forum moderator statement reported by search results defines automation as more than one in-game action per button press. Route to next stop and Auto-target send such a sequence; they are opt-in and must be reviewed before any public distribution.

## Documents and coverage

<!-- BEGIN GENERATED: documents -->
**ERIDION integration**

- `go/internal/webapp/game_bindings.go`: Reads StartPreset and the selected presets: ship switches, Galaxy Map key, UI panel and Galaxy Map camera keys
- `go/internal/webapp/targeting_bindings.go`: Spansh auto-targeting setup and restore (the only writes, owner-authorized, game closed)
- `go/internal/gamecontrol/keys.go`: Key names to keyboard scan codes

**Reference documents** (from `manifest.json`)

- **EDRefCard bindingsData.py (binding element catalogue)** (`edrefcard-bindings-data`, community)
  - Source: <https://github.com/richardbuckle/EDRefCard/blob/master/www/scripts/bindingsData.py>; version `branch master, read 2026-12-13`; retrieved 2026-12-13
  - Licence: see repository; copy: link-only
  - Limitations: Element names and descriptions (Group, Name) read from the source; the file was read in part. Not a Frontier contract.
- **EDAPGui EDKeys.py (binding names read from .binds)** (`edapgui-edkeys`, community)
  - Source: <https://github.com/SumZer0-git/EDAPGui/blob/main/EDKeys.py>; version `branch main, read 2026-12-13`; retrieved 2026-12-13
  - Licence: see repository; copy: link-only
  - Limitations: An automation tool that reads the newest .binds file; its key names and DirectInput codes match the game's files as it reads them. Not a Frontier contract.
- **EDAPGui directinput.py (key names to scan codes)** (`edapgui-directinput`, community)
  - Source: <https://github.com/SumZer0-git/EDAPGui/blob/main/directinput.py>; version `branch main, read 2026-12-13`; retrieved 2026-12-13
  - Licence: see repository; copy: link-only
  - Limitations: Maps the game's key names (Key_UpArrow, Key_Enter, Key_Delete, Key_LeftControl, Key_V …) to DirectInput scan codes.
- **Elite Dangerous EULA and Terms of Use** (`frontier-ed-eula`, official)
  - Source: <https://frontierstore.net/ed-eula>; version `unknown`; retrieved 2026-12-13
  - Licence: Frontier terms; copy: unavailable
  - Limitations: Refused automated retrieval (HTTP 403) on 2026-12-13; read it in a browser. Search results quote it as prohibiting cheats, automation software and other unauthorised software.

**Coverage**

- Missing: Frontier publishes no binding file format or element list; Frontier's EULA refuses automated retrieval (HTTP 403)
- Open questions: Which StartPreset line holds the Galaxy Map camera and UI panel controls: ERIDION uses line 1 (General); physically confirm with mixed General and Ship presets; Whether the game accepts a custom preset named ERIDION as the General preset: physically confirm; Frontier's terms restrict automation, and a reported moderator statement defines it as more than one in-game action per button press: review before any public distribution
<!-- END GENERATED: documents -->
