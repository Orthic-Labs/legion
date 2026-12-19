---
name: designer
description: "Design, build, restyle or critique a screen, page, component, dashboard, slide, ad, print piece or motion, checked rendered at real sizes."
allowed-tools: ["Bash(legion designer *)"]
metadata:
  legion:
    domain: design
    tier: domain
    triggers: ["make it look good", "redesign this", "polish the UI", "critique this page"]
    version: 1.0.1
    effects: [source-read, artifact-write]
    host_requirements: [banana-image, web-search, legion, lg-designer]
    phone_capable: false
---

# Designer

PRIMARY_DELIVERABLE: Rendered design artifact.
SPECIALIST_REFS_MAX: 1 (optional extras beyond REQUIRED_READS)
CHILD_AGENTS_MAX: 0
EXTERNAL_REQUESTS_MAX: 3 (web-search fact checks; brand-channel page and asset fetches; public asset downloads)
MAY_ADD_TASKS: NO
MAY_CALL_SKILLS: brand (branded or customer-facing), qa (rendered evidence), writing (copy handoff), audit-visual (coverage)
REQUIRED_READS:
- The selected branch's GUIDE and every input it names
- `../_shared/parametric-design.md` for visual direction; `../_shared/anti-slop.md` for prose
- The platform reference (`references/website.md`, `app.md`, `native-app.md`) when a platform is named
- `references/manual.md` for mixed, production, unfamiliar or non-trivial work
- `engine/reference/critique.md` for critique; `references/visual-qa-capture.md` for rendered evidence; `references/animations.md` for motion
PRECEDENCE: The selected specialist's REQUIRED_READS override this budget; exploration may omit completion work only when the user asks for exploration or a draft.
TERMINAL: Rendered acceptance proven.

Load `/brand` when branded. Pick exploration for explicitly rough work, deliverable for a finished standalone artifact, ship for production; a one-shot request is not exploration. Route with the table in `references/manual.md` (Route). Tools: `legion designer detect|design-gate|open-for-review|live`.

## Core (every mode)

1. **Brief first:** one job, audience, platform and sizes, real content (no lorem ipsum or invented claims), brand source, required states, accessibility floor, definition of done.
2. **Read the branch:** open the GUIDE and REQUIRED_READS before the first edit. Skipping the GUIDE is the failure this skill exists to prevent.
3. **Reuse before inventing:** existing tokens, components and patterns first.
4. **One exemplar, then scale:** finish one section or screen, look at it, then do the rest.
5. **Look at it:** render each changed surface at target sizes (mobile and desktop for web) and real states (empty, loading, error, long text, hover, focus). Fix, look again. Unrendered is not done.
6. **Critique separately**, as a critic: hierarchy, spacing, type pairing, contrast, alignment, overflow, clipping, generic "AI look". List findings, fix, re-render.
7. **Quality floor:** mobile-responsive, visible focus, reduced motion, WCAG AA text contrast, no clipped labels, no layout shift on load.

Exploration may stop at step 4 at the requested fidelity; deliverable and ship need all seven. Coverage and regression evidence go to Audit Visual, functional checks to QA, identity creation to Brand Identity.

**Done means** a rendered capture of each changed surface at target sizes, the critique with fixes, and the files changed. Without both, report partial, never done.

## Approval and access

Working-tree edits need no approval; publishing, deploying, or replacing a live site's assets needs the user's yes. Logins and keys stay in the host vault, never in chat, files or URLs (`references/manual.md`, Approval and access).
