//! A16: production journey, performance and release-artifact obligations.
//!
//! This module never drives a browser, device, simulator or server. Journeys
//! are *declared* here, discharged only by evidence that a qualified
//! execution owner (browser / native UI / Android / Apple / isolated HTTP or
//! database) produced and that A03 authenticated into an
//! [`ImportedEvidenceRecord`]. Missing, stale, replayed (when denied),
//! fixture-only, differently-bound or incomplete evidence leaves the
//! obligation `unmet`; nothing here converts absence into a pass.
//!
//! Identity rules:
//! * A journey is satisfied only by evidence bound to the exact packaged
//!   artifact digest, build configuration, target, variant, scheme /
//!   destination / application id and (for server journeys) server revision.
//! * Paired scenarios (duplicate delivery vs. cancellation/state-restoration)
//!   are separate journeys; each carries its own outcome, the pair is only as
//!   good as its weakest declared member.
//! * Performance is comparable only when workload, warm/cold state, dataset,
//!   traffic mix, concurrency, excluded routes, hardware/OS, environment and
//!   measurement method all match. A budget is product-declared; an absent
//!   budget is reported as missing, never invented.
//! * Source, build, functional, visual, a11y, load and artifact-security
//!   outcomes stay separate ([`OutcomeAxis`], [`AxisReport`]).

use std::collections::{BTreeMap, BTreeSet};

use serde::{Deserialize, Serialize};

use crate::artifact_evidence::{
    is_rfc3339_utc_second, EvidenceOutcome, ImportKind, ImportedEvidenceRecord,
};
use crate::assurance::{EvidenceKind, ObligationCandidate, ObligationStatus};
use crate::error::AuditError;
use crate::profiles::AuditProfile;

pub const RUNTIME_OBLIGATIONS_SCHEMA_VERSION: u32 = 1;

// ---------------------------------------------------------------------------
// Stacks, axes, producers
// ---------------------------------------------------------------------------

#[derive(Clone, Copy, Debug, Eq, PartialEq, Ord, PartialOrd, Hash, Serialize, Deserialize)]
#[serde(rename_all = "kebab-case")]
pub enum Stack {
    NodeCommerce,
    ReactAdmin,
    QwikStorefront,
    Postgres,
    Nginx,
    RustCore,
    TauriReact,
    NativeGui,
    SwiftMacos,
    SwiftIos,
    KotlinAndroid,
}

impl Stack {
    pub fn label(self) -> &'static str {
        match self {
            Self::NodeCommerce => "node-commerce",
            Self::ReactAdmin => "react-admin",
            Self::QwikStorefront => "qwik-storefront",
            Self::Postgres => "postgres",
            Self::Nginx => "nginx",
            Self::RustCore => "rust-core",
            Self::TauriReact => "tauri-react",
            Self::NativeGui => "native-gui",
            Self::SwiftMacos => "swift-macos",
            Self::SwiftIos => "swift-ios",
            Self::KotlinAndroid => "kotlin-android",
        }
    }
}

/// Separate outcome axes. One axis never stands in for another.
#[derive(Clone, Copy, Debug, Eq, PartialEq, Ord, PartialOrd, Hash, Serialize, Deserialize)]
#[serde(rename_all = "kebab-case")]
pub enum OutcomeAxis {
    Source,
    Build,
    Functional,
    Visual,
    A11y,
    Load,
    ArtifactSecurity,
}

impl OutcomeAxis {
    pub const ALL: [OutcomeAxis; 7] = [
        Self::Source,
        Self::Build,
        Self::Functional,
        Self::Visual,
        Self::A11y,
        Self::Load,
        Self::ArtifactSecurity,
    ];

    pub fn label(self) -> &'static str {
        match self {
            Self::Source => "source",
            Self::Build => "build",
            Self::Functional => "functional",
            Self::Visual => "visual",
            Self::A11y => "a11y",
            Self::Load => "load",
            Self::ArtifactSecurity => "artifact-security",
        }
    }

    /// A02 evidence kind that can discharge an obligation on this axis.
    pub fn evidence_kind(self) -> EvidenceKind {
        match self {
            Self::Source => EvidenceKind::ProviderExecution,
            Self::Build => EvidenceKind::Build,
            Self::Functional | Self::Visual | Self::A11y | Self::Load => EvidenceKind::Runtime,
            Self::ArtifactSecurity => EvidenceKind::Artifact,
        }
    }

    /// A03 import kind the authenticated record must carry. `Source` has
    /// none: source outcomes come from providers, not journey imports.
    pub fn import_kind(self) -> Option<ImportKind> {
        match self {
            Self::Source => None,
            Self::Build => Some(ImportKind::Build),
            Self::Functional | Self::Visual | Self::A11y => Some(ImportKind::Runtime),
            Self::Load => Some(ImportKind::Performance),
            Self::ArtifactSecurity => Some(ImportKind::Artifact),
        }
    }
}

