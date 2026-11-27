//! The one way xtask clears a tree it built, copied or cloned.
//!
//! `rightkit_fs::remove_tree` refuses a read-only file on Windows and counts it
//! as retained: it does not clear the attribute. Git object files are read-only
//! on Windows and the copy keeps a source file's permission bits, so a copied or
//! cloned tree cannot be removed without clearing the attribute first.
//! [`clear_read_only`] does that on Windows and does nothing elsewhere.

use std::path::Path;

use rightkit_fs::{remove_tree, RemoveOptions};

/// Removes `path` and everything below it; a path that is already gone is success.
/// On Windows a read-only file below it no longer blocks the delete. A child the
/// owner could not remove is an error, never a silent leftover.
pub(crate) fn clear_tree(path: &Path) -> Result<(), String> {
    clear_read_only(path).map_err(|error| {
        format!(
            "cannot clear read-only attributes under {}: {error}",
            path.display()
        )
    })?;
    let report = remove_tree(path, &RemoveOptions::new()).map_err(|e| e.to_string())?;
    if report.retained == 0 {
        Ok(())
    } else {
        Err(format!("{} entries could not be removed", report.retained))
    }
}

/// Clears the read-only attribute of every regular file below `path` (and of
/// `path` itself when it is a file). Symbolic links and junctions are never
/// followed and never changed. A path that is already gone is success.
#[cfg(windows)]
pub(crate) fn clear_read_only(path: &Path) -> std::io::Result<()> {
    use std::io::ErrorKind;

    let mut pending = vec![path.to_path_buf()];
    while let Some(current) = pending.pop() {
        let metadata = match std::fs::symlink_metadata(&current) {
            Ok(metadata) => metadata,
            Err(error) if error.kind() == ErrorKind::NotFound => continue,
            Err(error) => return Err(error),
        };
        let kind = metadata.file_type();
        if kind.is_symlink() {
            continue;
        }
        if kind.is_dir() {
            for entry in std::fs::read_dir(&current)? {
                pending.push(entry?.path());
            }
        } else if metadata.permissions().readonly() {
            // Windows only: the attribute is a flag here, not a Unix mode, so
            // clearing it does not make the file world-writable.
            let writable = false;
            let mut permissions = metadata.permissions();
            permissions.set_readonly(writable);
            match std::fs::set_permissions(&current, permissions) {
                Ok(()) => {}
                Err(error) if error.kind() == ErrorKind::NotFound => {}
                Err(error) => return Err(error),
            }
        }
    }
    Ok(())
}

/// Nothing to clear off Windows: a delete does not depend on a file's own mode.
#[cfg(not(windows))]
pub(crate) fn clear_read_only(_path: &Path) -> std::io::Result<()> {
    Ok(())
}
