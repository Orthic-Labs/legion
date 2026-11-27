#![cfg(test)]

use std::path::PathBuf;

/// `legion script --list` enumerates every `<skill>/<stem>` Rust port wired
/// into the static dispatch table, so it must include the ports called out
/// in the porting docs as flagship examples (seo/pagespeed_check, the
/// designer detector-adjacent live tooling, etc).
#[test]
fn native_script_list_includes_known_ports() {
    let output = rightkit_child_process::command_std(env!("CARGO_BIN_EXE_legion"))
        .args(["script", "--list"])
        .output()
        .unwrap();
    assert_eq!(output.status.code(), Some(0), "{output:?}");
    let stdout = String::from_utf8_lossy(&output.stdout);
    let value: serde_json::Value = serde_json::from_str(stdout.trim()).unwrap();
    let scripts: Vec<&str> = value["scripts"]
        .as_array()
        .unwrap()
        .iter()
        .map(|v| v.as_str().unwrap())
        .collect();
    assert!(
        scripts.contains(&"seo/pagespeed_check"),
        "expected seo/pagespeed_check in {scripts:?}"
    );
    assert!(
        scripts.contains(&"designer/live-poll"),
        "expected designer/live-poll in {scripts:?}"
    );
    for name in [
        "designer/live",
        "designer/live-complete",
        "designer/live-resume",
        "designer/live-status",
        "designer/live-wrap",
        "designer/live-target",
        "designer/live-accept",
        "designer/live-inject",
        "designer/live-insert",
        "designer/live-server",
        "designer/live-commit-manual-edits",
        "designer/hook-admin",
        "designer/hook",
        "designer/hook-before-edit",
    ] {
        assert!(scripts.contains(&name), "expected {name} in {scripts:?}");
    }
    assert!(
        scripts.contains(&"seo/indexnow"),
        "expected seo/indexnow in {scripts:?}"
    );
    assert!(
        scripts.contains(&"seo/indexing_notify"),
        "expected seo/indexing_notify in {scripts:?}"
    );
    assert!(
        scripts.contains(&"seo/keyword_planner"),
        "expected seo/keyword_planner in {scripts:?}"
    );
    assert!(
        scripts.contains(&"seo/rank_tracker"),
        "expected seo/rank_tracker in {scripts:?}"
    );
    assert!(
        scripts.contains(&"seo/search_ops"),
        "expected seo/search_ops in {scripts:?}"
    );
    for name in [
        "designer/context",
        "designer/context-signals",
        "designer/critique-storage",
        "designer/design-gate",
        "designer/detect",
        "designer/detect-csp",
        "designer/open-for-review",
        "designer/palette",
    ] {
        assert!(scripts.contains(&name), "expected {name} in {scripts:?}");
    }
    // Huashu deck/video scripts (skills/designer/engine/huashu/scripts/*),
    // wired to the wf_port r00/w2_007/r02/r03 ports.
    for name in [
        "designer/export-deck-pptx",
        "designer/export-deck-stage-pdf",
        "designer/gen-deck-thumbs",
        "designer/fetch-images",
        "designer/render-video",
        "designer/render-video-seek",
        "designer/verify",
    ] {
        assert!(scripts.contains(&name), "expected {name} in {scripts:?}");
    }
    // Every table entry has a "<skill>/<stem>" shape.
    for name in &scripts {
        assert!(name.contains('/'), "malformed script name: {name}");
    }
}

/// An unknown script name is a usage error (exit code 4), not a panic.
#[test]
fn native_script_unknown_name_is_usage_error() {
    let output = rightkit_child_process::command_std(env!("CARGO_BIN_EXE_legion"))
        .args(["script", "nope/not-a-real-script"])
        .output()
        .unwrap();
    assert_eq!(output.status.code(), Some(4), "{output:?}");
}

/// `legion script seo/seo_closure --help`-shaped smoke: the dispatcher
/// reaches the real port and returns its exit code (not a Legion CLI error),
/// proving the table wiring itself (not just `--list`) works end to end.
#[test]
fn native_script_dispatches_to_the_ported_entry_point() {
    let output = rightkit_child_process::command_std(env!("CARGO_BIN_EXE_legion"))
        .args(["script", "seo/seo_closure", "--help"])
        .output()
        .unwrap();
    // Exit code is whatever seo_closure::run's own argv handling returns for
    // `--help` (i.e. it ran the port, not Legion's own usage path at exit 4
    // with the "unknown script" message).
    let stderr = String::from_utf8_lossy(&output.stderr);
    assert!(
        !stderr.contains("unknown script"),
        "dispatcher fell through to the unknown-script path: {stderr}"
    );
}

/// `designer/palette` is pure/offline (no cwd, network, or browser
/// dependency), so it's a clean end-to-end smoke: pick a known seed id and
/// check the report names it.
#[test]
fn native_script_designer_palette_picks_known_seed() {
    let output = rightkit_child_process::command_std(env!("CARGO_BIN_EXE_legion"))
        .args(["script", "designer/palette", "--id", "seed-200"])
        .output()
        .unwrap();
    assert_eq!(output.status.code(), Some(0), "{output:?}");
    let stdout = String::from_utf8_lossy(&output.stdout);
    assert!(
        stdout.contains("seed-200"),
        "expected seed-200 in output: {stdout}"
    );
}

/// An unknown `--id` exits 2 with a stderr message, matching the source
/// `palette.mjs`'s `process.exit(2)` on an unrecognized seed id.
#[test]
fn native_script_designer_palette_unknown_id_exits_2() {
    let output = rightkit_child_process::command_std(env!("CARGO_BIN_EXE_legion"))
        .args(["script", "designer/palette", "--id", "not-a-real-seed"])
        .output()
        .unwrap();
    assert_eq!(output.status.code(), Some(2), "{output:?}");
}