/// Qualified execution owners. Audit owns no automation driver.
#[derive(Clone, Copy, Debug, Eq, PartialEq, Ord, PartialOrd, Hash, Serialize, Deserialize)]
#[serde(rename_all = "kebab-case")]
pub enum ExecutionOwner {
    BrowserJourney,
    NativeUi,
    AndroidDevice,
    AppleSimulatorOrDevice,
    IsolatedHttp,
    IsolatedDatabase,
}

/// Who produces the evidence for a declared journey, or the explicit gap.
#[derive(Clone, Debug, Eq, PartialEq, Serialize, Deserialize)]
#[serde(rename_all = "kebab-case", tag = "kind")]
pub enum EvidenceProducer {
    /// A qualified owner executes it; `qualified_owner_id` names the A01
    /// owner/admission, consumed as an opaque id.
    Owner {
        owner: ExecutionOwner,
        #[serde(rename = "qualifiedOwnerId")]
        qualified_owner_id: String,
    },
    /// Authenticated A03 receipt from application CI / host broker.
    ImportedReceipt {
        #[serde(rename = "issuerId")]
        issuer_id: String,
    },
    /// No producer exists yet. The obligation stays unmet.
    Gap { reason: String },
}

impl EvidenceProducer {
    pub fn is_gap(&self) -> bool {
        match self {
            Self::Gap { .. } => true,
            Self::Owner {
                qualified_owner_id, ..
            } => qualified_owner_id.trim().is_empty(),
            Self::ImportedReceipt { issuer_id } => issuer_id.trim().is_empty(),
        }
    }
}

// ---------------------------------------------------------------------------
// Subject identity
// ---------------------------------------------------------------------------

/// Exact runtime subject. Wrong binary/scheme/variant/server revision must
/// not satisfy a journey, so every field is compared for equality.
#[derive(Clone, Debug, Eq, PartialEq, Serialize, Deserialize)]
#[serde(rename_all = "camelCase", deny_unknown_fields)]
pub struct SubjectIdentity {
    /// `sha256:` digest of the packaged binary / bundle / APK / server image
    /// the journey ran against.
    pub artifact_digest: String,
    pub build_config_digest: String,
    pub target: String,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub variant: Option<String>,
    /// Xcode scheme / Gradle flavor selection, when applicable.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub scheme: Option<String>,
    /// Simulator/device/browser destination identity.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub destination: Option<String>,
    /// Bundle id / Android application id / Tauri identifier.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub application_id: Option<String>,
    /// Deployed server revision for server-side journeys.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub server_revision: Option<String>,
    /// Exact cargo/build feature selection (sorted by `normalized_features`).
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub features: Vec<String>,
    /// Isolated environment id (never a production URL).
    pub environment_id: String,
}

impl SubjectIdentity {
    pub fn normalized_features(&self) -> Vec<String> {
        let set: BTreeSet<&String> = self.features.iter().collect();
        set.into_iter().cloned().collect()
    }

    pub fn validate(&self) -> Result<(), AuditError> {
        for (name, value) in [
            ("artifactDigest", &self.artifact_digest),
            ("buildConfigDigest", &self.build_config_digest),
        ] {
            if !value.starts_with("sha256:") || value.len() <= "sha256:".len() {
                return Err(AuditError::Invalid(format!(
                    "runtime subject {name} must be a sha256: digest"
                )));
            }
        }
        if self.target.trim().is_empty() || self.environment_id.trim().is_empty() {
            return Err(AuditError::Invalid(
                "runtime subject requires target and environmentId".into(),
            ));
        }
        Ok(())
    }
}

// ---------------------------------------------------------------------------
// Journey declarations
// ---------------------------------------------------------------------------

#[derive(Clone, Debug, Eq, PartialEq, Serialize, Deserialize)]
#[serde(rename_all = "camelCase", deny_unknown_fields)]
pub struct PairBinding {
    pub pair_id: String,
    /// Role inside the pair, e.g. `duplicate-delivery`, `cancellation`,
    /// `state-restoration`.
    pub role: String,
}

#[derive(Clone, Debug, Eq, PartialEq, Serialize, Deserialize)]
#[serde(rename_all = "camelCase", deny_unknown_fields)]
pub struct JourneyDeclaration {
    pub id: String,
    pub stack: Stack,
    /// Catalog category (see [`required_catalog`]), or a product-specific one.
    pub category: String,
    pub axis: OutcomeAxis,
    pub title: String,
    /// Ordered steps the evidence must examine verbatim.
    pub steps: Vec<String>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub pair: Option<PairBinding>,
    pub producer: EvidenceProducer,
    /// Replay only satisfies when the product explicitly allows it.
    #[serde(default)]
    pub allow_replay: bool,
}

