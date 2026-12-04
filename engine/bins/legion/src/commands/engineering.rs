//! Native engineering diagnostics. Assessment is separate from execution and authority.
use super::{CommandError, CommandResult};
use clap::{Args, Subcommand};
use legion_audit::quality_observation::{summarize_quality, QualityObservationInput};
use serde::de::DeserializeOwned;
use serde_json::{json, Value};
use sha2::{Digest, Sha256};
use std::{
    fs::File,
    io::Read,
    path::{Path, PathBuf},
};

pub(super) const MAX_INPUT_BYTES: u64 = 2 * 1024 * 1024;
const MAX_REPORT_BYTES: u64 = 8 * 1024 * 1024;

#[derive(Debug, Args)]
pub struct InputArgs {
    /// Versioned JSON evidence; input remains an imported assertion.
    #[arg(long)]
    pub input: PathBuf,
    /// Accepted for compatibility; these commands always emit JSON.
    #[arg(long)]
    pub json: bool,
}

#[derive(Debug, Args)]
pub struct QualityArgs {
    #[command(subcommand)]
    pub command: QualityCommand,
}
#[derive(Debug, Subcommand)]
pub enum QualityCommand {
    Summarize(QualitySummarizeArgs),
}
#[derive(Debug, Args)]
pub struct QualitySummarizeArgs {
    #[command(flatten)]
    pub input: InputArgs,
    /// Original provider report. Its actual bytes must match reportDigest.
    #[arg(long)]
    pub report: PathBuf,
}

pub(super) fn read_bounded(path: &Path, limit: u64) -> Result<Vec<u8>, CommandError> {
    let file = File::open(path).map_err(super::io_error)?;
    if !file.metadata().map_err(super::io_error)?.is_file() {
        return Err(CommandError::usage("input must be a regular file"));
    }
    let mut bytes = Vec::new();
    file.take(limit + 1)
        .read_to_end(&mut bytes)
        .map_err(super::io_error)?;
    if bytes.len() as u64 > limit {
        return Err(CommandError::usage(format!("input exceeds {limit} bytes")));
    }
    Ok(bytes)
}

pub(super) fn parse<T: DeserializeOwned>(bytes: &[u8]) -> Result<T, CommandError> {
    serde_json::from_slice(bytes)
        .map_err(|error| CommandError::usage(format!("invalid engineering input: {error}")))
}

pub(super) fn digest(bytes: &[u8]) -> String {
    hex::encode(Sha256::digest(bytes))
}

/// ADAPT can consume this evidence envelope without importing Legion internals.
/// Hashes bind bytes, not truth; they do not upgrade imported assertions to proof.
pub(super) fn imported(kind: &str, bytes: &[u8], assessment: Value) -> Value {
    json!({
        "schemaVersion": 1,
        "kind": kind,
        "provenance": {"origin": "imported", "inputDigest": digest(bytes), "authenticated": false},
        "effectAuthority": "none",
        "assessment": assessment
    })
}

pub fn quality(args: QualityArgs) -> CommandResult {
    let QualityCommand::Summarize(args) = args.command;
    let bytes = read_bounded(&args.input.input, MAX_INPUT_BYTES)?;
    let input: QualityObservationInput = parse(&bytes)?;
    let report = read_bounded(&args.report, MAX_REPORT_BYTES)?;
    if digest(&report) != input.report.report_digest {
        return Err(CommandError::integrity(
            "raw report bytes do not match reportDigest",
        ));
    }
    let summary =
        summarize_quality(&input).map_err(|error| CommandError::usage(error.to_string()))?;
    let mut value = imported("legion-quality-observation", &bytes, json!(summary));
    value["provenance"]["reportBytesMatched"] = json!(true);
    Ok(value)
}

/// Exit status reflects the diagnostic verdict, never authorization to act.
pub fn diagnostic_exit_code(value: &Value) -> Option<i32> {
    match value.get("kind")?.as_str()? {
        "legion-quality-observation" => Some(match value["assessment"]["state"].as_str()? {
            "measured" => 0,
            "policyAttention" => 1,
            _ => 2,
        }),
        _ => None,
    }
}
