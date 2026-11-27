//! Port of src/lib/design/{baselines,brand-context,context,geometry,
//! runtime-spec,skill-compiler,surfaces,ux-flow}.mjs.

use regex::Regex;
use std::sync::LazyLock;

// ---- baselines.mjs ----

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

// ---- runtime-spec.mjs ----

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

// ---- surfaces.mjs ----

// ---- ux-flow.mjs ----
