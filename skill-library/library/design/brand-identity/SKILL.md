---
name: brand-identity
description: "Create, audit, evolve or apply a brand identity, guidelines, voice, logo direction or brand book; usage proofs only for a site or app."
metadata:
  legion:
    domain: design
    tier: domain
    version: 1.0.1
    effects: [source-read, artifact-write]
    host_requirements: [legion, lg-brand-identity]
    phone_capable: false
---

# Brand Identity

PRIMARY_DELIVERABLE: Identity decisions, assets, restrictions, & QA evidence.
SPECIALIST_REFS_MAX: 1
CHILD_AGENTS_MAX: 0
EXTERNAL_REQUESTS_MAX: 1
MAY_ADD_TASKS: NO
MAY_CALL_SKILLS: brand, audit-visual, research
TERMINAL: Identity decisions, assets, restrictions, & QA evidence exist.

1. Load `/brand` when an existing venture is named.
2. Freeze audience, promise, positioning, constraints, assets, production media, & required deliverables.
3. Read `references/manual.md` for identity creation, evolution, audit, or application.
4. Read the project's brand registry before the differentiation guard (`references/brand-registry.md` is its template; the consuming project owns the file); use `visual-reference-libraries.md` only when visual research is needed.
5. Define one signature identity mechanism before colors, type, marks, voice, & applications.
6. Create materially divergent directions when exploration is requested.
7. Test contrast, scale, reproduction, accessibility, platform fit, & banned defaults. Measure every text or accent color pair with `legion brand-identity contrast`, and check a whole palette with `legion brand-identity audit`; never record a ratio from memory. If `legion brand-identity` is unavailable, record the pair as UNVERIFIED.
8. Separate approved identity from exploration; never overwrite locked assets or rules.
9. Deliver decisions, tokens, assets, application examples, restrictions, provenance, & QA evidence.

## Approval and access

- **Approval:** Proposals need no approval. A request that names the action is the yes. Ask once before replacing approved assets, rules or files, or publishing them, when the request did not name that.
- **Access:** Name the account or connection for each step. Credentials stay in the host's vault, password manager or secret store; never ask for them in chat, print them, or put them in files or URLs. If a connection is missing, say which and continue with what does not need it.
