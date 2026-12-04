---
name: ios-development
description: "Build, change, debug, test or optimize iOS SwiftUI/UIKit apps: concurrency, persistence, Xcode, simulators. Load before Swift UI edits."
paths:
  - "**/*.swift"
  - "**/*.xcodeproj/project.pbxproj"
  - "**/*.xcworkspace/contents.xcworkspacedata"
  - "**/Package.swift"
metadata:
  legion:
    domain: engineering
    tier: paths
    version: 1.0.1
    effects: [source-read, repository-write, artifact-write, process-exec, network-request]
    host_requirements: [legion, lg-mobile-build]
    phone_capable: false
---

# iOS Development

Deliver the requested iOS/iPadOS change with evidence from the affected target. This is
platform expertise within Legion, not a new authority, agent harness, or permission grant.

1. Identify the target, workspace/project/package, scheme, deployment minimum, Swift mode,
   UI framework, persistence stack, and build/test commands. Inspect repository instructions
   and current code before selecting a pattern.
2. Keep the app's architecture and dependencies unless the request requires a change.
   Preserve UIKit, XCTest, Core Data, Tauri/Rust, and other existing choices; modern APIs
   are conditional on the target's SDK and deployment availability.
3. For execution or tool-dependent work, follow the [tool setup](references/tool-setup.md#native-first-lifecycle)
   lifecycle: detect → select → reuse → authorized setup only when missing → verify → continue.
   The agent owns finding and proposing needed tools. Each workflow names one tool:
   `lg-mobile-build` for build, test, run, simulator, device, logs and UI automation; `legion apple`
   for catalog, preflight and extras ([tools](references/tools.md)). Load only the references
   the task needs from the [reference map](references/ios-workflows.md#reference-map).
4. Make the smallest coherent change, then run the existing focused checks and the actual
   platform build/runtime checks required by the change. Fix observed failures within scope;
   distinguish simulator success from device or distribution validation.
5. Report the change, commands/target/tool versions, observed results, unrun checks, and
   material remaining risks. Missing tools or SDKs mean unverified coverage, never a pass.

## Boundaries

- Read-only advice and code review work without Xcode. Execution requirements bind only
  to selected routes in [route resources](references/route-resources.json).
- Discover actual tool capabilities before use. Loading this skill authorizes no installation,
  paid service, model choice, credential setup, account access, upload, or release. Preserve
  Legion's live authorization and effect controls.
- Compose with Architect (architecture decisions), Debugger (systematic diagnosis), QA
  (verification method), and Designer (qualitative UI). Each keeps its ownership; Audit stays
  user-invoked.
- Use macos-development for Mac-specific targets. A multiplatform change may use both;
  shared Swift changes do not justify unrelated platform rewrites or duplicate work.

[Source manifest](config/source-manifest.json) records reviewed sources and reuse limits.
[Third-party notices](references/third-party-notices.md) travel with this standalone bundle.
