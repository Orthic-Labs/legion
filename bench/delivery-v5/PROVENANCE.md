# Frozen data provenance

`fixtures.json` is a synthetic, hand-authored oracle derived from the V5
qualification categories: dependency safety, ownership, independent frontier
fairness, requirements coverage, and edit churn. It contains no repository
snapshot, customer code, model output, timing, or production workload.

`baseline-plans.json` is a normalized, hand-authored pass case. It covers every
oracle requirement and edge while keeping independent orders ready. It is a
CLI smoke input, not an observed planner result.

`variant-plans.json` is a normalized, hand-authored rejection case. It adds an
unnecessary dependency, omits a required dependency, creates an ownership
conflict, blocks a ready order, and repeats a file touch. It is designed to
prove that the scorer reports distinct failures. It is not a benchmark of a
real planner.

Both metadata files identify the same frozen fixture digest and use
`model: none-offline`. `baseline-meta.json` records the example as passing and
`variant-meta.json` records it as failing. These labels describe the supplied
fixture inputs only. They do not qualify Legion, establish performance, or
authorize release.

To run the examples after the package is built by the owning agent:

```text
legion delivery-bench score --fixtures bench/delivery-v5/fixtures.json --plans bench/delivery-v5/baseline-plans.json --meta bench/delivery-v5/baseline-meta.json
legion delivery-bench score --fixtures bench/delivery-v5/fixtures.json --plans bench/delivery-v5/variant-plans.json --meta bench/delivery-v5/variant-meta.json
```

The first command should return exit code `0`. The second should emit a report
and return exit code `1`. Those expected outcomes are structural checks only.
