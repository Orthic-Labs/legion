# ADR: Decisions in the designer engine scripts

Date: 2026-12-04
Status: Accepted
Source: `tools/designer/engine/scripts/`

Each entry gives the decision, the line it sat on in the file under the heading, and the comment's own words. The comments were removed from the code by the comment ratchet (`ci/comment-baseline.json`). Line-break joins in the quotes are shown as spaces. Restating comments, stale references to removed code (the jsdom path and older `skill/scripts/` paths), and the copyright and license headers are not listed here; the headers stay in code as the baseline `required` entry requires.

Excused shortcuts found in the same scripts are not decisions and are not recorded here; they are listed as draft issues in the commit report.

## `tools/designer/engine/scripts/detector/browser/injected/index.mjs`

### Extension mode is read from the script tag, not from the page

- Item: line 6
- Comment: "Detect extension mode via the script tag's data attribute or the document element fallback. currentScript is reliable for synchronously-executing scripts (which our IIFE is)."

### Kinpaku gold is pinned to the site token and hover keeps its chroma

- Item: line 12
- Comment: "Kinpaku gold — pinned to the site's brand token (see site/styles/kinpaku-tokens.css --ks-kinpaku). Keep this in sync with the picker's C.brand in skill/scripts/live-browser.js and the kit's picker section in site/styles/kinpaku-kit.css. One color across both light and dark host pages. The outline is a 2px gesture pointing at an element + a labeled tag — it's a marker, not body text, so it doesn't need WCAG AA against the page. The label text inside the gold tag is dark (LABEL_INK) which has ~16:1 against the leaf gold, so reading the rule name is solid in both modes. Hover deepens the gold (preserves chroma — never drops it, dropping chroma washes the gold into a sand/olive tone)."

### Visibility comes from IntersectionObserver with a large rootMargin, not polling

- Item: line 202
- Comment: "Track target element visibility via IntersectionObserver. Uses a huge rootMargin so all *rendered* elements count as intersecting, while display:none / closed <details> / hidden modals etc. do not. This is event-driven -- no polling needed."

### Overlays reposition after transitions at document level

- Item: line 248
- Comment: "Reposition overlays after CSS transitions end (e.g. reveal animations). Listens at document level so it catches transitions on ancestor elements (the transform may be on a parent, not the flagged element itself)."

### Spotlight edge is the element rect plus 4px

- Item: line 100
- Comment: "Match the overlay's outer edge: element rect + 4px (2px overlay offset + 2px outline width)"

### CSS-in-JS hashed class names are skipped in selectors

- Item: line 489
- Comment: "Heuristic for skipping CSS-in-JS hashed class names like "css-1a2b3c" or "_2x4hG_". These change between builds and produce brittle, ugly selectors."

### Provider-gated rules are always surfaced in the browser

- Item: line 1461
- Comment: "Note: provider-gated rules (--gpt / --gemini) are NOT filtered here. In a real browser env (detector page, live overlay, extension) running every check is free, so we always surface them; the gating is purely a CLI output concern, applied in the Node engines' detect* return paths."

### Overlay nodes are stripped from a clone before the regex scan

- Item: line 1550
- Comment: "Regex-on-HTML checks (shared with Node) Clone the document and strip impeccable-live overlay nodes before the regex scan, so the inspector's own inline styles (transitions on top/ left/width/height, etc.) don't register as page anti-patterns."

### Scroll before positioning so the overlay reads the post-scroll rect

- Item: line 1882
- Comment: "Scroll first so positionOverlay reads the post-scroll rect"

## `tools/designer/engine/scripts/detector/detect-antipatterns-browser.js`

### Labels stay side-tab candidates, so label is not in the safe-tag list

- Item: line 26
- Comment: "Per-check safe-tags override for the border (side-tab / border-accent) rule. We intentionally re-allow <label> here because card-shaped clickable labels (e.g. .checklist-item wrapping a checkbox + content) are one of the canonical side-tab anti-pattern shapes and must be detected. The rule's other preconditions (non-neutral color, width >= 2px on a single side, radius > 0 or width >= 3, element size >= 20x20 in the browser path) already filter out plain inline form labels so this does not introduce false positives. See modern-color-borders.html for the test matrix."

### Low-alpha text with no opaque ancestor is skipped

- Item: line 776
- Comment: "Skip the false-positive class where text has alpha < 1 AND we couldn't find an opaque ancestor (effectiveBg is null, we're comparing against gradient-stop fallback). In jsdom mode the detector can't resolve `var(--X)` color tokens, so a dark section sitting between the text and the body's decorative gradient is invisible to us — we end up measuring contrast against the body's paper-grain noise instead of the real local bg. Real low-contrast bugs use alpha=1 and have a resolvable opaque ancestor; semi-transparent Tailwind tokens like `text-paper/60` on `bg-ink` sections are the FP pattern."

### The eyebrow rule does not gate on hero font size

- Item: line 990
- Comment: "We previously gated on headingFontSize >= 48 to anchor "hero scale". But modern hero h1s use clamp() / vw / var(--text-*), none of which jsdom can resolve — the computed value comes back as "2em" or "var(--text-9xl)" and parseFloat returns 2 or NaN. The gate fails on virtually every Tailwind v4 / framework build. The other gates (sibling text 2-60 chars, font-size ≤ 14px, accent-bold OR tracked-caps) are tight enough to avoid false positives on non- hero h1s — a tiny tan label directly above any h1 is the antipattern regardless of how big the h1 ends up."

### Modern accent-bold eyebrows are the same antipattern

- Item: line 1013
- Comment: "Branch B: modern accent-bold eyebrow — sentence case, low tracking, but bold + accent-colored. The style choices changed; the pattern is the same kicker-above-headline anti-pattern."

### A solid background wins over a decorative gradient overlay

- Item: line 1318
- Comment: "Try the solid bg-color FIRST. If the element has both a solid color and a gradient/url overlay (a common pattern: `background: var(--paper) radial-gradient(...)` for paper-grain texture), the solid color is the dominant visible surface for contrast purposes; the overlay is decorative. The old behavior bailed on any gradient ancestor, which caused massive false-positive contrast findings on grain-textured body backgrounds."

### Body-level gradients are assumed to be white

- Item: line 1347
- Comment: "No solid bg-color at this level. If THIS level has a gradient/url with no underlying solid color we can read: • on body/html: assume white. Body-level gradients are almost always decorative texture (paper grain, noise) on top of a solid bg-color the page set via `background: var(--paper)` shorthand — which jsdom can't decompose into bg-color. The downstream gradient-stops fallback path produces catastrophic false positives in this case (gradient noise stops have accidental browns/blacks that look like card backgrounds). • on other elements: bail to null and let the caller fall back to gradient stops (gradient buttons / hero sections are real bgs worth checking against)."

### Styled-button exception is handled in checkColors, not by an early bail

- Item: line 1446
- Comment: "No early SAFE_TAGS bail here — checkColors() does its own gating that includes the styled-button exception for <a> / <button> with their own opaque background. Bailing here would prevent that exception from firing."

### Tailwind background classes stand in for CSS the static path does not load

