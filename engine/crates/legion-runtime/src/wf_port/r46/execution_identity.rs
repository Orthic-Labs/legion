//! Port of `execution_identity_errors()` from
//! `src/lib/dispatch-validator/validate-dispatch.py` (lines ~1847-1887).

use super::labels::{action_re, fenced_value_after, is_concrete, path_re};
use super::route_scan::label_value;
use regex::Regex;

fn rules() -> &'static [(&'static str, &'static str)] {
    &[
        (
            "**Required producer / actor:**",
            r"^PRODUCER:\s*\S.+\bPROOF_FIELD:\s*\S",
        ),
        ("**Allowed provenance / lineage:**", r"^ALLOW_ONLY:\s*\S"),
        (
            "**Forbidden producers / substitutes:**",
            r"^(?:FORBID:\s*\S|NONE_CHECKED\s+—\s+\S)",
        ),
        (
            "**Existing-work disposition:**",
            r"\bINVENTORY:\s*\S.+\bREJECT_IF_INCOMPATIBLE:\s*\S.+\bRESUME_ONLY_IF:\s*\S",
        ),
        (
            "**Substitution policy:**",
            r"^(?:NO_SUBSTITUTION\b|ALLOWED_EQUIVALENTS:\s*\S)",
        ),
        ("**Allowed result derivation:**", r"^DIRECT_ONLY:\s*\S"),
        ("**Forbidden result derivation:**", r"^FORBID:\s*\S"),
    ]
}

fn rule_re(pattern: &str) -> Result<Regex, regex::Error> {
    Regex::new(&format!("(?is){pattern}"))
}

/// Port of `execution_identity_errors()`.
pub fn execution_identity_errors(text: &str, allow_template: bool) -> Vec<String> {
    if allow_template {
        return Vec::new();
    }
    let mut errors = Vec::new();
    for (label, pattern) in rules() {
        let value = label_value(text, label).unwrap_or_default();
        match rule_re(pattern) {
            Ok(re) if re.is_match(&value) => {}
            Ok(_) => {
                errors.push(format!(
                    "{label} lacks enforceable identity/provenance contract"
                ));
            }
            Err(error) => {
                errors.push(format!("{label} rule pattern is invalid: {error}"));
            }
        }
    }

    let lifecycle = label_value(text, "**Required lifecycle chain:**").unwrap_or_default();
    if !lifecycle.starts_with("LIFECYCLE:") || lifecycle.matches("->").count() < 4 {
        errors.push(
            "**Required lifecycle chain:** requires LIFECYCLE plus at least five ordered states"
                .to_string(),
        );
    }

    let preflight = fenced_value_after(text, "**Lifecycle preflight:**").unwrap_or_default();
    if !is_concrete(&preflight)
        || !action_re().is_match(&preflight)
        || !path_re().is_match(&preflight)
    {
        errors.push(
            "**Lifecycle preflight:** requires exact action/command plus evidence path".to_string(),
        );
    }
    errors
}
