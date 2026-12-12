---
name: research-domain-technical
description: Internal Research technical route; never a catalog entry.
---

# Technical domain

Loaded when `ResearchRoute.domain` is `technical`. It covers questions about what a library,
protocol, tool or repository does, and comparisons between codebases. It adds evidence rules to the
route contract and bypasses none of it. When the synthesis must decide an architecture, Research
supplies the evidence and Architect owns the decision.

## Four states of a capability

Record every capability claim in exactly one state, and never promote one to the next without the
evidence that state needs.

| State | Evidence that admits it |
| --- | --- |
| `documented` | A passage in the project's own documentation, README or changelog, with its date or version. |
| `implemented` | The code path located at a pinned commit: file, symbol and line. |
| `tested` | A test in the repository that exercises the path, named, at the same commit. |
| `released` | A tagged release, published package version or changelog entry that contains the commit. |

A README sentence is `documented` only. Code on the default branch is `implemented`, not `released`.
A pinned commit proves nothing about what a hosted service runs.

## Pin before reading

Record the repository, the branch, the full commit and the retrieval date for every codebase, and
the exact version for every package and document. A claim with no pin is a lead.

## Trace, do not skim

For each capability that matters to the decision, follow one real path: entry point, policy or
permission check, core logic, effect, result and failure handling. Name the modules and symbols on
the path. A feature that exists as a flag, a type or a stub with no path to an effect is recorded
as `documented` or as absent, with the locator that shows it.

## Absence needs a search record

"X does not support Y" is admitted only with the searches that support it: the terms, the paths and
the commit searched. Otherwise write `not found in <scope>`, which is a statement about the search,
never about the project.

## Comparing codebases

- Choose dimensions from the frozen decision: the capabilities the user's system needs, failure
  semantics (what happens on a crash, a timeout, a retry, a partial write), resource cost,
  extension points, and operational burden. A generic feature matrix is not a comparison.
- Fill every cell with a state from the table above and a locator. An empty cell is `unknown`,
  and `unknown` is never rendered as "no".
- For anything proposed for reuse, name the exact donor modules and symbols, the licence and its
  obligations, the dependencies it drags in, and what must change to fit the receiving
  architecture. Adaptation cost is part of the finding.
- Compare like with like: the same version class (released against released), the same platform,
  and the same configuration where one is material.

## Benchmarks and performance claims

A number is evidence only with its workload, data size, hardware, version, configuration and date,
and only against another number produced under the same conditions. A vendor's own benchmark is
`documented`. If the conditions are not comparable, report both numbers separately and say that
they do not compare.

## Sources

Primary: the source at a pinned commit, the project's documentation, specifications, release notes
and issue tracker. Commentary (blog posts, forum threads, model-generated comparisons) is a lead to
a primary source and is cited as commentary when it is all there is. Copies of one announcement
count once.

## Return

The pinned sources; the capability table with states and locators; the traced paths; searched
absences with their search records; reuse candidates with licence and adaptation cost; open
questions with the next probe; and what was not examined.
