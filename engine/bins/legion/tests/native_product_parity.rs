//! Executable coverage for product CLI behavior that does not require an
//! installed composition or packaged assets.
#![cfg(test)]

use serde_json::{json, Value};
use std::{
    path::PathBuf,
    process::{Command, Output},
    time::{SystemTime, UNIX_EPOCH},
};

struct Fixture(PathBuf);

impl Fixture {
    fn new() -> Self {
        let root = std::env::temp_dir().join(format!(
            "legion-product-parity-{}-{}-{}",
            std::process::id(),
            SystemTime::now()
                .duration_since(UNIX_EPOCH)
                .unwrap()
                .as_nanos(),
            {
                static NEXT: ::std::sync::atomic::AtomicU64 =
                    ::std::sync::atomic::AtomicU64::new(0);
                NEXT.fetch_add(1, ::std::sync::atomic::Ordering::Relaxed)
            }
        ));
        std::fs::create_dir_all(root.join("home")).unwrap();
        Self(root)
    }

    fn command(&self, args: &[&str]) -> Command {
        let mut command = rightkit_child_process::command_std(env!("CARGO_BIN_EXE_legion"));
        command
            .args(args)
            .current_dir(&self.0)
            .env("HOME", self.0.join("home"))
            .env("USERPROFILE", self.0.join("home"))
            .env("LOCALAPPDATA", self.0.join("home/local"))
            .env("APPDATA", self.0.join("home/roaming"))
            .env_remove("LEGION_NATIVE_APPLICATION_CONFIG")
            .env_remove("LEGION_M1_CONFIG")
            .env_remove("ARCANE_KEY_DIR")
            .env_remove("AUDIT_NETWORK_GUARD")
            .env_remove("AUDIT_PLAN_SIGNING_KEY");
        command
    }

    fn run(&self, args: &[&str]) -> Output {
        self.command(args).output().expect("native CLI executes")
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

fn output_json(output: &Output) -> Value {
    serde_json::from_slice(&output.stdout).unwrap_or_else(|error| {
        panic!(
            "{error}; stdout={}; stderr={}",
            String::from_utf8_lossy(&output.stdout),
            String::from_utf8_lossy(&output.stderr)
        )
    })
}

#[test]
fn root_help_is_native_and_lists_commands() {
    let fixture = Fixture::new();
    let output = fixture.run(&["--help"]);
    assert_eq!(output.status.code(), Some(0));
    let stdout = String::from_utf8_lossy(&output.stdout);
    assert!(stdout.contains("Usage: legion"));
    assert!(stdout.contains("Commands:"));
    assert!(output.stderr.is_empty());
}

#[test]
fn report_json_and_markdown_render_without_installed_assets() {
    let fixture = Fixture::new();
    let report = json!({
        "schema_version": 1,
        "report_id": "report-product-parity",
        "status": "clean",
        "findings": [],
        "gaps": [],
        "claims": {},
        "targets": []
    });
    std::fs::write(
        fixture.0.join("report.json"),
        serde_json::to_vec_pretty(&report).unwrap(),
    )
    .unwrap();

    let json_output = fixture.run(&["report", "report.json", "--format", "json"]);
    assert_eq!(json_output.status.code(), Some(0));
    let rendered = output_json(&json_output);
    assert_eq!(rendered["report_id"], "report-product-parity");
    assert_eq!(rendered["status"], "clean");

    let markdown_output = fixture.run(&[
        "report",
        "report.json",
        "--format",
        "markdown",
        "--out",
        "rendered.md",
    ]);
    assert_eq!(markdown_output.status.code(), Some(0));
    assert!(markdown_output.stdout.is_empty());
    let markdown = std::fs::read_to_string(fixture.0.join("rendered.md")).unwrap();
    assert!(markdown.starts_with("# Legion Report\n"));
    assert!(markdown.contains("report-product-parity"));
}

#[test]
fn report_invalid_input_is_a_usage_error_without_output() {
    let fixture = Fixture::new();
    std::fs::write(fixture.0.join("report.json"), b"{invalid\n").unwrap();
    let output = fixture.run(&["report", "report.json", "--format", "json"]);
    assert_eq!(output.status.code(), Some(4));
    assert!(output.stdout.is_empty());
    assert!(String::from_utf8_lossy(&output.stderr).contains("invalid report"));
}
