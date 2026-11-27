//! Typed host-side seam for native reasoning providers.
//!
//! The host owns the concrete reviewer transport, credential scope, fresh
//! context, and receipt signer.  This adapter deliberately exposes only a
//! versioned data envelope to the audit composition; it never accepts a shell
//! command, executable path, or model-supplied authority claim.

#![forbid(unsafe_code)]

use serde::{Deserialize, Serialize};
use serde_json::Value;

pub const REQUEST_KIND: &str = "legion-reasoning-invocation";
pub const RESPONSE_SCHEMA_VERSION: u32 = 1;
pub const RESPONSE_KIND: &str = "legion-reasoning-host-response";

#[derive(Clone, Debug, Eq, PartialEq, Serialize, Deserialize)]
#[serde(rename_all = "camelCase", deny_unknown_fields)]
pub struct ReasoningHostResponse {
    pub schema_version: u32,
    pub kind: String,
    pub result: Value,
    pub receipt: Value,
}

impl ReasoningHostResponse {
    pub fn validate(&self) -> Result<(), HostReasoningError> {
        if self.schema_version != RESPONSE_SCHEMA_VERSION
            || self.kind != RESPONSE_KIND
            || !self.result.is_object()
            || !self.receipt.is_object()
        {
            return Err(HostReasoningError::Invalid(
                "malformed reasoning host response".into(),
            ));
        }
        Ok(())
    }
}

#[derive(Clone, Debug, Eq, PartialEq)]
pub enum HostReasoningError {
    Unavailable,
    Degraded(String),
    Invalid(String),
    Invocation(String),
}

impl std::fmt::Display for HostReasoningError {
    fn fmt(&self, formatter: &mut std::fmt::Formatter<'_>) -> std::fmt::Result {
        match self {
            Self::Unavailable => formatter.write_str("reasoning host unavailable"),
            Self::Degraded(reason) => write!(formatter, "reasoning host degraded: {reason}"),
            Self::Invalid(reason) => write!(formatter, "invalid reasoning host exchange: {reason}"),
            Self::Invocation(reason) => {
                write!(formatter, "reasoning host invocation failed: {reason}")
            }
        }
    }
}

impl std::error::Error for HostReasoningError {}