/// `designer/detect-csp` and `designer/context-signals` are offline and
/// cwd-only: both should run to completion and print JSON.
#[test]
fn native_script_designer_detect_csp_runs_and_prints_json() {
    let output = rightkit_child_process::command_std(env!("CARGO_BIN_EXE_legion"))
        .args(["script", "designer/detect-csp"])
        .output()
        .unwrap();
    assert_eq!(output.status.code(), Some(0), "{output:?}");
    let stdout = String::from_utf8_lossy(&output.stdout);
    let _: serde_json::Value =
        serde_json::from_str(stdout.trim()).expect("detect-csp output should be JSON");
}

#[test]
fn native_script_designer_context_signals_runs_and_prints_json() {
    let output = rightkit_child_process::command_std(env!("CARGO_BIN_EXE_legion"))
        .args(["script", "designer/context-signals"])
        .output()
        .unwrap();
    assert_eq!(output.status.code(), Some(0), "{output:?}");
    let stdout = String::from_utf8_lossy(&output.stdout);
    let _: serde_json::Value =
        serde_json::from_str(stdout.trim()).expect("context-signals output should be JSON");
}

/// Huashu deck-export ports validate required argv before touching a
/// browser, so a missing-flag invocation is a clean offline smoke: it must
/// return the CLI's own usage-error exit code, not launch headless Chrome.
#[test]
fn native_script_designer_export_deck_pptx_missing_args_exits_1() {
    let output = rightkit_child_process::command_std(env!("CARGO_BIN_EXE_legion"))
        .args(["script", "designer/export-deck-pptx"])
        .output()
        .unwrap();
    assert_eq!(output.status.code(), Some(1), "{output:?}");
}

#[test]
fn native_script_designer_export_deck_stage_pdf_missing_args_exits_1() {
    let output = rightkit_child_process::command_std(env!("CARGO_BIN_EXE_legion"))
        .args(["script", "designer/export-deck-stage-pdf"])
        .output()
        .unwrap();
    assert_eq!(output.status.code(), Some(1), "{output:?}");
}

#[test]
fn native_script_designer_fetch_images_missing_args_exits_1() {
    let output = rightkit_child_process::command_std(env!("CARGO_BIN_EXE_legion"))
        .args(["script", "designer/fetch-images"])
        .output()
        .unwrap();
    assert_eq!(output.status.code(), Some(1), "{output:?}");
}

/// `designer/critique-storage`'s `slug` subcommand is pure string logic —
/// no filesystem writes — and a clean way to prove the CLI dispatch works.
#[test]
fn native_script_designer_critique_storage_slug() {
    let output = rightkit_child_process::command_std(env!("CARGO_BIN_EXE_legion"))
        .args(["script", "designer/critique-storage", "slug", "src/App.tsx"])
        .output()
        .unwrap();
    assert_eq!(output.status.code(), Some(0), "{output:?}");
    let stdout = String::from_utf8_lossy(&output.stdout);
    assert!(stdout.trim().contains("app"), "unexpected slug: {stdout}");
}

#[test]
fn native_script_list_includes_dispatch_and_seo_ports() {
    let output = rightkit_child_process::command_std(env!("CARGO_BIN_EXE_legion"))
        .args(["script", "--list"])
        .output()
        .unwrap();
    assert_eq!(output.status.code(), Some(0), "{output:?}");
    let stdout = String::from_utf8_lossy(&output.stdout);
    let value: serde_json::Value = serde_json::from_str(stdout.trim()).unwrap();
    let scripts: Vec<&str> = value["scripts"]
        .as_array()
        .unwrap()
        .iter()
        .map(|v| v.as_str().unwrap())
        .collect();
    for name in [
        "dispatch/validate-dispatch",
        "tasklist/validate-tasklist",
        "seo/google_report",
    ] {
        assert!(scripts.contains(&name), "expected {name} in {scripts:?}");
    }
}

/// Missing positional `dispatch` argument is an argparse-style usage error
/// (exit code 2), mirroring `validate-dispatch.py`'s own `argparse` failure.
#[test]
fn native_script_dispatch_validate_dispatch_missing_args_exits_2() {
    let output = rightkit_child_process::command_std(env!("CARGO_BIN_EXE_legion"))
        .args(["script", "dispatch/validate-dispatch"])
        .output()
        .unwrap();
    assert_eq!(output.status.code(), Some(2), "{output:?}");
}

/// A dispatch file that does not exist on disk fails the `is_file()`
/// pre-check with exit code 2 and the same `FAIL: dispatch file not found`
/// message the Python `main()` prints.
#[test]
fn native_script_dispatch_validate_dispatch_missing_file_exits_2() {
    let output = rightkit_child_process::command_std(env!("CARGO_BIN_EXE_legion"))
        .args([
            "script",
            "dispatch/validate-dispatch",
            "/nonexistent/does-not-exist.md",
            "--template-self-check",
        ])
        .output()
        .unwrap();
    assert_eq!(output.status.code(), Some(2), "{output:?}");
    let stderr = String::from_utf8_lossy(&output.stderr);
    assert!(stderr.contains("FAIL: dispatch file not found"), "{stderr}");
}

/// Missing positional `packets` argument is an argparse-style usage error
/// (exit code 2), mirroring `validate-tasklist.py`'s own `argparse` failure.
#[test]
fn native_script_tasklist_validate_tasklist_missing_args_exits_2() {
    let output = rightkit_child_process::command_std(env!("CARGO_BIN_EXE_legion"))
        .args(["script", "tasklist/validate-tasklist"])
        .output()
        .unwrap();
    assert_eq!(output.status.code(), Some(2), "{output:?}");
}

/// A packet file that does not exist fails the per-packet pre-check with
/// exit code 2, run entirely in-process (no Python subprocess spawned).
#[test]
fn native_script_tasklist_validate_tasklist_missing_packet_exits_2() {
    let output = rightkit_child_process::command_std(env!("CARGO_BIN_EXE_legion"))
        .args([
            "script",
            "tasklist/validate-tasklist",
            "/nonexistent/packet.json",
        ])
        .output()
        .unwrap();
    assert_eq!(output.status.code(), Some(2), "{output:?}");
    let stderr = String::from_utf8_lossy(&output.stderr);
    assert!(stderr.contains("FAIL: packet file not found"), "{stderr}");
}