- Item: line 2845
- Comment: "Tailwind background utilities that render as a warm off-white surface. The static engine doesn't fetch Tailwind's CSS, so a `bg-amber-50` on <body> resolves to nothing in computed style — catch it from the class list instead. Candidate tokens map to their actual Tailwind hex and are still filtered through isCreamColor, so neutral grays (stone) and over-saturated shades drop out on their own."

### Body text touching the viewport edge is gated tightly

- Item: line 2237
- Comment: "--- Body text touching viewport edge --- (browser-only: needs rect) Catches the failure mode where the agent ships body paragraphs with NO container providing horizontal padding — text bleeds directly to the viewport edge. Different from cramped-padding, which requires a colored/bordered container. Here the failure is the absence of the container entirely. Gate aggressively to avoid false positives: - <p> or <li> only (body content; not headings, not nav, not wrappers) - text > 40 chars (paragraph-like, not a label) - rect.width > 50% of viewport (real body, not a pull-quote) - rect.left < 16 OR rect.right > viewport - 16 (actually touching the edge) - not inside <nav> or <header> (those legitimately bleed) - element itself has no background-color (intentional full-bleed sections set a bg-color and provide their own internal padding)"

### Extension mode is read from the script tag, not from the page

- Item: line 3280
- Comment: "Detect extension mode via the script tag's data attribute or the document element fallback. currentScript is reliable for synchronously-executing scripts (which our IIFE is)."

### Kinpaku gold is pinned to the site token and hover keeps its chroma

- Item: line 3286
- Comment: "Kinpaku gold — pinned to the site's brand token (see site/styles/kinpaku-tokens.css --ks-kinpaku). Keep this in sync with the picker's C.brand in skill/scripts/live-browser.js and the kit's picker section in site/styles/kinpaku-kit.css. One color across both light and dark host pages. The outline is a 2px gesture pointing at an element + a labeled tag — it's a marker, not body text, so it doesn't need WCAG AA against the page. The label text inside the gold tag is dark (LABEL_INK) which has ~16:1 against the leaf gold, so reading the rule name is solid in both modes. Hover deepens the gold (preserves chroma — never drops it, dropping chroma washes the gold into a sand/olive tone)."

### Visibility comes from IntersectionObserver with a large rootMargin, not polling

- Item: line 3476
- Comment: "Track target element visibility via IntersectionObserver. Uses a huge rootMargin so all *rendered* elements count as intersecting, while display:none / closed <details> / hidden modals etc. do not. This is event-driven -- no polling needed."

### Overlays reposition after transitions at document level

- Item: line 3522
- Comment: "Reposition overlays after CSS transitions end (e.g. reveal animations). Listens at document level so it catches transitions on ancestor elements (the transform may be on a parent, not the flagged element itself)."

### CSS-in-JS hashed class names are skipped in selectors

- Item: line 3763
- Comment: "Heuristic for skipping CSS-in-JS hashed class names like "css-1a2b3c" or "_2x4hG_". These change between builds and produce brittle, ugly selectors."

### Conversion geometry is judged only on landing-shaped pages

- Item: line 4729
- Comment: "─── Website structure / conversion geometry (page-level, browser only) ──── Measured rules for the failures prose lenses keep missing: CTA pushed below the fold, word-stack headlines, text-wall heroes, no visual anchor. Only judges landing-shaped pages (h1 near the top); app shells without an above-the-fold h1 are left alone."

### Three or more filled CTAs above the fold are one rule, independent of page height

- Item: line 4793
- Comment: "hero-cta-competition: 3+ distinct filled CTAs above the fold (independent of page height — a short page with three loud choices is still a Hick's law failure)."

### Hover legibility checks only simple self-hover selectors

- Item: line 4903
- Comment: "─── Hover-state legibility (stylesheet-driven, browser only) ────────────── Agents routinely ship `:hover { color: X }` combinations that turn the label invisible on its own background. Same-origin stylesheets are walked for :hover rules that declare color/background; the resulting pair is contrast-checked against the element's resting computed values."

### Provider-gated rules are always surfaced in the browser

- Item: line 5028
- Comment: "Note: provider-gated rules (--gpt / --gemini) are NOT filtered here. In a real browser env (detector page, live overlay, extension) running every check is free, so we always surface them; the gating is purely a CLI output concern, applied in the Node engines' detect* return paths."

### Overlay nodes are stripped from a clone before the regex scan

- Item: line 5129
- Comment: "Regex-on-HTML checks (shared with Node) Clone the document and strip impeccable-live overlay nodes before the regex scan, so the inspector's own inline styles (transitions on top/ left/width/height, etc.) don't register as page anti-patterns."

### Scroll before positioning so the overlay reads the post-scroll rect

- Item: line 5461
- Comment: "Scroll first so positionOverlay reads the post-scroll rect"

## `tools/designer/engine/scripts/detector/rules/checks.mjs`

### Low-alpha text with no opaque ancestor is skipped

- Item: line 102
- Comment: "Skip the false-positive class where text has alpha < 1 AND we couldn't find an opaque ancestor (effectiveBg is null, we're comparing against gradient-stop fallback). In jsdom mode the detector can't resolve `var(--X)` color tokens, so a dark section sitting between the text and the body's decorative gradient is invisible to us — we end up measuring contrast against the body's paper-grain noise instead of the real local bg. Real low-contrast bugs use alpha=1 and have a resolvable opaque ancestor; semi-transparent Tailwind tokens like `text-paper/60` on `bg-ink` sections are the FP pattern."

### The eyebrow rule does not gate on hero font size

- Item: line 316
- Comment: "We previously gated on headingFontSize >= 48 to anchor "hero scale". But modern hero h1s use clamp() / vw / var(--text-*), none of which jsdom can resolve — the computed value comes back as "2em" or "var(--text-9xl)" and parseFloat returns 2 or NaN. The gate fails on virtually every Tailwind v4 / framework build. The other gates (sibling text 2-60 chars, font-size ≤ 14px, accent-bold OR tracked-caps) are tight enough to avoid false positives on non- hero h1s — a tiny tan label directly above any h1 is the antipattern regardless of how big the h1 ends up."

### Modern accent-bold eyebrows are the same antipattern

- Item: line 339
- Comment: "Branch B: modern accent-bold eyebrow — sentence case, low tracking, but bold + accent-colored. The style choices changed; the pattern is the same kicker-above-headline anti-pattern."

### Styled buttons keep their contrast check through the SAFE_TAGS exception

- Item: line 68
- Comment: "Exception for <a> and <button> elements styled as buttons. SAFE_TAGS exists to suppress contrast noise on inline links and unstyled controls, where the element has no own background and the contrast against the ancestor surface is already the intended visual. When the element has its own opaque background and direct text, it is a styled button — and contrast on its own surface is a real, frequent bug worth flagging."

### A visible boundary with zero padding is a flush-edge failure

- Item: line 1402
- Comment: "--- Flush against a visible boundary --- Fires when a container has a visible boundary (border, outline, OR a non-transparent background) AND near-zero padding on the bounded side(s) AND text-bearing children land flush against the boundary. Distinct from cramped-padding: that rule needs the element itself to have direct text (hasDirectText). This rule targets the OPPOSITE shape — a container with NO direct text, only children — which is exactly what cramped-padding misses (a section wrapping a label + list lands a free pass). The classic shape: agent writes `padding: 28px 0 0` shorthand on a section that also has a border, zeroing horizontal padding so the text-bearing children touch the side borders. Background and outline count too: a colored card with zero padding has the same visual failure mode."

