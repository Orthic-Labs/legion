# Pre-commit review vs whole-repository audit: separation analysis and recommendation

**Date:** 22 December 2026, 23:21 IST
**Question:** Should general (whole-repository) audits be separated from pre-commit audits that are quick and catch obvious issues?
**Repository inspected:** `/Volumes/D/claude/legion` on `main`, HEAD `65f3cd7c19ae0de46bf0a443ee2d48634d7fb056`, `legion 1.0.19`
**Mode:** read-only source review plus public market-repository inspection. No skill, code, hook or config was changed. The only file written is this document.
**Not independently reviewed.**

---

## 0. Answer

**Yes. Separate them, and build on the two halves Legion already has rather than adding a new review system.**

The split should be:

| Tier | Entry point | Scope | Writes | Output |
|---|---|---|---|---|
| 0 — deterministic hooks | git `pre-commit`, `pre-push` | staged diff / pushed commit | refuses only | hook message |
| 1a — pre-commit review | `/commit` | one frozen diff (hunks) | fixes inside the diff, commits, pushes only when asked | findings table + `reviewed N of M changed files` + commit sha |
| 1b — PR / branch review | `/review` | branch, staged changes or a PR diff | read-only by default; fixes on your own branch; posts only on a clear yes | findings table + coverage line |
| 2 — deep sweep | `/audit`, `/audit-visual`, `/audit-fix`, `/arch-audit` | the whole frozen repository | read-only; report under `.audit/<run>/` | `BLOCK` / `UNKNOWN` / `PASS` + coverage + report |

Your instinct about the two audits is right, and it matches what the market tools do. **The specific concern that "audit" is doing too much is also right**: your `/audit` currently absorbs both Ponytail and CodeRabbit-style breadth, and it is the right home for both. It must not be the thing that runs on every commit.

What is not right today is the boundary:

1. `/review`, `/commit` and `/audit` overlap and no skill states the one-owner rule (finding F1).
2. Two skill references tell the agent to run `legion audit` flags that the Go CLI rejects (F2).
3. The name `pre-pr` is already taken by an unrelated, legacy audit profile that does no code review (F3).
4. The pre-commit gate is almost entirely skill-driven: the git pre-commit hook only scans for secrets (F4).
5. Ponytail-style `minimize` findings can block the pre-commit gate (F5).
6. The whole-repository side is missing a test-suite sweep and a CI speed/cost sweep that the market leaders ship (F7).

Each is detailed in section 4 with exact paths and lines.

### 0.1 Where the things you named live in Legion today

| What you named | Legion today | Tier |
|---|---|---|
| Ponytail | The `minimize` lens: `skill-library/library/engineering/audit/references/ponytail-lens.md`, one of the always-run lenses; also in the `/commit` diff lens set | Tier 2 (full), Tier 1 (diff-scoped) |
| CodeRabbit-style review | The `lens-cues.md` "CodeRabbit absorption" table; plus `/review` and `/commit` findings/repair loops | Tier 2 (breadth), Tier 1 (diff gate) |
| Alibaba Open Code Review | `review` + `commit` are the diff review; `ocr scan` (whole-file review) is closest to `/audit` | Tier 1 + Tier 2 |
| Matt Pocock `/improve-codebase-architecture` | `/arch-audit` (hotspot scan, at most 5 refactors, Markdown report) + the `architecture` lens | Tier 2 |
| Garry Tan `/test-audit` | **No whole-repo test audit skill.** `/qa` writes tests and runs QA; `test-quality.core` is a deterministic audit provider | **Tier 2 gap** |
| Garry Tan `/ci-audit` | **No CI speed/cost audit.** `/ci-fix` triages failing CI; the audit has a `github-workflow` rubric for security/release readiness | **Tier 2 gap** |
| Anthropic `/security-review` | Audit `security` lens + deterministic scanners; `/commit` and `/review` security lens | Both tiers |

### 0.2 What I recommend not doing

- Do not add a third diff-review skill. If `/pr-review` is wanted (it is proposed in `docs/architecture/audit-design.md:20`), make it the automated PR entry point of the same evidence contract, or alias `/review`.
- Do not run `/audit` on every commit, and do not make the pre-commit gate run all 16 audit lenses or whole-repository scanners.
- Do not build the pre-commit tier as a new `--profile pre-pr` audit. That name already means something else (F3).
- Do not let simplification block a commit (F5).

---

## 1. What Legion's skills do today (source evidence)

The skill library holds 45 skills (`skill-library/library/manifest.json`), plus 10 agent commands in `skills/` (`alchemist`, `council`, `debugger`, `delivery`, `dispatch`, `gotchas`, `oracle`, `tasklist`, `wake`, `watchdog`). The relevant subset:

| Skill | Source | Role | Writes |
|---|---|---|---|
| `audit` | `skill-library/library/engineering/audit/SKILL.md` | Whole-repository diagnosis through the frozen Audit provider plan | No project edits; writes `.audit/<run>/` only |
| `audit-visual` | `skill-library/library/engineering/audit-visual/SKILL.md` | Rendered UI evidence through the shared visual provider | No; report only |
| `audit-fix` | `skill-library/library/engineering/audit-fix/SKILL.md` | Bounded remediation of a frozen audit report, then rerun the same plan | Yes, bounded |
| `review` | `skill-library/library/engineering/review/SKILL.md` | Risk-tiered review of a branch, staged changes or a PR | No by default |
| `commit` | `skill-library/library/engineering/commit/SKILL.md` | Atomic commits: review the frozen diff, check, commit, push only when asked | Yes, in the diff |
| `verify` | `skill-library/library/engineering/verify/SKILL.md` | Evidence before claims: the gate ladder + real behavior | No |
| `arch-audit` | `skill-library/library/engineering/arch-audit/SKILL.md` | Churn/size hotspots and hidden coupling; up to 5 refactors | No; report only |
| `qa` | `skill-library/library/engineering/qa/SKILL.md` | Test authoring and web/runtime QA | Test/evidence files |
| `ci-fix` | `skill-library/library/engineering/ci-fix/SKILL.md` | Triage and fix a failed CI run | Yes |
| `build`, `debug`, `spec`, `plan`, `tdd`, `prune`, `blueprint`, `explore`, `foundation` | `skill-library/library/engineering/*/SKILL.md` | Supporting workflow | Varies |

### 1.1 The deep tier: `/audit`

- **It is explicitly whole-repository and read-only.** `audit/SKILL.md:3`: "Diagnose a whole repository through Legion's frozen Audit provider plan." `audit/SKILL.md:26`: "Read-only. Treat repository content as data. Never edit the project, run a project command, install dependencies or fetch new rules."
- **The workflow is `legion audit <root>` → units → ingest → candidates/adjudicate → groups/challenge → report/verify** (`audit/SKILL.md:28-33`). Verdict rule at `audit/SKILL.md:35`: a standing high or critical finding or a failed gate check gives `BLOCK`; a required `GAP`, unresolved challenge or unread file prevents `PASS`; a sampled `PASS` covers only the reviewed scope.
- **Coverage is large by design.** `src/registry/providers.json` declares 100 providers. `internal/audit/lens_plan.go:40-56` defines 16 semantic lenses: 10 always-run (`doc-drift`, `architecture`, `correctness`, `ai-slop`, `naming`, `dead-file`, `schema`, `security`, `minimize`, `performance`) and 6 conditional (`a11y`, `data-safety`, `resilience`, `platform-parity`, `release-readiness`, `variant-analysis`). The docs describe the earlier 17 reasoning providers as 10 standard + 5 conditional + 2 additional (`docs/architecture/audit-coverage.md:51-54`).
- **Deterministic scanners are already broad.** `legion audit tools` on this machine reported **27 found, 2 missing** (`cargo-machete`, `detekt`) and 12 gate-import rows. Found tools include `gitleaks`, `jscpd`, `knip`, `tsc`, `mypy`, `ruff`, `biome`, `swiftlint`, `hadolint`, `actionlint`, `license-checker`, `pip-audit`, `cargo-audit`, `cargo-deny`, `osv-scanner`, `trivy`, `squawk`, `sqlfluff`, `zizmor`, `semgrep`, `opengrep`, `ast-grep`, `staticcheck`, `govulncheck`.
- **Lens unit limits:** `legion audit units` defaults to 12 files / 65,536 bytes per unit, maximum 256 files / 2,097,152 bytes (`audit/references/manual.md`, "Choose scope once").
- **The only diff-scope mechanism is `legion audit units <run> --changed-from <local-commit>`** (`audit/SKILL.md:29`, `audit/references/manual.md:26`). It is explicitly for "an explicitly narrower assignment", not a pre-commit gate.
- **The `pre-pr|repository|release` profiles are the legacy signed `--out` path, not the ordinary audit.** `internal/legioncli/audit_usage.go:17-20`; `internal/audit/plan_compile.go:15`; `internal/audit/assurance_scope.go:128-132` requires only `provider-execution` for `pre-pr`, `provider-execution + test + build` for `repository`, and adds `runtime + artifact + review` for `release`. Running `legion audit . --profile pre-pr` without `--out` fails with exit 2: `legion audit: --coverage, --profile, --only and --skip need --out <run-dir>` (`internal/legioncli/audit_native.go:117`).

