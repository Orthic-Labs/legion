# macOS workflow router

Use this router for native Mac work while preserving an existing SwiftUI, AppKit,
SwiftPM, Xcode, Rust/Tauri, or hybrid shape. First identify target, SDK, minimum OS,
product type, scheme/package product, and current build/test/release path. Load only
the focused reference needed:

- [Build, run, and debug](macos-workflows/build-run-debug.md) for project discovery,
  repeatable shell loops, SwiftPM app staging, launch failures, and debugger/log modes.
- [SwiftPM](macos-workflows/swiftpm.md) for products, resources, GUI-vs-CLI launch,
  package tests, and package graph diagnosis.
- [SwiftUI desktop scenes](macos-workflows/swiftui-scenes.md) for windows, documents,
  commands, menus, settings, menu-bar extras, split views, and inspectors.
- [Window management](macos-workflows/windows.md) for titlebars, drag regions, placement,
  restoration, minimize policy, borderless style, and concrete availability checks.
- [Conditional Liquid Glass](macos-workflows/liquid-glass.md) for system materials,
  toolbar/search/control adoption, custom glass, and older-system fallbacks.
- [AppKit interop](macos-workflows/appkit-interop.md) for representables, coordinators,
  panels, responder routing, pasteboards, and drag/drop.
- [Signing and packaging](macos-workflows/signing-packaging.md) for codesign,
  entitlements, hardened runtime, Gatekeeper, archives, notarization, and installers.
- [Telemetry](macos-workflows/telemetry.md) for Logger, signposts, Console, and
  `log stream` evidence without sensitive payloads.
- [Stable view refactors](macos-workflows/view-refactor.md) for scene ownership,
  file boundaries, selection stability, and narrow AppKit edges.
- [Test triage](macos-workflows/testing-triage.md) for focused Xcode/SwiftPM tests,
  failure classification, and native runtime evidence.

Keep generic SwiftUI state, identity, concurrency, persistence, and testing advice in
their existing references. These workflows add Mac-specific detail and do not mandate
host setup, a new architecture, a new dependency, security relaxation, or a particular
agent/orchestration surface. Every version-specific API needs an active SDK and minimum
OS check with a useful fallback where support requires it.

## Reference map

Load only the reference the task needs. Paths are relative to this folder.

- Windows, menus, documents, focus, keyboard, sandbox/TCC: [macOS platform](macos-platform.md)
- App Intents, Shortcuts, Spotlight, widgets: [System integration](system-integration.md)
- View identity, state ownership, SwiftUI performance: [SwiftUI](swiftui.md)
- Actors, Sendable, isolation, cancellation, Swift migration: [Concurrency](concurrency.md)
- SwiftData/Core Data models, migrations, fetches, isolation: [Persistence](persistence.md)
- Unit/UI tests and native runtime debugging: [Testing](testing.md)
- Module boundaries, dependency injection, code generation: [Architecture](architecture.md)
- Xcode/SwiftPM and optional development tools: [Toolchain](toolchain.md)
- Measured build, launch, rendering, memory improvements: [Performance](performance.md)
- Signing, sandbox, notarization, distribution preparation: [Release](release.md)
- Cross-language implementation and host preservation: [Rust/Tauri interop](tauri-rust-interop.md)
- Native Mac workflow router and deep workflows: [macOS workflows](macos-workflows.md), [AppKit interop](macos-workflows/appkit-interop.md), [windows](macos-workflows/windows.md), [scenes](macos-workflows/swiftui-scenes.md), [build/run/debug](macos-workflows/build-run-debug.md), [signing/packaging](macos-workflows/signing-packaging.md)
- SwiftUI that must also render on Windows (SwiftRight), third-party package rules: [SwiftRight portability](swiftright-portability.md)
- iOS workflow boundary for multiplatform targets: [iOS workflow boundary](ios-workflows.md)
- Build analysis and measured optimization: [Build optimization](build-optimization.md), [benchmarking](build-optimization/benchmarking.md), [compilation analysis](build-optimization/compilation-analysis.md)
- Profiling capture and interpretation: [Profiling](profiling.md), [capture](profiling/capture.md), [hotspots](profiling/hotspots.md), [export](profiling/export.md)
