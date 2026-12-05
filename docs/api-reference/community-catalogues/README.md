# Community models and plugins

Labels: **[Official]** provider documentation · **[Community]** community-maintained documentation · **[Observed]** behaviour ERIDION observed or probed · **[ERIDION]** an ERIDION implementation decision, not a provider rule.

These are not network APIs, but ERIDION depends on their published data or models. Their pins and licences are already recorded in the repository; this page only indexes them.

| Dependency | Use in ERIDION | Pin and licence |
| --- | --- | --- |
| EDCD coriolis-data | Stock module statistics and FSD figures | `go/internal/catalog/PROVENANCE.md`, `upstream-sources.lock.json` (MIT code; game data is Frontier IP) |
| EDSY | Fuel and range estimate model | `go/internal/catalog/PROVENANCE.md` (pinned commit link) |
| EDDI | Range and FSD attribute model | `go/internal/catalog/PROVENANCE.md` (pinned commit link) |
| EDMC-BioScan, EDMC-ExploData | Biological values and conversion | `go/internal/history/modules.go`, `go/internal/fieldops/bioconvert/convert.go`, `docs/licenses/g2k/` |
| LandingPad, EDMC-NeutronDancer, BGS-Tally | Built-in modules | `go/internal/history/modules.go`, `docs/integrations/landing-pad.md`, `docs/licenses/g2k/` |

## Documents and coverage

<!-- BEGIN GENERATED: documents -->
**ERIDION integration**

- `go/internal/catalog/PROVENANCE.md`: Coriolis stock statistics, EDSY and EDDI range models
- `go/internal/history/modules.go`: Built-in modules: LandingPad, NeutronDancer, BGS-Tally, EDMC-BioScan
- `go/internal/fieldops/bioconvert/convert.go`: EDMC-BioScan and ExploData conversion
- `docs/licenses/g2k`: Licences of the bundled plugins

**Reference documents** (from `manifest.json`)

None beyond the repository documents listed above.

**Coverage**

- Missing: nothing known
- Open questions: none recorded
<!-- END GENERATED: documents -->
