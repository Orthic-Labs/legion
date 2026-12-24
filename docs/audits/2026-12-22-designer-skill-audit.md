# Designer Skill Audit

**Date:** 22 December 2026, 22:21 IST
**Repository:** `/Volumes/D/claude/legion` at `65f3cd7c` (clean working tree)
**Installed target:** Legion `1.0.19`, source revision `1970e5d9`, installed at `~/Library/Application Support/Orthic Labs/Legion/current`
**Pre-July source:** `/Volumes/D/claude` (`git@github.com:bogusyogi/claude.git`), commit `4d433ae85a` (2026-07-01), with the consolidation commits `514825ff6f` (2026-07-04) and `64217102d5` (2026-07-12)
**Pre-Rust-port source:** Legion commit `3c0e93e6` (2026-09-19), the parent of `31fa7209` (2026-09-23, "Port audit and runtime JS to Rust")
**Mode:** read-only audit; no code or skill files were changed. The only write is this report.
**Not independently reviewed:** this is a first-party audit, not Oracle Completion Validation.

---

## 1. Executive summary

The Designer skill's **content is strong**; its **released runtime and its claims about that runtime are not**.

- **Content verdict: strong / best-in-class in breadth.** The skill combines a concise 51-line `SKILL.md`, a 112-line routing manual, 5 specialist guides, 26 engine command references, 31 reference files and 20 huashu references. Its native macOS/iOS/Android motion guidance is deeper than any of the public skills inspected in section 5.
- **Runtime verdict: fail.** In the installed 1.0.19 release, `legion designer detect` is a **silent no-op** (exit 0, no output). Even if the entry point is fixed, static HTML silently degrades to regex-only because four npm packages are not shipped, URL scans fail because `detect-antipatterns-browser.js` is not shipped, and scanner failures are reported as `[]` with exit 0.
- **Truthfulness verdict: partial/fail.** The skill tells the model to use `legion designer design-gate`, `open-for-review` and `live`, and `legion review`. None exists in `legion 1.0.19`. `engine/GUIDE.md` instructs the model to follow an `UPDATE_AVAILABLE` directive that the restored `context.mjs` deliberately does not emit, and to reason over context signals that only the deleted `context-signals.mjs` produced.
- **Historical verdict:** the July 2026 consolidation of ten overlapping design skills into one Designer was the right architecture. The pre-Rust version then had a complete Node engine and 33 `designer/*` script routes. After the Rust port, the Rust removal and the partial Go restoration, 41 files are missing and the Go command exposes only 3 tools. Two of the four most important lost assets are the deterministic design gate and the review-frontend protocol.
- **Benchmark verdict:** the market leaders are not ahead on prose. They are ahead on **enforced checks, rendered verification, variation mechanisms and measured evals**: Impeccable ships a 63-rule detector (ours has 54 and is not runnable in the release), Hallmark ships a rendered 8-width linter plus an 8-brief blind-judge eval harness, and UI/UX Pro Max ships a searchable design dataset with token export.
- **The highest-value work is not more design prose.** It is: repair the shipped detector, make the skill text truthful, restore the design gate and hook enforcement, then add a real eval harness and rebase the engine against Impeccable `4.13.20` while keeping Legion's specialist, native and brand material.

### Scorecard

| Dimension | Verdict | Evidence |
|---|---|---|
| Craft depth and methodology | **Strong** | 23,237 lines across 125 skill files; 54 detector rules registered; native-feedback 419 lines, motion native 398 lines, webview 130 lines |
| Routing and progressive disclosure | **Partial** | 51-line `SKILL.md`, 112-line manual, 5 specialists; but duplicate rules across 3 owners and stale routes/commands |
| Deterministic detection in a release | **Fail** | `legion designer detect` exits 0 with no output; static parser dependencies absent; URL browser script absent |
| Failure honesty | **Fail** | Scanner errors are swallowed and produce `[]`, exit 0; skill documents exit 3 but no exit 3 exists |
| Skill-to-runtime truth | **Fail** | 4 non-existent tools advertised, `legion review` absent, huashu export scripts absent, no-arg signals absent |
| Enforcement (hooks/gates) | **Weak** | Post-edit reminder only; stop result has `Reopen: false`; contract C04 says it reopens |
| Evaluation and evidence | **Weak** | 16 declarative eval cases; no model runner or blind judge; prior measurement found 31% of Designer loads read the skill's references |
| Upstream currency and provenance | **Behind / inaccurate** | Engine says 3.7.1; `THIRD_PARTY_NOTICES.md` records `skill-v4.12.0` and says exact pin is not recorded; upstream is 4.13.20 |
| Native/platform and brand integration | **Leads the public benchmarks** | `native-app.md` 210 lines, `native-feedback.md` 419 lines, `.brand/tokens.json` contract, brand-identity handoff |

---

## 2. What was inspected and run

All commands were read-only. `gate build` / Go tests were **not run** because no code was changed; Node scripts and the installed Legion binary were run directly.

| Check | Command | Result |
|---|---|---|
| Installed version | `"$HOME/Library/Application Support/Orthic Labs/Legion/current/bin/legion" --version` | `legion 1.0.19` |
| Designer usage | `.../bin/legion designer` | Exit 2: `legion designer: usage: legion designer <detect\|context\|live-commit-manual-edits> [args]` |
| Installed detect on slop HTML | `.../bin/legion designer detect --json /tmp/bad.html` | **FAIL:** exit 0, stdout empty, stderr empty |
| Direct detector on same fixture | `node tools/designer/engine/scripts/detector/detect-antipatterns.mjs --json tools/designer/engine/scripts/detector/tests/structure/bad-landing.html` | Exit 2, 2 findings: `overused-font`, `marketing-buzzword` |
| Static HTML element rules | `node .../detect-antipatterns.mjs --json /tmp/slop.html` (includes low contrast and nested card) | Exit 2, only 4 regex findings; no `low-contrast`, no `nested-cards`; `import('htmlparser2')` fails `ERR_MODULE_NOT_FOUND` |
| Structure smoke in checkout | `node tools/designer/engine/scripts/detector/tests/structure/run-structure-smoke.mjs` | Exit 0, `structure smoke: all fixtures pass` (6 fixtures; puppeteer note: CDP fallback, visual-contrast lane skipped) |
| Installed context loader | `.../bin/legion designer context` in a temp project with `PRODUCT.md` | Exit 0; prints PRODUCT.md, `RESOLVED_CONTEXT`, and `NEXT STEP`; no signals JSON |
| Installed URL detector path | `node --input-type=module` importing installed `main.mjs`, calling `detectCli()` with `https://example.com` | Prints `Error: ENOENT ... detect-antipatterns-browser.js`, then `[]`, **exit 0** |
| Missing advertised tools | `.../bin/legion designer design-gate`, `live`, `open-for-review` | Each: `no tool named '...'. Known: detect, context, live-commit-manual-edits`, exit 2 |
| Missing review command | `.../bin/legion review` | `legion: unknown command "review"`, exit 2 |
| Audit visual command | `.../bin/legion audit --help` | Present: `legion audit visual capture\|fetch ...` |
| Go build/tests | not run | No code changed in this audit |

---

## 3. Current Designer skill audit

### 3.1 Inventory and architecture

**Canonical source:** `skill-library/library/design/designer/` (the legacy `skills/designer/` tree in the checkout contains only empty directories; release assembly flattens the library copy).

**Skill package totals:** 125 files, 1,198,792 bytes, 23,237 lines.

| Area | Path | Files | Lines | Bytes | Role |
|---|---|---:|---:|---:|---|
| Entry | `SKILL.md` | 1 | 51 | 3,577 | Budgets, mode, 7-step core method, approval |
| Router | `references/manual.md` | 1 | 112 | 9,406 | Mode table, branch routing, parametric contract, boundaries |
| Surface specialist | `specialists/surface-design/GUIDE.md` | 1 | 243 | 18,504 | Phase 0–7 spine, build inner loop, hard gates |
| Static specialist | `specialists/static-creative/` | 6 | 1,072 | 66,090 | Static/print/social workflow + 723-line UI/UX reference |
| Motion specialist | `specialists/motion/` | 19 | 3,032 | 135,481 | Web/WebView/native motion, registers, patterns, review bar |
| Glass specialist | `specialists/glass/` | 2 | 184 | 7,736 | Glass material guide and source scan |
| Illustration specialist | `specialists/illustration/` | 1 | 32 | 2,461 | Illustration direction method |
| Surface references | `references/` | 31 | 3,987 | 257,867 | Website/app/native-app, design-slop, craft tests, motion standards, native feedback, checklist, 9 component exemplars |
| Engine | `engine/GUIDE.md` + `engine/reference/` | 27 | 5,746 | 298,786 | Impeccable-derived 3.7.1 command engine, 26 command references |
| Engine agents | `engine/agents/` | 2 | 201 | 15,258 | Asset producer, manual-edit applier |
| Huashu engine | `engine/huashu/` | 32 | 8,445 | 383,215 | 602-line GUIDE, 20 references, 11 assets, **no scripts** |
| Evals | `evals/evals.json` | 1 | 160 | — | 16 declarative cases (3 trigger, 3 non-trigger, 4 quality, 2 safety, 1 pressure, 3 compatibility) |
| Metadata | `dependencies.json`, `agents/openai.yaml` | 2 | 84 | — | 18 declared resources (14 PACKAGE_INTERNAL, 4 HOST_CAPABILITY) |

**Routing chain:** `SKILL.md` → `references/manual.md` → one specialist GUIDE → one platform reference → optional `engine/GUIDE.md` + one command reference → `engine/huashu/GUIDE.md` for deck/motion. The `MAY_CALL_SKILLS` budget names `brand`, `qa`, `writing`, `audit-visual`; host requirements are `banana-image`, `web-search`, `legion`, `lg-designer`.

**Runtime surface (`legion 1.0.19`):**

- `legion designer` dispatches 3 tools only (`internal/lgtools/designer.go:19-23`):
  - `detect` → `engine/scripts/detector/cli/main.mjs`
  - `context` → `engine/scripts/context.mjs`
  - `live-commit-manual-edits` → `engine/scripts/live-commit-manual-edits.mjs`
