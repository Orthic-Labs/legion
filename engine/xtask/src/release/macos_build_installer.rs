//! Rust port of `scripts/release/macos/build-installer.mjs`: builds the
//! `.app`/DMG installer wrapper around a finalized portable macOS release,
//! codesigns and notarizes it via `codesign`/`hdiutil`/`xcrun` (kept as
//! subprocess calls — these are Apple platform tools, not `right-release`,
//! but still external to this crate).

use std::fs;
use std::path::{Path, PathBuf};

use serde::Serialize;
use serde_json::json;

use super::paths::{is_stable_semver, sha256_file, CommandOptions, CommandRunner, ReleaseResult};
use crate::process_boundary::command_diagnostic;

const EXECUTABLES: &[&str] = &["legion", "legion-hook"];
const APP_NAME: &str = "Legion Installer.app";
const APP_IDENTIFIER: &str = "com.orthiclabs.legion.installer";

fn fail(message: impl Into<String>) -> String {
    message.into()
}

fn safe_tree(root: &Path, dir: &Path) -> ReleaseResult<()> {
    for entry in fs::read_dir(dir).map_err(|e| fail(e.to_string()))? {
        let entry = entry.map_err(|e| fail(e.to_string()))?;
        let path = entry.path();
        let meta = fs::symlink_metadata(&path).map_err(|e| fail(e.to_string()))?;
        let rel = path
            .strip_prefix(root)
            .unwrap_or(&path)
            .display()
            .to_string();
        if meta.is_symlink() {
            return Err(fail(format!("portable release contains symlink: {rel}")));
        } else if meta.is_dir() {
            safe_tree(root, &path)?;
        } else if !meta.is_file() {
            return Err(fail(format!("portable release contains non-file: {rel}")));
        }
    }
    Ok(())
}

pub struct MacosCommand {
    pub file: &'static str,
    pub args: Vec<String>,
}

pub struct AppleSigningCredentials<'a> {
    pub developer_id: Option<&'a str>,
    pub api_key_path: Option<&'a str>,
    pub api_key: Option<&'a str>,
    pub api_issuer: Option<&'a str>,
}

fn invoke(runner: CommandRunner, command: &MacosCommand) -> ReleaseResult<()> {
    let options = CommandOptions::default();
    let result = runner(command.file, &command.args, &options);
    if result.error_message.is_some() || result.status != Some(0) {
        return Err(fail(format!(
            "{} failed: {}",
            command.file,
            command_diagnostic(&result)
        )));
    }
    Ok(())
}

fn copy_dir_recursive(from: &Path, to: &Path) -> ReleaseResult<()> {
    fs::create_dir_all(to).map_err(|e| fail(e.to_string()))?;
    for entry in fs::read_dir(from).map_err(|e| fail(e.to_string()))? {
        let entry = entry.map_err(|e| fail(e.to_string()))?;
        let target = to.join(entry.file_name());
        let meta = fs::symlink_metadata(entry.path()).map_err(|e| fail(e.to_string()))?;
        if meta.is_dir() {
            copy_dir_recursive(&entry.path(), &target)?;
        } else {
            fs::copy(entry.path(), &target).map_err(|e| fail(e.to_string()))?;
        }
    }
    Ok(())
}
