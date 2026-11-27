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

fn plan_signature(unsigned: &Value, signing_key: &str) -> Result<String, String> {
    Ok(format!(
        "hmac-sha256:{}",
        hmac_sha256_hex(signing_key, &canonical_json(unsigned))?
    ))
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
pub fn seal_plan(
    plan: &Map<String, Value>,
    signing_key: Option<&str>,
) -> Result<Map<String, Value>, String> {
    let unsigned = without_seal(plan);
    let unsigned_value = Value::Object(unsigned.clone());
    let digest = sha256_value(&unsigned_value);
    let seal = match signing_key {
        Some(key) => json!({
            "algorithm": "sha256",
            "digest": digest,
            "authenticity": "hmac-sha256",
            "signature": plan_signature(&unsigned_value, key)?,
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
    Ok(sealed)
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
    let Ok(expected_signature) = plan_signature(&Value::Object(unsigned), signing_key) else {
        return false;
    };
    key_id == Some(signing_key_id(signing_key).as_str())
        && signature == Some(expected_signature.as_str())
}
