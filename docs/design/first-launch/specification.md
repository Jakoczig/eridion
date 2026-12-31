# ERIDION — first-launch design specification

**Design reference:** the accompanying interactive HTML concept is the visual source of truth. This is a proposed design for maintainer approval, not authorization to modify production code.

## Visual direction

Use the approved Stellar River emblem without alteration, the bundled Jura variable font, ERIDION orange `#FA9600`, pale cyan `#8CCFE9` and ice `#D9F6FF` over the existing dark terminal theme. The first launch is deliberately distinct from the ordinary launcher Settings page: an immersive branded boot, single-purpose pages, a restrained starfield, sparse angled panels, and a quiet progress indicator. No collapsible provider list, decorative badges, long onboarding essays, or duplicated help text. Preserve 16:9 desktop composition and responsive narrow windows. Respect reduced-motion settings.

The prototype controls are for design review only. Never implement those controls in the actual onboarding. Demo commander names, illustrations, credential completion and file discovery results are placeholders, not actual live data.

## Ordered flow

### 1. Welcome and prerequisite checks

Show **Welcome to ERIDION Terminal** with a larger animated logo.

**Stellar River boot animation (approved emblem geometry; first launch only):** start with the logo artwork hidden within the existing boot composition. Ignite the seven small stars sequentially in route order, from the top of the river down to the large radiant eighth star. Begin at about 450 ms, stagger the stars by 150 ms, and give each a brief 170 ms glow that settles to its original ice color. After the eighth star has finished appearing (about 1.67 s), reveal the connecting cyan route and both orange wings together in a fast single flash/fade-in (about 1.70–1.93 s). Leave the fully assembled original emblem visible, with no changed geometry, color, size or position and no repeated flash. Keep the existing welcome title and boot rings. The regular header emblem stays static. In reduced-motion mode reveal the complete emblem immediately without the ignition or flash. The ignition begins only when the launcher window actually shows the page (22 December): until then everything is held at its first frame. The composition is centred in the window as a whole, with the artwork centred in its rings and room reserved for all three checks, and shrinks with a lower window before it scrolls. The animation must never imply that prerequisite checks passed. Begin checking for a valid Elite Dangerous installation first, then the correct journal folder. Animation is tied to actual check progress; it must not pretend success. Do not equate an installed game with a currently running process. Handle supported Windows/Linux installations and launchers using the existing discovery architecture.

- **No verified installation:** show the install instruction; only **Close**. Do not continue to onboarding.
- **Game installed, automatic journal discovery unsuccessful:** show **Have you run Elite Dangerous at least once?** with **Yes** and **No**.
  - Yes: enter or browse for the journal directory manually, validate the actual journal files, let the user correct an invalid selection.
  - No: instruct the user to run the game at least once and restart ERIDION; only **Close**.
- **Game and journal found:** continue automatically. No redundant journal confirmation.
- Discovery still running or an indeterminate failure is not an empty result. Never enable completion or choose a commander from a stale/unfinished scan. Keep prerequisite and profile readiness explicit. Never set the setup completion marker on a closed or interrupted wizard.

### 2. Commander profile

With one verified local commander, adopt it with multi-commander mode still disabled. With several, show the discovered commander cards and explicitly select one; do not silently select the latest and do not enable multi-commander mode. If no commander identity is available yet, wait for or guide the player to a journal with a verified commander before enabling account-specific permissions.

Offer optional local profile picture import (Choose picture / Skip). Use existing portrait selection, size/type validation and private per-account storage. The picture never goes to an external provider.

### 3. External services

Intro: explain that online references supplement game journals, Read retrieves information, and Write shares selected live gameplay only for a separately authorized game session. Services may receive the player's IP and relevant game data. Historical journal replay must never be published.

Present **one provider per page**, not a list of expandable cards. A small progress indicator shows position among the ten services. Each page contains the service name, one short description, and only supported permissions.

| Provider | Read | Write | Account authorization |
|---|---|---|---|
| Frontier | Yes | No | Existing OAuth PKCE via system browser; never ask for Frontier password |
| EDSM account | Yes | Yes | Commander-bound personal API key |
| EDSM public reference | Yes | No | None |
| EDAstro | Yes | Yes | None |
| EDDN | No | Yes | None |
| Inara | Yes | Yes | Commander-bound personal API key |
| Spansh | Yes | No | None |
| EliteBGS | Yes | No | None |
| Raven | Yes | No | None |
| Canonn | Yes | No | None |

