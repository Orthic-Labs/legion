//! Making a tree removable on Windows.
//!
//! `rightkit_fs::remove_tree` refuses a read-only entry on Windows and counts
//! it as retained: it does not clear the attribute. Git object files are
//! read-only on Windows and a copy keeps a source file's attributes, so a
//! copied or cloned tree cannot be removed until its entries are writable.
//! Call [`remove_tree`] to remove such a tree: it clears the attributes and
//! then removes the tree, and it is the only function callers use.
//!
//! On Windows a file's permissions are its attribute flags. This crate creates
//! one ordinary file inside the tree (beside it when the tree is a file), reads
//! that file's attributes, removes the file, and gives
//! every read-only entry in the tree those same attributes. The tree is about
//! to be removed, so its other flags do not matter. Nothing is widened on Unix:
//! there a delete does not depend on an entry's own mode, and the function
//! does nothing.
//!
//! This is the one place the engine does this. It should move into rightkit-fs
//! (bogusyogi/rightkit#1849, G4).
#![forbid(unsafe_code)]

use std::path::Path;

/// Removes `path` and everything below it, clearing read-only attributes first
/// where that matters (Windows). A path that is already gone is success.
///
/// A failed clear does not skip the removal: the removal always runs. If it
/// removed everything, the tree is gone and the clear failure no longer matters.
///
/// # Errors
/// The removal failed, or entries under `path` could not be removed; the clear
/// failure, if any, is appended to the message.
pub fn remove_tree(path: &Path) -> std::io::Result<()> {
    let cleared = clear_read_only(path).err();
    let note = match &cleared {
        Some(error) => format!("; clearing read-only attributes failed: {error}"),
        None => String::new(),
    };
    match rightkit_fs::remove_tree(path, &rightkit_fs::RemoveOptions::new()) {
        Ok(report) if report.retained == 0 => Ok(()),
        Ok(report) if report.retained == 1 && remove_empty_root(path) => Ok(()),
        Ok(report) => Err(std::io::Error::other(format!(
            "{} entries under {} could not be removed ({}){note}",
            report.retained,
            path.display(),
            left_behind(path)
        ))),
        Err(error) if cleared.is_none() => Err(std::io::Error::from(error)),
        Err(error) => Err(std::io::Error::other(format!("{error}{note}"))),
    }
}

/// `rightkit_fs::remove_tree` 0.5.3 on Windows removes every child and then
/// keeps the root: it still holds its own pin on the root, opened without
/// delete sharing, when it asks to delete it. Its handles are closed once it
/// returns, so an empty root that is a real folder (never a link) is removed
/// here. True when the root is gone afterwards.
fn remove_empty_root(root: &Path) -> bool {
    let Ok(metadata) = std::fs::symlink_metadata(root) else {
        return false;
    };
    if !metadata.is_dir() || metadata.file_type().is_symlink() {
        return false;
    }
    let empty = std::fs::read_dir(root).is_ok_and(|mut entries| entries.next().is_none());
    empty && std::fs::remove_dir(root).is_ok()
}

/// Names what is still under `root` after a removal, up to eight entries, each
/// with its kind and read-only flag, so a failure says what was kept.
fn left_behind(root: &Path) -> String {
    let mut found = Vec::new();
    let mut pending = vec![root.to_path_buf()];
    while let Some(current) = pending.pop() {
        let Ok(metadata) = std::fs::symlink_metadata(&current) else {
            continue;
        };
        let kind = if metadata.file_type().is_symlink() {
            "link"
        } else if metadata.is_dir() {
            "folder"
        } else {
            "file"
        };
        let read_only = if metadata.permissions().readonly() {
            ", read-only"
        } else {
            ""
        };
        found.push(format!("{} {kind}{read_only}", current.display()));
        if metadata.is_dir() && !metadata.file_type().is_symlink() {
            if let Ok(entries) = std::fs::read_dir(&current) {
                pending.extend(entries.filter_map(Result::ok).map(|entry| entry.path()));
            }
        }
        if found.len() == 8 {
            break;
        }
    }
    if found.is_empty() {
        "nothing is left there now".to_string()
    } else {
        format!("left: {}", found.join("; "))
    }
}

/// Makes every read-only file and directory below `root` (and `root` itself)
/// removable. Symbolic links and junctions are never followed and never
/// changed. A path that is already gone is success, and so is an entry that
/// vanishes while the walk runs.
///
/// # Errors
/// The first directory that cannot be read, entry whose attributes cannot be
/// changed, or failure to create or remove the reference file.
#[cfg(windows)]
fn clear_read_only(root: &Path) -> std::io::Result<()> {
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

    let writable = writable_permissions(root)?;
    for path in read_only {
        match std::fs::set_permissions(&path, writable.clone()) {
            Ok(()) => {}
            Err(error) if error.kind() == ErrorKind::NotFound => {}
            Err(error) => return Err(error),
        }
    }
    Ok(())
}

/// The permissions of one ordinary new file. The file is created inside `root`
/// when it is a directory (it goes with the tree), beside it when it is a file,
/// under a name unique to this process and call, and is always removed again.
#[cfg(windows)]
fn writable_permissions(root: &Path) -> std::io::Result<std::fs::Permissions> {
    use std::io::ErrorKind;
    use std::sync::atomic::{AtomicU64, Ordering};

    static COUNTER: AtomicU64 = AtomicU64::new(0);
    const TRIES: u8 = 8;

    let folder = if root.is_dir() {
        root
    } else {
        root.parent().ok_or_else(|| {
            std::io::Error::other(format!(
                "{} has no parent folder to hold the reference file",
                root.display()
            ))
        })?
    };
    let mut attempt = 1;
    let (reference, writable) = loop {
        let number = COUNTER.fetch_add(1, Ordering::Relaxed);
        let candidate = folder.join(format!(".legion-writable-{}-{number}", std::process::id()));
        match std::fs::OpenOptions::new()
            .write(true)
            .create_new(true)
            .open(&candidate)
        {
            Ok(file) => {
                let writable = file.metadata().map(|metadata| metadata.permissions());
                break (candidate, writable);
            }
            Err(error) if error.kind() == ErrorKind::AlreadyExists && attempt < TRIES => {
                attempt += 1;
            }
            Err(error) => return Err(error),
        }
    };
    let removed = std::fs::remove_file(&reference);
    let writable = writable?;
    removed?;
    Ok(writable)
}

/// Nothing to do off Windows: a delete does not depend on an entry's own mode.
///
/// # Errors
/// Never.
#[cfg(not(windows))]
fn clear_read_only(_root: &Path) -> std::io::Result<()> {
    Ok(())
}

#[cfg(test)]
mod tests {
    use super::{clear_read_only, remove_tree};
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

    #[test]
    fn remove_tree_removes_a_tree_and_accepts_a_missing_path() {
        let dir = temp_dir("remove");
        let sub = dir.join("sub");
        std::fs::create_dir_all(&sub).expect("create the sub folder");
        std::fs::write(sub.join("f.txt"), b"x").expect("write the file");
        remove_tree(&dir).expect("remove the tree");
        assert!(!dir.exists());
        remove_tree(&dir).expect("a missing path is success");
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