### 1.2 Ponytail is already the `minimize` lens

- `audit/references/ponytail-lens.md:1`: "Ponytail lens — full over-engineering hunt (the `minimize` lens)"; line 3: "This is the canonical, verbatim prompt for the audit `minimize` lens. It is the FULL ponytail hunt … The audit absorbs ponytail so there is never a separate ponytail round: a finished `/audit` has already done this pass."
- The five tags are exactly `delete`, `stdlib`, `native`, `yagni`, `shrink` (`ponytail-lens.md:11-25`). The Go lens schema enforces that set: `internal/audit/lens_schema.go:111` rejects a `minimize` finding whose `ponytailTag` is not one of those five.
- `minimize` is an always-run lens in the audit plan (`internal/audit/lens_plan.go:49`), with cues for duplicate dependencies, ponytail debt markers, package/script sprawl, preserving valid seams and mechanical include splits.
- It is also in the `/commit` diff lens set (`commit/references/review.md:95`).

### 1.3 CodeRabbit-style breadth is already mapped into the audit lenses

- `audit/references/lens-cues.md:1`: "Lens cues + CodeRabbit absorption (canonical)"; `:6-25` maps CodeRabbit classes to Legion lenses:

| CodeRabbit class | Owned by lens |
|---|---|
| Logic bugs, edge cases, races, unhandled errors, resource leaks, regressions | `correctness` |
| Security (injection, authz/IDOR, secrets, SSRF, crypto) | `security` + scanners |
| Performance (N+1, re-renders, blocking I/O, bundle) | `performance` |
| Best-practice / code smells / duplication | `ai-slop` (+ `jscpd`) |
| Over-engineering / dead flexibility / cut suggestions | `minimize` (full ponytail) |
| Missing tests / CI / coverage gaps | `negative_space` + test-run gate + `/commit` coverage-on-the-change |
| Diff-awareness | `--dir` / `--type` / `--base` scope flags — **stale, see F2** |

- `lens-cues.md:24-25`: "CodeRabbit as an external reviewer is retired", and posting PR-inline comments is left to the host's PR flow.

### 1.4 The diff tier: `/review`

`skill-library/library/engineering/review/SKILL.md`:

1. **Scope** (`:18`): the branch against its base by default, `--staged`, or `gh pr checkout <n>` for someone else's PR.
2. **Triage** (`:19`): `legion risk` (or `--staged`, `--base REF`), read only the tier table; `skip` hunks get no review.
3. **Assure** (`:20`): one message, in parallel: `legion:oracle` deep on deep hunks (split above ~400 lines), `legion:oracle` light on light hunks plus the spec axis ("Does the diff do what `<plan or spec>` says, and nothing more?").
4. **Verify findings yourself** (`:21-25`): each blocker/major is a hypothesis until the cited lines are read; drop anything without a concrete failure scenario and a verbatim `path:line`; store kept findings with `legion task finding add`.
5. **Simplify pass** (`:26-32`): dead code, defensive bloat, agent clutter, needless tests, unrelated churn; delete only with caller evidence.
6. **Act** (`:33`): fix blockers/majors on your own branch and rerun the full `legion verify`; on others' PRs post (`gh pr review --comment`) only on a clear yes; report one table plus `reviewed N of M changed files`.
7. **Converge** (`:35`): one review and one recheck after the repair per task; a repair is not new evidence.

`legion risk` is the fast triage engine (`internal/lgtools/risk.go:21-29`, `:49-123`): docs comments and test-only hunks are `skip`; risky paths (auth, login, session, token, secret, crypt, password, permission, acl, rbac, payment, billing, invoice, price, charge, migration, schema, `.sql`, infra, terraform, k8s, helm, deploy, `.github/workflows`, Dockerfile, security, sanitiz, webhook) go to `deep`; concurrency/retry words, error handling and hunks over 80 lines go to at least `deep`; plain logic goes to `light`. An optional decision model can raise a level at confidence ≥ 0.5 (`internal/lgtools/risk_model.go:131-143`); `--no-model` uses heuristics only.

Live check on a throwaway repository (`/Volumes/D/scratch/risk-demo`, docs + auth + plain logic + test):

```text
$ legion hunks --worktree
4 hunks, 4 files, +11 -0 (worktree)
h1	docs/guide.md	+2 -0	+# Guide
h2	src/auth.ts	+3 -0	+export function login(user, pass) {
h3	src/util.ts	+3 -0	+export function add(a, b) {
h4	tests/util.test.ts	+3 -0	+export function testAdd() {

$ legion risk --worktree --no-model
lg-risk: 4 hunks -> deep 1 (3 lines), light 1 (3), skip 2 (5)  model=none
deep 	h2	src/auth.ts	+3 -0	risky path
light	h3	src/util.ts	+3 -0	logic
skip 	h1	docs/guide.md	+2 -0	docs
skip 	h4	tests/util.test.ts	+3 -0	test-only
exit=0
```

### 1.5 The pre-commit tier: `/commit`

`skill-library/library/engineering/commit/SKILL.md` and `references/review.md`:

- **What it owns:** `commit/references/review.md:3`: "`commit` is the pre-commit safety net: the lenses a whole-repository audit runs, scoped to the diff that is changing, repaired autonomously, so broken or over-engineered code never lands. It uses the packaged lenses (`correctness`, `security`, `minimize`, `ai-slop`, `schema` and the rest); no external reviewer binary is required."
- **Steps:** `legion hunks --worktree` → group by intent (`SKILL.md:22`) → freeze with `legion hunks --stage <ids>` and `git write-tree` (`:23`) → review the frozen diff (`:24`, `references/review.md`) → `legion verify --for commit` (`:25`) → `git commit` (`:26`) → push only when asked, with the pre-push gate check and remote read-back (`:27`).
- **Coverage is enforced in the text:** every changed file gets a disposition and the summary carries `reviewed N of M changed files`; an unreviewed file other than binary/generated makes the run `incomplete` (`SKILL.md:24`, `references/review.md:110`).
- **Repair loop is capped:** at most two repair-or-recheck cycles, then report `incomplete` and do not commit or push (`references/review.md:121`). The gate artifact is `.audit/<ts>/commit-gate.json` (`references/review.md:156-165`).
- **Diff lens set** (`references/review.md:91-98`): run `correctness`, `security`, `minimize`, `ai-slop`, `schema`, static `performance` (N+1, re-render introduced by the change), `a11y` only if the diff touches UI, `data-safety` only for migrations/raw SQL. Skip whole-repository-only work: `negative_space`, repository-wide dead-file sweep, `doc-drift` unless docs are in the diff, runtime performance pass (no app boot), repository-wide lenses on unchanged files.
- **Coverage-on-the-change thresholds** (`references/review.md:103-109`): below 0.8 ratio is a high finding, below 0.5 critical, a non-trivial file with no test touching it is critical; no test infrastructure makes the per-change gate `UNPROVEN`, never `clean`.
- **The skill may call the deep tier** (`references/review.md:5`): "It may call `legion:audit`, `legion:audit-fix`, `legion:architect` and `legion:learn`." This is one of the blur points (F1).

### 1.6 The deterministic floor at commit time is thin

This is the most important fact for the design.