### Any child that insulates a side clears the flush finding

- Item: line 1473
- Comment: "Children-insulate-this-side: a side is insulated if ANY direct child has its own padding ≥ 4px on that side. Rationale: in typical flow, only the first/last (or leftmost/rightmost) children actually sit at the parent's edges. If even one of them has its own padding, the visual flush is broken on that side. Classic example: a column-flow card frame where the top child (header) has padding-top:12 and the bottom child (footer) has padding-bottom:8 — the parent's padding:0 doesn't matter; nothing is actually flush. The `any-child-insulates` heuristic accepts some false negatives (a card with one heavily padded middle child won't flag) for far fewer false positives."

### Body text touching the viewport edge is gated tightly

- Item: line 1563
- Comment: "--- Body text touching viewport edge --- (browser-only: needs rect) Catches the failure mode where the agent ships body paragraphs with NO container providing horizontal padding — text bleeds directly to the viewport edge. Different from cramped-padding, which requires a colored/bordered container. Here the failure is the absence of the container entirely. Gate aggressively to avoid false positives: - <p> or <li> only (body content; not headings, not nav, not wrappers) - text > 40 chars (paragraph-like, not a label) - rect.width > 50% of viewport (real body, not a pull-quote) - rect.left < 16 OR rect.right > viewport - 16 (actually touching the edge) - not inside <nav> or <header> (those legitimately bleed) - element itself has no background-color (intentional full-bleed sections set a bg-color and provide their own internal padding)"

### Tailwind background classes stand in for CSS the static path does not load

- Item: line 2171
- Comment: "Tailwind background utilities that render as a warm off-white surface. The static engine doesn't fetch Tailwind's CSS, so a `bg-amber-50` on <body> resolves to nothing in computed style — catch it from the class list instead. Candidate tokens map to their actual Tailwind hex and are still filtered through isCreamColor, so neutral grays (stone) and over-saturated shades drop out on their own."

## `tools/designer/engine/scripts/detector/registry/antipatterns.mjs`

### Website structure rules need a real viewport; static scans cannot clear them

- Item: line 401
- Comment: "── Website structure: conversion geometry, measured on the rendered page ── Browser engine only: these rules need a real viewport. Static/regex modes cannot evaluate them — a static-only scan does NOT clear them."

### Provider-gated findings are dropped unless the provider is enabled

- Item: line 521
- Comment: "Drop findings for rules gated behind a provider tag unless that provider was explicitly enabled (CLI --gpt / --gemini). Non-gated findings always pass through. `findings` carry the rule id on `.antipattern`."

## `tools/designer/engine/scripts/detector/shared/color.mjs`

### Chroma thresholds decide tinted versus gray

- Item: line 12
- Comment: "oklch()/lch() — chroma is the second numeric component. oklch chroma is ~0–0.4 in sRGB gamut; >= 0.02 reads as tinted, not gray. lch chroma is ~0–150; >= 3 reads as tinted. jsdom emits both formats literally (it does NOT convert them to rgb)."

### Unknown color formats are detected, not skipped

- Item: line 48
- Comment: "Unknown / unrecognized format — err on the side of DETECTING rather than silently skipping. This is the opposite of the previous default, which was the root cause of the oklch bug."

## `tools/designer/engine/scripts/detector/shared/constants.mjs`

### Labels stay side-tab candidates, so label is not in the safe-tag list

- Item: line 11
- Comment: "Per-check safe-tags override for the border (side-tab / border-accent) rule. We intentionally re-allow <label> here because card-shaped clickable labels (e.g. .checklist-item wrapping a checkbox + content) are one of the canonical side-tab anti-pattern shapes and must be detected. The rule's other preconditions (non-neutral color, width >= 2px on a single side, radius > 0 or width >= 3, element size >= 20x20 in the browser path) already filter out plain inline form labels so this does not introduce false positives. See modern-color-borders.html for the test matrix."

### Brand-associated fonts are allowed on their own domains

- Item: line 33
- Comment: "Brand-associated fonts: don't flag these as "overused" on the brand's own domains. Keys are font names, values are arrays of hostname suffixes where the font is allowed."

### WCAG large-text thresholds are in points

- Item: line 66
- Comment: "WCAG large text thresholds are defined in points: 18pt normal text and 14pt bold text. Browsers expose font-size in CSS pixels at 96px per inch."

## `tools/designer/engine/scripts/detector/engines/static-html/css-cascade.mjs`

### Tailwind @layer wrappers are unwrapped before static analysis

- Item: line 179
- Comment: "Strip `@layer NAME { … }` wrappers from a CSS / HTML source, leaving the inner rules as flat CSS. jsdom doesn't implement CSS @layer, so any rule inside a layer block becomes invisible to getComputedStyle. Tailwind v4 makes this ubiquitous: every utility class lives in `@layer utilities`, and Preflight lives in `@layer base`. Without unwrapping, every Tailwind-styled element returns empty computed styles. We walk the source character-by-character, balancing braces so we correctly handle nested style rules inside the layer block."

## `tools/designer/engine/scripts/detector/engines/static-html/detect-html.mjs`

### Text analyzers also run on .html files

- Item: line 216
- Comment: "Text-content analyzers (em-dash overuse, marketing buzzwords, numbered section markers, aphoristic cadence) live in the regex engine. Call them from here so .html files get the same coverage as .css/.tsx files. These are scoped to text content only and don't overlap with static-html's element/page rules."

## `tools/designer/engine/scripts/detector/engines/regex/detect-text.mjs`

### Em-dash overuse fires only past an AI-cadence threshold

- Item: line 232
- Comment: "Em-dash overuse: 5+ em-dashes or "--" in body text content (occasional em-dash use in prose is fine; the pattern fires only when count crosses into AI-cadence territory)."

## `tools/designer/engine/scripts/detector/engines/site/sweep.mjs`

### Sites that render nav client-side are reported as under-counted, not passed

- Item: line 1
- Comment: "Site sweep — internal-link integrity and required-page presence. Fetches the target page's HTML, collects same-origin links, verifies each responds (< 400), and checks that the pages a site of this type must have are linked somewhere on the page (nav/footer/body). Static-HTML link collection: fine for SSR/static sites (all of the approving human's). A JS-only SPA that renders its nav client-side will under-report links — the sweep says so in that case rather than passing silently. Findings: `broken-internal-link`, `missing-required-page`."

### Cloudflare obfuscation endpoints are expected to 404

- Item: line 46
- Comment: "Cloudflare-injected obfuscation endpoints (email-protection etc.) are not site content and 404 to plain fetches by design."

### Servers that reject HEAD are retried with GET

- Item: line 61
- Comment: "Some servers reject HEAD; retry those with GET before calling it broken."

## `tools/designer/engine/scripts/detector/engines/browser/detect-url.mjs`

### Raw CDP fallback when puppeteer is missing

- Item: line 122
- Comment: "No puppeteer: fall back to driving an installed Chrome/Edge over raw CDP so URL scans still measure the rendered page (the alternative — silently degrading to static scanning — hides every geometry rule)."

