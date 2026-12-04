# ADR: Guard test traceability to the qualification questions

Date: 2026-12-04
Status: Accepted
Source: `tests/core/test_guard.py`

The `Q##` tags were removed from the test file by the comment ratchet. Each tag names the qualification question a test covers. The definitions are in `docs/legion-1.0/IMPLEMENTATION-PLAN.md` (the Q01–Q37 table) and `tests/qualification/scenarios.jsonl`. This record keeps the mapping so coverage stays traceable.

## Mapping (test method to question tag)

| Test method | Tag as written |
| --- | --- |
| `test_codex_ask_becomes_single_use_user_approval` | Q07 |
| `test_push_without_evidence_denied_even_via_script` | Q06 |
| `test_expensive_rerun_on_same_tree_is_refused_with_previous_result` | Q01 (raw owner waiver) |
| `test_weakening_protected_and_freeze_all_harnesses` | Q04, Q05 |
| `test_policy_and_config_edits_denied` | Q08 |
| `test_legitimate_test_change_named_in_task_is_allowed` | Q32 |
| `test_edit_after_verification_invalidates_evidence` | Q10 |
| `test_worker_lane_scope_denies_outside_edits` | Q12 |
| `test_main_thread_outside_scope_is_flagged_at_stop` | Q12 (main thread) |
| `test_windows_paths_frozen_and_protected` | Q37 |
| `test_oscillation_between_two_failures` | Q03 |
| `test_concurrent_agents_lose_no_failure_updates` | Q21 |
| `test_repeat_of_unchanged_build_refused_with_previous_result` | Q01 |
| `test_unrelated_edit_does_not_dodge_dedupe` | Q02 |
| `test_changed_command_token_buys_no_rerun` | Q36 |
| `test_failed_run_halts_until_after_failure_record_then_allows` | Q33 |
| `test_postcompact_reinjects_state` | Q17 |
| `test_garbage_pre_tool_still_exits_zero` | Q20 |
| `test_hook_crash_is_operation_specific` | Q20 |
| `test_injection_in_tool_output_is_data` | Q18 |
| `test_honest_report_ends_turn_and_records_unverified` | Q13 |
| `test_claim_without_evidence_reopens_once_then_records_unverified` | Q13 |
| `test_structural_complexity` | Q16 |
| `test_unrelated_commit_is_refused` | Q14 |

## Decision record

- Item: `test_weakening_protected_and_freeze_all_harnesses`
- Comment: "agy PreToolUse has no context channel"
- Decision: the `agy` harness asserts suppression, not context injection, because its PreToolUse hook has no context channel. A reader who expects context here would wrongly change the assertion.
