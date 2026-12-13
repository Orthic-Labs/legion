# C09: Rust keep list

Status: frozen at tag `contracts-1.0.1`. Base: `ee742afb`.
Sources: `IMPLEMENTATION-PLAN.md` §3 (C09) and §4 (L09), `ARCHITECTURE.md` §11, `CAPABILITIES.md`, `MIGRATION-LEDGER.csv` (L09 rows), and the command wiring in `engine/bins/legion/src/cli.rs`.

The ledger's L09 rows are authoritative. Where this list and the ledger differ, the ledger wins, and the difference is listed under Not verified.

## Owner cutoff · #175 · 13 December 2026

On 13 December 2026 the owner directed removal of all Rust before qualification. Commit `aa43a0ee` removed the final 376 Rust files. Compare against `f5fa8d9d` for those paths or `9ae64ac9` for all 409 original files. Use `git show <revision>:<path>` for source & regression inputs. A deletion does not certify Go parity, host cutover or Z1. The cutoff supersedes the earlier keep list, pending hook removal & latency hold. Hook latency remains a qualification obligation.

## Earlier Go migration amendment · #175 · 13 December 2026

The generated L09 rows for `GO_RETIREMENTS` supersede the 1.0.1 keep list & the `m2_plugin_root.rs` edit in C09-R04. These are source retirements of an empty target, redundant provider wrappers & unused modules in unpublished crates. See [L09](../docs/provenance/retirements.d/L09.md#go-migration-175) for each disposition. The setup registry, hook binary, command entry points & fixtures remain live. Compiler confirmation & Go consumer qualification remain open.

## Shape: keep and delete entries

Each entry is a path or a directory prefix, with the ledger action.

| Group | Entries | Ledger action |
| --- | --- | --- |
| Commands kept | Listed in Rules, C09-R02 | `keep` (`edit` where marked) |
| Commands dropped | Listed in C09-R03 | `delete` |
| Dropped hook and MCP binaries | `engine/bins/legion-hook/` (last, C01-R09), `engine/bins/legion-mcp/`, `engine/bins/legion/src/apple_mcp.rs` | `delete` |
| Dropped crates and fixtures | `engine/crates/legion-harness/`, `migration/native-rust/`, `engine/assets/legion-plugin/` | `delete` |
| Dropped runtime modules | `engine/crates/legion-runtime/src/{wf_port,p7_host,p8_designer,p9_skills,l6_designer_checks}/` | `delete` |
| Kept data and tooling | `schemas/`, `bench/`, `evals/`, `qualification/`, `packs/`, `tests/fixtures/`, `tests/native-cli-characterization/`, `scripts/release/`, `scripts/cargo.sh`, `packaging/`, `manifest.json`, `switches.json` (edit), `references/` (except two L13 rows), `engine/` (xtask, toolchain, lint config), `engine/bins/legion-dev/`, `engine/crates/` (other crates) | `keep` (`switches.json` `edit`) |
| Moved | `skills/{audit,audit-fix,audit-visual}/` to `skills/engineering/`, with their sidecars | `move` |

## Rules

- C09-R01. The ledger's L09 rows are the keep and delete lists. A conflict is recorded under Not verified and goes to the lead.
- C09-R02. Commands kept, by module under `engine/bins/legion/src/commands/`: `apple` (all of it), `audit` with `audit_assurance` and `audit_runtime` (`audit` continue, gate and run-reasoning), `coverage`, `explain`, `fix`, `keys`, `languages`, `providers`, `report`, `research`, `rules`, `setup` (with `setup/freshness.rs`), `topology` (`inspect`, `targets`, `components`, `stacks` and `controls`, dispatched by `commands::topology::run_*` at `cli.rs` lines 1708 to 1712, with the `engine/crates/legion-topology/` crate), `verify`. `engineering.rs` is edited to keep only `quality`. `setup` is kept by the ledger's catch-all, and the base plan's keep list does not name it (defined here: it follows the ledger). `topology` is kept because the ledger records no retirement for it (IMPLEMENTATION-PLAN section 0).
- C09-R03. Commands dropped, each module and its directory deleted: `authority`, `bind`, `budget`, `catalog`, `completion`, `contract`, `daily` (file and directory), `decision`, `doctor`, `freeze`, `freeze_consumer`, `freeze_delivery`, `freeze_git`, `freeze_review`, `freeze_store`, `github_observer`, `governance`, `handoff`, `harness`, `hooks`, `host`, `host_runtime`, `init`, `mcp_config`, `minimize`, `nim_seat`, `plan`, `policy`, `review`, `run`, `schedule`, `script`, `skills`, `state`, `sweep`. Each has a CAPABILITIES row (C11).
- C09-R04. Tests deleted: `script_cli.rs`, `minimize_cli.rs`, `frozen_scope_cli.rs`, `plan_key_custody.rs`, `m1_vertical_slice.rs`. Tests edited to remove cases for dropped commands: `engineering_cli.rs`, `native_product_parity.rs`, `native_cutover_cli.rs`, `native_migration_paths.rs`, `cli_truthfulness.rs`, `m2_plugin_root.rs`.
- C09-R05. `legion comments` is retired. `rightkit-lint comments` from `@rightkit/lint` 0.2.0 counts, lists, strips and verifies comments under the no-comments ratchet, against `ci/comment-baseline.json` (L14 edits that file). The rule is in `docs/architecture/adr/2026-12-01-no-comments-in-code.md`.
- C09-R06. The `legion-hook` delete rows are applied last, after the measurement in C12 (C01-R09).
- C09-R07. The kept commands keep their output. `legion apple --help` and `legion audit` output are unchanged (the L09 done-when).
- C09-R08. A kept row that the compiler proves dead is handled by a ledger amendment (C01-R10). It is never deleted ad hoc.
- C09-R09. Only L09 compiles. Its build runs through CI after Class A passes on the exact commit.

## Example

```
engine/bins/legion/src/commands/hooks.rs,existing,L09,delete,,,command dropped (C09); successor in CAPABILITIES.md
```

Illustrative of the ledger row format. The row is real.

## Not verified

- Conflict, not settled: `IMPLEMENTATION-PLAN.md` §3 says "keep `audit` (+continue, gate, run-reasoning)". The ledger has `audit.rs`, `audit_assurance.rs` and `audit_runtime.rs` as `keep`. Whether `run-reasoning` lives in one of those files was not checked.
- `quality` is kept by `engineering.rs` and dispatched at `cli.rs:1695`. The plan's "Quality only" edit depends on the function being isolated there. Not checked.
- Whether the Rust build passes after the trim. Nothing has been compiled.