impl JourneyDeclaration {
    pub fn validate(&self) -> Result<(), AuditError> {
        if self.id.trim().is_empty() || self.category.trim().is_empty() {
            return Err(AuditError::Invalid(
                "journey requires non-empty id and category".into(),
            ));
        }
        if self.axis == OutcomeAxis::Source {
            return Err(AuditError::Invalid(format!(
                "journey {} cannot declare the source axis; source outcomes come from providers",
                self.id
            )));
        }
        if self.steps.is_empty() || self.steps.iter().any(|s| s.trim().is_empty()) {
            return Err(AuditError::Invalid(format!(
                "journey {} requires non-empty steps",
                self.id
            )));
        }
        if let Some(pair) = &self.pair {
            if pair.pair_id.trim().is_empty() || pair.role.trim().is_empty() {
                return Err(AuditError::Invalid(format!(
                    "journey {} has an empty pair binding",
                    self.id
                )));
            }
        }
        Ok(())
    }

    /// Scope items that examined-scope claims must contain verbatim.
    pub fn scope_items(&self) -> Vec<String> {
        self.steps
            .iter()
            .map(|step| format!("journey:{}:{}", self.id, step))
            .collect()
    }

    /// A02 `ObligationCandidate.concern`.
    pub fn concern(&self) -> String {
        format!("journey:{}:{}", self.axis.label(), self.id)
    }
}

/// Candidates for `resolve_obligations`. A gap producer still yields a
/// candidate: the obligation freezes `unmet`, never disappears.
pub fn journey_candidates(
    declarations: &[JourneyDeclaration],
    required_in: &[AuditProfile],
) -> Result<Vec<ObligationCandidate>, AuditError> {
    let mut seen = BTreeSet::new();
    let mut out = Vec::new();
    for declaration in declarations {
        declaration.validate()?;
        if !seen.insert(declaration.id.clone()) {
            return Err(AuditError::Invalid(format!(
                "duplicate journey id {}",
                declaration.id
            )));
        }
        out.push(ObligationCandidate {
            concern: declaration.concern(),
            evidence_kind: declaration.axis.evidence_kind(),
            required_in: required_in.to_vec(),
            provider_ids: Vec::new(),
            required_denominator_digest: None,
            proven_inapplicable_reason: None,
        });
    }
    Ok(out)
}

// ---------------------------------------------------------------------------
// Journey evaluation
// ---------------------------------------------------------------------------

#[derive(Clone, Copy, Debug, Eq, PartialEq, Serialize, Deserialize)]
#[serde(rename_all = "kebab-case")]
pub enum JourneyStatus {
    Satisfied,
    Findings,
    Unmet,
}

impl JourneyStatus {
    fn rank(self) -> u8 {
        match self {
            Self::Satisfied => 0,
            Self::Unmet => 1,
            Self::Findings => 2,
        }
    }
}

#[derive(Clone, Debug, Eq, PartialEq, Serialize, Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct JourneyOutcome {
    pub journey_id: String,
    pub axis: OutcomeAxis,
    pub status: JourneyStatus,
    pub reasons: Vec<String>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub evidence_id: Option<String>,
    pub replayed: bool,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub pair: Option<PairBinding>,
}

fn unmet(
    declaration: &JourneyDeclaration,
    reasons: Vec<String>,
    record: Option<&ImportedEvidenceRecord>,
) -> JourneyOutcome {
    JourneyOutcome {
        journey_id: declaration.id.clone(),
        axis: declaration.axis,
        status: JourneyStatus::Unmet,
        reasons,
        evidence_id: record.map(|r| r.evidence_id.clone()),
        replayed: record.map(|r| !r.newly_executed).unwrap_or(false),
        pair: declaration.pair.clone(),
    }
}

// ---------------------------------------------------------------------------
// Paired scenarios
// ---------------------------------------------------------------------------

// ---------------------------------------------------------------------------
// Required stack catalog and inventory
// ---------------------------------------------------------------------------

#[derive(Clone, Debug, Eq, PartialEq, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct CatalogEntry {
    pub stack: Stack,
    pub category: &'static str,
    pub axis: OutcomeAxis,
    pub summary: &'static str,
}

