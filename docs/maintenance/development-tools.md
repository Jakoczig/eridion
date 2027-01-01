# Retained development tools

## Controller SVG annotations

[scripts/annotate-device-svgs.mjs](../../scripts/annotate-device-svgs.mjs) preserves Varzeki's inherited SVG annotation utility, formerly `_dev-scripts-backup/annotate-svgs.mjs`.

It derives `data-label` and `data-labels` annotations for controller diagrams, including device-qualified controls, transformed label boxes, leader paths, and related icons. The [legacy visualizer](../../src/client/components/keybinds-visual.js) consumes those attributes, so this capability remains useful even though the tool is not part of ordinary builds.

**Status: manual reference utility, not a validated asset-generation command.** Moving it did not execute it or regenerate any diagram. Its executable logic and repository-relative path resolution were preserved; only its name and usage comments changed.

The tool writes diagram files in place and relies on `@xmldom/xmldom`. No package of this repository installs it any more; until it is declared, install it in a folder of your own to try the tool. Before promoting it to supported automation:

1. Declare and review its XML dependency explicitly.
2. Add a preview/output-directory mode so regeneration can be reviewed before replacing source assets.
3. Check supported device mappings, annotation counts, transforms, and leader relationships against representative diagrams.
4. Verify repeatability and inspect the generated diff.

The inherited idempotence claim has not been established by this cleanup.

## Diagnostics of the browser suites

[scripts/testing/browser-diagnostics.cjs](../../scripts/testing/browser-diagnostics.cjs) records what the browser and the test host do while a browser suite runs. The suites get it through the shared helpers in `g2d-visual.cjs`. It is test code and not part of ERIDION.

When a suite ends with an error, the job log shows a section *Browser diagnostics*, and the suite's output folder has the same as `diagnostics.json`. A suite that passes writes nothing.

| Recorded | Tells apart |
| --- | --- |
| Each request: method, path, status, and when it was sent, held by the suite, released, answered and ended | A request the page never sent, one the suite did not release, and one the host did not answer |
| Commands that the browser refused, also those that a suite ignores | A lost request and a slow one |
| Web sockets: state and number of messages | A connection that was never opened, and one that closed |
| The host: time until it was ready, exit code or signal, whether the suite asked it to stop, last lines of its error output | A crash and an ordinary stop |
| At a failed wait: does the host answer a direct request, and which page is loaded | A stuck host and a stuck page |

It repeats nothing, makes no wait longer and hides no error. Once a wait has failed, asking for the state takes two seconds at most.

Headers, cookies, bodies, web-socket messages, query strings and the text of the page are never recorded. Folders, user and computer names, e-mail addresses, network addresses and anything that looks like a token are replaced. The suites use fabricated journals only.

Suites that start the program or the browser themselves (`g3k-perf`, `g4g-perf`, `g4g-bioscan-probe`, `g4i-autoswitch-visual`, `g4i-radar-visual`, `g4i-workload-probe`, `g4i-native-first-launch`, `g5d-settings-restart`) are covered only where they use the shared helpers.

The tests use a simulated browser and real processes. No test provokes a failure with real Chrome or Edge, so the first real failure is also the first full trial.

## Retired experiments

The removed `_tmp/` files were machine-specific probes, incomplete SVG diagnostics, or duplicated Steam/ControlSchemes discovery. The old SVG audit's attribute-count regex did not correctly count ordinary `data-label=` attributes.

The removed `extract-armour.js` relied on an external developer-drive cache and a serialization-specific regex. Future catalogue updates belong in the reviewed catalogue pipeline, with canonical identifiers, variants, provenance, and explicit unknowns.

The removed status-watcher experiment shared a content cursor between concurrently active watchers, allowing one observer to suppress another's samples. Its file-mtime difference did not measure native ERIDION or display latency. Future measurements must isolate observer state and separately measure file-to-ingestion, projection, transport, and rendered-display latency on representative workloads.

Original files remain available at the [pre-cleanup source revision](https://github.com/Jakoczig/eridion/tree/eff5fe719b0a82611255cdf846d166a24a7cc228). See the [audit decisions](inherited-files-audit.md) for the complete disposition.
