# Headless capture

Use an app surface only. Exclude unrelated windows, desktop, terminal & private data. Capture meaningful states at their actual dimensions. Use documented test fixtures & keep visual artifacts local. Never start a project script, run a build or modify app data from the audit.

## Web

Use an authorized, already available page representing the exact state. Capture one viewport per invocation.

```sh
legion audit visual fetch
legion audit visual capture --url <page> --viewport 1440x900 --out <local-folder>/current.png
```

Fetch is optional. The command checks Legion's pinned Chrome for Testing download, launches it headlessly over a pipe with a temporary profile & closes its process tree on exit. It uses no installed browser, path override or shared browser cache. Record an unavailable download, unsupported platform, timeout, missing page or failed capture as GAP. Never substitute a different browser.

Inspect the result against the requested state. Page load alone cannot prove a click, hover, focus, settled animation or data transition. Where a required interaction cannot be demonstrated, keep that case open. Web captures establish web evidence only.

## Desktop, Tauri & native

Only use actual installed builds through the application's headless RightKit QA procedure for `kind = "visual"`. Respect its version, identity, test-data isolation & restoration rules. Use artifacts produced by that procedure. Desktop evidence needs the actual app viewport, correct OS, version, state & observed interaction. A functional scenario with no screenshot cannot close the case.

Keep blank, stale or unavailable captures as GAP. A dev server, browser mock, design reference or screenshot of an unrelated build cannot substitute for installed UI. Do not bring a window to the foreground, change user state or start native control tooling inside the audit. See [the manual](manual.md) for pairing with approved baselines.
