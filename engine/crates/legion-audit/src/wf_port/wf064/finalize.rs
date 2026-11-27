//! Port of `tools/audit/audit-finalize.mjs`.
//!
//! Scope note: the CLI `main()` (arg parsing, file I/O, SARIF write via
//! `scripts/report-to-sarif.mjs`) is not ported — it is process/IO glue, not
//! the audited business logic. `finalizeAudit` and every helper it calls are
//! ported faithfully below against `serde_json::Value`, matching the open
//! `facts`/`candidates`/`adjudication` object shapes the JS source consumes.

use serde_json::{json, Map, Value};
use std::collections::BTreeSet;