/// Production categories every applicable stack must account for, either
/// with a declared journey (and producer) or an explicit gap row.
pub fn required_catalog() -> Vec<CatalogEntry> {
    use OutcomeAxis::*;
    use Stack::*;
    let e = |stack, category, axis, summary| CatalogEntry {
        stack,
        category,
        axis,
        summary,
    };
    vec![
        e(
            NodeCommerce,
            "checkout",
            Functional,
            "checkout with duplicate delivery",
        ),
        e(
            NodeCommerce,
            "refund",
            Functional,
            "refund state and money units",
        ),
        e(
            NodeCommerce,
            "inventory-oversell",
            Load,
            "concurrent stock decrement without oversell",
        ),
        e(
            NodeCommerce,
            "webhook-replay",
            Functional,
            "payment webhook replay is idempotent",
        ),
        e(
            NodeCommerce,
            "tenant-admin-authorization",
            Functional,
            "cross-tenant and admin authorization denial",
        ),
        e(
            NodeCommerce,
            "workload-latency",
            Load,
            "declared workload latency/error budget",
        ),
        e(
            ReactAdmin,
            "user-paths",
            Functional,
            "admin user paths in a real browser",
        ),
        e(
            ReactAdmin,
            "keyboard-a11y",
            A11y,
            "keyboard and accessibility interactions",
        ),
        e(
            ReactAdmin,
            "permission-transitions",
            Functional,
            "authorization changes enforced server-side",
        ),
        e(
            QwikStorefront,
            "user-paths",
            Functional,
            "navigation, checkout and resume",
        ),
        e(
            QwikStorefront,
            "keyboard-a11y",
            A11y,
            "keyboard and accessibility interactions",
        ),
        e(
            QwikStorefront,
            "seo-render-delivery",
            Functional,
            "rendered HTML delivered to crawlers",
        ),
        e(
            QwikStorefront,
            "resumability",
            Functional,
            "resume without re-execution or secret serialization",
        ),
        e(
            QwikStorefront,
            "visual-states",
            Visual,
            "rendered state coverage",
        ),
        e(
            Postgres,
            "migration-isolated",
            Functional,
            "migration on exact server/schema/data volume",
        ),
        e(
            Postgres,
            "recovery",
            Functional,
            "backup/restore or rollback recovery",
        ),
        e(
            Nginx,
            "routing",
            Functional,
            "isolated request routing behavior",
        ),
        e(
            Nginx,
            "private-cache",
            Functional,
            "authenticated responses never shared-cached",
        ),
        e(
            RustCore,
            "feature-target-matrix",
            Build,
            "declared feature/target/build matrix",
        ),
        e(
            TauriReact,
            "ipc-allowed-denied",
            Functional,
            "UI to IPC to Rust allowed and denied cases",
        ),
        e(TauriReact, "deep-link", Functional, "deep-link input trust"),
        e(
            TauriReact,
            "path-capability-boundary",
            Functional,
            "path and capability scope",
        ),
        e(
            TauriReact,
            "packaged-artifact-security",
            ArtifactSecurity,
            "packaged artifact and capabilities",
        ),
        e(
            NativeGui,
            "responsiveness",
            Load,
            "UI-thread responsiveness under load",
        ),
        e(
            NativeGui,
            "cancellation-shutdown",
            Functional,
            "cancellation and clean shutdown",
        ),
        e(
            SwiftMacos,
            "lifecycle-permissions",
            Functional,
            "lifecycle and permission flows",
        ),
        e(
            SwiftMacos,
            "packaged-artifact-security",
            ArtifactSecurity,
            "signed/entitled packaged artifact",
        ),
        e(
            SwiftIos,
            "lifecycle-background",
            Functional,
            "background and foreground transitions",
        ),
        e(
            SwiftIos,
            "permission-denial-regrant",
            Functional,
            "permission denial and regrant",
        ),
        e(
            SwiftIos,
            "offline-reconnect",
            Functional,
            "offline and reconnect",
        ),
        e(
            SwiftIos,
            "cancellation-state-restoration",
            Functional,
            "cancellation and state restoration",
        ),
        e(
            SwiftIos,
            "packaged-artifact-security",
            ArtifactSecurity,
            "packaged artifact identity",
        ),
        e(
            KotlinAndroid,
            "lifecycle-background",
            Functional,
            "background and foreground transitions",
        ),
        e(
            KotlinAndroid,
            "permission-denial-regrant",
            Functional,
            "permission denial and regrant",
        ),
        e(
            KotlinAndroid,
            "process-death-restore",
            Functional,
            "process death and restoration",
        ),
        e(
            KotlinAndroid,
            "offline-reconnect",
            Functional,
            "offline and reconnect",
        ),
        e(
            KotlinAndroid,
            "packaged-artifact-security",
            ArtifactSecurity,
            "packaged APK/AAB variant identity",
        ),
    ]
}

#[derive(Clone, Debug, Eq, PartialEq, Serialize, Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct CoverageRow {
    pub stack: Stack,
    pub category: String,
    pub axis: OutcomeAxis,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub journey_id: Option<String>,
    pub producer: EvidenceProducer,
}

