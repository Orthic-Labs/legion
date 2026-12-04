#![cfg(test)]

fn legion(arguments: &[&str]) -> std::process::Output {
    rightkit_child_process::command_std(env!("CARGO_BIN_EXE_legion"))
        .args(arguments)
        .env_remove("LEGION_NATIVE_APPLICATION_CONFIG")
        .output()
        .expect("native Legion CLI must execute")
}

fn output_json(output: &std::process::Output) -> serde_json::Value {
    serde_json::from_slice(&output.stdout).expect("native Legion output must be JSON")
}

#[test]
fn fix_defaults_to_dry_run() {
    let home = std::env::temp_dir().join(format!("legion-fix-dry-{}", std::process::id()));
    std::fs::create_dir_all(&home).unwrap();
    let run = |args: &[&str]| {
        rightkit_child_process::command_std(env!("CARGO_BIN_EXE_legion"))
            .env("HOME", &home)
            .env("USERPROFILE", &home)
            .env_remove("CLAUDE_CONFIG_DIR")
            .env_remove("CODEX_HOME")
            .args(args)
            .output()
            .unwrap()
    };
    let fix = run(&["--json", "fix"]);
    assert_eq!(
        fix.status.code(),
        Some(0),
        "{}",
        String::from_utf8_lossy(&fix.stderr)
    );
    let value = output_json(&fix);
    assert_eq!(value["kind"], "legion-fix");
    assert_eq!(value["dryRun"], true);
    assert_eq!(value["mutationApplied"], false);
    let manual = value["classes"]
        .as_array()
        .unwrap()
        .iter()
        .filter(|class| class["status"] == "manual")
        .count();
    assert!(manual >= 1);
    match rightkit_fs::remove_tree(&home, &rightkit_fs::RemoveOptions::new()) {
        Ok(report) if report.retained > 0 => eprintln!(
            "test cleanup failed: {} entries retained in {:?}",
            report.retained, home
        ),
        Ok(_) => {}
        Err(error) => eprintln!("test cleanup failed: {error}"),
    }
}

#[test]
fn explain_missing_id_is_usage_exit() {
    let output = legion(&["explain", "--json"]);
    assert_eq!(output.status.code(), Some(4));
}

#[test]
fn topology_inspect_reports_unproven_on_empty_repository() {
    let root = std::path::Path::new(env!("CARGO_MANIFEST_DIR"))
        .ancestors()
        .nth(3)
        .expect("repository root")
        .join("tests/fixtures/minimal-repo");
    let output = legion(&["inspect", root.to_str().unwrap(), "--json"]);
    assert_eq!(output.status.code(), Some(2));
    let value = output_json(&output);
    assert_eq!(value["complete"], false);
    assert_eq!(value["status"], "unproven");
    assert_eq!(value["detail"], "target-denominator-zero");
    assert_eq!(
        value
            .pointer("/artifact/kind")
            .and_then(|kind| kind.as_str()),
        Some("legion-product-inspection")
    );
}

#[test]
fn topology_slices_exit_incomplete_without_targets() {
    let root = std::path::Path::new(env!("CARGO_MANIFEST_DIR"))
        .ancestors()
        .nth(3)
        .expect("repository root")
        .join("tests/fixtures/minimal-repo");
    for command in ["targets", "components", "stacks", "controls"] {
        let output = legion(&[command, root.to_str().unwrap(), "--json"]);
        assert_eq!(output.status.code(), Some(2), "{command}");
        let value = output_json(&output);
        assert!(value.get("artifact").is_some(), "{command}");
    }
}

// `assurance` was advertised by the retired Node CLI but never routed. It is no
// longer a command at all, so it answers like any other unknown command.
#[test]
fn assurance_is_an_unknown_command() {
    let output = legion(&["assurance", ".", "--json"]);
    assert_eq!(output.status.code(), Some(4));
    assert!(output.stdout.is_empty());
    assert!(String::from_utf8_lossy(&output.stderr).contains("unknown command: assurance"));
}

/// A fresh, empty directory used as HOME and as the working directory, so no
/// installed release, state, or trigger store from the developer machine leaks
/// into the assertions.
fn isolated_home(label: &str) -> std::path::PathBuf {
    let home = std::env::temp_dir().join(format!("legion-truth-{label}-{}", std::process::id()));
    match rightkit_fs::remove_tree(&home, &rightkit_fs::RemoveOptions::new()) {
        Ok(report) if report.retained > 0 => eprintln!(
            "test cleanup failed: {} entries retained in {:?}",
            report.retained, home
        ),
        Ok(_) => {}
        Err(error) => eprintln!("test cleanup failed: {error}"),
    }
    std::fs::create_dir_all(&home).unwrap();
    home
}

fn run_in(home: &std::path::Path, arguments: &[&str]) -> std::process::Output {
    rightkit_child_process::command_std(env!("CARGO_BIN_EXE_legion"))
        .env_remove("LEGION_NATIVE_APPLICATION_CONFIG")
        .env_remove("LEGION_M1_CONFIG")
        .env("HOME", home)
        .env("USERPROFILE", home)
        .current_dir(home)
        .args(arguments)
        .output()
        .expect("native Legion CLI must execute")
}

#[test]
fn fix_apply_selecting_nothing_reports_nothing_to_apply() {
    // legacy-mcp-binding has no applier, so --apply on it selects nothing and
    // must not claim that anything was applied.
    let home = isolated_home("fix-nothing");
    let output = run_in(
        &home,
        &["--json", "fix", "--apply", "--class", "legacy-mcp-binding"],
    );
    assert_eq!(
        output.status.code(),
        Some(0),
        "{}",
        String::from_utf8_lossy(&output.stderr)
    );
    let value = output_json(&output);
    assert_eq!(value["dryRun"], false);
    assert_eq!(value["status"], "nothing-to-apply");
    assert_eq!(value["mutationApplied"], false);
    match rightkit_fs::remove_tree(&home, &rightkit_fs::RemoveOptions::new()) {
        Ok(report) if report.retained > 0 => eprintln!(
            "test cleanup failed: {} entries retained in {:?}",
            report.retained, home
        ),
        Ok(_) => {}
        Err(error) => eprintln!("test cleanup failed: {error}"),
    }
}
