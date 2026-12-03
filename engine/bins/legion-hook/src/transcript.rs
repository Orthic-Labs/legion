//! Claude Code transcript helpers: what counts as text a person typed.

/// Text that starts a user record a person did not type.
const NOT_HUMAN: [&str; 10] = [
    "[Pulse Chat",
    "Another Claude session sent a message",
    "<cross-session-message",
    "<task-notification>",
    "<system-reminder>",
    "<side-sessions-event>",
    // A scheduled task's stored prompt fires as a user turn; it was once
    // recorded as a standing order Adrian "typed" (order #92, 2026-11-30).
    "<scheduled-task",
    "<ci-monitor-event>",
    "Stop hook feedback:",
    "[SYSTEM NOTIFICATION",
];

/// Text found inside an automation prompt a person did not type.
const AUTOMATION: [&str; 1] = ["Generate 0 to 3 hyperpersonalized suggestions"];

/// Whether text was typed by a person, not sent by the host, a relay, a notice or an automation.
pub fn human(text: &str) -> bool {
    let text = text.trim_start();
    !text.is_empty()
        && !NOT_HUMAN.iter().any(|prefix| text.starts_with(prefix))
        && !AUTOMATION.iter().any(|marker| text.contains(marker))
}
