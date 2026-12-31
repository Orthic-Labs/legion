---
name: workorder
description: Turn an approved code-change plan or issue set into a frozen, independently verifiable execution graph.
argument-hint: "<approved plan or issue selection>"
metadata:
  legion:
    domain: engineering
    tier: always
    triggers: [workorder, work order, decompose implementation, prepare delivery]
    roles: [legion, arcane]
    version: 1.0.1
    effects: [source-read, artifact-write, process-exec]
    host_requirements: [blueprint-graph, lg-files, lg-task]
    phone_capable: false
---
# Workorder

Workorder prepares work. It does not edit product files, dispatch workers, merge changes, close
issues, publish, install, or grant authority.

For code changes, query `/blueprint graph` at the exact base commit before decomposition. Record the
repository graph generation, revision, freshness, coverage and omissions. Verify uncertain edges by
reading declarations, call sites, manifests, tests, generated inputs and Gate's native workspace
inputs. A missing, stale, unsupported or unavailable graph is a typed limitation. It never proves
independence. Continue independent work only when its scope is established. Hold uncertain orders
with a precise release condition.

Write a separate execution graph. Every order has a stable ID, immutable revision, one coherent
outcome, source requirements, exact base, read and write scopes, target, acceptance checks, required
milestone, resource envelope and evidence references. Map every requirement exactly once or record
why a shared order covers it. Give each file one implementation owner for the whole graph. Ordered
writers are still one owner, never a sequence of workers handing the file to each other. Reject
cycles, unknown predecessors, uncovered requirements, unsafe path aliases, and scope conflicts.

Merge tightly coupled changes when one order can prove the complete behavior. Recut around an
interface, ownership or behavior boundary when that produces independently passing orders. A
breaking interface change must keep existing consumers passing, be combined with required consumer
changes, or be staged as an approved migration. Never leave a prerequisite waiting for a change that
only its blocked successors can make.

The graph names `ready`, `waiting` and `held` orders with reasons. A successor becomes ready only
after its exact predecessor revision reaches the required integrated milestone on a base containing
that predecessor. Arcane owns deterministic dispatch from this frozen graph. It makes no model call
and no live Blueprint query to rediscover dependencies during dispatch, retry or restart.

On every base advance, compare changed paths, renamed paths, manifests, target configuration,
generated inputs and new references with frozen evidence. Revalidate only affected orders and edges.
If impact cannot be bounded, expand to the smallest demonstrably safe scope. Preserve unrelated
leases, receipts, budget and eligibility.

For non-code writing or administrative work, Blueprint is optional and may be skipped. `/workorder`
still returns a versioned graph or an explicit refusal. A plan, graph or worker message never proves
implementation. Independent mechanical checks and target qualification establish completion.
