# Tools by workflow

Each workflow names exactly one tool. `lg-mobile-build` runs the MobileBuildMCP CLI.
`legion apple` is Legion's native Apple capability. "none" means source reading and editing only.

| Workflow | Tool | Notes |
| --- | --- | --- |
| Build | lg-mobile-build | Repository's Xcode or SwiftPM command; keep the raw log and exit status |
| Test | lg-mobile-build | Focused tests on the selected scheme and destination |
| Run and launch | lg-mobile-build | Launch the resolved installed app path and bundle ID |
| Simulator | lg-mobile-build | One booted UDID; no implicit boot or erase |
| Device | lg-mobile-build | Device evidence stays separate from simulator success |
| Logs | lg-mobile-build | Start capture before relaunch; keep raw output |
| UI automation | lg-mobile-build | Describe the UI before tapping, typing or swiping |
| Profiling and memory evidence | legion apple | profile, flamegraph, memgraph and build-log routes |
| Build analysis | legion apple | build-analysis over supplied text or files |
| Docs lookup | legion apple | docs route over local DocSet data |
| App Store Connect | legion apple | app-store route; signing, upload and publication stay gated |
| Catalog and preflight | legion apple | `legion apple catalog --input '{}'`, `legion apple preflight --input '{"list":true}'` |
| Source reading and editing | none | No tool is required |

Setup: the lg-mobile-build recipe is in [tool setup](tool-setup.md#mobilebuildmcp). Before any
invocation, set `MOBILEBUILDMCP_SENTRY_DISABLED=true` in the process environment (telemetry opt-out).

Legion apple's `project.*`, `swiftpm.*`, `simulator.*`, `device.*` and `debug.batch` routes are not
the selected tool for the rows above. Compatibility adapters (asc, ascctl, AXe, RocketSim, xcbeautify)
are optional and are not the tool for any row.
