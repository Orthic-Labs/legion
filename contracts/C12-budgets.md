# C12: Budgets

Status: frozen at tag `contracts-1.0.1`. Base: `ee742afb`.
Sources: `ARCHITECTURE.md` §14, `IMPLEMENTATION-PLAN.md` §3 (C12), the final plan (change 12, section 4 L01, L09), and `docs/architecture/adr/2026-12-01-no-comments-in-code.md`.

Lines marked "(defined here)" are not in the base plan.

Amended 4 Dec 2026 by L00 for Unified Agent Architecture R5.2 (assumed, pack recommendation; ruling pending) [ruling 4]: the role card is a generated view in `adapters/cards/`, and `SOUL.md` is the always-loaded short file.

Retired on 18 December 2026: the Python budget checker `check_budgets.py`. Its successor is `legion-dev check-budgets` (`internal/gatetools/budgets.go`), run as `TestRepositoryBudgetsHold` by `gate build . --workspace root`.

## Shape: budgets

| Budget | Limit | Checked by |
| --- | --- | --- |
| Always-on plugin cost, as reported by `claude plugin details` | at most 1,000 tokens | CI (`claude plugin details` budget check) |
| Session-start rules | at most 1.2 KB | `legion-dev check-budgets` |
| Standing orders | at most 4 KB. Over it: a visible warning, never a silent cut | Q22 |
| Router line | at most 300 characters per turn | `legion-dev check-budgets` |
| Blueprint status line (rendered) | at most 400 characters. A separate budget from the router line (final plan, change 12) | `legion-dev check-budgets` (C06-R09) |
| Role card body (generated, `adapters/cards/<name>.md`) | at most 1.5 KB | `legion-dev check-budgets` (C03) |
| `SOUL.md` | at most 1 KB (1,024 bytes) (defined here) | `legion-dev check-budgets` (C03-R13) |
| Generated agent, including the host rules block | at most 2 KB | `legion-dev check-budgets` |
| SKILL.md body, in `skill-library/library/` and in `skills/` | at most 6 KB (amended 14 Dec 2026, C02) | `legion-dev check-budgets` (C02-R06) |
| Hook latency, per host | p95 at most 150 ms; a single stop at most 2 s | Measurement, below |
| Aggregate hook overhead | at most 3% of task wall time, on the qualification task set | Qualification |
| Background processes | 0 | CI |
| Python dependencies (pip) | 0 | CI |
| MCP servers, monitors | 0 | CI |
| Comments in new files | 0 lines per new file (defined here) | The no-comments ratchet, `rightkit-lint comments` (C09-R05) |

## Shape: hook latency measurement

Defined here. The measurement is the precondition for deleting the Rust hook (C01-R09).

- Measure on both hosts, the Mac and the Dell, with `xtask hook-latency` (L14; the Python `tests/qualification/hook_latency.py` was retired on 18 December 2026, and `xtask hook-latency` is its Go port).
- Run one qualification pass of the hook events in C04's wiring table on each host.
- p95 is taken over the invocations of each event, per host, and the highest of the per-event p95 values is the reported figure.
- A stop value is the wall time of one `Stop` invocation, and the highest on each host is reported.
- The result for each host is written into the qualification report that `xtask qualify-report` produces (the Python `tests/qualification/report.py` was retired on 18 December 2026), and quoted in the L09 retirement fragment (`docs/provenance/retirements.d/L09.md`) before the `legion-hook` delete rows are applied. No separate file.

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

- Retired on 18 December 2026: Python hook latency on either host (no Python hook runs now). `ARCHITECTURE.md` §1 states a Python start "measured about 25 ms and 13 MB". No measurement on the Mac or the Dell was made for this contract.
- How `stop` latency is taken: one invocation, or the worst of several. The shape above picks the worst, and that choice is defined here.
- Whether `check_budgets.py` (retired on 18 December 2026) already implemented the router, orders and role-card checks. The file is named by the base plan; this repository has only `build_ledger.py` and `check_ledger.py` under `contracts/tools/` (`check_ledger.py` was retired on 18 December 2026). (The file exists now; L00's R5.2 amendment extends it with the `soul` limit and the new roots `library/`, `skills/`, `roster/<name>/SOUL.md` and `adapters/cards/`.)
- Whether `claude plugin details` counts skills listed from `./library/<domain>/` the same as from `./skills/<domain>/`. Not tested.

## Amendment of 15 December 2026: the plugin's listing budget

Decided on the owner's word of 15 December 2026: tokens are not the constraint, quality is, and the budget is to be set from how the harness works, with no ruling needed from him. This replaces the first row of the budget table ("Always-on plugin cost ... at most 1,000 tokens") and the sentence about the library in C12-R07. Plan item E14-48.

- 15B-1. Measured with Claude Code 2.1.347 on the assembled plugin, installed with `legion update` under an empty home directory:

  | Plugin | Skills | `claude plugin details`, always-on |
  | --- | --- | --- |
  | The ten agent commands | 10 skills, 8 agents | about 632 tokens |
  | With the 45 library skills | 55 skills, 8 agents | about 3,031 tokens |

  A session with the 55-skill plugin listed 46 Legion skills to the model, each with its whole description. The other nine set `disable-model-invocation` and cost almost nothing.
- 15B-2. What limits quality is not the token count but the harness's skill listing budget. Claude Code gives the list of every skill on the machine 1% of the context window (`skillListingBudgetFraction`, default 0.01). Measured: 30,000 characters on a model with a 1,000,000-token window, which every current model here has; by the same ratio 6,000 on a 200,000-token window. When the list is over the budget Claude Code cuts descriptions: with the budget forced to 8,000 and to 12,000 characters, every Legion description reached the model as a word or two, and a skill cannot be chosen from that. The warning goes only to the debug log.
- 15B-3. The plugin carries all 55 skills (C10 item 15P-6). Two budgets replace the old row, both checked by `legion-dev check-budgets` on the source:

  | Budget | Limit | Now |
  | --- | --- | --- |
  | Skill listing: `legion:<name>` plus `description` and `when_to_use`, summed over the skills the model may load | at most 9,000 characters | 6,916 for 46 skills |
  | One skill's `description` plus `when_to_use` | at most 250 characters | longest 193 |

  9,000 is 30% of the 30,000 characters the harness gives by default, so Legion leaves seven tenths of the list to the machine's other skills. On this machine the other 27 skills take about 16,800 and the whole list is 23,692. 250 keeps each description to the use case, which the harness documentation asks to be put first. Nothing was shortened to meet these: the descriptions were inside both limits as written.
- 15B-4. The always-on cost reported by `claude plugin details` is at most 3,500 tokens, measured at each release and recorded in the plan. It is a measurement, not a build check: no workflow installs Claude Code.
- 15B-5. Because the list is shared with skills Legion does not own, `legion setup install` raises Claude Code's `skillListingBudgetFraction` to 0.05 (C10 item 15P-7). That gives a 200,000-token window the 30,000 characters a 1,000,000-token window has by default. Measured after the change: with 133 skills and 80,952 characters on the machine, no description was cut and no warning was logged; before it the same list was over budget.
- 15B-6 (corrects the last line under "Not verified"). Claude Code counts a skill the same wherever the manifest lists it from. The cost is the name and the description of each skill the model may load.
- 15B-7. Not verified: the listing on the Mac and the Dell, whose other skills are not known here. E14-67 adds the check: start one session with `--debug` and look for "Skill listing over budget" in its log.
