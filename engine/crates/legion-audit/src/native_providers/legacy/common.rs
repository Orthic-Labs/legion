//! Shared, read-only plumbing for providers migrated from the historical
//! JavaScript audit surface.  This module deliberately contains no process,
//! shell, or interpreter boundary.

use std::{
    collections::BTreeMap,
    path::{Path, PathBuf},
};

use rightkit_evidence_contracts::{
    Coverage, FindingId, FindingRef, ProviderId, ProviderResult, ProviderStatus,
};
use serde_json::{json, Value};
use sha2::{Digest, Sha256};

use crate::{
    error::AuditError,
    execution::ProviderExecutor,
    inventory::{InventoryDenominator, InventoryEntry, InventoryEnvelope},
    plan::AuditProvider,
};

/// Input available to one native legacy provider.
///
/// `artifacts` is intentionally opaque JSON: provider-specific artifact
/// schemas belong to their source modules, while this adapter preserves them
/// without making the Rust audit core depend on a source-language runtime.
#[derive(Clone, Debug)]
pub struct ProviderInput<'a> {
    pub provider: &'a AuditProvider,
    pub inventory: &'a InventoryEnvelope,
    pub root: &'a Path,
    pub artifacts: &'a Value,
    /// Same-plan runtime output supplied by the native execution context.
    /// Only `visual` consumes this typed artifact; it is not a source anchor.
    pub runtime_visual_capture: Option<&'a super::visual::RuntimeVisualCapture>,
    pub now: Option<&'a str>,
}

pub fn provider_id(provider: &AuditProvider) -> Result<ProviderId, AuditError> {
    ProviderId::new(&provider.id).map_err(AuditError::from)
}

pub fn selector(provider: &AuditProvider) -> Result<&Value, AuditError> {
    provider
        .configuration
        .get("selector")
        .ok_or_else(|| AuditError::Provider(format!("provider {} has no selector", provider.id)))
}

pub fn denominator(input: &ProviderInput<'_>) -> Result<InventoryDenominator, AuditError> {
    input
        .inventory
        .denominator_entries(selector(input.provider)?)
}

pub fn digest_text(value: &str) -> String {
    format!("sha256:{}", hex::encode(Sha256::digest(value.as_bytes())))
}

pub fn digest_bytes(value: &[u8]) -> String {
    format!("sha256:{}", hex::encode(Sha256::digest(value)))
}

pub fn finding(rule_id: &str, severity: &str, file: &str, line: usize) -> FindingRef {
    let id = digest_text(&format!("{rule_id}\0{file}\0{line}"));
    FindingRef {
        id: FindingId::new(id).expect("sha256 finding id is valid"),
        severity: severity.to_owned(),
    }
}

pub struct ResultParts {
    pub status: ProviderStatus,
    pub complete: bool,
    pub examined: usize,
    pub findings: Vec<FindingRef>,
    pub gaps: Vec<String>,
    pub degradation: Vec<String>,
    pub details: BTreeMap<String, Value>,
}

pub fn result(
    input: &ProviderInput<'_>,
    denominator: &InventoryDenominator,
    parts: ResultParts,
) -> Result<ProviderResult, AuditError> {
    let ResultParts {
        status,
        complete,
        examined,
        findings,
        gaps,
        degradation,
        details,
    } = parts;
    let provider = provider_id(input.provider)?;
    let mut gaps = gaps;
    gaps.sort();
    gaps.dedup();
    let mut degradation = degradation;
    degradation.sort();
    degradation.dedup();
    let mut details = details;
    details
        .entry("selector".into())
        .or_insert_with(|| selector(input.provider).cloned().unwrap_or(Value::Null));
    // Every ProviderResult finding must carry a typed evidence/location map
    // for the audit boundary.  Provider-specific analysis remains in details;
    // this fallback keeps artifact findings visible without inventing source
    // files when a denominator is empty.
    let fallback_path = denominator
        .entries
        .first()
        .map(|entry| entry.path.clone())
        .unwrap_or_else(|| "provider-artifacts".into());
    let mut evidence = match details.remove("findingEvidence") {
        Some(Value::Object(value)) => value,
        _ => Default::default(),
    };
    let mut locations = match details.remove("findingLocations") {
        Some(Value::Object(value)) => value,
        _ => Default::default(),
    };
    for item in &findings {
        let id = item.id.to_string();
        evidence
            .entry(id.clone())
            .or_insert_with(|| json!({"provider": input.provider.id.clone()}));
        locations
            .entry(id)
            .or_insert_with(|| json!([fallback_path.clone()]));
    }
    details.insert("findingEvidence".into(), Value::Object(evidence));
    details.insert("findingLocations".into(), Value::Object(locations));
    let result = ProviderResult {
        schema_version: 1,
        provider,
        applicable: true,
        required: input.provider.required,
        status,
        complete,
        coverage: Some(Coverage {
            denominator_digest: denominator.digest.clone(),
            expected: denominator.entries.len() as u64,
            examined: examined as u64,
            gaps: gaps.clone(),
        }),
        findings,
        coverage_gaps: gaps,
        degradation,
        details,
    };
    result.validate().map_err(AuditError::from)?;
    Ok(result)
}

