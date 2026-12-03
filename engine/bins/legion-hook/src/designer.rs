//! Designer enforcement: a reminder after a UI edit, and a Stop reason when UI work has no rendered capture.
//!
//! One state file per session, `<state root>/designer/<session>.jsonl`, one JSON line per fact:
//! `{"k":"ui","path":..}` (a successful UI edit), `{"k":"capture"}` (a screenshot, `audit-visual` or `qa`),
//! `{"k":"designer"}` (the `legion:designer` skill was loaded) and `{"k":"blocked"}` (Stop already reported
//! the UI edits recorded before it). Every I/O error is swallowed, so the check can never fail the hook.
//!
//! - After a successful Edit, Write or MultiEdit of a UI file, the first edit of each file in a session adds a
//!   short designer reminder as context.
//! - At Stop, UI edits recorded since the last report and no capture anywhere in the session add one reason.
//!   A session that touched no UI is never affected, and a re-entered stop is never refused.
//!
//! Kill switch: `designer` in `LEGION_HOOK_OFF`.

use std::fs;
use std::path::{Path, PathBuf};

use serde_json::{json, Value};

use crate::protocol::{HookRequest, HookResponse};
use crate::state::{
    append_line, edit_path, off, session_id, state_dir, str_field, tool_input, tool_name, Payload,
};

const UI_EXTENSIONS: &[&str] = &["tsx", "jsx", "vue", "svelte", "css", "scss", "html"];
/// Swift and Kotlin files are UI only when their text says so.
const MAX_CONTENT_BYTES: u64 = 512 * 1024;
const MAX_NAMED_FILES: usize = 5;

fn is_event(request: &HookRequest, names: &[&str]) -> bool {
    names.contains(&request.event_type.as_str())
}

// ---------------------------------------------------------------------------------------------
// What counts as UI, and what counts as a capture
// ---------------------------------------------------------------------------------------------

fn extension(path: &Path) -> String {
    path.extension()
        .map(|ext| ext.to_string_lossy().to_lowercase())
        .unwrap_or_default()
}

/// UI by extension alone, or by extension plus the file text for `.swift` and `.kt`.
fn ui_by_text(ext: &str, text: &str) -> bool {
    match ext {
        "swift" => text.contains("View"),
        "kt" => text.contains("@Composable"),
        _ => UI_EXTENSIONS.contains(&ext),
    }
}

/// Is the file at `path` a UI file? Reads `.swift` and `.kt` files (up to `MAX_CONTENT_BYTES`).
fn is_ui_file(path: &Path) -> bool {
    let ext = extension(path);
    if UI_EXTENSIONS.contains(&ext.as_str()) {
        return true;
    }
    if !matches!(ext.as_str(), "swift" | "kt") {
        return false;
    }
    let small = fs::metadata(path).is_ok_and(|meta| meta.len() <= MAX_CONTENT_BYTES);
    small && fs::read_to_string(path).is_ok_and(|text| ui_by_text(&ext, &text))
}

/// The lowercase name of a `Skill` call, without a leading slash.
fn skill_arg(payload: &Payload) -> Option<String> {
    let name = str_field(tool_input(payload)?, &["skill"])?.to_lowercase();
    Some(name.trim_start_matches('/').to_owned())
}

/// A tool call that produces or shows a rendered capture: a screenshot tool or action, a screenshot shell
/// command, or the `audit-visual` or `qa` skill.
fn is_capture(payload: &Payload) -> bool {
    let Some(tool) = tool_name(payload) else {
        return false;
    };
    let lower = tool.to_lowercase();
    if lower == "skill" {
        return skill_arg(payload).is_some_and(|name| {
            name.ends_with("audit-visual") || name == "qa" || name.ends_with(":qa")
        });
    }
    if lower.contains("screenshot") {
        return true;
    }
    let Some(input) = tool_input(payload) else {
        return false;
    };
    if str_field(input, &["action"]).is_some_and(|action| action.eq_ignore_ascii_case("screenshot"))
    {
        return true;
    }
    if matches!(
        lower.as_str(),
        "bash" | "shell" | "shell_command" | "powershell"
    ) {
        let command = crate::command_text(input)
            .unwrap_or_default()
            .to_lowercase();
        return command.contains("screencapture") || command.contains("screenshot");
    }
    false
}

fn loads_designer(payload: &Payload) -> bool {
    tool_name(payload).is_some_and(|tool| tool == "Skill")
        && skill_arg(payload).is_some_and(|name| name == "designer" || name.ends_with(":designer"))
}

// ---------------------------------------------------------------------------------------------
// Session records
// ---------------------------------------------------------------------------------------------

fn record_path(session: &str) -> Option<PathBuf> {
    Some(state_dir("designer")?.join(format!("{session}.jsonl")))
}

fn read_records(session: &str) -> Vec<Value> {
    let text = record_path(session).and_then(|path| fs::read_to_string(path).ok());
    let parse = |line: &str| serde_json::from_str(line).ok();
    text.unwrap_or_default().lines().filter_map(parse).collect()
}

