//! Port of src/lib/pr/scope.mjs.

use super::sha256_prefixed;
use serde_json::{json, Value};

pub fn changed_files(
    merge_base: &str,
    committed: &[String],
    uncommitted: &[String],
    untracked: &[String],
) -> Value {
    let mut committed = committed.to_vec();
    committed.sort();
    let mut uncommitted = uncommitted.to_vec();
    uncommitted.sort();
    let mut untracked = untracked.to_vec();
    untracked.sort();
    json!({
        "mergeBase": merge_base,
        "committed": committed,
        "uncommitted": uncommitted,
        "untracked": untracked,
    })
}