### The sandbox is disabled only in CI

- Item: line 155
- Comment: "CI runners (GitHub Actions Ubuntu) block unprivileged user namespaces, so Chrome can't initialize its sandbox there. Disable the sandbox only when running in CI; local users keep the default hardened launch."

### The CDP fallback launches once per URL

- Item: line 259
- Comment: "No puppeteer: hand back a detector that scans each URL over raw CDP against an installed Chrome/Edge (one short-lived headless launch per URL — slower than a shared puppeteer browser, but correct)."

## `tools/designer/engine/scripts/detector/engines/browser/detect-url-cdp.mjs`

### Raw CDP fallback runs without an external CDP library

- Item: line 1
- Comment: "CDP fallback for URL scanning — no puppeteer required. Launches an installed Chrome/Edge headless with a DevTools port, injects the same detect-antipatterns-browser.js bundle, and collects serialized findings through raw CDP (a minimal hand-rolled WebSocket client — no external CDP library). Used automatically by detect-url.mjs when `import('puppeteer')` fails, so a machine without puppeteer still gets real rendered-geometry checks instead of silently degrading to static scanning. Not covered in this mode: the screenshot-based visual-contrast fallback lane (puppeteer-only). Everything impeccableDetect measures in-page runs normally."

### Temp-dir cleanup retries once, then leaves the directory to the OS

- Item: line 256
- Comment: "Chrome holds file locks briefly after kill; retry once, then leave the temp dir for the OS cleaner rather than failing the scan."

## `tools/designer/engine/scripts/detector/cli/main.mjs`

### The --fast flag is accepted and ignored

- Item: line 135
- Comment: "--fast (regex-only) is deprecated: since the jsdom removal, the static HTML/CSS analysis is fast and covers every rule, so the regex-only path only loses coverage for no real speed win. Accept the flag for back-compat but ignore it and run the full scan."

### URL scans run at both desktop and mobile viewports

- Item: line 154
- Comment: "--viewport=WxH / --mobile control the rendered viewport for URL scans. Structure rules (fold position, hero geometry) depend on it; run websites at BOTH the default desktop viewport and --mobile."

## `tools/designer/engine/scripts/context.mjs`

Restored in 78 D1 from `ebb349aee^:skills/designer/engine/scripts/context.mjs`; lines refer to that source. The update check (the version poll, its throttle and the UPDATE_AVAILABLE directive) was not restored, so its comments are not listed.

### The loader resolves context in a fixed order and signals absence by empty stdout

- Item: line 1
- Comment: "Context loader: prints PRODUCT.md (and DESIGN.md if present) as one markdown block on stdout, or exits with empty stdout when no PRODUCT.md is found anywhere. The skill keys off "empty stdout" to branch into the init flow.  Path resolution (first match wins): 1. Active project root, if PRODUCT.md or DESIGN.md is there 2. Active project .agents/context/ then docs/ 3. Monorepo root context, using the same order, as a per-file fallback 4. $IMPECCABLE_CONTEXT_DIR (absolute or cwd-relative) — power-user escape hatch, only consulted when defaults are empty 5. Active project root as a "nothing found" default  `resolveContextDir()` and `loadContext()` are also exported for the server-side scripts (live.mjs, live-server.mjs) that need the structured shape rather than the markdown block."

### A repository with no child apps is its own active project

- Item: line 139
- Comment: "No discoverable child apps (e.g. `workspaces: ["."]`, a root-only workspace, or a marker file with no apps/packages children): there is nothing to choose, so treat the repo root as the active project rather than blocking on an empty selection prompt that the user cannot answer."

### A monorepo root is recognised before a git boundary

- Item: line 220
- Comment: "isMonorepoRoot is checked before hasGitBoundary on purpose: a workspace root that also carries its own .git is still recognized. The trade-off is deliberate — a directory with a monorepo *marker* but no workspace patterns and no apps/packages children is not a monorepo root, so its .git stops traversal and a further-up root is not searched. The nested .git is treated as an independent project boundary, which is the intended isolation."

### Negated workspace patterns hide a package from selection

- Item: line 284
- Comment: "Honor negated workspace patterns (e.g. "!packages/internal"). resolveWorkspaceProjectRoot sends an excluded package back to the repo root, so an excluded folder must not appear as a selectable target — choosing it would silently resolve to the root instead."

### Selection candidates carry one of four statuses

- Item: line 310
- Comment: "Selection candidates surface one of four statuses: 'child' (a canonical PRODUCT.md/DESIGN.md directly in the app root), 'inherited' (resolved from the repo root in a monorepo), 'missing' (no file found), and 'fallback'. 'fallback' intentionally covers two non-canonical locations: a file inside the project root but in a subdirectory (FALLBACK_DIRS, e.g. `.agents/context/`), and a file outside both the project and repo roots (IMPECCABLE_CONTEXT_DIR override)."

### The register is the first line under a Register heading

- Item: line 694
- Comment: "Pull the register (`brand` or `product`) out of PRODUCT.md by looking for a `## Register` section and reading the first non-empty line that follows it. Returns null when the file is legacy / register-less."

### An empty result is said in words, not by empty output

- Item: line 859
- Comment: "Direct stdout message instead of relying on empty output as a signal — cheap models miss the empty case more often than the explicit one."

### The CLI runs only when this module is the entry point, compared by real path

- Item: line 945
- Comment: "Run cli() only when this module is the entry point. Compare realpaths rather than endsWith(): a loose suffix match also fires for unrelated scripts like `load-context.mjs`, and realpath tolerates symlinked invocation (the test harness symlinks the skill dir)."

## `tools/designer/engine/scripts/hook-lib.mjs`

### Sensitive-file skip cannot be turned off by config

- Item: line 56
- Comment: "Hard-skip regex for sensitive files. Cannot be turned off via config. Match tokenized secret/credential filenames, not UI names such as CredentialForm.tsx, SecretPage.jsx, or secretary-dashboard.vue."

### Hook settings are read with a back-compat fallback

- Item: line 139
- Comment: "Hook runtime settings live under `hook`; detector filters live under `detector`. Back-compat: older configs stored detector filters in `hook`, so read those first and let canonical `detector` settings win."

### A glob also matches on the basename

- Item: line 605
- Comment: "Match against basename too for convenience: `*.generated.tsx` should catch `src/foo.generated.tsx` without requiring `**/`."

### Codex apply_patch carries the patch in tool_input.command

- Item: line 917
- Comment: "Codex `apply_patch` exposes the raw patch in `tool_input.command`, not `tool_input.file_path`. Claude Code may send both; parse the patch body so we can scan the file(s) the tool actually touched. https://developers.openai.com/codex/hooks#posttooluse"

### Copilot postToolUse is discriminated by camelCase toolName

- Item: line 964
- Comment: "GitHub Copilot's postToolUse event uses camelCase `toolName`/`toolArgs` and has no `tool_name`/`tool_input`. That shape is the discriminator."

### Copilot apply_patch sends a raw patch string

