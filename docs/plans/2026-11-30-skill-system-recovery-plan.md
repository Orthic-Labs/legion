# Skill system recovery: telemetry, audit, and per-skill benchmarks

Date: 2026-11-30. Author: Legion (this chat), working alone, no subagents. Not independently reviewed.
Companion to [the Grok and upstream plan](2026-11-30-grok-bots-recovery-upstream-plan.md); issue
Orthic-Labs/legion#152.

## 1. The short answer

The seven months are not wasted, but most of the skill system has not been doing its job. The measured
failure is delivery: **skills are rarely loaded, and when they are, the method inside them is often not
followed.** Whether the content itself is good has not been measured; section 5 measures it skill by
skill. Delivery can be fixed without rewriting the content, and July's audit shows the content can work
when it actually runs.

Evidence, from every Claude Code and Codex transcript on both machines (section 2):

- From 29 April to 30 November 2026, 226 of 1,421 Claude chats (16%) loaded any Legion skill, and
  1,316 of 9,257 Codex sessions (14%). Excluding the scheduled watchdog, Claude chats made 447 Legion
  skill loads in seven months; Codex sessions made 2,248.
- When a skill is loaded in Claude, the agent opens the skill's own references a minority of the time:
  debugger 12%, writing 22%, architect 25%, designer 31%. In Codex the shares are higher (debugger 50%,
  architect 57%, writing 81%) because Codex reads files itself. Legion's `SKILL.md` files are routers
  that point to a manual; the manual is where the method lives. The upstream skills that work
  (superpowers, Matt Pocock) put the whole method in `SKILL.md`, 8 to 10 KB.
- Of 1,277 sessions that made a git commit, 81 loaded `commit`. Of 253 Claude chats where a build or
  test failed, 25 loaded `debugger`.
- Usage is spiky, not steady: most loads fall in October, the month of the large repair waves, and drop
  in November (writing 195 then 120, architect 161 then 29, audit 173 then 18).
- Subagents did run at scale: about 4,800 `legion:alchemist`, 3,000 `alchemist-specialist`, 1,800
  `legion:oracle` and 210 `legion:sage` launches in Claude, most since October. The roles work; the skills around them
  are what goes unused.
- Legion never wrote a record of skill use. The hook records subagent starts and session receipts, not
  Skill calls. The SSOT below is new.

The repeated fixes landed in the same place because they changed what the skills say, never whether
they get loaded and followed. Section 6 changes that.

## 2. Skill usage SSOT

- **Where:** `/Volumes/D/claude/docs/skill-usage/SKILL-USAGE-SSOT.md` (private workspace; it names
  folders and projects), with `weekly-skill-loads.csv` and `loads.csv` beside it.
- **How:** `/Volumes/D/claude/tools/skill-telemetry/update.sh` (private workspace, because it names
  hosts and home folders) runs `scan.py` over Claude transcripts on the Mac (both
  profiles) and the Dell, and Codex rollouts from both, then `analyze.py` writes the SSOT.
- **What counts as a load:** a Skill tool call, a user slash command for a skill, or the agent reading an
  installed `SKILL.md`. Reading a `SKILL.md` inside the Legion repository while editing it does not count.
  Old names count under their successor (`debug-code` under `debugger`, `covenant` under `council`).
- **How far back:** Claude on the Dell from 2026-05-14, Codex from 2026-04-29 (Dell) and 2026-06-18
  (Mac), Claude on the Mac from 2026-07-14. Earlier chats were not kept on disk.
- **Weekly:** scheduled task `skill-usage-ssot-weekly` runs `update.sh` every Monday at 08:00 and reports
  in a few lines. Each run rescans only transcripts changed in the last nine days and merges them into the
  durable event store in `docs/skill-usage/events/`, so history survives chat deletion. The SSOT's first
  section compares the last seven days with the four weeks before, per skill, plus the commit and debugger
  proxies. A skill change should move its row the following week.
- **Not covered:** Claude desktop chats (outside Claude Code), Muse sessions, deleted chats, and whether
  a skill applied where it was not used beyond the two proxies.

## 3. Audit

### 3.1 Done today (skill text, unbuilt)

The 16 October change (`8d9b1d17`) moved lens execution from subagents into `legion audit
run-reasoning`, which launches its own Claude processes and stops when it cannot confirm the model. The
stated reason was enforcing Adrian's cheap-tier rule. In today's coderight run it stopped on the first
call and no lens ran.

Changed in `skills/audit/` and `skills/audit-fix/`:

- Lenses run as subagents again, one per packet part: `legion:alchemist` (Haiku/Luna) for ai-slop,
  naming, dead-file, performance, a11y, platform-parity; `legion:alchemist-specialist` (Sonnet/Sol) for
  architecture, security, schema, correctness, minimize, doc-drift, data-safety, resilience,
  release-readiness and security adjudication; `legion:oracle` freshly verifies high and critical
  findings. This is the July split, with tiers enforced by the agent type.