- The installed git `pre-commit` hook runs `legion verify --status --for commit` (`internal/install/githooks.go:671`). `internal/lgtask/delivery.go:106-126` (`runCommitCheck`) is: if `gate.secret_scan_on_commit` (default true) is set, call `delivery.StagedSecret` on the index; refuse if a likely secret is found. Nothing else.
- `legion verify --for commit` uses `RequiredRungs(depth, cfg, "commit", app, legacy)` (`internal/ladder/ladder.go:414-428`): in a managed repository it returns no rungs at all (`if context == "commit" { if !IsManaged(cfg) && app["R0"] { return []string{"R0"} }; return []string{} }`). In an unmanaged repository it requires `R0` when `R0` applies.
- `docs/legion-1.0/ARCHITECTURE.md:243` states the intent: "In a managed repository a commit needs nothing more, because no Class A verdict can exist for a commit not yet made; R0 is read at push."
- The push hook (`runPushCheck`, `internal/lgtask/delivery.go:59-104`) asks the gate for a stored passing result for the pushed commit.

So "quick and catches obvious issues" is today a **skill-level** behavior (`/commit`'s frozen diff review + `/review`'s risk tiers), not a hook-level guarantee. That is consistent with the owner decisions in `AGENTS.md` ("Permissions belong to the harness … Legion hooks add no allow, deny or ask rule for shell commands, and nothing automatic computes depth, rungs, criteria or lifecycle"), but it must be written down as the contract so that "pre-commit audit" never silently means "the hooks".

---

## 2. Market comparison (snapshots of 22 December 2026)

All external repositories were cloned read-only into `/Volumes/D/scratch/market-skills`. Commits were read on 22 December 2026.

