---
name: writing
description: "Use to draft, rewrite or edit prose a reader will receive: emails, posts, docs, proposals, copy, changelogs. Load before drafting."
metadata:
  legion:
    domain: writing
    tier: domain
    version: 1.0.1
    effects: [source-read, artifact-write]
    host_requirements: [media-production]
    phone_capable: false
---

# Writing

PRIMARY_DELIVERABLE: Prose artifact.
SPECIALIST_REFS_MAX: 1 (optional extras beyond REQUIRED_READS)
CHILD_AGENTS_MAX: 0 normally; 1 fresh-context Oracle for the document-coauthoring reader check
EXTERNAL_REQUESTS_MAX: 0
MAY_ADD_TASKS: NO
MAY_CALL_SKILLS: brand (branded output), designer (layout), social (distribution), marketing (strategy), seo (search intent, publish SEO), research (sourcing), ads (paid handoff), qa and audit-visual (rendered-page evidence), oracle and council (optional review)
REQUIRED_READS:
- The selected branch's GUIDE or reference (route table below)
- `../../_shared/anti-slop.md` for any prose output
- `../../_shared/parametric-design.md` for non-trivial pieces (see `references/manual.md`)
- `references/manual.md` for mixed work
PRECEDENCE: The selected specialist's REQUIRED_READS override this router's budget; draft mode may skip the edit pass only when the user says draft.
TERMINAL: Artifact meets brief & evidence limits.

Load `/brand` when branded. Route one deliverable with the job table in `references/manual.md` (## Route), which names the GUIDE or reference for each job.

## Core (mandatory, even for one line)

1. Freeze before drafting: reader, the one thing they should do or know, channel, length, the facts you may use (with their source), voice or brand, and what must not be said.
2. Open the branch GUIDE and `../../_shared/anti-slop.md` before the first draft.
3. Use only supplied or sourced facts. Never invent quotes, numbers, testimonials, customers, results or product claims; mark a needed fact you lack as `[need: …]`.
4. Lead with the point. Concrete beats abstract ("cut setup from 40 minutes to 4", not "streamlined"). Active voice, working verbs, short sentences that vary in length.
5. Edit pass, every time unless the user said "draft": cut throat-clearing openers, "it's not X, it's Y", forced triads, recap endings, filler (delve, leverage, robust, seamless: leads, not bans; keep a word that is exact, quoted or the user's own), and anything the reader already knows. End on the last concrete fact or the next action.
6. Return the text, the facts it relies on with sources, and any `[need: …]` gaps.

Remove generic openings, repetition, unsupported claims, rhythm monotony, & wrong-channel structure. Media production is a host capability, not a Legion skill; design goes to Designer, distribution to Social, strategy to Marketing. Do not infer operational procedures from audience roles (rule: `references/manual.md`, ## Boundaries).

## Approval and access

- **Approval:** Drafting is the job; sending is not. Never send, post, schedule or publish an email, DM, post or page, and never reply to a customer, without the user's yes for that specific message. Hand finished drafts back, or to Social or the host's send step after approval.
- **Access:** Name the account or connection for each step. Credentials stay in the host's vault or password manager; never ask for, print or file them. If a connection is missing, say which and continue without it.