- Item: line 997
- Comment: "Copilot's `apply_patch` tool (used by interactive sessions and the cloud agent) sends a raw OpenAI-format patch string in toolArgs, not JSON: *** Begin Patch *** Add File: /abs/app.css +body { ... } *** End Patch The `view`/`edit`/`create` tools (seen in `copilot -p` runs) instead send a JSON string with the path under `path`. Both must map onto the internal shape."

### Edit payloads are not mistaken for patches

- Item: line 1009
- Comment: "Guard against an edit/create payload whose edited *content* happens to contain patch markers: that payload is a JSON object string, whereas a real apply_patch payload is a raw patch string that does not parse as JSON. Only treat non-JSON-object strings as apply_patch so edit events still get their `path` extracted."

### Co-located stylesheets are scanned with the component

- Item: line 1098
- Comment: "UI components often keep slop in a sibling/co-located stylesheet while the JSX edit is what triggered PostToolUse. Scan those styles too so an App.jsx patch doesn't report "clean" while styles.css still has Inter/bounce/etc."

### Literal .. segments are preserved so sensitive-path checks fire

- Item: line 1167
- Comment: "Preserve literal `..` segments so downstream sensitive-path checks still fire. path.resolve would collapse `/foo/../etc/passwd`."

### Each scan emits a message; clean and pending states are re-nudged

- Item: line 1278
- Comment: "──────────────────────────────────────────────────────────────────────── Nudge/steer messages for the no-silent-fires policy. The hook is designed to be a conversational presence: every fire that actually scans a file emits a developer-role message into the model's next turn. Three states map to three templates: 1. **Fresh findings** → `renderTemplate` (existing, imperative). 2. **Pending findings** → `renderPendingAck` (re-nudge for issues the model was already told about in this session but hasn't fixed yet). 3. **Truly clean** → `renderCleanAck` (short positive nudge that keeps the design discipline in context). All three are short (≤ ~40 tokens each) so the cumulative cost stays bounded across a long active editing session. Users who explicitly want silence-on-clean can set `IMPECCABLE_HOOK_QUIET=1` — runHook checks that env before emitting #2 or #3. Why not stay silent on dedup-clean? Earlier versions did. The model quickly forgets the prior reminder once tool output scrolls past it, so re-nudging on the same file with a short "still pending" line keeps the pressure on. The wording deliberately points back to "earlier this session" so the model knows it's a re-mind, not a new finding. ────────────────────────────────────────────────────────────────────────"

### The directive footer is imperative, has a judgment clause, and asks for acknowledgement

- Item: line 1342
- Comment: "The directive footer is the part of the hook output that steers model behavior. Three intentional moves: 1. **Imperative, not advisory.** "Handle these..." beats "Consider revising..." which the model treats as a soft suggestion it can override when the user asked for any kind of throwaway / demo UI. 2. **Explicit judgment clause.** Without it, the model will try to "fix" intentional motion, bad fixtures, anti-pattern examples in docs, or test cases. Naming the judgment inline beats hoping the model infers it from context. 3. **Acknowledgement instruction.** Hook output is injected as developer-role context, not a chat turn, so the user never sees the raw envelope. Asking the model to surface the resolution in its reply is the cheapest way to make the feedback loop visible."

### The hook never throws into a turn

- Item: line 1369
- Comment: "Run the hook with explicit dependencies. Returns a result object: { exitCode, stdout, audit, reason? } Never throws. All errors are converted to `exitCode: 0` + audit entry."

### Copilot injects context through a top-level additionalContext

- Item: line 1624
- Comment: "GitHub Copilot's postToolUse hook injects context via a top-level `additionalContext` string (alongside an optional `modifiedResult`)."

## `tools/designer/engine/scripts/lib/design-parser.mjs`

### The Stitch YAML reader takes no arrays, anchors or multi-line scalars

- Item: line 39
- Comment: "Minimal YAML reader for the Stitch frontmatter subset: scalar maps with one level of nested objects (typography roles, components). Indent-based, 2-space convention. No arrays, no anchors, no multi-line scalars — Stitch's schema doesn't need them and accepting them would require a real YAML dependency we don't want to vendor."

### Inline comments are not stripped from frontmatter

- Item: line 50
- Comment: "Skip blanks and line-only comments. Don't strip inline comments: unquoted hex values start with `#` and can't be safely distinguished from a comment after whitespace."

## `tools/designer/engine/scripts/lib/impeccable-config.mjs`

### The CLI and skill scripts duplicate config code and must stay in sync

- Item: line 1
- Comment: "CLI-side reader/writer for the unified `.impeccable` config. The CLI (published to npm) and the skill scripts (bundled into the install) live in separate trees and cannot share runtime code, so this duplicates a small slice of skill/scripts/hook-lib.mjs — the config-path layout, detector ignore semantics, and the `.git/info/exclude` handling. Keep the schema, ignore filtering, and exclude marker in sync if either side changes. Schema (config.json shared / config.local.json gitignored, per-developer): { "detector": { "ignoreRules": [], "ignoreFiles": [], "ignoreValues": [], "designSystem": { "enabled": true } }, "hook": { "consent": "accepted" | "declined", ... }, "updateCheck": bool }"

### The git exclude is idempotent and best-effort

- Item: line 589
- Comment: "Add config.local.json to `.git/info/exclude` so a developer's decision is never committed. Idempotent via marker comments. Best-effort; returns false when there is no resolvable git dir."

## `tools/designer/engine/scripts/lib/is-generated.mjs`

### Writing into a generated file is silent data loss

- Item: line 1
- Comment: "Decide whether a given file is "generated" (regenerated by a build step, unsafe to write variants into) or "source" (safe to edit, changes persist). Why this matters: when the user picks an element on a page whose underlying file is regenerated by a build step (e.g. `scripts/build-sub-pages.js` rewriting `public/docs/*.html`), writing variants or accepted changes into that file is silent data loss — the next build wipes them. Signals, in order of reliability: 1. Git check-ignore: gitignored files are assumed generated. 2. File-header markers ("GENERATED", "DO NOT EDIT", "AUTO-GENERATED") within the first ~300 characters — catches non-git projects."

### A git error counts as not known to be ignored

- Item: line 50
- Comment: "Exit code 1 = not ignored. Exit code 128 = not a git repo or other error. In both cases, treat as "not known to be ignored.""

## `tools/designer/engine/scripts/lib/impeccable-paths.mjs`

### EPERM means the server is live; only ESRCH means gone

- Item: line 87
- Comment: "ESRCH means "no such process". EPERM means the process exists but this user cannot signal it, so the live server info is still valid."

## `tools/designer/engine/scripts/live-browser.js`

### Double-init guard runs before token and port are read

- Item: line 16
- Comment: "Guard against double-init. Bun's HTML loader may process the <script> tag and create a bundled copy alongside the external load, or HMR may re-execute. Check BEFORE reading token/port to catch all cases."

### Brand kinpaku tokens are mirrored by hand from the site kit

- Item: line 33
- Comment: "Brand kinpaku (gold) is pinned to the site's neo-kinpaku tokens (see site/styles/kinpaku-tokens.css) so Accept / knobs / cycle-dots / the selection outline / the comment tag all match the site's accent, not a washed theme-adjusted one. These mirror the kit's picker colors in site/styles/kinpaku-kit.css; keep them in sync by hand."