fn write_record(session: &str, record: &Value) {
    if let Some(path) = record_path(session) {
        append_line(&path, &record.to_string());
    }
}

fn has_kind(records: &[Value], kind: &str) -> bool {
    records.iter().any(|row| row["k"] == kind)
}

fn has_path(records: &[Value], path: &str) -> bool {
    records
        .iter()
        .any(|row| row["k"] == "ui" && row["path"] == path)
}

// ---------------------------------------------------------------------------------------------
// After a UI edit
// ---------------------------------------------------------------------------------------------

fn reminder(file: &str, designer_loaded: bool) -> String {
    let load = if designer_loaded {
        ""
    } else {
        "Load legion:designer if it is not loaded. "
    };
    format!(
        "Legion designer: you changed UI in {file}. {load}Render and capture the changed state, then critique it before calling it done."
    )
}

/// PostToolUse and PostToolUseFailure: record this tool call's design facts. Returns the reminder for the
/// first successful UI edit of a file in this session.
pub fn post_tool_context(request: &HookRequest) -> Option<String> {
    if off("designer") || !request.is_post_effect() {
        return None;
    }
    let payload = request.payload.as_object()?;
    let session = session_id(payload)?;
    let failure_event = is_event(request, &["PostToolUseFailure", "post-effect-failure"]);
    if crate::evidence::failed(payload, failure_event) {
        return None;
    }
    if is_capture(payload) {
        write_record(&session, &json!({"k": "capture"}));
    }
    if loads_designer(payload) {
        write_record(&session, &json!({"k": "designer"}));
    }
    let path = edit_path(payload).filter(|path| is_ui_file(path))?;
    let path_text = path.to_string_lossy().into_owned();
    let records = read_records(&session);
    if has_path(&records, &path_text) {
        return None;
    }
    write_record(&session, &json!({"k": "ui", "path": path_text}));
    let file = path.file_name().map_or(path_text.clone(), |name| {
        name.to_string_lossy().into_owned()
    });
    Some(reminder(&file, has_kind(&records, "designer")))
}

// ---------------------------------------------------------------------------------------------
// Stop
// ---------------------------------------------------------------------------------------------

/// The Stop reason for these records, or `None` when no UI was edited since the last report or a capture
/// happened anywhere in the session.
fn stop_reason(records: &[Value]) -> Option<String> {
    if has_kind(records, "capture") {
        return None;
    }
    let start = records.iter().rposition(|row| row["k"] == "blocked");
    let mut files: Vec<&str> = Vec::new();
    for row in &records[start.map_or(0, |index| index + 1)..] {
        let path = row["path"].as_str().filter(|_| row["k"] == "ui");
        if let Some(path) = path.filter(|path| !files.contains(path)) {
            files.push(path);
        }
    }
    if files.is_empty() {
        return None;
    }
    let names: Vec<String> = files
        .iter()
        .take(MAX_NAMED_FILES)
        .map(|path| {
            Path::new(path)
                .file_name()
                .map_or((*path).to_owned(), |name| {
                    name.to_string_lossy().into_owned()
                })
        })
        .collect();
    let more = files.len().saturating_sub(MAX_NAMED_FILES);
    let more = if more > 0 {
        format!(" and {more} more")
    } else {
        String::new()
    };
    Some(format!(
        "UI files changed this session ({}{more}) with no rendered capture: no screenshot, no audit-visual or qa run. The designer work is partial without a rendered capture and a critique. Capture the changed state, or say the work is partial.",
        names.join(", ")
    ))
}

/// Stop: UI edits with no rendered capture send the turn back once per set of edits, never on a re-entered
/// stop.
pub fn stop_check(request: &HookRequest) -> Option<HookResponse> {
    if !is_event(request, &["Stop", "stop"]) || off("designer") {
        return None;
    }
    let payload = request.payload.as_object()?;
    if payload.get("stop_hook_active") == Some(&Value::Bool(true)) {
        return None;
    }
    let session = session_id(payload)?;
    let reason = stop_reason(&read_records(&session))?;
    write_record(&session, &json!({"k": "blocked"}));
    Some(HookResponse::denied(
        request.event_type.clone(),
        "ARC_DESIGNER_CAPTURE",
        reason,
        "strong",
    ))
}

#[cfg(test)]
mod tests {
    use super::*;

    fn payload(value: Value) -> Payload {
        value.as_object().cloned().unwrap_or_default()
    }

    fn ui(path: &str) -> Value {
        json!({"k": "ui", "path": path})
    }

    #[test]
    fn web_and_style_extensions_are_ui() {
        for name in [
            "a.tsx", "a.JSX", "a.vue", "a.svelte", "a.css", "a.scss", "a.html",
        ] {
            assert!(is_ui_file(Path::new(name)), "{name}");
        }
        for name in ["a.rs", "a.ts", "a.md", "a.json", "Makefile", "a.png"] {
            assert!(!is_ui_file(Path::new(name)), "{name}");
        }
    }