/// `seo/google_report` with a `--data` file that does not exist fails with
/// the same "Error reading data file" message `google_report.py` prints.
#[test]
fn native_script_seo_google_report_missing_data_file_exits_1() {
    let output = rightkit_child_process::command_std(env!("CARGO_BIN_EXE_legion"))
        .args([
            "script",
            "seo/google_report",
            "--type",
            "cwv-audit",
            "--domain",
            "example.com",
            "--format",
            "html",
            "--data",
            "/nonexistent/report-data.json",
        ])
        .output()
        .unwrap();
    assert_eq!(output.status.code(), Some(1), "{output:?}");
    let stderr = String::from_utf8_lossy(&output.stderr);
    assert!(stderr.contains("Error reading data file"), "{stderr}");
}

/// `legion script --list` must include the SC4c handoff ports.
#[test]
fn native_script_list_includes_handoff_ports() {
    let output = rightkit_child_process::command_std(env!("CARGO_BIN_EXE_legion"))
        .args(["script", "--list"])
        .output()
        .unwrap();
    assert_eq!(output.status.code(), Some(0), "{output:?}");
    let stdout = String::from_utf8_lossy(&output.stdout);
    let value: serde_json::Value = serde_json::from_str(stdout.trim()).unwrap();
    let scripts: Vec<&str> = value["scripts"]
        .as_array()
        .unwrap()
        .iter()
        .map(|v| v.as_str().unwrap())
        .collect();
    for name in ["handoff/validate-handoff", "handoff/transcript-handoff"] {
        assert!(scripts.contains(&name), "expected {name} in {scripts:?}");
    }
}

/// `handoff/validate-handoff` on a missing file: matches the Python's
/// `FAIL: handoff file not found: ...` to stderr, exit 2.
#[test]
fn native_script_handoff_validate_handoff_missing_file_exits_2() {
    let output = rightkit_child_process::command_std(env!("CARGO_BIN_EXE_legion"))
        .args([
            "script",
            "handoff/validate-handoff",
            "/nonexistent/handoff.md",
            "--template-self-check",
        ])
        .output()
        .unwrap();
    assert_eq!(output.status.code(), Some(2), "{output:?}");
    let stderr = String::from_utf8_lossy(&output.stderr);
    assert!(stderr.contains("handoff file not found"), "{stderr}");
}