pub fn source_files(
    input: &ProviderInput<'_>,
    denominator: &InventoryDenominator,
) -> (Vec<(InventoryEntry, String)>, Vec<String>) {
    let mut files = Vec::new();
    let mut gaps = Vec::new();
    for entry in &denominator.entries {
        let path = input.root.join(&entry.path);
        match std::fs::read_to_string(&path) {
            Ok(text) => files.push((entry.clone(), text)),
            Err(error) => gaps.push(format!("source-unavailable:{}:{error}", entry.path)),
        }
    }
    (files, gaps)
}

pub fn line_at(text: &str, offset: usize) -> usize {
    text[..offset.min(text.len())]
        .bytes()
        .filter(|byte| *byte == b'\n')
        .count()
        + 1
}

pub fn occurrences(text: &str, needle: &str) -> Vec<usize> {
    if needle.is_empty() {
        return Vec::new();
    }
    let mut out = Vec::new();
    let mut offset = 0;
    while let Some(index) = text[offset..].find(needle) {
        let absolute = offset + index;
        out.push(absolute);
        offset = absolute + needle.len();
        if offset >= text.len() {
            break;
        }
    }
    out
}

pub fn occurrences_ascii_case_insensitive(text: &str, needle: &str) -> Vec<usize> {
    let text = text.to_ascii_lowercase();
    let needle = needle.to_ascii_lowercase();
    occurrences(&text, &needle)
}

pub fn has_ascii_case_insensitive(text: &str, needle: &str) -> bool {
    !occurrences_ascii_case_insensitive(text, needle).is_empty()
}

pub fn details_for_findings(
    findings: &[FindingRef],
    files: &BTreeMap<String, (String, usize)>,
) -> BTreeMap<String, Value> {
    let mut evidence = serde_json::Map::new();
    let mut locations = serde_json::Map::new();
    for finding in findings {
        if let Some((file, line)) = files.get(finding.id.as_str()) {
            evidence.insert(finding.id.to_string(), json!({"path": file, "line": line}));
            locations.insert(finding.id.to_string(), json!([format!("{file}:{line}")]));
        }
    }
    BTreeMap::from([
        ("findingEvidence".into(), Value::Object(evidence)),
        ("findingLocations".into(), Value::Object(locations)),
    ])
}

/// In-process adapter used by the audit executor.  Callers may inject source
/// artifacts and clock explicitly; omitted values stay omitted and therefore
/// produce the same typed unproven outcomes as the legacy providers.
#[derive(Clone, Debug)]
pub struct ProviderExecutorAdapter {
    root: PathBuf,
    artifacts: Value,
    now: Option<String>,
}

/// Stable aliases used by integration owners while composing the package's
/// public native-provider module.
pub type LegacyProviderExecutor = ProviderExecutorAdapter;
pub type NativeLegacyProviderExecutor = ProviderExecutorAdapter;

impl ProviderExecutorAdapter {
    pub fn new(root: impl Into<PathBuf>) -> Self {
        Self {
            root: root.into(),
            artifacts: Value::Object(Default::default()),
            now: None,
        }
    }

    pub fn with_artifacts(mut self, artifacts: Value) -> Self {
        self.artifacts = artifacts;
        self
    }

    pub fn with_now(mut self, now: impl Into<String>) -> Self {
        self.now = Some(now.into());
        self
    }

