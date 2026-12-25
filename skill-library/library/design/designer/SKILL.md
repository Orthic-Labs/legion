---
name: designer
description: "Design, build, restyle or critique a screen, page, component, dashboard, slide, ad, print piece or motion, checked rendered at real sizes."
allowed-tools: ["Bash(legion designer *)"]
metadata:
  legion:
    domain: design
    tier: domain
    triggers: ["make it look good", "redesign this", "polish the UI", "critique this page"]
    version: 1.1.0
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
- `../../_shared/parametric-design.md` for visual direction; `../../_shared/anti-slop.md` for prose
- The platform reference (`references/website.md`, `app.md`, `native-app.md`) when a platform is named
- `references/manual.md` for mixed, production, unfamiliar or non-trivial work
- `engine/reference/critique.md` for critique; `references/visual-qa-capture.md` for rendered evidence; `references/animations.md` for motion
PRECEDENCE: The selected specialist's REQUIRED_READS override this budget; no mode or specialist lowers the tier.
TERMINAL: Rendered acceptance proven.

Load `/brand` when branded. Route with the table in `references/manual.md` (Route). Tools: `legion designer detect|context`.

## Mode and tier (state both before the first edit)

Mode is the artifact's fate; a one-shot request is not exploration.

| Mode | Choose it only when | Ends with |
|---|---|---|
| exploration | rough options, a concept or a sketch was asked for | comparable work labeled exploratory; no production claim |
| deliverable | a finished, usable standalone artifact, one-shot included | rendered, critiqued, corrected, limits stated; no registry or deployment |
| ship | an integrated production surface changes or will | that surface's production procedure and checks; signoff and deploy stay separate |

Tier is depth, set by scope and impact, independent of mode; never lower it for convenience, and record why when it rises.

| Tier | Scope | Minimum |
|---|---|---|
| T0 corrective | one exact or known change | the scoped fix, render compared with the requirement; no forced alternatives, critic or research |
| T1 local | one component or local relationship | three or more cheap parameter studies; why the pick wins; relevant sizes and states |
| T2 material | screen, page or significant new surface | three or more comparable directions on two or more consequential axes, an independent critique before converging, in-context simulation, one rendered exemplar before scaling |
| T3 system | major launch or app-wide visual work | T2 plus multi-axis directions, precedent transfer limits, familiar/novel choices, broad states, a regression record |

A rough request on a significant surface is exploration/T2: fidelity drops, reasoning does not. If three directions are not possible, name the constraint.

## Core (every mode)

1. **Brief and preserve.** User and job, audience, artifact, sizes or medium, required states, exact content and identity constraints, accessibility floor, finish. On an existing product list preserve / introduce / remove / uncertain / system debt, each with a source or screenshot; freeze what the task did not authorize. A local job mutates no shared token or unrequested screen. Open the branch GUIDE and REQUIRED_READS; reuse tokens, components and patterns first.
2. **Thesis and vector.** One sentence on what the viewer should notice or do, and why this subject earns this treatment. Name the parameters (hierarchy, layout, density, type, color and material, image role, motion, constraints) and split hard locks from preferences. Marketing only: claim, evidence, objections, action, copy that may be cut.
3. **Vary before recombining (T2/T3).** Vary elements (message order, composition, type hierarchy, imagery, interaction), then recombine. Color swaps, prose labels or one hierarchy in three skins do not count. One memorable move per direction; say what each reference transfers.
4. **Decide before polishing.** Drop what breaks a hard constraint, compare the rest pairwise on the brief's tradeoffs, record the pick and any material critic disagreement. Render one exemplar in context before repeating it.
5. **Look, correct, prove.** Inspect real pixels at target sizes and states (hover, focus, pending, error, empty, long text, reduced motion). Tie each rationale claim to source, rendered region and observation. No pixels: `visual unproven`.
6. **Stop deliberately** when hard checks pass, no major finding remains and another pass is unlikely to help (critique cycles: T0 0-1, T1 1-2, T2 2-3, T3 3-4). Missing proof or an unfixed major issue: report partial or blocked with the reason.

For T2/T3 the parent dispatches one read-only critic; with none available, self-critique and report independent critique as unproven. Keep hard checks, qualitative findings and measured outcomes apart: taste never averages away a broken flow. Quality floor: mobile-responsive, visible focus, reduced motion, WCAG AA contrast, no clipped labels or load shift. Coverage and regression evidence go to Audit Visual, function to QA, identity to Brand Identity, copy as the deliverable to Writing.

**Done means** mode and tier, a rendered capture of each changed surface at target sizes, the critique with fixes, and the files changed; otherwise partial. Receipt shape: `references/manual.md` (Receipt).

## Approval and access

Working-tree edits need no approval. A request that names the action is the yes. Ask once before publishing, deploying, or replacing a live site's assets when the request did not name that. Logins and keys stay in the host vault, never in chat, files or URLs (`references/manual.md`, Approval and access).
