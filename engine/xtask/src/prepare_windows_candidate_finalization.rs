use std::fs;
use std::path::{Path, PathBuf};

use rightkit_fs::{copy_tree, remove_tree, CopyOptions, RemoveOptions};
use serde_json::{json, Value};
use sha2::{Digest, Sha256};

use crate::prepare_unsigned_candidate::{self, CheckArgs};

fn sha256_file(path: &Path) -> Result<String, String> {
    let bytes = fs::read(path).map_err(|e| e.to_string())?;
    let mut hasher = Sha256::new();
    hasher.update(&bytes);
    Ok(hex::encode(hasher.finalize()))
}

/// `path.resolve()`: relative paths resolve against the working directory.
fn normalize_lexical(path: &Path) -> PathBuf {
    let absolute = if path.is_absolute() {
        path.to_path_buf()
    } else {
        std::env::current_dir().unwrap_or_default().join(path)
    };
    let mut out = PathBuf::new();
    for component in absolute.components() {
        use std::path::Component::*;
        match component {
            ParentDir => {
                out.pop();
            }
            CurDir => {}
            other => out.push(other.as_os_str()),
        }
    }
    out
}

fn assert_owned_output(path: &Path, repository_root: &Path) -> Result<PathBuf, String> {
    let root = normalize_lexical(&repository_root.join("dist/native"));
    let value = normalize_lexical(path);
    if !value.starts_with(&root) || value == root {
        return Err(format!(
            "candidate extraction output must be below {}",
            root.display()
        ));
    }
    Ok(value)
}

fn find_release_root(extracted: &Path) -> Result<PathBuf, String> {
    let mut candidates = vec![extracted.to_path_buf()];
    for entry in fs::read_dir(extracted).map_err(|e| e.to_string())? {
        let entry = entry.map_err(|e| e.to_string())?;
        if fs::symlink_metadata(entry.path())
            .map(|m| m.is_dir())
            .unwrap_or(false)
        {
            candidates.push(entry.path());
        }
    }
    let matches: Vec<_> = candidates
        .into_iter()
        .filter(|p| p.join("bin/legion.exe").exists())
        .collect();
    if matches.len() != 1 {
        return Err("candidate archive must contain exactly one Legion release root".to_string());
    }
    matches
        .into_iter()
        .next()
        .ok_or_else(|| "candidate archive must contain exactly one Legion release root".to_string())
}

fn copy_dir_recursive(src: &Path, dst: &Path) -> std::io::Result<()> {
    fs::create_dir_all(dst)?;
    for entry in fs::read_dir(src)? {
        let entry = entry?;
        let target = dst.join(entry.file_name());
        let meta = fs::symlink_metadata(entry.path())?;
        if meta.is_dir() {
            copy_dir_recursive(&entry.path(), &target)?;
        } else {
            copy_tree(&entry.path(), &target, CopyOptions::new(false, false))?;
        }
    }
    Ok(())
}

/// Removes `path` and everything below it; a path that is already gone is success.
/// A child the owner could not remove is an error, never a silent leftover.
fn clear_tree(path: &Path) -> Result<(), String> {
    let report = remove_tree(path, &RemoveOptions::new()).map_err(|e| e.to_string())?;
    if report.retained == 0 {
        Ok(())
    } else {
        Err(format!("{} entries could not be removed", report.retained))
    }
}

pub struct PrepareArgs {
    pub candidate_root: Option<PathBuf>,
    pub output_root: Option<PathBuf>,
    pub architecture: Option<String>,
    pub source_revision: Option<String>,
    pub version: Option<String>,
    pub receipt_path: Option<PathBuf>,
}

