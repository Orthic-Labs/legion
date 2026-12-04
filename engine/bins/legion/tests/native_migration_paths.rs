//! Focused executable coverage for Node CLI cases being migrated to native Rust.
#![cfg(test)]

use serde_json::Value;
use std::{
    path::PathBuf,
    process::Output,
    time::{SystemTime, UNIX_EPOCH},
};

/// Parallel tests must never share a scratch root.
static SEQ: std::sync::atomic::AtomicU64 = std::sync::atomic::AtomicU64::new(0);

struct Fixture(PathBuf);

impl Fixture {
    fn new() -> Self {
        let root = std::env::temp_dir().join(format!(
            "legion-migration-paths-{}-{}-{}",
            std::process::id(),
            SystemTime::now()
                .duration_since(UNIX_EPOCH)
                .unwrap()
                .as_nanos(),
            SEQ.fetch_add(1, std::sync::atomic::Ordering::Relaxed)
        ));
        std::fs::create_dir_all(root.join("home")).unwrap();
        Self(root)
    }

    fn run(&self, args: &[&str]) -> Output {
        rightkit_child_process::command_std(env!("CARGO_BIN_EXE_legion"))
            .args(args)
            .current_dir(&self.0)
            .env("HOME", self.0.join("home"))
            .env("USERPROFILE", self.0.join("home"))
            .env("LOCALAPPDATA", self.0.join("home/local"))
            .env("APPDATA", self.0.join("home/roaming"))
            .env_remove("LEGION_NATIVE_APPLICATION_CONFIG")
            .env_remove("LEGION_M1_CONFIG")
            .env_remove("ARCANE_KEY_DIR")
            .output()
            .expect("native CLI executes")
    }
}

impl Drop for Fixture {
    fn drop(&mut self) {
        match rightkit_fs::remove_tree(&self.0, &rightkit_fs::RemoveOptions::new()) {
            Ok(report) if report.retained > 0 => eprintln!(
                "test cleanup failed: {} entries retained in {:?}",
                report.retained, self.0
            ),
            Ok(_) => {}
            Err(error) => eprintln!("test cleanup failed: {error}"),
        }
    }
}

fn json(output: &Output) -> Value {
    serde_json::from_slice(&output.stdout).unwrap_or_else(|error| {
        panic!(
            "{error}; stderr={}",
            String::from_utf8_lossy(&output.stderr)
        )
    })
}

#[test]
fn verify_invalid_facts_is_usage_error_without_rewriting_artifact() {
    let fixture = Fixture::new();
    let path = fixture.0.join("facts.json");
    std::fs::write(&path, b"{invalid\n").unwrap();
    let before = std::fs::read(&path).unwrap();
    let output = fixture.run(&["verify", "facts.json"]);
    assert_eq!(output.status.code(), Some(4));
    assert!(output.stdout.is_empty());
    assert!(String::from_utf8_lossy(&output.stderr).contains("invalid verify facts artifact"));
    assert_eq!(std::fs::read(path).unwrap(), before);
}

#[test]
fn verify_reports_content_integrity_mismatch_as_failed_result() {
    let fixture = Fixture::new();
    std::fs::write(
        fixture.0.join("facts.json"),
        br#"{"kind":"wrong-facts"}
"#,
    )
    .unwrap();
    std::fs::write(
        fixture.0.join("plan.json"),
        br#"{"kind":"wrong-plan","schemaVersion":99}
"#,
    )
    .unwrap();
    let output = fixture.run(&["verify", "."]);
    assert_eq!(
        output.status.code(),
        Some(1),
        "{}",
        String::from_utf8_lossy(&output.stderr)
    );
    let result = json(&output);
    assert_eq!(result["kind"], "legion-verify");
    assert_eq!(result["valid"], false);
    assert!(result["contentErrors"].as_array().unwrap().len() >= 2);
}
