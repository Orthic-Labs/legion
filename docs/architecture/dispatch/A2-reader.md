# A2 · Import ShellCheck evidence without executing it

Act as `legion:alchemist-specialist` in a fresh Claude CLI Sonnet session. Codex integrates. Specialist reason: a reader can silently certify an unexamined batch while returning valid JSON.

**Scope** — Legion primary checkout `D:/Claude/legion`, main. Source baseline `3b21fecfd648157c2755874f23471238a121261d`. Use Codex's live assignment header. If absent or conflicting, return the missing fields before editing. Start with read-only discovery. Require steps C & E before writes. Confirm repository module root & accepted Go version with the integration owner. Do not create a second module.

Read applicable AGENTS files & the paths below. Confirm live revision, scoped status & pre-edit state match the header. Use `pulse blueprint status`, owner-run `pulse blueprint refresh` if indexed revision differs from live `HEAD`, then `pulse blueprint search scanner_tools`. If unavailable, give direct source evidence & disclose the gap. Treat other workers' changes as theirs.

## OWN · only writable paths

- `internal/audit/compare.go`
- `internal/audit/compare_test.go`
- `cmd/lg-audit-compare/main.go`

## READ · bounded inputs plus owned files

- `docs/architecture/audit-design.md`
- `docs/architecture/audit-coverage.md`
- `tests/qualification/audit_parity.py`
- `src/registry/providers.json`
- `engine/crates/legion-audit/src/native_providers/security/scanner_tools.rs`
- `engine/crates/legion-audit/src/native_providers/security/scanners.rs`
- `engine/crates/legion-audit/src/verify.rs`
- `.audit/2026-08-27-goal-final-v4/plan.json`
- `.audit/2026-08-27-goal-final-v4/report.json`

## Implement

1. Inspect existing parity helpers before adding logic. Reuse pure normalization where compatible. Do not invoke their process or replay paths. The two local historical inputs are optional, read only shape & status. Never copy their contents into source.
2. Implement a Go standard-library reader. Proposed invocation is `lg-audit-compare RUN_DIR --provider security.scanner-shellcheck`. Restrict it to this provider. Treat run data as untrusted. No subprocesses, network, temporary files, repository writes or executable imports from the run. Reject traversal, escaping links, unsupported schemas, conflicting IDs & excessive inputs. Explain limits.
3. Read expected obligations independently from the frozen plan & inventory. Bind observations to the same plan, source digests, rule/config, run, admission & provenance. Preserve the difference between selected, applicable, examined & omitted. Inspect every batch, gap & loss/selection record. A checksum alone cannot authenticate a producer.
4. Emit one redacted JSON comparison to stdout. Include schema version, provider, input identity, expected & observed units, missing & unexpected units, diagnostics differences, gaps, reason & status. Use sorted stable order. Exit 0 for evidenced MATCH, 1 for demonstrated DIFFERENCE, 2 for UNKNOWN or unusable inputs. Never emit a qualification PASS. If a required field cannot be obtained or trusted, report UNKNOWN & specify the missing producer capability.
5. Write tests for set reconciliation, duplicates, missing evidence, wrong revision & unsupported historical input. Pure data tests may exercise the arithmetic. No manufactured run receipts, fake tools, green fixtures or copied private artifacts. Leave positive parity unverified until genuine matching observations are available.

## Codex checks after return

Read the diff for unintended effects & compare the existing qualification helper. Verify UNKNOWN on the incomplete schema-4 run if available. Require independent inspection of path handling & evidence binding, then real matched, missing, partial, changed & malformed observations before retirement. No current command, scanner, registry or gate behavior may change.

## Forbidden

Every write outside OWN, including generated outputs, caches, installed plugins & other repositories. No delegation, approvals, tests, builds, gate runs, installs, generators, re-pins, commits, branches, worktrees, pushes or network actions. No changing scope to make a check pass. If assigned text-proposal mode, write nothing. Return the proposed patch instead. If blocked, finish independent in-scope work & identify the exact dependency.

## Return to Codex

```text
card / attempt / actual executor / base =
finished = source changes only
remaining = open criteria, including checks not run
blocker = none or exact cause, affected paths & resume condition
evidence = each changed path, line or symbol, behavior & relevant excerpt
commands = read-only actions actually taken
next = owner integration action
```
