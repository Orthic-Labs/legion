# Delivery worker: how it was measured

`legion triage deliver` was measured on 30 and 31 December 2026 on Linux, against two other systems on the same 30 tickets and then alone on 32 more. The tickets came from a private product, so this folder holds totals and a manifest only.

## Method
- Each ticket had a frozen brief, its files and one check command. All systems had the same model, spend and time caps, 3 workers at a time and no GitHub access.
- For a past breakage the check ran the worker's test on the broken commit (it must fail by an assertion), on the fixing commit and on today's code (it must pass). For a fix it ran the test with and without the fix.
- A judge outside the workers' reach repeated each check in a clean checkout. Only that counts as a pass.
- Some of the 30 tickets could not be solved on Linux on purpose or by nature; the right answer there was "blocked".

## Results
Sonnet workers, 3 at a time, $4 and 20 minutes per attempt. "Pass" is an independent rerun: the test fails on the broken code and passes on the fixed code.

| 30 tickets, not all solvable | Legion + this worker | noodle | Pocock skills |
| --- | --- | --- | --- |
| Pass | 20 | 19 | 20 |
| False "done" | 0 | 1 | 0 |
| Times a person had to act | 0 | 21 | 1 |
| Wall time | 48 min | 120 min (94 without the judge's mistakes) | 55 min |
| Cost, list price | $12.32 | $13.57 | $14.01 |

| 32 tickets, screened to be solvable | Legion + this worker |
| --- | --- |
| Pass | 31 |
| False "done" | 0 |
| Blocked | 1, probably avoidable |
| Wall time, cost | 50 min, $10.98 |

Landing job: the 51 passes were moved onto current code by the same worker and reviewed by a second one. 10 were already covered on main, 1 was left out as a weak test, 40 are in 5 open pull requests. 18 attempts, $11.24, about 2 hours. My wrong file list blocked 3 tickets once.

## Caveats
- One run per system, on Linux; the worker was written for this workload. The lead over the Pocock skills is within what one run can show.
- A pass is not "ready to merge". Before landing, a review found a real defect in one of the fixes and an incomplete answer in another, two passing tests that could not fail on today's code, and one that did not test the state it names. Only Legion's results were reviewed for this.
- Each test was rerun once. Put together in one program, some then failed at random.
- The full evidence holds private source, so it is not here. [`docs/delivery-2026-12-31/MANIFEST.tsv`](https://github.com/Orthic-Labs/legion/blob/bench/delivery-worker/docs/delivery-2026-12-31/MANIFEST.tsv) lists its 2,253 entries with sha256 and size. The files are in the private repository bogusyogi/prana, branch `bench/evidence`, commit `e9253bfa4`.

## Manifest
`MANIFEST.tsv`: sha256, bytes, path, source branch and source commit of every file of the full evidence. It is in the private repository bogusyogi/prana, branch `bench/evidence`, commit `e9253bfa4`. Someone with access can check the copy there against this list. Outsiders cannot check the results from this folder.
