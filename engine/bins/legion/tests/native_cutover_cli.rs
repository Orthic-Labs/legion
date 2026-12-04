//! Executable regression tests for the observable Node-to-native CLI contract.
//! Every invocation uses its own temporary working directory and user-state roots.
#![cfg(test)]

use serde_json::Value;
use std::{
    path::PathBuf,
    process::Output,
    time::{SystemTime, UNIX_EPOCH},
};

struct Fixture(PathBuf);

/// Parallel tests must never share a scratch root.
static SEQ: std::sync::atomic::AtomicU64 = std::sync::atomic::AtomicU64::new(0);

impl Fixture {
    fn new() -> Self {
        let root = std::env::temp_dir().join(format!(
            "legion-cutover-cli-{}-{}-{}",
            std::process::id(),
            SystemTime::now()
                .duration_since(UNIX_EPOCH)
                .unwrap()
                .as_nanos(),
            SEQ.fetch_add(1, std::sync::atomic::Ordering::Relaxed)
        ));
        std::fs::create_dir_all(root.join("home")).unwrap();
        // The child process resolves its working directory via getcwd(2)
        // after chdir, which returns the real path (symlinks resolved, e.g.
        // macOS's /var -> /private/var). Canonicalize here so paths this
        // fixture computes match what the product actually reports.
        // Unix only: on Windows canonicalize adds a `\\?\` prefix the CLI never prints.
        #[cfg(unix)]
        let root = std::fs::canonicalize(&root).unwrap();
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

const ROOT_COMMANDS: &[&str] = &[
    "apple",
    "status",
    "inspect",
    "targets",
    "components",
    "stacks",
    "controls",
    "languages",
    "providers",
    "rules",
    "audit",
    "verify",
    "explain",
    "report",
    "fix",
    "research",
    "setup",
];

#[test]
fn every_command_answers_help_natively() {
    let fixture = Fixture::new();
    for command in ROOT_COMMANDS {
        let output = fixture.run(&[command, "--help"]);
        let stdout = String::from_utf8_lossy(&output.stdout);
        let stderr = String::from_utf8_lossy(&output.stderr);
        assert_eq!(output.status.code(), Some(0), "{command} --help: {stderr}");
        assert!(
            stdout.contains(&format!("Usage: legion {command}")),
            "{command} --help lacks a usage line: {stdout}"
        );
        assert!(
            stderr.is_empty(),
            "{command} --help wrote to stderr: {stderr}"
        );
        assert!(!stdout.contains("Unknown option"), "{command}: {stdout}");
    }
}

#[test]
fn root_help_lists_every_command_with_a_description() {
    let fixture = Fixture::new();
    let output = fixture.run(&["--help"]);
    assert_eq!(output.status.code(), Some(0));
    let stdout = String::from_utf8_lossy(&output.stdout);
    for command in ROOT_COMMANDS {
        let line = stdout
            .lines()
            .find(|line| line.split_whitespace().next() == Some(*command))
            .unwrap_or_else(|| panic!("root help omits {command}: {stdout}"));
        assert!(
            line.split_whitespace().count() > 1,
            "root help gives {command} no description: {line}"
        );
    }
    assert!(!stdout.contains("assurance"));
}

#[test]
fn unknown_top_level_option_has_no_node_stack_trace() {
    let fixture = Fixture::new();
    let output = fixture.run(&["--wat"]);
    assert_eq!(output.status.code(), Some(4));
    let stderr = String::from_utf8_lossy(&output.stderr);
    assert!(stderr.contains("Unknown option '--wat'"));
    assert!(!stderr.contains("run.mjs") && !stderr.contains("node:internal"));
}

#[test]
fn no_command_keeps_stdout_usage_and_usage_exit() {
    let fixture = Fixture::new();
    for args in [vec![], vec!["--json"]] {
        let output = fixture.run(&args);
        assert_eq!(output.status.code(), Some(4));
        assert!(output.stderr.is_empty());
        assert!(String::from_utf8_lossy(&output.stdout).contains("Usage: legion"));
    }
}

#[test]
fn version_and_unknown_command_keep_their_channels() {
    let fixture = Fixture::new();
    for args in [vec!["--version"], vec!["--json", "--version"]] {
        let output = fixture.run(&args);
        assert_eq!(output.status.code(), Some(0));
        assert_eq!(
            String::from_utf8_lossy(&output.stdout).trim(),
            env!("CARGO_PKG_VERSION")
        );
        assert!(output.stderr.is_empty());
    }
    let output = fixture.run(&["frobnicate"]);
    assert_eq!(output.status.code(), Some(4));
    assert!(output.stdout.is_empty());
    assert_eq!(
        String::from_utf8_lossy(&output.stderr),
        "unknown command: frobnicate\n"
    );
}

#[test]
fn rules_compile_preserves_policy_json_order_and_emits_compact_receipt() {
    let fixture = Fixture::new();
    let source = PathBuf::from(env!("CARGO_MANIFEST_DIR"))
        .join("../../../src/lib/guard/compat/rules/arcane-policy-v1.rules");
    let base = PathBuf::from(env!("CARGO_MANIFEST_DIR"))
        .join("../../../src/lib/guard/compat/policy/arcane-policy-v1.json");
    let output_path = fixture.0.join("nested").join("compiled.json");

    let preview = fixture.run(&[
        "rules",
        "compile",
        source.to_str().unwrap(),
        "--base",
        base.to_str().unwrap(),
    ]);
    assert_eq!(
        preview.status.code(),
        Some(0),
        "{}",
        String::from_utf8_lossy(&preview.stderr)
    );
    let preview_text = String::from_utf8_lossy(&preview.stdout);
    assert!(preview_text
        .starts_with("{\n  \"schemaVersion\": 1,\n  \"kind\": \"arcane-policy-bundle\""));
    assert!(preview_text.ends_with("\n"));
    assert_eq!(
        serde_json::from_slice::<Value>(&preview.stdout).unwrap()["effectRules"]
            .as_array()
            .unwrap()
            .len(),
        12
    );

    let written = fixture.run(&[
        "rules",
        "compile",
        source.to_str().unwrap(),
        "--base",
        base.to_str().unwrap(),
        "--out",
        "nested/compiled.json",
    ]);
    assert_eq!(
        written.status.code(),
        Some(0),
        "{}",
        String::from_utf8_lossy(&written.stderr)
    );
    assert_eq!(
        String::from_utf8_lossy(&written.stdout),
        format!(
            "{{\"output\":\"{}\"}}\n",
            output_path.display().to_string().replace('\\', "\\\\")
        )
    );
    assert_eq!(std::fs::read(&output_path).unwrap(), preview.stdout);
    assert!(!fixture.0.join("nested/compiled.json.tmp").exists());
}

#[test]
fn rules_compile_rejects_noncanonical_grammar_with_usage_exit() {
    let fixture = Fixture::new();
    let source = fixture.0.join("bad.rules");
    let base = PathBuf::from(env!("CARGO_MANIFEST_DIR"))
        .join("../../../src/lib/guard/compat/policy/arcane-policy-v1.json");
    std::fs::write(
        &source,
        "allow FILE_WRITE approval=none trust=other enforcement=strong\n",
    )
    .unwrap();
    let output = fixture.run(&[
        "rules",
        "compile",
        "bad.rules",
        "--base",
        base.to_str().unwrap(),
    ]);
    assert_eq!(output.status.code(), Some(4));
    assert!(output.stdout.is_empty());
    assert_eq!(
        String::from_utf8_lossy(&output.stderr),
        "line 1: invalid rule\n"
    );
}
