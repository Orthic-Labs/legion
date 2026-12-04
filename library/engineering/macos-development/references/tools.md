# Tools by workflow

Each workflow names exactly one tool. `lg-mobile-build` runs the MobileBuildMCP CLI.
`legion apple` is Legion's native Apple capability. "none" means source reading and editing only.

| Workflow | Tool | Notes |
| --- | --- | --- |
| Build | lg-mobile-build | Repository's Xcode or SwiftPM command; keep the raw log and exit status |
| Test | lg-mobile-build | Focused Swift or XCTest checks on the selected scheme or package; Cargo checks stay with the project's own commands |
| Run and debug | lg-mobile-build | Stage or launch the .app through the project's runner; launch proof stays native evidence |
| Logs | lg-mobile-build | Unified log evidence only for a concrete hypothesis; no sensitive payloads |
| Profiling and memory evidence | legion apple | profile, flamegraph, memgraph and build-log routes |
| Build analysis | legion apple | build-analysis over supplied text or files |
| Docs lookup | legion apple | docs route over local DocSet data |
| Release and App Store Connect | legion apple | app-store route; signing, notarization, upload and publication stay gated |
| Catalog and preflight | legion apple | `legion apple catalog --input '{}'`, `legion apple preflight --input '{"list":true}'` |
| Source reading and editing | none | No tool is required |

Setup: the lg-mobile-build recipe is in [tool setup](tool-setup.md#mobilebuildmcp). Before any
invocation, set `MOBILEBUILDMCP_SENTRY_DISABLED=true` in the process environment (telemetry opt-out).

Legion apple's `project.*`, `swiftpm.*`, `simulator.*`, `device.*` and `debug.batch` routes are not
the selected tool for the rows above. Compatibility adapters (asc, ascctl, AXe, RocketSim, xcbeautify)
are optional and are not the tool for any row.
