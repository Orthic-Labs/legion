//! Native implementation of `governance.capability-ownership`.
//!
//! Legion ships no ownership ruleset of its own, and a release build reads no
//! host-declared scan command: an executable named by the environment is a
//! forbidden release switch (Orthic-Labs/legion#127). The plan freezes the
//! declaration as absent, so this provider always reports
//! `ownership-scan-declaration-missing` and the report carries the typed
//! `ownership-scan-unavailable` coverage note.

use std::collections::BTreeMap;

use rightkit_evidence_contracts::ProviderStatus;
use serde_json::Value;

use super::common::{denominator, result, ProviderInput, ResultParts};
use crate::error::AuditError;

/// ProviderExecutor-facing entrypoint.
pub fn execute(
    input: &ProviderInput<'_>,
) -> Result<rightkit_evidence_contracts::ProviderResult, AuditError> {
    execute_bound(input, "unbound-sdk:ownership-scan")
}

pub(crate) fn execute_bound(
    input: &ProviderInput<'_>,
    _plan_digest: &str,
) -> Result<rightkit_evidence_contracts::ProviderResult, AuditError> {
    let denominator = denominator(input)?;
    let gaps: Vec<String> = vec!["ownership-scan-declaration-missing".into()];
    let mut details: BTreeMap<String, Value> = BTreeMap::new();
    details.insert("findingEvidence".into(), Value::Object(Default::default()));
    details.insert("findingLocations".into(), Value::Object(Default::default()));
    details.insert("findingMessages".into(), Value::Object(Default::default()));
    details.insert("hostDeclared".into(), Value::Bool(false));
    result(
        input,
        &denominator,
        ResultParts {
            status: ProviderStatus::Partial,
            complete: false,
            examined: 0,
            findings: Vec::new(),
            gaps: gaps.clone(),
            degradation: gaps,
            details,
        },
    )
}
