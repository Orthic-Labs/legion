//! Clearing the read-only attribute before a tree is removed.
//!
//! `rightkit_fs::remove_tree` refuses a read-only file on Windows and counts it
//! as retained: it does not clear the attribute. Git object files are read-only
//! on Windows and `copy_tree` keeps a source file's permission bits, so a tree
//! that was copied or cloned cannot be removed unless the attribute is cleared
//! first. Call [`clear_read_only`] before `remove_tree` on such a tree.

use std::io;
use std::path::Path;

/// Clears the read-only attribute of every regular file below `path` (and of
/// `path` itself when it is a file). Symbolic links and junctions are never
/// followed and never changed. A path that is already gone is success.
///
/// # Errors
/// The first directory that cannot be read or file whose attribute cannot be
/// changed.
#[cfg(windows)]
pub fn clear_read_only(path: &Path) -> io::Result<()> {
    let mut pending = vec![path.to_path_buf()];
    while let Some(current) = pending.pop() {
        let metadata = match std::fs::symlink_metadata(&current) {
            Ok(metadata) => metadata,
            Err(error) if error.kind() == io::ErrorKind::NotFound => continue,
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
                Err(error) if error.kind() == io::ErrorKind::NotFound => {}
                Err(error) => return Err(error),
            }
        }
    }
    Ok(())
}

/// Nothing to clear off Windows: a delete does not depend on a file's own mode.
///
/// # Errors
/// Never.
#[cfg(not(windows))]
pub fn clear_read_only(_path: &Path) -> io::Result<()> {
    Ok(())
}
