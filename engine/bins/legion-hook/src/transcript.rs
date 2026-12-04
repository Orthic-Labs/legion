const NOT_HUMAN: [&str; 10] = [
    "[Pulse Chat",
    "Another Claude session sent a message",
    "<cross-session-message",
    "<task-notification>",
    "<system-reminder>",
    "<side-sessions-event>",
    "<scheduled-task",
    "<ci-monitor-event>",
    "Stop hook feedback:",
    "[SYSTEM NOTIFICATION",
];

const AUTOMATION: [&str; 1] = ["Generate 0 to 3 hyperpersonalized suggestions"];

pub fn human(text: &str) -> bool {
    let text = text.trim_start();
    !text.is_empty()
        && !NOT_HUMAN.iter().any(|prefix| text.starts_with(prefix))
        && !AUTOMATION.iter().any(|marker| text.contains(marker))
}
