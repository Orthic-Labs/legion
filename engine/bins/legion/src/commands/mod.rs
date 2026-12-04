pub mod apple;
pub mod audit;
pub mod audit_assurance;
pub mod audit_runtime;
pub mod comments;
pub mod coverage;
pub mod engineering;
pub mod explain;
pub mod fix;
pub mod keys;
pub mod languages;
pub mod providers;
pub mod report;
pub mod research;
pub mod rules;
pub mod setup;
pub mod topology;
pub mod verify;
use serde_json::Value;
use std::{path::Path, sync::Arc};
pub type CommandResult = Result<Value, CommandError>;

pub fn native_application_for(
    repository_id: &str,
) -> Result<Arc<legion_application::NativeApplication>, CommandError> {
    Err(CommandError::incomplete(format!(
        "native application config is required for repository {repository_id}"
    )))
}
/// The host-injected audit plan signing key, from `AUDIT_PLAN_SIGNING_KEY`
/// when set and non-empty. A value that is not valid UTF-8 is refused rather
/// than treated as absent or converted lossily.
pub fn injected_audit_signing_key() -> Result<Option<Vec<u8>>, CommandError> {
    let key = legion_env::plan_signing_key_checked()
        .map_err(|error| CommandError::incomplete(error.to_string()))?;
    Ok(key.map(|key| key.expose().as_bytes().to_vec()))
}

pub fn audit_signing_key() -> Result<Vec<u8>, CommandError> {
    injected_audit_signing_key()?.ok_or_else(|| {
        CommandError::incomplete("native audit requires host-injected AUDIT_PLAN_SIGNING_KEY")
    })
}
/// Legion's sole inventory source: a read-only local filesystem walk. Legion
/// (Rust) has no dependency on an external context engine — there is no
/// packet to consume, so there is no degraded/fallback path to report on.
pub fn audit_inventory_source(
    root: &Path,
) -> Result<Arc<legion_audit::FilesystemInventorySource>, CommandError> {
    legion_audit::FilesystemInventorySource::new(root)
        .map(Arc::new)
        .map_err(|error| CommandError::incomplete(error.to_string()))
}
/// `audit_inventory_source` narrowed to `only_paths` (diff-scoped audits);
/// `None` is the whole-repository inventory.
pub fn audit_inventory_source_scoped(
    root: &Path,
    only_paths: Option<&std::collections::BTreeSet<String>>,
) -> Result<Arc<legion_audit::FilesystemInventorySource>, CommandError> {
    legion_audit::FilesystemInventorySource::new(root)
        .map(|source| Arc::new(source.with_only_paths(only_paths.cloned())))
        .map_err(|error| CommandError::incomplete(error.to_string()))
}
#[derive(Debug)]
pub struct CommandError {
    pub code: i32,
    pub message: String,
}
impl CommandError {
    pub fn usage(message: impl Into<String>) -> Self {
        Self {
            code: 4,
            message: message.into(),
        }
    }
    pub fn incomplete(message: impl Into<String>) -> Self {
        Self {
            code: 2,
            message: message.into(),
        }
    }
    pub fn internal(message: impl Into<String>) -> Self {
        Self {
            code: 3,
            message: message.into(),
        }
    }
    pub fn cancelled() -> Self {
        Self {
            code: 2,
            message: "CANCELLED: task cancelled by Ctrl-C".into(),
        }
    }
    pub fn integrity(message: impl Into<String>) -> Self {
        Self {
            code: 5,
            message: message.into(),
        }
    }
    pub fn policy(message: impl Into<String>) -> Self {
        Self {
            code: 1,
            message: message.into(),
        }
    }
}
pub fn io_error(error: impl std::fmt::Display) -> CommandError {
    CommandError::internal(error.to_string())
}