### Command vocabulary comes from one canonical source

- Item: line 85
- Comment: "Command vocabulary (values + labels + icons) comes from the canonical source, skill/scripts/live/vocabulary.mjs, which live-server.mjs serializes into window.__IMPECCABLE_VOCAB__ when it serves /live.js (same injection path as the token/port above, so it is always present here). The icons stack above each chip label and recolor to C.brand when selected (strokes use currentColor). ACTIONS drives the picker grid; ICONS maps value -> svg."

### Scroll lock holds the viewport during DOM mutations

- Item: line 148
- Comment: "Scroll lock - holds window.scrollY at a fixed value while the session is active, so HMR DOM patches and variant swaps can't drift the page. See startScrollLock / stopScrollLock below."

### The scroll position has its own key so state saves cannot clobber it

- Item: line 157
- Comment: "Dedicated key for scroll position - SEPARATE from LS_KEY so that saveSession's state updates don't clobber a carefully-captured scrollY. (Previously: saveSession wrote scrollY alongside state, so every call during resume overwrote the pre-reload value with whatever the browser had landed on, typically 0.)"

### Scroll restoration is applied at parse time and retried on font load

- Item: line 166
- Comment: "Pre-empt the browser: apply manual scroll restoration and jump to the saved scrollY at script-parse time. Retries on fonts.ready and load are essential: scrollTo(y) clamps to the current document.scrollHeight, which is often hundreds of pixels short of the final value until async-loaded fonts swap in and reflow."

### Hit paths are wider than visible strokes

- Item: line 487
- Comment: "Rebuild the SVG layer. Each stroke gets a wider invisible hit path beneath the visible kinpaku path so clicks register on thin lines."

### Annotation subtree is built from an explicit snapshot

- Item: line 824
- Comment: "Build a detached annotation subtree suitable for injection into the clone modern-screenshot creates. Coordinates are element-local so this slots straight into an element that's been made position:relative. Takes an explicit snapshot so it works after annotState has been cleared."

### The bar shadow goes upward while the Tune popover is open

- Item: line 1016
- Comment: "Bar shadow variants. The default projects down + subtle around. When the Tune popover opens below the bar, a downward shadow lands on the dark popover and reads as a bright ghost line. We swap to UP-only while tune is open below so the popover's top edge is clean."

### The generating row reports only what is true

- Item: line 2517
- Comment: "Variants currently arrive atomically in a single file edit, so a per-variant counter would lie. Say what's true."

### Variant params are declared as a JSON manifest and applied to the wrapper

- Item: line 2906
- Comment: "Params panel (per-variant coarse controls) Variants may declare a parameter manifest via a JSON attribute on the variant wrapper: <div data-impeccable-variant="1" data-impeccable-params='[{"id":"density","kind":"steps",...}]'> The panel docks to the right edge of the outline during CYCLING and exposes 2-5 coarse knobs. Values apply to the variant wrapper so scoped CSS can respond instantly without regeneration: range / numeric toggle -> CSS custom property used by variant styles steps / boolean toggle → data-p-<id> attribute used via :scope[data-p-foo="..."] On variant switch, values reset to that variant's declared defaults. On accept, current values are sent in the event payload so the agent can bake them into the source-file write."

### Closed popover uses clip-path, not a display toggle

- Item: line 2961
- Comment: "clip-path is the same conceptual reveal as mask but with rock-solid transition support across engines. Closed state clips from the far edge; open = inset(0) shows everything."

### Svelte variants keep params in a sidecar file, not an attribute

- Item: line 3014
- Comment: "Svelte component variants can't carry a `data-impeccable-params` attribute: the compiler reads `{` inside attribute values as expression delimiters, so JSON-with-braces breaks the build. For that path the params live in a sidecar params.json keyed by variant number, loaded into the session at mount time."

### Mixed-content elements get marker spans so each text run is editable

- Item: line 3193
- Comment: "Mixed-content elements (e.g. <p>text<code>x</code>text</p>) skip the row walker's "all-children-are-text-nodes" rule. Wrap each non-whitespace direct text-node child in a marker span so the walker emits a row for it. The wrappers are inline display by default and inherit styles, so the page shouldn't visually shift. We unwrap in disableInlineEdit."

### Draft restore runs before inline edit is disabled

- Item: line 3403
- Comment: "hideBar() restores unsaved EDITING drafts before it disables inline edit; disabling here first would wipe the draft metadata it needs."

### Element locator climbs to an ancestor with an id or class

- Item: line 3422
- Comment: "Prefer the leaf's own id/class; if it has neither (e.g. a bare <em>), climb to the nearest ancestor with one. The CLI uses tag+class together, so tag must come from the same node as the locator."

### The in-flight flag clears before the counter updates

- Item: line 4153
- Comment: "Clear the in-flight flag BEFORE updating the counter. updatePendingCounter re-asserts setPendingApplyLoading(true) whenever the flag is still set and edits remain (failed entries stay staged), which would otherwise leave the picker frozen forever after a partial/failed apply."

### Wrapper resume retries once

- Item: line 5005
- Comment: "Retry once either the anchor element or the session wrapper shows up. A wrapper can land incomplete ("wrap HMR landed, variant insert did not"); injectVariantsFromSource owns both cases - it replaces an existing wrapper from source and clears recoveryWaitingForAnchor."

### Svelte params load from params.json

- Item: line 5045
- Comment: "Svelte component variants declare their params in a sidecar params.json under componentDir (keyed by variant number), because a `data-impeccable-params` attribute with JSON braces can't survive the Svelte compiler. Returns a map of { "1": [...params], "2": [...] }; an empty object when the agent declared none."

### A Svelte mount failure resets to PICKING instead of a stuck bar

- Item: line 5476
- Comment: "Reset cleanly when a Svelte component session can't mount: tear the wrapper down (restoring the original element), clear persisted session state, and return the bar to PICKING. Avoids the stuck 0/0 CYCLING bar."

### Scroll anchoring is suppressed by a stylesheet rule, not inline style

- Item: line 5819
- Comment: "Suppress the browser's scroll-anchoring on the scroll root so it can't fight our manual scroll correction. Apply this as a stylesheet rule, not as inline `style` on <html>/<body>: those elements are server-rendered by frameworks like Next.js App Router, and mutating their inline style makes React 19 report a hydration mismatch on the next Fast-Refresh re-render. A <style> rule has the same computed effect without touching any hydrated element's attributes. Like the inline version, it is recreated on every startScrollLock call, so reload survival (driven by the persisted scroll key) is unaffected."

### A 250ms user-gesture window gates re-anchoring

- Item: line 5896
- Comment: "Correct on EVERY scroll event: whether it's the browser's post-reload animated restore or some other script calling scrollIntoView, we want to snap back immediately. Only skip if a user gesture fired in the last 250ms."

### The persisted scroll key is not cleared on reset

- Item: line 5920
- Comment: "NOTE: do NOT clear the persistent scroll key here. startScrollLock calls us as a reset, and clearing the key would nuke the Go-time scrollY that the next resume needs to read."

### Subtree HMR swaps still count as variant arrival

- Item: line 5946
- Comment: "Subtree hit: framework HMR (notably SvelteKit) sometimes replaces a whole subtree where the wrapper is a descendant of the added node. Without this check, the observer ignores those mutations and the session stays in GENERATING forever."

