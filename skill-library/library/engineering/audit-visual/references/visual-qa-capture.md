# Headless capture

Use an app surface only. Exclude unrelated windows, desktop, terminal & private data. Capture meaningful states at their actual dimensions. Use documented test fixtures & keep visual artifacts local. Never start a project script, run a build or modify app data from the audit.

## Web

Use the repository’s declared Go browser journey through `right-ctl` on the authorized page representing the exact state. Capture each requested viewport, record the observed state and verify owned browser cleanup. Record missing coverage, unsupported platforms, timeouts and failed captures as GAP.

Inspect the result against the requested state. Page load alone cannot prove a click, hover, focus, settled animation or data transition. Where a required interaction cannot be demonstrated, keep that case open. Web captures establish web evidence only.

## Desktop, Tauri & native

Use the application’s declared external Go journey through `right-ctl` and its private dev entry. Respect identity, isolated test data and restoration rules. Desktop evidence needs the actual app viewport, correct OS, version, state and observed interaction. An unqualified route or missing screenshot leaves the case open.

Keep blank, stale or unavailable captures as GAP. A dev server, browser mock, design reference or screenshot of an unrelated build cannot substitute for installed UI. Do not bring a window to the foreground, change user state or start native control tooling inside the audit. See [the manual](manual.md) for pairing with approved baselines.
