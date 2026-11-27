//! Port of `skills/designer/engine/scripts/live-discard-manual-edits.mjs`
//! (chunk w2_018).
//!
//! CLI helper: discard pending manual edits from the buffer without
//! applying. Reads `.impeccable/live/pending-manual-edits.json`, drops
//! entries, writes back. No source-file writes.

use super::buffer::{self, Entry};
use serde_json::Value;
use std::io;
use std::path::Path;

fn entry_to_value(entry: &Entry) -> Value {
    let mut obj = entry.raw.clone();
    obj.insert("ops".to_string(), Value::Array(entry.ops.clone()));
    Value::Object(obj)
}