- The release ships 26 of the 57 files under `tools/designer` (`internal/xtask/assemble.go:423-450`).
- The detector registry has **54** rules (`tools/designer/engine/scripts/detector/registry/antipatterns.mjs`).
- `tools/designer` has 57 files, 1,308,800 bytes; the 31 unshipped files include `detect-antipatterns.mjs`, `detect-antipatterns-browser.js`, the structure test fixtures, and most live-mode modules.

**What works (verified in this audit):**

- `legion designer context` runs from the installed release, prints `PRODUCT.md` / `DESIGN.md`, `RESOLVED_CONTEXT`, and the register next step. Missing `PRODUCT.md` returns the documented `NO_PRODUCT_MD` directive.
- The direct detector works in the checkout when invoked through `detect-antipatterns.mjs`: it finds expected findings and exits 2. The detector structure smoke test passes all six fixtures in the checkout.
- Contract rules for hooks are wired (`internal/hooks/plan.go`: `post_tool` and `stop` include `designer`), and a UI edit produces the reminder "Legion designer: UI changed. Render and capture changed state, then critique it before calling it done." (`internal/hooks/live_progress.go:61`).
- Release assembly correctly flattens `skill-library/library` into `plugin/skills` and rewrites `library/design/designer/...` references for the installed plugin. The installed surface guide resolves those paths; this is not a defect.
- The skill's motion authority is genuinely deep and has absorbed the pre-July `emil-design-eng` and `review-animations` standards (`references/motion-standards.md` §Interruptibility, §Asymmetric timing, §Gestures & drag, etc.).

### 3.2 Findings

Severity: **P0** = false pass/false green or a primary advertised capability that cannot run; **P1** = material loss, contradiction, or missing enforcement; **P2** = hygiene/drift.

#### D1 — P0: `legion designer detect` does nothing

**Evidence:**

- `internal/lgtools/designer.go:20` maps `"detect"` to `engine/scripts/detector/cli/main.mjs`.
- `tools/designer/engine/scripts/detector/cli/main.mjs:113` defines `detectCli()`, and line 282 exports it. It never calls it.
- The pre-Rust entry point `3c0e93e6:skills/designer/engine/scripts/detect.mjs` imported `detectCli` and ran `await detectCli()`.
- Installed binary:

```
$ "$HOME/Library/Application Support/Orthic Labs/Legion/current/bin/legion" designer detect --json /tmp/bad.html
detect exit=0
stdout:
stderr:
```

- The same fixture through the direct script:

```
$ node tools/designer/engine/scripts/detector/detect-antipatterns.mjs --json tools/designer/engine/scripts/detector/tests/structure/bad-landing.html
[ 2 findings: overused-font, marketing-buzzword ]
exit=2
```

**Impact:** all 17 `legion designer detect` calls in the skill (critique, audit, website conversion, design-slop) and the detector stage of the hook have no effect. Worse, exit 0 with no output looks like a clean scan to the model.

**Likely fix:** set `"detect"` to `engine/scripts/detector/detect-antipatterns.mjs` and add that file to `assembleDesignerFiles`, or add an `isMainModule` guard to `main.mjs`. Add a real fixture test (below).

#### D2 — P0: the URL detector's browser script is not shipped

**Evidence:**

- `tools/designer/engine/scripts/detector/engines/browser/detect-url.mjs:129-144` and `detect-url-cdp.mjs:242-245` read `<detector>/detect-antipatterns-browser.js` with `fs.readFileSync`.
- `internal/xtask/assemble.go:423-450` does not list `engine/scripts/detector/detect-antipatterns-browser.js`; the installed release has 26 designer files and none is that 196,935-byte, 4,973-line file.
- Running installed `detectCli()` against `https://example.com`:

```
Note: puppeteer not installed — scanning via installed Chrome/Edge over CDP (visual-contrast screenshot lane skipped).
Error: ENOENT: no such file or directory, open '.../share/legion/assets/tools/designer/engine/scripts/detector/detect-antipatterns-browser.js'
[]
exit=0
```

**Impact:** URL scans cannot run in the release. They also report an empty finding list with exit 0 (see D4).

#### D3 — P0: static HTML silently degrades to regex-only

**Evidence:**

- `tools/designer/engine/scripts/detector/engines/static-html/detect-html.mjs:119-136` imports `htmlparser2`, `css-select`, `css-tree` and `domutils`. Any failure falls back to `return detectText(html, filePath, options)` with no warning or coverage field.
- `package.json:76-79` declares only `@rightkit/lint` and `@rightkit/release` as devDependencies. The repository's `node_modules` has only `@rightkit`; `node -e "import('htmlparser2')"` returns `ERR_MODULE_NOT_FOUND`.
- The release ships no `node_modules` at all.
- Observed on a fixture containing a low-contrast paragraph, a nested card, a 6px side stripe, gradient text and buzzwords: the direct detector returned only `side-tab`, `overused-font`, `gradient-text`, and `marketing-buzzword`. Element-level rules such as `low-contrast` and `nested-cards` did not run.

**Impact:** the 54-rule registry is not what runs. Static file scans use the regex matchers only; rules that need computed style, DOM structure or parsing (`low-contrast`, `nested-cards`, `icon-tile-stack`, `italic-serif-display`, `hero-eyebrow-chip`, `clipped-overflow-container`, `dark-glow`, page typography/layout checks) are skipped without disclosure. `references/design-slop.md:76-86` nevertheless says "Most of this catalog is machine-detectable" and names rule IDs that will never fire in the release.

#### D4 — P0: scan failures are reported as no findings

**Evidence:**

- `tools/designer/engine/scripts/detector/cli/main.mjs:176-181` catches URL errors with `process.stderr.write("Error: ...")` and `continue`. Lines 272-279 then print `[]` in JSON mode and exit 0 when no findings were collected.
- `skill-library/library/design/designer/engine/reference/critique.md:62,65` promises a typed `unavailable` result with exit 3. `grep` found no `process.exit(3)` / `exit(3)` anywhere under `tools/designer`.
- Observed with both the installed tree (ENOENT browser script) and the checkout (`http://127.0.0.1:1`): exit 0 and `[]`.

**Impact:** a missing browser, missing script, unreachable URL or failed load is indistinguishable from a clean scan. This directly violates the skill's own evidence rule ("A missing, unavailable, skipped, or unsupported detector run is not ... a clean scan", `critique.md:11`) and `AGENTS.md`'s evidence rule.

