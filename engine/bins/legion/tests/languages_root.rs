#![cfg(test)]

/// `legion languages <root>` scans the given root, not the process cwd.
#[test]
fn languages_scans_the_path_argument_not_the_cwd() {
    let base = std::env::temp_dir().join(format!(
        "legion-languages-root-{}-{}-{}",
        std::process::id(),
        std::time::SystemTime::now()
            .duration_since(std::time::UNIX_EPOCH)
            .unwrap()
            .as_nanos(),
        {
            static NEXT: ::std::sync::atomic::AtomicU64 = ::std::sync::atomic::AtomicU64::new(0);
            NEXT.fetch_add(1, ::std::sync::atomic::Ordering::Relaxed)
        }
    ));
    let repo = base.join("repo");
    let elsewhere = base.join("elsewhere");
    std::fs::create_dir_all(&repo).unwrap();
    std::fs::create_dir_all(&elsewhere).unwrap();
    std::fs::write(repo.join("Cargo.toml"), "[package]\nname = \"x\"\n").unwrap();

    let output = rightkit_child_process::command_std(env!("CARGO_BIN_EXE_legion"))
        .arg("languages")
        .arg(&repo)
        .current_dir(&elsewhere)
        .output()
        .unwrap();
    let stdout = String::from_utf8_lossy(&output.stdout);
    assert!(stdout.contains("language.rust"), "stdout: {stdout}");

    let output = rightkit_child_process::command_std(env!("CARGO_BIN_EXE_legion"))
        .arg("languages")
        .current_dir(&repo)
        .output()
        .unwrap();
    let stdout = String::from_utf8_lossy(&output.stdout);
    assert!(stdout.contains("language.rust"), "stdout: {stdout}");

    match rightkit_fs::remove_tree(&base, &rightkit_fs::RemoveOptions::new()) {
        Ok(report) if report.retained > 0 => eprintln!(
            "test cleanup failed: {} entries retained in {:?}",
            report.retained, base
        ),
        Ok(_) => {}
        Err(error) => eprintln!("test cleanup failed: {error}"),
    }
}