    pub fn root(&self) -> &Path {
        &self.root
    }

    pub fn input<'a>(
        &'a self,
        provider: &'a AuditProvider,
        inventory: &'a InventoryEnvelope,
    ) -> ProviderInput<'a> {
        ProviderInput {
            provider,
            inventory,
            root: &self.root,
            artifacts: &self.artifacts,
            runtime_visual_capture: None,
            now: self.now.as_deref(),
        }
    }

    pub(crate) fn execute_with_runtime_visual_capture(
        &self,
        provider: &AuditProvider,
        inventory: &InventoryEnvelope,
        runtime_visual_capture: Option<&super::visual::RuntimeVisualCapture>,
    ) -> Result<ProviderResult, AuditError> {
        let input = ProviderInput {
            runtime_visual_capture,
            ..self.input(provider, inventory)
        };
        self.execute_input(&input)
    }
}

impl ProviderExecutor for ProviderExecutorAdapter {
    fn execute(
        &self,
        provider: &AuditProvider,
        inventory: &InventoryEnvelope,
    ) -> Result<ProviderResult, AuditError> {
        let input = self.input(provider, inventory);
        self.execute_input(&input)
    }
}

pub struct OwnershipTools<'a> {
    pub owner: &'a super::ownership_sdk::NativeOwner,
    pub tool: &'a dyn rightkit_code_audit_provider_sdk::ExternalProjectTool,
    pub artifacts_root: &'a Path,
}

impl ProviderExecutorAdapter {
    /// Explicit host enrollment only; this supplies no policy admission.
    pub async fn execute_ownership_async(
        &self,
        plan: &crate::FrozenPlan,
        provider: &AuditProvider,
        inventory: &InventoryEnvelope,
        tools: OwnershipTools<'_>,
        cancellation: tokio_util::sync::CancellationToken,
    ) -> Result<ProviderResult, AuditError> {
        let OwnershipTools {
            owner,
            tool,
            artifacts_root,
        } = tools;
        super::ownership_sdk::execute(
            &self.input(provider, inventory),
            plan,
            owner,
            tool,
            artifacts_root,
            cancellation,
        )
        .await
    }

    pub(crate) fn execute_ownership_bound(
        &self,
        plan: &crate::FrozenPlan,
        provider: &AuditProvider,
        inventory: &InventoryEnvelope,
    ) -> Result<ProviderResult, AuditError> {
        super::governance_ownership::execute_bound(&self.input(provider, inventory), plan.digest())
    }

    fn execute_input(&self, input: &ProviderInput<'_>) -> Result<ProviderResult, AuditError> {
        let provider = input.provider;
        // Providers whose analysis needs a host-supplied artifact that nothing
        // in the ordinary composition produces. The visual provider reports its
        // own typed unavailability (`visual::SPEC_NOT_SUPPLIED`) instead.
        let missing_artifact = match provider.id.as_str() {
            "governance.policy" => self.artifacts.get("policies").is_none(),
            _ => false,
        };
        let mut result = match provider.id.as_str() {
            "governance.policy" => super::governance::execute(input),
            "governance.capability-ownership" => super::governance_ownership::execute(input),
            "legacy.accessibility.internal-suite" => super::accessibility::execute(input),
            "legacy.framework.major-suite" => super::framework::execute(input),
            "legacy.data.internal-suite" => super::candidate_suites::execute_data(input),
            "legacy.infrastructure.internal-suite" => {
                super::candidate_suites::execute_infrastructure(input)
            }
            "legacy.visual.core" => {
                // Frozen `runner.visual` inputs overlay the host artifacts so the
                // sealed plan, not ambient state, decides what is compared.
                let artifacts = super::visual::frozen_artifacts(&self.artifacts, provider);
                let visual_input = ProviderInput {
                    artifacts: &artifacts,
                    ..input.clone()
                };
                super::visual::execute(&visual_input)
            }
            _ => Err(AuditError::Provider(format!(
                "unsupported native legacy provider {}",
                provider.id
            ))),
        }?;
        if missing_artifact {
            crate::native_providers::availability::mark_unavailable(
                &mut result,
                &format!("artifact-not-produced:{}", provider.id),
            );
        }
        Ok(result)
    }
}
