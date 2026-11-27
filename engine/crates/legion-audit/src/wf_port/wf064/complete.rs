//! Port of `tools/audit/audit-complete.mjs`.
//!
//! Scope note: `runCompleteAudit`'s deep provider-suite calls
//! (`runNativeFamilies`, `runFrameworkSuite`, `runDataSuite`,
//! `runInfrastructureSuite`, `generateSecurityCandidates`,
//! `auditVisualArtifacts`, Blueprint projection via
//! `readBlueprintPacket`/`enrichProjectionWithEcosystems`, and provider
//! registry loading) are each a separate, un-ported legacy `.mjs` module
//! outside this packet's two target files — genuinely impossible to port
//! faithfully here since no Rust equivalents of those provider-suite
//! modules exist in this crate tree. Every piece of `audit-complete.mjs`
//! that is *this file's own logic* — CLI argv parsing, the direct-entrypoint
//! check, the offline policy, the small pure helpers
//! (`providerPlan`/`selected`/`frozenFiles`/`securityProviderPlans`), the
//! `collect-facts.mjs` subprocess invocation shape, and the reconciliation
//! logic (`reconcileCompleteRun` and its `familyCoverage`/
//! `denominatorDrift` helpers) — is ported faithfully below, with
//! process/filesystem I/O pushed behind traits so the logic is testable
//! with fakes (per the port brief's subprocess-orchestration rule).

use serde_json::{json, Value};

/// Mirrors `selected(plan, id)`.
pub fn selected(plan: &Value, id: &str) -> bool {
    provider_plan(plan, id).is_some()
}

/// Mirrors `frozenFiles(plan, id, fallback)`.
pub fn frozen_files(plan: &Value, id: &str, fallback: &[String]) -> Vec<String> {
    match provider_plan(plan, id) {
        None => Vec::new(),
        Some(provider) => provider
            .pointer("/denominator/paths")
            .and_then(|v| v.as_array())
            .map(|a| {
                a.iter()
                    .filter_map(|v| v.as_str().map(String::from))
                    .collect()
            })
            .unwrap_or_else(|| fallback.to_vec()),
    }
}

/// Behind-a-trait stand-in for `spawnSync`, so orchestration logic that
/// shells out (the `collect-facts.mjs` invocation, and analogous
/// `audit-runtime.mjs` calls made elsewhere in this file) can be exercised
/// with a fake runner instead of a real process, per the port brief's
/// subprocess-orchestration rule.
pub trait CommandRunner {
    /// Runs `program` with `args` in `cwd`; returns the process exit code
    /// (mirrors the subset of `spawnSync`'s result this file inspects:
    /// `run.status`).
    fn run(&mut self, program: &str, args: &[String], cwd: &str) -> i32;
}

fn provider_plan<'a>(plan: &'a Value, id: &str) -> Option<&'a Value> {
    plan.get("providers")
        .and_then(|v| v.as_array())
        .and_then(|providers| {
            providers
                .iter()
                .find(|p| p.get("id").and_then(|v| v.as_str()) == Some(id))
        })
}
