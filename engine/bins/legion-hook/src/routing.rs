//! Skill-start records and routing nudges.
//!
//! - Skill-start record: every Legion skill load (a successful `Skill` tool call named `legion:<id>`, or a
//!   prompt that is a Legion slash command) appends one JSON line `{"ts","skill","host","cwd","session"}` to
//!   `<state root>/telemetry/skill-starts.jsonl` (default `~/.legion/telemetry/skill-starts.jsonl`). The append
//!   swallows every I/O error, so the record can never fail the hook.
//! - A failed build or test command (PostToolUse, PostToolUseFailure) adds "load legion:debugger".
//! - A `git commit` about to run (PreToolUse) adds "use legion:commit".
//!
//! Compaction needs no code here: SessionStart already fires with source `compact` (see hooks.json) and
//! `response_value` in `main.rs` prepends the routing index to every SessionStart response.
//!
//! Kill switch: `routing` in `LEGION_HOOK_OFF` silences the nudges; `skill-start` silences the record.

use serde_json::{json, Value};

use crate::protocol::HookRequest;
use crate::state::{
    append_line, ledger, now_secs, off, session_id, state_dir, str_field, tool_input, tool_name,
    Payload,
};

const LOG_FILE: &str = "skill-starts.jsonl";

const DEBUGGER_NUDGE: &str = "Legion: that build or test run failed. Load legion:debugger with the Skill tool and find the root cause before the next run.";
const COMMIT_NUDGE: &str = "Legion: this is a git commit. Use legion:commit (load it with the Skill tool) for the review, verify and commit workflow.";

fn is_event(request: &HookRequest, names: &[&str]) -> bool {
    names.contains(&request.event_type.as_str())
}

// ---------------------------------------------------------------------------------------------
// Skill-start record
// ---------------------------------------------------------------------------------------------

/// The `legion:<id>` a prompt starts, when it is a Legion slash command. `known` says whether a bare
/// `/<id>` names an installed Legion skill.
fn slash_skill(prompt: &str, known: &dyn Fn(&str) -> bool) -> Option<String> {
    let text = prompt.trim_start();
    let word = match text.strip_prefix("<command-name>") {
        Some(rest) => rest.split("</command-name>").next().unwrap_or(""),
        None => text.split_whitespace().next().unwrap_or(""),
    };
    let name = word.trim().strip_prefix('/')?.to_lowercase();
    if let Some(id) = name.strip_prefix("legion:") {
        return (!id.is_empty()).then(|| format!("legion:{id}"));
    }
    let bare_ok = !name.is_empty() && !name.contains([':', '/']);
    let full = format!("legion:{name}");
    (bare_ok && known(&full)).then_some(full)
}

/// The Legion skill this event loads, if any.
fn started_skill(
    request: &HookRequest,
    payload: &Payload,
    known: &dyn Fn(&str) -> bool,
) -> Option<String> {
    if is_event(request, &["PostToolUse", "post-effect"]) {
        if tool_name(payload)? != "Skill" {
            return None;
        }
        let name = str_field(tool_input(payload)?, &["skill"])?.to_lowercase();
        let name = name.trim_start_matches('/');
        if let Some(id) = name.strip_prefix("legion:") {
            return (!id.is_empty()).then(|| format!("legion:{id}"));
        }
        let full = format!("legion:{name}");
        return (!name.contains(':') && known(&full)).then_some(full);
    }
    if is_event(request, &["UserPromptSubmit", "user-prompt-submit"]) {
        let prompt = str_field(payload, &["prompt", "user_prompt", "userPrompt"])?;
        return slash_skill(&prompt, known);
    }
    None
}

/// The log line for a load, or `None` when the event loads no Legion skill.
fn start_record(request: &HookRequest, ts: u64, known: &dyn Fn(&str) -> bool) -> Option<Value> {
    let payload = request.payload.as_object()?;
    let skill = started_skill(request, payload, known)?;
    let codex = payload.get("legion_host").and_then(Value::as_str) == Some("codex");
    Some(json!({
        "ts": ts,
        "skill": skill,
        "host": if codex { "codex" } else { "claude" },
        "cwd": str_field(payload, &["cwd", "workdir"]).unwrap_or_default(),
        "session": session_id(payload).unwrap_or_default(),
    }))
}

/// Append the skill-start record for this event. Never fails: every error is ignored.
pub fn record_skill_start(request: &HookRequest) {
    if off("skill-start") {
        return;
    }
    let known = |full: &str| crate::skills::catalog().iter().any(|entry| entry == full);
    let Some(record) = start_record(request, now_secs(), &known) else {
        return;
    };
    if let Some(dir) = state_dir("telemetry") {
        append_line(&dir.join(LOG_FILE), &record.to_string());
    }
}

// ---------------------------------------------------------------------------------------------
// Shell command classification
// ---------------------------------------------------------------------------------------------

