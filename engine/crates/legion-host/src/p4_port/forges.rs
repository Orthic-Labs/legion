//! Forge CI adapters invoke a preinstalled native Legion command and only
//! translate each forge provider's job/artifact shape. Provisioning, policy,
//! routing, capability, workflow, receipt, and report semantics belong to
//! Legion core.

use serde_json::{json, Value};

pub fn mcp_install_config(command: Option<&str>, args: Option<&[&str]>) -> Value {
    let command = command.unwrap_or("legion");
    let args: Vec<&str> = args
        .map(|a| a.to_vec())
        .unwrap_or_else(|| vec!["serve", "--stdio"]);
    json!({
        "mcpServers": {
            "legion": { "command": command, "args": args }
        }
    })
}
