//! Making a tree removable on Windows.
//!
//! `rightkit_fs::remove_tree` refuses a read-only entry on Windows and counts
//! it as retained: it does not clear the attribute. Git object files are
//! read-only on Windows and a copy keeps a source file's attributes, so a
//! copied or cloned tree cannot be removed until its entries are writable.
//! Call [`clear_read_only`] before `remove_tree` on such a tree.
//!
//! On Windows a file's permissions are its attribute flags. This crate creates
//! one ordinary file beside the tree, reads that file's attributes, and gives
//! every read-only entry in the tree those same attributes. The tree is about
//! to be removed, so its other flags do not matter. Nothing is widened on Unix:
//! there a delete does not depend on an entry's own mode, and the function
//! does nothing.
//!
//! This is the one place the engine does this. It should move into rightkit-fs
//! (bogusyogi/rightkit#1849, G4).
#![forbid(unsafe_code)]

use std::path::Path;

/// Makes every read-only file and directory below `root` (and `root` itself)
/// removable. Symbolic links and junctions are never followed and never
/// changed. A path that is already gone is success, and so is an entry that
/// vanishes while the walk runs.
///
/// # Errors
/// The first directory that cannot be read, entry whose attributes cannot be
/// changed, or failure to create or remove the reference file beside `root`.
#[cfg(windows)]
pub fn clear_read_only(root: &Path) -> std::io::Result<()> {
    use std::io::ErrorKind;

    let mut read_only = Vec::new();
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
            read_only.push(current);
        }
    }
    if read_only.is_empty() {
        return Ok(());
    }

    let Some(parent) = root.parent() else {
        return Err(std::io::Error::other(format!(
            "{} has no parent folder to hold the reference file",
            root.display()
        )));
    };
    let reference = parent.join(format!(".legion-writable-{}", std::process::id()));
    std::fs::File::create(&reference)?;
    let writable = std::fs::metadata(&reference).map(|metadata| metadata.permissions());
    let removed = std::fs::remove_file(&reference);
    let writable = writable?;
    removed?;

    for path in read_only {
        match std::fs::set_permissions(&path, writable.clone()) {
            Ok(()) => {}
            Err(error) if error.kind() == ErrorKind::NotFound => {}
            Err(error) => return Err(error),
        }
    }
    Ok(())
}

/// Nothing to do off Windows: a delete does not depend on an entry's own mode.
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
    fn off_windows_it_leaves_modes_unchanged() {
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
    fn on_windows_read_only_entries_become_removable_and_links_are_not_followed() {
        fn lock(path: &std::path::Path) {
            let mut permissions = std::fs::metadata(path).unwrap().permissions();
            permissions.set_readonly(true);
            std::fs::set_permissions(path, permissions).unwrap();
        }

        let outside = temp_dir("win-outside");
        let outside_file = outside.join("keep.txt");
        std::fs::write(&outside_file, b"x").unwrap();
        lock(&outside_file);

        let tree = temp_dir("win-tree");
        let sub = tree.join("sub");
        std::fs::create_dir_all(&sub).unwrap();
        let file = sub.join("locked.txt");
        std::fs::write(&file, b"x").unwrap();
        lock(&file);
        lock(&sub);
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

        // The outside file is still read-only: clear its own folder to delete it.
        clear_read_only(&outside).unwrap();
        std::fs::remove_file(&outside_file).unwrap();
        std::fs::remove_dir(&outside).unwrap();
    }
}
