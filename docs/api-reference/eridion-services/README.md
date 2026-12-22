# ERIDION's own services and protocols

Labels: **[Official]** provider documentation · **[Community]** community-maintained documentation · **[Observed]** behaviour ERIDION observed or probed · **[ERIDION]** an ERIDION implementation decision, not a provider rule.

These are contracts ERIDION defines, all **[ERIDION]**:

- Signed galaxy atlas client for `https://eridion.fitoserver.org`: `go/internal/atlas/protocol.go` and `docs/handoffs/g2o-signed-galaxy-atlas-client.md`.
- Frontier website return: `docs/protocols/eridion-frontier-website-return.md`.
- Galaxy Map data (19 December): the launcher's Enable Galaxy Map keeps the Galaxy atlas installed (installed without a separate step in the desktop build); Enable detailed local atlas adds the Spatial atlas index, metadata and the 350 LY Bubble, with regional data on demand in a cache of 64 MiB to 1 GiB. Check for updates only checks; Update now installs a newer verified release. Offline mode downloads every index and block of the installed release (`go/internal/atlas/spatial_offline.go`) after the owner confirmed `assets_total_bytes` from the signed distribution and the free disk space was checked; two requests at a time, resumable, verified per file, activated only when complete, incremental for a new release.
- **[Observed]** Production spatial release `6f40e0f6b974821ec9bd7a32` (checked 20 December): 38,346 root indexes totalling 8,009,940 bytes, 50,314 blocks, `assets_total_bytes` 711,101,231 (678.2 MiB), Bubble 3,145,059 bytes, manifest 4,590,089 bytes (hash matches the signed distribution). Whether `assets_total_bytes` includes the Bubble package is not stated by the protocol; ERIDION presents it as the full download and adds a 10 % plus 256 MiB disk margin.
- The provider policy and publication trust model: `docs/integrations/g4g-provider-policy.md` and `docs/integrations/publication-trust-model.md`.

## Documents and coverage

<!-- BEGIN GENERATED: documents -->
**ERIDION integration**

- `go/internal/atlas/protocol.go`: Signed galaxy atlas client (eridion.fitoserver.org)
- `docs/protocols/eridion-frontier-website-return.md`: Frontier website return

**Reference documents** (from `manifest.json`)

None beyond the repository documents listed above.

**Coverage**

- Missing: nothing known
- Open questions: none recorded
<!-- END GENERATED: documents -->