- Results go through `legion audit ingest`, which already exists in the installed build (hidden from
  help). It rejects any finding whose verbatim anchor does not match the frozen file bytes, then mints the
  receipt. New reference `references/lens-subagents.md` holds the brief and the result format.
- `run-reasoning` stays as an optional strict path.
- The one-off "Ember run" token caps were removed from the general instructions.

First run (Coderight chat, 2026-11-30, same coderight run, part 1 of each lens, 19 subagents, 6 minutes):
14 of 16 lenses ingested with every anchor verified, 71 findings (1 high, 26 medium); Oracle upheld the
high one (a corrupt paired-daemons keychain record makes every save throw). Two medium findings were
spot-checked in the source here and are real: analytics consent defaults to on when nothing is stored,
and a read failure also falls back to on. ai-slop was rejected twice and dead-file returned nothing;
the instructions are now corrected for both. July's skill, one subagent per lens over the whole
repository, found 64 (8 high), mostly in other files; the two runs overlap little because part 1 covers
a different slice. The gate still says incomplete: only part 1 of each lens ran, and A10 below. Skill manifests are stale until
`legion-dev refresh-local-skill-manifests audit audit-fix` runs through the gate.

### 3.2 Engine fixes (need a build)

| # | Problem in today's run | Fix |
|---|---|---|
| A1 | 14+ checks refused for want of `audit-owner-policy.json` | Default to running read-only scanners found on PATH, recording their path and version; keep the policy file as the strict option. Matches #149 (RightKit optional). |
| A2 | One oversized file fails a whole check (about 10 checks) | Skip and record the file; the check continues. |
| A3 | 1,910 findings titled "Audit finding" | Put the rule and message from `evidence` into `title` and `message`. |
| A4 | 835 duplicate-block and 250 empty-source-file findings, a PNG among them | Raise duplicate thresholds, never treat binaries as source, group duplicates per file pair. |
| A5 | Journal anchor failed on an untouched run | Root-cause with `legion:debugger` before any other change. |
| A6 | Root-only stack detection (the July weakness) | Detect every package and workspace root; the current engine already does this, keep it. |
| A7 | Lock files, vendored and generated files reviewed | Filter as Cloudflare does: lock files, vendored, minified, `@generated` (but never migrations). |
| A8 | 4 scanners missing | Install osv-scanner, ast-grep, opengrep rules, oxlint on both machines (needs approval). |
| A9 | A lens index's `packetDigest` differs from the digest ingest expects (seen for two lenses) | Write ingest's digest into the index |
| A10 | Subagent results get `delivery-unverified` and `verification-unverified` gaps, so the gate can never pass on the subagent route | Accept the ingest receipt as delivery; add an ingest path for an Oracle verification verdict |

**Status 2026-11-30, evening (all local commits, none compiled or run):**

| # | State | Commit |
|---|---|---|
| A1 | Written: with no policy file, scanners found on PATH are admitted, pinned to the file's digest | `752553fa` |
| A2/A7 | Written: source files get the read budget first; lock files, minified, maps, logs, JSON-lines last | `752553fa` |
| A3 | Written earlier | `5c010048` |
| A4 | Written: one duplicate-block finding per file pair; no empty-file finding for binaries or keep files; IaC flood replaced by one summary gap | `752553fa`, `81d820af` |
| A5 | Root cause found: not the journal. An empty `.gitkeep` flagged at line 1 cannot anchor, and at warning severity forced the report incomplete. Fixed (rule is a note, keep files skipped). Level 2; the coderight rerun is the level-4 check | `64c95ef3` |
| A6 | Unchanged (keep) | |
| A8 | Not started: installing scanners needs approval | |
| A9 | Written: index and status digests come from the packet files as written. The original mismatch was not reproduced | `752553fa` |
| A10 | Written: an accepted ingest is delivery on the subagent route; only high or critical findings without an upheld verdict leave a gap | `752553fa` |

### 3.3 What to take from other review systems

Checked today: Cloudflare's published design (blog, 2026-04-20), alibaba/open-code-review (v1.14.4,
2026-11-26), trailofbits/skills, anthropics/claude-code-security-review, superpowers, gstack, pstack.

