# C12: Budgets

Status: frozen at tag `contracts-1.0.1`. Base: `ee742afb`.
Sources: `ARCHITECTURE.md` §14, `IMPLEMENTATION-PLAN.md` §3 (C12), the final plan (change 12, section 4 L01, L09), and `docs/architecture/adr/2026-12-01-no-comments-in-code.md`.

Lines marked "(defined here)" are not in the base plan.

Amended 4 Dec 2026 by L00 for Unified Agent Architecture R5.2 (assumed, pack recommendation; ruling pending) [ruling 4]: the role card is a generated view in `adapters/cards/`, and `SOUL.md` is the always-loaded short file.

## Shape: budgets

| Budget | Limit | Checked by |
| --- | --- | --- |
| Always-on plugin cost, as reported by `claude plugin details` | at most 1,000 tokens | CI (`claude plugin details` budget check) |
| Session-start rules | at most 1.2 KB | `check_budgets.py` |
| Standing orders | at most 4 KB. Over it: a visible warning, never a silent cut | Q22 |
| Router line | at most 300 characters per turn | `check_budgets.py` |
| Blueprint status line (rendered) | at most 400 characters. A separate budget from the router line (final plan, change 12) | `check_budgets.py` (C06-R09) |
| Role card body (generated, `adapters/cards/<name>.md`) | at most 1.5 KB | `check_budgets.py` (C03) |
| `SOUL.md` | at most 1 KB (1,024 bytes) (defined here) | `check_budgets.py` (C03-R13) |
| Generated agent, including the host rules block | at most 2 KB | `check_budgets.py` |
| SKILL.md body, in `library/` and in `skills/` | at most 6 KB (amended 14 Dec 2026, C02) | `check_budgets.py` (C02-R06) |
| Hook latency, per host | p95 at most 150 ms; a single stop at most 2 s | Measurement, below |
| Aggregate hook overhead | at most 3% of task wall time, on the qualification task set | Qualification |
| Background processes | 0 | CI |
| Python dependencies (pip) | 0 | CI |
| MCP servers, monitors | 0 | CI |
| Comments in new files | 0 lines per new file (defined here) | The no-comments ratchet, `rightkit-lint comments` (C09-R05) |

## Shape: hook latency measurement

Defined here. The measurement is the precondition for deleting the Rust hook (C01-R09).

- Measure on both hosts, the Mac and the Dell, with `tests/qualification/hook_latency.py` (L14).
- Run one qualification pass of the hook events in C04's wiring table on each host.
- p95 is taken over the invocations of each event, per host, and the highest of the per-event p95 values is the reported figure.
- A stop value is the wall time of one `Stop` invocation, and the highest on each host is reported.
- The result for each host is written into the qualification report that `tests/qualification/report.py` produces, and quoted in the L09 retirement fragment (`docs/provenance/retirements.d/L09.md`) before the `legion-hook` delete rows are applied. No separate file.

The Rust hook's delete rows are applied only after both hosts meet the limits above.

## Rules

- C12-R01. Every budget above is a test or a measurement. A budget without a check is an error in this contract.
- C12-R02. New source files have zero comment lines (defined here). The rule is the repository's ADR: code carries no comments.
- C12-R03. The Blueprint status line has its own 400-character budget, apart from the router line's 300 (C06-R09).
- C12-R04. The hook latency measurement in the shape above is recorded for both hosts before the Rust hook's delete rows are applied (C01-R09).
- C12-R05. A budget that fails stops the build. It is not waived by a token in a command, a variable or an approval (final plan, change 8; C10-R11).
- C12-R06. `ARCHITECTURE.md` §14's baselines are historical. They are not budgets.
- C12-R07. The always-on plugin cost is measured on the plugin as released, which lists `skills/` (agent commands) and the seven `library/<domain>/` directories. The library's generated copy adds no cost beyond the descriptions the harness lists (defined here).
- C12-R08. `SOUL.md` is at most 1,024 bytes. `DOCTRINE.md` has no byte cap because it loads on demand (C03-R13, C03-R14; defined here).

## Not verified

- Python hook latency on either host. `ARCHITECTURE.md` §1 states a Python start "measured about 25 ms and 13 MB". No measurement on the Mac or the Dell was made for this contract.
- How `stop` latency is taken: one invocation, or the worst of several. The shape above picks the worst, and that choice is defined here.
- Whether `check_budgets.py` already implements the router, orders and role-card checks. The file is named by the base plan; this repository has only `build_ledger.py` and `check_ledger.py` under `contracts/tools/`. (The file exists now; L00's R5.2 amendment extends it with the `soul` limit and the new roots `library/`, `skills/`, `roster/<name>/SOUL.md` and `adapters/cards/`.)
- Whether `claude plugin details` counts skills listed from `./library/<domain>/` the same as from `./skills/<domain>/`. Not tested.

## Amendment of 15 December 2026: the always-on cost, measured

Recorded for plan item E14-48, which asks for the cost with 55 skills to be measured and reported against the budget, and not trimmed silently. The budget above is not changed here.

- 15B-1. Measured with `claude plugin details legion@orthic-labs` (Claude Code 2.1.347) on the assembled plugin, installed with `legion update` under an empty home directory:

  | Plugin | Skills listed | Always-on |
  | --- | --- | --- |
  | The ten agent commands (the default assembly) | 10 skills, 8 agents | about 632 tokens |
  | With the 45 library skills (`--library-skills`) | 55 skills, 8 agents | about 3,031 tokens |

  The 55-skill plugin is about three times the 1,000-token budget. A session with it installed listed 46 Legion skills to the model; the other nine set `disable-model-invocation` and cost almost nothing.
- 15B-2. So the library skills stay out of the default plugin (C10 item 15P-6). Nothing was shortened or removed to make them fit. Shipping them in the plugin needs the owner to change this budget or to choose which skills the model may load by itself.
- 15B-3 (corrects the last line under "Not verified"). Claude Code counts a skill the same wherever the manifest lists it from; the cost is the name and description of each skill the model may invoke.
- 15B-4. Not covered: the table's "CI (`claude plugin details` budget check)" does not exist. No workflow installs Claude Code, so this budget is checked only by the measurement above (C12-R01 calls that an error in this contract; it is older than this amendment).
