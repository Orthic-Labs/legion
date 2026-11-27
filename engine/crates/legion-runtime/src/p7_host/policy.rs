//! Port of src/lib/policy/{accepted-risk,baseline,compliance,lineage,
//! org/index}.mjs.

use super::sha256_prefixed;
use serde_json::{json, Value};

// ---- accepted-risk.mjs ----

pub fn applies_to(record: &Value, subject_kind: &str, subject_id: &str) -> bool {
    record.get("subjectKind").and_then(Value::as_str) == Some(subject_kind)
        && record.get("subjectId").and_then(Value::as_str) == Some(subject_id)
}

// ---- baseline.mjs ----

// ---- compliance.mjs ----

// ---- lineage.mjs ----

// ---- org/index.mjs ----
