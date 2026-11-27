//! Port of `tools/audit/audit-plan.mjs`.
//!
//! Scope note: `buildAuditPlan` composes `selectProviders` /
//! `evaluateCoverageFamilies` / `registryDigest` from
//! `src/registry/provider-registry.mjs`, which this chunk (wf064,
//! `tools/audit/audit-*.mjs`) does not own and has no Rust port of in this
//! tree yet. Porting `buildAuditPlan` faithfully needs that registry's Rust
//! types first, so it is left as a gap here. Every other exported function
//! in `audit-plan.mjs` is self-contained (seal/verify/binding/reconciliation
//! over an already-built plan) and is ported below against
//! `serde_json::Value`, matching the open (non-fixed-schema) shape the JS
//! plan/facts objects carry. `writeAuditPlan`'s file I/O is not ported
//! (belongs to whatever native provider-runtime shells out today).

use crate::wf_port::wf064::common::{canonical_json, hmac_sha256_hex, sha256_str, sha256_value};
use serde_json::{json, Map, Value};

/// `SCHEMA_VERSIONS` — the single source of truth for schema versions bound
/// into every plan.
pub fn schema_version_for(label: &str) -> Option<i64> {
    match label {
        "plan" => Some(1),
        "providerResult" => Some(1),
        "securityVerdict" => Some(1),
        _ => None,
    }
}

#[derive(Debug, Clone, thiserror::Error, PartialEq, Eq)]
pub enum SchemaError {
    #[error("unknown schema label {0}")]
    UnknownLabel(String),
    #[error("{label} schemaVersion {version} is newer than this Legion build supports ({supported}); refusing to execute")]
    TooNew {
        label: String,
        version: i64,
        supported: i64,
    },
}

/// Faithful port of `assertSupportedSchemaVersion`. The JS `typeof version
/// !== 'number'` guard is subsumed by `version: i64` in the Rust signature.
pub fn assert_supported_schema_version(version: i64, label: &str) -> Result<i64, SchemaError> {
    let supported =
        schema_version_for(label).ok_or_else(|| SchemaError::UnknownLabel(label.to_string()))?;
    if version > supported {
        return Err(SchemaError::TooNew {
            label: label.to_string(),
            version,
            supported,
        });
    }
    Ok(version)
}

fn plan_signature(unsigned: &Value, signing_key: &str) -> String {
    format!(
        "hmac-sha256:{}",
        hmac_sha256_hex(signing_key, &canonical_json(unsigned))
    )
}

/// Faithful port of `signingKeyId`: `sha256(\`audit-plan-key\0${key}\`)`
/// (`"sha256:" + 64 hex chars`), sliced to the first 16 hex chars after the
/// `sha256:` prefix (`.slice(7, 23)`).
fn signing_key_id(signing_key: &str) -> String {
    let full = sha256_str(&format!("audit-plan-key\0{signing_key}"));
    full[7..23].to_string()
}

fn without_seal(plan: &Map<String, Value>) -> Map<String, Value> {
    let mut unsigned = plan.clone();
    unsigned.remove("seal");
    unsigned
}

/// Faithful port of `sealPlan`.
pub fn seal_plan(plan: &Map<String, Value>, signing_key: Option<&str>) -> Map<String, Value> {
    let unsigned = without_seal(plan);
    let unsigned_value = Value::Object(unsigned.clone());
    let digest = sha256_value(&unsigned_value);
    let seal = match signing_key {
        Some(key) => json!({
            "algorithm": "sha256",
            "digest": digest,
            "authenticity": "hmac-sha256",
            "signature": plan_signature(&unsigned_value, key),
            "keyId": signing_key_id(key),
            "semantics": "integrity digest plus key-backed HMAC signature bound to revision, dirty digest, Blueprint packet, registry digest, provider set, and denominators",
        }),
        None => json!({
            "algorithm": "sha256",
            "digest": digest,
            "authenticity": "unsigned",
            "signature": Value::Null,
            "keyId": Value::Null,
            "semantics": "integrity digest only; authenticity is unproven until AUDIT_PLAN_SIGNING_KEY is supplied",
        }),
    };
    let mut sealed = unsigned;
    sealed.insert("seal".to_string(), seal);
    sealed
}

/// Faithful port of `verifyPlanSeal`.
pub fn verify_plan_seal(plan: &Map<String, Value>) -> bool {
    let seal = plan.get("seal");
    let algorithm_ok = seal
        .and_then(|s| s.get("algorithm"))
        .and_then(|a| a.as_str())
        == Some("sha256");
    let digest = seal.and_then(|s| s.get("digest")).and_then(|d| d.as_str());
    let (Some(digest), true) = (digest, algorithm_ok) else {
        return false;
    };
    let unsigned = without_seal(plan);
    sha256_value(&Value::Object(unsigned)) == digest
}

