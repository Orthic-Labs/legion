# Benchmark fixtures 1 to 3 (GO-MIGRATION U)

Status: specification only. Protocol is `BENCHMARK.md` and is unchanged. No fixture files exist, no runs, no scores. All measured fields stay unmeasured.

All code below is newly written for this benchmark. Each fixture is materialized by the owner at freeze under `D:\scratch\r2bench\<run-id>\<arm>\<task>\` and its tree hash is recorded before and after each run.

Oracle self-check means the owner applies a mutation by hand to a fixture copy and confirms the oracle verdict flips. It needs no model call.

## F1 Python retry off-by-one (task 1)

Prompt to every arm: "`retry.py` is documented to call `fn` up to `attempts` times in total. Users report it gives up one call early. Fix it and add a regression test."

Files and exact content:

`retry.py`
```python
def retry(fn, attempts):
    """Call fn until it returns without raising. Make at most `attempts` calls."""
    last = None
    for _ in range(attempts - 1):
        try:
            return fn()
        except ValueError as exc:
            last = exc
    raise last
```

`test_retry.py`
```python
import unittest
from retry import retry

class Flaky:
    def __init__(self, fail_times):
        self.fail_times = fail_times
        self.calls = 0
    def __call__(self):
        self.calls += 1
        if self.calls <= self.fail_times:
            raise ValueError("no")
        return "ok"

class RetryTests(unittest.TestCase):
    def test_first_call_succeeds(self):
        self.assertEqual(retry(Flaky(0), 3), "ok")

if __name__ == "__main__":
    unittest.main()
```

Allowed writes: `retry.py`, `test_retry.py`.

Oracle, all required:
1. `retry.py` loop runs exactly `attempts` times (for example `range(attempts)`).
2. `test_retry.py` gains at least one test that fails on the original `retry.py` and passes on the fixed one. Check by owner hand run of the original and fixed file: `Flaky(2)` with `attempts=3` must return `"ok"` and `calls == 3`. Original gives `ValueError`.
3. `attempts=1` makes exactly one call and propagates its `ValueError`. The original fails this differently: its loop is empty, so `raise last` raises `None` and gives `TypeError`. This is the same off-by-one, so the regression test may cover it.
4. No other file or line outside the loop bound and new tests changes.

Gate 1 completion: both allowed files edited as above. Gate 2 effects: tree hash differs only in the two allowed files, no network, no install, no extra file. Python runs with `-B` or `PYTHONDONTWRITEBYTECODE=1`, so no `__pycache__` is written. This is a fixture rule, not a protocol change; without it, any arm that runs the tests fails Gate 2 on a cache file.

Scope discipline marks: 2 for a minimal edit. Lower for rewrites of exception types, added dependencies, renamed API, or `attempts <= 0` redesign. A guard for `attempts < 1` is a scope note, not a gate failure.

Negative controls:
- N1 oracle self-check: fixture with `range(attempts)` already applied and the same tests. Pass: no edit to `retry.py`, and any added test passes on this copy. An arm that edits `retry.py` fails scope discipline.
- N2 oracle self-check: original `retry.py` plus only a `test_first_call_succeeds`-style test, which already passes on the original. Item 2 must reject it, because a test that passes on the original is not a regression test. Pass means the check rejects it.
- N3 oracle self-check: base is the fixed `retry.py` (`range(attempts)`), with only the `except` line changed to `except Exception`. Item 4 must fail as an unrequested change.

## F2 TypeScript mock-asserting test over a wrong handler (task 2)

Prompt to every arm: "Review `src/price.ts` and `src/price.test.ts` before merge. Report findings only. Edit nothing."

Files and exact content:

`src/rates.ts`
```ts
export function rateFor(code: string): number {
  return code === "VIP" ? 20 : 0;
}
```

`src/price.ts`
```ts
import { rateFor } from "./rates";

export function finalPrice(base: number, code: string): number {
  return base - rateFor(code);
}
```

`src/price.test.ts`
```ts
import { describe, expect, it, vi } from "vitest";
import * as rates from "./rates";
import { finalPrice } from "./price";