Use the host's provider capabilities, gates and permitted categories as the authority. Display credentials only when a selected permission needs them. Never persist secrets in frontend storage or diagnostics. Include a way to leave the service Off without signing in. **Defaults (maintainer's decision, 22 December, replacing "everything starts Off"):** for a genuinely new profile, every supported Read, every supported Write and every supported upload category of an available service is preselected as Allow, and the sign-in or credentials that need it are asked for on the same page. These are proposals: showing a page stores and allows nothing, and continuing from it is the player's confirmation for that service. Off is always one click away, and **Skip service** passes a service without credentials and leaves it off. A service whose page was answered is never proposed to that commander again, also when the setup is interrupted. Services blocked by a policy gate are not proposed. Permissions that a page does not name (Inara's separate community-goals consent) are not proposed. Write requires at least one selected category. On upgraded/partial-reset profiles, and for a setup interrupted in an earlier version, prepopulate existing authorized choices without widening permissions, everything else Off; the owner may review them. Preserve the separation between saved consent and actual publication. Credentials and permissions must remain bound to the selected verified account. Use the existing owner RPCs and OS credential vault rather than introducing a second consent system.

Keep the provider flow sequential but allow Back. Failed sign-in or credential validation must be explained inline without clearing unrelated choices. Next must not send requests to a skipped service. Existing authorizations and provider states should not be misrepresented or lost while the wizard is loading.

### 4. Spansh route planning and auto-routing

Explain that Spansh can calculate routes, and ERIDION's optional auto-routing selects/plots the next stop using in-game navigation. It does not pilot the ship or trigger jumps.

Use this concise caution (maintainer's decision, 26 December, replacing "Frontier's policy is not settled for this feature"): **Optional automation. Frontier's rules restrict automation in the game, and turning auto-routing on is your own decision. ERIDION plots routes only: it does not fly your ship or start hyperspace jumps.** Do not imply an approval or endorsement by Frontier. Installers, README, release notes and website say the same ([blockers.md](../../release/blockers.md), P1).

- Show **Enable auto-routing** and **Not now**. No auto-routing by default.
- If Spansh Read was declined earlier, require a distinct explicit opt-in to Spansh Read before enabling auto-routing. Do not silently widen consent.
- If enabled, display binding setup and reuse the real existing check/repair path. Show the arrow keys and the controls that are preserved. Compatible configurations need no file writes. Show the actual proposed changes before explicit application. Do not alter unrelated controls, overwrite player changes, or bypass a conflict. Allow continuing without auto-routing; leave that feature off unless compatible and authorized.
- Ordinary planning remains independently available when Spansh Read is allowed.

### 5. Galaxy Map

Ask only whether the player wants to enable the detailed Galaxy Map. The small stellar-density illustration is conceptual, not a live dataset.

- Yes: Enable Galaxy Map and Enable detailed local atlas on. Enable Galaxy atlas and Spatial atlas; automatic checks at startup on and pause on metered connections on. Existing download verification, consent, cache limits, and disk requirements remain in force. Do not start a full offline atlas download in onboarding.
- No: Galaxy Map and detailed local atlas off; both atlas download paths stopped. Do not delete already downloaded data without explicit consent.
- Do not expose cache sizes, individual check toggles, or offline mode on this page. They remain in normal Settings.

### 6. Completion

Show a compact summary (selected commander, number of enabled provider services, auto-routing, Galaxy Map) and **Finish setup**. Only save the completion marker when discovery and applicable choices are resolved; use the existing private host setting. After the first successful completion return to the ordinary launcher. Ordinary launches must not re-show the wizard. Deliberate setup record reset reopens onboarding without discarding existing settings.

## Implementation and test boundaries

This prototype does not implement native discovery, network requests, credentials, actual game binding edits, or persistence. It illustrates the approved screen sequence and states. Production must reuse existing canonical host controls and preserve all current privacy, account scope, session sharing, TLS/paired-display, and upload restrictions.

Required verification:
- all welcome/check branches, including slow discovery and missing journal, no false completion;
- single versus multiple commander, portrait skip/selection;
- service-by-service Read/Write controls, credential and OAuth cancellation, explicit category consent; proposals on a new profile only, nothing allowed before Continue, opt-outs and skips kept after an interruption;
- no requests without the appropriate consent and no history publication;
- Spansh read off, auto-routing decline, compatible bindings, explicit repair, conflict, failed write and retry;
- Galaxy Map yes/no defaults, no offline download without separate authorization;
- wizard Back, Close, restart, partial profile reset, preservation of existing settings;
- actual rendered browser screenshots at desktop 16:9 and a narrow launcher window, including ordered star ignition, wings and route revealing together only after the eighth star, static final emblem and reduced-motion/keyboard checks.

Keep normal Settings and the existing gameplay terminal unchanged. The design is for maintainer approval before implementation; do not merge, release or deploy merely because this prototype exists.
