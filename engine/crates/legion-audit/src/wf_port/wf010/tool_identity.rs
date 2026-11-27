//! Port of `src/lib/providers/executor/tool-identity.mjs` (`qualifyTool`).
//!
//! Spawns `executable` with `version_args` (default `["--version"]`) and
//! reports one of four statuses, exactly mirroring the JS state machine:
//! - `missing-executable`: `spawn` itself threw synchronously (JS `catch`
//!   around `spawn(...)`), or the child emitted an `ENOENT` `error` event.
//! - `probe-error`: the child emitted a non-ENOENT `error` event, or closed
//!   with a non-zero exit code.
//! - `timeout`: the probe was killed after `timeout_ms` (default 5000).
//! - `available`: the child closed with exit code 0.
//!
//! `version` is the first line of combined stdout+stderr, trimmed, only when
//! `available`. `executable_digest` is `sha256:<hex>` of the executable's
//! bytes only when `executable` is an absolute path that exists on disk,
//! matching JS `isAbsolute(executable) && existsSync(executable)`.

use std::path::Path;
use std::process::Stdio;
use std::time::Duration;

use serde::{Deserialize, Serialize};
use sha2::{Digest, Sha256};
use tokio::io::AsyncReadExt;
use tokio::process::Command;
use tokio::time::timeout;

fn sha256_digest(bytes: &[u8]) -> String {
    format!("sha256:{}", hex::encode(Sha256::digest(bytes)))
}

/// Mirrors the JS `probe` object: `{command, outputDigest, exitCode?, signal?}`.
#[derive(Debug, Clone, Serialize, Deserialize, PartialEq, Eq)]
pub struct Probe {
    pub command: Vec<String>,
    pub output_digest: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub exit_code: Option<i32>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub signal: Option<String>,
}

#[derive(Debug, Clone, Serialize, Deserialize, PartialEq, Eq)]
#[serde(rename_all = "kebab-case")]
pub enum ToolStatus {
    MissingExecutable,
    ProbeError,
    Timeout,
    Available,
}

/// Mirrors the JS resolved value of `qualifyTool`.
#[derive(Debug, Clone, Serialize, Deserialize, PartialEq, Eq)]
pub struct ToolQualification {
    pub status: ToolStatus,
    pub name: String,
    pub version: Option<String>,
    pub probe: Probe,
    pub executable_digest: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub error: Option<String>,
}
