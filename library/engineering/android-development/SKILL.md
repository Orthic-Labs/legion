---
name: android-development
description: "Build, change, debug, test or optimize native Android apps: Kotlin, Compose or Views, Gradle, adb, Rust JNI, Play release. Keep hosts."
paths:
  - "**/*.kt"
  - "**/*.java"
  - "**/build.gradle"
  - "**/build.gradle.kts"
  - "**/settings.gradle"
  - "**/settings.gradle.kts"
  - "**/gradle/libs.versions.toml"
  - "**/AndroidManifest.xml"
metadata:
  legion:
    domain: engineering
    tier: paths
    version: 1.0.1
    effects: [source-read, repository-write, artifact-write, process-exec, network-request]
    host_requirements: []
    phone_capable: false
---

# Android development

Deliver requested Android behavior with evidence from affected app, variant & runtime.
Platform expertise within Legion's existing authority & effect controls.

1. Identify app/module, UI stack, application ID, variants, min/target/compile SDK,
   Gradle wrapper, AGP/Kotlin/JDK pins, native ABIs & existing build/test commands.
   Read repository instructions before choosing APIs or tools.
2. Preserve Compose, Views/Fragments, Java, Kotlin, Rust/Tauri & current persistence or
   dependency injection choices. Compare device API availability separately from
   target-SDK behavior changes. Load only the reference the change needs:
   - State, lifecycle, effects, accessibility & adaptive UI: [Compose & Kotlin](references/compose-kotlin.md).
   - Permissions, services, WorkManager, recording, Keystore & storage: [Platform APIs](references/platform-apis.md).
   - Wrapper, toolchain, adb, emulator/device tests, Play preparation: [Build, testing & release](references/toolchain-testing-release.md).
   - Rust boundaries, native packaging & RightKit ownership: [Rust interoperability](references/rust-interop.md).
3. For execution or tool-dependent work, bind host dependencies only to selected routes in
   [route resources](references/route-resources.json). Detect → select → reuse → authorized
   setup when missing → verify → continue. Read-only advice needs no SDK. Respect repository
   build admission before commands that configure, compile, test or package. Discover actual
   commands before using task-name examples. Missing tooling leaves coverage unverified; do
   useful source work meanwhile.
4. Implement the smallest coherent change; verify the UI/platform/FFI boundary at its layer. Exercise denial, cancellation, process recreation, backgrounding or
   hardware behavior where implicated; reuse existing tests & fixtures.
5. Report source revision, artifact/variant, toolchain, device/API/ABI, commands & observed
   outcomes. Distinguish source review, JVM tests, emulator evidence, physical-device
   behavior & signed distribution evidence.

## Boundaries

- Loading this skill grants no account, credential, device-reset, upload, publication,
  persistent integration or unrelated dependency changes. Existing authorization governs
  setup & execution; avoid repeated approval for authorized work.
- Reuse shared RightKit owners where applicable. Inspect actual source and integration
  evidence; a package declaration, README or dependency resolution proves no Android bridge.
- Compose with Architect (architecture), Debugger (diagnosis), QA (test method) and Designer
  (visual work); each retains ownership. Full-repository Audit stays user-invoked.
- Preserve other platforms; an Android request authorizes no app rewrite or migration to
  Compose Multiplatform, Navigation 3 or newest AGP.

[Source manifest](config/source-manifest.json) and [third-party notices](references/third-party-notices.md)
record sources and reuse limits.