**Fix:** track per-target failures, emit a typed unavailable result and a non-zero exit (choose 3 or align with upstream's exit 1 for scan failure), never `[]` with exit 0. Test with a deliberately broken URL and a missing browser.

#### D5 — P0/P1: the skill advertises tools and commands that do not exist

**Evidence (all against installed 1.0.19):**

| Skill text | Command | Observed |
|---|---|---|
| `SKILL.md:33` names `legion designer` tools `detect`, `design-gate`, `open-for-review`, `live` | `legion designer design-gate` | `no tool named 'design-gate'. Known: detect, context, live-commit-manual-edits`, exit 2 |
| same | `legion designer open-for-review` | `no tool named 'open-for-review'`, exit 2 |
| same | `legion designer live` | `no tool named 'live'`, exit 2 |
| `references/manual.md:36` lists `live` as a deep craft command | `engine/reference/live.md` | file missing |
| `specialists/surface-design/GUIDE.md:42-44` lists `live` and `video` | `live.md`, `video` command | missing from `engine/GUIDE.md` command table and file tree |
| `engine/GUIDE.md:6` argument hint includes `live` | `legion designer live` | absent from CLI |
| `engine/reference/brand.md:42` links to `live.md` | link target | missing |
| `references/banned-words.md:11,102` says "Native `legion review` runs these patterns" | `legion review` | `legion: unknown command "review"`, exit 2 |
| `specialists/surface-design/GUIDE.md:154` says "`legion review` verifies motion evidence & design-system results" | `legion review` | unknown command |

**Note on how this escaped:** `fb4ea055` changed `lg-designer detect|design-gate|open-for-review|live` to `legion designer detect|design-gate|open-for-review|live` (`SKILL.md:33`) while its own commit message says "dispatch only the subcommands that have a script ... design-gate and open-for-review have no script" and "the designer skill describes only the commands that run." The only test, `internal/lgtools/designer_skills_test.go:15`, uses `legion designer ([a-z][a-z0-9-]*)`, which matches only `detect` before the first `|`.

#### D6 — P1: no-argument routing depends on deleted signals, and the update directive cannot occur

**Evidence:**

- `engine/GUIDE.md:146-155` tells the model to reason over `setup.hasDesign`, `setup.hasCode`, `critique.latest`, `git.changedFiles`, `devServer.running`, `scan.targets`, `scan.via`, and `setup.register`.
- `tools/designer/engine/scripts/context.mjs:611-676` prints only `PRODUCT.md`, `DESIGN.md`, a `RESOLVED_CONTEXT` JSON block, and a `NEXT STEP` line. It has no `scan`, `critique`, `git`, `devServer` or `setup` fields.
- Those signals came from the pre-Rust `context-signals.mjs` (225 lines, `3c0e93e6`), which is not in `tools/designer` or the release.
- `engine/GUIDE.md:17` says: "If the output ends with an `UPDATE_AVAILABLE` directive, follow it." Commit `0393e3e5` restored `context.mjs` "without the update check"; there is no `UPDATE_AVAILABLE` string anywhere under `tools/designer` or the skill.

**Impact:** the bare `/designer` flow will either hallucinate signals or ask for a context-signals command that no longer exists. The update branch is dead text.

#### D7 — P1: `deck` / `motion` promise packaged exports that no longer exist

**Evidence:**

- Current `engine/huashu/` has 32 files: GUIDE, 20 references, 11 assets, and **no `scripts/` directory**.
- The pre-Rust tree (`3c0e93e6`) included 15 huashu scripts: `export_deck_pdf.mjs`, `export_deck_pptx.mjs`, `export_deck_stage_pdf.mjs`, `gen_deck_thumbs.mjs`, `html2pptx.js`, `render-video.js`, `render-video-seek.js`, `verify.py`, `fetch_images.py`, `convert-formats.sh`, plus audio scripts. The current diff is missing 15 huashu scripts, 4 huashu references and `narration_stage.jsx`.
- `engine/GUIDE.md:142` still names `huashu/scripts/`; `engine/huashu/GUIDE.md:562` says paths use `scripts/<name>`; `references/video-export.md` and `engine/huashu/references/slide-decks.md` still describe MP4/GIF and PPTX/PDF deliverables.
- Audio was intentionally dropped on 2026-10-11 (`docs/provenance/retirements.md:191-192`) and the current text correctly says output is silent. The export/render scripts are not recorded as intentionally dropped; `html2pptx.js` is the only one with a retirement row (`retirements.md:203`), and its named Rust successor was deleted in `aa43a0ee`.

**Impact:** `deck` and `motion` can produce HTML concepts, but cannot complete the advertised PPTX/PDF/MP4/GIF deliverables through packaged tooling. The model will either improvise with unlisted dependencies or report a false completion.

#### D8 — P1: the pre-July `review-frontend` protocol was only partly carried forward

**Evidence:** pre-July `tools/skills/review-frontend/SKILL.md` (461 lines) defined:

- **4-Pass Review Protocol:** Pass 1 Cognition & Flow; Pass 2 Visual Architecture; Pass 3 Kinesthetics & States; Pass 4 Craft & Delight.
- **8-State Completeness Gate:** default, hover, active/pressed, focus, disabled, loading, error, empty.
- **Single-Critical-Failure Rule:** one core-task dead-end floors the category to F.
- **UX Health / UI Health (0–100) plus overall score**, severity tiers and confidence.
- **Enforcement pairing:** every UX finding names its UI manifestation; every UI finding names its user consequence; every motion finding names its UX purpose.
- **Six design-law gates:** Hick's Law, NNG Hierarchy, Baymard (ecommerce), Gestalt, Luxury UX, Peak-End.
- 100-item `ui-ux-checklist.md` (this file is retained with only minor wording changes).

Current `engine/reference/critique.md` (758 lines) keeps Nielsen's 10 heuristics, the critical-failure verdict floor (`critique.md:104-113`), and interaction-state coverage (`115-125`); line 42 lists core states (default, hover, active, focus, disabled, loading, error, empty) and requires observed/missing reporting. It does **not** contain the 4-pass protocol, the explicit 8-state completeness gate with its blocker rule, UX/UI health scores, the UX/UI pairing obligations, or the six design-law gates. `references/specialist-lenses.md` has 13 lenses and `website-conversion-standards.md` mentions Hick's law and Baymard, but the consolidated protocol is gone. The 2026-11-30 plan recorded `review-frontend` as "Successor: audit-visual and designer critique. Close." (`docs/plans/2026-11-30-grok-bots-recovery-upstream-plan.md:331`), but the successor does not carry those five mechanisms.

#### D9 — P1: the Designer hook is advisory and contradicts contract C04

**Evidence:**

- `internal/hooks/live_progress.go:108-109` returns:
  `StopResult{Reason: "Recorded: the turn changed UI files; no rendered capture of them is recorded.", Kind: "designer"}` — `Reopen` is omitted, so it is `false`.
- `internal/hooks/live_stop_checks_test.go:25-31` explicitly tests that this note does **not** reopen the turn.
- `contracts/C04-hook-protocol.md:249` says: "`designer` reopens only when the turn's diff touches UI paths ... and no `events` row of kind `visual_capture` exists for the tree."
- `docs/legion-1.0/ARCHITECTURE.md:531` says the opposite: the stop "never reopens the turn for it".
- The post-tool hook (`live_progress.go:47-65`) only returns a reminder. It does not run the detector; the upstream Impeccable hook scans every UI file the agent edits.

**Impact:** the enforcement layer does not enforce the rendered-capture rule, and the repository's two authorities disagree about whether it should. This is a decision to make, then make the code and tests match.

#### D10 — P1: the tests cannot catch D1–D3

**Evidence:**

- `internal/lgtools/designer_skills_test.go:15`: `legion designer ([a-z][a-z0-9-]*)` only matches the first name in a pipe list; it never sees `design-gate`, `open-for-review` or `live`.
- `internal/lgtools/designer_test.go` uses a fake `node` shell script that echoes arguments. It verifies dispatch plumbing, not that any real script runs.
- `internal/xtask/assemble_designer_test.go:14` checks only static `from`/`import()`/`require()` specifiers. It does not check files read by `fs.readFileSync(path.resolve(...))` (`detect-antipatterns-browser.js`) or dynamic package imports (`puppeteer`, `htmlparser2`, `css-select`, `css-tree`, `domutils`).
- The shipped release has never had a test that runs the shipped `legion designer detect` against a fixture.

#### D11 — P1: no executable behavioural or model evaluation

**Evidence:**

- `evals/evals.json` has 16 cases (3 should-trigger, 3 should-not-trigger, 4 output-quality, 2 safety, 1 pressure, 3 compatibility). None has `assertions` with static `required_text` / `forbidden_text`.
- `docs/architecture/dispatch/SKILL-EVALS.md:21` states: "The legacy `legion-dev run-skill-evals --observations` consumes supplied evidence. It does not run a model."
- The prior measurement in `docs/plans/2026-11-30-skill-system-recovery-plan.md:178-184` reports 226 Designer loads and **31% of loads reading the skill's references** in Claude, calling Designer the "easiest exit: the router sends to GUIDEs that are skipped."
- There is no judged comparison against a baseline skill in this repository.

**Impact:** we do not know whether Designer improves a design, and the existing eval cases cannot prove it.

#### D12 — P2: contradictions and stale internal routes

| Location | Issue |
|---|---|
| `SKILL.md:32` vs `references/manual.md:6` | `TERMINAL: Rendered acceptance proven.` vs `TERMINAL: Return one bounded route or artifact; do not widen scope.` |
| `engine/GUIDE.md:21` | Changed from `run palette.mjs` to "choose a brand seed color yourself" after `palette.mjs` was dropped; the 633-line, 129-seed picker exists at `3c0e93e6` |
| `engine/reference/craft.md:71` | Says "asset slicing via the `impeccable_asset_producer` subagent"; `CHILD_AGENTS_MAX: 0` and `engine/reference/codex.md:80` say produce inline and spawn no subagents |
| `specialists/static-creative/references/marketing.md:6,48-51` | Routes to absent skills `canvas-design`, `algorithmic-art`, `ads-photoshoot`, `ads-generate`, `slack-gif-creator`, `seo-image-gen`; only `banana-image` is declared as a host capability, and `image-generation` exists in the same design domain but is not listed in `MAY_CALL_SKILLS` |
| `engine/agents/impeccable-asset-producer.md:59,88` | References an `imagegen` skill that is not in the library |
| `engine/reference/init.md`, `document.md` | Still describe live-panel/live-config behaviour when live mode is gone |
| `engine/huashu/GUIDE.md:562` | Says skill paths use `scripts/<name>`; no `scripts/` directory exists |
| `SKILL.md:33` | `allowed-tools: ["Bash(legion designer *)"]` does not name `legion audit visual` or other `legion` commands the skill references (app.md:112); if the host enforces this allowlist, those steps are blocked |

#### D13 — P2: duplication and competing owners

The skill is large but progressive disclosure is mostly sound (only `SKILL.md` is always read). The risk is **duplication of authority**:

- Craft bans (side-stripe borders, gradient text, cream background, eyebrows, numbered markers) appear in `engine/GUIDE.md`, `references/surface-design/GUIDE.md`, and `references/design-slop.md`.
- Website scan commands are repeated in `references/website.md` and `references/website-conversion-standards.md`.
- The same "no live mode" gap is mentioned in 4 files (see D5).
- `references/critique.md` is 758 lines; `engine/GUIDE.md` is 166 lines; `engine/huashu/GUIDE.md` is 602 lines; `specialists/motion` is 3,032 lines across 19 files. A model choosing among them has no explicit "read at most the files the branch names" check beyond `SPECIALIST_REFS_MAX: 1`.

This is a lower-priority issue than the runtime breakages, but it is why the model may skip the GUIDE (the measured 31% reference-read rate). Recommendation: keep one owner per rule and make the branch files short pointers to the canonical owner.

#### D14 — P2: dependency manifest is incomplete and only schema-checked

**Evidence:**

- `dependencies.json` declares 18 resources (14 `PACKAGE_INTERNAL`, 4 `HOST_CAPABILITY`). It omits `engine/reference/critique.md`, `references/animations.md`, `references/visual-qa-capture.md`, `specialists/motion/native.md`, `specialists/motion/webview.md`, `specialists/motion/stack.md`, `specialists/static-creative/references/app.md`, `frontend.md`, `ui-ux-pro-max/reference.md`, and the engine command references.
- `internal/devcli/devcli.go:456-510` validates only the JSON shape (`schemaVersion`, `kind`, `resources` array). It does not verify that declared paths exist, resolve, or cover references actually used.
- `host_requirements` does not include `node`, although `legion designer` requires Node.js on PATH (`internal/lgtools/designer.go:94`).

#### D15 — P2: wrong upstream pin and missing provenance rows

**Evidence:**

- `skill-library/library/design/designer/engine/GUIDE.md:4` says `version: 3.7.1`. Upstream `pbakaus/impeccable` has tag `skill-v3.7.1` (commit `795e8ed5e5699b8072a89d34a60ecb1417f2215c`); upstream `main` on 2026-12-22 is package `4.13.20` (engine `0.1.55`), with 63 detector rules and 24 commands.
- `docs/THIRD_PARTY_NOTICES.md:111,115-119` records the pin as `skill-v4.12.0` and says "the exact pin these scripts were derived from is not recorded in the repository." That is inaccurate for the shipped engine: it is the 3.7.1 skill.
- The same notice has no row for Anthropic's `frontend-design` (Apache-2.0; the current surface guide says "absorbed from Anthropic's frontend-design"), huashu-design (MIT), or the `review-frontend` checklist source noted in `references/ui-ux-checklist.md:8` ("Source: vibecoder ui-audit").
- `reference/critique.md:62,65` documents exit code 3 for unavailable scans; upstream Impeccable currently documents exit 2 for findings and exit 1 for a target that could not be scanned, and our code implements neither.

#### D16 — P2: `legion-skill://` links are unresolved in the installed plugin

**Evidence:**

- Source and installed plugin each contain **58** `legion-skill://` links in the Designer skill (e.g., `engine/GUIDE.md:113`, `engine/GUIDE.md:164`, `engine/reference/critique.md` references).
- The release reference rewriter (`internal/xtask/assemble_refs.go`) explicitly skips scheme URIs (`assembleRefScheme`), and `assembleCheckPluginReferences` does not validate them. The installed plugin still contains the raw `legion-skill://` URIs.
- No resolver was found in `internal/` or `cmd/`. `internal/devcli/skill_export.go:343-350` rewrites them only for exported skills.
- Related low-severity path drift: the installed `references/manual.md:29` still says "Paths are under `library/design/designer/`", and lines 71/93 use `skills/_shared/...`; the installed plugin root is `skills/` and the skill is `skills/designer/`.

#### D17 — P2: stale naming and docs

- `src/registry/capabilities.json:485-495` and `dependencies.json` still use the capability id `lg-designer` while the shipped command is `legion designer`.
- `docs/legion-1.0/ARCHITECTURE.md:552` names `bin/lg-designer`, removed in `fb4ea055`.
- `legion designer context --help` prints the current project's `PRODUCT.md` instead of usage (observed against the Legion checkout).
- `skills/designer/` in the checkout has only empty directories; harmless because assembly flattens the library copy, but confusing to readers.

---

## 4. Pre-July bogusyogi/claude (2026-07-01)

**There was no skill named `designer` on 1 July 2026.** At commit `4d433ae85a` the designer capability was spread over 10 skills plus a migrated frontend-design source command. The direct ancestor is `redesign`, added on 4 July by `514825ff6f` and renamed `designer` on 12 July by `64217102d5`.

### 4.1 Inventory at 2026-07-01

| Skill | Files | Lines | Bytes | Role |
|---|---:|---:|---:|---|
| `impeccable` | 148 | 64,221 | 2,727,534 | Engine, 23 commands, 66 files under `scripts/` (detector, palette, hooks, live, huashu) |
| `review-frontend` | 11 | 1,852 | 149,985 | 4-pass UX/UI review, 8-state gate, design laws, scoring |
| `design` | 6 | 1,098 | 65,653 | Static creative: social, print, OG, banners, ad creatives |
| `brand-identity` | 4 | 594 | 39,035 | Brand system creation |
| `website` | 5 | 448 | 23,324 | Non-app web gates and signature tests |
| `brand` | 2 | 367 | 14,865 | Brand card loading |
| `app` | 3 | 318 | 14,934 | Product/app UI gates and state model |
| `review-animations` | 2 | 300 | 18,086 | Ten non-negotiable motion standards + standards |
| `emil-design-eng` | 1 | 679 | 27,335 | Emil Kowalski design engineering: animation decision framework, springs, gestures, performance |
| `audit-visual` | 1 | 62 | 3,989 | Vision-jury review of rendered screenshots |
| **Total** | **183** | **69,939** | **3,084,740** | |
| `.agents/skills/source-command-frontend-design` | 1 | 72 | — | Anthropic-derived frontend-design pipeline |

### 4.2 What the pre-July stack did well

- **Separate owners with explicit route guards.** `design` routed interactive work to `/app` and `/website`; `review-frontend` owned the frontend gate; `audit-visual` owned rendered screenshots; `brand-identity` owned identity creation.
- **Hard gates before pixels.** `website` had Phase 0 truth, 0.5 product parity, 1 signature mechanism, 2 three divergent directions, 2.5 option divergence, 3 differentiation guard, 4 build, 5 QA, 6 human eyes, 7 handoff. `app` had the 8-state hard-stop list and workspace-signature tests.
- **A real review protocol.** `review-frontend` gave the model a 4-pass rubric, a completeness gate, a single-critical-failure rule, two health scores and pairing obligations. This is better specified than the current critique path in several respects (see D8).
- **A serious motion doctrine.** `emil-design-eng` (679 lines) and `review-animations` (300 lines) were separate, opinionated standards. Current `motion-standards.md` absorbed the review standards well (ten standards, frequency table, easing, duration, origin, interruptibility, reduced motion, debugging).
- **A working engine.** `impeccable` had 66 files under `scripts/`: context, palette, detector, live mode, hooks, huashu export and video.

### 4.3 What the July consolidation changed

- `514825ff6f` (2026-07-04) deleted `website`, `app`, `emil-design-eng`, `review-animations` and the source frontend-design command; added `redesign` (119 lines, 2 references) and grew `audit-visual` to 384 lines by moving review references into it.
- `64217102d5` (2026-07-12) renamed `redesign` to `designer`, folded `impeccable` under `engine/`, folded `design` into static creative, and produced the first `designer` SKILL.
- This consolidation was correct: it removed ten overlapping entry points, hard-coded venture cheat sheets (DD/RH/SS), Windows paths and the mandatory auto-jury. The current skill retains the good gates and has a much cleaner single entry.

### 4.4 Pre-July content to recover (and what not to recover)

**Recover:**

1. `review-frontend`: 4-pass protocol, 8-state completeness gate, UX Health/UI Health scoring, single-critical-failure rule, UX/UI pairing obligations, and the six design-law gates (Hick, NNG, Baymard, Gestalt, Luxury UX, Peak-End). Add them to `engine/reference/critique.md` or a new canonical `references/critique-protocol.md`, not as another competing router.
2. The pre-July `impeccable` palette picker (`palette.mjs`, 633 lines, 129 seeds) and, if the no-arg menu is retained, `context-signals.mjs` (225 lines).
3. The pre-July static creative dimensions cheat sheet and workflow (`specialists/static-creative/references/marketing.md` already carries the dimensions table; keep the route to `image-generation` and `banana-image` and remove the six absent skill names).

**Do not recover:**

- The ten-skill split; the single Designer entry is better.
- Hard-coded brand cheat sheets; use the consuming project's brand source.
- Mandatory auto-jury; the current optional Oracle/Council route is better.
- Audio/voiceover (intentionally dropped on 2026-10-11; keep output silent).

---

## 5. Before the Rust port (2026-09-19, Legion `3c0e93e6`)

The Rust port began at `31fa7209` (2026-09-23). `3c0e93e6` is its parent: the last commit with the full JavaScript designer runtime and no Rust replacement obligation.

### 5.1 Pre-Rust inventory

| Metric | Pre-Rust (`3c0e93e6`) | Current (`65f3cd7c` / 1.0.19) |
|---|---:|---:|
| `SKILL.md` lines | 38 | 51 |
| Skill files | 219 | 125 + 57 tool files (**182** combined) |
| Skill bytes | 3,261,708 | 1,198,792 + 1,308,800 (**2.51 MB** combined) |
| `engine/scripts` files | 75 (1,775,479 bytes) | 57 in `tools/designer` (1,308,800 bytes) |
| Shipped detector/runtime files | all skill scripts (packaged in release) | **26** in `assembleDesignerFiles` |
| `designer/*` script routes in the pre-1.0 inventory | **33** | **3** (`detect`, `context`, `live-commit-manual-edits`) |
| Engine version | 3.7.1 | 3.7.1 |
| Registry rules | 54 | 54 |
| Commands in `engine/GUIDE.md` | 27 rows incl. `live`, `video`, `voiceover` | 24 rows incl. `deck`, `motion`; no `live`, `video`, `voiceover` |
| Eval cases | 12 (3+3+1+1+1+3) | 16 (3+3+4+2+1+3) |

The 33 `designer/*` script names recorded in `docs/provenance/pre-1.0/plans/legion-entrypoint-inventory-ca568a74.json` are:

`context`, `context-signals`, `critique-storage`, `detect`, `detect-csp`, `export-deck-pdf`, `export-deck-pptx`, `export-deck-stage-pdf`, `fetch-images`, `gen-deck-thumbs`, `hook`, `hook-admin`, `hook-before-edit`, `live`, `live-accept`, `live-commit-manual-edits`, `live-complete`, `live-inject`, `live-insert`, `live-poll`, `live-resume`, `live-server`, `live-status`, `live-target`, `live-wrap`, `mix-voiceover`, `narrate-pipeline`, `palette`, `render-narration`, `render-video`, `render-video-seek`, `tts-doubao`, `verify`.

### 5.2 Exact loss list since `3c0e93e6`

Comparing `skills/designer/` at `3c0e93e6` with the current skill plus `tools/designer` gives **41 missing files**; 4 files were added (`engine/huashu/assets/README.md`, `engine/scripts/modern-screenshot.LICENSE.txt`, `references/animations.md`, `references/visual-qa-capture.md`), so 219 − 41 + 4 = 182 current files. The categorized list is in Appendix A.

**Category breakdown:**

| Category | Files | Disposition |
|---|---|---|
| Huashu export / render / verify (`export_deck_*`, `gen_deck_thumbs`, `html2pptx`, `render-video*`, `verify.py`, `fetch_images.py`, `convert-formats.sh`, `editable-pptx.md`) | 11 | **Not intentionally retired in `retirements.md` except `html2pptx.js`.** Their Rust successors were deleted with the rest of Rust. Recover or remove the deliverables promise. |
| Huashu audio (`add-music`, `mix-voiceover`, `narrate-pipeline`, `render-narration`, `tts-doubao`, `audio-design-rules.md`, `sfx-library.md`, `voiceover-pipeline.md`, `narration_stage.jsx`) | 9 | **Intentionally dropped 2026-10-11** (`retirements.md:191-192`). Do not restore. |
| Live mode (`live*.mjs` top-level scripts and `live.md`) | 12 | The `live/*.mjs` modules still exist in `tools/designer` but are not shipped; the top-level server/poll entry points and `live.md` are gone. Still advertised in `SKILL.md`, `manual.md`, `surface-design/GUIDE.md`, `engine/GUIDE.md` and `brand.md`. Decide: restore or remove all claims. |
| Hooks (`hook.mjs`, `hook-admin.mjs`, `hook-before-edit.mjs`, `hooks.md`) | 4 | Superseded by Go hook reminder (`internal/hooks/live_progress.go`), but the detector does not run and stop does not reopen. |
| Palette (`palette.mjs`) | 1 | Dropped without equivalent; GUIDE now asks the model to choose a seed itself. Easy recovery. |
| Context signals (`context-signals.mjs`) | 1 | Dropped; GUIDE still reads its output fields. |
| Critique storage (`critique-storage.mjs`) | 1 | Dropped; no current caller. Low priority unless the critique/polish backlog is restored. |
| Detector entry / CSP (`detect.mjs`, `detect-csp.mjs`) | 2 | `detect.mjs` is the critical missing wrapper (D1). `detect-csp.mjs` was live-mode-related. |
| Other (`engine/huashu/assets/README.md` added now, `modern-screenshot.LICENSE.txt` added now) | — | current additions |

Note: `detect-antipatterns.mjs` and `detect-antipatterns-browser.js` still exist in `tools/designer`, but are **not in the release** (D2 and Appendix B). `tools/designer` also contains the full structure test fixtures; they are not shipped, which is fine, but the release has no test against them.

### 5.3 What the Rust-to-Go round trip lost

- `docs/provenance/retirements.md:203-246` records Rust successors for the JS detector, live mode, hooks and huashu scripts. Most of those Rust files were then deleted by `aa43a0ee` (2026-12-13, "Remove remaining Rust sources before qualification"). The Go port restored only the three `legion designer` tools.
- The 2026-12-04 `fb4ea055` change says it removed `design-gate` and `open-for-review` because they had no script, and its commit message says "the designer skill describes only the commands that run"; the actual `SKILL.md:33` still lists all four.
- The current release's `legion` command is one binary and does have `legion audit visual capture` in Go (`internal/legioncli/audit_visual.go:16-27`), which is a better foundation for rendered evidence than the pre-Rust Node capture path. Designer does not call it.

**Conclusion on loss:** the skill text got better in width and explicitness, but the executable half regressed from a full Node engine (plus Rust ports) to three tools, and the three-tool surface has two critical defects in the installed release.

---

## 6. Top designer skills on GitHub (inspected 2026-12-22)

**Selection method:** public repositories whose primary artifact is a design/design-craft skill for coding agents, ranked by GitHub star count at retrieval (22 Dec 2026, ~22:18 IST via GitHub API). Each candidate was shallow-cloned to `/tmp` and read at the pinned commit below. Stars are repository stars, not per-skill installs.

| Project (URL) | Repo stars | License | Inspected commit | Form | Main mechanism |
|---|---:|---|---|---|---|
| [nextlevelbuilder/ui-ux-pro-max-skill](https://github.com/nextlevelbuilder/ui-ux-pro-max-skill) | **166,981** | MIT | `1752d28c14474ef8e2240e8732898e0fe8de7c71` | Skill + Python search |
| [pbakaus/impeccable](https://github.com/pbakaus/impeccable) | **129,619** | Apache-2.0 | `e5dff61ece40654c2c8e7eb0b8149eab3c3b25f7` | Skill + CLI + Rust/WASM engine |
| [anthropics/skills](https://github.com/anthropics/skills) (`skills/frontend-design`) | **210,823** | Apache-2.0 (frontend-design `LICENSE.txt`) | `c82f95bc9d46711013adb11f692bcd915f559ce0` | Skill text |
| [Leonxlnx/taste-skill](https://github.com/Leonxlnx/taste-skill) | **132,362** | MIT | `bada7b70eb0c0f0d59ebfeac5c3022d54646b0eb` | Skill + 195 scripts + 3,171 assets |
| [Nutlope/hallmark](https://github.com/Nutlope/hallmark) | **72,047** | MIT | `04977e15f3dfd6ee4b74c887dac3eb52665d6c92` | Skill + Node linter + evals |
| [emilkowalski/skills](https://github.com/emilkowalski/skills) | **67,388** | MIT | `82d613b20ae1ef6e8c1951232d8f8edabf784f95` | 23 focused skills |
| [vercel-labs/agent-skills](https://github.com/vercel-labs/agent-skills) (`web-design-guidelines`) | **36,222** | no `LICENSE` file observed at the inspected commit | `18e8440f8e9eebe072fe1617bf19af957e942a97` | Skill + 191-line rule list |

Also inspected for provenance/context: [alchaincyf/huashu-design](https://github.com/alchaincyf/huashu-design) (32,696 stars, MIT, `master`; the upstream of the huashu material folded into Designer) and [obra/superpowers](https://github.com/obra/superpowers) (342,225 stars, MIT; general agent-skill framework, not a design specialist).

### 6.1 What each leader does better than our skill

#### pbakaus/impeccable (our upstream)

- Upstream main is **v4.13.20**, engine **0.1.55**, with **63 deterministic rules**, 24 commands, 44 reference files, and 71 files in `skill/`. Our engine says 3.7.1 (upstream tag `skill-v3.7.1`, commit `795e8ed5`), has 54 rules, and has 58 `legion-skill://` links.
- Upstream v4 added four modes (Persuade, Operate, Read, Experience), `new-work` / `new-work-world` / `new-work-comp`, `craft-floor.md`, `critique-rubric.md`, `doctor`, native `ios.md` / `android.md` / `audit.native.md`, `generate`, and a `hooks.md`/`live-setup.md` flow.
- Upstream v4's detector is a Rust core compiled to WASM, shipped in a browser bundle (212 KB) and invoked by an `impeccable` CLI; the design hook scans every UI file after edits. Our release instead ships a Node script whose entry is broken, with no browser script or parser deps.
- Upstream skill license is Apache-2.0, with a `NOTICE.md` and a full license file; our notice records the wrong pin (`skill-v4.12.0`) and says the exact pin is not recorded.

**Adopt:** the v4 skill architecture (modes, craft-floor, new-work semantics, critique rubric, doctor, native refs) as prose/method, keeping Legion's specialists, parametric contract, brand integration and audit/visual boundaries. Do **not** reintroduce Rust; port the rules we need to Go or vendor the JS. Update the notice pin to the exact commit/tag actually used.

#### nextlevelbuilder/ui-ux-pro-max-skill

- Description: "80 UI styles, 194 color palettes, 74 font pairings, 141 UX guidelines, 25 chart types across 22 tech stacks." The repository contains 13 CSV data files (3,093 lines total) and Python tools: `search.py` (17 KB), `core.py` (58 KB), `design_system.py` (97 KB), `preview.py`, plus tests.
- Its `--design-system` aggregates product/style/color/landing/typography matches, applies reasoning rules from `ui-reasoning.csv`, and outputs a complete system. It supports `--variance`, `--motion`, `--density` dials, `--tokens dtcg|css`, `--persist` to `design-system/<slug>/MASTER.md` plus per-page overrides, `--preview`, and RTL handling.
- Our `specialists/static-creative/references/ui-ux-pro-max/reference.md` (723 lines) is a static reference only. We have no searchable dataset, no token export and no design-system generator.

**Adopt:** a small Go-native design-intelligence lookup (`legion designer styles|palette|font|ux|tokens`) backed by bundled data; keep the existing reference for prose, but make the tables queryable. Even a 20-style / 20-palette subset with DTCG export would be a large capability gain.

#### anthropics/skills — frontend-design

- The current SKILL is only **71 lines** and is the clearest pure-taste prompt in the set. It establishes a design-lead stance, grounds the design in a concrete subject, gives typography rules, names five current AI-generation clusters, and mandates a two-pass plan: 4–6 named hex values, 2+ type roles, a one-sentence layout concept + ASCII wireframe, then a separate critique before code.
- Its 2026 calibration list names tells we do not currently name anywhere in Designer: a single italic/bold/colored word inside a headline; all-caps labels; middle-dot meta strings (`A · B · C`); an arrow appended to link/button text; tinted near-black (`#0B0B0B`, `#111`) as a substitute for black; monospace for small data labels. A grep over the Designer tree found no references to middle-dot meta, tinted near-black, single-word emphasis or arrow-suffixed link text.
- Our surface guide says it "absorbed from Anthropic's frontend-design"; the older ideas are present (subject grounding, hero thesis, two-pass plan, boldness in one place, copy rules, quality floor), but the 2026 tells are missing from `references/design-slop.md`.

**Adopt:** update `design-slop.md` and the design-tell wording with these six current tells; add a `frontend-design` provenance row in `THIRD_PARTY_NOTICES.md`.

#### Nutlope/hallmark

- 154-line `SKILL.md`, **50 themes** (51 markdown files including `index.json` + 50 JPGs) under `references/themes/`, **90 distinct gate labels** in `references/gates.md`, and 7,571 lines of Node scripts: `sloplint.mjs` 4,426 lines, `sloplint-render.mjs` 1,283 lines, `theme.mjs` 660 lines, `refcheck.mjs` 405 lines, plus install/capture/image scripts and tests.
- Gates are tiered **Floor / Reflex / Finish**, with waiver and "answered" syntax in the CSS stamp; `--render` measures the page at 8 widths, checks contrast against pixels, focus rings by tabbing, section rhythm, photo share, crowding, overlap, and overflow. Two fresh-context reviews (hero, final page) are mandatory.
- The 8-brief eval harness (`eval/briefs.json`) compiles the skill into packs, runs real harnesses and API arms, screenshots at 3 sizes, scores with `sloplint`, and judges with a blind vision rubric. Its 2026-07-23 findings include: full pack vs floor-only on open models (GLM 96 floor-only FAILs vs 0 full-pack; Kimi 30 vs 0), a repair loop that cleared 100% of GLM's deterministic FAILs in one round, zero invented metrics on the metric-temptation brief, and rotation across themes.

**Adopt:** the tiered gate vocabulary, rendered lint at multiple widths, the waiver-with-evidence mechanism, fresh-context review, theme/material rotation to prevent convergence, and the eval harness design. We already have the browser infrastructure in Go (`internal/browser`, `legion audit visual capture`), so we do not need Hallmark's Node stack.

#### Leonxlnx/taste-skill

- 68-line `SKILL.md`; 195 scripts (60,848 lines), 42 reference files, 3,171 assets (120 MB); `agents/taste-skill` includes a `Stop` hook that runs `scripts/gate.mjs --hook claude`; `look.mjs` renders a local HTML file and inspects screenshots; section/style asset libraries provide concrete building blocks rather than abstract advice.
- Its `Stop` hook is the enforcement pattern we partially copied, but ours does not yet run any check.

**Adopt:** (1) keep/strengthen the Stop hook, but make it execute a deterministic check and return evidence; (2) expand the visual asset library (themes, section patterns, type pairings) only after the detector and eval loop exist, because assets without checks just add tokens.

#### emilkowalski/skills

- 23 deliberately narrow skills covering motion, gestures, interaction, performance and taste: `emil-design-eng` (678 lines), `review-animations`, `interrupt-ui` (test every animation at 30% and 70% midpoint), `break-ui` (worst-case data), `fix-layout-shift`, `find-animation-opportunities`, `remove-animations`, `choreograph`, `apple-design`, `gestures`, `mobile-native`, `learn-taste`, `prototype`, `ui-research`, `pick-ui-library`.
- Our `motion-standards.md` absorbed the older `emil-design-eng`/`review-animations` core well, but we have no `learn-taste` loop that turns a user's corrections into durable `DESIGN.md` rules, no `break-ui` worst-case test, and no `interrupt-ui` audit as a distinct pass.

**Adopt:** add a bounded `learn` step after design work (record confirmed corrections into the project's `DESIGN.md` / `.designer/lessons.md`, never invent a why), plus a worst-case-data and interruptibility check in critique.

#### vercel-labs/agent-skills — web-design-guidelines

- 51-line `SKILL.md` + 191-line `references/command.md`, **104 bullets** in 17 sections: Accessibility, Focus States, Forms, Animation, Typography, Content Handling, Images, Performance, Navigation & State, Touch & Interaction, Safe Areas & Layout, Dark Mode & Theming, Locale & i18n, Hydration Safety, Hover & Interactive States, Content & Copy, Anti-patterns. Rules are pinned to upstream commit `434b7f91364665f2f733b310ec54809bf8f37937` with SHA-256 `d246b026f4f29b5823a9cc857f9edf3d2507002e055e32040cadeaf3b38e0234`.
- Examples we do not obviously cover in our motion/typography references: curly quotes/ellipsis, `tabular-nums`, `autocomplete="off"` on non-auth fields, never blocking paste, focus first error on submit, sticky header not covering focused elements, `Intl.DateTimeFormat`/`Intl.NumberFormat`, `content-visibility` / virtualization cautions.

**Adopt:** add a compact "web interface compliance pass" reference (or fold the 17 sections into `references/website.md` and `references/ui-ux-checklist.md`) and keep its pinned source hash.

### 6.2 Cross-cutting benchmark table

| Dimension | Legion Designer today | Best public comparison | Gap / action |
|---|---|---|---|
| Short trigger entry | 51-line SKILL, but points to a manual that points to the engine | Anthropic 71 lines; Hallmark 154; Taste 68 | Keep short, but put the core 7-step method in SKILL (already there) and make branch selection unambiguous |
| Craft/taste doctrine | Very strong; parametric contract, hard gates, exemplar-first, design-slop, native guidance | Impeccable 4.13 skill refs; Hallmark themes; Anthropic calibration | Add 2026 tells, restore review-frontend protocol, dedupe owners |
| Deterministic linter | 54 rules registered; **detect no-op in release**, static fallback, browser script missing | Impeccable 63 rules (Rust/WASM); Hallmark 85 gates + rendered lint; Taste Stop gate | **P0:** make detect run; ship assets; add Go native lint with rendered checks |
| Rendered evidence | `legion audit visual capture` exists in Go, but Designer does not call it | Hallmark `--render` at 8 widths; Impeccable browser/hook | **P1:** wire Designer critique / build loop to `legion audit visual capture` or a new `legion designer lint --render` |
| Enforcement | Post-edit reminder only; Stop `Reopen:false` | Impeccable hook after every edit; Taste Stop gate | **P1:** align C04 and implementation; run detector in hook |
| Evaluation | 16 declarative cases; no model runner | Hallmark 8-brief eval + blind vision judge; Impeccable tests | **P1:** build an executable eval harness and record baseline/vs baseline |
| Variation / anti-convergence | 9 component exemplars, category-reflex prose, parametric axes | Hallmark 50 themes + log; UIUX 80 styles/194 palettes/74 pairs; Taste 3,171 assets | **P2:** add exemplar/theme catalog + per-project rotation log; add palette/typography tables |
| Data-driven retrieval | 723-line static UI/UX reference | UIUX Pro Max searchable CSV + design-system generator + tokens | **P2:** add Go search/index + DTCG/ CSS token export |
| Native/platform coverage | Leads: native-app.md 210, native-feedback.md 419, motion/native.md 398, webview.md 130 | Impeccable now adds iOS/Android; most others web-only | Protect and keep platform checks; add `legion` tests for native not applying web rules |
| Brand integration | Leads: brand skill, `.brand/tokens.json`, brand-identity handoff, per-brand anti-patterns | Hallmark design.md; UIUX design system | Keep; make brand token reading deterministic and tested |
| Upstream/licensing hygiene | Weak: 3.7.1 vs 4.13.20; wrong pin; missing rows | Impeccable pins/tags and NOTICE; Vercel pins hash | **P1:** fix NOTICE, decide rebase policy, record upstream tag |

---

## 7. How to recover, improve and elevate

Ordered by dependency and by what removes a false green fastest. Effort is not a measured run; the first critical-path step is named per item.

### Phase 0 — Stop false greens and false claims

**0.1 Fix the detector entry point (D1).**
- Change `internal/lgtools/designer.go:20` to map `"detect"` to `engine/scripts/detector/detect-antipatterns.mjs`, or add an entrypoint guard to `main.mjs`. If using `detect-antipatterns.mjs`, add it to `internal/xtask/assemble.go:423-450`.
- Acceptance: in a checkout and in an assembled release, `legion designer detect --json <bad-landing fixture>` exits 2 and returns `overused-font` + `marketing-buzzword`; a clean fixture exits 0 with `[]`. This is a behaviour test, not a fake-node argument test.
- No measured ETA; first critical-path step is the mapping change plus one fixture test.

**0.2 Ship the browser script and static parser dependencies (D2, D3).**
- Add `engine/scripts/detector/detect-antipatterns-browser.js` to `assembleDesignerFiles` and extend `TestDesignerFilesAreClosed` to resolve files read by `fs.readFileSync(path.resolve(...))`, not only static imports.
- Choose one static parser strategy:
  - **Short-term:** vendor `htmlparser2`, `css-select`, `css-tree`, `domutils` inside the shipped designer tree and import them from there (or rewrite their bare specifiers). Add a release smoke test from a temp directory with no `node_modules`.
  - **Recommended end state:** port the detector rules to Go (the release already has a Go browser package and audit scanners) so Designer no longer depends on Node/npm at all. If the JS detector stays, declare Node as a host requirement or install a deterministic Node runtime.
- Remove the silent `catch { return detectText(...) }`; emit a coverage/`engine: "regex-only"` field and a typed unavailable reason whenever the parser is absent.

**0.3 Make failures non-clean (D4).**
- In `tools/designer/engine/scripts/detector/cli/main.mjs`, track per-target failures. If any requested target could not be scanned, do not print `[]` with exit 0. Return a typed unavailable result and a non-zero exit consistent with the documented contract (exit 3 as `critique.md` says, or align all docs to upstream's exit 1).
- Add tests for: missing browser script, missing Chrome, unreachable URL, non-HTML target. Every case must fail loudly and name the reason.
- Acceptance: no code path can produce `[]` after an `Error:` line.

**0.4 Fix the skill text to match the runtime (D5, D6, D12).**
- `SKILL.md:33`: list only real tools: `legion designer detect`, `context`, `live-commit-manual-edits`; or restore `design-gate`/`open-for-review`/`live` first.
- `manual.md:36`: remove `live` unless restored; align `manual.md:6` `TERMINAL` with `SKILL.md:32`.
- `engine/GUIDE.md:6`: remove `live` from `argument-hint`; remove `video`/`live` claims from `surface-design/GUIDE.md:42-44` and `brand.md:42` unless restored.
- `engine/GUIDE.md:17`: remove the `UPDATE_AVAILABLE` instruction or restore the update check (commit `0393e3e5` deliberately removed it).
- `engine/GUIDE.md:146-155`: either restore `context-signals.mjs` (from `3c0e93e6`) and call it, or rewrite the no-argument branch to use only `context.mjs` output (PRODUCT/DESIGN/register).
- Replace `legion review` in `banned-words.md:11,102` and `surface-design/GUIDE.md:154` with a real command (for example the restored `legion designer gate`, or the existing `legion audit` surface).
- `engine/reference/craft.md:71`: change "asset slicing via the `impeccable_asset_producer` subagent" to inline, matching `CHILD_AGENTS_MAX: 0` and `codex.md:80`.
- `references/manual.md:29,71,93` and `specialists/static-creative/references/marketing.md:6,48-51`: replace stale paths/skills with the delivered layout and the existing `image-generation` skill/`banana-image` capability; if `image-generation` is meant to be callable, add it to `MAY_CALL_SKILLS` and `dependencies.json`.
- `SKILL.md` allowed-tools: include `Bash(legion audit *)` if app.md's `legion audit visual` route is intended to be callable, or route it through the `qa`/`audit-visual` skills instead.

**0.5 Make the tests catch 0.1–0.4 (D10).**
- Rewrite `designerCallRE` in `internal/lgtools/designer_skills_test.go` to parse every `` `legion designer ...` `` token, split on `|`, and verify every name in `designerEntries`. It must fail today on `design-gate`, `open-for-review` and `live`.
- Add a shipped-tree test: assemble to a temp directory, run the real JS entry points with real Node (skip with a clear reason only if Node is unavailable), and assert exit codes/findings on fixtures. Include static HTML, URL (mock/local server), and missing-runtime cases.
- Add a release-assembly test that every file read by a shipped script exists in `assembleDesignerFiles`. Include `detect-antipatterns-browser.js`.
- Add a command-surface test: every `legion <tool>` named in `library/design/designer` must exist in CLI help or in an explicit "intentionally not available" list. This catches `legion review` and `legion designer live`.

**0.6 Add real rendered evidence to the Designer loop (D9 / improvement).**
- Wire a Designer check to the existing Go capability: `legion audit visual capture --url <page> --out <file> --viewport 1440x900` (`internal/legioncli/audit_visual.go:16-27`). A `legion designer lint --render` (or `legion designer gate`) can capture 5 breakpoints and run detector rules against the rendered DOM/browser.
- Add a fixture that proves the command runs without a foreground window.
- Reconcile C04: either make `liveDesignerStop` return `Reopen: true` on a UI diff without a recorded `visual_capture` (bounded once per turn by `liveTurnReopened`), and update `docs/legion-1.0/ARCHITECTURE.md:531`, or change `contracts/C04-hook-protocol.md:249` to the intentional advisory rule. One authority must win.

### Phase 1 — Restore the eroded engine

**1.1 Restore the palette picker (easy win).** Recover `palette.mjs` (633 lines, 129 OKLCH seeds + composition rules) from `3c0e93e6` or port the seed table to Go, and put setup step 5 back in `engine/GUIDE.md:21`. It is deterministic, small, and already has the concentration rules that prevent the generic palette. Add a test that `--from <key>` is deterministic and returns a valid seed.

**1.2 Restore context signals or simplify the routing.** Either ship `context-signals.mjs` behind `legion designer context --signals` (and update GUIDE), or delete lines 146-155's references to signals that no longer exist. Prefer a Go implementation so `context` stays one command.

**1.3 Restore the design gate in Go.** `3c0e93e6:src/lib/design-gate.mjs` is a 280-line deterministic gate with:
- motion-plan + motion-gate verdict checks,
- banned-word / structural-glyph checks from `references/banned-words.md`,
- a long-sentence anti-pattern check,
- lighthouse/axe availability probes (currently "unavailable" if absent),
- bundle-delta and breakpoint screenshot checks,
- waivers with required reasons, and a JSON report.

Port it to `legion designer gate` (Go), wire `surface-design/GUIDE.md` Phase 5d/5e to it, and replace the false `legion review` references. Acceptance: a fixture surface with a missing motion gate and a banned word returns `verdict: fail` with named checks; a waived check with a reason passes and records the waiver.

**1.4 Decide live mode and huashu exports.**
- Live mode needs the 11 top-level scripts and `live.md` (the `live/*.mjs` modules still exist in `tools/designer` but are not shipped); upstream v4 has a newer live/generate design. Either restore the pre-Rust live set (from `3c0e93e6`) or explicitly remove every `live` reference and record the retirement. Do not leave the current half-state.
- Huashu export/render: restore `export_deck_pdf.mjs`, `export_deck_pptx.mjs`, `export_deck_stage_pdf.mjs`, `gen_deck_thumbs.mjs`, `html2pptx.js`, `render-video.js`, `render-video-seek.js`, `verify.py`, `fetch_images.py`, `convert-formats.sh`, `editable-pptx.md` from `3c0e93e6` or upstream `huashu-design`, package their Node/Python/ffmpeg dependencies, or remove the PPTX/PDF/MP4/GIF deliverables from the docs. Keep audio retired.

**1.5 Recover the review-frontend protocol (D8).** Add one canonical `references/critique-protocol.md` containing:
- the 4 passes (Cognition & Flow; Visual Architecture; Kinesthetics & States; Craft & Delight),
- the 8-state gate,
- the UX/UI pairing rule,
- UX Health / UI Health scoring + single-critical-failure floor,
- the six design laws (Hick, NNG, Baymard, Gestalt, Luxury UX, Peak-End), with a task-kind selector so an app does not apply ecommerce rules and a landing page does not apply app-density rules.

Have `engine/reference/critique.md` point to it rather than duplicating a second rubric. Keep Nielsen's 10 heuristics from the current engine as a separate scored subsection (they are already there and have useful anchors).

**1.6 Fix provenance and dependency truthfulness.**
- Update `docs/THIRD_PARTY_NOTICES.md:111-119`: pin the actual Impeccable skill tag/commit (`skill-v3.7.1` at `795e8ed5` if not rebased; if rebased, the new exact pin). Add rows for Anthropic `frontend-design` (Apache-2.0, commit `c82f95bc`), `alchaincyf/huashu-design` (MIT), and the `review-frontend` / `vibecoder ui-audit` source. Include the full Apache-2.0 license text in the shipped skill/package if upstream prose is shipped.
- Make `dependencies.json` complete or delete it; extend `legion-dev check-dependency-closure` to verify every declared path exists and every REQUIRED_READS path is declared.
- Fix `legion-skill://` rewriting at assembly time (or teach the host resolver) so installed skill files contain relative paths. Add a validation to `assembleCheckPluginReferences` that resolves each `legion-skill://` target to a shipped file.

### Phase 2 — Elevate

**2.1 Rebase on Impeccable 4.13.20 (or declare a fork baseline).** Copy the v4 skill method into Legion's own words (Apache-2.0 permits it with notice):
- four modes (Persuade / Operate / Read / Experience),
- `new-work` vs refinement semantics ("the brief wins"; "refinement preserves; redesign replaces"),
- `craft-floor.md` and `critique-rubric.md`,
- `doctor` / stale-context handling,
- native iOS/Android guidance and `generate`/live flow if adopted,
- the 63-rule detector list.
Keep Legion's `references/components/`, `specialists/motion|glass|illustration|static-creative`, `parametric-design.md`, brand token integration, and audit-visual/QA boundaries. Do not reintroduce Rust; if the detector becomes Go-native, add rules incrementally with fixtures.

**2.2 Build `legion designer lint` as a native Go command.**
- Static pass: port the 54 existing rules (or invoke the shipped JS until ported) over HTML/CSS/JSX/TSX/Vue/Svelte.
- Render pass: reuse `internal/browser` and `legion audit visual capture` to capture the 5 breakpoints already defined in the pre-Rust `BREAKPOINTS` array (`360, 768, 1024, 1440, 1920`), evaluate contrast, overflow, focus, fold, and section rhythm.
- Adopt Hallmark's tier vocabulary: `floor` (never waivable), `reflex` (waivable with reason in a stamp/JSON), `finish` (reported, non-blocking). Return JSON with rule id, tier, file:line, message, evidence path.
- Acceptance: bad-landing fixture fails on structure rules; clean fixture passes; missing runtime returns typed unavailable, never empty array.

**2.3 Add design intelligence retrieval (UI/UX Pro Max model).**
- Bundle curated CSV/JSON tables in the skill or Go binary: styles, palettes, font pairings, UX guidelines, chart types, stack notes.
- Add commands: `legion designer styles "<query>"`, `palette`, `fonts`, `ux`, and `tokens --format dtcg|css`.
- Keep `ui-ux-pro-max/reference.md` as the human-readable reference, but stop asking the model to manually scan 723 lines for a palette decision.
- Add provenance rows in `THIRD_PARTY_NOTICES.md` if data/method is taken from that MIT project.

**2.4 Add variation machinery.** Hallmark's 50 themes and log show one answer to model convergence: deal a material, stamp the choice, log it, and make the mirror test fail repeated combinations. Designer has 9 component exemplars and a parametric contract, but no log or rotation. Add:
- a small catalog of brand-agnostic design materials/themes (first 10-20, not 50 empty placeholders),
- `.designer/log.json` (signature, palette roles, type roles, layout grid, motion character),
- a mirror test before building: if a neighbouring brief in the same category would get this exact combination, change one decision and say which.

**2.5 Build the executable eval harness.**
- Use the existing 16 cases as the seed, add at least 8 matched build briefs (website, app, native, static, motion, critique, safety, pressure) and 8 trigger/non-trigger prompts.
- Run in fresh temp projects with the real harness (or the available agent CLI), record model/host/permissions/commit, capture outputs and screenshots, run `legion designer lint`, and score with a blind judge that sees no version labels.
- Compare: current Designer vs next Designer, and Designer vs Anthropic frontend-design / a no-skill control (and optionally Hallmark in its harness) on the same briefs. Use Hallmark's eval README as a template for pack compilation, screenshots, scoring, judge, report.
- Record results in `docs/audits/` or `evals/`; do not claim "beats" without matched task results (this is also the Legion standard in `docs/architecture/GO-MIGRATION.md` section U).

**2.6 Add a learning loop.**
- Adopt the `learn-taste` idea: after a design task, collect corrections the user made, propose each as a rule with its reason, and write only approved rules to the project's `DESIGN.md` (or `.designer/lessons.md`). Never invent a reason; a check (token/hex/property lint) beats a sentence.
- Add `legion designer doctor` (from Impeccable v4) to detect stale `PRODUCT.md` / `DESIGN.md` / `.impeccable` state and recommend refresh.

**2.7 Trim and consolidate authority.**
- One owner per rule: craft bans in `references/design-slop.md`; motion bar in `references/motion-standards.md`; surface phase spine in `specialists/surface-design/GUIDE.md`; engine command flows in `engine/reference/*`; shared budget/route rules in `references/manual.md`. Replace duplicated passages with links.
- Keep `SKILL.md` under the 6 KB budget (currently 3,577 bytes) and keep the 7-step core method there; the prior plan's measurement that references are read only 31% of the time is the reason not to move the method deeper again.

---

## 8. Acceptance checklist

Run these after the recovery changes, on the same commit, in a checkout and in an assembled release:

- [ ] `node tools/designer/engine/scripts/detector/tests/structure/run-structure-smoke.mjs` → all six fixtures PASS (currently passes in checkout).
- [ ] `legion designer detect --json <bad-landing.html>` → exit 2 with `overused-font` and `marketing-buzzword`; `legion designer detect --json <clean.html>` → exit 0, `[]`; this exact command was a silent exit 0 no-op on 22 Dec 2026.
- [ ] `legion designer detect --json <html with low contrast and nested card>` → includes `low-contrast` and `nested-cards`, not only regex rules; from a temp directory with no repo `node_modules`.
- [ ] `legion designer detect --json <unreachable url>` → non-zero typed unavailable with the reason; never `[]` with exit 0.
- [ ] Installed release contains `detect-antipatterns.mjs` (or equivalent entry) and `detect-antipatterns-browser.js` and parser dependencies; every file read at runtime is listed by `assembleDesignerFiles`.
- [ ] Every `legion designer <sub>` token in `skill-library/library/design/designer/` resolves in `legion designer` usage, including pipe-separated lists; every `legion <tool>` reference resolves or is explicitly retired.
- [ ] `legion designer context` prints PRODUCT/DESIGN/register and the no-argument GUIDE has no reference to fields no command emits.
- [ ] `legion designer gate` (or the chosen restored name) writes a JSON report with motion, banned words, typography, breakpoints, bundle delta and waivers; a missing required check fails rather than passes.
- [ ] `contracts/C04-hook-protocol.md` and `internal/hooks/live_progress.go` agree; a UI edit without a recorded visual capture has the decided stop behaviour.
- [ ] `legion designer` works from the installed 1.0.19 layout without the repository checkout (temp HOME / temp project).
- [ ] Eval harness: at least one baseline run recorded with model, host, commit, prompts, outputs, lint scores and blind-judge results.
- [ ] `gate build . --workspace root` passes after the changes (not run during this audit; no code was changed here).

---

## Appendix A — 41 files present at the pre-Rust commit (`3c0e93e6`) and absent now

Compared with the current skill plus `tools/designer`. Paths are relative to the pre-Rust `skills/designer/`.

**Huashu export/render (11):** `engine/huashu/scripts/add-music.sh`, `convert-formats.sh`, `export_deck_pdf.mjs`, `export_deck_pptx.mjs`, `export_deck_stage_pdf.mjs`, `fetch_images.py`, `gen_deck_thumbs.mjs`, `html2pptx.js`, `render-video-seek.js`, `render-video.js`, `verify.py`; `engine/huashu/references/editable-pptx.md`.

**Huashu audio (9, intentionally dropped):** `engine/huashu/scripts/mix-voiceover.sh`, `narrate-pipeline.mjs`, `render-narration.sh`, `tts-doubao.mjs`; `engine/huashu/references/audio-design-rules.md`, `sfx-library.md`, `voiceover-pipeline.md`; `engine/huashu/assets/narration_stage.jsx`.

**Live mode (12):** `engine/scripts/live.mjs`, `live-accept.mjs`, `live-complete.mjs`, `live-inject.mjs`, `live-insert.mjs`, `live-poll.mjs`, `live-resume.mjs`, `live-server.mjs`, `live-status.mjs`, `live-target.mjs`, `live-wrap.mjs`; `engine/reference/live.md`. (The `engine/scripts/live/*.mjs` modules still exist in `tools/designer` but are not shipped by `assembleDesignerFiles`.)

**Hooks (4):** `engine/scripts/hook.mjs`, `hook-admin.mjs`, `hook-before-edit.mjs`; `engine/reference/hooks.md`.

**Palette / context / critique / detect (5):** `engine/scripts/palette.mjs`, `context-signals.mjs`, `critique-storage.mjs`, `detect-csp.mjs`, `detect.mjs`.

> Note: the category counts above overlap on some live files; the authoritative number is the computed set difference: **41 missing files**, **219 pre-Rust skill files → 182 current combined skill+tool files**. The audio subset is intentionally retired per `docs/provenance/retirements.md:191-192`; the rest need a decision (restore or record an explicit retirement).

## Appendix B — 31 files in `tools/designer` not shipped by `assembleDesignerFiles`

- `engine/scripts/detector/detect-antipatterns.mjs` **(contains a working CLI entry)**
- `engine/scripts/detector/detect-antipatterns-browser.js` **(required by URL scans; 196,935 bytes)**
- `engine/scripts/detector/browser/injected/index.mjs`
- `engine/scripts/command-metadata.json`
- `engine/scripts/detector/tests/structure/{app-shell,bad-landing,cta-competition,good-landing,hover-header,site-exists,site-index}.html` and `run-structure-smoke.mjs`
- `engine/scripts/hook-lib.mjs`
- `engine/scripts/lib/design-parser.mjs`
- `engine/scripts/live-browser-dom.js`, `live-browser-session.js`, `live-browser.js`
- `engine/scripts/live-discard-manual-edits.mjs`
- `engine/scripts/live/{browser-script-parts,completion,event-validation,insert-ui,manual-apply,manual-edit-routes,session-store,svelte-component,sveltekit-adapter,ui-core,vocabulary}.mjs`
- `engine/scripts/modern-screenshot.LICENSE.txt`, `modern-screenshot.umd.js`

## Appendix C — Key raw evidence

```
$ "$HOME/Library/Application Support/Orthic Labs/Legion/current/bin/legion" --version
legion 1.0.19

$ "$HOME/Library/Application Support/Orthic Labs/Legion/current/bin/legion" designer
legion designer: usage: legion designer <detect|context|live-commit-manual-edits> [args]
exit=2

$ "$HOME/Library/Application Support/Orthic Labs/Legion/current/bin/legion" designer detect --json /tmp/bad.html
exit=0
stdout:
stderr:

$ node tools/designer/engine/scripts/detector/detect-antipatterns.mjs --json tools/designer/engine/scripts/detector/tests/structure/bad-landing.html
[overused-font, marketing-buzzword]
exit=2

$ node tools/designer/engine/scripts/detector/tests/structure/run-structure-smoke.mjs
PASS bad-landing.html: got [cta-below-fold, headline-word-wall, hero-viewport-hog, missing-hero-media, one-word-lines]
PASS good-landing.html: got []
PASS app-shell.html: got []
PASS cta-competition.html: got [hero-cta-competition]
PASS hover-header.html: got [hover-contrast, oversized-header]
PASS site-sweep: broken=1 (want 1), missing-required=2 (want 2)
structure smoke: all fixtures pass
exit=0

$ .../legion designer design-gate
legion designer: no tool named 'design-gate'. Known: detect, context, live-commit-manual-edits
exit=2

$ .../legion designer live
legion designer: no tool named 'live'. Known: detect, context, live-commit-manual-edits
exit=2

$ .../legion designer open-for-review
legion designer: no tool named 'open-for-review'. Known: detect, context, live-commit-manual-edits
exit=2

$ .../legion review
legion: unknown command "review"
exit=2

$ node --input-type=module -e "import('htmlparser2')..."
no ERR_MODULE_NOT_FOUND

$ node --input-type=module ... installed main.mjs, URL https://example.com
Note: puppeteer not installed — scanning via installed Chrome/Edge over CDP (visual-contrast screenshot lane skipped).
Error: ENOENT: no such file or directory, open '.../share/legion/assets/tools/designer/engine/scripts/detector/detect-antipatterns-browser.js'
[]
exit=0
```

## Appendix D — Sources inspected

**Local repositories**

- `/Volumes/D/claude/legion` at `65f3cd7c19ae0de46bf0a443ee2d48634d7fb056` (clean); installed release `1.0.19`, source revision `1970e5d986845e13619631630bbcc0eee82acac3` (`legion-release.json`).
- `/Volumes/D/claude` (origin `git@github.com:bogusyogi/claude.git`):
  - `4d433ae85aeb1df0a2a45abd05a79079fef6df76` (2026-07-01) — pre-July design stack.
  - `514825ff6f2cbbb2cee3a11207bc869a82e422e6` (2026-07-04) — redesign introduced, old design skills retired.
  - `64217102d5...` (2026-07-12) — redesign renamed designer, impeccable folded into engine.
- Legion history: `3c0e93e699a218a89a5046bb80c03615ea10cb95` (2026-09-19, pre-Rust); `31fa7209` (2026-09-23, Rust port); `ebb349ae` (2026-09-25, JS deletion); `3d4033cc` (2026-12-04, L08 Designer to library); `0393e3e5` (2026-12-11, context/manual-edit restore); `234c1a5a` (2026-12-12, full library restore); `aa43a0ee` (2026-12-13, remaining Rust removal); `fb4ea055` (2026-12-19, one program/1.0.10); `192c7a03` (2026-12-21, release install); `65f3cd7c` (2026-12-22, current).

**GitHub sources (stars from GitHub API at about 22:18–22:19 IST on 2026-12-22; source files opened at the pinned commits below)**

- https://github.com/pbakaus/impeccable — main `e5dff61ece40654c2c8e7eb0b8149eab3c3b25f7`; package `4.13.20`, engine `0.1.55`; inspected `README.md`, `skill/SKILL.src.md`, `skill/reference/*`; historical pin tag `skill-v3.7.1` at `795e8ed5e5699b8072a89d34a60ecb1417f2215c`.
- https://github.com/nextlevelbuilder/ui-ux-pro-max-skill — commit `1752d28c14474ef8e2240e8732898e0fe8de7c71`; `skill.json`, `README.md`, `.claude/skills/ui-ux-pro-max/SKILL.md`, `src/ui-ux-pro-max/data/*.csv`, `src/ui-ux-pro-max/scripts/*`.
- https://github.com/anthropics/skills — commit `c82f95bc9d46711013adb11f692bcd915f559ce0`; `skills/frontend-design/SKILL.md` (71 lines), `LICENSE.txt`; also `skills/canvas-design/SKILL.md` and `skills/brand-guidelines/SKILL.md`.
- https://github.com/Nutlope/hallmark — commit `04977e15f3dfd6ee4b74c887dac3eb52665d6c92`; `README.md`, `skills/hallmark/SKILL.md`, `skills/hallmark/references/gates.md`, `skills/hallmark/scripts/*`, `eval/README.md`.
- https://github.com/Leonxlnx/taste-skill — commit `bada7b70eb0c0f0d59ebfeac5c3022d54646b0eb`; `README.md`, `skills/taste-skill/SKILL.md`, file listing and tool counts.
- https://github.com/emilkowalski/skills — commit `82d613b20ae1ef6e8c1951232d8f8edabf784f95`; `README.md`, `skills/emil-design-eng/SKILL.md`, `skills/review-animations/SKILL.md`, `skills/learn-taste/SKILL.md`, `skills/interrupt-ui/SKILL.md`.
- https://github.com/vercel-labs/agent-skills — commit `18e8440f8e9eebe072fe1617bf19af957e942a97`; `skills/web-design-guidelines/SKILL.md`, `skills/web-design-guidelines/references/command.md` (191 lines, 104 bullets).
- https://github.com/alchaincyf/huashu-design — metadata at retrieval: 32,696 stars, MIT, default branch `master`; upstream of the huashu material.
- https://github.com/obra/superpowers — metadata at retrieval: 342,225 stars, MIT; general skill framework, not a design specialist.

**Internal references also read**

- `docs/plans/2026-11-30-skill-system-recovery-plan.md` (Designer row, 226 loads, 31% refs, "easiest exit").
- `docs/plans/2026-11-30-grok-bots-recovery-upstream-plan.md` (impeccable 4.12 unknown lineage, review-frontend D6 decision, 1,151 `legion-skill://` links).
- `docs/provenance/retirements.md` lines 191–246 (audio drops, designer Rust/JS successor rows).
- `docs/legion-1.0/MIGRATION-LEDGER.csv` lines 754–755 (design-gate/open-for-review restoration rows).
- `docs/rightkit-inventory/legion-inventory.json` lines 18050 and 18248 (design gate/open-for-review capability; palette seed generator note).
- `contracts/C04-hook-protocol.md:244-252` (designer stop contract) and `docs/legion-1.0/ARCHITECTURE.md:531,552`.
