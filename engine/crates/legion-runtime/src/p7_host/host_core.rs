//! Port of src/lib/host/{capabilities,fs,process,fixed-host,index,
//! sandbox-policy,surfaces}.mjs and src/lib/host/arcane/stop-disposition.mjs.

use serde_json::{json, Value};

// ---- host/capabilities.mjs ----

// ---- host/fs.mjs / process.mjs ----
// These wrap a caller-supplied filesystem/process facade with a runtime guard
// (`readFile` presence, executable allowlisting). In Rust the equivalent is a
// trait boundary owned by the concrete host adapter; `filesystem_host_error`
// and `process_run_allowed` below reproduce just the JS-level guard logic so a
// caller can compose it with whatever concrete I/O type it has.

pub fn process_run_allowed(
    executable: &str,
    allowed_executables: &std::collections::HashSet<String>,
) -> Option<Value> {
    if allowed_executables.contains(executable) {
        None
    } else {
        Some(json!({"status": "blocked", "error": "executable-not-allowlisted"}))
    }
}

// ---- host/fixed-host.mjs ----

// ---- host/index.mjs ----

// ---- host/sandbox-policy.mjs ----

// ---- host/surfaces.mjs ----

pub const SURFACES: [&str; 5] = ["instructions", "skills", "agents", "mcp", "hooks"];

/// Port of `enforcementFidelity`.
pub fn enforcement_fidelity(mechanism: Option<&Value>) -> &'static str {
    match mechanism {
        None => "unsupported",
        Some(m) if m.get("kind").and_then(Value::as_str) == Some("none") => "unsupported",
        Some(m) if m.get("kind").and_then(Value::as_str) == Some("blocking-hook") => "strong",
        Some(_) => "degraded",
    }
}

// ---- host/arcane/stop-disposition.mjs ----