/// `handoff/validate-handoff` with no receipt mode and not a template
/// self-check: `FAIL: exactly one receipt mode is required`, exit 1.
#[test]
fn native_script_handoff_validate_handoff_requires_receipt_mode() {
    let dir = std::env::temp_dir();
    let path = dir.join(format!(
        "legion-script-cli-handoff-{}-{}.md-{}",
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
    std::fs::write(&path, "not a real handoff\n").unwrap();
    let output = rightkit_child_process::command_std(env!("CARGO_BIN_EXE_legion"))
        .args(["script", "handoff/validate-handoff", path.to_str().unwrap()])
        .output()
        .unwrap();
    if let Err(error) = std::fs::remove_file(&path) {
        eprintln!("test cleanup failed: {error}");
    }
    assert_eq!(output.status.code(), Some(1), "{output:?}");
    let stdout = String::from_utf8_lossy(&output.stdout);
    assert!(
        stdout.contains("exactly one receipt mode is required"),
        "{stdout}"
    );
}

/// `handoff/transcript-handoff bootstrap` with no session on this host
/// fails closed the same way the Python did (`FAIL: ...`), proving the
/// dispatcher reaches the real port rather than Legion's own usage path.
#[test]
fn native_script_handoff_transcript_handoff_bootstrap_no_session_fails() {
    let dir = std::env::temp_dir().join(format!(
        "legion-script-cli-home-{}-{}-{}",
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
    std::fs::create_dir_all(&dir).unwrap();
    let output = rightkit_child_process::command_std(env!("CARGO_BIN_EXE_legion"))
        .env("HOME", &dir)
        .args([
            "script",
            "handoff/transcript-handoff",
            "bootstrap",
            "--platform",
            "codex",
            "--home",
            dir.to_str().unwrap(),
        ])
        .output()
        .unwrap();
    match rightkit_fs::remove_tree(&dir, &rightkit_fs::RemoveOptions::new()) {
        Ok(report) if report.retained > 0 => eprintln!(
            "test cleanup failed: {} entries retained in {:?}",
            report.retained, dir
        ),
        Ok(_) => {}
        Err(error) => eprintln!("test cleanup failed: {error}"),
    }
    // No .codex/sessions under a fresh temp HOME, so resolution must fail
    // closed (non-zero), never fall through to Legion's own "unknown
    // script" usage path.
    assert_ne!(output.status.code(), Some(4), "{output:?}");
    let stdout = String::from_utf8_lossy(&output.stdout);
    assert!(stdout.contains("FAIL"), "{stdout}");
}

/// `handoff/transcript-handoff` with an unrecognized subcommand: exit 2,
/// matching argparse's own error-exit code shape.
#[test]
fn native_script_handoff_transcript_handoff_unknown_command_exits_2() {
    let output = rightkit_child_process::command_std(env!("CARGO_BIN_EXE_legion"))
        .args(["script", "handoff/transcript-handoff", "nope"])
        .output()
        .unwrap();
    assert_eq!(output.status.code(), Some(2), "{output:?}");
}

#[test]
fn native_script_list_includes_sc4d_ports() {
    let output = rightkit_child_process::command_std(env!("CARGO_BIN_EXE_legion"))
        .args(["script", "--list"])
        .output()
        .unwrap();
    assert_eq!(output.status.code(), Some(0), "{output:?}");
    let stdout = String::from_utf8_lossy(&output.stdout);
    let value: serde_json::Value = serde_json::from_str(stdout.trim()).unwrap();
    let scripts: Vec<&str> = value["scripts"]
        .as_array()
        .unwrap()
        .iter()
        .map(|v| v.as_str().unwrap())
        .collect();
    for name in [
        "alchemist/parse_events",
        "alchemist/viewer",
        "brand-identity/color-check",
        "council/digest",
        "council/nim-seat",
        "council/validate-external-review-packet",
        "council/validate-record",
        "seo/provider_registry",
        "seo/question_inventory",
        "seo/query_ownership",
        "seo/render_gap",
        "seo/templated_metadata",
    ] {
        assert!(scripts.contains(&name), "expected {name} in {scripts:?}");
    }
}

#[test]
fn native_script_council_validate_external_review_packet_missing_file_exits_2() {
    let output = rightkit_child_process::command_std(env!("CARGO_BIN_EXE_legion"))
        .args([
            "script",
            "council/validate-external-review-packet",
            "/nonexistent/packet.md",
        ])
        .output()
        .unwrap();
    assert_eq!(output.status.code(), Some(2), "{output:?}");
}

#[test]
fn native_script_council_routes_help_exits_0() {
    for key in [
        "council/digest",
        "council/nim-seat",
        "council/validate-record",
        "council/validate-external-review-packet",
    ] {
        let output = rightkit_child_process::command_std(env!("CARGO_BIN_EXE_legion"))
            .args(["script", key, "--help"])
            .output()
            .unwrap();
        assert_eq!(output.status.code(), Some(0), "{key}: {output:?}");
    }
}

#[test]
fn native_script_council_validate_record_rejects_unverified_digest() {
    let dir = std::env::temp_dir().join(format!("legion-council-record-{}", std::process::id()));
    std::fs::create_dir_all(&dir).unwrap();
    let path = dir.join("record.json");
    std::fs::write(
        &path,
        r#"{"mode":"BLOCKER_CONSULT","round":1,"outcome":"CONTRACT_SAFE","integrity":{"digestVerified":false},"seats":[{"isolated":true}]}"#,
    )
    .unwrap();
    let output = rightkit_child_process::command_std(env!("CARGO_BIN_EXE_legion"))
        .args(["script", "council/validate-record"])
        .arg(&path)
        .output()
        .unwrap();
    match rightkit_fs::remove_tree(&dir, &rightkit_fs::RemoveOptions::new()) {
        Ok(report) if report.retained > 0 => eprintln!(
            "test cleanup failed: {} entries retained in {:?}",
            report.retained, dir
        ),
        Ok(_) => {}
        Err(error) => eprintln!("test cleanup failed: {error}"),
    }
    assert_eq!(output.status.code(), Some(1), "{output:?}");
    let stdout = String::from_utf8_lossy(&output.stdout);
    assert!(stdout.contains("digestVerified"), "{stdout}");
}

fn council_v2_seat(side: &str, stance: &str, card: &str, challenging: bool) -> serde_json::Value {
    let mut seat = serde_json::json!({
        "seatId": format!("seat-{stance}"),
        "side": side,
        "stance": stance,
        "lens": format!("{stance}/code:{card}"),
        "cli": "claude",
        "requestedModel": "opus",
        "reportedModel": "opus",
        "status": "RETURNED",
        "isolated": true,
        "timing": {"startedAt": null, "completedAt": null, "durationMs": 1},
        "requirementTrace": [{"requirement": "r", "status": "MET", "evidence": "e"}],
        "framingCheck": {"matchesUserIntent": true},
        "findings": [],
    });
    if challenging {
        seat["position"] = serde_json::json!("SUPPORTED");
        seat["score"] = serde_json::json!(8);
        seat["scores"] = serde_json::json!({"correctness": 8});
    }
    seat
}

/// Writes a v2 request plus a matching BLOCKER_CONSULT record (digest computed by the real
/// `council/digest` script), lets `edit` change the record, and returns validate-record output.
fn council_v2_validate(
    tag: &str,
    edit: impl FnOnce(&mut serde_json::Value),
) -> (Option<i32>, String) {
    let dir = std::env::temp_dir().join(format!("legion-council-v2-{tag}-{}", std::process::id()));
    std::fs::create_dir_all(&dir).unwrap();
    let request_path = dir.join("request.json");
    let record_path = dir.join("record.json");
    let mut request = serde_json::json!({
        "requestId": "req_01HZX3Q8Z9K2M4N6P8R0S2T4V6",
        "mode": "BLOCKER_CONSULT",
        "round": 1,
        "sourceRevision": "abcdef1234",
    });
    std::fs::write(&request_path, request.to_string()).unwrap();
    let digest_out = rightkit_child_process::command_std(env!("CARGO_BIN_EXE_legion"))
        .args(["script", "council/digest"])
        .arg(&request_path)
        .output()
        .unwrap();
    assert_eq!(digest_out.status.code(), Some(0), "{digest_out:?}");
    let digest = String::from_utf8_lossy(&digest_out.stdout)
        .trim()
        .to_string();
    request["packetDigest"] = serde_json::json!(digest);
    std::fs::write(&request_path, request.to_string()).unwrap();
    let mut record = serde_json::json!({
        "schemaVersion": 2,
        "kind": "legion-council-record",
        "recordId": "CV-1",
        "requestId": "req_01HZX3Q8Z9K2M4N6P8R0S2T4V6",
        "mode": "BLOCKER_CONSULT",
        "round": 1,
        "packetDigest": digest,
        "sourceRevision": "abcdef1234",
        "seats": [
            council_v2_seat("HELPFUL", "improvement-path", "senior-developer", false),
            council_v2_seat("CHALLENGING", "red-team", "lead-architect", true),
            council_v2_seat("CHALLENGING", "security-ops", "security-reliability-reviewer", true),
        ],
        "adjudication": {
            "model": "astra-6",
            "requirementTrace": [{"requirement": "r", "status": "MET", "evidence": "e"}],
            "findingRulings": [],
            "findings": [],
            "dissents": [],
            "verdict": "CONTRACT_SAFE",
            "ruledBy": "ADJUDICATOR",
        },
        "outcome": "CONTRACT_SAFE",
        "integrity": {
            "digestVerified": true,
            "baselineHead": "abcdef1234",
            "baselineStatusDigest": "sha256:status",
            "mutationDetected": false,
        },
    });
    edit(&mut record);
    std::fs::write(&record_path, record.to_string()).unwrap();
    let output = rightkit_child_process::command_std(env!("CARGO_BIN_EXE_legion"))
        .args(["script", "council/validate-record"])
        .arg(&record_path)
        .arg("--request")
        .arg(&request_path)
        .output()
        .unwrap();
    match rightkit_fs::remove_tree(&dir, &rightkit_fs::RemoveOptions::new()) {
        Ok(report) if report.retained > 0 => eprintln!(
            "test cleanup failed: {} entries retained in {:?}",
            report.retained, dir
        ),
        Ok(_) => {}
        Err(error) => eprintln!("test cleanup failed: {error}"),
    }
    (
        output.status.code(),
        String::from_utf8_lossy(&output.stdout).to_string(),
    )
}

#[test]
fn native_script_council_validate_record_accepts_valid_v2_record() {
    let (code, stdout) = council_v2_validate("valid", |_| {});
    assert_eq!(code, Some(0), "{stdout}");
    assert!(stdout.contains("PASS"), "{stdout}");
}

#[test]
fn native_script_council_validate_record_enforces_v2_rules() {
    // a failed CHALLENGING seat means the outcome must be INSUFFICIENT_EVIDENCE
    let (code, stdout) = council_v2_validate("failed", |r| {
        r["seats"][1]["status"] = serde_json::json!("FAILED");
    });
    assert_eq!(code, Some(1), "{stdout}");
    assert!(
        stdout.contains("expected INSUFFICIENT_EVIDENCE"),
        "{stdout}"
    );

    // a merged P0 finding cannot be CONTRACT_SAFE
    let (code, stdout) = council_v2_validate("p0", |r| {
        r["adjudication"]["findings"] = serde_json::json!([{
            "findingId": "F-1",
            "statement": "breaks the contract",
            "tier": "P0",
            "classification": "IN_SCOPE_DEFECT",
            "raisedBy": ["red-team/code:lead-architect"],
        }]);
        r["adjudication"]["findingRulings"] =
            serde_json::json!([{"findingId": "F-1", "ruling": "VERIFIED", "reason": "reproduced"}]);
    });
    assert_eq!(code, Some(1), "{stdout}");
    assert!(
        stdout.contains("the verdict must be AMENDMENT_REQUIRED"),
        "{stdout}"
    );

    // a HELPFUL seat must not carry a score
    let (code, stdout) = council_v2_validate("helpful-score", |r| {
        r["seats"][0]["score"] = serde_json::json!(7);
    });
    assert_eq!(code, Some(1), "{stdout}");
    assert!(stdout.contains("must not carry score"), "{stdout}");

    // a fourth seat breaks the BLOCKER_CONSULT panel
    let (code, stdout) = council_v2_validate("four-seats", |r| {
        let extra = council_v2_seat("CHALLENGING", "minimize", "senior-developer", true);
        r["seats"].as_array_mut().unwrap().push(extra);
    });
    assert_eq!(code, Some(1), "{stdout}");
    assert!(
        stdout.contains("needs exactly 3 seats, found 4"),
        "{stdout}"
    );
}

#[test]
fn native_script_brand_identity_color_check_contrast() {
    let output = rightkit_child_process::command_std(env!("CARGO_BIN_EXE_legion"))
        .args([
            "script",
            "brand-identity/color-check",
            "contrast",
            "#000000",
            "#ffffff",
        ])
        .output()
        .unwrap();
    assert_eq!(output.status.code(), Some(0), "{output:?}");
    let stdout = String::from_utf8_lossy(&output.stdout);
    assert!(
        stdout.contains("\"ratio\": 21.0") || stdout.contains("\"ratio\": 21"),
        "{stdout}"
    );
}

#[test]
fn native_script_brand_identity_color_check_bad_usage_exits_2() {
    let output = rightkit_child_process::command_std(env!("CARGO_BIN_EXE_legion"))
        .args(["script", "brand-identity/color-check"])
        .output()
        .unwrap();
    assert_eq!(output.status.code(), Some(2), "{output:?}");
}

#[test]
fn native_script_seo_provider_registry_discover() {
    let output = rightkit_child_process::command_std(env!("CARGO_BIN_EXE_legion"))
        .args(["script", "seo/provider_registry", "discover"])
        .current_dir(PathBuf::from(env!("CARGO_MANIFEST_DIR")).join("../../.."))
        .output()
        .unwrap();
    assert_eq!(output.status.code(), Some(0), "{output:?}");
}

#[test]
fn native_script_seo_question_inventory_missing_input_exits_2() {
    let output = rightkit_child_process::command_std(env!("CARGO_BIN_EXE_legion"))
        .args(["script", "seo/question_inventory"])
        .output()
        .unwrap();
    assert_eq!(output.status.code(), Some(2), "{output:?}");
}

#[test]
fn native_script_seo_query_ownership_missing_input_exits_2() {
    let output = rightkit_child_process::command_std(env!("CARGO_BIN_EXE_legion"))
        .args(["script", "seo/query_ownership"])
        .output()
        .unwrap();
    assert_eq!(output.status.code(), Some(2), "{output:?}");
}

#[test]
fn native_script_seo_templated_metadata_missing_input_exits_2() {
    let output = rightkit_child_process::command_std(env!("CARGO_BIN_EXE_legion"))
        .args(["script", "seo/templated_metadata"])
        .output()
        .unwrap();
    assert_eq!(output.status.code(), Some(2), "{output:?}");
}

#[test]
fn native_script_seo_render_gap_missing_url_exits_2() {
    let output = rightkit_child_process::command_std(env!("CARGO_BIN_EXE_legion"))
        .args(["script", "seo/render_gap"])
        .output()
        .unwrap();
    assert_eq!(output.status.code(), Some(2), "{output:?}");
}

#[test]
fn native_script_alchemist_parse_events_requires_stream_or_summary() {
    use std::process::Stdio;
    let output = rightkit_child_process::command_std(env!("CARGO_BIN_EXE_legion"))
        .args(["script", "alchemist/parse_events"])
        .stdin(Stdio::null())
        .output()
        .unwrap();
    assert_eq!(output.status.code(), Some(2), "{output:?}");
}

#[test]
fn native_script_alchemist_parse_events_stream_mode() {
    use std::io::Write as _;
    use std::process::Stdio;
    let mut child = rightkit_child_process::command_std(env!("CARGO_BIN_EXE_legion"))
        .args(["script", "alchemist/parse_events", "--stream"])
        .stdin(Stdio::piped())
        .stdout(Stdio::piped())
        .stderr(Stdio::piped())
        .spawn()
        .unwrap();
    child
        .stdin
        .as_mut()
        .unwrap()
        .write_all(b"{\"type\":\"agent_message\",\"text\":\"hello\"}\n")
        .unwrap();
    let output = child.wait_with_output().unwrap();
    assert_eq!(output.status.code(), Some(0), "{output:?}");
    let stdout = String::from_utf8_lossy(&output.stdout);
    assert!(stdout.contains("hello"), "{stdout}");
}

#[test]
fn native_script_list_includes_sc5_entries() {
    let output = rightkit_child_process::command_std(env!("CARGO_BIN_EXE_legion"))
        .args(["script", "--list"])
        .output()
        .unwrap();
    assert_eq!(output.status.code(), Some(0), "{output:?}");
    let stdout = String::from_utf8_lossy(&output.stdout);
    let value: serde_json::Value = serde_json::from_str(stdout.trim()).unwrap();
    let scripts: Vec<&str> = value["scripts"]
        .as_array()
        .unwrap()
        .iter()
        .map(|v| v.as_str().unwrap())
        .collect();
    for name in [
        "designer/export-deck-pdf",
        "qa/qa-shot",
        "qa/qa-functional",
        "foundation/validate-atom-report",
        "foundation/export-analytics",
        "seo/banana-presets",
        "seo/banana-cost-tracker",
        "seo/banana-generate",
    ] {
        assert!(scripts.contains(&name), "expected {name} in {scripts:?}");
    }
}

#[test]
fn native_script_foundation_validate_atom_report_requires_mode() {
    let output = rightkit_child_process::command_std(env!("CARGO_BIN_EXE_legion"))
        .args(["script", "foundation/validate-atom-report", "report.md"])
        .output()
        .unwrap();
    assert_eq!(output.status.code(), Some(1), "{output:?}");
    let stderr = String::from_utf8_lossy(&output.stderr);
    assert!(stderr.contains("usage:"), "{stderr}");
}

#[test]
fn native_script_foundation_validate_atom_report_passes_clean_report() {
    let dir = std::env::temp_dir().join(format!(
        "legion-atom-report-{}-{}-{}",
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
    std::fs::create_dir_all(&dir).unwrap();
    let report = dir.join("report.md");
    std::fs::write(
        &report,
        "| Platform | Domain | Atom | Definition / boundary | Source evidence |\n\
         | --- | --- | --- | --- | --- |\n\
         | macOS | Paste | Clipboard transaction | boundary text | some/path.rs |\n",
    )
    .unwrap();
    let output = rightkit_child_process::command_std(env!("CARGO_BIN_EXE_legion"))
        .args([
            "script",
            "foundation/validate-atom-report",
            report.to_str().unwrap(),
            "--mode",
            "inventory",
        ])
        .output()
        .unwrap();
    assert_eq!(output.status.code(), Some(0), "{output:?}");
    let stdout = String::from_utf8_lossy(&output.stdout);
    assert!(stdout.starts_with("PASS:"), "{stdout}");
    match rightkit_fs::remove_tree(&dir, &rightkit_fs::RemoveOptions::new()) {
        Ok(report) if report.retained > 0 => eprintln!(
            "test cleanup failed: {} entries retained in {:?}",
            report.retained, dir
        ),
        Ok(_) => {}
        Err(error) => eprintln!("test cleanup failed: {error}"),
    }
}

#[test]
fn native_script_seo_banana_presets_requires_command() {
    let output = rightkit_child_process::command_std(env!("CARGO_BIN_EXE_legion"))
        .args(["script", "seo/banana-presets"])
        .output()
        .unwrap();
    assert_eq!(output.status.code(), Some(1), "{output:?}");
}

#[test]
fn native_script_seo_banana_cost_tracker_estimate() {
    let output = rightkit_child_process::command_std(env!("CARGO_BIN_EXE_legion"))
        .args([
            "script",
            "seo/banana-cost-tracker",
            "estimate",
            "--model",
            "gemini-3.1-flash-image-preview",
            "--resolution",
            "2K",
            "--count",
            "10",
        ])
        .output()
        .unwrap();
    assert_eq!(output.status.code(), Some(0), "{output:?}");
    let stdout = String::from_utf8_lossy(&output.stdout);
    assert!(stdout.contains("Total est:"), "{stdout}");
}

/// `legion script designer/hook` never breaks the caller's turn: malformed
/// (empty) stdin must still exit 0, matching `hook.mjs`'s
/// "always exit 0" contract.
#[test]
fn native_script_designer_hook_empty_stdin_exits_zero() {
    use std::io::Write;
    use std::process::Stdio;
    let mut child = rightkit_child_process::command_std(env!("CARGO_BIN_EXE_legion"))
        .args(["script", "designer/hook"])
        .stdin(Stdio::piped())
        .stdout(Stdio::piped())
        .stderr(Stdio::piped())
        .spawn()
        .unwrap();
    child.stdin.take().unwrap().write_all(b"").unwrap();
    let output = child.wait_with_output().unwrap();
    assert_eq!(output.status.code(), Some(0), "{output:?}");
}

/// The re-entrancy guard (`IMPECCABLE_HOOK_DEPTH`) must still short-circuit
/// through the native dispatcher, same as the JS shim.
#[test]
fn native_script_designer_hook_reentrant_guard_exits_zero() {
    use std::io::Write;
    use std::process::Stdio;
    let mut child = rightkit_child_process::command_std(env!("CARGO_BIN_EXE_legion"))
        .env("IMPECCABLE_HOOK_DEPTH", "1")
        .args(["script", "designer/hook"])
        .stdin(Stdio::piped())
        .stdout(Stdio::piped())
        .stderr(Stdio::piped())
        .spawn()
        .unwrap();
    child.stdin.take().unwrap().write_all(b"{}").unwrap();
    let output = child.wait_with_output().unwrap();
    assert_eq!(output.status.code(), Some(0), "{output:?}");
}

/// `legion script designer/hook-before-edit` on malformed stdin must allow
/// (never deny/crash), matching `hook-before-edit.mjs`'s
/// "never break a turn accidentally" contract.
#[test]
fn native_script_designer_hook_before_edit_malformed_stdin_allows() {
    use std::io::Write;
    use std::process::Stdio;
    let mut child = rightkit_child_process::command_std(env!("CARGO_BIN_EXE_legion"))
        .args(["script", "designer/hook-before-edit"])
        .stdin(Stdio::piped())
        .stdout(Stdio::piped())
        .stderr(Stdio::piped())
        .spawn()
        .unwrap();
    child.stdin.take().unwrap().write_all(b"not json").unwrap();
    let output = child.wait_with_output().unwrap();
    assert_eq!(output.status.code(), Some(0), "{output:?}");
    let stdout = String::from_utf8_lossy(&output.stdout);
    let value: serde_json::Value = serde_json::from_str(stdout.trim()).unwrap();
    assert_eq!(value["permission"], "allow");
}

/// Exercise native incoming continuity through installed-style script routing.
#[test]
fn native_script_continuity_roundtrip_and_tamper_rejection() {
    let dir = std::env::temp_dir().join(format!(
        "legion-continuity-{}-{}-{}",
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
    std::fs::create_dir_all(&dir).unwrap();
    let home = dir.as_path();
    let sessions = home.join(".codex/sessions/2026/10/08");
    std::fs::create_dir_all(&sessions).unwrap();
    let source = sessions.join("session-1.jsonl");
    let workspace = home.to_str().unwrap();
    let rows = [
        serde_json::json!({"type":"session_meta","payload":{"id":"session-1","cwd":workspace}}),
        serde_json::json!({"type":"response_item","payload":{"type":"message","id":"message-1","role":"user","content":[{"type":"input_text","text":"Continue continuity repair & preserve source binding."}]}}),
        serde_json::json!({"type":"response_item","payload":{"type":"message","role":"assistant","content":[{"type":"output_text","text":"Native implementation is in progress."}]}}),
    ];
    let transcript = rows
        .iter()
        .map(|row| format!("{row}\n"))
        .collect::<String>();
    std::fs::write(&source, &transcript).unwrap();
    // Bootstrap requires the source's live-state block and fills its open-items ledger from the
    // workspace's git state (rightkit-agent-orchestration-handoff 0.1.2), so the workspace is a
    // repository; its untracked transcript becomes the one prefilled ledger row.
    let init = rightkit_child_process::command_std("git")
        .args(["init", "-q"])
        .current_dir(home)
        .output()
        .unwrap();
    assert!(init.status.success(), "{init:?}");
    let live_state = home.join("live-state.json");
    let block = serde_json::json!({
        "schema": "legion.handoff.source-block.v1",
        "trust": "source_assertion",
        "in_flight": [],
        "memory": {"absent_reason": "test fixture has no memory directory"},
    });
    std::fs::write(&live_state, block.to_string()).unwrap();
    let saved_block = home.join("session-1.source-block.json");
    let bootstrap = rightkit_child_process::command_std(env!("CARGO_BIN_EXE_legion"))
        .args([
            "script",
            "handoff/transcript-handoff",
            "bootstrap",
            "--platform",
            "codex",
            "--session-id",
            "session-1",
            "--workspace",
            workspace,
            "--home",
            workspace,
            "--live-state",
            live_state.to_str().unwrap(),
            "--live-state-out",
            saved_block.to_str().unwrap(),
            "--json",
        ])
        .output()
        .unwrap();
    assert!(bootstrap.status.success(), "{bootstrap:?}");
    let pointer = home.join("pointer.json");
    std::fs::write(&pointer, &bootstrap.stdout).unwrap();
    // Source may continue writing after bootstrap; target must ignore that tail.
    std::fs::write(
        &source,
        format!("{transcript}{{\"type\":\"untrusted_tail\"}}\n"),
    )
    .unwrap();
    let context_path = home.join("session.context.json");
    let output = rightkit_child_process::command_std(env!("CARGO_BIN_EXE_legion"))
        .args([
            "script",
            "handoff/transcript-handoff",
            "continuity",
            "--pointer",
            pointer.to_str().unwrap(),
            "--output",
            context_path.to_str().unwrap(),
        ])
        .output()
        .unwrap();
    assert!(output.status.success(), "{output:?}");
    let bytes = std::fs::read(&context_path).unwrap();
    let context: serde_json::Value = serde_json::from_slice(&bytes).unwrap();
    assert_eq!(context["source"]["prefixVerified"], true);
    assert_eq!(
        context["userRequests"][0]["text"],
        "Continue continuity repair & preserve source binding."
    );
    assert!(!String::from_utf8_lossy(&bytes).contains("untrusted_tail"));
    let receipt = home.join("session.context.receipt.json");
    let verify = || {
        rightkit_child_process::command_std(env!("CARGO_BIN_EXE_legion"))
            .args([
                "script",
                "handoff/transcript-handoff",
                "continuity",
                "--output",
                context_path.to_str().unwrap(),
                "--verify-receipt",
                receipt.to_str().unwrap(),
            ])
            .output()
            .unwrap()
    };
    assert!(verify().status.success());
    let mut tampered = bytes.clone();
    tampered.push(b' ');
    std::fs::write(&context_path, &tampered).unwrap();
    assert!(!verify().status.success());
    assert_eq!(std::fs::read(&context_path).unwrap(), tampered);
    let original_source = std::fs::read(&source).unwrap();
    let overwrite = rightkit_child_process::command_std(env!("CARGO_BIN_EXE_legion"))
        .args([
            "script",
            "handoff/transcript-handoff",
            "continuity",
            "--pointer",
            pointer.to_str().unwrap(),
            "--output",
            source.to_str().unwrap(),
        ])
        .output()
        .unwrap();
    assert!(!overwrite.status.success());
    assert_eq!(std::fs::read(&source).unwrap(), original_source);
    match rightkit_fs::remove_tree(&dir, &rightkit_fs::RemoveOptions::new()) {
        Ok(report) if report.retained > 0 => eprintln!(
            "test cleanup failed: {} entries retained in {:?}",
            report.retained, dir
        ),
        Ok(_) => {}
        Err(error) => eprintln!("test cleanup failed: {error}"),
    }
}

/// Previously library-only ports are reachable through `legion script`.
#[test]
fn native_script_list_includes_wired_library_ports() {
    let output = rightkit_child_process::command_std(env!("CARGO_BIN_EXE_legion"))
        .args(["script", "--list"])
        .output()
        .unwrap();
    assert_eq!(output.status.code(), Some(0), "{output:?}");
    let stdout = String::from_utf8_lossy(&output.stdout);
    let value: serde_json::Value = serde_json::from_str(stdout.trim()).unwrap();
    let scripts: Vec<&str> = value["scripts"]
        .as_array()
        .unwrap()
        .iter()
        .map(|v| v.as_str().unwrap())
        .collect();
    for name in [
        "designer/convert-formats",
        "dispatch/validate-route",
        "seo/ai_visibility_import",
        "seo/checklist_compiler",
        "seo/contracts",
        "seo/coverage",
        "seo/page_engine",
        "seo/source_freshness",
        "seo/validate-schema",
        "seo/analyze_visual",
        "seo/capture_screenshot",
    ] {
        assert!(scripts.contains(&name), "expected {name} in {scripts:?}");
    }
}

#[test]
fn native_script_seo_coverage_reports_pass_and_fail() {
    let dir = std::env::temp_dir().join(format!("legion-seo-coverage-{}", std::process::id()));
    std::fs::create_dir_all(&dir).unwrap();
    let pass = dir.join("pass.json");
    std::fs::write(&pass, r#"[{"id":"a","status":"pass"}]"#).unwrap();
    let ok = rightkit_child_process::command_std(env!("CARGO_BIN_EXE_legion"))
        .args(["script", "seo/coverage", pass.to_str().unwrap()])
        .output()
        .unwrap();
    assert_eq!(ok.status.code(), Some(0), "{ok:?}");
    let fail = dir.join("fail.json");
    std::fs::write(&fail, r#"[{"id":"a","status":"fail","critical":true}]"#).unwrap();
    let bad = rightkit_child_process::command_std(env!("CARGO_BIN_EXE_legion"))
        .args(["script", "seo/coverage", fail.to_str().unwrap()])
        .output()
        .unwrap();
    assert_eq!(bad.status.code(), Some(1), "{bad:?}");
    match rightkit_fs::remove_tree(&dir, &rightkit_fs::RemoveOptions::new()) {
        Ok(report) if report.retained > 0 => eprintln!(
            "test cleanup failed: {} entries retained in {:?}",
            report.retained, dir
        ),
        Ok(_) => {}
        Err(error) => eprintln!("test cleanup failed: {error}"),
    }
}

/// The SEO closure gate's entry list must match the dispatch table's `seo/*` rows, and every
/// `legion script` entry named by the control catalog must be listed.
#[test]
fn seo_closure_native_entries_match_script_list_and_catalog() {
    let output = rightkit_child_process::command_std(env!("CARGO_BIN_EXE_legion"))
        .args(["script", "--list"])
        .output()
        .unwrap();
    assert_eq!(output.status.code(), Some(0), "{output:?}");
    let stdout = String::from_utf8_lossy(&output.stdout);
    let value: serde_json::Value = serde_json::from_str(stdout.trim()).unwrap();
    let mut listed: Vec<String> = value["scripts"]
        .as_array()
        .unwrap()
        .iter()
        .filter_map(|v| v.as_str())
        .filter_map(|v| v.strip_prefix("seo/"))
        .map(str::to_string)
        .collect();
    listed.sort();
    let mut gate: Vec<String> = legion_runtime::wf_port::w2_033::seo_closure::NATIVE_ENTRIES
        .iter()
        .map(|s| s.to_string())
        .collect();
    gate.sort();
    assert_eq!(
        listed, gate,
        "seo_closure::NATIVE_ENTRIES drifted from the dispatch table"
    );

    let catalog = PathBuf::from(env!("CARGO_MANIFEST_DIR"))
        .join("../../../skills/seo/config/control-catalog.json");
    if let Ok(text) = std::fs::read_to_string(&catalog) {
        let catalog: serde_json::Value = serde_json::from_str(&text).unwrap();
        for phase in catalog["phases"].as_array().into_iter().flatten() {
            for script in phase["scripts"].as_array().into_iter().flatten() {
                let name = script
                    .as_str()
                    .unwrap()
                    .trim_start_matches("legion script ");
                assert!(
                    listed.iter().any(|l| format!("seo/{l}") == name),
                    "catalog names unknown entry {name}"
                );
            }
        }
    }
}

#[test]
fn native_script_council_nim_seat_missing_args_exits_2() {
    let output = rightkit_child_process::command_std(env!("CARGO_BIN_EXE_legion"))
        .args(["script", "council/nim-seat", "--model", "x/y"])
        .output()
        .unwrap();
    assert_eq!(output.status.code(), Some(2), "{output:?}");
}
