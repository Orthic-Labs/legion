//! Exercise shipped command behavior, including honest non-success exit states.
#![cfg(test)]

use serde_json::{json, Value};
use std::{
    path::{Path, PathBuf},
    process::Output,
    sync::atomic::{AtomicU64, Ordering},
};

static NEXT_INPUT: AtomicU64 = AtomicU64::new(0);
struct InputFile(PathBuf);
impl InputFile {
    fn new(value: &Value) -> Self {
        let path = std::env::temp_dir().join(format!(
            "legion-engineering-{}-{}.json",
            std::process::id(),
            NEXT_INPUT.fetch_add(1, Ordering::Relaxed)
        ));
        std::fs::write(&path, serde_json::to_vec(value).unwrap()).unwrap();
        Self(path)
    }
}
impl Drop for InputFile {
    fn drop(&mut self) {
        if let Err(error) = std::fs::remove_file(&self.0) {
            eprintln!("test cleanup failed: {error}");
        }
    }
}
fn fixture(crate_name: &str, path: &str) -> PathBuf {
    Path::new(env!("CARGO_MANIFEST_DIR"))
        .join("../../crates")
        .join(crate_name)
        .join("tests")
        .join(path)
}
fn json_output(output: &Output) -> Value {
    serde_json::from_slice(&output.stdout).unwrap_or_else(|error| {
        panic!(
            "{error}: stdout={} stderr={}",
            String::from_utf8_lossy(&output.stdout),
            String::from_utf8_lossy(&output.stderr)
        )
    })
}

#[test]
fn quality_cli_binds_the_original_report_bytes_and_preserves_measured_zero() {
    let input = fixture("legion-audit", "fixtures/quality-observation/example.json");
    let report = fixture(
        "legion-audit",
        "fixtures/quality-observation/quality-raw-report.json",
    );
    let output = rightkit_child_process::command_std(env!("CARGO_BIN_EXE_legion"))
        .args(["quality", "summarize", "--input"])
        .arg(&input)
        .arg("--report")
        .arg(&report)
        .output()
        .unwrap();
    assert_eq!(output.status.code(), Some(0));
    let value = json_output(&output);
    assert_eq!(value["provenance"]["reportBytesMatched"], true);
    assert_eq!(value["assessment"]["authoritative"], false);
    assert_eq!(value["assessment"]["coverage"]["covered"], 0);
    let changed_report = InputFile::new(&json!({"changed": true}));
    let rejected = rightkit_child_process::command_std(env!("CARGO_BIN_EXE_legion"))
        .args(["quality", "summarize", "--input"])
        .arg(&input)
        .arg("--report")
        .arg(&changed_report.0)
        .output()
        .unwrap();
    assert_eq!(rejected.status.code(), Some(5));
}
