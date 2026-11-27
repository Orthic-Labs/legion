//! Port of src/lib/coverage/index.mjs.
//!
//! `validateCoverageEvidence` is pure and ported directly. `validateCoverageRegistry`
//! in JS reads corpus/artifact/qualification files off disk (`corpusDigest`,
//! `readFileSync`) and a provider registry; those reads are injected here via
//! `CoverageIo` so the tier-ordering and cross-record rules are testable
//! without a real repository tree. `accountCoverage` is pure and ported
//! directly.

use serde_json::{Map, Value};

pub const TIERS: [&str; 7] = [
    "inventory",
    "parser",
    "native",
    "cross-file",
    "measured-pack",
    "runtime",
    "remediation",
];

#[derive(Debug, Clone, PartialEq, Eq)]
pub struct CoverageError(pub String);
impl std::fmt::Display for CoverageError {
    fn fmt(&self, f: &mut std::fmt::Formatter<'_>) -> std::fmt::Result {
        write!(f, "{}", self.0)
    }
}
impl std::error::Error for CoverageError {}

fn is_sha256(value: &str) -> bool {
    value
        .strip_prefix("sha256:")
        .is_some_and(|hex| hex.len() == 64 && hex.chars().all(|c| c.is_ascii_hexdigit()))
}

fn tiers_monotone(tiers: &Map<String, Value>) -> bool {
    let get = |k: &str| tiers.get(k).and_then(Value::as_i64).unwrap_or(i64::MIN);
    get("parser") <= get("inventory")
        && get("native") <= get("parser")
        && get("cross-file") <= get("native")
        && get("runtime") <= get("measured-pack")
        && get("remediation") <= get("runtime")
}
