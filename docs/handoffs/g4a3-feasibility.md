# G4A.3 architecture feasibility

## Decision

Keep Option B as the preferred architecture, with full restoration gated on Engineering and Exploration workflow parity. The code inspection shows that the original client already owns wishlist persistence, material aggregation and trader planning. That shifts the integration boundary to supplying authoritative inputs and a stable ship namespace. Option A would preserve these same client algorithms, but would also need an ownership transfer for the Go profile, provider, consent, history and atlas layers. No equivalent implementation or reliability evidence makes that transfer the smaller option.

## Compatibility work

| Area | Dependency type | Reuse and implementation boundary |
| --- | --- | --- |
| Current-system survey | Missing event contract | The original page already owns refresh and rendering. A revision notification carries no journal fields. The preview build adds one event predicate to the existing refresh handler without changing presentation. |
| Exploration Route | Missing RPC and domain logic | Reuse the original route component. Adapt the typed Go route and port or extract the legacy valuation and fuel projection only after matching their inputs and offline semantics. FSD charge switching already works, but the destination still needs its own data contract. |
| Orbital Map | Data format and missing hierarchy assembly | Reuse the original map and inspector. Go already records parent IDs. A bounded converter must resolve parent chains including barycentres and provide both the nested and flat views. |
| BioScan | Missing RPC, incompatible types and missing correlated context | Reuse the original component. Adapt corrected Go candidates and verified sample sessions separately. Surface navigation requires a verified body-correlated location and an explicit disclosure decision for paired displays. |
| Engineering materials and blueprints | Missing RPCs and catalogue translation | Reuse the original catalogue and source metadata where licensed. Join against scoped Go inventory, keeping unknown counts distinct from zero. Blueprint, engineer and trader lookups need matching symbols and shapes. |
| Engineering wishlist and planning | Missing stable identity and persistence binding | The original wishlist module already persists by ship ID in browser storage. Keep its editing, combined requirements and trader computations. Provide a stable, commander-scoped opaque ship key instead of exposing raw identifiers. Verify reload, account change and paired namespace behavior. Shared persistence across devices is a separate decision. |

The remaining work spans four gameplay surfaces, at least nine original reads across Engineering and Exploration, two compatibility event groups (survey/flight and engineering), and three domain adapters (valuation/fuel, hierarchy and biology). Survey refresh and material inventory translation are narrow. Routing and biological correlation are medium-to-high complexity. Engineering is a multi-input integration even with the planner and wishlist retained. No necessary frontend redesign or second backend was identified. Executing the old service unchanged would introduce competing journal-derived state and is an architectural incompatibility.

## Performance and acceptance blockers

The prior native timings use different ready signals and cannot answer the performance question. The combined workload still lacks a common observable success state. In the candidate, the original FSD destination cannot complete its enriched route read, and the Engineering planner cannot complete its blueprint/material/trader dependency load. A launch-only test with those reads failing would measure a smaller workload. The existing Windows results remain smoke measurements. No new comparative performance result is claimed.

The provider, account, vault, SQLite and atlas implementations are outside the patch. Existing G4A provider and persistence results remain baseline evidence. The new live survey test exercises both authenticated display scopes and retains the previous authority denial assertions.

Windows Edge verified that the original current-system table updated after a synthetic Location change and an FSDJump back, without page reload. The paired and main Go integration also passed for a live arrival. The prior charge switch passed again, with the enriched destination still unavailable.
