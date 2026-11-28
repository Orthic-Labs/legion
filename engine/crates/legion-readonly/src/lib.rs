//! Clearing the read-only attribute before a tree is removed.
//!
//! This crate is the one owner of `Permissions::set_readonly(false)`. Clippy's
//! `permissions_set_readonly_false` flags that call because on Unix it makes a
//! file world-writable. On Windows the same call only clears a flag, and that is
//! the only place this crate calls it. The lint is allowed in this crate's own
//! manifest, declared as an owner in `rightkit-lint.json`, and nowhere else.
//!
//! `rightkit_fs::remove_tree` refuses a read-only file on Windows and counts it
//! as retained: it does not clear the attribute. Git object files are read-only
//! on Windows and a copy keeps a source file's permission bits, so a copied or
//! cloned tree cannot be removed unless the attribute is cleared first. Call
//! [`clear_read_only`] before `remove_tree` on such a tree.
//!
//! This should move into rightkit-fs (bogusyogi/rightkit#1849, G4).
#![forbid(unsafe_code)]

use std::path::Path;

/// Clears the read-only attribute of every file and directory below `root` (and
/// of `root` itself). Symbolic links and junctions are never followed and never
/// changed. A path that is already gone is success, and so is a directory that
/// vanishes while the walk runs.
///
/// # Errors
/// The first directory that cannot be read or entry whose attribute cannot be
/// changed.
#[cfg(windows)]
pub fn clear_read_only(root: &Path) -> std::io::Result<()> {
    use std::io::ErrorKind;
    let mut pending = vec![root.to_path_buf()];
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
            let entries = match std::fs::read_dir(&current) {
                Ok(entries) => entries,
                Err(error) if error.kind() == ErrorKind::NotFound => continue,
                Err(error) => return Err(error),
            };
            for entry in entries {
                match entry {
                    Ok(entry) => pending.push(entry.path()),
                    Err(error) if error.kind() == ErrorKind::NotFound => {}
                    Err(error) => return Err(error),
                }
            }
        }
        if metadata.permissions().readonly() {
            // Windows only: the attribute is a flag here, not a Unix mode, so
            // clearing it does not make the entry world-writable.
            let mut permissions = metadata.permissions();
            permissions.set_readonly(false);
            match std::fs::set_permissions(&current, permissions) {
                Ok(()) => {}
                Err(error) if error.kind() == ErrorKind::NotFound => {}
                Err(error) => return Err(error),
            }
        }
    }
    Ok(())
}

/// Nothing to clear off Windows: a delete does not depend on a file's own mode,
/// and clearing a read-only flag there would only widen a Unix mode.
///
/// # Errors
/// Never.
#[cfg(not(windows))]
pub fn clear_read_only(_root: &Path) -> std::io::Result<()> {
    Ok(())
}

#[cfg(test)]
mod tests {
    use super::clear_read_only;
    use std::path::PathBuf;

    fn temp_dir(name: &str) -> PathBuf {
        let dir =
            std::env::temp_dir().join(format!("legion-readonly-{}-{name}", std::process::id()));
        std::fs::create_dir_all(&dir).unwrap();
        dir
    }

    #[test]
    fn a_missing_path_is_success() {
        let missing =
            std::env::temp_dir().join(format!("legion-readonly-{}-missing", std::process::id()));
        assert!(clear_read_only(&missing).is_ok());
    }

    #[cfg(unix)]
    #[test]
    fn off_windows_it_is_a_no_op_that_leaves_modes_unchanged() {
        use std::os::unix::fs::PermissionsExt;
        let dir = temp_dir("unix");
        let file = dir.join("locked.txt");
        std::fs::write(&file, b"x").unwrap();
        std::fs::set_permissions(&file, std::fs::Permissions::from_mode(0o444)).unwrap();
        clear_read_only(&dir).unwrap();
        let mode = std::fs::metadata(&file).unwrap().permissions().mode() & 0o777;
        assert_eq!(mode, 0o444);
        std::fs::set_permissions(&file, std::fs::Permissions::from_mode(0o644)).unwrap();
        std::fs::remove_file(&file).unwrap();
        std::fs::remove_dir(&dir).unwrap();
    }

    #[cfg(windows)]
    #[test]
    fn on_windows_files_and_directories_are_cleared_and_links_are_not_followed() {
        let outside = temp_dir("win-outside");
        let outside_file = outside.join("keep.txt");
        std::fs::write(&outside_file, b"x").unwrap();
        let mut permissions = std::fs::metadata(&outside_file).unwrap().permissions();
        permissions.set_readonly(true);
        std::fs::set_permissions(&outside_file, permissions).unwrap();

        let tree = temp_dir("win-tree");
        let sub = tree.join("sub");
        std::fs::create_dir_all(&sub).unwrap();
        let file = sub.join("locked.txt");
        std::fs::write(&file, b"x").unwrap();
        for path in [&file, &sub] {
            let mut permissions = std::fs::metadata(path).unwrap().permissions();
            permissions.set_readonly(true);
            std::fs::set_permissions(path, permissions).unwrap();
        }
        // Creating a symlink needs a privilege some Windows accounts lack; the
        // link only matters where it can be made.
        let linked = std::os::windows::fs::symlink_dir(&outside, tree.join("link")).is_ok();

        clear_read_only(&tree).unwrap();

        assert!(!std::fs::metadata(&file).unwrap().permissions().readonly());
        assert!(!std::fs::metadata(&sub).unwrap().permissions().readonly());
        assert!(
            std::fs::metadata(&outside_file)
                .unwrap()
                .permissions()
                .readonly(),
            "a target outside the tree must stay read-only (link made: {linked})"
        );

        if linked {
            std::fs::remove_dir(tree.join("link")).unwrap();
        }
        std::fs::remove_file(&file).unwrap();
        std::fs::remove_dir(&sub).unwrap();
        std::fs::remove_dir(&tree).unwrap();
        clear_read_only(&outside).unwrap();
        std::fs::remove_file(&outside_file).unwrap();
        std::fs::remove_dir(&outside).unwrap();
    }
}