    #[test]
    fn swift_needs_a_view_and_kotlin_needs_composable() {
        assert!(ui_by_text(
            "swift",
            "struct Home: View { var body: some View { Text(\"x\") } }"
        ));
        assert!(!ui_by_text("swift", "struct Store { var count = 0 }"));
        assert!(ui_by_text("kt", "@Composable\nfun Home() {}"));
        assert!(!ui_by_text("kt", "class Repo { fun load() {} }"));
        assert!(ui_by_text("css", ""));
        assert!(!ui_by_text("rs", "View @Composable"));
    }

    #[test]
    fn screenshot_tools_actions_and_skills_are_captures() {
        let capture = |value: Value| is_capture(&payload(value));
        assert!(capture(
            json!({"tool_name": "mcp__chrome__browser_take_screenshot", "tool_input": {}})
        ));
        assert!(capture(
            json!({"tool_name": "mcp__Claude_Browser__computer",
                               "tool_input": {"action": "screenshot"}})
        ));
        assert!(capture(json!({"tool_name": "Bash",
                               "tool_input": {"command": "screencapture -x /tmp/a.png"}})));
        assert!(capture(
            json!({"tool_name": "Skill", "tool_input": {"skill": "legion:audit-visual"}})
        ));
        assert!(capture(
            json!({"tool_name": "Skill", "tool_input": {"skill": "legion:qa"}})
        ));
        assert!(capture(
            json!({"tool_name": "Skill", "tool_input": {"skill": "qa"}})
        ));
    }

    #[test]
    fn other_tool_calls_are_not_captures() {
        let capture = |value: Value| is_capture(&payload(value));
        assert!(!capture(
            json!({"tool_name": "Bash", "tool_input": {"command": "ls"}})
        ));
        assert!(!capture(
            json!({"tool_name": "Edit", "tool_input": {"file_path": "/a/screenshot.css"}})
        ));
        assert!(!capture(
            json!({"tool_name": "Skill", "tool_input": {"skill": "legion:designer"}})
        ));
        assert!(!capture(
            json!({"tool_name": "mcp__x__computer", "tool_input": {"action": "left_click"}})
        ));
        assert!(!capture(
            json!({"tool_name": "Skill", "tool_input": {"skill": "legion:qa-extra"}})
        ));
    }

    #[test]
    fn designer_skill_call_is_recognised() {
        let load = |skill: &str| {
            loads_designer(&payload(
                json!({"tool_name": "Skill", "tool_input": {"skill": skill}}),
            ))
        };
        assert!(load("legion:designer"));
        assert!(load("/designer"));
        assert!(!load("legion:writing"));
    }

    #[test]
    fn reminder_is_short_and_names_the_three_steps() {
        let text = reminder("Card.tsx", false);
        assert!(text.contains("Card.tsx"));
        assert!(text.contains("legion:designer"));
        assert!(text.contains("capture"));
        assert!(text.contains("critique"));
        assert!(!reminder("Card.tsx", true).contains("legion:designer"));
        assert!(text.len() < 220);
    }

    #[test]
    fn once_per_file_lookup_matches_the_recorded_path() {
        let records = vec![ui("/a/Card.tsx")];
        assert!(has_path(&records, "/a/Card.tsx"));
        assert!(!has_path(&records, "/a/Other.tsx"));
    }

    #[test]
    fn stop_names_the_ui_files_when_nothing_was_captured() {
        let records = vec![ui("/a/Card.tsx"), ui("/a/card.css"), ui("/a/Card.tsx")];
        let reason = stop_reason(&records).unwrap_or_default();
        assert!(reason.contains("Card.tsx, card.css"));
        assert!(reason.contains("partial"));
        assert!(reason.contains("rendered capture"));
    }

    #[test]
    fn stop_is_silent_without_ui_or_with_a_capture() {
        assert_eq!(stop_reason(&[]), None);
        assert_eq!(stop_reason(&[json!({"k": "designer"})]), None);
        assert_eq!(
            stop_reason(&[ui("/a/Card.tsx"), json!({"k": "capture"})]),
            None
        );
        assert_eq!(
            stop_reason(&[json!({"k": "capture"}), ui("/a/Card.tsx")]),
            None
        );
    }

    #[test]
    fn stop_reports_each_set_of_edits_once() {
        let blocked = json!({"k": "blocked"});
        assert_eq!(stop_reason(&[ui("/a/Card.tsx"), blocked.clone()]), None);
        let reason =
            stop_reason(&[ui("/a/Card.tsx"), blocked, ui("/a/New.vue")]).unwrap_or_default();
        assert!(reason.contains("New.vue"));
        assert!(!reason.contains("Card.tsx"));
    }

    #[test]
    fn stop_names_at_most_five_files() {
        let records: Vec<Value> = (0..7).map(|n| ui(&format!("/a/f{n}.css"))).collect();
        let reason = stop_reason(&records).unwrap_or_default();
        assert!(reason.contains("and 2 more"));
        assert!(!reason.contains("f6.css"));
    }

    #[test]
    fn stop_check_ignores_other_events() {
        let request = HookRequest {
            schema_version: 1,
            kind: "legion-hook-request".into(),
            event_type: "PostToolUse".into(),
            payload: json!({"session_id": "s"}),
        };
        assert!(stop_check(&request).is_none());
    }
}
