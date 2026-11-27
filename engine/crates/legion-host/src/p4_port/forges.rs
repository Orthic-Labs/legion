//! Port of `src/integrations/forges.mjs`, `src/integrations/{azure-devops,bitbucket,gitlab}/index.mjs`,
//! `src/integrations/github-action/index.mjs`, and `src/integrations/mcp/install.mjs`.
//!
//! Forge CI adapters invoke a preinstalled native Legion command and only
//! translate each forge provider's job/artifact shape. Provisioning, policy,
//! routing, capability, workflow, receipt, and report semantics belong to
//! Legion core.

use serde::Serialize;
use serde_json::{json, Value};

/// Mirrors `mcpInstallConfig({ command, args })` from
/// `src/integrations/mcp/install.mjs`.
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
