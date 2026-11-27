//! Port of `src/lib/providers/executor/external-process.mjs`, re-exported by
//! `src/lib/providers/external-process.mjs` (this chunk's assigned file,
//! which is itself a pure re-export: `export { blocked, pickEnvironment,
//! runExternal } from './executor/external-process.mjs'`).
//!
//! Covers `pickEnvironment`, `blocked`, and `runExternal`'s allowlist /
//! shell-forbidden / digest-pinning guard clauses and its terminal status
//! machine. The full `runExternal` also threads an `artifactStore`,
//! `processTree` and `networkSandbox` capability host that this crate has no
//! native equivalent for yet (see module gap note on [`RunExternalHost`]),
//! so completeness there is `false` unless a caller supplies those receipts.

use std::collections::BTreeMap;
use std::path::Path;
use std::time::{Duration, Instant};

use serde::{Deserialize, Serialize};
use sha2::{Digest, Sha256};

use super::tool_identity::{ToolQualification, ToolStatus};

fn sha256_digest(bytes: &[u8]) -> String {
    format!("sha256:{}", hex::encode(Sha256::digest(bytes)))
}

#[derive(Debug, Clone, Serialize, Deserialize, PartialEq, Eq)]
pub struct CommandSpec {
    pub executable: String,
    #[serde(default)]
    pub args: Vec<String>,
    pub cwd: Option<String>,
}

#[derive(Debug, Clone, Serialize, Deserialize, PartialEq, Eq)]
pub struct RawArtifact {
    pub path: String,
    pub digest: String,
    pub bytes: usize,
    pub immutable: bool,
}

fn raw_artifact(provider: &str, stream: &str, bytes: &[u8], immutable: bool) -> RawArtifact {
    RawArtifact {
        path: format!("raw/{provider}.{stream}"),
        digest: sha256_digest(bytes),
        bytes: bytes.len(),
        immutable,
    }
}

/// Mirrors the JS `providerResult(provider, status, complete, coverageGaps)`
/// helper's shape closely enough for the execution-result envelope below.
#[derive(Debug, Clone, Serialize, Deserialize, PartialEq, Eq)]
pub struct ProviderResultEnvelope {
    pub schema_version: u32,
    pub provider: String,
    pub status: String,
    pub complete: bool,
    pub coverage_gaps: Vec<CoverageGap>,
}

#[derive(Debug, Clone, Serialize, Deserialize, PartialEq, Eq)]
pub struct CoverageGap {
    pub kind: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub reason: Option<String>,
}

fn provider_result(
    provider: &str,
    status: &str,
    complete: bool,
    coverage_gaps: Vec<CoverageGap>,
) -> ProviderResultEnvelope {
    ProviderResultEnvelope {
        schema_version: 1,
        provider: provider.to_string(),
        status: status.to_string(),
        complete,
        coverage_gaps,
    }
}

/// Mirrors the JS `legion-execution-result` envelope returned by `blocked`
/// and `runExternal`.
#[derive(Debug, Clone, Serialize, Deserialize, PartialEq, Eq)]
pub struct ExecutionResult {
    pub schema_version: u32,
    pub kind: String,
    pub provider: Option<String>,
    pub complete: bool,
    pub command: CommandSpec,
    pub started_at: i64,
    pub completed_at: i64,
    pub duration_ms: i64,
    pub spawn_status: String,
    pub exit_code: Option<i32>,
    pub signal: Option<String>,
    pub timed_out: bool,
    pub stdout_artifact: RawArtifact,
    pub stderr_artifact: RawArtifact,
    pub environment_keys: Vec<String>,
    pub tool: Option<ToolQualification>,
    pub provider_result: ProviderResultEnvelope,
}

/// Faithful port of `blocked(spec, reason, state='blocked')`.
pub fn blocked(spec: &RunExternalSpec, reason: &str, state: &str) -> ExecutionResult {
    let provider = spec
        .provider
        .clone()
        .unwrap_or_else(|| "process".to_string());
    let empty = raw_artifact(&provider, "stdout", &[], false);
    let empty_err = raw_artifact(&provider, "stderr", &[], false);
    ExecutionResult {
        schema_version: 1,
        kind: "legion-execution-result".to_string(),
        provider: spec.provider.clone(),
        complete: false,
        command: CommandSpec {
            executable: spec.executable.clone(),
            args: spec.args.clone(),
            cwd: spec.cwd.clone(),
        },
        started_at: 0,
        completed_at: 0,
        duration_ms: 0,
        spawn_status: state.to_string(),
        exit_code: None,
        signal: None,
        timed_out: state == "timeout",
        stdout_artifact: empty,
        stderr_artifact: empty_err,
        environment_keys: spec.environment_keys.clone(),
        tool: None,
        provider_result: provider_result(
            &provider,
            if state == "blocked" {
                "blocked"
            } else {
                "unproven"
            },
            false,
            vec![CoverageGap {
                kind: state.to_string(),
                reason: Some(reason.to_string()),
            }],
        ),
    }
}

const DEFAULT_ALLOWED: &[&str] = &[
    "node",
    "git",
    "tsc",
    "eslint",
    "python3",
    "python",
    "ruff",
    "cargo",
    "go",
    "dotnet",
    "opengrep",
    "ast-grep",
    "sg",
    "osv-scanner",
    "gitleaks",
    "syft",
    "trivy",
    "swift",
    "clang",
    "gcc",
    "cmake",
    "mvn",
    "gradle",
    "php",
    "composer",
    "ruby",
    "bundle",
];

fn bounded_probe_timeout(value: Option<u64>) -> u64 {
    value.map(|timeout| timeout.clamp(1, 5000)).unwrap_or(5000)
}

/// Host capabilities `runExternal` threads through. Unset fields degrade the
/// receipt the same way an absent JS host object property does (`gaps`
/// accumulate `immutable-raw-output-unavailable` /
/// `process-tree-hard-kill-unavailable`, `complete` stays `false`), rather
/// than being treated as an error.
///
/// GAP: the JS `host.artifactStore.writeBytes` and `host.processTree`
/// capabilities are asynchronous, caller-supplied receipt producers with no
/// existing native equivalent in this crate; only their *absence* behaviour
/// (unsealed output/process-tree gaps) is ported here.
#[derive(Debug, Clone, Default)]
pub struct RunExternalHost {
    pub allowed_executables: Option<Vec<String>>,
    pub env: BTreeMap<String, String>,
    pub network_sandbox_active: bool,
    pub network_sandbox_receipt: bool,
    pub outputs_sealed: bool,
    pub process_tree_sealed: bool,
}

#[derive(Debug, Clone, Default)]
pub struct RunExternalSpec {
    pub provider: Option<String>,
    pub executable: String,
    pub executable_digest: Option<String>,
    pub args: Vec<String>,
    pub cwd: Option<String>,
    pub timeout_ms: Option<u64>,
    pub max_output_bytes: Option<usize>,
    pub environment_keys: Vec<String>,
    pub project_execution: bool,
    pub shell: bool,
    pub version_args: Option<Vec<String>>,
    pub version_timeout_ms: Option<u64>,
}
