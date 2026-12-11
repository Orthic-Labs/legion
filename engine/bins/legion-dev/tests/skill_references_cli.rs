#![cfg(test)]

fn fixture(name: &str, skill_text: &str) -> std::path::PathBuf {
    let root = std::env::temp_dir().join(format!(
        "legion-dev-skill-references-{name}-{}-{}",
        std::process::id(),
        std::time::SystemTime::now()
            .duration_since(std::time::UNIX_EPOCH)
            .unwrap()
            .as_nanos()
    ));
    std::fs::create_dir_all(root.join("engine")).unwrap();
    std::fs::create_dir_all(root.join("skills/sample")).unwrap();
    std::fs::create_dir_all(root.join("src/registry")).unwrap();
    rightkit_fs::copy_tree(
        std::path::Path::new(concat!(
            env!("CARGO_MANIFEST_DIR"),
            "/../../../src/registry/capabilities.json"
        )),
        &root.join("src/registry/capabilities.json"),
        rightkit_fs::CopyOptions::new(false, false),
    )
    .unwrap();
    std::fs::write(root.join("package.json"), "{}\n").unwrap();
    std::fs::write(root.join("skills/sample/SKILL.md"), skill_text).unwrap();
    root
}

fn check(root: &std::path::Path) -> (bool, String, String) {
    let output = rightkit_child_process::command_std(env!("CARGO_BIN_EXE_legion-dev"))
        .arg("check-skill-references")
        .current_dir(root)
        .output()
        .unwrap();
    (
        output.status.success(),
        String::from_utf8_lossy(&output.stdout).into_owned(),
        String::from_utf8_lossy(&output.stderr).into_owned(),
    )
}

fn clean_up(root: &std::path::Path) {
    match rightkit_fs::remove_tree(root, &rightkit_fs::RemoveOptions::new()) {
        Ok(report) if report.retained > 0 => eprintln!(
            "test cleanup failed: {} entries retained in {:?}",
            report.retained, root
        ),
        Ok(_) => {}
        Err(error) => eprintln!("test cleanup failed: {error}"),
    }
}

#[test]
fn a_legion_script_call_is_refused() {
    let root = fixture(
        "refused",
        "# Sample\n\nRun legion script gate before a push.\n",
    );
    let (ok, _, stderr) = check(&root);
    clean_up(&root);
    assert!(!ok, "stderr: {stderr}");
    assert!(
        stderr.contains(
            "skills/sample/SKILL.md:3: `legion script gate` names a dispatcher C09 dropped"
        ),
        "stderr: {stderr}"
    );
}

#[test]
fn a_skill_without_a_legion_script_call_passes() {
    let root = fixture("clean", "# Sample\n\nRun lg-verify before a push.\n");
    let (ok, stdout, stderr) = check(&root);
    clean_up(&root);
    assert!(ok, "stdout: {stdout} stderr: {stderr}");
    assert!(
        stdout.contains("skill references ok: 1 markdown files"),
        "stdout: {stdout}"
    );
}
