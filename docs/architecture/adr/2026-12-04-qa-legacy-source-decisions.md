# ADR: Decisions in the legacy QA script

Date: 2026-12-04
Status: Accepted
Source: `tools/qa/legacy-source/qa/scripts/qa.mjs`

Each entry gives the decision, the item it sat on, and the comment's own words. The comments were removed from the code by the comment ratchet (`ci/comment-baseline.json`). Line-break joins in the quotes are shown as spaces.

## Session restore runs before app scripts

- Item: `loadSession(client, file)`
- Comment: "Session persistence. Restore runs via addScriptToEvaluateOnNewDocument so localStorage is populated BEFORE the app's own scripts run — first paint is authenticated, no re-login flow."

## Zombie guard on interrupt and exit

- Item: `_children` (the set of spawned children and throwaway profile directories)
- Comment: "Zombie guard: kill spawned children and delete throwaway profile dirs on interrupt/exit, not only in the happy-path finally. A crash or agent timeout otherwise leaks headless Chrome, the dev server (holding the port), and a .cache profile dir per run."

## Explicit browser override wins

- Item: browser path resolution (`CHROME_PATH`, then `QA_BROWSER`)
- Comment: "Explicit override wins (Puppeteer / Lighthouse convention). Useful on machines that only have a standalone "Chrome for Testing" build and no system Chrome/Edge install."
- Superseded 2026-12-09 (Orthic-Labs/legion#127): an environment variable that selects an executable is a release switch (RightKit class S3), which the release scan refuses. The override is gone from this script, from the designer's CDP detector and from the audit runtime capture; the browser is found only at the fixed install locations, which include the user's Chrome for Testing folder on macOS.

## Wheel input for scroll tests

- Item: the wheel action handler (`action.x`, `action.y`)
- Comment: "real wheel input — the only way to test scroll-snap / scroll-jacked galleries. programmatic scrollTo bypasses the snap logic and reports misleading positions."

## Conditions require the CDP screenshot path

- Item: `runShotCdp(args, url, browser, cdpPort)`
- Comment: "CDP screenshot path — used whenever a condition must genuinely apply (throttle, CPU, mobile, session). The fast --screenshot= path cannot express any of them, so a "throttled" shot taken that way would silently be unthrottled."

## Subscribe before first navigation

- Item: the Chrome launch sequence (launch on `about:blank`, connect, enable and subscribe, then navigate)
- Comment: "Launch on about:blank, connect, enable+subscribe, THEN navigate — so console errors and exceptions from the very first paint are captured, not missed."