### SSE from server and fetch POST to it, with no WebSocket dependency

- Item: line 6068
- Comment: "SSE (server→browser) + fetch POST (browser→server) Zero-dependency replacement for WebSocket."

### Variants in source but not in DOM wait with a MutationObserver

- Item: line 6138
- Comment: "Variants are in source but not in the DOM yet. Common when the picked element lived inside conditional render (closed modal, hidden tab, a route the user navigated away from). The variant MutationObserver stays armed and auto-transitions to CYCLING the moment the wrapper actually mounts. Nudge the user toward that path with a toast - better than the prior force-reload which reset framework state and left the session stuck."

### Accept stays recoverable until the complete event arrives

- Item: line 6159
- Comment: "Carbonize accepts are not terminal until live-complete.mjs sends the final complete event. Keep the browser in its recoverable saving state while the source cleanup is still in flight."

### Session state survives server loss

- Item: line 6214
- Comment: "Preserve local session state on server loss. The durable journal is the source of truth, but localStorage plus the variant wrapper lets the UI resume after a helper restart or page reload instead of treating a transient disconnect as an explicit discard."

### A heads-up fires only for unambiguous ephemeral containers

- Item: line 6408
- Comment: "Surface a brief, non-blocking heads-up when the picked element lives inside a container whose visibility is gated by ephemeral state - modals, collapsible panels, popovers, off-screen tab panels. If HMR remounts the parent during generation (Vite Fast Refresh, SvelteKit page reload), the variants land in source but stay invisible until the user re-opens the container. Telling the user upfront is much friendlier than the silent timeout-then-toast that they'd otherwise hit. Heuristic, intentionally narrow - only fires for unambiguous cases so we don't cry wolf on every nested element."

### Prefetch on selection is disabled

- Item: line 6461
- Comment: "Fire a lightweight prefetch event the first time the user selects an element on a given route. The agent uses this to Read the underlying file into context before Go is hit, shaving the read off the critical path. Dedupe per session by pathname - clicking around on the same page doesn't re-fire. DISABLED: quick-Go workflows pay an extra harness round trip because prefetch + generate arrive as two events instead of one. Re-enable with a browser-side debounce (~800-1000ms, cancelled on Go) if we want to resurrect this. Server validator and skill dispatch remain in place so flipping this flag is the only change needed."

### Programmatic textContent is pushed into the draft map

- Item: line 6516
- Comment: "Programmatic textContent doesn't fire the 'input' event, so the draft map would otherwise hold the pre-cancel value and Apply would commit changes the user explicitly undid."

### Web fonts are inlined as data URIs for capture

- Item: line 6761
- Comment: "Collect @font-face rules from every stylesheet on the page. Cross-origin sheets (Google Fonts, Typekit, etc.) throw SecurityError on .cssRules access, so modern-screenshot can't embed them on its own - the resulting SVG falls back to system fonts and text re-wraps + renders with different weight. We fetch the raw CSS text (CORS-permitted for these providers), extract @font-face blocks, inline the referenced font files as base64 data URIs (SVGs rasterized via canvas can't fetch external resources, so URLs inside the SVG silently fail without this), and pass the result to modern-screenshot as font.cssText."

### A transparent element is not passed a background color, which modern-screenshot forces

- Item: line 6844
- Comment: "modern-screenshot force-sets `background-color: X !important` on the cloned root whenever `backgroundColor` is passed, clobbering the element's own background. So we only pass it when the element is genuinely transparent (no own color, no own image) - in that case we resolve up the DOM to the nearest opaque ancestor so the capture sits on the page's real background instead of rendering black."

### The white fallback avoids a black capture on an unset body

- Item: line 6860
- Comment: "The walk already passed through <body> and <html>; if they had been opaque we would have returned. Falling through with the previous `getComputedStyle(body).backgroundColor || …` chain is a trap: that call returns the literal string `"rgba(0, 0, 0, 0)"` for a page that never set its own bg, which is truthy and short-circuits the chain to transparent-black - modern-screenshot then renders the capture on a black canvas and the shader overlay flashes solid black during load. The browser canvas defaults to white, so we do too."

### The halftone ground is read through a 1x1 canvas

- Item: line 7172
- Comment: "The element's effective background tone, used as the uniform halftone ground so content dissolves into dots over it. Unlike resolveCanvasBackground (which returns null when the element paints its own bg), this always returns a usable color: the element's own background if any, else the nearest opaque ancestor, else the paper fallback. Rasterize any CSS color (oklch, color(), named, hex, rgb) through a 1x1 canvas and read back the sRGB pixel. String-parsing computed colors is a trap: Chrome returns backgroundColor as oklch()/color() for oklch inputs, which a hex/rgb regex misses - every site token would fall back to white."

### The cached canvas is cleared before each read

- Item: line 7186
- Comment: "Clear first: the ctx is cached across calls, so a semi-transparent color would otherwise blend (source-over) with the previous call's leftover pixel, making the result depend on call history."

### Positioning is copied via cssText

- Item: line 7332
- Comment: "Copy positioning via cssText. Object.assign across CSSStyleDeclaration throws in modern Chromium because the source's indexed properties (style[0], [1], ...) are read-only and the engine forbids writing them on the destination."

### Accept defers the manual swap to HMR to avoid a React race

- Item: line 7477
- Comment: "The accepted variant is already the only visible child of the wrapper (all other variants are display:none). HMR from the source rewrite will replace the wrapper imminently. Don't eagerly replaceChild here - React reconciliation races with our mutation and throws NotFoundError in Next 16 / Turbopack. Schedule a fallback that runs the manual swap only if HMR hasn't cleaned up by then (keeps static-server flows working)."

### Discard hides the wrapper and defers the swap to HMR

- Item: line 7871
- Comment: "Hide the wrapper immediately so variants disappear. DON'T structurally mutate the DOM yet - HMR from the agent's source rewrite is on its way, and a manual replaceChild under React causes NotFoundError when the reconciler later tries to remove a wrapper we already removed. Schedule a 2s fallback that does the manual swap only if HMR hasn't replaced the wrapper by then (keeps static-server / no-HMR flows alive)."

### Svelte sessions are not resumed by counting DOM children

- Item: line 7978
- Comment: "Svelte component sessions can't be resumed by counting DOM children: the wrapper holds a single mount target, not [data-impeccable-variant] nodes, and a page reload unmounts every compiled variant. Counting children here would strand the bar in CYCLING at 0/0. If there's no live in-memory mount for this wrapper, it's an orphan (reload / failed mount): drop it and let the live-server's SSE re-inject the manifest if the session is still live."

### Theme detection honors alpha so transparent body is not black

- Item: line 8232
- Comment: "Walk body → html, taking the first opaque background. The browser's default body / html background is `rgba(0, 0, 0, 0)`, which a naive regex would read as black and mislabel a perfectly white page as dark. Honoring alpha avoids that - and falling through to <html> catches the common pattern of a bg only on <html> (or only on body)."

### White is the default canvas

- Item: line 8248
- Comment: "Both transparent → fall back to the browser's effective canvas color. White is the universal default; only one in a thousand sites swaps it via `color-scheme: dark` on <html>, and `prefers-color-scheme` lets us catch that case."

