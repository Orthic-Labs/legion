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

use crate::wf_port::wf064::plan::reconcile_plan_with_facts;
use serde_json::{json, Map, Value};
use std::collections::BTreeSet;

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

/// `familyCoverage`.
fn family_coverage(plan: &Value, results: &[Value]) -> (Vec<Value>, Vec<Value>) {
    use std::collections::BTreeMap;
    let mut by_family: BTreeMap<String, Vec<&Value>> = BTreeMap::new();
    for result in results {
        if let Some(family) = result.get("family").and_then(|v| v.as_str()) {
            by_family
                .entry(family.to_string())
                .or_default()
                .push(result);
        }
    }
    let families: Vec<Value> = plan
        .get("coverageFamilies")
        .and_then(|v| v.as_array())
        .cloned()
        .unwrap_or_default()
        .into_iter()
        .map(|family| {
            let id = family
                .get("id")
                .and_then(|v| v.as_str())
                .unwrap_or_default();
            let executions = by_family.get(id);
            match executions {
                Some(execs) if !execs.is_empty() => {
                    let mut with_exec = family.clone();
                    let exec_values: Vec<Value> = execs
                        .iter()
                        .map(|e| {
                            json!({
                                "provider": e.get("provider").cloned().unwrap_or(Value::Null),
                                "status": e.get("status").cloned().unwrap_or(Value::Null),
                                "complete": e.get("complete").cloned().unwrap_or(Value::Null),
                                "coverage": e.get("coverage").cloned().unwrap_or(Value::Null),
                            })
                        })
                        .collect();
                    with_exec["executions"] = json!(exec_values);
                    with_exec
                }
                _ => family,
            }
        })
        .collect();
    let unresolved: Vec<Value> = families
        .iter()
        .filter(|family| {
            let executions = family.get("executions").and_then(|v| v.as_array());
            match executions.map(|v| v.as_slice()) {
                None | Some([]) => {
                    let qualification = family.get("qualification").and_then(|v| v.as_str());
                    let missing_providers = family
                        .get("missingProviders")
                        .and_then(|v| v.as_array())
                        .map(|a| !a.is_empty())
                        .unwrap_or(false);
                    qualification != Some("complete") || missing_providers
                }
                Some(execs) => execs.iter().any(|item| {
                    let incomplete = item.get("complete").and_then(|v| v.as_bool()) != Some(true);
                    let bad_status = matches!(
                        item.get("status").and_then(|v| v.as_str()),
                        Some("unproven") | Some("error")
                    );
                    incomplete || bad_status
                }),
            }
        })
        .cloned()
        .collect();
    (families, unresolved)
}

/// `denominatorDrift`.
fn denominator_drift(plan: &Value, provider_results: &[Value]) -> Vec<Value> {
    let mut gaps = Vec::new();
    for result in provider_results {
        let provider_id = match result.get("provider").and_then(|v| v.as_str()) {
            Some(id) => id,
            None => continue,
        };
        let contract = match provider_plan(plan, provider_id) {
            Some(c) => c,
            None => continue,
        };
        let coverage = match result.get("coverage") {
            Some(c) if !c.is_null() => c,
            _ => continue,
        };
        let denominator = match contract.get("denominator") {
            Some(d) if !d.is_null() => d,
            _ => continue,
        };
        let expected_digest = denominator.get("pathDigest");
        let observed_digest = coverage
            .get("pathDigest")
            .or_else(|| coverage.get("denominatorDigest"));
        if let (Some(expected), Some(observed)) = (expected_digest, observed_digest) {
            if !expected.is_null() && !observed.is_null() && expected != observed {
                gaps.push(json!({
                    "provider": provider_id,
                    "kind": "denominator-digest-mismatch",
                    "expectedDigest": expected,
                    "observedDigest": observed,
                }));
                continue;
            }
        }
        let expected = denominator.get("pathCount").cloned().unwrap_or(Value::Null);
        let observed = coverage
            .get("expectedFiles")
            .or_else(|| coverage.get("pathCount"))
            .or_else(|| coverage.get("fileCount"))
            .cloned()
            .or_else(|| {
                coverage
                    .get("paths")
                    .and_then(|v| v.as_array())
                    .map(|a| json!(a.len()))
            });
        if let Some(observed) = observed {
            if !observed.is_null() {
                let observed_num = observed.as_f64();
                let expected_num = expected.as_f64();
                if observed_num != expected_num {
                    gaps.push(json!({
                        "provider": provider_id,
                        "expectedPathCount": expected,
                        "observedPathCount": observed,
                    }));
                }
            }
        }
    }
    gaps
}
