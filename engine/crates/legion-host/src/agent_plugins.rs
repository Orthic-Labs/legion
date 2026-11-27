//! External qualification evidence for the portable Agent Plugins package.
//! Portable-core assembly and containment are owned by pinned RightAX tooling;
//! this crate only classifies supplied evidence and never manufactures it.

use serde::{Deserialize, Serialize};

pub const RIGHTKIT_AX_VERSION: &str = "0.2.1";
pub const RIGHTKIT_AX_SOURCE_COMMIT: &str = "4c1a414269d8ffdb95b4b1e685440bd34784b41b";

#[derive(Clone, Copy, Debug, Eq, PartialEq, Serialize, Deserialize)]
#[serde(rename_all = "SCREAMING_SNAKE_CASE")]
pub enum ExternalQualificationStatus {
    Pass,
    ExternalQualificationBlocked,
}

#[derive(Clone, Debug, Eq, PartialEq, Serialize, Deserialize)]
#[serde(rename_all = "camelCase", deny_unknown_fields)]
pub struct ExternalQualification {
    pub status: ExternalQualificationStatus,
    pub missing_prerequisites: Vec<String>,
}

fn non_empty_evidence(value: Option<&str>) -> bool {
    value.is_some_and(|value| !value.trim().is_empty())
}
