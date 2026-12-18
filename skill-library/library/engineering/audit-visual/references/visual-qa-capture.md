# Headless Visual QA Capture Protocol

Capture/interaction layer for `audit-visual` step 3 (see `SKILL.md`). Use this for routine background visual QA of **web products only**. Desktop, Tauri, and other native apps are never captured through this protocol: they are QA'd headless against the real installed build with RightKit QA, as `kind = "visual"` scenarios, with no dev server, `?qa=1` route, browser mock, or `--url` to a dev server. Web capture is recorded as `web` evidence only. It must not foreground a native app window, steal focus, or depend on the user's visible desktop. Native captures run as `kind = "visual"` scenarios (rightkit-qa 0.5.0 or later). Functional checks without screenshots belong to the `qa` skill, which defaults to `kind = "functional"`.

Capture order:

1. **Web product: Legion's contained Chrome for Testing.** Web products only. This is the only browser route for audit evidence.
   - Start the app's documented browser QA mode (`npm run qa`, `pnpm qa:browser`, or the script in `AGENTS.md`, `CLAUDE.md`, `README`, or the project's QA doc) and use the URL it emits. QA mode should use deterministic mocks for visual states.
   - Run `legion audit visual capture --url <page> --viewport <WxH> --out <png>` once per route, state and viewport. Use a desktop viewport such as 1440x900 or the app's documented default unless a responsive check is asked for.
   - The command downloads one pinned Chrome for Testing build into Legion's own folder on first use (`legion audit visual fetch` does only that) and checks its SHA-256 against Legion's pin. It starts that build headless over a pipe with a throwaway profile, takes a viewport screenshot after the page's load, then kills the browser's whole process tree and deletes the profile, on success, on error and on Ctrl-C.
   - It never uses an installed Chrome, Edge or Chromium, a browser path variable, or another tool's browser cache. If the pin has no SHA-256, the download is unavailable or the platform is not pinned, the capture did not run: the visual rows are `GAP`, with the reason and the fetch command the command printed. Report that; never substitute another browser.
   - A page state that needs a click, hover or typing cannot be set up by this command yet: record it as `GAP`, not as a captured state.
   - Screenshot the browser viewport only. Do not capture the monitor or a native window frame.

2. **Desktop, Tauri, and native apps: RightKit QA on the real installed build only.**
   - This is the only capture route for them. Run each visual flow as a `kind = "visual"` RightKit QA scenario against the installed build, using the `right-ctl` batch below.
   - Never start a dev server or native dev script, never open a `?qa=1` route, never capture a browser mock, and never pass `--url` to a dev server.
   - If RightKit QA cannot reach the installed build, record the captures as `UNPROVEN`. Do not substitute a dev-server route.
   - If native screenshot tooling captures blank or stale WebView2 content, it is not acceptable evidence.

**Batch by default.** For a RightKit app that exposes the control surface (`rightkit-qa-driver` 0.4.0 or later), send each visual flow as one `right-ctl run` JSON batch. This is the capture route for desktop, Tauri, and native apps. A flow without a `screenshot` step is functional and belongs to the `qa` skill. The `<app>.batch` tool runs up to 256 steps and stops at the first failure:

```sh
echo '[{"tool":"<app>.batch","args":{"steps":[
  {"method":"click","params":{"x":120,"y":40}},
  {"method":"type","params":{"text":"hello"}},
  {"method":"wait","params":{"js":"return !!document.querySelector(\"[data-state=done]\");","timeoutMs":5000}},
  {"method":"screenshot","params":{"inline":true}}]}}]' | right-ctl run
```

Use `wait` for each state the flow must reach. It waits in the page in one call and returns when the state appears, so do not add sleeps or repeated `eval` polls. Use one call per step only when a step's result decides the next step. Add `paceMs` to `click`, `drag`, `key` or `type` only when the page needs real time between events.

Required capture scope:

- **App surface only:** capture the root app container or browser viewport containing the app. Exclude OS title bars, taskbars, terminals, command prompts, desktop background, and unrelated windows.
- **Desktop-first for Windows apps:** do not use mobile viewports unless the user explicitly asks for responsive/mobile checks.
- **Stateful evidence:** capture the exact states being reviewed. For app UI this usually means default, empty, loading, error, selected/active, hover/focus, pressed/clicked, modal/settings, long-content, and success states.
- **Interaction evidence:** for every reviewed interactive control group, inspect hover, focus, active/selected, pressed/clicked, disabled/unavailable, and long-label/adjacent-control behavior when applicable. Screenshots are required for visually meaningful states; DOM/text evidence alone is not enough.
- **Artifacts:** save screenshots to a local evidence directory and report paths in the review.

Suggested pattern (web products only; desktop and Tauri apps never use it):

Mac/Linux:

```bash
pnpm qa:browser
url="$(cat .cache/qa-browser/url.txt)"
legion audit visual capture --url "$url" --viewport 1440x900 --out .cache/qa-shots/current/app-default.png
```

Windows example:

```powershell
pnpm qa:browser
$url = Get-Content .cache\qa-browser\url.txt
legion audit visual capture --url $url --viewport 1440x900 --out .cache\qa-shots\current\app-default.png
```

For a project that ships its own QA doc (SampleApp keeps `docs/QA.md`), follow it and the project `AGENTS.md`. A desktop or Tauri project's QA doc must route visual capture through RightKit QA on the installed build. A Vite or other web QA harness is `web` evidence only and never proves a desktop app.
