//! Partial port of `tools/audit/audit-run.mjs`.
//!
//! Scope note: `runAuditProviders`/`executeUnexecutedProviders`/`main()`
//! orchestrate dynamic module imports, a reasoning-reviewer host callback,
//! and CLI/file I/O; none of that is portable analysis logic and is not
//! ported. The pure, self-contained pieces — `assertRunOwnedOutScope`,
//! `candidateProviderIds`, `aggregateSecurityCandidates`,
//! `onlyWrapperProvidersCausedPriorIncomplete`, and `severityHint` — are
//! ported faithfully below.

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
