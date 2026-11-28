//! The one way xtask clears a tree it built, copied or cloned.
//!
//! The work is `legion_readonly::remove_tree`, which clears Windows read-only
//! attributes and then removes the tree; this only turns its error into the text
//! xtask reports.

use std::path::Path;

/// Removes `path` and everything below it; a path that is already gone is success.
/// A child that could not be removed is an error, never a silent leftover.
pub(crate) fn clear_tree(path: &Path) -> Result<(), String> {
    legion_readonly::remove_tree(path).map_err(|error| error.to_string())
}