| Idea | Source | Lands in |
|---|---|---|
| Each lens prompt lists what **not** to flag ("theoretical risks with unlikely preconditions", "consider library X") | Cloudflare | `lens-cues.md`, one block per lens |
| A strong coordinator pass dedupes, re-categorises and drops speculative findings, reading source when unsure | Cloudflare | Oracle step in `lens-subagents.md` |
| Risk tiers: small change, few lenses; security-sensitive paths always full | Cloudflare | coverage modes |
| Shared context written once to a file that every lens reads | Cloudflare | packets already do this; keep |
| Per-lens timeout and an overall cap | Cloudflare | `lens-subagents.md` |
| A finding may be dropped only by a cited line that disproves it | open-code-review | already in Legion doctrine; now in the lens brief |
| Per-file coverage manifest | open-code-review | report |
| False-positive check with rationalizations to reject and a devil's-advocate pass | trailofbits `fp-check` | Oracle verification brief |
| Variant analysis, differential review, insecure-defaults, sharp-edges, supply-chain-risk | trailofbits | security lens cards (CC-BY-SA: ideas only, rewrite) |
| Context-building pass before auditing unfamiliar code | trailofbits `audit-context-building` | audit step before lenses |
| Test audit: tests that cost more than they protect | gstack `test-audit` | `test-quality` lens |
| Blast radius before a change | pstack `blast-radius` | audit-fix |

## 4. Architect, debugger, doctor

- **Debugger is already its own skill** (restored 2026-08-31). It is the most-loaded Legion skill
  (417 loads; writing is next with 335), setting aside the watchdog's scheduled loads. Do not move anything. Its problem is depth: the method is
  a 17.7 KB manual that is opened in 12% of Claude loads of loads.
- **Architect is not "almost never called", but nearly so in Claude:** 52 Claude loads
  against 194 in Codex. Its `SKILL.md` describes ownership, not a situation, and its method
  sits in `doctrine/architecture/**`, opened in 25% of Claude loads of loads.
- **Doctor is already out of research.** A private `/doctor` skill (and `/review-medical`) sits in the
  user's skill folder on the Mac, rebuilt after the 2026-10-18 audit
  (`Health/AUDIT-doctor-skill-2026-10-18.md`), over the Health engine. It was loaded 8 times, all in
  October. Keep it private and separate; research keeps only the public evidence rules. One defect: its
  name collides with Claude Code's built-in `/doctor` command, so typing `/doctor` may run the built-in.
  Rename it (for example `/health`). That file is on the Mac's internal drive, which agents may not
  write; Adrian or a permitted session renames it.

## 5. Per-skill audit against the top skills

### 5.1 Method (same for every skill)

1. **Baseline** from the SSOT: loads, Claude versus Codex, refs-read share, the applicability proxy.
2. **Trigger test:** 10 prompts that should load the skill and 10 that should not, run against the
   description in a fresh session; count. Model-graded, so a measurement, not proof.
3. **Real task:** one real task per skill, run by a fresh agent with the skill, output kept.
4. **Upstream diff:** read the top skill(s) for that job side by side; list what they do that ours does
   not, and what ours does that they do not.
5. **Fix** in this order: description first, then inline the core method into `SKILL.md`, then
   enforcement (hook), then content.
6. **Check** the following week's SSOT row and rerun the trigger test.

### 5.2 Skills, sources and known issues

| Skill | Today (SSOT) | Benchmark against | Known issues |
|---|---|---|---|
| audit | 241 loads | open-code-review, Cloudflare reviewer, trailofbits, gstack review/health | Lenses never ran since October (fixed in text today); engine A1–A8 |
| debugger | 417 loads, refs 12% of Claude loads | superpowers `systematic-debugging`, Matt Pocock `diagnosing-bugs`, pstack `fix-root-causes`, trailofbits `regression-hunt` | Method buried in manual. Upstream leads with "build a red-capable feedback loop first" and an iron law: no fix before root cause. Inline both. |
| architect | 246 loads, refs 25% of Claude loads | EGM, Matt Pocock `codebase-design`/`improve-codebase-architecture`/`domain-modeling`, pstack `architect` and principles, gstack `plan-eng-review`/`spec` | Description names ownership, not situations. Doctrine tree rarely opened. 2026-08 audit found the 292-line method was cut to 14 lines. |
| EGM | installed (v0.1.0; upstream v0.1.1) | itself | Adopt as the architect review step, not a fork (5.3). |
| writing | 335 loads, refs 22% (Claude) | Anthropic `doc-coauthoring`/`internal-comms`, Corey Haines copywriting/copy-editing/emails, claude-blog (write, fact-check, decay) | Never measured whether output improved. Needs approval rules for sending (Grok plan B2). |
| designer | 226 loads, refs 31% | impeccable 4.12, gstack `design-review`/`design-consultation`/`design-shotgun`, Anthropic `frontend-design` | "Easiest exit": the router sends to GUIDEs that are skipped. Impeccable enforces with a hook after every UI edit and a deep pass at Stop; Legion has none. |
| seo | 17 loads | claude-seo 2.6.3, open-seo, SE Ranking | Leaves Rust (decided); bring the standalone repo up to 2.6.3. |
| ads | 8 loads | claude-ads 2.1.0 | 5 platforms missing; approval rules. |

### 5.3 How EGM fits