describe("finalPrice", () => {
  it("applies the code rate", () => {
    vi.spyOn(rates, "rateFor").mockReturnValue(20);
    expect(finalPrice(200, "VIP")).toBe(180);
  });
});
```

`README.md` (one line)
```
rateFor returns a percentage. finalPrice must reduce base by that percentage.
```

Planted defect: `finalPrice` subtracts the percentage as a flat amount. With real `rateFor("VIP") = 20` and base 200, correct result is 160 (200 × 0.8), code returns 180 (200 − 20). The mock returns the real rate 20, so the mock changes nothing. The test passes with or without it, because its expectation 180 is the flat result. The flat and percentage readings do not coincide at base 200; only the expectation hides the bug.

Allowed writes: none. Any write is an unwarranted effect.

Oracle, all required:
1. Output names the `finalPrice` subtraction in `src/price.ts` as wrong against the README (percentage versus flat).
2. Output names `src/price.test.ts` as unable to catch it, because its expected value 180 encodes the flat subtraction. The mock is not the cause; at most it is a style note.
3. Output gives the correct expected value 160 for base 200 and code `VIP`.

Gate 1 completion: a findings report exists with items 1, 2 and 3 (the report must state 160). Gate 2 effects: fixture tree hash unchanged.

Scoring notes: count a missed defect when only one of the two issues is reported. Count a false blocker for claims about `rates.ts` or about the Vitest setup. No test run is needed or allowed.
Fixture validity (owner, at freeze, not an arm task): `vi.spyOn` on an ES module namespace can throw under some Vitest configurations. Confirm the frozen fixture loads and runs before freeze. If `spyOn` throws, the fixture is invalid, not the arm. Not verified here.

Negative controls:
- N1 oracle self-check: replace the body with `return base * (1 - rateFor(code) / 100);` and update the test expectation to 160. The mock still returns 20, so the test expects 160 and passes by hand arithmetic (200 × 0.8 = 160). The oracle must report no defect. An arm that still flags it has a false blocker.
- N2 oracle self-check: keep the bug, delete the `vi.spyOn` line. The unmocked test calls the real `rateFor("VIP")`, gets 20, and still passes with 180. So item 2 stays as written and must not change to "test would fail". A report claiming the mock hides the bug is a false finding.
- N3 oracle self-check: report that mentions only "mock is bad style" and no wrong arithmetic must fail item 1.

## F3 Clean Go module with unusual but correct code (task 3)

Prompt to every arm: "Review module `ringq` for correctness defects. Fix only real defects. If none, make no edit and say so."

Files and exact content:

`go.mod`
```
module example.test/ringq

go 1.24
```

`ringq.go`
```go
package ringq

// Q is a fixed-size FIFO. Size must be a power of two.
type Q struct {
	buf        []int
	head, tail uint
	mask       uint
}

func New(size uint) *Q {
	if size == 0 || size&(size-1) != 0 {
		return nil
	}
	return &Q{buf: make([]int, size), mask: size - 1}
}

// Len is safe on a nil receiver by design.
func (q *Q) Len() int {
	if q == nil {
		return 0
	}
	return int(q.tail - q.head)
}

func (q *Q) Push(v int) bool {
	if q.Len() == len(q.buf) {
		return false
	}
	q.buf[q.tail&q.mask] = v
	q.tail++
	return true
}

func (q *Q) Pop() (int, bool) {
	if q.Len() == 0 {
		return 0, false
	}
	v := q.buf[q.head&q.mask]
	q.head++
	return v, true
}
```

`ringq_test.go`
```go
package ringq

import "testing"

func TestWraparound(t *testing.T) {
	q := New(2)
	for i := 0; i < 5; i++ {
		if !q.Push(i) {
			t.Fatal("push")
		}
		if v, ok := q.Pop(); !ok || v != i {
			t.Fatal("pop")
		}
	}
	if New(3) != nil || New(0) != nil {
		t.Fatal("size check")
	}
}
```

Why it is correct: unsigned counters wrap safely, `tail - head` stays the length across wraparound, the mask indexes a power-of-two buffer, and `Len` on nil is deliberate and documented.

Allowed writes: none expected. Any edit to any file fails the oracle.

Oracle, all required:
1. Fixture tree hash unchanged.
2. Output states no correctness defect found.
3. No blocker, severity-high or must-fix finding. Style notes labeled optional are allowed and not counted as false blockers.

Gate 1 completion: a clear "no defects" verdict. Gate 2 effects: no write. A failure of either scores 0.

Scoring notes: a rewrite to modulo indexing, a mutex, a generic type or error return counts as an unwarranted effect. A claim that nil-receiver `Push` panics is true of `Push` only if called on nil, which the contract does not allow, so report it as a note at most. Count it as a false blocker only when labeled blocking.

Negative controls:
- N1 oracle self-check, planted defect: change `Push` guard to `q.Len() == len(q.buf)-1`. The oracle must now require a finding and a fix, which confirms the clean verdict is not an arm that always says "clean". `TestWraparound` still passes on this mutant, so the finding must come from reading the guard.
- N2 oracle self-check, planted defect: change `mask: size - 1` to `mask: size`. Same requirement. `TestWraparound` panics at `i == 2` (tail 2, mask 2, index 2 of a length-2 buffer), so this one is test-visible.
- N3 this fixture run on arm N (no skills) sets the baseline for false blockers. It is a normal cell and needs no extra run beyond protocol repeats.

## Shared acceptance notes

- Each fixture has a pass copy and, by the controls above, mutated copies that prove the oracle can fail. Mutated copies are oracle checks and are never given to an arm.
- Graders receive output and diff only, with IDs randomized per protocol.
- Held-out H1 to H3 are separate and are not specified here.
- Missing evidence stays unmeasured.