pub fn prepare_windows_candidate_finalization(
    repository_root: &Path,
    args: PrepareArgs,
) -> Result<Value, String> {
    let candidate_root = args
        .candidate_root
        .ok_or("LEGION_UNSIGNED_CANDIDATE_ROOT or --candidate is required")?;
    let output_root = args.output_root.ok_or("--output is required")?;
    let output = assert_owned_output(&output_root, repository_root)?;
    let checked = prepare_unsigned_candidate::check_unsigned_candidate(
        repository_root,
        CheckArgs {
            output_root: Some(candidate_root),
            platform: Some("windows".to_string()),
            architecture: args.architecture.clone(),
            source_revision: args.source_revision.clone(),
            version: args.version.clone(),
        },
    )?;
    let archive = PathBuf::from(
        checked
            .get("archive")
            .and_then(|v| v.as_str())
            .unwrap_or_default(),
    );

    let pid = std::process::id();
    let staging = PathBuf::from(format!("{}.candidate-extract-{pid}", output.display()));
    for stale in [&staging, &output] {
        clear_tree(stale).map_err(|error| format!("cannot clear {}: {error}", stale.display()))?;
    }
    fs::create_dir_all(&staging).map_err(|e| e.to_string())?;

    let result: Result<(), String> = (|| {
        let command = rightkit_child_process::command_std("powershell.exe")
            .args([
                "-NoLogo",
                "-NoProfile",
                "-NonInteractive",
                "-Command",
                "Expand-Archive -LiteralPath $env:LEGION_CANDIDATE_ARCHIVE -DestinationPath $env:LEGION_CANDIDATE_STAGING -Force",
            ])
            .current_dir(repository_root)
            .env("LEGION_CANDIDATE_ARCHIVE", &archive)
            .env("LEGION_CANDIDATE_STAGING", &staging)
            .output()
            .map_err(|e| e.to_string())?;
        if !command.status.success() {
            let msg = if !command.stderr.is_empty() {
                command.stderr
            } else {
                command.stdout
            };
            return Err(format!(
                "candidate extraction failed: {}",
                String::from_utf8_lossy(&msg).trim()
            ));
        }
        let release_root = find_release_root(&staging)?;
        if output.exists() {
            return Err(format!(
                "candidate extraction output already exists: {}",
                output.display()
            ));
        }
        copy_dir_recursive(&release_root, &output).map_err(|e| e.to_string())?;
        Ok(())
    })();
    let staging_cleanup = clear_tree(&staging);
    if let (Err(cleanup), Err(_)) = (&staging_cleanup, &result) {
        eprintln!("cannot remove {}: {cleanup}", staging.display());
    }
    result?;
    staging_cleanup.map_err(|error| format!("cannot remove {}: {error}", staging.display()))?;

    let files: Result<Vec<Value>, String> = ["legion.exe", "legion-hook.exe"]
        .iter()
        .map(|name| {
            let path = output.join("bin").join(name);
            let meta = fs::metadata(&path).map_err(|_| format!("candidate executable missing: {name}"))?;
            if !meta.is_file() {
                return Err(format!("candidate executable missing: {name}"));
            }
            Ok(json!({ "file": format!("bin/{name}"), "sha256": sha256_file(&path)?, "sizeBytes": meta.len() }))
        })
        .collect();
    let files = files?;

    let mut receipt = json!({
        "schema": 1,
        "kind": "legion-windows-candidate-input",
        "status": "verified",
        "candidateArchive": checked.get("archive"),
        "candidateArchiveSha256": checked.get("archiveSha256"),
        "sourceRevision": checked.get("sourceRevision"),
        "version": checked.get("version"),
        "architecture": checked.get("architecture"),
        "output": output.display().to_string(),
        "files": files,
    });
    if let Some(receipt_path) = &args.receipt_path {
        if let Some(parent) = receipt_path.parent() {
            fs::create_dir_all(parent).map_err(|e| e.to_string())?;
        }
        fs::write(receipt_path, format!("{receipt:#}\n")).map_err(|e| e.to_string())?;
    }
    receipt["receipt"] = match &args.receipt_path {
        Some(p) => Value::String(p.display().to_string()),
        None => Value::Null,
    };
    Ok(receipt)
}

// No injection seam
// is needed here: unlike the macOS test, the JS test does not mock
// `createArchive`/`commandRunner` either — both `prepareUnsignedCandidate`
// and `prepareWindowsCandidateFinalization` run for real (real zip creation,
// real `Expand-Archive`), so this only compiles and runs on Windows, same as
// the JS test only ran there.