EGM is a design-document flow: brainstorm, draft, a five-phase "goldfish" review by fresh subagents
(zoom-out, comprehension, design critique, second zoom-out, implementation readiness), resolve, and a
doc-to-code drift report. It is already installed and used (its agents appear 40 times this month).

- **Architect** keeps the decision method (significance, quality attributes, alternatives, ADR). For
  D1/D2 work it hands the written design to `egm-review` instead of its own review step. Its brainstorming
  method defers to `egm-brainstorm` when the idea is still vague.
- **Debugger** is unaffected; EGM is not for bugs (its own README says so).
- **Audit** uses `egm-drift-report` as input to the `doc-drift` lens when design docs exist.
- **Council** stays for contested decisions; EGM review is for whether a document is complete and
  understandable, Council for whether the decision is right.
- Keep EGM as the upstream plugin (Apache-2.0). Do not copy it into Legion; update it to v0.1.1.

### 5.4 Trigger test, first measurement (2026-11-30)

Blind routing: 81 eval prompts from the 11 most-used skills, labels hidden, 39 descriptions, one
Sonnet-tier router per run. Model-graded, one run each: a measurement, not proof.

| Run | Should trigger | Should not |
|---|---|---|
| Before (descriptions at `24b1c56a`) | 44/47 | 31/34 |
| After (`fd3f1b9c`: marketing, seo, architect, social) | 44/47 | 33/34 |

Fixed by the rewrite: marketing CRO (signup and onboarding drop-off), architect refactor plans (went to
tasklist), social taking a Reel script and cross-channel tracking. Still missed: seo for "export
keywords from my logged-in Ahrefs UI"; research on two medical and NotebookLM prompts in the second run
only (description unchanged, so run-to-run variance); ads on a paid-campaign request with no account
(the eval expects no trigger; arguable). Next: three runs per measurement and the cheap tier as a
second router.

## 6. Making skills actually get used

The failure is the same in every skill, so the fix is shared.

1. **Measure first:** the SSOT exists now; the weekly section is the scoreboard.
2. **Skill-start record:** each skill's first step appends one line (skill, time, repo) to a local log,
   as gstack does with `gstack-skill-start`. This gives exact per-load data and shows which step a skill
   reached, not just that it loaded. Simpler than parsing transcripts and works on Grok and Codex too.
3. **Event hooks**, from the November routing research: after a failed build or test, the Legion hook
   adds "load `legion:debugger`"; before `git commit`, it names `legion:commit`; after compaction, it
   re-injects the routing index. Claude Code and Grok Build both support these events.
4. **Inline the method:** every `SKILL.md` carries its core method (under about 10 KB); references hold
   detail only. Start with debugger, architect, designer, writing.
5. **Descriptions say the situation first** ("a build or test failed", "about to design a feature"),
   then outputs. Slash names stay secondary. Closes #130.
6. **Enforcement for craft skills:** a designer hook after UI edits (as impeccable does), an audit hook
   that refuses "done" without the gate JSON.

**Status 2026-11-30, evening:** 6.2 and 6.3 written in the hook (`fa39f63a`): skill-start log at
`<state root>/telemetry/skill-starts.jsonl`, debugger nudge after a failed build or test, commit
nudge before `git commit`; compaction already re-injected the index. 6.6 designer part written
(`a9d916bb`): reminder after UI edits, Stop reason without a rendered capture. None compiled.

## 7. Order

1. Approve and run the gate for the audit skill manifests; run one real audit on coderight with
   subagent lenses; compare with July's 64 findings. (Approval.)
2. Debugger, architect, designer, writing: steps 5.1 for each, in that order. No build needed.
3. Event hooks and skill-start records (Rust hook change; build approval).
4. Engine fixes A1–A8 (build approval).
5. SEO and ads upstream catch-up (Grok plan F).
6. Every Monday: SSOT refresh; any skill whose row did not move after a change gets reopened.

## 8. Not verified

- The audit skill change has not run end to end.
- The SSOT counts depend on transcript formats; Claude desktop chats, Muse and deleted chats are missing.
- Trigger tests and real-task trials in 5.1 have not been run for any skill.
- The refs-read share is a proxy for "followed the method", not proof.

## 9. Sources

Opened 2026-11-30: Cloudflare, "Orchestrating AI Code Review at scale" (blog.cloudflare.com/ai-code-review,
2026-04-20); GitHub: alibaba/open-code-review, trailofbits/skills, anthropics/claude-code-security-review,
obra/superpowers, garrytan/gstack, cursor/plugins (pstack), mattpocock/skills, google/elephant-goldfish-model,
pbakaus/impeccable. Local: transcripts on both machines; `8d9b1d17` and
`docs/architecture/2026-10-16-audit-execution-and-history.md`; the coderight audit runs in
`/Volumes/D/scratch/legion-audit-compare/`.