/// Inventory for applicable stacks (applicability proven by root). Every
/// catalog category appears: with its declared producer, or as an explicit
/// gap. Declared journeys outside the catalog are retained as extra rows.
pub fn stack_inventory(
    applicable: &BTreeSet<Stack>,
    declarations: &[JourneyDeclaration],
) -> Vec<CoverageRow> {
    let mut rows = Vec::new();
    let mut matched: BTreeSet<&str> = BTreeSet::new();
    for entry in required_catalog() {
        if !applicable.contains(&entry.stack) {
            continue;
        }
        let found = declarations
            .iter()
            .find(|d| d.stack == entry.stack && d.category == entry.category);
        match found {
            Some(declaration) => {
                matched.insert(declaration.id.as_str());
                rows.push(CoverageRow {
                    stack: entry.stack,
                    category: entry.category.to_string(),
                    axis: declaration.axis,
                    journey_id: Some(declaration.id.clone()),
                    producer: declaration.producer.clone(),
                });
            }
            None => rows.push(CoverageRow {
                stack: entry.stack,
                category: entry.category.to_string(),
                axis: entry.axis,
                journey_id: None,
                producer: EvidenceProducer::Gap {
                    reason: "no-journey-declared-for-category".into(),
                },
            }),
        }
    }
    for declaration in declarations {
        if applicable.contains(&declaration.stack) && !matched.contains(declaration.id.as_str()) {
            rows.push(CoverageRow {
                stack: declaration.stack,
                category: declaration.category.clone(),
                axis: declaration.axis,
                journey_id: Some(declaration.id.clone()),
                producer: declaration.producer.clone(),
            });
        }
    }
    rows
}

/// Human-readable gap list; non-empty means the profile cannot be complete.
pub fn inventory_gaps(rows: &[CoverageRow]) -> Vec<String> {
    rows.iter()
        .filter(|row| row.producer.is_gap())
        .map(|row| {
            format!(
                "{}:{}:{}",
                row.stack.label(),
                row.category,
                row.axis.label()
            )
        })
        .collect()
}

// ---------------------------------------------------------------------------
// Separate outcome axes
// ---------------------------------------------------------------------------

#[derive(Clone, Debug, Eq, PartialEq, Serialize, Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct AxisState {
    pub status: JourneyStatus,
    pub reasons: Vec<String>,
}

#[derive(Clone, Debug, Eq, PartialEq, Serialize, Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct AxisReport {
    pub axes: BTreeMap<OutcomeAxis, AxisState>,
    /// Axes proven inapplicable at freeze time, with the reason.
    pub inapplicable: BTreeMap<OutcomeAxis, String>,
}

impl AxisReport {
    /// Every axis starts `Unmet: no-evidence`; unknown stays incomplete.
    pub fn new(inapplicable: BTreeMap<OutcomeAxis, String>) -> Self {
        let mut axes = BTreeMap::new();
        for axis in OutcomeAxis::ALL {
            if !inapplicable.contains_key(&axis) {
                axes.insert(
                    axis,
                    AxisState {
                        status: JourneyStatus::Unmet,
                        reasons: vec!["no-evidence".into()],
                    },
                );
            }
        }
        Self { axes, inapplicable }
    }

    /// Fold one outcome into its own axis only. A failure/unmet anywhere on
    /// the axis dominates; a satisfied outcome replaces only `no-evidence`.
    pub fn record(&mut self, axis: OutcomeAxis, status: JourneyStatus, reasons: &[String]) {
        let Some(state) = self.axes.get_mut(&axis) else {
            return;
        };
        let was_empty = state.reasons.len() == 1 && state.reasons[0] == "no-evidence";
        if was_empty {
            state.status = status;
            state.reasons = reasons.to_vec();
            return;
        }
        if status.rank() > state.status.rank() {
            state.status = status;
        }
        state.reasons.extend(reasons.iter().cloned());
    }

    /// Complete only when every applicable axis is satisfied.
    pub fn is_complete(&self) -> bool {
        self.axes
            .values()
            .all(|s| s.status == JourneyStatus::Satisfied)
    }
}

// ---------------------------------------------------------------------------
// Performance
// ---------------------------------------------------------------------------

#[derive(Clone, Copy, Debug, Eq, PartialEq, Ord, PartialOrd, Serialize, Deserialize)]
#[serde(rename_all = "kebab-case")]
pub enum WarmState {
    Cold,
    Warm,
}

#[derive(Clone, Copy, Debug, Eq, PartialEq, Serialize, Deserialize)]
#[serde(rename_all = "kebab-case")]
pub enum Direction {
    LowerIsBetter,
    HigherIsBetter,
}

fn default_direction() -> Direction {
    Direction::LowerIsBetter
}

#[derive(Clone, Debug, Eq, PartialEq, Serialize, Deserialize)]
#[serde(rename_all = "camelCase", deny_unknown_fields)]
pub struct HardwareIdentity {
    pub cpu_model: String,
    pub logical_cores: u32,
    pub memory_mb: u64,
    pub os: String,
    pub os_version: String,
    /// Device model / instance type for phones and cloud hosts.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub device_id: Option<String>,
}

