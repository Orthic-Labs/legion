//! Port of src/lib/content/{brief,claim-proof-ledger,extract,identity,
//! inventory,lineage,skill-compiler,text-lock,voice-context}.mjs.

use super::sha256_hex;
use regex::Regex;
use serde_json::{json, Value};
use std::sync::LazyLock;

// ---- identity.mjs ----

pub fn text_digest(text: &str) -> String {
    sha256_hex(text.as_bytes())
}

// ---- brief.mjs ----

// ---- claim-proof-ledger.mjs ----

// ---- lineage.mjs ----

// ---- voice-context.mjs ----

// ---- text-lock.mjs ----

// ---- inventory.mjs ----

// ---- extract.mjs ----

#[derive(Debug, Clone, Default)]
pub struct Artifact {
    pub text: Option<String>,
    pub path: Option<String>,
    pub kind: Option<String>,
    pub route: Option<String>,
    pub surface_type: Option<String>,
    pub evidence_refs: Vec<String>,
}

// ---- skill-compiler.mjs ----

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
