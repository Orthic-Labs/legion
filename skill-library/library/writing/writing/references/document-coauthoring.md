---
name: document-coauthoring
description: Guide collaborative writing of documentation, proposals, technical specs, decision docs, and RFCs through context gathering, section-by-section drafting, refinement, and fresh-reader comprehension checks.
---

# Document Co-authoring

Use for substantial structured documents. Three stages; skip what the brief already settles.

## Stage 1: context and gaps

Accept an information dump in any order: document type, audience, intended effect, template, constraints, sources. Then ask only the questions that are still unanswered. There is no question quota: a complete brief gets none. Keep assumptions visible and never invent stakeholder views, technical facts or evidence.

## Stage 2: iterative sections

Agree on a structure and start with the section that has the most unknowns. For each, state its purpose, name what is missing, offer alternatives where there is a real choice, draft, and revise surgically from the user's feedback. Cut redundant prose. Write summaries after the sections they summarize are stable. Re-read the whole document for gaps, contradictions, repetition and unsupported claims.

## Stage 3: fresh-reader check

When readers lack the authors' context, test 5 to 10 real reader questions against only the written document. On a consequential document, use one fresh read-only reader (`oracle`) with no conversation history or other sources; this creates no new user chat. Otherwise give the user this prompt to run in a fresh conversation:

> Read only the document below. Answer these reader questions using its content. For each answer, quote or point to the supporting section; mark anything the document does not answer. Then list ambiguous terms, assumed background, contradictions, and decisions a reader cannot recover. Do not fill gaps from outside knowledge.

Use questions that test the document's purpose, key decision or recommendation, rationale, implications, and next steps. Fix gaps that affect understanding, then repeat the check on affected questions. Report unresolved questions instead of implying the document passed. For low-stakes or short documents, skip this check unless requested.