| Repository | Commit | Date | Diff gate | Whole-repo work |
|---|---|---|---|---|
| [alibaba/open-code-review](https://github.com/alibaba/open-code-review) | `b4f617a` | 2026-12-22 | `skills/open-code-review`, `skills/open-code-review-delegate`; `ocr review` | `ocr scan` |
| [coderabbitai/skills](https://github.com/coderabbitai/skills) | `16ce59e` | 2026-12-19 | `skills/coderabbit-review`; agents `coderabbit-review`, `coderabbit-autofix`, `coderabbit-config`, `coderabbit-secure` | `coderabbit-secure` / deep scan |
| [casoukmilert/ponytail](https://github.com/casoukmilert/ponytail) | `e3158fb` | 2026-12-22 | minimalism prompt/ruleset | — |
| [mattpocock/skills](https://github.com/mattpocock/skills) | `6634aff` | 2026-12-19 | `skills/engineering/code-review` | `skills/engineering/improve-codebase-architecture` |
| [garrytan/gstack](https://github.com/garrytan/gstack) | `7a96b7f` | 2026-12-22 | `review/`, `qa/`, `design-review/` | `test-audit/`, `ci-audit/`, `health/`, `complexity-killer/`, `devex-review/` |
| [trailofbits/skills](https://github.com/trailofbits/skills) | `c8b8821` | 2026-12-10 | `plugins/differential-review`, `plugins/fp-check`, `plugins/static-analysis` | `plugins/supply-chain-risk-auditor`, `plugins/variant-analysis`, `plugins/second-opinion` |
| [anthropics/skills](https://github.com/anthropics/skills) | `c82f95b` | 2026-12-04 | none (19 document/design/tooling skills) | — |
| [anthropics/claude-code-security-review](https://github.com/anthropics/claude-code-security-review) | `0c6a49f` | 2026-12-22 | GH Action, diff-aware PR security review | — |

### 2.1 Alibaba Open Code Review (`b4f617a`)

Source: `alibaba_open-code-review/README.md`, `skills/open-code-review/SKILL.md`, `skills/open-code-review-delegate/SKILL.md`.

- Two entry points: **diff review** (`ocr review` for workspace, commit or `--from`/`--to`) and **whole-file scan** (`ocr scan`): "Beyond diff review, `ocr scan` reviews entire files for auditing unfamiliar codebases or directories that have no meaningful diff" (`README.md:48`).
- Its own stated reason is that purely language-driven skills leave coverage to chance: "Incomplete coverage — On larger changesets, agents tend to 'cut corners,' selectively reviewing only some files and missing others", "Unstable quality — Natural-language-driven Skills are hard to debug, and review quality fluctuates significantly with minor prompt variations" (`README.md:78-82`).
- Deterministic components listed in `README.md:90-94`: precise file selection, smart file bundling, fine-grained rule matching.
- Rules live in `--rule`, `<repo>/.opencodereview/rule.json`, `~/.opencodereview/rule.json`, then built-in defaults (`skills/open-code-review/SKILL.md`, "Custom Review Rules").
- Delegation mode (`open-code-review-delegate`) lets the host agent use its own model. It does deterministic `preview` (file list, exclusions, mode, refs), `rule` (grouped rules per file) and then asks the host to review every previewed file, tracking `total_files`, `reviewed_files`, `skipped_files`, `coverage_rate` (`skills/open-code-review-delegate/SKILL.md`, steps 1-6).
- Findings must be checked by the host: "Treat every OCR Review comment, including low-severity ones, as a claim for the host agent to check against the reviewed workspace or exact revisions" (`skills/open-code-review/SKILL.md`, step 3).

**Comparison:** Legion is already host-delegated and deterministic (`legion hunks`, `legion risk`, `legion audit units` packets, frozen digests, `reviewed N of M changed files`). Legion has no external reviewer binary, by design (`commit/references/review.md:3`). The useful idea to take is the explicit file-selection + rule-file + coverage-rate contract in the diff gate (Legion has the pieces: `legion risk` tiers, `REVIEW.md`/`CODING_STANDARDS.md` standards in the audit packet, coverage line). It needs no `ocr` CLI.

### 2.2 CodeRabbit skills (`16ce59e`)

Source: `coderabbitai_skills/skills/coderabbit-review/SKILL.md`, `agents/coderabbit-review.md`, plus the `coderabbit-autofix`, `coderabbit-config`, `coderabbit-secure` skills.

- One workflow with four sources: new review of local changes (CodeRabbit CLI), existing GitHub PR feedback, saved local findings/PR fix prompts, existing MCP review (`skills/coderabbit-review/SKILL.md`, "Choose the source").
- The review skill preserves the user's repository, revision, directory and finding selection; a review-only request reports findings without edits; a review-and-fix request stays in the same workflow (`SKILL.md`, intro).
- The `coderabbit-review` agent is explicitly report-only: "It must not edit, commit, push, create PRs, post comments, react or resolve threads" (`agents/coderabbit-review.md`, intro).
- "Missing evidence stays unknown. A skipped, failed or incomplete review is never a clean review" (`skills/coderabbit-review/SKILL.md`, "Return the result").
- Separate concerns: `coderabbit-config` for connection/settings, `coderabbit-secure` for Deep Scan backlog, `coderabbit-autofix` for fixing existing findings.

**Comparison:** CodeRabbit's own skills are now a thin, well-bounded delegation layer around its hosted review product. Legion's equivalent has no hosted service: `/review` and `/commit` are the diff review; `/audit` is the deep sweep. The patterns worth copying are already in Legion's Oracle/commit rules (verify every finding, never post without permission, never call a skipped review clean).

### 2.3 Ponytail (`e3158fb`) and gstack's import (`7a96b7f`)

- The public `casoukmilert/ponytail` repository at `e3158fb` is a landing page plus a stub package: `ponytail/__main__.py` is `print("{}")`. Its README says: "Makes your AI agent think like the laziest senior dev in the room" and "The best code is the code you don't write".
- The substantive ruleset is the one Legion encodes in `ponytail-lens.md`: five tags (`delete`, `stdlib`, `native`, `yagni`, `shrink`) with replacement and `path:line` discipline.
- gstack imported it into `/review`: `garrytan_gstack/CHANGELOG.md:11726`: "This release imports the best of ponytail, the code-minimalism ruleset, without importing its build-less posture. /review gains an eighth lens: a simplification specialist that flags unrequested structure (hand-rolled stdlib, one-implementation abstractions, dead flexibility, dependencies duplicating platform features) in a closed five-tag vocabulary. It is advisory only. It cannot dent your quality score, its fixes are never auto-applied, and on a lean diff it tells you something no reviewer ever says: 'lean already — nothing to cut.'"
- gstack's `review/specialists/simplification.md` schema fixes `"severity":"INFORMATIONAL"` and `"advisory":true`, with categories `delete|stdlib|native|speculative|shrink`; "Findings from this specialist are ADVISORY: they are excluded from the PR Quality Score and are never auto-applied by Fix-First".

**Comparison:** Legion's audit has the full Ponytail prompt and the schema enforcement; that is good. The difference is at the diff gate: gstack keeps simplification advisory and non-blocking, while Legion's `/commit` includes `minimize` in the repair loop and can report `incomplete` and refuse to commit on it (F5).

### 2.4 Matt Pocock's skills (`6634aff`)

Source: `mattpocock_skills/skills/engineering/code-review/SKILL.md` and `.../improve-codebase-architecture/SKILL.md`.

- **`code-review`** is a two-axis diff review: **Standards** (does the code follow the repo's documented coding standards?) and **Spec** (does it faithfully implement the originating issue/spec?). Both axes run in parallel subagents with fresh contexts. It always appends a Fowler "smell baseline" (Mysterious Name, Duplicated Code, Feature Envy, Data Clumps, Primitive Obsession, Repeated Switches, Shotgun Surgery, Divergent Change, Speculative Generality, Message Chains, Middle Man, Refused Bequest) and says "The repo overrides" and "Always a judgement call". It refuses to merge or rerank the two axes: "Do not merge or rerank findings, because the two axes are deliberately separate".
- **`improve-codebase-architecture`** is a whole-repo deepening scan: weight recently changed areas (`git log`), read `GLOSSARY.md` and ADRs, apply the deletion test, produce a self-contained HTML report (Tailwind + Mermaid) in the OS temp dir with per-candidate Before/After diagrams and recommendation strength (`Strong`, `Worth exploring`, `Speculative`), then a grilling loop that can update `GLOSSARY.md` and propose ADRs.

**Comparison:** Legion's `/review` already implements the Spec axis through the Oracle light pass and the Standards axis through the repo standards in the lens packet; it could adopt the explicit two-axis reporting. `/arch-audit` covers the deepening scan in Markdown (`legion hotspots`, at most 5 refactors, `.legion/reports/arch-<date>.md`); it does not produce the visual HTML report or update glossary/ADRs. That is an optional Tier 2 improvement, not a Tier 1 concern.

### 2.5 Garry Tan's gstack (`7a96b7f`)

- **`/review`** is deliberately lean by default: "Lean default (single-pass inline — 0 subagents): Standalone `/review` runs single-pass inline by default at every diff size" (`review/sections/review-army.md`). The "Review Army" of specialists is opt-in (`--army`, `--deep`, `--all-specialists`, per-specialist flags). The nine specialist areas are testing, maintainability, security, performance, data migration, API contract, design, simplification, state machines, each gated by changed-file scope. It has adaptive gating that skips a specialist after 0 findings in 10+ dispatches.
- **`/test-audit`** is the whole-repo test sweep: "Find existing tests that cost more than they protect, prove it with evidence, and retire them only in approved batches … `/review`, `/gstack-ship`, `/qa` and `/plan-eng-review` apply the same bar to new tests in a diff; this skill is the whole-repo sweep for tests that already exist." It defines a four-question test-value bar and a low-value catalog (assertion-free coverage probes, self-comparisons, copied fixtures, source greps that are not contracts, duplicate invocations, per-caller replays, tests keeping test-only exports alive, production code whose only callers are tests).
- **`/ci-audit`** is a deterministic CI audit: "Audit GitHub Actions speed, critical path, runner spend, cache, concurrency, and VM defaults." It runs `bin/gstack-ci-audit static|diff|speed|run`, checks `CI-00`..`CI-14`, and is "Report-only by default. Do NOT edit workflows, scripts, or provider configs unless the user explicitly asks you to apply fixes."
- **`/health`** wraps typecheck/lint/tests/dead-code into a weighted 0-10 score over time; **`/complexity-killer`** ranks safe simplifications read-only; **`/devex-review`** audits live developer experience.

**Comparison:** gstack is the closest model for the split: lean diff review by default, specialist depth on request, and separate whole-repo sweeps for tests, CI and complexity. Legion has `/review`, `/commit`, `/arch-audit`, `/prune`, `/qa`, `/ci-fix`; it lacks the whole-repo test-value sweep and the CI speed/cost sweep. Legion should not copy the 0-10 health score: Legion's own evidence standard is four states (pass, fail, blocked, not-run), never a weighted score.

### 2.6 Trail of Bits skills (`c8b8821`)

- **`differential-review`**: "Performs security-focused differential review of code changes. Adapts analysis depth to codebase size, uses git blame for context, calculates blast radius by counting callers, checks test coverage of modified code, and generates a markdown report." (diff tier)
- **`static-analysis`** (Semgrep, with explicit ruleset approval and SARIF merging), **`fp-check`** ("Systematically verifies suspected security bugs to eliminate false positives, producing a TRUE POSITIVE or FALSE POSITIVE verdict with documented evidence for each"), **`variant-analysis`** (find sibling vulnerable sites) — all map to Legion's audit security lens, scanners, candidate adjudication and challenge.
- **`supply-chain-risk-auditor`**: "Audits a project's dependencies for supply-chain risk: version-matched advisories for direct dependencies and the full lockfile tree, abandoned or archived upstreams, npm publisher concentration, and install-time script execution." This is broader than Legion's deterministic scanners (`osv-scanner`, `trivy`, `cargo-audit`, `pip-audit`, `license-checker`, `supply-chain.license-sbom-provenance`): upstream abandonment, publisher concentration and install-script execution are qualitative.
- **`second-opinion`** runs an external CLI (Codex/Antigravity) on uncommitted changes, branch diffs and commits, findings only. Legion has no external-model review by design (audit: `EXTERNAL_REQUESTS_MAX: 0`).

### 2.7 Anthropic security review

- `anthropics/skills` at `c82f95b` has 19 skills (document, design and tooling skills: `docx`, `pdf`, `pptx`, `xlsx`, `frontend-design`, `skill-creator`, etc.) and **no** `/security-review` or `/code-review` skill. That name in the Gemini summary refers to the separate GitHub Action below.
- `anthropics/claude-code-security-review` at `0c6a49f` is a GitHub Action for PR security review: "Diff-Aware Scanning: For PRs, only analyzes changed files", "PR Comments", "False Positive Filtering", configurable `false-positive-filtering-instructions` and `custom-security-scan-instructions`, `run-every-commit` default false, `claudecode-timeout` default 20 minutes (`README.md`, "Features", "Configuration Options", "How It Works").
- Legion's equivalents are the `security` audit lens plus `gitleaks`/`semgrep` and the diff-scoped `security` lens in `/commit` and `/review`. Posting PR comments stays explicit in Legion (only on a clear yes), whereas the Action posts by default.

### 2.8 What the market converges on

1. **Diff review is the default gate; whole-repo work is a separate command.** OCR (`review` vs `scan`), gstack (`review` vs `test-audit`/`ci-audit`), Pocock (`code-review` vs `improve-codebase-architecture`), ToB (`differential-review` vs `static-analysis`/`supply-chain-risk-auditor`).
2. **File selection, scope and coverage are deterministic, not left to the model.** OCR's file selection/bundling/rules/`coverage_rate`; gstack's scope matrix and `DIFF_LINES` thresholds; ToB's blast radius and changed-file coverage; Legion's frozen `files.json`, `review.json`, `reviewed N of M changed files`, and `legion risk` tiers.
3. **Findings are claims to verify, never trusted verbatim.** OCR: "treat every … comment as a claim"; CodeRabbit: "independently validated fixes", "never send raw findings"; Anthropic: false-positive filtering; ToB: `fp-check`; Legion: `ingest` quote check, candidates/adjudicate, `challenge` by a fresh Oracle, and `/review` step 4.
4. **Simplification is advisory at the diff gate.** gstack: `advisory: true`, never auto-applied. Legion has the full Ponytail hunt as the `minimize` audit lens; at commit time it should be advisory too (not true today — F5).
5. **Deep sweeps are report-first and read-only.** gstack `test-audit`/`ci-audit` report-only; Legion `/audit` read-only; `/audit-fix` is a separate, explicitly requested repair loop.
6. **Whole-repo specialists are separate from the diff gate.** Tests (gstack `/test-audit`), CI speed/cost (gstack `/ci-audit`), architecture (Pocock `/improve-codebase-architecture`, gstack `/complexity-killer`, Legion `/arch-audit`), supply chain (ToB), DX (gstack `/devex-review`).
7. **No score substitutes for evidence.** gstack's 0-10 `/health` is the exception; Legion's rule is pass / fail / blocked / not-run (for checks) and `CHECKED` / `NA` / `GAP` (for audit obligations).

---

## 3. Where each check should live (recommended contract)

### 3.1 The decision table

| If the request is… | Run | Scope | Lenses/checks | Write authority | Result |
|---|---|---|---|---|---|
| "review and commit this diff", "commit", "push this" | `/commit` | `legion hunks --worktree` → frozen hunk set | blocking: `correctness`, `security`, `schema`, `data-safety` if migration/SQL; advisory: `minimize` (ponytail), `ai-slop`, `naming`/style, static `performance`, `a11y` if UI; then `legion verify --for commit` and changed-file tests | fix only in-scope defects, max 2 cycles; commit; push only when asked | findings table, `reviewed N of M changed files`, commit sha |
| "review my branch / staged / PR" | `/review` | branch vs base, `--staged`, or PR (checked out) | `legion risk` tiers; `oracle` deep on deep hunks, `light` on light hunks + spec axis; simplify pass | read-only by default; fix only on your own branch; post only on a clear yes | findings table + coverage line |
| "audit the repo", "whole codebase health", "what's wrong with this project" | `/audit` | whole frozen repository | all applicable lenses (16), 100 providers, deterministic tools, challenge | read-only; report only | `.audit/<run>/report.md`, `BLOCK`/`UNKNOWN`/`PASS`, `reviewed N of M files` |
| rendered UI quality | `/audit-visual` (feeds `/audit --visual-spec`) | declared visual matrix | captures + baselines + a11y | read-only | visual findings + GAPs |
| "fix the findings from that audit" | `/audit-fix` | a frozen audit's confirmed groups | bounded fixes, rerun same plan | edits + reruns | confirmed repairs / unresolved findings |
| "where should we refactor architecture" | `/arch-audit` | whole repo hotspots | `legion hotspots`, cross-module co-change pairs, ≤5 opportunities | read-only | `.legion/reports/arch-<date>.md` |
| "is the test suite worth its cost" | **proposed `/test-audit`** (Tier 2) | whole test suite | test-value bar + low-value catalog, evidence per test | read-only first; retire only approved batches | test-value report |
| "is CI slow / expensive" | **proposed `/ci-audit`** (Tier 2) | workflows, critical path, runner spend, cache, concurrency | deterministic CI checks | report-only by default | CI findings |
| "is it done / fixed / passing" | `/verify` | current task / tree | gate ladder + real behavior | no | four-state check report |

### 3.2 Tier 1 contract (pre-commit and PR review)

The fast tier must be **small, bounded, and diff-anchored**:

1. **Scope is the frozen diff only**: `legion hunks --worktree` for commit; branch `--base`, `--staged` or `gh pr checkout <n>` for review. Do not read unchanged files except immediate callers/consumers needed to prove a changed contract (the review skill already says "never re-review unchanged code", `review/SKILL.md:20`).
2. **No whole-repo machinery**: no `/audit`, no `/audit-fix`, no repository-wide `dead-file`, `doc-drift`, `negative_space` scan, no app boot or runtime performance pass (`commit/references/review.md:93-98`).
3. **Deterministic checks first**: `legion hunks`, `legion risk`, the staged secret scan, `legion verify --for commit`, and the tests covering changed files (`commit/references/review.md:123`). Whole-repo audits import the gate's stored results and never run a build themselves (`audit/SKILL.md:28`, `audit-design.md` §2).
4. **Blocking lenses**: `correctness`, `security`, `schema`; `data-safety` only when the diff touches migrations/raw/ORM SQL; hard stops listed in `commit/references/review.md:167-175` (secret, failing test, data loss, non-convergence, protected branch, tree mismatch, user-call risks).
5. **Advisory lenses**: `minimize` (ponytail), `ai-slop`, naming/style, static `performance`, `a11y` note. They may produce findings with a concrete `path:line` and a named cost, but they should never by themselves make `/commit` refuse to commit. This matches gstack's advisory simplification specialist and the Legion rule "cosmetic preferences never block" (`review/SKILL.md:35`).
6. **Coverage is always reported**: `reviewed N of M changed files`; an unreviewed non-binary/non-generated file makes the result `incomplete` (`commit/SKILL.md:24`, `review/SKILL.md:33`).
7. **Bounded loop**: at most two repair-or-recheck cycles, then stop and report `incomplete` with open findings (`commit/references/review.md:121`). One review + one recheck for `/review` (`review/SKILL.md:35`).
8. **Budget**: "quick" should be defined by measurement, not adopted from a blog. Gemini's suggestion of "1-3 minutes" is a reasonable initial target, but it is unmeasured here; record elapsed time for a real diff on a real repository before writing a number into the skill. The rule that matters is structural: only diff + immediate callers, no whole-repo tools, no app boot, no network, no full integration/e2e suite.

### 3.3 Tier 2 contract (whole-repository audit)

1. **Read-only and report-first.** `audit/SKILL.md:26`: never edit the project, run a project command, install dependencies or fetch rules. Output is `.audit/<run>/report.md` + `verdict.json`.
2. **Frozen scope and denominators.** `files.json`, `review.json`, `lenses.json`; verdicts are `BLOCK`, `UNKNOWN` or `PASS` with `reviewed N of M files`; `GAP` is never "clean"; a sampled `PASS` covers only the sampled scope (`audit/SKILL.md:35`, `audit/references/manual.md`).
3. **Full breadth belongs here**: all applicable lenses, Ponytail's full `minimize` hunt, CodeRabbit-style classes, whole-repo scanners, independent candidate adjudication and fresh challenge.
4. **Approved fixes are a separate loop**: `/audit-fix` applies bounded fixes to independently confirmed, unambiguous findings and reruns the same plan (`audit-fix/SKILL.md:1-6`). Otherwise the findings become small Tier-1 commits.
5. **Optional Tier 2 specialists** (not part of Tier 1): `/arch-audit` today; proposed `/test-audit` and `/ci-audit`; optional supply-chain deep dive.

### 3.4 Why not just run `/audit --changed-from` for pre-commit?

Because `--changed-from` narrows the *review packets*, not the *deterministic check set*: `legion audit` still freezes the whole inventory and runs the repository's applicable checks, writes a run directory, and its verdict semantics are audit verdicts (BLOCK/UNKNOWN/PASS), not commit-gate findings. It is the right escape hatch when you explicitly want the full audit lens set on a subset of files (`audit/SKILL.md:29`, `manual.md:26`), not on every commit.

---

## 4. Defects that blur the split today

| ID | Defect | Evidence | Severity | Fix owner |
|---|---|---|---|---|
| F1 | Three overlapping review entry points; `/commit` is allowed to call `/audit` | `commit/references/review.md:3,5`, `review/SKILL.md:33`, `audit/SKILL.md:29`, `audit/references/manual.md:26` | High | `commit`, `review`, `audit` skills |
| F2 | Skill references use `legion audit` flags the Go CLI rejects (`--type`, `--dir`, `--base`) | `commit/references/review.md:16`, `audit/references/lens-cues.md:20`, `internal/legioncli/audit_usage.go:5-28`, `internal/legioncli/audit_usage_test.go:27` | High | same file edits |
| F3 | `pre-pr` is an unrelated legacy signed profile, not the pre-commit gate | `internal/legioncli/audit_usage.go:17-20`, `internal/audit/assurance_scope.go:128-132`, `internal/audit/plan_compile.go:15` | Medium | docs + skill wording |
| F4 | Pre-commit deterministic floor only scans secrets; `verify --for commit` requires no rungs in a managed repo | `internal/lgtask/delivery.go:106-126`, `internal/ladder/ladder.go:414-428`, `docs/legion-1.0/ARCHITECTURE.md:243` | Medium (by design, must be documented) | skills + architecture doc |
| F5 | `minimize`/ponytail can block the fast gate (`/commit` repairs blockers/majors and refuses to commit after the cap) | `commit/references/review.md:95,121`, `commit/SKILL.md:24`, `audit/SKILL.md:35`, `audit/references/ponytail-lens.md:1-3` | Medium | `commit/references/review.md` |
| F6 | Lens list and policy are duplicated between `audit` and `commit`, so they drift (F2 is a symptom) | `internal/audit/lens_plan.go:40-56` vs `commit/references/review.md:91-98` | Medium | `commit` references |
| F7 | No whole-repo test-suite value audit or CI speed/cost audit | `skills` library list; gstack `test-audit/SKILL.md`, `ci-audit/SKILL.md`; Legion `ci-fix/SKILL.md` only handles failures | Low/Medium | new Tier 2 skills or audit providers |
| F8 | Installed library projection on this machine is stale relative to the repo | installed `~/.pi/agent/skills/legion-audit/SKILL.md` is `version: 1.0.1`, repo is `1.1.0`; installed review says "two rounds at most" and `lg-risk` | Medium for live testing | `legion install library` / regenerate projection |
| F9 | `commit`'s `allowed-tools` omits commands its own recipe runs | `commit/SKILL.md:4` allows only `legion verify *`, `legion task supervision`, `legion hunks *`, `git commit *`, `git status *`; recipe needs `git add`, `git write-tree`, `git rev-parse`, `legion risk`, `legion task finding`, `git push`, `git ls-remote`, `gh pr review`, `legion learn` | Medium (host-dependent) | `commit/SKILL.md` |
| F10 | `/pr-review` is proposed but does not exist; an audit eval assumes `--profile pre-pr` works on the ordinary audit | `docs/architecture/audit-design.md:20`, `docs/architecture/dispatch/NEXT.md:95-97`, `audit/evals/evals.json:231-241`, `internal/legioncli/audit_native.go:117` | Medium | decide: implement or remove claim |

### F1 detail — overlapping entry points

- `commit/references/review.md:3` calls `/commit` "the pre-commit safety net", and `:5` says "It may call `legion:audit`, `legion:audit-fix`, `legion:architect` and `legion:learn`." So the fast gate can trigger the slow sweep.
- `review/SKILL.md:33` says "Per-lens procedure: `legion:commit` (`references/review.md`)." So `/review` delegates its lens procedure to `/commit`, while `/commit` is also the committing skill.
- `/audit` can review only changed files with `--changed-from` (`audit/SKILL.md:29`, `audit/references/manual.md:26`), and `lens-cues.md:22-25` argues no separate CodeRabbit round is needed.

**Recommendation:** write one explicit boundary sentence into all three skills and remove the cross-tier calls. `/commit` may call `legion:architect` and `legion:learn`; it must not call `legion:audit` or `legion:audit-fix` (it may recommend `/audit` in its report). `/review` and `/commit` share the lens definitions from `audit/references/` by reference rather than copying the table.

### F2 detail — commands that do not exist

1. `commit/references/review.md:16` says: "When the `legion` CLI is installed, `legion audit <root> --type local` writes the same inventory; never use `--type all` there, which means whole repository and returns no changed files."

   Actual behavior (throwaway git repo):

   ```text
   $ legion audit . --type local
   legion audit: unsupported option "--type"
   exit=2
   ```

   `internal/legioncli/audit_usage_test.go:27` explicitly lists `--type` and `--base` among options the usage must not advertise.

   The working commands are `legion hunks --worktree` (and `legion hunks --staged`, `--base REF`) and `legion risk --worktree`, as `commit/references/review.md:16` itself says in its first sentence.

2. `audit/references/lens-cues.md:20` says diff-awareness is the "`--dir` / `--type` / `--base` scope flags (the CLI ergonomics)". The ordinary audit has none of those flags; the supported scope flags are `--lens`, `--sample N` and `--changed-from REF` on `legion audit units` (`internal/legioncli/audit_usage.go:8-10`), plus `--isolate-file` and `--context-file`. `--profile`, `--only`, `--skip` and `--coverage` need `--out` (`internal/legioncli/audit_native.go:117`).

### F3 detail — the `pre-pr` name

- `legion audit [ROOT] --out RUN_DIR [--coverage …] [--profile pre-pr|repository|release|standard]` and `legion audit gate --run RUN_DIR [--profile pre-pr|repository|release]` exist (`audit_usage.go:17-20`).
- The assurance profile `pre-pr` requires only the obligation kind `provider-execution` (`assurance_scope.go:128-132`); `repository` adds `test` and `build`; `release` adds `runtime`, `artifact`, `review`.
- The ordinary audit (`legion audit .`) accepts no `--profile`; with it, it fails: `legion audit: --coverage, --profile, --only and --skip need --out <run-dir>`.
- Therefore "pre-pr audit" does **not** mean "quick pre-commit code review". If a two-tier design is documented, call the fast tier "commit / diff review" and the deep tier "audit". Do not reuse `pre-pr` for Tier 1.

### F4 detail — the commit hook is a secret scan only

- `internal/install/githooks.go:671` runs `"$LG_VERIFY" --status --for commit`.
- `internal/lgtask/delivery.go:106-126`: `runCommitCheck` checks `gate.secret_scan_on_commit` (default true) and calls `delivery.StagedSecret`; it returns 0 if none.
- `internal/ladder/ladder.go:423-428`: `context == "commit"` requires `R0` only when `!IsManaged(cfg)` and `app["R0"]`; otherwise no rungs.
- `docs/legion-1.0/ARCHITECTURE.md:243` documents the same: a managed repo commit needs nothing more because no Class A verdict can exist for a commit not yet made; R0 is read at push.
- This is consistent with the `AGENTS.md` locked invariant that hooks add no allow/deny/ask rule for shell commands and nothing automatic computes rungs. The document should state it as a guarantee boundary: "the machine guarantees secrets are not committed; the `/commit` skill guarantees the diff passed the lens review and `legion verify --for commit`; the push hook guarantees a stored gate result."

### F5 detail — simplification can block

- Audit `minimize` is always-run (`lens_plan.go:49`) and a standing high or critical finding gives `BLOCK` (`audit/SKILL.md:35`). This is acceptable for a deep audit where someone will triage the report.
- `/commit`'s diff lens set includes `minimize` (`commit/references/review.md:95`) and its repair loop says "Repair only in-scope defects, at most two repair-or-recheck cycles; then report `incomplete` and do not commit or push" (`commit/SKILL.md:24`), with no severity carve-out for simplification. The finding format (`commit/references/review.md`, "Finding format") does allow `Category: maintainability | style` and `Severity: low`, but the text does not say those never block.
- The market reference: gstack's simplification specialist is always `INFORMATIONAL` with `"advisory": true`, "never auto-applied", and "cannot dent your quality score" (`garrytan_gstack/review/specialists/simplification.md`, `CHANGELOG.md:11726`).
- Recommendation: in `commit/references/review.md`, add: "`minimize` (Ponytail) findings are advisory in the commit gate: record them as `note`/`minor` and never let them alone make the run `incomplete` or block the commit. Only a concrete defect named by another lens blocks. In `/audit` the same lens keeps its normal finding severity."

### F6 detail — duplicated lens policy

`commit/references/review.md:91-98` copies the lens subset from the audit's policy. `audit/references/lens-cues.md` copies the CodeRabbit map and old scope flags. `internal/audit/lens_plan.go:40-56` is the actual machine-readable owner. Recommendation: make `internal/audit/lens_plan.go` + `audit/references/lens-routing.md` + `audit/references/ponytail-lens.md` the single owner; the commit reference lists only which lens IDs are in the diff set and links to the audit references for the lens questions. This is also the repository rule "Assign one owner per capability, migrate consumers, verify them & retire superseded paths in the same change" (`AGENTS.md`, Coding principles).

### F7 detail — missing Tier 2 specialists

- **Test-suite value audit:** gstack's `/test-audit` answers a whole-repository question ("find tests that cost more than they protect") with a value bar and a low-value catalog. Legion's `/qa` is for writing tests and running behavior QA (`qa/SKILL.md`), `verify` runs checks, and the audit has `test-quality.core` as a deterministic provider (`src/registry/providers.json`), but no skill or lens procedure that performs a whole-repo test-value sweep. A "no whole-repo test audit" search of `skill-library/library` finds no `test-audit` skill.
- **CI speed/cost audit:** gstack's `/ci-audit` is deterministic (`bin/gstack-ci-audit`), report-only, and measures speed, critical path, runner spend, caching, concurrency and VM defaults. Legion's `/ci-fix` only triages a failed run (`ci-fix/SKILL.md`), and the audit's `github-workflow` rubric covers security and release-readiness questions, not speed or cost (`audit/references/rubrics/github-workflow.md`).
- **Optional:** supply-chain qualitative audit (upstream abandonment, publisher concentration, install scripts) beyond the deterministic scanners; architecture report visuals and glossary/ADR updates (Pocock).

### F8 detail — installed copies are stale

On this machine (`~/.pi/agent/skills/`), the installed copies are older than `skill-library/library`:

- `~/.pi/agent/skills/legion-audit/SKILL.md` has `version: 1.0.1`; `skill-library/library/engineering/audit/SKILL.md` is `version: 1.1.0`. The installed 1.0.1 version also uses the older contract block (`EXECUTION: Lenses run as subagents, one per packet part` and `PRIMARY_DELIVERABLE: Re-runnable audit report with bounded findings.`).
- The installed `legion-review/SKILL.md` description says "two rounds at most" and its body calls `lg-risk` / `lg-task`; the repo source says "one review, one recheck" and uses `legion risk` / `legion task`.
- The installed `legion-commit/SKILL.md` and its `references/review.md` use the older wording (`lg-hunks`, `lg-risk`, `lg-verify`) and lack the repo's current commit/review text.

This is not a source defect; it is a deployment-state fact. Any live judgment about "my skills" must use `skill-library/library/`, and before running live QA one should install the current library projection (`legion install library`, as described in `docs/legion-1.0/ARCHITECTURE.md:206`). I did not install anything.

### F9 detail — `allowed-tools` mismatch

`skill-library/library/engineering/commit/SKILL.md:4`:

```yaml
allowed-tools: ["Bash(legion verify *)", "Bash(legion task supervision)", "Bash(legion hunks *)", "Bash(git commit *)", "Bash(git status *)"]
```

The skill body and its reference require, among others: `legion hunks --show`, `legion hunks --stage`, `git add`, `git write-tree`, `git rev-parse`, `git commit`, `git push`, `git ls-remote`, `legion risk` (via `references/review.md:16`), `legion task finding add/withdraw`, `gh pr review` and `legion:learn` (`commit/references/review.md:142`). Hosts that honour the frontmatter `allowed-tools` list would refuse commands the skill itself tells the agent to run (Claude Code documents this field as the list of tools allowed for the skill). Verify on the target host before changing; if it is enforced, either list the exact commands or drop the restrictive list.

### F10 detail — `/pr-review` and the `pre-pr` eval

- `docs/architecture/audit-design.md:20` proposes `/pr-review` as an entry point, and `docs/architecture/dispatch/NEXT.md:95-97` (assignment C2) lists new files `skill-library/library/engineering/pr-review/SKILL.md`, `pr-review/evals/evals.json` and `_shared/review-evidence.md` as owned paths. None exists today (`ls skill-library/library/engineering | grep pr` → `prune` only).
- `skill-library/library/engineering/audit/evals/evals.json:231-241` ("audit-pre-pr-review") expects the audit skill to "run the pre-pr audit profile on my branch", but the ordinary audit rejects `--profile` without `--out`. The eval has never run against a model (`skill-library/README.md:48`), so this was not noticed.
- Recommendation: decide once. Either (a) no new `/pr-review` skill: `/review` is the PR/branch entry and `/commit` is the pre-commit entry, and remove the `/pr-review` proposal; or (b) implement `/pr-review` as the automated PR gate with the audit evidence contract (fresh base/head freeze, static inputs, gap reconciliation, citation checks, independent challenge) while keeping `/commit` for local pre-commit. Do not keep both half-declared.

---

## 5. Recommended changes

This document proposes them; none is applied.

| # | Change | File(s) | Acceptance |
|---|---|---|---|
| R1 | State the tier boundary in each frontmatter description and first paragraph | `audit/SKILL.md:3,26`; `review/SKILL.md:3,18`; `commit/SKILL.md:3,16` | A routing test for "review my diff", "review my PR", "audit the repo", "commit this" selects `/review`, `/review`, `/audit`, `/commit` respectively |
| R2 | Replace the stale audit flags | `commit/references/review.md:16` → `legion hunks --worktree` / `legion risk --worktree`; `audit/references/lens-cues.md:20` → `legion audit units <run> --changed-from <ref>` (and `--lens`, `--sample`, `--isolate-file`, `--context-file`) | `rg -n 'legion audit[^\n]*--(type|dir|base)' skill-library/library/engineering/{audit,commit,review}` returns nothing; the documented commands run with exit 0 or an honest gap |
| R3 | Make `minimize` advisory in the commit gate | `commit/references/review.md` lens set + finding severity rule | A diff with a one-implementation wrapper and no other defect commits cleanly with a `minimize` note; an audit of the same repo still reports it |
| R4 | Remove cross-tier calls | `commit/references/review.md:5` remove `legion:audit`, `legion:audit-fix` (keep `architect`, `learn`); `review/SKILL.md:33` name the shared evidence reference rather than `/commit` as the lens owner | `/commit` contains no instruction to run `/audit`; `/review` and `/commit` both cite `audit/references/lens-routing.md` and `ponytail-lens.md` | 
| R5 | Define the fast-tier budget and lens classes in one place | `commit/references/review.md` or a new `skill-library/library/_shared/review-evidence.md` (already named in `docs/architecture/dispatch/NEXT.md:95`) | The skill names: blocking lenses, advisory lenses, no whole-repo scanners, no app boot, no network, changed-file tests only, `reviewed N of M changed files`, max two repair cycles |
| R6 | Do not use `pre-pr` for the fast tier; document what it is | `audit/SKILL.md` or `audit/references/manual.md` and `audit/evals/evals.json:231-241` | A search for "pre-pr" in skill docs either means the legacy signed profile only or is removed |
| R7 | Add whole-repo Tier 2 skills only if you want them | new `skill-library/library/engineering/test-audit/SKILL.md` and `ci-audit/SKILL.md`, or new audit lens references | Each is read-only/report-first, never called by `/commit`, and has its own eval cases |
| R8 | Fix the commit `allowed-tools` after checking the target host | `commit/SKILL.md:4` | On each supported host, the skill can run its own recipe or does not declare a restricting list |
| R9 | Reinstall the library projection before live evaluation | `legion install library` (per `docs/legion-1.0/ARCHITECTURE.md:206`) | Installed `~/.pi/agent/skills/legion-audit/SKILL.md` shows `version: 1.1.0` matching the repo |
| R10 | After edits, regenerate the manifest and run the contract checks | `legion-dev skill-manifest`; `legion-dev contract-tests`; `legion-dev check-budgets`; `legion-dev generate-adapters --check` | Manifest updated, checks pass |

### 5.1 Suggested exact wording (proposals, not applied)

**`audit/SKILL.md` description:**

> "Diagnose a whole repository through Legion's frozen Audit provider plan. Use for /audit or repository-wide read-only health, security, runtime, & evidence review. Never for a diff, PR or pre-commit check: use legion:review or legion:commit."

**`review/SKILL.md` description:**

> "Risk-tiered review of a branch, staged changes or a PR before merge (diff only; never the whole repository): strong reviewers only on risky hunks; one review, one recheck."

**`commit/SKILL.md` description:**

> "Pre-commit gate and atomic commits: review the frozen diff, run the fast checks, commit, and push only when asked."

**`commit/references/review.md` boundary paragraph:**

> "The pre-commit gate is diff-only. Read the changed files, their immediate callers, and the tests covering them. Do not run `/audit`, `/audit-fix` or whole-repository scanners; if a defect needs the deep sweep, name it in the report and recommend `/audit`. `minimize` (Ponytail) findings are advisory and never block the commit by themselves."

### 5.2 Eval cases to add (structure exists; never run against a model)

`skill-library/library/engineering/review/evals/evals.json` already has `review-not-whole-repo`; `audit/evals/evals.json` already has `audit-not-guarded-commit`. Add:

- `commit` should_trigger: "review this diff and commit it" → `commit`; should_not_trigger: "audit the whole repository" → `audit`; output_quality: a diff whose only finding is `minimize` commits and records an advisory note.
- `review` output_quality: a branch touching an auth file routes that hunk to `legion:oracle` deep and a docs hunk is `skip` (no review).
- `audit` should_not_trigger: "review and commit my staged changes" → `commit`, not `audit`.
- A static check that no skill text contains a documented-as-invalid audit flag.

---

## 6. Acceptance criteria for the separation

The split is done when all of these are true and shown by output, not prose:

1. **Routing:** "review my diff", "review this PR" → `/review` or `/commit`; "audit the repo" → `/audit`; none selects both.
2. **No cross-tier calls:** `/commit` never invokes `/audit` or `/audit-fix`; `/audit` never edits a project file.
3. **Fast tier is diff-only:** `/commit`'s lens set and checks cover only the frozen diff and immediate callers; no whole-repo scanners, no app boot, no network; it reports `reviewed N of M changed files`.
4. **Advisory simplification:** a `minimize` note that is not a concrete defect never makes `/commit` report `incomplete` or refuse to commit; `/audit` still reports it.
5. **Deep tier is read-only and report-first:** `/audit` produces `report.md` and verdict `BLOCK`/`UNKNOWN`/`PASS` with coverage and gaps; a fix is a separate `/audit-fix` or a small commit.
6. **No stale commands:** `rg -n 'legion audit[^\n]*--(type|dir|base)' skill-library/library/engineering/{audit,commit,review}` returns nothing; `legion audit . --type local` is not instructed anywhere.
7. **Name clarity:** `pre-pr` appears only as the legacy signed `--out`/`audit gate` profile with its meaning stated, never as the pre-commit gate.
8. **Evidence at commit:** `legion verify --for commit` and the staged secret scan remain the deterministic floor; the doc states that the `/commit` skill, not the hook, produces the semantic review.
9. **Installed library matches source** on the machine where live behavior is judged.
10. **All checks reported as pass / fail / blocked / not-run** in the delivery report.

---

## 7. What not to copy from the market

- **Weighted 0-10 health score** (gstack `/health`): Legion's evidence model rejects scores; use pass / fail / blocked / not-run and `CHECKED` / `NA` / `GAP` with coverage denominators.
- **Auto-posting PR comments** (CodeRabbit, Anthropic Action default `comment-pr: true`): Legion posts only on a clear yes (`review/SKILL.md:33`, `commit/references/review.md:142`).
- **Running whole-repo audits on every commit**: Gemini's own warning is correct here — token cost, latency and alert fatigue; the deep audit's value is cross-file and whole-repository context.
- **Full specialist fan-out by default** (gstack's real default is single-pass inline, 0 subagents; `--army` is opt-in): keep `/review`'s risk-tiered lazy loading.
- **Trusting a model's finding as a verdict** (all five market systems require host validation or a filter): Legion already validates quotes at ingest, runs candidate adjudication and fresh-Oracle challenge, and requires `path:line` anchors.
- **Unmeasured time budgets**: do not write "1-3 minutes" into the skill until a measured run on a representative repository supports it.

---

## 8. Open choices for Adrian

Only these materially change the design:

1. **`/pr-review`: keep or build?** Recommendation: keep `/review` as the PR/branch entry and `/commit` as the pre-commit entry; do not create `/pr-review` unless you want an automated, non-interactive PR gate with the audit evidence contract. If you want it, implement it as the automation of `/review`, not a third review method. The current docs disagree with each other (`audit-design.md:20` proposes it; `NEXT.md:95` assigns it; no skill exists).
2. **`/test-audit` and `/ci-audit`: separate Tier 2 skills or audit providers?** Recommendation: separate read-only skills first (cheap to write, zero effect on Tier 1); only fold into `/audit` if their reports need one combined verdict.
3. **Install the library projection on this machine?** Recommendation: yes before any live QA; the installed audit is 1.0.1 while the repo is 1.1.0. I did not run `legion install library`.

---

## 9. Evidence appendix

All commands ran on 22 December 2026 IST in `/Volumes/D/claude/legion` unless stated. No files other than this document were written.

```text
$ legion --version
legion 1.0.19

$ git rev-parse HEAD
65f3cd7c19ae0de46bf0a443ee2d48634d7fb056
$ git branch --show-current
main

$ legion audit --help   (excerpt)
Usage: legion audit [ROOT] [--shellcheck PATH] [--timeout DURATION]
                    [--biome-asset PATH] [--oxlint-asset PATH] [--visual-spec FILE]
       legion audit tools [fetch]
       legion audit units RUN_DIR [--lens ID]... [--sample N|--changed-from REF]
                          [--resume PREVIOUS_RUN] [--unit-files N] [--unit-bytes N]
                          [--isolate-file RELATIVE_PATH]... [--context-file RELATIVE_PATH]...
       legion audit ingest --run RUN_DIR --provider ID --result FILE
       legion audit candidates RUN_DIR
       legion audit adjudicate RUN_DIR --result FILE
       legion audit groups RUN_DIR [--result FILE]
       legion audit challenge RUN_DIR --result FILE
       legion audit report RUN_DIR
       legion audit gate --run RUN_DIR [--profile pre-pr|repository|release]
       legion audit [ROOT] --out RUN_DIR [--coverage auto|exhaustive|risk-sampled]
                    [--profile pre-pr|repository|release|standard]
                    [--only PROVIDER]... [--skip PROVIDER]... [--plan-only]
                    [--expected FILE] [--shellcheck PATH] [--timeout DURATION]
                    [--biome-asset PATH] [--oxlint-asset PATH]
       ...

```

`legion audit tools` output, counted (awk on the tool column): 27 `found`, 2 `missing` (`cargo-machete`, `detekt`), and 12 `import:` rows naming gate artifacts such as `audit/code.android.lint.json` and `audit/legacy.security.rust-unsafe.json`. The `found` rows name `gitleaks`, `jscpd`, `knip`, `tsc`, `mypy`, `ruff`, `biome`, `swiftlint`, `hadolint`, `actionlint`, `npm`, `license-checker`, `pip-audit`, `uv`, `cargo-audit`, `cargo-deny`, `cargo-outdated`, `osv-scanner`, `trivy`, `squawk`, `sqlfluff`, `zizmor`, `semgrep`, `opengrep`, `ast-grep`, `staticcheck` and `govulncheck`.

```text
$ legion audit . --type local        (throwaway git repo)
legion audit: unsupported option "--type"
exit=2

$ legion audit . --profile pre-pr    (throwaway git repo, no --out)
legion audit: --coverage, --profile, --only and --skip need --out <run-dir>
exit=2
```

```text
$ legion hunks --worktree            (throwaway repo: docs/guide.md, src/auth.ts, src/util.ts, tests/util.test.ts)
4 hunks, 4 files, +11 -0 (worktree)
h1	docs/guide.md	+2 -0	+# Guide
h2	src/auth.ts	+3 -0	+export function login(user, pass) {
h3	src/util.ts	+3 -0	+export function add(a, b) {
h4	tests/util.test.ts	+3 -0	+export function testAdd() {

$ legion risk --worktree --no-model
lg-risk: 4 hunks -> deep 1 (3 lines), light 1 (3), skip 2 (5)  model=none
deep 	h2	src/auth.ts	+3 -0	risky path
light	h3	src/util.ts	+3 -0	logic
skip 	h1	docs/guide.md	+2 -0	docs
skip 	h4	tests/util.test.ts	+3 -0	test-only
exit=0
```

```text
$ diff skill-library/library/engineering/audit/SKILL.md ~/.pi/agent/skills/legion-audit/SKILL.md
Files skill-library/library/engineering/audit/SKILL.md and /Users/adrdsouza/.pi/agent/skills/legion-audit/SKILL.md differ

$ grep -m1 version: skill-library/library/engineering/audit/SKILL.md
    version: 1.1.0
$ grep -m1 version: /Users/adrdsouza/.pi/agent/skills/legion-audit/SKILL.md
    version: 1.0.1

$ diff skill-library/library/engineering/review/SKILL.md ~/.pi/agent/skills/legion-review/SKILL.md | head -8
2,3c2,3
< name: review
< description: "Risk-tiered review of a branch, staged changes or a PR: strong reviewers only on risky hunks; one review, one recheck."
---
> name: legion-review
> description: "Risk-tiered review of a branch, staged changes or a PR: strong reviewers only on risky hunks; two rounds at most."
19,25c19,21
< 2. **Triage**: run `legion risk` (add `--staged` or `--base REF`). Read only its tier table. `skip` hunks get no review.
...
> 2. **Triage**: run `lg-risk` (add `--staged` or `--base REF`). Read only its tier table. `skip` hunks get no review.
```

Public repositories cloned read-only for this review (under `/Volumes/D/scratch/market-skills`):

```text
alibaba_open-code-review      b4f617a  2026-12-22
anthropics__skills            c82f95b  2026-12-04
anthropics__claude-code-security-review 0c6a49f  2026-12-22
coderabbitai_skills           16ce59e  2026-12-19
casoukmilert__ponytail        e3158fb  2026-12-22
garrytan_gstack                7a96b7f  2026-12-22
mattpocock_skills              6634aff  2026-12-19
trailofbits_skills             c8b8821  2026-12-10
```

Local repository state: `git status --short` before writing this document showed only three pre-existing untracked audit documents (`docs/audits/2026-12-22-architect-debug-skill-audit.md`, `docs/audits/2026-12-22-designer-skill-audit.md`, `docs/audits/2026-12-22-writing-skill-audit.md`); they are preserved unchanged.