/// Faithful port of `verifyPlanSignature`.
pub fn verify_plan_signature(plan: &Map<String, Value>, signing_key: Option<&str>) -> bool {
    if !verify_plan_seal(plan) {
        return false;
    }
    let Some(signing_key) = signing_key else {
        return false;
    };
    let seal = plan.get("seal");
    let authenticity = seal
        .and_then(|s| s.get("authenticity"))
        .and_then(|a| a.as_str());
    let signature = seal
        .and_then(|s| s.get("signature"))
        .and_then(|s| s.as_str());
    if authenticity != Some("hmac-sha256") || signature.is_none() {
        return false;
    }
    let key_id = seal.and_then(|s| s.get("keyId")).and_then(|k| k.as_str());
    let unsigned = without_seal(plan);
    let expected_signature = plan_signature(&Value::Object(unsigned), signing_key);
    key_id == Some(signing_key_id(signing_key).as_str())
        && signature == Some(expected_signature.as_str())
}

/// Faithful port of `reconcilePlanWithFacts`.
pub fn reconcile_plan_with_facts(plan: &Map<String, Value>, facts: &Value) -> Value {
    use std::collections::BTreeSet;

    let expected: BTreeSet<String> = plan
        .get("denominator")
        .and_then(|v| v.get("expectedChecks"))
        .and_then(|v| v.as_array())
        .map(|a| {
            a.iter()
                .filter_map(|x| x.as_str().map(String::from))
                .collect()
        })
        .unwrap_or_default();
    let checks: Vec<Value> = facts
        .get("checks")
        .and_then(|v| v.as_array())
        .cloned()
        .unwrap_or_default();
    let observed: std::collections::BTreeMap<String, &Value> = checks
        .iter()
        .filter_map(|c| {
            c.get("check")
                .and_then(|v| v.as_str())
                .map(|k| (k.to_string(), c))
        })
        .collect();
    let mut missing: Vec<String> = expected
        .iter()
        .filter(|c| !observed.contains_key(*c))
        .cloned()
        .collect();
    missing.sort();
    let supplemental: BTreeSet<String> = checks
        .iter()
        .filter(|c| c.get("tier").and_then(|t| t.as_str()) == Some("supplemental"))
        .filter_map(|c| c.get("check").and_then(|v| v.as_str()).map(String::from))
        .collect();
    let mut unplanned: Vec<String> = observed
        .keys()
        .filter(|k| !expected.contains(*k) && !supplemental.contains(*k))
        .cloned()
        .collect();
    unplanned.sort();

    let providers: Vec<Value> = plan
        .get("providers")
        .and_then(|v| v.as_array())
        .cloned()
        .unwrap_or_default();
    let provider_results: Vec<Value> = providers
        .iter()
        .map(|provider| {
            let runner_kind = provider.pointer("/runner/kind").and_then(|k| k.as_str());
            if runner_kind == Some("legacy-check") {
                let check_name = provider
                    .pointer("/runner/check")
                    .and_then(|c| c.as_str())
                    .unwrap_or_default();
                let result = observed.get(check_name).copied();
                json!({
                    "provider": provider.get("id").cloned().unwrap_or(Value::Null),
                    "phase": provider.get("phase").cloned().unwrap_or(Value::Null),
                    "check": check_name,
                    "status": result.and_then(|r| r.get("status")).cloned().unwrap_or_else(|| json!("missing")),
                    "complete": result
                        .map(|r| r.get("status").and_then(|s| s.as_str()) == Some("ran"))
                        .unwrap_or(false),
                    "findingsCount": result.and_then(|r| r.get("findings_count")).cloned().unwrap_or(Value::Null),
                })
            } else {
                json!({
                    "provider": provider.get("id").cloned().unwrap_or(Value::Null),
                    "phase": provider.get("phase").cloned().unwrap_or(Value::Null),
                    "status": "pending",
                    "complete": false,
                })
            }
        })
        .collect();

    json!({
        "valid": missing.is_empty() && unplanned.is_empty(),
        "expectedChecks": expected.into_iter().collect::<Vec<_>>(),
        "observedChecks": observed.keys().cloned().collect::<Vec<_>>(),
        "missingChecks": missing,
        "unplannedChecks": unplanned,
        "providerResults": provider_results,
    })
}
