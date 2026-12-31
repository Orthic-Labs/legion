# Delivery V5 offline benchmark

This fixture set measures Workorder planning quality without model calls,
network access, worker execution, repository writes, or production effects.

Load `fixtures.json` with `internal/deliverybench.Load`, adapt each planner
output to `deliverybench.Plan`, then call `ScorePlan` for each fixture and
`CompareWithMeta` for the run report. Keep the fixture file frozen while
comparing arms. A fixture oracle is an acceptance boundary, not a claim that
every real repository has the same dependency shape.

The offline CLI accepts normalized plans and matched-run metadata:

```text
legion delivery-bench score --fixtures fixtures.json --plans baseline-plans.json --meta baseline-meta.json
```

It returns `0` only when every fixture passes, `1` when scoring finds a
qualification failure, and `2` for malformed input or mismatched fixture
revision. It prints one JSON report and never invokes a model, network, worker,
repository command, or production delivery path. See `PROVENANCE.md` for the
frozen example inputs and their limitations.

The report keeps safety and efficiency separate.

- `missed_dependencies` and `ownership_conflicts` are safety failures.
- `requirements_covered` catches decomposition loss.
- `unnecessary_serialization` and `repeated_touches` measure avoidable work.
- `fairness.blocked_independent` measures whether ready independent orders were
  held behind unrelated work.

These categories map to V5 §§2, 6, 7, 8, 9, and 10: preserve requirements,
verify dependency edges, keep ownership exclusive, retain an independent ready
frontier, and report reproducible matched-arm evidence. The fixture scorer is a
qualification instrument for those properties. It is not a replacement for
source verification or Gate's native dependency information.

For a paired run, freeze fixture revision, model/host, permissions, context,
token and wall limits before collecting plans. Use the same planner input for
each arm. Report every attempt, retry, exclusion, candidate result and
qualified result. Scores do not establish production completion or release
authority.
