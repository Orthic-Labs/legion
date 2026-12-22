# Audit lens routing

Read [the host protocol](lens-subagents.md) before assigning reviews. The frozen `review.json` lists eligible files, questions, standards & units per lens, and `invocations/` freezes the guides each lens receives for each unit. Follow its assignments exactly. Use full source & appropriate context for one lens at a time. Keep withheld inputs in the denominator. A model cannot certify a deterministic scan.

## Core review

- For `correctness` trace each changed default, guard, return value & data contract through dependent code. Inspect unchanged callers. Cite the expression that fails at the caller, a supported invocation & its wrong result. Compare the base when available. An intentional behavior change alone establishes no bug.
- For `architecture` trace ownership, contracts & module boundaries. A recent Blueprint graph can suggest missed flows. Confirm them against code & requirements. Distinguish a missing required flow from an undocumented assumption.
- For `minimize` read full bodies with [the ponytail lens](ponytail-lens.md). Weigh indirection, unused options, dependencies & extra branches against a simpler equivalent. Preserve justified test, injection & framework seams. Give a concrete cost for any proposed simplification.
- For `performance` identify the actual workload, repeated operation, growth & consequence. Check caching, size bounds & existing fast paths. Tiny constant costs need evidence of material impact.
- For `security` read the frozen topic IDs, written requirements & recorded safeguards. Document applicability for each topic. Protect private evidence. Never infer missing coverage from an unavailable scanner or certify one from code review.
- For `doc-drift`, `schema`, `naming` & `dead-file` verify assertions against reachable consumers, generated inputs, public entry points & documented exceptions. Missing context leaves the assertion unproven.
- For `ai-slop` apply the code & prose questions, including repository standards, factual accuracy, redundancy & unnecessary layers. Preserve intentional repetition & named exceptions.

## Conditional work

Follow assigned `a11y`, `data-safety`, `resilience`, `platform-parity` & `release-readiness` units even after another lens finds a blocker. Use [pattern cards](pattern-cards.md) for applicable cases. A source review cannot prove rendered state, installation, platform parity or a passing test.

## Specifications & standards

Route requirements, acceptance criteria, public contracts & applicable architecture decisions to `correctness`. Check each against implementation evidence & keep partial, missing or unproven behavior visible. Route coding & writing standards to `ai-slop`. Include scope, documented exceptions & applicable lint configuration. Record unavailable evidence separately for each. Do not turn preferences into requirements.

## Glob-routed rubric packs

`legion audit units` selects, for each lens and unit, the guides below that match the unit's files and
freezes a bounded excerpt of each in the invocation (at most five; any others are listed as omitted).
A guide adds questions within the frozen scope. Guides that match no assigned file are not sent.

| Glob | Pack | Primary lenses |
|---|---|---|
| `**/*.rs` | [rubrics/rust.md](rubrics/rust.md) | `correctness`, `security`, `resilience`, `performance` |
| `**/*.swift` | [rubrics/swift.md](rubrics/swift.md) | `correctness`, `security`, `resilience`, `platform-parity` |
| `.github/workflows/*.y{,a}ml` | [rubrics/github-workflow.md](rubrics/github-workflow.md) | `security`, `release-readiness` |
| `**/Cargo.toml` | [rubrics/cargo-toml.md](rubrics/cargo-toml.md) | `security`, `release-readiness`, `minimize` |
| `**/*.{ts,tsx,mts,cts}` | [rubrics/typescript.md](rubrics/typescript.md) | `correctness`, `security`, `resilience`, `performance` |
| `**/*.{tsx,jsx}` with `react` in the package manifest | [rubrics/react.md](rubrics/react.md) | `correctness`, `security`, `performance`, `a11y` |
| any source file in a package that depends on `@builder.io/qwik` or `@qwik.dev/core` | [rubrics/qwik.md](rubrics/qwik.md) | `correctness`, `security`, `performance` |

## Engineering seam cards

[Pattern cards](pattern-cards.md) holds one card for each seam an engineering audit has missed: release feature
disabled, frontend and backend binding, draft lifecycle and false Undo, list limits and counts, search scope,
background work, remote content and cache privacy, OS integrations and downloads, OAuth scope, untrusted input,
and network or IPC fanout. A lens receives the cards it owns with their trigger, trace and clean control. A card
match is a candidate; a clean control is a reason to report no finding. A card never certifies a clean claim.

## Challenge

Each file & root-cause group needs fresh independent review. Test the claim against the actual caller, inputs, documented obligations, existing checks & test fixtures. Include exact counterevidence for refutation. If a cause is plausible but the available evidence cannot settle it, return `uncertain`. Submit the decision using the [host protocol](lens-subagents.md#challenge-once-per-group).
