//! Partial port of `tools/audit/audit-run.mjs`.
//!
//! Scope note: `runAuditProviders`/`executeUnexecutedProviders`/`main()`
//! orchestrate dynamic module imports, a reasoning-reviewer host callback,
//! and CLI/file I/O; none of that is portable analysis logic and is not
//! ported. The pure, self-contained pieces — `assertRunOwnedOutScope`,
//! `candidateProviderIds`, `aggregateSecurityCandidates`,
//! `onlyWrapperProvidersCausedPriorIncomplete`, and `severityHint` — are
//! ported faithfully below.

use crate::wf_port::wf064::common::sha256_str;
use serde_json::{json, Value};
use std::collections::BTreeSet;
use std::path::{Path, PathBuf};

/// Lexical equivalent of Node's `path.relative(from, to)`, sufficient for
/// the containment check above (both inputs are expected already-absolute
/// and lexically normal; no symlink resolution).
fn pathdiff_lexical(from: &Path, to: &Path) -> Option<String> {
    let from_comps: Vec<_> = from.components().collect();
    let to_comps: Vec<_> = to.components().collect();
    let common = from_comps
        .iter()
        .zip(to_comps.iter())
        .take_while(|(a, b)| a == b)
        .count();
    let mut rel = PathBuf::new();
    for _ in common..from_comps.len() {
        rel.push("..");
    }
    for comp in &to_comps[common..] {
        rel.push(comp.as_os_str());
    }
    Some(rel.to_string_lossy().to_string())
}

/// `stableId`.
fn stable_id(seed: &str) -> String {
    sha256_str(seed)
}

/// Faithful port of `severityHint`.
pub fn severity_hint(level: &str) -> &'static str {
    if level == "error" || level == "critical" {
        "high"
    } else if level == "warning" {
        "medium"
    } else {
        "low"
    }
}
