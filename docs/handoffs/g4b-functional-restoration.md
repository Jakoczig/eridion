# G4B functional restoration

Branch `go/g4b-functional-restoration`, based on `c044af2e828afe7d4db7139228587f99eedd4c9a`. Frontend `06a69635623c5bfacff51785a33fbb5f09948c9d`, backend ancestry `80f75b82e70c64736cf5ee8744ff110acce54f61`.

| Route | Compatibility and limits |
| --- | --- |
| `/exploration/route` | Original table receives scoped, provenance-checked hops, jump and distance metadata, scoopability and the witnessed current-system survey summary. Route and survey revisions refetch through the existing hook. Credit valuations, predicted fuel depletion and external enrichment are absent. |
| `/exploration/system` | Original table retains live arrival and survey reads. The existing Go projection remains the source of FSS/DSS observations. Full FSD cancel, jump restoration and surface switching parity need separate evidence. |
| `/nav/map`, `/nav/list` | The actual legacy SystemMap layout algorithm runs in the original browser bundle. Go supplies scoped journal bodies and parents with exact decimal-string identifiers. Missing distances are tolerated. Remote station enrichment and full inspector detail remain gaps. |
| `/exploration/biologicals` | The adapter requires fresh, verified surface context, separates rules-based candidates from confirmed organisms, and carries only an ordered sample sequence with matching source and session. It omits surface position, exclusion overlays and surface navigation. Physical gameplay remains unverified. |
| `/eng/raw-materials`, `/eng/manufactured-materials`, `/eng/encoded-materials`, `/eng/xeno-materials` | Original data tables join the pinned catalogue against inventory from Go. Revision notifications refresh the inventory without forwarding raw journals. |
| `/eng/blueprints`, `/eng/engineers` | Original catalogue and grade/component contracts join observed materials, engineer progress and fitted engineering. The original page components remain in place. |
| `/eng/material-planner`, `/eng/wishlist` | Original planner inputs, trader references and algorithms are present. Active-ship wishlist persistence and commander isolation across restart are still incomplete. Neither page has end-to-end acceptance. |
| `/ship/modules`, `/ship/status` | Previously adapted ship layout and inspector. Existing game-action controls require approved typed authority. |
| Remaining original routes | No workflow acceptance. The architecture audit and decision register retain the original route inventory. All placeholders remain as inherited. |

## Wishlist decision

The original wishlist, active ship registry and module goals use origin-scoped browser storage. The Go local listener chooses a new loopback port, and a paired display's active commander can change without changing its browser origin. Exposing a ship ID or reusing the original global active-ship key alone would therefore either lose state after restart or risk showing the previous commander's plans. The trial does not advertise an active legacy ship namespace before persistence is scoped. A durable implementation needs an authenticated commander-and-ship namespace plus a decision on whether paired editors keep their own plans or edit the owner's shared plans.

## Verification boundary and performance

The preview is unsigned and uses disposable synthetic data. The journal pipeline, provider services, consent, account management, database writer and signed atlas remain the native Go services. Compatibility reads use authenticated gameplay scopes and the existing epoch guard. Surface coordinates stay outside the compatibility payload. Launcher management keeps its existing authority.

Windows Edge exercised an FSD charge and waited for Fixture Beta in the original route table, changed systems live, focused the original orbital body and blueprint rows, and observed Iron update from 20 to 22 after a journal append. The evidence bundle includes the screenshots and full browser result. End-to-end comparison against the original Node service remains open.

Equivalent end-to-end comparisons remain unavailable while wishlist persistence and complete route enrichment differ. The Next exports reported 131 kB of shared first-load JS for original v2.2.0, 284 kB for G3L and 180 kB for G4B. These are build-size observations. They do not measure startup, idle CPU, memory or paired-display overhead.
