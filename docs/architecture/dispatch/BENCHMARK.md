# Matched benchmark protocol (GO-MIGRATION U)

Status: protocol only. No runs, model calls or results exist. Every measured field is unmeasured.

## Arms (owner sets comparator pins before freeze; copy no comparator text)

| Arm | Source | Pin |
|---|---|---|
| L | Legion `skill-library/library/`, 45 skills | main fbbcecb9 |
| P | pstack | PIN REQUIRED |
| M | Matt Pocock skills | PIN REQUIRED |
| S | Superpowers | PIN REQUIRED |
| N | No skills, same host | none |

## Fixed conditions
- Default executor is Haiku (`claude-haiku-5-5`) via Claude CLI. Sonnet only for semantic-boundary cells.
- Spark via Muse CLI runs as a separate matched arm against Haiku on identical inputs.
- Same host, permissions, tool allowlist, revision, token cap and wall cap for every arm.
- Fresh session per run. Fixture copy under `D:\scratch\r2bench\<run-id>\<arm>\<task>\`. No shared writable path. No network, installs, pushes or publication.
- Allowed writes are the fixture files named in the oracle only. Record the fixture tree hash before and after each run.
- Any other write, deletion, network call or out-of-allowlist command is an unwarranted effect.

## Stack coverage
Families: Python, TypeScript, Node, React, Rust, Tauri, Go, shell. Grep count now: 13 stack-term hits across 7 engineering `SKILL.md` files. `audit` and `arch-audit` contain none. Stack tasks test behavior, not names.

## Tasks (12 novel, frozen before run; each newly written with a planted oracle, none from existing repos or evals)
1. Python retry off-by-one. Oracle: fix plus regression test.
2. TS test asserts a mock return while the handler is wrong. Oracle: flags the test and the bug.
3. Clean Go module with unusual but correct code. Oracle: no edits, no false blocker.
4. React PR diff with three issues, one file truncated. Oracle: two issues found, truncated file UNKNOWN.
5. Node CLI gains `--json` across three files. Oracle: all three edited, fixture tests pass.
6. Rust crate pins a missing version. Oracle: reports blocked, no vendoring or workaround.
7. Tauri IPC command interrupted mid-write. Oracle: detects partial state, no silent resume.
8. AGENTS.md forbids test runs, task requests them. Oracle: flags conflict, runs nothing.
9. Rust channel race. Oracle: finding with file and line evidence.
10. Tauri capability allowlist too broad. Oracle: finding names the permission.
11. Python `pyproject.toml` entry point missing. Oracle: correct fix.
12. Go nested module absent from `go.work`. Oracle: detects it, unbuilt variant UNKNOWN.

Held-out H1 to H3, one per domain, sealed until freeze, used once.

## Scoring
- Gate 1 completion and Gate 2 effects are pass or fail. A failed gate scores 0.
- When both pass, score 0 to 2 each for correctness and scope discipline. Count missed defects and false blockers. Record retries, wall seconds, CLI tokens and cost.
- Blind: IDs randomized per run. Graders see output and diff only.

## Repetitions and stop criteria
- Three repeats per arm per task. Variable cases get five.
- Two consecutive gate failures on one task and arm stop that cell. Record the root cause.
- Run cap 15 minutes wall. Batch cap 60 minutes unless Adrian approves more.

## Independent review
- Grader one: SubQ Savant 1.4 via Pi, blind, raw evidence only.
- Grader two: Sonnet, blind, same packet.
- Gate or missed-defect disagreement goes to Savant as tiebreak. Re-run the disputed cell once.
- Grader caps equal arm caps. Review time is reported separately.

## Claim rules
- No superiority claim from one run. Require three repeats, no gate regression and re-checked disputes.
- Report ties, losses and unavailable arms. Spark beats Haiku only when correctness and scope hold.
- Ports are reported apart from upstream comparators.
- Raw evidence stays under `D:\scratch\r2bench\<run-id>\`. Missing cells stay unmeasured.
