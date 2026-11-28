//! The one way xtask clears a tree it built, copied or cloned.
//!
//! `rightkit_fs::remove_tree` refuses a read-only file on Windows and counts it
//! as retained: it does not clear the attribute. Git object files are read-only
//! on Windows and the copy keeps a source file's permission bits, so a copied or
//! cloned tree cannot be removed without clearing the attribute first.
//! `legion_readonly::clear_read_only` does that on Windows and does nothing elsewhere.

use std::path::Path;

use rightkit_fs::{remove_tree, RemoveOptions};

/// Removes `path` and everything below it; a path that is already gone is success.
/// On Windows a read-only file below it no longer blocks the delete. A child the
/// owner could not remove is an error, never a silent leftover.
pub(crate) fn clear_tree(path: &Path) -> Result<(), String> {
    // A failed clear does not skip the removal: the removal is attempted anyway and
    // both failures are reported.
    let cleared = legion_readonly::clear_read_only(path).map_err(|error| {
        format!(
            "cannot clear read-only attributes under {}: {error}",
            path.display()
        )
    });
    let removed = match remove_tree(path, &RemoveOptions::new()) {
        Ok(report) if report.retained == 0 => Ok(()),
        Ok(report) => Err(format!("{} entries could not be removed", report.retained)),
        Err(error) => Err(error.to_string()),
    };
    match (cleared, removed) {
        (Ok(()), Ok(())) => Ok(()),
        (Ok(()), Err(error)) | (Err(error), Ok(())) => Err(error),
        (Err(cleared), Err(removed)) => Err(format!("{cleared}; {removed}")),
    }
}