#[derive(Clone, Debug, Eq, PartialEq, Serialize, Deserialize)]
#[serde(rename_all = "camelCase", deny_unknown_fields)]
pub struct PerformanceWorkload {
    pub workload_id: String,
    pub workload_digest: String,
    pub warm_state: WarmState,
    pub dataset_digest: String,
    pub traffic_mix_digest: String,
    pub concurrency: u32,
    /// Routes/screens deliberately excluded; different sets are incomparable.
    #[serde(default)]
    pub excluded_routes: Vec<String>,
    pub environment_id: String,
    pub hardware: HardwareIdentity,
    pub measurement_method: String,
    pub sample_count: u32,
}

impl PerformanceWorkload {}

#[derive(Clone, Debug, Eq, PartialEq, Serialize, Deserialize)]
#[serde(rename_all = "kebab-case", tag = "state")]
pub enum Trend {
    NoBaseline,
    /// Baseline differs in these dimensions; no regression or improvement
    /// claim is made.
    Incomparable {
        mismatches: Vec<String>,
    },
    Improved,
    Unchanged,
    Regressed,
}

// ---------------------------------------------------------------------------
// Production wiring: repository declarations -> provider results / obligations
// ---------------------------------------------------------------------------

/// Conventional repository declaration of runtime journeys:
/// `{"schemaVersion":1,"stacks":[<stack>...],"journeys":[<JourneyDeclaration>...]}`.
/// Declarations only ever add obligations; they never discharge one.
pub const JOURNEY_DECLARATION_PATH: &str = ".legion/journeys.json";
/// Conventional repository declaration of the Rust target matrix
/// (`code::rust_targets::RustTargetMatrix` JSON).
pub const RUST_MATRIX_DECLARATION_PATH: &str = ".legion/rust-targets.json";
const MAX_DECLARATION_BYTES: usize = 1024 * 1024;

#[derive(Clone, Debug, Default, Deserialize)]
#[serde(rename_all = "camelCase")]
struct JourneyFile {
    #[serde(default)]
    stacks: Vec<Stack>,
    #[serde(default)]
    journeys: Vec<JourneyDeclaration>,
}

/// Everything the audit can say about runtime obligations from the frozen
/// repository alone. Absence is represented explicitly.
#[derive(Clone, Debug, Default)]
pub struct RuntimeDeclarations {
    /// Stacks the frozen inventory (or the declaration) makes applicable.
    pub stacks: BTreeSet<Stack>,
    pub journeys: Vec<JourneyDeclaration>,
    pub journeys_declared: bool,
    pub rust_matrix: Option<crate::native_providers::code::rust_targets::RustTargetMatrix>,
    pub rust_matrix_declared: bool,
    /// Cargo package name -> features its manifest declares.
    pub cargo_features: BTreeMap<String, Vec<String>>,
    /// Declaration defects; each one is also a gap.
    pub problems: Vec<String>,
}

fn detect_stacks(inventory: &crate::inventory::InventoryEnvelope) -> BTreeSet<Stack> {
    let mut stacks = BTreeSet::new();
    for entry in &inventory.entries {
        let path = entry.path.as_str();
        let lower = path.to_ascii_lowercase();
        let name = lower.rsplit('/').next().unwrap_or(&lower);
        if name == "cargo.toml" {
            stacks.insert(Stack::RustCore);
        }
        if name == "tauri.conf.json" || lower.contains("src-tauri/") {
            stacks.insert(Stack::TauriReact);
        }
        if lower.ends_with(".sql") || lower.contains("/migrat") || lower.starts_with("migrat") {
            stacks.insert(Stack::Postgres);
        }
        if name == "nginx.conf" || lower.contains("nginx") {
            stacks.insert(Stack::Nginx);
        }
        // Swift platform is not provable from paths: both stacks stay open
        // until a declaration narrows them.
        if name == "package.swift" || lower.ends_with(".swift") || lower.contains(".xcodeproj/") {
            stacks.insert(Stack::SwiftMacos);
            stacks.insert(Stack::SwiftIos);
        }
        if name == "androidmanifest.xml" {
            stacks.insert(Stack::KotlinAndroid);
        }
        if name == "package.json" {
            for dependency in &entry.dependencies {
                match dependency.as_str() {
                    "react-admin" => {
                        stacks.insert(Stack::ReactAdmin);
                    }
                    "@builder.io/qwik" | "@builder.io/qwik-city" => {
                        stacks.insert(Stack::QwikStorefront);
                    }
                    _ => {}
                }
            }
        }
    }
    stacks
}

