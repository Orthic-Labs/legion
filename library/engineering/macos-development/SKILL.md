---
name: macos-development
description: "Build, change, debug, test or optimize macOS apps: SwiftUI/AppKit, windows, menus, persistence, Xcode/SwiftPM, release. Keep Rust hosts."
paths:
  - "**/*.swift"
  - "**/*.xcodeproj/project.pbxproj"
  - "**/*.xcworkspace/contents.xcworkspacedata"
  - "**/Package.swift"
  - "**/*.entitlements"
metadata:
  legion:
    domain: engineering
    tier: paths
    version: 1.0.1
    effects: [source-read, repository-write, artifact-write, process-exec, network-request]
    host_requirements: [legion, lg-mobile-build]
    phone_capable: false
---

# macOS Development

Deliver the requested Mac change with evidence from the affected application or component.
This adds platform expertise to Legion; it does not replace its runtime or authority roles.

1. Identify the app's architecture, native boundary, Xcode project/workspace or Swift
   package, schemes, deployment minimum, Swift mode, UI and storage stacks. Read repository
   instructions and existing build/test/release commands first.
2. Preserve SwiftUI/AppKit, Rust/Tauri/Cargo, web UI, XCTest, and current persistence choices.
   A Mac feature is not a mandate to rewrite the app in Swift. Choose APIs against the
   actual SDK/deployment target, not a blanket newest-version assumption.
3. For execution or tool-dependent work, follow the [tool setup](references/tool-setup.md#native-first-lifecycle)
   lifecycle: detect → select → reuse → authorized setup only when missing → verify → continue.
   The agent owns finding and proposing needed tools. Each workflow names one tool:
   `lg-mobile-build` for build, test, run, debug and logs; `legion apple` for catalog,
   preflight and extras ([tools](references/tools.md)). Load only the references the task
   needs from the [reference map](references/macos-workflows.md#reference-map).
4. Implement the bounded change and verify at its actual layer. Swift unit tests, Cargo
   tests, browser tests, native app behavior, and signed distribution each prove different
   things. Use the project's existing checks; exercise native behavior when implicated.
5. Report exact checks and tool/target context, outcomes, unrun coverage, and remaining
   risks. A Linux-only review cannot establish a macOS UI or release pass.

## Boundaries

- Read-only advice and review remain available without Apple tooling. Host dependencies
  are scoped in [route resources](references/route-resources.json), not mandatory installs.
- Discover the connected tools and their versions. No model, paid app, account, credential,
  persistent integration, upload, signing, notarization, or publication is authorized by
  this skill. Follow the user's actual scope and Legion's effect controls.
- Compose with Architect, Debugger, QA, and Designer as appropriate; do not duplicate their
  general workflow or infer authority from platform effects.
- Use ios-development for iOS/iPadOS targets; share only the changes the task genuinely
  requires. Catalyst and multiplatform apps need explicit target-by-target validation.
- Host tools (Xcode, Swift toolchain, `legion apple`, and optional adapters) are declared per
  route in [route resources](references/route-resources.json), not in `dependencies.json`;
  load a route's tools only when that route is selected.

[Source manifest](config/source-manifest.json) records reviewed sources and reuse limits.
[Third-party notices](references/third-party-notices.md) travel with this standalone bundle.
