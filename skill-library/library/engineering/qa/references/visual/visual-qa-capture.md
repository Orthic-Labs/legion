# Headless capture

Use an app surface only. Exclude unrelated windows, desktop, terminal & private data. Capture meaningful states at their actual dimensions. Use documented test fixtures & keep visual artifacts local. Never start a project script, run a build or modify app data from the audit.

## Web

Consume captures and the exact cleanup receipt obtained by QA through the repository’s declared Go browser journey and `right-ctl`. New capture belongs to authorized QA, on a separate test profile; the reconciliation method does not open a page. Record missing coverage, unsupported platforms, timeouts and failed captures as GAP.

Inspect the result against the requested state. Page load alone cannot prove a click, hover, focus, settled animation or data transition. Where a required interaction cannot be demonstrated, keep that case open. Web captures establish web evidence only.

## Desktop, Tauri & native

Consume the application's exact QA receipt and captures from the declared external Go journey through `right-ctl` and private dev entry. OD-54 requires the real app and engine on a separate synthetic test profile; no capture of the live profile. A named authorized physical installed-product check is distinct artifact evidence. Desktop evidence needs the actual app viewport, correct OS, version, state and observed interaction. An unqualified route or missing screenshot leaves the case open.

Keep blank, stale or unavailable captures as GAP. A dev server, browser mock, design reference or screenshot of an unrelated build cannot substitute for installed UI. Do not bring a window to the foreground, change user state or start native control tooling inside the audit. See [the manual](manual.md) for pairing with approved baselines.