fn cargo_features(text: &str) -> Option<(String, Vec<String>)> {
    let doc: toml::Value = toml::from_str(text).ok()?;
    let package = doc.get("package")?.get("name")?.as_str()?.to_owned();
    let mut features: Vec<String> = doc
        .get("features")
        .and_then(toml::Value::as_table)
        .map(|table| table.keys().cloned().collect())
        .unwrap_or_default();
    features.sort();
    Some((package, features))
}

const RUST_KINDS: [crate::native_providers::code::rust_targets::RustObligationKind; 5] = [
    crate::native_providers::code::rust_targets::RustObligationKind::Build,
    crate::native_providers::code::rust_targets::RustObligationKind::Lint,
    crate::native_providers::code::rust_targets::RustObligationKind::Test,
    crate::native_providers::code::rust_targets::RustObligationKind::Miri,
    crate::native_providers::code::rust_targets::RustObligationKind::UnsafeReview,
];

impl RuntimeDeclarations {
    /// Read declarations from the frozen inventory. `read` returns a file's
    /// frozen bytes (digest-verified by the caller); an unreadable declared
    /// file is a problem, never an absent declaration.
    pub fn from_inventory(
        inventory: &crate::inventory::InventoryEnvelope,
        mut read: impl FnMut(&str) -> Option<Vec<u8>>,
    ) -> Self {
        let mut out = Self {
            stacks: detect_stacks(inventory),
            ..Self::default()
        };
        let declared = |path: &str| inventory.entries.iter().any(|entry| entry.path == path);
        if declared(JOURNEY_DECLARATION_PATH) {
            out.journeys_declared = true;
            match read(JOURNEY_DECLARATION_PATH).filter(|b| b.len() <= MAX_DECLARATION_BYTES) {
                None => out
                    .problems
                    .push(format!("declaration-unreadable:{JOURNEY_DECLARATION_PATH}")),
                Some(bytes) => match serde_json::from_slice::<JourneyFile>(&bytes) {
                    Ok(file) => {
                        out.stacks.extend(file.stacks);
                        let mut seen = BTreeSet::new();
                        for journey in file.journeys {
                            match journey.validate() {
                                Err(error) => out.problems.push(format!(
                                    "journey-declaration-invalid:{}:{error}",
                                    journey.id
                                )),
                                Ok(()) if !seen.insert(journey.id.clone()) => out
                                    .problems
                                    .push(format!("journey-declaration-duplicate:{}", journey.id)),
                                Ok(()) => {
                                    out.stacks.insert(journey.stack);
                                    out.journeys.push(journey);
                                }
                            }
                        }
                    }
                    Err(error) => out
                        .problems
                        .push(format!("journey-declaration-unparsed:{error}")),
                },
            }
        }
        if declared(RUST_MATRIX_DECLARATION_PATH) {
            out.rust_matrix_declared = true;
            match read(RUST_MATRIX_DECLARATION_PATH).filter(|b| b.len() <= MAX_DECLARATION_BYTES) {
                None => out.problems.push(format!(
                    "declaration-unreadable:{RUST_MATRIX_DECLARATION_PATH}"
                )),
                Some(bytes) => match serde_json::from_slice(&bytes) {
                    Ok(matrix) => out.rust_matrix = Some(matrix),
                    Err(error) => out
                        .problems
                        .push(format!("rust-matrix-declaration-unparsed:{error}")),
                },
            }
        }
        let manifests: Vec<String> = inventory
            .entries
            .iter()
            .filter(|entry| entry.path.rsplit('/').next() == Some("Cargo.toml"))
            .map(|entry| entry.path.clone())
            .collect();
        for path in manifests {
            // A workspace-only manifest has no [package]; that is not a defect.
            if let Some((package, features)) = read(&path)
                .and_then(|bytes| String::from_utf8(bytes).ok())
                .and_then(|text| cargo_features(&text))
            {
                out.cargo_features.insert(package, features);
            }
        }
        out.problems.sort();
        out.problems.dedup();
        out
    }

    fn rows(&self) -> Vec<CoverageRow> {
        stack_inventory(&self.stacks, &self.journeys)
    }

