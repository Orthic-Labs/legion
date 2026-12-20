# Audit recovery through step 6

## Preserved fixtures

Each destination has the same Git blob as its source at `849a264e`. Commit `0bce9641` moved 277 test fixtures. Step 6 moved the remaining five files, including both license notices. No executable in this directory was required by the ordinary audit.

| path | action | successor or reason |
| --- | --- | --- |
| `engine/crates/legion-audit/assets/axe-core-4.14.0.LICENSE-3RD-PARTY.txt` | moved | `internal/audit/testdata/legacy/assets/axe-core-4.14.0.LICENSE-3RD-PARTY.txt` |
| `engine/crates/legion-audit/assets/axe-core-4.14.0.LICENSE.txt` | moved | `internal/audit/testdata/legacy/assets/axe-core-4.14.0.LICENSE.txt` |
| `engine/crates/legion-audit/assets/axe-core-4.14.0.min.js` | moved | `internal/audit/testdata/legacy/assets/axe-core-4.14.0.min.js` |
| `engine/crates/legion-audit/assets/ponytail-lens.md` | moved | `internal/audit/testdata/legacy/assets/ponytail-lens.md` |
| `engine/crates/legion-audit/src/native_providers/code/gradle_model.init.gradle` | moved | `internal/audit/testdata/legacy/src/native_providers/code/gradle_model.init.gradle` |
| `engine/crates/legion-audit/tests/fixtures/android-lint/baselines/baseline-clean.xml` | moved | `internal/audit/testdata/legacy/android-lint/baselines/baseline-clean.xml` |
| `engine/crates/legion-audit/tests/fixtures/android-lint/baselines/baseline-stale.xml` | moved | `internal/audit/testdata/legacy/android-lint/baselines/baseline-stale.xml` |
| `engine/crates/legion-audit/tests/fixtures/android-lint/baselines/lint-config.xml` | moved | `internal/audit/testdata/legacy/android-lint/baselines/lint-config.xml` |
| `engine/crates/legion-audit/tests/fixtures/android-lint/plain-kotlin/Main.kt` | moved | `internal/audit/testdata/legacy/android-lint/plain-kotlin/Main.kt` |
| `engine/crates/legion-audit/tests/fixtures/android-lint/plain-kotlin/build.gradle.kts` | moved | `internal/audit/testdata/legacy/android-lint/plain-kotlin/build.gradle.kts` |
| `engine/crates/legion-audit/tests/fixtures/android-lint/project/app/build.gradle.kts` | moved | `internal/audit/testdata/legacy/android-lint/project/app/build.gradle.kts` |
| `engine/crates/legion-audit/tests/fixtures/android-lint/project/app/src/main/AndroidManifest.xml` | moved | `internal/audit/testdata/legacy/android-lint/project/app/src/main/AndroidManifest.xml` |
| `engine/crates/legion-audit/tests/fixtures/android-lint/project/app/src/main/kotlin/com/example/MainActivity.kt` | moved | `internal/audit/testdata/legacy/android-lint/project/app/src/main/kotlin/com/example/MainActivity.kt` |
| `engine/crates/legion-audit/tests/fixtures/android-lint/project/app/src/main/res/layout/activity_main.xml` | moved | `internal/audit/testdata/legacy/android-lint/project/app/src/main/res/layout/activity_main.xml` |
| `engine/crates/legion-audit/tests/fixtures/android-lint/project/app/src/phone/res/values/strings.xml` | moved | `internal/audit/testdata/legacy/android-lint/project/app/src/phone/res/values/strings.xml` |
| `engine/crates/legion-audit/tests/fixtures/android-lint/project/app/src/release/res/values/config.xml` | moved | `internal/audit/testdata/legacy/android-lint/project/app/src/release/res/values/config.xml` |
| `engine/crates/legion-audit/tests/fixtures/android-lint/project/app/src/tablet/res/values/strings.xml` | moved | `internal/audit/testdata/legacy/android-lint/project/app/src/tablet/res/values/strings.xml` |
| `engine/crates/legion-audit/tests/fixtures/android-lint/project/lib/build.gradle.kts` | moved | `internal/audit/testdata/legacy/android-lint/project/lib/build.gradle.kts` |
| `engine/crates/legion-audit/tests/fixtures/android-lint/project/lib/src/main/AndroidManifest.xml` | moved | `internal/audit/testdata/legacy/android-lint/project/lib/src/main/AndroidManifest.xml` |
| `engine/crates/legion-audit/tests/fixtures/android-lint/project/lib/src/main/res/values/lib.xml` | moved | `internal/audit/testdata/legacy/android-lint/project/lib/src/main/res/values/lib.xml` |
| `engine/crates/legion-audit/tests/fixtures/android-lint/project/settings.gradle.kts` | moved | `internal/audit/testdata/legacy/android-lint/project/settings.gradle.kts` |
| `engine/crates/legion-audit/tests/fixtures/android-lint/reports/absolute-unresolved.xml` | moved | `internal/audit/testdata/legacy/android-lint/reports/absolute-unresolved.xml` |
| `engine/crates/legion-audit/tests/fixtures/android-lint/reports/doctype-entity.xml` | moved | `internal/audit/testdata/legacy/android-lint/reports/doctype-entity.xml` |
| `engine/crates/legion-audit/tests/fixtures/android-lint/reports/exit-without-errors.xml` | moved | `internal/audit/testdata/legacy/android-lint/reports/exit-without-errors.xml` |
| `engine/crates/legion-audit/tests/fixtures/android-lint/reports/lib-release.xml` | moved | `internal/audit/testdata/legacy/android-lint/reports/lib-release.xml` |
| `engine/crates/legion-audit/tests/fixtures/android-lint/reports/malformed-truncated.xml` | moved | `internal/audit/testdata/legacy/android-lint/reports/malformed-truncated.xml` |
| `engine/crates/legion-audit/tests/fixtures/android-lint/reports/phone-release.sarif.json` | moved | `internal/audit/testdata/legacy/android-lint/reports/phone-release.sarif.json` |
| `engine/crates/legion-audit/tests/fixtures/android-lint/reports/phone-release.xml` | moved | `internal/audit/testdata/legacy/android-lint/reports/phone-release.xml` |
| `engine/crates/legion-audit/tests/fixtures/android-lint/reports/tablet-release.xml` | moved | `internal/audit/testdata/legacy/android-lint/reports/tablet-release.xml` |
| `engine/crates/legion-audit/tests/fixtures/android-lint/reports/unsupported-format.xml` | moved | `internal/audit/testdata/legacy/android-lint/reports/unsupported-format.xml` |
| `engine/crates/legion-audit/tests/fixtures/android-lint/reports/wrong-driver.sarif.json` | moved | `internal/audit/testdata/legacy/android-lint/reports/wrong-driver.sarif.json` |
| `engine/crates/legion-audit/tests/fixtures/android-lint/reports/wrong-lint-version.xml` | moved | `internal/audit/testdata/legacy/android-lint/reports/wrong-lint-version.xml` |
| `engine/crates/legion-audit/tests/fixtures/ast-grep/clean/rules/no-console-error-leak.yml` | moved | `internal/audit/testdata/legacy/ast-grep/clean/rules/no-console-error-leak.yml` |
| `engine/crates/legion-audit/tests/fixtures/ast-grep/clean/rules/no-inner-html.yml` | moved | `internal/audit/testdata/legacy/ast-grep/clean/rules/no-inner-html.yml` |
| `engine/crates/legion-audit/tests/fixtures/ast-grep/clean/sgconfig.yml` | moved | `internal/audit/testdata/legacy/ast-grep/clean/sgconfig.yml` |
| `engine/crates/legion-audit/tests/fixtures/ast-grep/clean/src/probe.ts` | moved | `internal/audit/testdata/legacy/ast-grep/clean/src/probe.ts` |
| `engine/crates/legion-audit/tests/fixtures/ast-grep/planted/rules/no-console-error-leak.yml` | moved | `internal/audit/testdata/legacy/ast-grep/planted/rules/no-console-error-leak.yml` |
| `engine/crates/legion-audit/tests/fixtures/ast-grep/planted/rules/no-inner-html.yml` | moved | `internal/audit/testdata/legacy/ast-grep/planted/rules/no-inner-html.yml` |
| `engine/crates/legion-audit/tests/fixtures/ast-grep/planted/sgconfig.yml` | moved | `internal/audit/testdata/legacy/ast-grep/planted/sgconfig.yml` |
| `engine/crates/legion-audit/tests/fixtures/ast-grep/planted/src/probe.ts` | moved | `internal/audit/testdata/legacy/ast-grep/planted/src/probe.ts` |
| `engine/crates/legion-audit/tests/fixtures/attack-paths/candidates-non-composable.json` | moved | `internal/audit/testdata/legacy/attack-paths/candidates-non-composable.json` |
| `engine/crates/legion-audit/tests/fixtures/attack-paths/candidates-ssrf-chain.json` | moved | `internal/audit/testdata/legacy/attack-paths/candidates-ssrf-chain.json` |
| `engine/crates/legion-audit/tests/fixtures/attack-paths/model.json` | moved | `internal/audit/testdata/legacy/attack-paths/model.json` |
| `engine/crates/legion-audit/tests/fixtures/authenticated-artifacts/node-ci/attestation.json` | moved | `internal/audit/testdata/legacy/authenticated-artifacts/node-ci/attestation.json` |
| `engine/crates/legion-audit/tests/fixtures/authenticated-artifacts/node-ci/envelope.json` | moved | `internal/audit/testdata/legacy/authenticated-artifacts/node-ci/envelope.json` |
| `engine/crates/legion-audit/tests/fixtures/authenticated-artifacts/node-ci/results.sarif` | moved | `internal/audit/testdata/legacy/authenticated-artifacts/node-ci/results.sarif` |
| `engine/crates/legion-audit/tests/fixtures/authenticated-artifacts/node-ci/test-results.json` | moved | `internal/audit/testdata/legacy/authenticated-artifacts/node-ci/test-results.json` |
| `engine/crates/legion-audit/tests/fixtures/authenticated-artifacts/trust-enrollment-with-secret.json` | moved | `internal/audit/testdata/legacy/authenticated-artifacts/trust-enrollment-with-secret.json` |
| `engine/crates/legion-audit/tests/fixtures/authenticated-artifacts/trust-enrollment.json` | moved | `internal/audit/testdata/legacy/authenticated-artifacts/trust-enrollment.json` |
| `engine/crates/legion-audit/tests/fixtures/authenticated-artifacts/xcode/build-receipt.json` | moved | `internal/audit/testdata/legacy/authenticated-artifacts/xcode/build-receipt.json` |
| `engine/crates/legion-audit/tests/fixtures/authenticated-artifacts/xcode/envelope.json` | moved | `internal/audit/testdata/legacy/authenticated-artifacts/xcode/envelope.json` |
| `engine/crates/legion-audit/tests/fixtures/bench/001-hardcoded-secret/app.js` | moved | `internal/audit/testdata/legacy/bench/001-hardcoded-secret/app.js` |
| `engine/crates/legion-audit/tests/fixtures/bench/002-negative-apikey-label/app.js` | moved | `internal/audit/testdata/legacy/bench/002-negative-apikey-label/app.js` |
| `engine/crates/legion-audit/tests/fixtures/bench/003-vulnerable-dep/package-lock.json` | moved | `internal/audit/testdata/legacy/bench/003-vulnerable-dep/package-lock.json` |
| `engine/crates/legion-audit/tests/fixtures/bench/003-vulnerable-dep/package.json` | moved | `internal/audit/testdata/legacy/bench/003-vulnerable-dep/package.json` |
| `engine/crates/legion-audit/tests/fixtures/bench/004-negative-dep-latest/package-lock.json` | moved | `internal/audit/testdata/legacy/bench/004-negative-dep-latest/package-lock.json` |
| `engine/crates/legion-audit/tests/fixtures/bench/004-negative-dep-latest/package.json` | moved | `internal/audit/testdata/legacy/bench/004-negative-dep-latest/package.json` |
| `engine/crates/legion-audit/tests/fixtures/bench/005-dead-code/app.js` | moved | `internal/audit/testdata/legacy/bench/005-dead-code/app.js` |
| `engine/crates/legion-audit/tests/fixtures/bench/005-dead-code/legacy-discount.js` | moved | `internal/audit/testdata/legacy/bench/005-dead-code/legacy-discount.js` |
| `engine/crates/legion-audit/tests/fixtures/bench/005-dead-code/package.json` | moved | `internal/audit/testdata/legacy/bench/005-dead-code/package.json` |
| `engine/crates/legion-audit/tests/fixtures/bench/006-negative-reachable/app.js` | moved | `internal/audit/testdata/legacy/bench/006-negative-reachable/app.js` |
| `engine/crates/legion-audit/tests/fixtures/bench/006-negative-reachable/package.json` | moved | `internal/audit/testdata/legacy/bench/006-negative-reachable/package.json` |
| `engine/crates/legion-audit/tests/fixtures/bench/007-duplicated-logic/app.js` | moved | `internal/audit/testdata/legacy/bench/007-duplicated-logic/app.js` |
| `engine/crates/legion-audit/tests/fixtures/bench/008-negative-similar-shape/app.js` | moved | `internal/audit/testdata/legacy/bench/008-negative-similar-shape/app.js` |
| `engine/crates/legion-audit/tests/fixtures/bench/009-type-error/app.ts` | moved | `internal/audit/testdata/legacy/bench/009-type-error/app.ts` |
| `engine/crates/legion-audit/tests/fixtures/bench/009-type-error/tsconfig.json` | moved | `internal/audit/testdata/legacy/bench/009-type-error/tsconfig.json` |
| `engine/crates/legion-audit/tests/fixtures/bench/010-negative-commented-credential/app.js` | moved | `internal/audit/testdata/legacy/bench/010-negative-commented-credential/app.js` |
| `engine/crates/legion-audit/tests/fixtures/bench/011-doc-drift/README.md` | moved | `internal/audit/testdata/legacy/bench/011-doc-drift/README.md` |
| `engine/crates/legion-audit/tests/fixtures/bench/011-doc-drift/client.js` | moved | `internal/audit/testdata/legacy/bench/011-doc-drift/client.js` |
| `engine/crates/legion-audit/tests/fixtures/bench/012-negative-doc-matches/README.md` | moved | `internal/audit/testdata/legacy/bench/012-negative-doc-matches/README.md` |
| `engine/crates/legion-audit/tests/fixtures/bench/012-negative-doc-matches/client.js` | moved | `internal/audit/testdata/legacy/bench/012-negative-doc-matches/client.js` |
| `engine/crates/legion-audit/tests/fixtures/bench/013-negative-type-ok/app.ts` | moved | `internal/audit/testdata/legacy/bench/013-negative-type-ok/app.ts` |
| `engine/crates/legion-audit/tests/fixtures/bench/013-negative-type-ok/tsconfig.json` | moved | `internal/audit/testdata/legacy/bench/013-negative-type-ok/tsconfig.json` |
| `engine/crates/legion-audit/tests/fixtures/bench/manifest.json` | moved | `internal/audit/testdata/legacy/bench/manifest.json` |
| `engine/crates/legion-audit/tests/fixtures/cargo-audit/RUSTSEC-2019-0009.md` | moved | `internal/audit/testdata/legacy/cargo-audit/RUSTSEC-2019-0009.md` |
| `engine/crates/legion-audit/tests/fixtures/cargo-audit/audit.toml.in` | moved | `internal/audit/testdata/legacy/cargo-audit/audit.toml.in` |
| `engine/crates/legion-audit/tests/fixtures/cargo-audit/upstream-pins.json` | moved | `internal/audit/testdata/legacy/cargo-audit/upstream-pins.json` |
| `engine/crates/legion-audit/tests/fixtures/cargo-deny/RUSTSEC-2021-0145.md` | moved | `internal/audit/testdata/legacy/cargo-deny/RUSTSEC-2021-0145.md` |
| `engine/crates/legion-audit/tests/fixtures/cargo-deny/absence.toml` | moved | `internal/audit/testdata/legacy/cargo-deny/absence.toml` |
| `engine/crates/legion-audit/tests/fixtures/cargo-deny/positive.toml` | moved | `internal/audit/testdata/legacy/cargo-deny/positive.toml` |
| `engine/crates/legion-audit/tests/fixtures/cargo-deny/upstream.json` | moved | `internal/audit/testdata/legacy/cargo-deny/upstream.json` |
| `engine/crates/legion-audit/tests/fixtures/cargo-geiger/upstream.json` | moved | `internal/audit/testdata/legacy/cargo-geiger/upstream.json` |
| `engine/crates/legion-audit/tests/fixtures/cargo-geiger/upstream/tag.json` | moved | `internal/audit/testdata/legacy/cargo-geiger/upstream/tag.json` |
| `engine/crates/legion-audit/tests/fixtures/cargo-geiger/upstream/tree.json` | moved | `internal/audit/testdata/legacy/cargo-geiger/upstream/tree.json` |
| `engine/crates/legion-audit/tests/fixtures/code-long-tail/controls.json` | moved | `internal/audit/testdata/legacy/code-long-tail/controls.json` |
| `engine/crates/legion-audit/tests/fixtures/dependency-health/Package.resolved` | moved | `internal/audit/testdata/legacy/dependency-health/Package.resolved` |
| `engine/crates/legion-audit/tests/fixtures/dependency-health/osv-scan.json` | moved | `internal/audit/testdata/legacy/dependency-health/osv-scan.json` |
| `engine/crates/legion-audit/tests/fixtures/dependency-health/package-lock.json` | moved | `internal/audit/testdata/legacy/dependency-health/package-lock.json` |
| `engine/crates/legion-audit/tests/fixtures/dependency-health/uv.lock` | moved | `internal/audit/testdata/legacy/dependency-health/uv.lock` |
| `engine/crates/legion-audit/tests/fixtures/domain-contracts/conflicting-versions/backend.json` | moved | `internal/audit/testdata/legacy/domain-contracts/conflicting-versions/backend.json` |
| `engine/crates/legion-audit/tests/fixtures/domain-contracts/conflicting-versions/billing.json` | moved | `internal/audit/testdata/legacy/domain-contracts/conflicting-versions/billing.json` |
| `engine/crates/legion-audit/tests/fixtures/domain-contracts/missing-authority/backend.json` | moved | `internal/audit/testdata/legacy/domain-contracts/missing-authority/backend.json` |
| `engine/crates/legion-audit/tests/fixtures/domain-contracts/money-cents-vs-major/backend.json` | moved | `internal/audit/testdata/legacy/domain-contracts/money-cents-vs-major/backend.json` |
| `engine/crates/legion-audit/tests/fixtures/domain-contracts/money-cents-vs-major/storefront.json` | moved | `internal/audit/testdata/legacy/domain-contracts/money-cents-vs-major/storefront.json` |
| `engine/crates/legion-audit/tests/fixtures/domain-contracts/money-valid/backend.json` | moved | `internal/audit/testdata/legacy/domain-contracts/money-valid/backend.json` |
| `engine/crates/legion-audit/tests/fixtures/domain-contracts/money-valid/storefront.json` | moved | `internal/audit/testdata/legacy/domain-contracts/money-valid/storefront.json` |
| `engine/crates/legion-audit/tests/fixtures/domain-contracts/name-collision/backend.json` | moved | `internal/audit/testdata/legacy/domain-contracts/name-collision/backend.json` |
| `engine/crates/legion-audit/tests/fixtures/domain-contracts/state-incompatible/backend.json` | moved | `internal/audit/testdata/legacy/domain-contracts/state-incompatible/backend.json` |
| `engine/crates/legion-audit/tests/fixtures/domain-contracts/state-incompatible/storefront.json` | moved | `internal/audit/testdata/legacy/domain-contracts/state-incompatible/storefront.json` |
| `engine/crates/legion-audit/tests/fixtures/domain-contracts/state-valid/backend.json` | moved | `internal/audit/testdata/legacy/domain-contracts/state-valid/backend.json` |
| `engine/crates/legion-audit/tests/fixtures/domain-contracts/state-valid/storefront.json` | moved | `internal/audit/testdata/legacy/domain-contracts/state-valid/storefront.json` |
| `engine/crates/legion-audit/tests/fixtures/domain-contracts/tenant-mismatch/backend.json` | moved | `internal/audit/testdata/legacy/domain-contracts/tenant-mismatch/backend.json` |
| `engine/crates/legion-audit/tests/fixtures/domain-contracts/tenant-mismatch/mobile.json` | moved | `internal/audit/testdata/legacy/domain-contracts/tenant-mismatch/mobile.json` |
| `engine/crates/legion-audit/tests/fixtures/domain-contracts/tenant-valid/backend.json` | moved | `internal/audit/testdata/legacy/domain-contracts/tenant-valid/backend.json` |
| `engine/crates/legion-audit/tests/fixtures/domain-contracts/tenant-valid/mobile.json` | moved | `internal/audit/testdata/legacy/domain-contracts/tenant-valid/mobile.json` |
| `engine/crates/legion-audit/tests/fixtures/domain-contracts/time-local/admin.json` | moved | `internal/audit/testdata/legacy/domain-contracts/time-local/admin.json` |
| `engine/crates/legion-audit/tests/fixtures/domain-contracts/time-local/backend.json` | moved | `internal/audit/testdata/legacy/domain-contracts/time-local/backend.json` |
| `engine/crates/legion-audit/tests/fixtures/domain-contracts/time-valid/admin.json` | moved | `internal/audit/testdata/legacy/domain-contracts/time-valid/admin.json` |
| `engine/crates/legion-audit/tests/fixtures/domain-contracts/time-valid/backend.json` | moved | `internal/audit/testdata/legacy/domain-contracts/time-valid/backend.json` |
| `engine/crates/legion-audit/tests/fixtures/domain-contracts/unknown-consumer/backend.json` | moved | `internal/audit/testdata/legacy/domain-contracts/unknown-consumer/backend.json` |
| `engine/crates/legion-audit/tests/fixtures/javascript-native/monorepo/apps/web/eslint.config.mjs` | moved | `internal/audit/testdata/legacy/javascript-native/monorepo/apps/web/eslint.config.mjs` |
| `engine/crates/legion-audit/tests/fixtures/javascript-native/monorepo/apps/web/package.json` | moved | `internal/audit/testdata/legacy/javascript-native/monorepo/apps/web/package.json` |
| `engine/crates/legion-audit/tests/fixtures/javascript-native/monorepo/apps/web/src/clean.ts` | moved | `internal/audit/testdata/legacy/javascript-native/monorepo/apps/web/src/clean.ts` |
| `engine/crates/legion-audit/tests/fixtures/javascript-native/monorepo/apps/web/src/root.tsx` | moved | `internal/audit/testdata/legacy/javascript-native/monorepo/apps/web/src/root.tsx` |
| `engine/crates/legion-audit/tests/fixtures/javascript-native/monorepo/package.json` | moved | `internal/audit/testdata/legacy/javascript-native/monorepo/package.json` |
| `engine/crates/legion-audit/tests/fixtures/javascript-native/monorepo/packages/empty/package.json` | moved | `internal/audit/testdata/legacy/javascript-native/monorepo/packages/empty/package.json` |
| `engine/crates/legion-audit/tests/fixtures/javascript-native/monorepo/packages/ui/package.json` | moved | `internal/audit/testdata/legacy/javascript-native/monorepo/packages/ui/package.json` |
| `engine/crates/legion-audit/tests/fixtures/javascript-native/monorepo/packages/ui/src/Button.tsx` | moved | `internal/audit/testdata/legacy/javascript-native/monorepo/packages/ui/src/Button.tsx` |
| `engine/crates/legion-audit/tests/fixtures/javascript-native/monorepo/pnpm-lock.yaml` | moved | `internal/audit/testdata/legacy/javascript-native/monorepo/pnpm-lock.yaml` |
| `engine/crates/legion-audit/tests/fixtures/javascript-native/monorepo/pnpm-workspace.yaml` | moved | `internal/audit/testdata/legacy/javascript-native/monorepo/pnpm-workspace.yaml` |
| `engine/crates/legion-audit/tests/fixtures/javascript-native/outputs/oxlint-clean.json` | moved | `internal/audit/testdata/legacy/javascript-native/outputs/oxlint-clean.json` |
| `engine/crates/legion-audit/tests/fixtures/javascript-native/outputs/oxlint-findings.json` | moved | `internal/audit/testdata/legacy/javascript-native/outputs/oxlint-findings.json` |
| `engine/crates/legion-audit/tests/fixtures/javascript-native/outputs/oxlint-no-diagnostics-exit-one.json` | moved | `internal/audit/testdata/legacy/javascript-native/outputs/oxlint-no-diagnostics-exit-one.json` |
| `engine/crates/legion-audit/tests/fixtures/javascript-native/stderr/oxlint-invalid-config.txt` | moved | `internal/audit/testdata/legacy/javascript-native/stderr/oxlint-invalid-config.txt` |
| `engine/crates/legion-audit/tests/fixtures/javascript-native/stderr/oxlint-unsupported-rule.txt` | moved | `internal/audit/testdata/legacy/javascript-native/stderr/oxlint-unsupported-rule.txt` |
| `engine/crates/legion-audit/tests/fixtures/kotlin-detekt/plain-kotlin/README.md` | moved | `internal/audit/testdata/legacy/kotlin-detekt/plain-kotlin/README.md` |
| `engine/crates/legion-audit/tests/fixtures/kotlin-detekt/plain-kotlin/app/build.gradle.kts` | moved | `internal/audit/testdata/legacy/kotlin-detekt/plain-kotlin/app/build.gradle.kts` |
| `engine/crates/legion-audit/tests/fixtures/kotlin-detekt/plain-kotlin/app/build/generated/Generated.kt` | moved | `internal/audit/testdata/legacy/kotlin-detekt/plain-kotlin/app/build/generated/Generated.kt` |
| `engine/crates/legion-audit/tests/fixtures/kotlin-detekt/plain-kotlin/app/src/main/kotlin/com/example/Answer.kt` | moved | `internal/audit/testdata/legacy/kotlin-detekt/plain-kotlin/app/src/main/kotlin/com/example/Answer.kt` |
| `engine/crates/legion-audit/tests/fixtures/kotlin-detekt/plain-kotlin/app/src/main/kotlin/com/example/Broken.kt` | moved | `internal/audit/testdata/legacy/kotlin-detekt/plain-kotlin/app/src/main/kotlin/com/example/Broken.kt` |
| `engine/crates/legion-audit/tests/fixtures/kotlin-detekt/plain-kotlin/app/src/main/kotlin/com/example/Smelly.kt` | moved | `internal/audit/testdata/legacy/kotlin-detekt/plain-kotlin/app/src/main/kotlin/com/example/Smelly.kt` |
| `engine/crates/legion-audit/tests/fixtures/kotlin-detekt/plain-kotlin/app/src/main/kotlin/com/example/Ünïcode Nâme.kt` | moved | `internal/audit/testdata/legacy/kotlin-detekt/plain-kotlin/app/src/main/kotlin/com/example/Ünïcode Nâme.kt` |
| `engine/crates/legion-audit/tests/fixtures/kotlin-detekt/plain-kotlin/lib/build.gradle` | moved | `internal/audit/testdata/legacy/kotlin-detekt/plain-kotlin/lib/build.gradle` |
| `engine/crates/legion-audit/tests/fixtures/kotlin-detekt/plain-kotlin/lib/src/main/kotlin/com/example/lib/Helper.kt` | moved | `internal/audit/testdata/legacy/kotlin-detekt/plain-kotlin/lib/src/main/kotlin/com/example/lib/Helper.kt` |
| `engine/crates/legion-audit/tests/fixtures/kotlin-detekt/plain-kotlin/scripts.kts` | moved | `internal/audit/testdata/legacy/kotlin-detekt/plain-kotlin/scripts.kts` |
| `engine/crates/legion-audit/tests/fixtures/kotlin-detekt/reports/clean.sarif.json` | moved | `internal/audit/testdata/legacy/kotlin-detekt/reports/clean.sarif.json` |
| `engine/crates/legion-audit/tests/fixtures/kotlin-detekt/reports/compiler-failure.sarif.json` | moved | `internal/audit/testdata/legacy/kotlin-detekt/reports/compiler-failure.sarif.json` |
| `engine/crates/legion-audit/tests/fixtures/kotlin-detekt/reports/findings.sarif.json` | moved | `internal/audit/testdata/legacy/kotlin-detekt/reports/findings.sarif.json` |
| `engine/crates/legion-audit/tests/fixtures/kotlin-detekt/reports/malformed-truncated.sarif.json` | moved | `internal/audit/testdata/legacy/kotlin-detekt/reports/malformed-truncated.sarif.json` |
| `engine/crates/legion-audit/tests/fixtures/kotlin-detekt/reports/plugin-unqualified.sarif.json` | moved | `internal/audit/testdata/legacy/kotlin-detekt/reports/plugin-unqualified.sarif.json` |
| `engine/crates/legion-audit/tests/fixtures/kotlin-detekt/reports/unicode.sarif.json` | moved | `internal/audit/testdata/legacy/kotlin-detekt/reports/unicode.sarif.json` |
| `engine/crates/legion-audit/tests/fixtures/kotlin-detekt/reports/wrong-version.sarif.json` | moved | `internal/audit/testdata/legacy/kotlin-detekt/reports/wrong-version.sarif.json` |
| `engine/crates/legion-audit/tests/fixtures/kotlin-detekt/reports/zero-file.sarif.json` | moved | `internal/audit/testdata/legacy/kotlin-detekt/reports/zero-file.sarif.json` |
| `engine/crates/legion-audit/tests/fixtures/kotlin-detekt/typed/valid-release.json` | moved | `internal/audit/testdata/legacy/kotlin-detekt/typed/valid-release.json` |
| `engine/crates/legion-audit/tests/fixtures/kotlin-detekt/typed/wrong-variant.json` | moved | `internal/audit/testdata/legacy/kotlin-detekt/typed/wrong-variant.json` |
| `engine/crates/legion-audit/tests/fixtures/legacy_parse/biome-lint-output.json` | moved | `internal/audit/testdata/legacy/legacy_parse/biome-lint-output.json` |
| `engine/crates/legion-audit/tests/fixtures/legacy_parse/cargo_audit.json` | moved | `internal/audit/testdata/legacy/legacy_parse/cargo_audit.json` |
| `engine/crates/legion-audit/tests/fixtures/legacy_parse/cargo_deny.jsonl` | moved | `internal/audit/testdata/legacy/legacy_parse/cargo_deny.jsonl` |
| `engine/crates/legion-audit/tests/fixtures/legacy_parse/cargo_geiger.json` | moved | `internal/audit/testdata/legacy/legacy_parse/cargo_geiger.json` |
| `engine/crates/legion-audit/tests/fixtures/legacy_parse/cargo_machete.txt` | moved | `internal/audit/testdata/legacy/legacy_parse/cargo_machete.txt` |
| `engine/crates/legion-audit/tests/fixtures/legacy_parse/debt_markers.txt` | moved | `internal/audit/testdata/legacy/legacy_parse/debt_markers.txt` |
| `engine/crates/legion-audit/tests/fixtures/legacy_parse/deps_cve_npm_audit.json` | moved | `internal/audit/testdata/legacy/legacy_parse/deps_cve_npm_audit.json` |
| `engine/crates/legion-audit/tests/fixtures/legacy_parse/eslint.json` | moved | `internal/audit/testdata/legacy/legacy_parse/eslint.json` |
| `engine/crates/legion-audit/tests/fixtures/legacy_parse/jscpd_malformed.json` | moved | `internal/audit/testdata/legacy/legacy_parse/jscpd_malformed.json` |
| `engine/crates/legion-audit/tests/fixtures/legacy_parse/knip.json` | moved | `internal/audit/testdata/legacy/legacy_parse/knip.json` |
| `engine/crates/legion-audit/tests/fixtures/legacy_parse/outdated_npm.json` | moved | `internal/audit/testdata/legacy/legacy_parse/outdated_npm.json` |
| `engine/crates/legion-audit/tests/fixtures/legacy_parse/semgrep.json` | moved | `internal/audit/testdata/legacy/legacy_parse/semgrep.json` |
| `engine/crates/legion-audit/tests/fixtures/legacy_parse/tsc.txt` | moved | `internal/audit/testdata/legacy/legacy_parse/tsc.txt` |
| `engine/crates/legion-audit/tests/fixtures/license-checker/official-tool-files.json` | moved | `internal/audit/testdata/legacy/license-checker/official-tool-files.json` |
| `engine/crates/legion-audit/tests/fixtures/nginx-assurance/alias-bad/nginx.conf` | moved | `internal/audit/testdata/legacy/nginx-assurance/alias-bad/nginx.conf` |
| `engine/crates/legion-audit/tests/fixtures/nginx-assurance/dump/effective-T.txt` | moved | `internal/audit/testdata/legacy/nginx-assurance/dump/effective-T.txt` |
| `engine/crates/legion-audit/tests/fixtures/nginx-assurance/forwarded/nginx.conf` | moved | `internal/audit/testdata/legacy/nginx-assurance/forwarded/nginx.conf` |
| `engine/crates/legion-audit/tests/fixtures/nginx-assurance/header-broken/nginx.conf` | moved | `internal/audit/testdata/legacy/nginx-assurance/header-broken/nginx.conf` |
| `engine/crates/legion-audit/tests/fixtures/nginx-assurance/header-merge/nginx.conf` | moved | `internal/audit/testdata/legacy/nginx-assurance/header-merge/nginx.conf` |
| `engine/crates/legion-audit/tests/fixtures/nginx-assurance/include-cycle/conf.d/a.conf` | moved | `internal/audit/testdata/legacy/nginx-assurance/include-cycle/conf.d/a.conf` |
| `engine/crates/legion-audit/tests/fixtures/nginx-assurance/include-cycle/conf.d/b.conf` | moved | `internal/audit/testdata/legacy/nginx-assurance/include-cycle/conf.d/b.conf` |
| `engine/crates/legion-audit/tests/fixtures/nginx-assurance/include-cycle/nginx.conf` | moved | `internal/audit/testdata/legacy/nginx-assurance/include-cycle/nginx.conf` |
| `engine/crates/legion-audit/tests/fixtures/nginx-assurance/include-escape/nginx.conf` | moved | `internal/audit/testdata/legacy/nginx-assurance/include-escape/nginx.conf` |
| `engine/crates/legion-audit/tests/fixtures/nginx-assurance/private-cache-bad/nginx.conf` | moved | `internal/audit/testdata/legacy/nginx-assurance/private-cache-bad/nginx.conf` |
| `engine/crates/legion-audit/tests/fixtures/nginx-assurance/private-cache-good/nginx.conf` | moved | `internal/audit/testdata/legacy/nginx-assurance/private-cache-good/nginx.conf` |
| `engine/crates/legion-audit/tests/fixtures/nginx-assurance/quoted/nginx.conf` | moved | `internal/audit/testdata/legacy/nginx-assurance/quoted/nginx.conf` |
| `engine/crates/legion-audit/tests/fixtures/nginx-assurance/request-id/nginx.conf` | moved | `internal/audit/testdata/legacy/nginx-assurance/request-id/nginx.conf` |
| `engine/crates/legion-audit/tests/fixtures/nginx-assurance/split-servers/nginx.conf` | moved | `internal/audit/testdata/legacy/nginx-assurance/split-servers/nginx.conf` |
| `engine/crates/legion-audit/tests/fixtures/nginx-assurance/split-servers/sites/a.conf` | moved | `internal/audit/testdata/legacy/nginx-assurance/split-servers/sites/a.conf` |
| `engine/crates/legion-audit/tests/fixtures/nginx-assurance/split-servers/sites/b.conf` | moved | `internal/audit/testdata/legacy/nginx-assurance/split-servers/sites/b.conf` |
| `engine/crates/legion-audit/tests/fixtures/nginx-assurance/static-only/nginx.conf` | moved | `internal/audit/testdata/legacy/nginx-assurance/static-only/nginx.conf` |
| `engine/crates/legion-audit/tests/fixtures/nginx-assurance/unknown-module/nginx.conf` | moved | `internal/audit/testdata/legacy/nginx-assurance/unknown-module/nginx.conf` |
| `engine/crates/legion-audit/tests/fixtures/nginx-assurance/variable-target/nginx.conf` | moved | `internal/audit/testdata/legacy/nginx-assurance/variable-target/nginx.conf` |
| `engine/crates/legion-audit/tests/fixtures/node-outdated/absence/package.json` | moved | `internal/audit/testdata/legacy/node-outdated/absence/package.json` |
| `engine/crates/legion-audit/tests/fixtures/node-outdated/metadata-1.3.1.json` | moved | `internal/audit/testdata/legacy/node-outdated/metadata-1.3.1.json` |
| `engine/crates/legion-audit/tests/fixtures/node-outdated/metadata-1.3.3.json` | moved | `internal/audit/testdata/legacy/node-outdated/metadata-1.3.3.json` |
| `engine/crates/legion-audit/tests/fixtures/node-outdated/npm-source-pin.json` | moved | `internal/audit/testdata/legacy/node-outdated/npm-source-pin.json` |
| `engine/crates/legion-audit/tests/fixtures/node-outdated/package-pins.json` | moved | `internal/audit/testdata/legacy/node-outdated/package-pins.json` |
| `engine/crates/legion-audit/tests/fixtures/node-outdated/packages/1.3.1/LICENSE` | moved | `internal/audit/testdata/legacy/node-outdated/packages/1.3.1/LICENSE` |
| `engine/crates/legion-audit/tests/fixtures/node-outdated/packages/1.3.1/README.md` | moved | `internal/audit/testdata/legacy/node-outdated/packages/1.3.1/README.md` |
| `engine/crates/legion-audit/tests/fixtures/node-outdated/packages/1.3.1/dist/esm/package.json` | moved | `internal/audit/testdata/legacy/node-outdated/packages/1.3.1/dist/esm/package.json` |
| `engine/crates/legion-audit/tests/fixtures/node-outdated/packages/1.3.1/dist/esm/tiny-invariant.d.ts` | moved | `internal/audit/testdata/legacy/node-outdated/packages/1.3.1/dist/esm/tiny-invariant.d.ts` |
| `engine/crates/legion-audit/tests/fixtures/node-outdated/packages/1.3.1/dist/esm/tiny-invariant.js` | moved | `internal/audit/testdata/legacy/node-outdated/packages/1.3.1/dist/esm/tiny-invariant.js` |
| `engine/crates/legion-audit/tests/fixtures/node-outdated/packages/1.3.1/dist/tiny-invariant.cjs.js` | moved | `internal/audit/testdata/legacy/node-outdated/packages/1.3.1/dist/tiny-invariant.cjs.js` |
| `engine/crates/legion-audit/tests/fixtures/node-outdated/packages/1.3.1/dist/tiny-invariant.d.ts` | moved | `internal/audit/testdata/legacy/node-outdated/packages/1.3.1/dist/tiny-invariant.d.ts` |
| `engine/crates/legion-audit/tests/fixtures/node-outdated/packages/1.3.1/dist/tiny-invariant.esm.js` | moved | `internal/audit/testdata/legacy/node-outdated/packages/1.3.1/dist/tiny-invariant.esm.js` |
| `engine/crates/legion-audit/tests/fixtures/node-outdated/packages/1.3.1/dist/tiny-invariant.js` | moved | `internal/audit/testdata/legacy/node-outdated/packages/1.3.1/dist/tiny-invariant.js` |
| `engine/crates/legion-audit/tests/fixtures/node-outdated/packages/1.3.1/dist/tiny-invariant.min.js` | moved | `internal/audit/testdata/legacy/node-outdated/packages/1.3.1/dist/tiny-invariant.min.js` |
| `engine/crates/legion-audit/tests/fixtures/node-outdated/packages/1.3.1/package.json` | moved | `internal/audit/testdata/legacy/node-outdated/packages/1.3.1/package.json` |
| `engine/crates/legion-audit/tests/fixtures/node-outdated/packages/1.3.1/src/tiny-invariant.flow.js` | moved | `internal/audit/testdata/legacy/node-outdated/packages/1.3.1/src/tiny-invariant.flow.js` |
| `engine/crates/legion-audit/tests/fixtures/node-outdated/packages/1.3.1/src/tiny-invariant.ts` | moved | `internal/audit/testdata/legacy/node-outdated/packages/1.3.1/src/tiny-invariant.ts` |
| `engine/crates/legion-audit/tests/fixtures/node-outdated/packages/1.3.3/LICENSE` | moved | `internal/audit/testdata/legacy/node-outdated/packages/1.3.3/LICENSE` |
| `engine/crates/legion-audit/tests/fixtures/node-outdated/packages/1.3.3/README.md` | moved | `internal/audit/testdata/legacy/node-outdated/packages/1.3.3/README.md` |
| `engine/crates/legion-audit/tests/fixtures/node-outdated/packages/1.3.3/dist/esm/package.json` | moved | `internal/audit/testdata/legacy/node-outdated/packages/1.3.3/dist/esm/package.json` |
| `engine/crates/legion-audit/tests/fixtures/node-outdated/packages/1.3.3/dist/esm/tiny-invariant.d.ts` | moved | `internal/audit/testdata/legacy/node-outdated/packages/1.3.3/dist/esm/tiny-invariant.d.ts` |
| `engine/crates/legion-audit/tests/fixtures/node-outdated/packages/1.3.3/dist/esm/tiny-invariant.js` | moved | `internal/audit/testdata/legacy/node-outdated/packages/1.3.3/dist/esm/tiny-invariant.js` |
| `engine/crates/legion-audit/tests/fixtures/node-outdated/packages/1.3.3/dist/tiny-invariant.cjs.js` | moved | `internal/audit/testdata/legacy/node-outdated/packages/1.3.3/dist/tiny-invariant.cjs.js` |
| `engine/crates/legion-audit/tests/fixtures/node-outdated/packages/1.3.3/dist/tiny-invariant.d.ts` | moved | `internal/audit/testdata/legacy/node-outdated/packages/1.3.3/dist/tiny-invariant.d.ts` |
| `engine/crates/legion-audit/tests/fixtures/node-outdated/packages/1.3.3/dist/tiny-invariant.esm.js` | moved | `internal/audit/testdata/legacy/node-outdated/packages/1.3.3/dist/tiny-invariant.esm.js` |
| `engine/crates/legion-audit/tests/fixtures/node-outdated/packages/1.3.3/dist/tiny-invariant.js` | moved | `internal/audit/testdata/legacy/node-outdated/packages/1.3.3/dist/tiny-invariant.js` |
| `engine/crates/legion-audit/tests/fixtures/node-outdated/packages/1.3.3/dist/tiny-invariant.min.js` | moved | `internal/audit/testdata/legacy/node-outdated/packages/1.3.3/dist/tiny-invariant.min.js` |
| `engine/crates/legion-audit/tests/fixtures/node-outdated/packages/1.3.3/package.json` | moved | `internal/audit/testdata/legacy/node-outdated/packages/1.3.3/package.json` |
| `engine/crates/legion-audit/tests/fixtures/node-outdated/packages/1.3.3/src/tiny-invariant.flow.js` | moved | `internal/audit/testdata/legacy/node-outdated/packages/1.3.3/src/tiny-invariant.flow.js` |
| `engine/crates/legion-audit/tests/fixtures/node-outdated/packages/1.3.3/src/tiny-invariant.ts` | moved | `internal/audit/testdata/legacy/node-outdated/packages/1.3.3/src/tiny-invariant.ts` |
| `engine/crates/legion-audit/tests/fixtures/node-outdated/positive/package.json` | moved | `internal/audit/testdata/legacy/node-outdated/positive/package.json` |
| `engine/crates/legion-audit/tests/fixtures/node-outdated/process-error/package.json` | moved | `internal/audit/testdata/legacy/node-outdated/process-error/package.json` |
| `engine/crates/legion-audit/tests/fixtures/osv/GHSA-35jh-r3h4-6jhm.json` | moved | `internal/audit/testdata/legacy/osv/GHSA-35jh-r3h4-6jhm.json` |
| `engine/crates/legion-audit/tests/fixtures/osv/PROVISIONING.json` | moved | `internal/audit/testdata/legacy/osv/PROVISIONING.json` |
| `engine/crates/legion-audit/tests/fixtures/osv/all.zip.hex` | moved | `internal/audit/testdata/legacy/osv/all.zip.hex` |
| `engine/crates/legion-audit/tests/fixtures/osv/lodash-fixed/package-lock.json` | moved | `internal/audit/testdata/legacy/osv/lodash-fixed/package-lock.json` |
| `engine/crates/legion-audit/tests/fixtures/osv/lodash-planted/package-lock.json` | moved | `internal/audit/testdata/legacy/osv/lodash-planted/package-lock.json` |
| `engine/crates/legion-audit/tests/fixtures/osv/malformed-lockfile/package-lock.json` | moved | `internal/audit/testdata/legacy/osv/malformed-lockfile/package-lock.json` |
| `engine/crates/legion-audit/tests/fixtures/pip-audit/expected.json` | moved | `internal/audit/testdata/legacy/pip-audit/expected.json` |
| `engine/crates/legion-audit/tests/fixtures/pip-audit/pypi-six-1.17.0.json` | moved | `internal/audit/testdata/legacy/pip-audit/pypi-six-1.17.0.json` |
| `engine/crates/legion-audit/tests/fixtures/pip-audit/pypi-urllib3-1.26.5.json` | moved | `internal/audit/testdata/legacy/pip-audit/pypi-urllib3-1.26.5.json` |
| `engine/crates/legion-audit/tests/fixtures/pip-audit/six-fetch.json` | moved | `internal/audit/testdata/legacy/pip-audit/six-fetch.json` |
| `engine/crates/legion-audit/tests/fixtures/pip-audit/urllib3-fetch.json` | moved | `internal/audit/testdata/legacy/pip-audit/urllib3-fetch.json` |
| `engine/crates/legion-audit/tests/fixtures/postgres-assurance/broken/docker-compose.yml` | moved | `internal/audit/testdata/legacy/postgres-assurance/broken/docker-compose.yml` |
| `engine/crates/legion-audit/tests/fixtures/postgres-assurance/broken/supabase/migrations/20240101000000_init.sql` | moved | `internal/audit/testdata/legacy/postgres-assurance/broken/supabase/migrations/20240101000000_init.sql` |
| `engine/crates/legion-audit/tests/fixtures/postgres-assurance/broken/supabase/migrations/20240102000000_changes.sql` | moved | `internal/audit/testdata/legacy/postgres-assurance/broken/supabase/migrations/20240102000000_changes.sql` |
| `engine/crates/legion-audit/tests/fixtures/postgres-assurance/broken/supabase/migrations/20240103000000_owners.sql` | moved | `internal/audit/testdata/legacy/postgres-assurance/broken/supabase/migrations/20240103000000_owners.sql` |
| `engine/crates/legion-audit/tests/fixtures/postgres-assurance/dynamic/migrations/20240401000000_dynamic.sql` | moved | `internal/audit/testdata/legacy/postgres-assurance/dynamic/migrations/20240401000000_dynamic.sql` |
| `engine/crates/legion-audit/tests/fixtures/postgres-assurance/valid/docker-compose.yml` | moved | `internal/audit/testdata/legacy/postgres-assurance/valid/docker-compose.yml` |
| `engine/crates/legion-audit/tests/fixtures/postgres-assurance/valid/supabase/migrations/20240201000000_expand.sql` | moved | `internal/audit/testdata/legacy/postgres-assurance/valid/supabase/migrations/20240201000000_expand.sql` |
| `engine/crates/legion-audit/tests/fixtures/postgres-assurance/valid/supabase/migrations/20240202000000_validate.sql` | moved | `internal/audit/testdata/legacy/postgres-assurance/valid/supabase/migrations/20240202000000_validate.sql` |
| `engine/crates/legion-audit/tests/fixtures/postgres-assurance/valid/supabase/migrations/20240301000000_contract.sql` | moved | `internal/audit/testdata/legacy/postgres-assurance/valid/supabase/migrations/20240301000000_contract.sql` |
| `engine/crates/legion-audit/tests/fixtures/production-obligations/assurance-partial-release.json` | moved | `internal/audit/testdata/legacy/production-obligations/assurance-partial-release.json` |
| `engine/crates/legion-audit/tests/fixtures/production-obligations/qualification-fixture-only.json` | moved | `internal/audit/testdata/legacy/production-obligations/qualification-fixture-only.json` |
| `engine/crates/legion-audit/tests/fixtures/production-obligations/runtime-closure-node-launcher.json` | moved | `internal/audit/testdata/legacy/production-obligations/runtime-closure-node-launcher.json` |
| `engine/crates/legion-audit/tests/fixtures/provider_selection_labeled_samples.json` | moved | `internal/audit/testdata/legacy/provider_selection_labeled_samples.json` |
| `engine/crates/legion-audit/tests/fixtures/quality-observation/example.json` | moved | `internal/audit/testdata/legacy/quality-observation/example.json` |
| `engine/crates/legion-audit/tests/fixtures/quality-observation/quality-raw-report.json` | moved | `internal/audit/testdata/legacy/quality-observation/quality-raw-report.json` |
| `engine/crates/legion-audit/tests/fixtures/quality-test/controls.json` | moved | `internal/audit/testdata/legacy/quality-test/controls.json` |
| `engine/crates/legion-audit/tests/fixtures/runtime-obligations/journeys.json` | moved | `internal/audit/testdata/legacy/runtime-obligations/journeys.json` |
| `engine/crates/legion-audit/tests/fixtures/runtime-obligations/performance.json` | moved | `internal/audit/testdata/legacy/runtime-obligations/performance.json` |
| `engine/crates/legion-audit/tests/fixtures/security-surface-model/cli-app/.mcp.json` | moved | `internal/audit/testdata/legacy/security-surface-model/cli-app/.mcp.json` |
| `engine/crates/legion-audit/tests/fixtures/security-surface-model/cli-app/mcp/server.js` | moved | `internal/audit/testdata/legacy/security-surface-model/cli-app/mcp/server.js` |
| `engine/crates/legion-audit/tests/fixtures/security-surface-model/tauri-app/src-tauri/capabilities/default.json` | moved | `internal/audit/testdata/legacy/security-surface-model/tauri-app/src-tauri/capabilities/default.json` |
| `engine/crates/legion-audit/tests/fixtures/security-surface-model/tauri-app/src-tauri/tauri.conf.json` | moved | `internal/audit/testdata/legacy/security-surface-model/tauri-app/src-tauri/tauri.conf.json` |
| `engine/crates/legion-audit/tests/fixtures/security-surface-model/web-app/.github/workflows/nightly.yml` | moved | `internal/audit/testdata/legacy/security-surface-model/web-app/.github/workflows/nightly.yml` |
| `engine/crates/legion-audit/tests/fixtures/security-surface-model/web-app/db/schema.sql` | moved | `internal/audit/testdata/legacy/security-surface-model/web-app/db/schema.sql` |
| `engine/crates/legion-audit/tests/fixtures/security-surface-model/web-app/package.json` | moved | `internal/audit/testdata/legacy/security-surface-model/web-app/package.json` |
| `engine/crates/legion-audit/tests/fixtures/security-surface-model/web-app/server/app.js` | moved | `internal/audit/testdata/legacy/security-surface-model/web-app/server/app.js` |
| `engine/crates/legion-audit/tests/fixtures/security-surface-model/web-app/worker/jobs.js` | moved | `internal/audit/testdata/legacy/security-surface-model/web-app/worker/jobs.js` |
| `engine/crates/legion-audit/tests/fixtures/sqlfluff/README.md` | moved | `internal/audit/testdata/legacy/sqlfluff/README.md` |
| `engine/crates/legion-audit/tests/fixtures/sqlfluff/clean.sql.txt` | moved | `internal/audit/testdata/legacy/sqlfluff/clean.sql.txt` |
| `engine/crates/legion-audit/tests/fixtures/sqlfluff/hostile.sqlfluff.txt` | moved | `internal/audit/testdata/legacy/sqlfluff/hostile.sqlfluff.txt` |
| `engine/crates/legion-audit/tests/fixtures/sqlfluff/inline_directive.sql.txt` | moved | `internal/audit/testdata/legacy/sqlfluff/inline_directive.sql.txt` |
| `engine/crates/legion-audit/tests/fixtures/sqlfluff/parse_error.sql.txt` | moved | `internal/audit/testdata/legacy/sqlfluff/parse_error.sql.txt` |
| `engine/crates/legion-audit/tests/fixtures/sqlfluff/planted_am02.sql.txt` | moved | `internal/audit/testdata/legacy/sqlfluff/planted_am02.sql.txt` |
| `engine/crates/legion-audit/tests/fixtures/structure-quality/barrel/config.ts` | moved | `internal/audit/testdata/legacy/structure-quality/barrel/config.ts` |
| `engine/crates/legion-audit/tests/fixtures/structure-quality/barrel/index.ts` | moved | `internal/audit/testdata/legacy/structure-quality/barrel/index.ts` |
| `engine/crates/legion-audit/tests/fixtures/structure-quality/clean-large/Profile.tsx` | moved | `internal/audit/testdata/legacy/structure-quality/clean-large/Profile.tsx` |
| `engine/crates/legion-audit/tests/fixtures/structure-quality/duplicates/near_left.ts` | moved | `internal/audit/testdata/legacy/structure-quality/duplicates/near_left.ts` |
| `engine/crates/legion-audit/tests/fixtures/structure-quality/duplicates/near_right.ts` | moved | `internal/audit/testdata/legacy/structure-quality/duplicates/near_right.ts` |
| `engine/crates/legion-audit/tests/fixtures/structure-quality/dynamic/Reflected.swift` | moved | `internal/audit/testdata/legacy/structure-quality/dynamic/Reflected.swift` |
| `engine/crates/legion-audit/tests/fixtures/structure-quality/dynamic/Screen.kt` | moved | `internal/audit/testdata/legacy/structure-quality/dynamic/Screen.kt` |
| `engine/crates/legion-audit/tests/fixtures/structure-quality/dynamic/routes.ts` | moved | `internal/audit/testdata/legacy/structure-quality/dynamic/routes.ts` |
| `engine/crates/legion-audit/tests/fixtures/structure-quality/excluded/api.g.ts` | moved | `internal/audit/testdata/legacy/structure-quality/excluded/api.g.ts` |
| `engine/crates/legion-audit/tests/fixtures/xcode-targets/diagnostics/clean-actor-isolation.txt` | moved | `internal/audit/testdata/legacy/xcode-targets/diagnostics/clean-actor-isolation.txt` |
| `engine/crates/legion-audit/tests/fixtures/xcode-targets/diagnostics/periphery.json` | moved | `internal/audit/testdata/legacy/xcode-targets/diagnostics/periphery.json` |
| `engine/crates/legion-audit/tests/fixtures/xcode-targets/diagnostics/strict-concurrency.txt` | moved | `internal/audit/testdata/legacy/xcode-targets/diagnostics/strict-concurrency.txt` |
| `engine/crates/legion-audit/tests/fixtures/xcode-targets/diagnostics/swiftlint.json` | moved | `internal/audit/testdata/legacy/xcode-targets/diagnostics/swiftlint.json` |
| `engine/crates/legion-audit/tests/fixtures/xcode-targets/diagnostics/xcresult-summary-ios-sim.json` | moved | `internal/audit/testdata/legacy/xcode-targets/diagnostics/xcresult-summary-ios-sim.json` |
| `engine/crates/legion-audit/tests/fixtures/xcode-targets/diagnostics/xcresult-summary-macos.json` | moved | `internal/audit/testdata/legacy/xcode-targets/diagnostics/xcresult-summary-macos.json` |
| `engine/crates/legion-audit/tests/fixtures/xcode-targets/ios-app/App/App.xcodeproj/project.pbxproj` | moved | `internal/audit/testdata/legacy/xcode-targets/ios-app/App/App.xcodeproj/project.pbxproj` |
| `engine/crates/legion-audit/tests/fixtures/xcode-targets/ios-app/App/App.xcodeproj/project.xcworkspace/xcshareddata/swiftpm/Package.resolved` | moved | `internal/audit/testdata/legacy/xcode-targets/ios-app/App/App.xcodeproj/project.xcworkspace/xcshareddata/swiftpm/Package.resolved` |
| `engine/crates/legion-audit/tests/fixtures/xcode-targets/ios-app/App/App.xcodeproj/xcshareddata/xcschemes/App.xcscheme` | moved | `internal/audit/testdata/legacy/xcode-targets/ios-app/App/App.xcodeproj/xcshareddata/xcschemes/App.xcscheme` |
| `engine/crates/legion-audit/tests/fixtures/xcode-targets/ios-app/App/App.xctestplan` | moved | `internal/audit/testdata/legacy/xcode-targets/ios-app/App/App.xctestplan` |
| `engine/crates/legion-audit/tests/fixtures/xcode-targets/ios-app/App/App/App.entitlements` | moved | `internal/audit/testdata/legacy/xcode-targets/ios-app/App/App/App.entitlements` |
| `engine/crates/legion-audit/tests/fixtures/xcode-targets/ios-app/App/App/AppMain.swift` | moved | `internal/audit/testdata/legacy/xcode-targets/ios-app/App/App/AppMain.swift` |
| `engine/crates/legion-audit/tests/fixtures/xcode-targets/ios-app/App/App/Info.plist` | moved | `internal/audit/testdata/legacy/xcode-targets/ios-app/App/App/Info.plist` |
| `engine/crates/legion-audit/tests/fixtures/xcode-targets/ios-app/App/App/Isolated.swift` | moved | `internal/audit/testdata/legacy/xcode-targets/ios-app/App/App/Isolated.swift` |
| `engine/crates/legion-audit/tests/fixtures/xcode-targets/ios-app/App/App/PrivacyInfo.xcprivacy` | moved | `internal/audit/testdata/legacy/xcode-targets/ios-app/App/App/PrivacyInfo.xcprivacy` |
| `engine/crates/legion-audit/tests/fixtures/xcode-targets/ios-app/App/AppTests/AppTests.swift` | moved | `internal/audit/testdata/legacy/xcode-targets/ios-app/App/AppTests/AppTests.swift` |
| `engine/crates/legion-audit/tests/fixtures/xcode-targets/macos-swiftpm/Package.swift` | moved | `internal/audit/testdata/legacy/xcode-targets/macos-swiftpm/Package.swift` |
| `engine/crates/legion-audit/tests/fixtures/xcode-targets/macos-swiftpm/Sources/Tool/main.swift` | moved | `internal/audit/testdata/legacy/xcode-targets/macos-swiftpm/Sources/Tool/main.swift` |

