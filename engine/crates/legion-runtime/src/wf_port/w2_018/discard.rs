//! Port of `skills/designer/engine/scripts/live-discard-manual-edits.mjs`
//! (chunk w2_018).
//!
//! CLI helper: discard pending manual edits from the buffer without
//! applying. Reads `.impeccable/live/pending-manual-edits.json`, drops
//! entries, writes back. No source-file writes.

use super::buffer::Entry;
use serde_json::Value;
