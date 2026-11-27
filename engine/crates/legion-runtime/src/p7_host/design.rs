//! Port of src/lib/design/{baselines,brand-context,context,geometry,
//! runtime-spec,skill-compiler,surfaces,ux-flow}.mjs.

use super::{sha256_hex, sha256_prefixed};
use regex::Regex;
use serde_json::{json, Value};
use std::sync::LazyLock;

// ---- baselines.mjs ----

const IDENTITY_KEYS: [&str; 6] = [
    "route",
    "state",
    "viewport",
    "platform",
    "browserPolicy",
    "baselineId",
];

// ---- brand-context.mjs ----

// ---- context.mjs ----

// ---- geometry.mjs ----

#[derive(Debug, Clone, Copy, Default)]
pub struct Bounds {
    pub x: f64,
    pub y: f64,
    pub width: f64,
    pub height: f64,
}

fn round(value: f64, precision: i32) -> f64 {
    if !value.is_finite() {
        return value;
    }
    let factor = 10f64.powi(precision);
    (value * factor).round() / factor
}

// ---- runtime-spec.mjs ----

const REQUIRED_STATES: [&str; 9] = [
    "default", "loading", "empty", "error", "success", "disabled", "focused", "opened", "offline",
];

// ---- skill-compiler.mjs ----

static DIRECTIVE_RE: LazyLock<Regex> =
    LazyLock::new(|| Regex::new(r"(?i)\b(?:edit|write|publish|deploy|create|delete)\b").unwrap());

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

// ---- surfaces.mjs ----

// ---- ux-flow.mjs ----
