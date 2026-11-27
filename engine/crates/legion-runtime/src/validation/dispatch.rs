use serde::{Deserialize, Serialize};
use std::collections::BTreeSet;

use super::Diagnostic;

#[derive(Clone, Debug, Eq, PartialEq, Serialize, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct Recovery {
    pub max_retries: u8,
    pub stop_conditions: Vec<String>,
    pub return_fields: Vec<String>,
}