### The exit button sets its own padding against host resets

- Item: line 9697
- Comment: "Exit × on the right - intentionally subtle (textDim at rest, text on hover) so it sits behind the active toggles in visual hierarchy. Explicit padding + box-sizing here is load-bearing: a host page like `button { padding: 0.5rem 1rem; }` (very common in resets) would otherwise inflate this 24x24 button into 56x40 and push the SVG out of the visible bar - the X stays invisible even though the styles in DevTools look fine. Every other chrome button sets padding inline; this one needed it too."

### The design panel does not persist its open state

- Item: line 10018
- Comment: "`open` is intentionally NOT persisted - the panel always starts closed so live mode doesn't auto-slide a big panel over the page on startup."

### Resume is re-checked when a framework mounts late

- Item: line 11147
- Comment: "SvelteKit (and any framework that hydrates after HTML parse) may add the variant wrapper AFTER init runs. Watch for it and retry resume once it appears. Disconnect on first hit."

## `tools/designer/engine/scripts/live-commit-manual-edits.mjs`

Restored in 78 D1 from `ebb349aee^:skills/designer/engine/scripts/live-commit-manual-edits.mjs`; lines refer to that source.

### Apply commits the staged batch through the local AI runner and clears only what it applied

- Item: line 2
- Comment: "CLI helper: apply pending live copy edits as one AI-owned batch.  The browser Save path stages copy edits in .impeccable/live. This script is called by /manual-edit-commit when the user clicks Apply copy edits. It gives the local AI runner the full staged batch plus evidence, validates the files the runner reports touching, and clears only entries reported as applied.  Usage: node live-commit-manual-edits.mjs node live-commit-manual-edits.mjs --page-url=/  Output JSON: { applied, failed, files, cleared, count, pageUrl }"

### Coupled leaves of one UI object share data candidates

- Item: line 285
- Comment: "Manual copy edits often stage coupled leaves from the same UI object, e.g. a card label plus its count. Dynamic source stores both on the label/key line, so the count op may need the sibling label's data candidates."

### Only some read failures may roll back

- Item: line 588
- Comment: "Other read failures are not safe to roll back."

## `tools/designer/engine/scripts/live-copy-edit-agent.mjs`

### Subprocess env is forwarded so headless auth tokens reach the CLI

- Item: line 474
- Comment: "Forward env as-is so CLAUDE_CODE_OAUTH_TOKEN and ANTHROPIC_API_KEY flow through. On macOS, `claude /login` stores creds in the Keychain, which a non-TTY subprocess cannot read; setting CLAUDE_CODE_OAUTH_TOKEN (via `claude setup-token`) is the supported headless auth path."

### Claude is preflighted with a real call; Codex only has its binary checked

- Item: line 633
- Comment: "Pre-flight a CLI provider with a trivial prompt and report whether it can actually do work. Cached per process so the `auto` branch of chooseCopyEditAgent only pays the cost once per server boot. For claude we run the same `--print --output-format json` invocation we use for real batches; an unauthenticated CLI fails in ~36 ms with { is_error: true, result: "Not logged in · ..." }. For codex we only confirm the binary exists — `codex exec` always burns a real LLM call, so checking auth without spending tokens is not possible here; if the user has codex installed but unauthed, the runtime error from runCodex (now improved by extractRunnerErrorMessage) will surface clearly."

## `tools/designer/engine/scripts/live-discard-manual-edits.mjs`

### Discard runs only when the user explicitly asks

- Item: line 2
- Comment: "CLI helper: discard pending manual edits from the buffer without applying. Reads .impeccable/live/pending-manual-edits.json, drops entries, writes back. No source-file writes. Use this when the user wants to throw away unsaved manual edits. Trigger: only when the user explicitly asks the AI to discard / throw away / clear pending manual edits. Usage: node live-discard-manual-edits.mjs # discard all pending node live-discard-manual-edits.mjs --page-url=/ # discard only entries for "/" Output JSON: { discarded: N, entries: [...discardedEntries], totalCount: N }"

## `tools/designer/engine/scripts/live/manual-apply.mjs`

### A file unreadable before dispatch is not rolled back late

- Item: line 706
- Comment: "If a file cannot be read before dispatch, do not attempt late rollback."

## `tools/designer/engine/scripts/live/manual-edit-routes.mjs`

### Save stages entries and Apply commits the batch

- Item: line 32
- Comment: "Save stages entries; Apply commits the staged page batch through the local AI copy-edit runner."

## `tools/designer/engine/scripts/live/manual-edits-buffer.mjs`

### The pending-edit buffer schema and entry shape

- Item: line 1
- Comment: "Shared helpers for the pending-manual-edits buffer on disk. Location: .impeccable/live/pending-manual-edits.json (project-local). Schema: { version: 1, entries: [{ id, pageUrl, element, ops, stagedAt }] } Each entry corresponds to one Save action from the browser. Ops merge by (pageUrl, ref): if the user re-edits the same element before committing, the existing entry's `newText` is replaced and `originalText` is kept (it holds the real source state)."

### A re-edit keeps the original source text

- Item: line 56
- Comment: "Merge a new entry into the buffer. For each op in the new entry, if there's already a buffered op for the same (pageUrl, ref), update that op's newText and keep its original originalText (the true source state). Otherwise add the op (creating an entry if needed). Multiple ops in one Save are allowed; each is keyed by (pageUrl, ref)."

## `tools/designer/engine/scripts/live/vocabulary.mjs`

### Command vocabulary is single-source for four consumers

- Item: line 1
- Comment: "Canonical design-command vocabulary for Live Mode: each command's value, human label, and SVG icon. Icons stack above the chip label; strokes use currentColor so the icon recolors when its chip is selected. Single source of truth, consumed by: - skill/scripts/live/event-validation.mjs — re-exports VISUAL_ACTIONS. - skill/scripts/live-browser.js — the real picker. It is served raw and injected as an IIFE, so it cannot import this at runtime; live-server.mjs serializes LIVE_COMMANDS into window.__IMPECCABLE_VOCAB__ alongside the token/port, and live-browser.js builds its ICONS + ACTIONS from that. - site/components/LiveDemoPalette.astro — the marketing demo palette (imported at build time). Add, rename, or reorder a verb here and all three follow."

## `tools/designer/engine/scripts/live/sveltekit-adapter.mjs`

### SvelteKit is not patched through app.html

- Item: line 1
- Comment: "SvelteKit live-mode adapter. SvelteKit must not be patched through src/app.html. That file is a document template, not framework-owned component chrome. The adapter keeps SvelteKit work limited to mounting a dev-only shadow host from +layout.svelte; the actual live UI remains the shared plain-DOM browser chrome."

## `tools/designer/engine/scripts/live/ui-core.mjs`

### The live chrome is plain DOM and ui-core mirrors its values

- Item: line 1
- Comment: "Framework-neutral Impeccable live chrome contract. The production browser bundle is intentionally plain DOM so Svelte, React, Vue, and static adapters can all mount the same chrome. This module is the testable contract/inventory for that bundle; live-browser.js mirrors these values at runtime because it is served as a standalone script."