/// The command of a shell tool call.
fn shell_command(payload: &Payload) -> Option<String> {
    if !matches!(
        tool_name(payload)?.as_str(),
        "Bash" | "shell" | "shell_command" | "PowerShell"
    ) {
        return None;
    }
    crate::command_text(tool_input(payload)?)
}

/// The simple commands of a shell line: lowercase words, wrappers (`sudo`, `time`, `VAR=x`) dropped,
/// program name without its directory first.
fn simple_commands(command: &str) -> Vec<Vec<String>> {
    let lower = command.to_lowercase();
    let mut found = Vec::new();
    for segment in lower.split([';', '&', '|', '\n', '(', ')']) {
        let mut words = segment
            .split_whitespace()
            .map(|word| word.trim_matches(['"', '\'']).to_owned())
            .skip_while(|word| {
                word.contains('=')
                    || matches!(
                        word.as_str(),
                        "sudo" | "time" | "env" | "nohup" | "command" | "exec"
                    )
            })
            .collect::<Vec<_>>();
        if !words.is_empty() {
            words[0] = words[0].rsplit('/').next().unwrap_or("").to_owned();
            found.push(words);
        }
    }
    found
}

/// First word after the program that is not an option or a `+toolchain`.
fn subcommand(rest: &[String]) -> Option<&str> {
    rest.iter()
        .map(String::as_str)
        .find(|word| !word.starts_with(['-', '+']))
}

fn is_build_or_test(words: &[String]) -> bool {
    let Some((program, rest)) = words.split_first() else {
        return false;
    };
    match program.as_str() {
        "cargo" => matches!(
            subcommand(rest),
            Some("build" | "test" | "check" | "clippy" | "nextest" | "bench")
        ),
        "pnpm" | "npm" | "yarn" | "bun" => rest
            .iter()
            .any(|word| word.starts_with("test") || word.starts_with("build")),
        "swift" => matches!(subcommand(rest), Some("build" | "test")),
        "xcodebuild" | "gradle" | "gradlew" | "gate" | "run-batch.sh" => true,
        _ => false,
    }
}

fn is_git_commit(words: &[String]) -> bool {
    let Some((program, rest)) = words.split_first() else {
        return false;
    };
    if program != "git" {
        return false;
    }
    let mut args = rest.iter();
    while let Some(word) = args.next() {
        match word.as_str() {
            "-c" | "-C" | "--git-dir" | "--work-tree" | "--namespace" => {
                args.next();
            }
            option if option.starts_with('-') => {}
            other => return other == "commit",
        }
    }
    false
}

// ---------------------------------------------------------------------------------------------
// Nudges
// ---------------------------------------------------------------------------------------------

/// PostToolUse or PostToolUseFailure on a build or test command that failed: load the debugger.
pub fn post_tool_context(request: &HookRequest) -> Option<String> {
    if off("routing") || !request.is_post_effect() {
        return None;
    }
    let payload = request.payload.as_object()?;
    let command = shell_command(payload)?;
    let failure_event = is_event(request, &["PostToolUseFailure", "post-effect-failure"]);
    if !crate::evidence::failed(payload, failure_event) {
        return None;
    }
    simple_commands(&command)
        .iter()
        .any(|words| is_build_or_test(words))
        .then(|| DEBUGGER_NUDGE.to_owned())
}

/// Did this session already call `legion:commit` with the Skill tool?
fn commit_loaded(payload: &Payload) -> bool {
    let Some(session) = session_id(payload) else {
        return false;
    };
    ledger(&session).iter().any(|row| {
        let command = row["command"].as_str().unwrap_or("").to_lowercase();
        row["tool"] == "Skill" && row["failed"] != true && command.ends_with("commit")
    })
}

