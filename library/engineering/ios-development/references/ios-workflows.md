# iOS workflows

Use this router for iOS/iPadOS work that needs simulator lifecycle, preview/browser
feedback, App Intents, memory or performance evidence, or SwiftUI composition. Read
only sections relevant to request; preserve existing project targets, deployment
minimum, architecture, & tool setup.

## Choose a workflow

| Need | Read |
| --- | --- |
| Build, launch, inspect UI, logs | [simulator-debugging.md](ios-workflows/simulator-debugging.md) |
| Browser mirror or package preview hot reload | [preview-browser.md](ios-workflows/preview-browser.md) |
| Shortcuts, Siri, Spotlight, widgets, controls | [app-intents.md](ios-workflows/app-intents.md) |
| ETTrace, dSYMs, flamegraphs | [performance-evidence.md](ios-workflows/performance-evidence.md) |
| Memgraph, leaks, retain cycles | [memory-evidence.md](ios-workflows/memory-evidence.md) |
| App shell, routing, sheets, async state, UI patterns | [swiftui-shell.md](ios-workflows/swiftui-shell.md) |
| SwiftUI rendering, glass, refactoring | [swiftui-quality.md](ios-workflows/swiftui-quality.md) |

Every execution workflow starts by identifying workspace/project/package, scheme,
target, deployment minimum, Swift mode, simulator UDID, & bundle identifier. Use
existing setup and tools; optional CLIs are capability references, not automatic
install or enable instructions. Keep raw logs and exact artifact paths.

## Evidence discipline

Source review can identify hypotheses. Build output proves compilation only; a launched
process plus UI description or screenshot proves the visible state; a system-surface
invocation proves App Intent routing; symbolicated ETTrace proves only captured flow;
memgraph comparison proves a leak claim only when same flow, simulator, & app-owned
type or ownership path are compared. Record OS/runtime, configuration, target, and
what was not exercised.

## Availability & boundaries

Gate APIs by actual deployment target. Liquid Glass, newer tab placement, scroll
geometry, matched transitions, background extension, and safe-area bars need
compile SDK interfaces, with runtime `#available` branches for deployment targets.
Keep older fallback behavior. Do not
change entitlements, signing, shared containers, permissions, dependencies, or
simulator state as incidental workflow setup. Do not edit an app project to support
previews when a disposable host is sufficient.

## Shared SwiftUI ownership

Core router and composition principles remain in the shared SwiftUI references. This
router adds iOS execution recipes and points at focused iOS patterns. macOS bundle may
reuse this index for multiplatform source, but validate each native target separately.

## Reference map

Load only the reference the task needs. Paths are relative to this folder.

- iOS lifecycle, navigation, adaptation, permissions, native UI: [iOS platform](ios-platform.md)
- App Intents, Shortcuts, Siri, Spotlight, widgets: [System integration](system-integration.md)
- View identity, state ownership, SwiftUI performance: [SwiftUI](swiftui.md)
- Actors, Sendable, isolation, cancellation, Swift migration: [Concurrency](concurrency.md)
- SwiftData/Core Data models, migrations, fetches, isolation: [Persistence](persistence.md)
- Unit/UI tests, simulator/device evidence, debugging: [Testing](testing.md)
- Module boundaries, dependency injection, code generation: [Architecture](architecture.md)
- Xcode selection, tools, simulator workflows: [Toolchain](toolchain.md)
- Measured build, launch, rendering, memory improvements: [Performance](performance.md)
- Signing, archive/export, TestFlight/App Store preparation: [Release](release.md)
- SwiftUI that must also render on Windows (SwiftRight), third-party package rules: [SwiftRight portability](swiftright-portability.md)
- A cross-platform shell or native bridge: [Rust/Tauri interop](tauri-rust-interop.md)
- Native iOS workflow router and deep workflows: [iOS workflows](ios-workflows.md), [SwiftUI quality](ios-workflows/swiftui-quality.md), [simulator debugging](ios-workflows/simulator-debugging.md), [memory evidence](ios-workflows/memory-evidence.md), [performance evidence](ios-workflows/performance-evidence.md)
- Mac workflow boundary for multiplatform targets: [macOS workflow boundary](macos-workflows.md)
- Build analysis and measured optimization: [Build optimization](build-optimization.md), [benchmarking](build-optimization/benchmarking.md), [compilation analysis](build-optimization/compilation-analysis.md)
- Profiling capture and interpretation: [Profiling](profiling.md), [capture](profiling/capture.md), [hotspots](profiling/hotspots.md), [export](profiling/export.md)
