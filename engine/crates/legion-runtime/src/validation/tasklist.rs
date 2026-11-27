use serde::{Deserialize, Serialize};
use std::collections::BTreeSet;

use super::{goalroute::GoalRoute, Diagnostic, ValidationReport};

#[derive(Clone, Debug, Eq, PartialEq, Serialize, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct Task {
    pub number: u32,
    pub route_step: String,
    pub action: String,
    #[serde(default)]
    pub depends_on: Vec<String>,
    pub advances_state_b: String,
    pub status: String,
    pub done_check: String,
    pub expected_result: String,
    pub evidence_path: String,
}