/// PreToolUse on a `git commit`: name legion:commit, unless this session already loaded it.
pub fn pre_tool_context(request: &HookRequest) -> Option<String> {
    if off("routing") || !is_event(request, &["PreToolUse", "pre-effect"]) {
        return None;
    }
    let payload = request.payload.as_object()?;
    let command = shell_command(payload)?;
    let commits = simple_commands(&command)
        .iter()
        .any(|words| is_git_commit(words));
    (commits && !commit_loaded(payload)).then(|| COMMIT_NUDGE.to_owned())
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::protocol::HookResponse;

    fn request(event: &str, payload: Value) -> HookRequest {
        HookRequest {
            schema_version: 1,
            kind: "legion-hook-request".into(),
            event_type: event.into(),
            payload,
        }
    }

    fn bash(event: &str, command: &str, response: Value) -> HookRequest {
        request(
            event,
            json!({
                "tool_name": "Bash",
                "tool_input": {"command": command},
                "tool_response": response,
            }),
        )
    }

    fn none(_: &str) -> bool {
        false
    }

    fn all(_: &str) -> bool {
        true
    }

    #[test]
    fn skill_tool_call_is_recorded() {
        let req = request(
            "PostToolUse",
            json!({"tool_name": "Skill", "tool_input": {"skill": "legion:debugger"},
                   "cwd": "/repo", "session_id": "s-1"}),
        );
        let record = start_record(&req, 42, &none);
        assert_eq!(
            record,
            Some(
                json!({"ts": 42, "skill": "legion:debugger", "host": "claude",
                        "cwd": "/repo", "session": "s-1"})
            )
        );
    }

    #[test]
    fn foreign_skill_tool_call_is_not_recorded() {
        let req = request(
            "PostToolUse",
            json!({"tool_name": "Skill", "tool_input": {"skill": "pulse:membrane"}}),
        );
        assert_eq!(start_record(&req, 1, &none), None);
    }

    #[test]
    fn bare_skill_name_is_recorded_only_when_installed() {
        let req = request(
            "PostToolUse",
            json!({"tool_name": "Skill", "tool_input": {"skill": "audit"}}),
        );
        assert_eq!(
            start_record(&req, 1, &all).map(|record| record["skill"].clone()),
            Some(json!("legion:audit"))
        );
        assert_eq!(start_record(&req, 1, &none), None);
    }

    #[test]
    fn slash_command_prompt_is_recorded() {
        let req = request(
            "UserPromptSubmit",
            json!({"prompt": "/legion:audit the repo", "session_id": "s-2"}),
        );
        assert_eq!(
            start_record(&req, 7, &none).map(|record| record["skill"].clone()),
            Some(json!("legion:audit"))
        );
        let plain = request("UserPromptSubmit", json!({"prompt": "please audit this"}));
        assert_eq!(start_record(&plain, 7, &all), None);
    }

    #[test]
    fn bare_slash_command_needs_an_installed_skill() {
        let req = request("UserPromptSubmit", json!({"prompt": "/commit now"}));
        assert_eq!(
            start_record(&req, 7, &all).map(|record| record["skill"].clone()),
            Some(json!("legion:commit"))
        );
        assert_eq!(start_record(&req, 7, &none), None);
    }

    #[test]
    fn codex_host_is_named_in_the_record() {
        let req = request(
            "UserPromptSubmit",
            json!({"prompt": "/legion:qa", "legion_host": "codex"}),
        );
        assert_eq!(
            start_record(&req, 1, &none).map(|record| record["host"].clone()),
            Some(json!("codex"))
        );
    }

    #[test]
    fn other_tools_load_no_skill() {
        let req = bash("PostToolUse", "ls", json!({}));
        assert_eq!(start_record(&req, 1, &all), None);
    }

    #[test]
    fn failed_build_or_test_names_the_debugger() {
        for command in [
            "cargo test -p legion-hook",
            "cd /x && cargo +nightly build --release",
            "pnpm test",
            "npm run build",
            "xcodebuild -scheme App build",
            "swift test",
            "./gradlew assembleDebug",
            "/Volumes/D/scratch/gate-ready/run-batch.sh job",
        ] {
            let req = bash("PostToolUseFailure", command, json!({}));
            assert_eq!(
                post_tool_context(&req).as_deref(),
                Some(DEBUGGER_NUDGE),
                "{command}"
            );
        }
    }

    #[test]
    fn non_zero_exit_in_a_post_tool_use_counts_as_failed() {
        let req = bash("PostToolUse", "cargo check", json!({"exit_code": 101}));
        assert_eq!(post_tool_context(&req).as_deref(), Some(DEBUGGER_NUDGE));
    }

    #[test]
    fn passing_build_or_failed_other_command_adds_nothing() {
        let ok = bash("PostToolUse", "cargo test", json!({"exit_code": 0}));
        assert_eq!(post_tool_context(&ok), None);
        let other = bash("PostToolUseFailure", "ls /missing", json!({}));
        assert_eq!(post_tool_context(&other), None);
        let echo = bash("PostToolUseFailure", "echo cargo test", json!({}));
        assert_eq!(post_tool_context(&echo), None);
    }

    #[test]
    fn git_commit_names_legion_commit() {
        for command in [
            "git commit -m \"x\"",
            "git add -A && git commit -am x",
            "git -C /repo commit --amend",
        ] {
            let req = bash("PreToolUse", command, json!({}));
            assert_eq!(
                pre_tool_context(&req).as_deref(),
                Some(COMMIT_NUDGE),
                "{command}"
            );
        }
    }

    #[test]
    fn other_git_commands_and_events_add_nothing() {
        let status = bash("PreToolUse", "git status", json!({}));
        assert_eq!(pre_tool_context(&status), None);
        let log = bash("PreToolUse", "git log --grep commit", json!({}));
        assert_eq!(pre_tool_context(&log), None);
        let post = bash("PostToolUse", "git commit -m x", json!({}));
        assert_eq!(pre_tool_context(&post), None);
    }

    #[test]
    fn session_start_context_after_compaction_carries_the_routing_index() {
        let response = HookResponse::allowed("SessionStart", "lifecycle observation accepted");
        let value = crate::response_value(&response);
        let context = value["hookSpecificOutput"]["additionalContext"].as_str();
        assert!(context.is_some_and(|text| text.contains("legion:debugger")));
    }
}
