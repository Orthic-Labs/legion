# Boundary contracts

Loaded by `architect` when a design adds or changes a boundary: a process, service, IPC, storage,
queue or public interface, or anything two owners depend on. Answer each question that applies in
the design; write `not applicable` with a reason for the rest. An unanswered question is an open
decision, and the design is not frozen while one is open.

## Authority and state
- Who is the single writer of each piece of state, and who may only read it?
- What is the source of truth after a disagreement between two copies, and how is the other repaired?
- Which states exist, which transitions are legal, and which state is terminal? What does a reader
  conclude from a missing, partial or unreadable record? It is never "finished".

## Calls and effects
- For each operation: inputs, outputs, every error the caller must distinguish, and which errors
  are safe to retry.
- Is the operation idempotent? If so, by what key, for how long, and what does a repeat return?
- When a call times out or the connection drops, the effect is unknown. How does the caller find
  out what happened before it acts again? An irreversible effect is never retried blind.
- What is delivered at most once, at least once, or exactly once in effect, and what makes that true?
- Ordering: is it guaranteed, per what key, and what happens to a late or duplicated message?

## Time
- Which clock decides expiry, ordering and timeouts: wall clock or monotonic, and whose?
- What breaks if two machines disagree about the time by seconds, or a clock steps backwards?
- Every wait has a deadline, and the deadline is shorter than the caller's own.

## Concurrency and ownership
- What stops two actors from doing the same work at once: a lock, a lease, a compare-and-swap?
- If it is a lease, what stops a holder that paused past its expiry from writing after a successor
  took over? Name the fencing value the writer must present and where it is checked.
- What is the unit of cancellation, who may cancel, and what state is left behind when cancellation
  lands between two steps?

## Load
- What bounds every queue, buffer and in-flight count? What happens at the bound: reject, shed,
  block the producer?
- How does a slow consumer signal its producer, and what does the producer do with that signal?
- What does a retry storm look like here, and what caps it (budget, backoff with jitter, breaker)?

## Failure and restart
- For a crash at each step between "received" and "effect recorded": what is on disk, what does
  restart do with it, and is any effect lost or doubled?
- What is written before the effect, and what after? Which one is authoritative at recovery?
- How does an operator see that the boundary is unhealthy, and what single fact tells them why?

## Versions and compatibility
- Can the old and the new version run at the same time during rollout? Which side upgrades first?
- What does an old reader do with a field or variant it does not know, and an old writer with a
  reader that requires one?
- What is the rollback, and is data written by the new version readable after it?

## Trust
- What crosses from a less trusted side, and where exactly is it validated and bounded?
- Which side authorises the effect? A check that exists only in a prompt, a client or a caller's
  good behaviour is not a check.

## Proof
Map each answer that the design depends on to the test or check that would fail if it stopped being
true. An answer with no such test is an assumption and is listed as one.
