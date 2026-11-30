---
name: designer
description: "Use whenever a screen, page, component, dashboard, slide, ad, print piece or motion is being designed, built, restyled or judged for how it looks and feels: \"make it look good\", \"redesign this\", \"polish the UI\", \"critique this page\", a new landing page, or any frontend UI edit. Produces a rendered result checked at real sizes plus a separate critique. Rendered-state coverage evidence goes to audit-visual; identity systems to brand-identity."
kind: capability
capabilityClass: domain
discoverability: public
domain: design
operations:
  - analyze
  - decide
  - produce
  - evaluate
effects:
  - source-read
  - artifact-write
hostRequirements:
  - banana-image
  - web-search
  - legion
---

# Designer

PRIMARY_DELIVERABLE: Rendered design artifact.
SPECIALIST_REFS_MAX: 1 (optional extras beyond REQUIRED_READS)
CHILD_AGENTS_MAX: 0
EXTERNAL_REQUESTS_MAX: 3 (web-search for fact checks; official brand-channel page and asset fetches; public asset-library downloads)
MAY_ADD_TASKS: NO
MAY_CALL_SKILLS: brand (brand code known or customer-facing output), qa (rendered evidence), writing (copy handoff), audit-visual (coverage evidence)
REQUIRED_READS:
- The selected branch's GUIDE (routes below), including every input that GUIDE names
- `../_shared/parametric-design.md` for any visual direction work
- The platform reference (`references/website.md`, `app.md`, or `native-app.md`) when a platform is named
- `../_shared/anti-slop.md` for any prose output (microcopy, copy)
- `references/manual.md` for mixed, production, unfamiliar, or non-trivial work requiring candidate comparison
- `engine/reference/critique.md` for qualitative critique; load `references/visual-qa-capture.md` when rendered evidence is needed
- `references/animations.md` when a critique assesses motion; platform-specific motion guidance remains canonical for design/implementation
PRECEDENCE: The selected specialist's REQUIRED_READS override this router's budget; exploration mode may omit completion work only when the user explicitly asks for exploration or a draft.
TERMINAL: Rendered acceptance proven.

Load `/brand` when branded. Choose exploration for explicitly rough work, deliverable for a finished standalone artifact, or ship for production work. A one-shot request does not imply exploration.

- Web or app: `specialists/surface-design/GUIDE.md`, then `references/website.md`, `app.md`, or `native-app.md`.
- Static or print: `specialists/static-creative/GUIDE.md`.
- Craft command: `engine/GUIDE.md`, then one matching command reference.
- Slides or motion render: `engine/huashu/GUIDE.md`.
- Motion: `specialists/motion/GUIDE.md`; glass: `specialists/glass/GUIDE.md`; illustration direction: `specialists/illustration/GUIDE.md`.

## Core (mandatory, every mode)

1. **Brief first.** Freeze in a few lines: the surface's one job, audience, platform and sizes, real
   content (never lorem ipsum or invented claims), brand source, states that must exist, accessibility
   floor, and what "done" looks like. Load `/brand` when branded.
2. **Read the branch.** Open the one GUIDE above plus its REQUIRED_READS before the first edit. Loading
   this file and skipping the GUIDE is the failure this skill exists to prevent.
3. **Reuse before inventing:** existing tokens, components and patterns in the codebase come first.
4. **One exemplar, then scale.** Build one section or screen to finished quality, look at it, then do
   the rest.
5. **Look at it.** Render and inspect every changed surface at its target sizes (at least mobile and
   desktop for web) and in its real states (empty, loading, error, long text, hover, focus). Fix what one
   look shows before looking again. A design not seen rendered is not done.
6. **Critique separately.** After building, review against the brief and the craft rules in the GUIDE as
   a critic, not the author: hierarchy, spacing rhythm, type pairing, contrast, alignment, overflow and
   clipping, generic "AI look" patterns. List findings, fix them, re-render.
7. **Quality floor, unannounced:** responsive to mobile, visible keyboard focus, reduced-motion respected,
   text contrast at WCAG AA, no clipped labels, no layout shift on load.

Ceremony scales with the mode: exploration may stop at step 4 at the requested fidelity; deliverable and
ship modes need all seven. Route rendered-state coverage and regression evidence to Audit Visual,
functional checks to QA, identity creation to Brand Identity.

**Done means** a rendered capture of each changed surface at target sizes, the critique with what was
fixed, and the files changed. Without the capture and the critique, report the work as partial; never
as done.

## Approval and access

- **Approval:** Designs and code edits in the working tree need no approval. Publishing, deploying, or replacing a live site's assets needs the user's yes.
- **Access:** Name the account or connection used for each step (for example the Search Console property, the ad account, the X account, the mailbox). Logins, passwords, API keys and tokens stay in the host's vault, password manager or secret store; never ask for them in chat, never print them, never put them in files or URLs. If a needed connection is missing, say which one and continue with what does not need it.
