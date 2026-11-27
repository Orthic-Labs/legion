//! Port of src/lib/content/{brief,claim-proof-ledger,extract,identity,
//! inventory,lineage,skill-compiler,text-lock,voice-context}.mjs.

use super::sha256_hex;
use regex::Regex;
use serde::{Deserialize, Serialize};
use serde_json::{json, Value};
use std::sync::LazyLock;

// ---- identity.mjs ----

pub fn text_digest(text: &str) -> String {
    sha256_hex(text.as_bytes())
}

#[derive(Debug, Clone, Default)]
pub struct ContentSource {
    pub file: Option<String>,
}

// ---- brief.mjs ----

// ---- claim-proof-ledger.mjs ----

// ---- lineage.mjs ----

// ---- voice-context.mjs ----

// ---- text-lock.mjs ----

// ---- inventory.mjs ----

impl ContentSource {
    fn from_json_file(v: &Value) -> Option<String> {
        v.get("file").and_then(Value::as_str).map(String::from)
    }
}

// ---- extract.mjs ----

static TEXT_RE: LazyLock<Regex> =
    LazyLock::new(|| Regex::new(r">\s*([^<>{}\n][^<>{}]*?)\s*<").unwrap());
static QUOTED_RE: LazyLock<Regex> = LazyLock::new(|| {
    Regex::new(r#"(?i)(?:title|label|placeholder|aria-label|accessibilityLabel|message)\s*[:=]\s*["'`]([^"'`]+)["'`]"#).unwrap()
});

#[derive(Debug, Clone, Default)]
pub struct Artifact {
    pub text: Option<String>,
    pub path: Option<String>,
    pub kind: Option<String>,
    pub route: Option<String>,
    pub surface_type: Option<String>,
    pub evidence_refs: Vec<String>,
}

fn extract_item(text: &str, artifact: &Artifact) -> Value {
    json!({
        "text": text.trim(),
        "source": {"file": artifact.path, "kind": artifact.kind.clone().unwrap_or_else(|| "unknown".into())},
        "surface": {"route": artifact.route, "type": artifact.surface_type.clone().unwrap_or_else(|| "unknown".into())},
        "evidenceRefs": artifact.evidence_refs,
    })
}

// ---- skill-compiler.mjs ----

static AUTHORING_RE: LazyLock<Regex> =
    LazyLock::new(|| Regex::new(r"(?i)\b(?:write|rewrite|publish|send|create|delete)\b").unwrap());

#[derive(Debug, Clone, Default)]
pub struct SkillEntry {
    pub id: Option<String>,
    pub text: Option<String>,
    pub audit: Option<bool>,
    pub family: Option<String>,
    pub kind: Option<String>,
    pub evidence_requirement: Option<String>,
    pub remediation_owner: Option<String>,
    pub source_uri: Option<String>,
}