## Step 1 file index

Commit `54b89ea5` retired or moved these files. Each link points to the corresponding successor or rationale in the original [AR1 ledger](AR1.md).

| path | action | successor or reason |
| --- | --- | --- |
| `cmd/lg-audit-compare/main.go` | deleted | [AR1, `cmd/lg-audit-compare/`](AR1.md#L11) |
| `cmd/lg-audit-compare/main_test.go` | deleted | [AR1, `cmd/lg-audit-compare/`](AR1.md#L11) |
| `cmd/lg-audit-js-evidence/main.go` | deleted | [AR1, `cmd/lg-audit-js-evidence/`](AR1.md#L12) |
| `cmd/lg-audit-js-evidence/main_test.go` | deleted | [AR1, `cmd/lg-audit-js-evidence/`](AR1.md#L12) |
| `cmd/lg-audit-kotlin/main.go` | deleted | [AR1, `cmd/lg-audit-kotlin/`](AR1.md#L14) |
| `cmd/lg-audit-kotlin/main_test.go` | deleted | [AR1, `cmd/lg-audit-kotlin/`](AR1.md#L14) |
| `cmd/lg-audit-python-evidence/integration_test.go` | deleted | [AR1, `cmd/lg-audit-python-evidence/`](AR1.md#L13) |
| `cmd/lg-audit-python-evidence/main.go` | deleted | [AR1, `cmd/lg-audit-python-evidence/`](AR1.md#L13) |
| `cmd/lg-audit-python-evidence/main_test.go` | deleted | [AR1, `cmd/lg-audit-python-evidence/`](AR1.md#L13) |
| `cmd/lg-audit-python-evidence/wheel.go` | deleted | [AR1, `cmd/lg-audit-python-evidence/`](AR1.md#L13) |
| `cmd/lg-audit-python-evidence/wheel_integration_test.go` | deleted | [AR1, `cmd/lg-audit-python-evidence/`](AR1.md#L13) |
| `cmd/lg-audit-python-evidence/wheel_test.go` | deleted | [AR1, `cmd/lg-audit-python-evidence/`](AR1.md#L13) |
| `cmd/lg-audit-run/main.go` | deleted | [AR1, `cmd/lg-audit-run/`](AR1.md#L9) |
| `cmd/lg-audit-scope/git_integration_test.go` | deleted | [AR1, `cmd/lg-audit-scope/`](AR1.md#L15) |
| `cmd/lg-audit-scope/main.go` | deleted | [AR1, `cmd/lg-audit-scope/`](AR1.md#L15) |
| `cmd/lg-audit-scope/main_test.go` | deleted | [AR1, `cmd/lg-audit-scope/`](AR1.md#L15) |
| `cmd/lg-audit-scope/packages.go` | deleted | [AR1, `cmd/lg-audit-scope/`](AR1.md#L15) |
| `cmd/lg-audit-scope/packages_test.go` | deleted | [AR1, `cmd/lg-audit-scope/`](AR1.md#L15) |
| `cmd/lg-audit-scope/variants.go` | deleted | [AR1, `cmd/lg-audit-scope/`](AR1.md#L15) |
| `cmd/lg-audit-scope/variants_test.go` | deleted | [AR1, `cmd/lg-audit-scope/`](AR1.md#L15) |
| `cmd/lg-audit-scope/workspaces.go` | deleted | [AR1, `cmd/lg-audit-scope/`](AR1.md#L15) |
| `cmd/lg-audit-scope/workspaces_test.go` | deleted | [AR1, `cmd/lg-audit-scope/`](AR1.md#L15) |
| `cmd/lg-audit-shell/candidates.go` | deleted | [AR1, `cmd/lg-audit-shell/`](AR1.md#L10) |
| `cmd/lg-audit-shell/candidates_test.go` | deleted | [AR1, `cmd/lg-audit-shell/`](AR1.md#L10) |
| `cmd/lg-audit-shell/main.go` | deleted | [AR1, `cmd/lg-audit-shell/`](AR1.md#L10) |
| `cmd/lg-audit-shell/main_test.go` | deleted | [AR1, `cmd/lg-audit-shell/`](AR1.md#L10) |
| `cmd/lg-compare-providers/main.go` | moved | [AR1, `cmd/lg-compare-providers/`](AR1.md#L17) |
| `cmd/lg-compare-providers/main_test.go` | moved | [AR1, `cmd/lg-compare-providers/`](AR1.md#L17) |
| `cmd/lg-receipt-check/full_result_vector_test.go` | deleted | [AR1, `cmd/lg-receipt-check/`](AR1.md#L16) |
| `cmd/lg-receipt-check/main.go` | deleted | [AR1, `cmd/lg-receipt-check/`](AR1.md#L16) |
| `cmd/lg-receipt-check/main_test.go` | deleted | [AR1, `cmd/lg-receipt-check/`](AR1.md#L16) |
| `cmd/lg-receipt-check/packet_test.go` | deleted | [AR1, `cmd/lg-receipt-check/`](AR1.md#L16) |
| `cmd/lg-receipt-check/provider_result_test.go` | deleted | [AR1, `cmd/lg-receipt-check/`](AR1.md#L16) |
| `internal/audit/architecture.go` | deleted | [AR1, `internal/audit/architecture.go`](AR1.md#L18) |
| `internal/audit/architecture_test.go` | deleted | [AR1, `internal/audit/architecture_test.go`](AR1.md#L18) |
| `internal/audit/dotnet_sdk.go` | deleted | [AR1, `internal/audit/dotnet_sdk.go`](AR1.md#L19) |
| `internal/audit/dotnet_sdk_test.go` | deleted | [AR1, `internal/audit/dotnet_sdk_test.go`](AR1.md#L19) |
| `internal/audit/go_matrix.go` | deleted | [AR1, `internal/audit/go_matrix.go`](AR1.md#L20) |
| `internal/audit/go_matrix_test.go` | deleted | [AR1, `internal/audit/go_matrix_test.go`](AR1.md#L20) |
| `internal/audit/go_package_gaps.go` | deleted | [AR1, `internal/audit/go_package_gaps.go`](AR1.md#L20) |
| `internal/audit/go_package_gaps_test.go` | deleted | [AR1, `internal/audit/go_package_gaps_test.go`](AR1.md#L20) |
| `internal/audit/go_package_scope.go` | deleted | [AR1, `internal/audit/go_package_scope.go`](AR1.md#L20) |
| `internal/audit/go_package_scope_test.go` | deleted | [AR1, `internal/audit/go_package_scope_test.go`](AR1.md#L20) |
| `internal/audit/go_packages.go` | deleted | [AR1, `internal/audit/go_packages.go`](AR1.md#L20) |
| `internal/audit/go_packages_test.go` | deleted | [AR1, `internal/audit/go_packages_test.go`](AR1.md#L20) |
| `internal/audit/go_workspace.go` | deleted | [AR1, `internal/audit/go_workspace.go`](AR1.md#L20) |
| `internal/audit/go_workspace_test.go` | deleted | [AR1, `internal/audit/go_workspace_test.go`](AR1.md#L20) |
| `internal/audit/gomodules_test.go` | deleted | [AR1, `internal/audit/gomodules_test.go`](AR1.md#L20) |
| `internal/audit/js_package.go` | deleted | [AR1, `internal/audit/js_package.go`](AR1.md#L22) |
| `internal/audit/js_package_scope.go` | deleted | [AR1, `internal/audit/js_package_scope.go`](AR1.md#L22) |
| `internal/audit/js_package_scope_test.go` | deleted | [AR1, `internal/audit/js_package_scope_test.go`](AR1.md#L22) |
| `internal/audit/js_package_test.go` | deleted | [AR1, `internal/audit/js_package_test.go`](AR1.md#L22) |
| `internal/audit/kotlin_scope.go` | deleted | [AR1, `internal/audit/kotlin_scope.go`](AR1.md#L23) |
| `internal/audit/kotlin_scope_test.go` | deleted | [AR1, `internal/audit/kotlin_scope_test.go`](AR1.md#L23) |
| `internal/audit/lens_plan_parity_test.go` | deleted | [AR1, `internal/audit/lens_plan_parity_test.go`](AR1.md#L28) |
| `internal/audit/lens_plan_test.go` | deleted | [AR1, `internal/audit/lens_plan_test.go`](AR1.md#L28) |
| `internal/audit/python_compile.go` | deleted | [AR1, `internal/audit/python_compile.go`](AR1.md#L24) |
| `internal/audit/python_compile_test.go` | deleted | [AR1, `internal/audit/python_compile_test.go`](AR1.md#L24) |
| `internal/audit/python_evidence_test.go` | deleted | [AR1, `internal/audit/python_evidence_test.go`](AR1.md#L24) |
| `internal/audit/python_manifest.go` | deleted | [AR1, `internal/audit/python_manifest.go`](AR1.md#L24) |
| `internal/audit/python_manifest_test.go` | deleted | [AR1, `internal/audit/python_manifest_test.go`](AR1.md#L24) |
| `internal/audit/python_mypy.go` | deleted | [AR1, `internal/audit/python_mypy.go`](AR1.md#L24) |
| `internal/audit/python_mypy_test.go` | deleted | [AR1, `internal/audit/python_mypy_test.go`](AR1.md#L24) |
| `internal/audit/python_record.go` | deleted | [AR1, `internal/audit/python_record.go`](AR1.md#L24) |
| `internal/audit/python_record_test.go` | deleted | [AR1, `internal/audit/python_record_test.go`](AR1.md#L24) |
| `internal/audit/python_snapshot.go` | deleted | [AR1, `internal/audit/python_snapshot.go`](AR1.md#L24) |
| `internal/audit/python_snapshot_test.go` | deleted | [AR1, `internal/audit/python_snapshot_test.go`](AR1.md#L24) |
| `internal/audit/python_tree.go` | deleted | [AR1, `internal/audit/python_tree.go`](AR1.md#L24) |
| `internal/audit/python_tree_test.go` | deleted | [AR1, `internal/audit/python_tree_test.go`](AR1.md#L24) |
| `internal/audit/python_wheel.go` | deleted | [AR1, `internal/audit/python_wheel.go`](AR1.md#L24) |
| `internal/audit/python_wheel_test.go` | deleted | [AR1, `internal/audit/python_wheel_test.go`](AR1.md#L24) |
| `internal/audit/reasoning_challenge.go` | deleted | [AR1, `internal/audit/reasoning_challenge.go`](AR1.md#L26) |
| `internal/audit/review_gather.go` | deleted | [AR1, `internal/audit/review_gather.go`](AR1.md#L27) |
| `internal/audit/review_gather_test.go` | deleted | [AR1, `internal/audit/review_gather_test.go`](AR1.md#L27) |
| `internal/audit/review_host.go` | deleted | [AR1, `internal/audit/review_host.go`](AR1.md#L27) |
| `internal/audit/review_host_test.go` | deleted | [AR1, `internal/audit/review_host_test.go`](AR1.md#L27) |
| `internal/audit/review_stream.go` | deleted | [AR1, `internal/audit/review_stream.go`](AR1.md#L27) |
| `internal/audit/review_stream_test.go` | deleted | [AR1, `internal/audit/review_stream_test.go`](AR1.md#L27) |
| `internal/audit/shell_batches_test.go` | deleted | [AR1, `internal/audit/shell_batches_test.go`](AR1.md#L25) |
| `internal/audit/shell_candidates.go` | deleted | [AR1, `internal/audit/shell_candidates.go`](AR1.md#L25) |
| `internal/audit/shell_candidates_test.go` | deleted | [AR1, `internal/audit/shell_candidates_test.go`](AR1.md#L25) |
| `internal/audit/shell_evidence.go` | deleted | [AR1, `internal/audit/shell_evidence.go`](AR1.md#L25) |
| `internal/audit/shell_evidence_test.go` | deleted | [AR1, `internal/audit/shell_evidence_test.go`](AR1.md#L25) |
| `internal/audit/shell_gaps.go` | deleted | [AR1, `internal/audit/shell_gaps.go`](AR1.md#L25) |
| `internal/audit/shell_gaps_test.go` | deleted | [AR1, `internal/audit/shell_gaps_test.go`](AR1.md#L25) |
| `internal/audit/shell_ledger.go` | deleted | [AR1, `internal/audit/shell_ledger.go`](AR1.md#L25) |
| `internal/audit/shell_ledger_test.go` | deleted | [AR1, `internal/audit/shell_ledger_test.go`](AR1.md#L25) |
| `internal/audit/shell_observation.go` | deleted | [AR1, `internal/audit/shell_observation.go`](AR1.md#L25) |
| `internal/audit/shell_observation_test.go` | deleted | [AR1, `internal/audit/shell_observation_test.go`](AR1.md#L25) |
| `internal/audit/shell_path_compare.go` | deleted | [AR1, `internal/audit/shell_path_compare.go`](AR1.md#L25) |
| `internal/audit/shell_path_compare_test.go` | deleted | [AR1, `internal/audit/shell_path_compare_test.go`](AR1.md#L25) |
| `internal/audit/shell_paths.go` | deleted | [AR1, `internal/audit/shell_paths.go`](AR1.md#L25) |
| `internal/audit/shell_paths_test.go` | deleted | [AR1, `internal/audit/shell_paths_test.go`](AR1.md#L25) |
| `internal/audit/shell_selection.go` | deleted | [AR1, `internal/audit/shell_selection.go`](AR1.md#L25) |
| `internal/audit/shell_selection_test.go` | deleted | [AR1, `internal/audit/shell_selection_test.go`](AR1.md#L25) |
| `internal/audit/tree.go` | deleted | [AR1, `internal/audit/tree.go`](AR1.md#L21) |
| `internal/audit/tree_test.go` | deleted | [AR1, `internal/audit/tree_test.go`](AR1.md#L21) |
| `internal/audit/workspace_inputs.go` | deleted | [AR1, `internal/audit/workspace_inputs.go`](AR1.md#L20) |
| `internal/audit/workspace_inputs_test.go` | deleted | [AR1, `internal/audit/workspace_inputs_test.go`](AR1.md#L20) |
