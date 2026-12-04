# ADR: Scheduled-task prompts are not human-typed text

Date: 2026-12-04
Status: Accepted
Source: `engine/bins/legion-hook/src/transcript.rs`, the `NOT_HUMAN` list (entry `"<scheduled-task"`)

## Decision

A stored scheduled-task prompt that fires as a user turn is not text a person typed. The hook must not count it as a standing order.

## Evidence

The comment that sat above the `NOT_HUMAN` list read:

> "A scheduled task's stored prompt fires as a user turn; it was once recorded as a standing order Adrian "typed" (order #92, 2026-11-30)."

The reason is not visible in the code: the `"<scheduled-task"` prefix looks like any other host-sent record, so a later reader could remove it as redundant and reopen the mis-recorded order.