    /// Explicit gaps, one family per applicable stack. Never empty for an
    /// applicable stack: a declared journey is still unmet until authenticated
    /// evidence is imported, and an undeclared category is a gap.
    pub fn gaps(&self) -> Vec<String> {
        let mut gaps: Vec<String> = inventory_gaps(&self.rows())
            .into_iter()
            .map(|row| format!("runtime-journey-gap:{row}"))
            .collect();
        for journey in &self.journeys {
            if self.stacks.contains(&journey.stack) {
                gaps.push(format!(
                    "runtime-journey-evidence-not-imported:{}:{}",
                    journey.stack.label(),
                    journey.id
                ));
            }
        }
        for problem in &self.problems {
            gaps.push(format!("runtime-declaration-problem:{problem}"));
        }
        if self.stacks.contains(&Stack::RustCore) {
            match &self.rust_matrix {
                None if !self.rust_matrix_declared => {
                    gaps.push("runtime-rust-target-matrix-undeclared:rust-core".into());
                }
                None => gaps.push("runtime-rust-target-matrix-invalid:rust-core".into()),
                Some(matrix) => {
                    let plan = crate::native_providers::code::rust_targets::plan_rust_obligations(
                        matrix,
                        &RUST_KINDS,
                    );
                    gaps.extend(
                        plan.gaps
                            .iter()
                            .map(|gap| format!("runtime-rust-target-plan:{gap}")),
                    );
                    for obligation in &plan.obligations {
                        gaps.push(format!("runtime-rust-obligation-unmet:{}", obligation.id));
                    }
                    for (package, features) in &self.cargo_features {
                        let selected: BTreeSet<String> = matrix
                            .entries
                            .iter()
                            .filter(|entry| &entry.package == package)
                            .flat_map(|entry| entry.features.explicit_features())
                            .collect();
                        let unselected: Vec<&str> = features
                            .iter()
                            .filter(|feature| {
                                !selected.contains(*feature) && !selected.contains("all-features")
                            })
                            .map(String::as_str)
                            .collect();
                        if !unselected.is_empty() {
                            gaps.push(format!(
                                "runtime-rust-features-unselected:{package}:{}",
                                unselected.join("+")
                            ));
                        }
                    }
                }
            }
        }
        gaps.sort();
        gaps.dedup();
        gaps
    }

    /// The gaps of [`Self::gaps`] that belong to one stack. Declaration
    /// problems are not stack-bound and belong to every stack.
    pub fn gaps_for_stack(&self, stack: Stack) -> Vec<String> {
        let label = stack.label();
        self.gaps()
            .into_iter()
            .filter(|gap| {
                if gap.starts_with("runtime-declaration-problem:") {
                    return true;
                }
                if gap.starts_with("runtime-rust-") {
                    return stack == Stack::RustCore;
                }
                gap.split(':').nth(1) == Some(label)
            })
            .collect()
    }

    /// Provider-result detail: declarations, per-stack coverage rows and every
    /// gap. `claims.journeysDischarged` is always false here.
    pub fn provider_report(&self) -> serde_json::Value {
        serde_json::json!({
            "kind": "runtime-obligation-declarations",
            "schemaVersion": RUNTIME_OBLIGATIONS_SCHEMA_VERSION,
            "declarationPaths": [JOURNEY_DECLARATION_PATH, RUST_MATRIX_DECLARATION_PATH],
            "journeysDeclared": self.journeys_declared,
            "journeyCount": self.journeys.len(),
            "rustMatrixDeclared": self.rust_matrix_declared,
            "stacks": self.stacks.iter().map(|s| s.label()).collect::<Vec<_>>(),
            "coverageRows": self.rows(),
            "gaps": self.gaps(),
            "claims": {"journeysDischarged": false, "evidenceImported": false},
        })
    }

    /// Obligation candidates to freeze into the assurance inventory. Gap rows
    /// still yield a candidate (`unmet`), so absence never disappears.
    pub fn obligation_candidates(
        &self,
        required_in: &[AuditProfile],
    ) -> Result<Vec<ObligationCandidate>, AuditError> {
        let candidate = |concern: String, evidence_kind: EvidenceKind| ObligationCandidate {
            concern,
            evidence_kind,
            required_in: required_in.to_vec(),
            provider_ids: Vec::new(),
            required_denominator_digest: None,
            proven_inapplicable_reason: None,
        };
        let mut out = journey_candidates(&self.journeys, required_in)?;
        let declared: BTreeSet<&str> = self.journeys.iter().map(|j| j.id.as_str()).collect();
        for row in self.rows() {
            if row
                .journey_id
                .as_deref()
                .is_some_and(|id| declared.contains(id))
            {
                continue;
            }
            out.push(candidate(
                format!(
                    "journey:{}:gap:{}:{}",
                    row.axis.label(),
                    row.stack.label(),
                    row.category
                ),
                row.axis.evidence_kind(),
            ));
        }
        if self.stacks.contains(&Stack::RustCore) {
            let plan = self.rust_matrix.as_ref().map(|matrix| {
                crate::native_providers::code::rust_targets::plan_rust_obligations(
                    matrix,
                    &RUST_KINDS,
                )
            });
            match plan {
                Some(plan) if !plan.obligations.is_empty() => {
                    for obligation in plan.obligations {
                        out.push(candidate(
                            format!("{}:{}", obligation.kind.concern(), obligation.id),
                            obligation.kind.evidence_kind(),
                        ));
                    }
                }
                _ => out.push(candidate(
                    "rust-target-matrix:undeclared".into(),
                    EvidenceKind::Build,
                )),
            }
        }
        Ok(out)
    }
}
