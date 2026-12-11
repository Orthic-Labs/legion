use std::path::{Path, PathBuf};

pub fn find_root() -> Result<PathBuf, String> {
    let start = std::env::current_dir().map_err(|e| format!("cannot read cwd: {e}"))?;
    let mut cursor: Option<&Path> = Some(start.as_path());
    while let Some(dir) = cursor {
        let legion = dir.join("engine").is_dir();
        let skill_library = dir.join("library").join("manifest.json").is_file();
        if dir.join("package.json").is_file() && (legion || skill_library) {
            return Ok(dir.to_path_buf());
        }
        cursor = dir.parent();
    }
    Err(format!(
        "could not locate repository root (package.json + engine/) above {}",
        start.display()
    ))
}
