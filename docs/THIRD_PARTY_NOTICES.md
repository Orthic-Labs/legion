# Third-party notices

Legion is built from and integrates third-party software and rule material.
This inventory is populated only with **actual** dependencies, rules, and
integrated engines that ship in or are executed by the product.

The current source-use license and the licenses of every integrated engine,
parser grammar, and rule set must be reviewed together before any public
package or community SDK release. No legal terms are changed by this
engineering inventory.

## Runtime dependencies

The canonical package manifest (`@orthic-labs/legion`) declares no SEO-specific
runtime dependency on the donor projects below. Their SaaS shells, databases,
agent topologies, hosted services, and provider credentials are not vendored.
Every future runtime dependency must be listed here with license and provenance
before release.

- `axe-core` 4.14.0 — Mozilla Public License 2.0, with bundled third-party
  notices for included dependencies. Go test data preserves the minified runtime
  at `internal/audit/testdata/legacy/assets/axe-core-4.14.0.min.js`. Source is the
  official [`dequelabs/axe-core` npm package](https://www.npmjs.com/package/axe-core)
  tarball, with corresponding source code form at upstream tag
  [`v4.14.0`](https://github.com/dequelabs/axe-core/tree/v4.14.0). Exact
  license texts, including bundled dependency notices, are adjacent to asset.
  SHA-256:
  `20c09fe157a8a34a30e241aaa1fcdade657734f08ab379ecfbeb7d45cc46e878`.

## Integrated engines and rule material

No external SEO engine binary is shipped. Legion's SEO implementation and prose
are Legion-native, but selected concepts/methodologies were researched against
these MIT-licensed public projects and then reconciled with Legion's own source
contracts and current official platform guidance:

- `AgriciDaniel/claude-seo` — MIT. Donor concepts reviewed include SERP-overlap
  clustering, search-experience/page-type analysis, drift/metadata checks and
  crawler-purpose corrections. Legion does not vendor its Claude-specific agent
  topology or runtime.
- `every-app/open-seo` — MIT. Donor concepts reviewed include durable project
  context, longitudinal rank tracking, coherent provider data planes, market
  defaults, on-demand SERP depth and adversarial `badseo` fixture patterns.
  Legion does not vendor its SaaS/database/billing/Cloudflare application shell.
- `seranking/seo-skills` — MIT. Used as a public benchmark for specialist SEO
  coverage and terminology; no executable dependency is vendored.

The governed SEO source manifest is `skills/seo/config/source-manifest.json`.
Donor concepts never override current Google/Bing/platform documentation,
Legion authority/effect controls, or the user-supplied SEO implementation and
control sources.

## Apple development methodology and references

`ios-development` and `macos-development` contain original Legion guidance with substantive rules, decision branches, and examples adapted from pinned public sources. Each bundle carries its own [source manifest](../skill-library/library/engineering/ios-development/config/source-manifest.json) or [source manifest](../skill-library/library/engineering/macos-development/config/source-manifest.json), [third-party notice](../skill-library/library/engineering/ios-development/references/third-party-notices.md) or [third-party notice](../skill-library/library/engineering/macos-development/references/third-party-notices.md), and exact local license snapshots under `skills/*-development/references/licenses/`.

Adapted MIT inputs include Paul Hudson's four `twostraws` skills, Antoine van der Lee's SwiftUI, concurrency, testing, Core Data, and Xcode build skills, Peter Steinberger's profiling guidance, Krzysztof Zabłocki's Inject and Sourcery boundaries, Paul Solt's DocSetQuery lookup method, Charles Pisciotta's xcbeautify workflow, and Rudrank Riyam's App Store Connect skill rules. Local notices preserve copyright and permission text from each inspected pin; upstream code, scripts, binaries, assets, installers, plugin metadata, credentials, and live MCP configuration are excluded.

Xopoko's `AppStoreConnectCLI` is Apache-2.0 at pinned commit `2af677324e72d7c1684f9d75d57599e64f8c582a`. Only ascctl contract guidance is rewritten into local release guidance. The complete Apache-2.0 text is bundled in each Apple skill's notices. No Xopoko source or generated client is distributed, so no modified upstream file or change annotation is shipped. Its separately listed Apache-licensed dependencies (`swift-argument-parser` and `swift-crypto`) are not bundled.

MobileBuildMCP's pinned license is MIT, not Apache-2.0, and its bounded build/test, simulator/device, debugging, and profiling rules are implemented in Legion's native Rust Apple CLI/MCP surface. The exact notice remains at `skills/*-development/references/licenses/mobilebuildmcp-MIT.txt`. The distinct `rorkai-app-store-connect-cli` Go CLI is also MIT; its operation lookup, upload, checksum, redaction, and processing rules are implemented in Legion's native Rust App Store Connect adapter, with exact notices at `skills/*-development/references/licenses/rorkai-app-store-connect-cli-MIT.txt`. The separate `rorkai-app-store-connect-cli-skills` repository remains a distinct MIT source for release/TestFlight/signing guidance. AXe and CodexMonitor remain optional external references. DocSetQuery and xcbeautify contribute rewritten method rules; Legion's native Rust docset reader is an independent implementation, and no donor tool code or Apple documentation is redistributed. OpenAI's inventoried Apple plugin manifests declare MIT, but no LICENSE text exists inside either Apple plugin directory; only ledger-marked independent Legion workflows are represented, with no OpenAI text, code, scripts, metadata, or assets copied. Public Zablocki guidance, commercial RocketSim, gated AppCreator payloads, paid courses, Point-Free subscription material, and Swift Evolution specification text are excluded.

Tool reference does not authorize installation, telemetry, credentials, account changes, publishing, or network services. Apple documentation remains subject to its own terms; DocSetQuery's MIT license does not license documentation it processes. Detailed per-file and per-rule dispositions remain in `docs/apple-absorption/*.json`; the companion trace [README](apple-absorption/README.md) explains coverage and deliberate exclusions.

## Rule packs and fixtures

The benchmark fixture corpus (`bench/fixtures/`) and SEO regression fixtures under
`skills/seo/tests/fixtures/` are original Legion material unless a fixture states
otherwise. Any future rule text, grammar, fixture, or methodology adapted from an
external project must be listed here with its license and attribution before it ships.

## Idea provenance (no code or text vendored)

These projects informed the review discipline in `roster/oracle/DOCTRINE.md`,
`roster/council/DOCTRINE.md`, `roster/oracle/`, and `roster/council/`. The wording is
Legion's own; no source text, code, or data was copied. Listed for attribution.

| Source | License | Idea absorbed |
|---|---|---|
| [alibaba/open-code-review](https://github.com/alibaba/open-code-review) | Apache-2.0 | Ranked risk-point plan before review; a finding may be dropped only when a cited line disproves it; reviewed inputs treated as untrusted data. |
| [mattpocock/skills](https://github.com/mattpocock/skills) | MIT | Review on two separate axes, Standards and Spec, never merged into one verdict. |

### Native engineering workflow research

The following pinned sources informed original Legion engineering workflows and independent Rust
implementations. No upstream code, prompt, persona, prose, scripts, metadata or assets are vendored.
This ledger records idea provenance, not additional runtime dependencies or permission grants.

| Source and inspected pin | License observation | Idea reconciled with Legion |
|---|---|---|
| [unclebob/ub-mode](https://github.com/unclebob/ub-mode/tree/57a8bdd28e45ed41900ace0bafa2ff76dd9ed70f) — `57a8bdd28e45ed41900ace0bafa2ff76dd9ed70f` | No license observed at inspected pin; no source/text adaptation. | Persistent outcome/safety findings, bounded ordinary review and explicit terminal-state discipline; original Legion wording and authority boundaries. |
| [t3dotgg/tstack](https://github.com/t3dotgg/tstack/tree/1085050f3baed1ac724caa4a8166145fb2ac88af) — `1085050f3baed1ac724caa4a8166145fb2ac88af` | MIT at inspected pin. | PR delivery above commit/push, explicit handoff versus merge intent, semantic modernization against a new base, and attributed takeover. |
| [cursor/plugins pstack](https://github.com/cursor/plugins/tree/c742dd61706fbacc1b95f1a20b7b988cf096ce6c/pstack) — `c742dd61706fbacc1b95f1a20b7b988cf096ce6c` | MIT; copyright 2026 Lauren Tan at inspected pin. | Honest coverage/duplication/mutation observations, explicit execution limits and evidence-aware reuse. |

These concepts do not replace Legion's canonical orchestration, Oracle assurance, Council advisory
challenge, or the Guard Stop decision. Native observations and imported diagnostic assessments
remain separate from authorized host mutations. No upstream perpetual execution loop, automatic
merge permission, hosted service or agent topology is imported.

### Skill content upstreams (2026-11-30)

Reference material in these skills was rewritten in Legion's words from the method and structure of
the projects below. No upstream text, code, scripts or data are vendored; figures without a dated
source were left out.

| Source and inspected pin | License | Idea absorbed | Lands in |
|---|---|---|---|
| [AgriciDaniel/claude-ads](https://github.com/AgriciDaniel/claude-ads/tree/v2.1.0) — `v2.1.0` | MIT | Control lists and verify-first rules for Amazon, Pinterest, Reddit, Snapchat and X ads; attribution comparability; server-side tracking audit; monitoring, testing, launch and reporting methods. | `skills/ads/references/{amazon,pinterest,reddit,snapchat,x,attribution,server-side-tracking,monitoring,testing,launch,reporting}.md` |
| [coreyhaines31/marketingskills](https://github.com/coreyhaines31/marketingskills/tree/2bf95edb4ebd37198ab7fd18b99ba95c2145ec64) — `2bf95edb4ebd37198ab7fd18b99ba95c2145ec64` | MIT | Public relations, influencer, events, SMS, marketing psychology, competitor profiling, app-store optimisation, attribution, directory submissions, prospecting, video, reverse-engineering a competitor's marketing. | `skills/marketing/**` |
| [AgriciDaniel/claude-blog](https://github.com/AgriciDaniel/claude-blog/tree/4f9c2cb8fd17f594e868d6c2ce0e8fb2c971f987) — `4f9c2cb8fd17f594e868d6c2ce0e8fb2c971f987` | MIT | Content decay, keyword cannibalisation and fact-check passes. | `skills/writing/specialists/blogs/references/{content-decay,cannibalisation,fact-check}-pass.md` |
| [pbakaus/impeccable](https://github.com/pbakaus/impeccable/tree/skill-v4.12.0) — `skill-v4.12.0` | Apache-2.0 | A hook after every UI edit that reminds once per file, plus a Stop pass over the UI files touched in the session; rewritten as the designer reminder and the rendered-capture Stop reason, no code copied. | `engine/bins/legion-hook/src/designer.rs` |

## Legion 1.0.1 engine, tools and sources

- **Impeccable (derived source).** Copyright (c) 2026 Paul Bakaus. License: Apache-2.0. Location:
  `tools/designer/engine/scripts/` (derived; Legion's own copy, not vendored). Source:
  [pbakaus/impeccable](https://github.com/pbakaus/impeccable), with the pin recorded in the table above
  (`skill-v4.12.0`); the exact pin these scripts were derived from is not recorded in the repository. The
  copyright and SPDX license lines are kept in each file header as Apache-2.0 section 4 requires.
- **tightloop 1.2.0 (Python).** The engineering core of Legion 1.0.1 is tightloop's Python code, hardened and renamed.
  Its license is recorded as MIT in the 1.0.1 migration ledger. The tightloop 1.2.0 source tree checked for this notice
  has no LICENSE file, so the MIT statement is not verified against that source; confirm the license before publication.
  Research notes: `docs/research/tightloop-research.md`.
- **MobileBuildMCP (external tool).** Apple build, test and simulator operations are performed through its CLI by the
  Apple development skills. It is installed on demand by a running skill and is not vendored. Its pinned license is MIT
  (see the Apple development section above).
- **SEO CLI, `bogusyogi/SEO` (external tool).** Behind the `seo` skill (`library/marketing/seo`). It is installed on demand
  by its own installer and is not vendored. Its license is not verified in this repository.

## Skill method adaptations (24 December 2026)

Method and concept adaptations rewritten in original Legion prose. No third-party runtime code is vendored.

- `anthropics/skills` (`c82f95bc9d46711013adb11f692bcd915f559ce0`, Apache License 2.0, Copyright Anthropic, PBC): structural patterns for internal communications, three-stage document co-authoring with a fresh-reader check, and paired baseline and with-skill comparison rubrics.
- `blader/humanizer` (`772ddef05eaca885ea74a24eb3ff56c96a200a3b`, v5.0.2, MIT) and `petergyang/no-ai-slop` (MIT): claim, quote and number fidelity rules and tell-cluster concepts in `skill-library/library/_shared/anti-slop.md`.
- `coreyhaines31/marketingskills` (`52e78c716af775e50b80f72025413872aa0b09b5`), `AgriciDaniel/claude-blog` (`4f9c2cb8`), `Leonxlnx/taste-skill` (`bada7b70eb0c`), `mattpocock/skills` (`6634aff3416b`), `obra/superpowers` (`522986da`), `Nutlope/hallmark` (`04977e15`), `garrytan/gstack` (`7a96b7f`) and `addyosmani/agent-skills` (`6d9652ef`), all MIT; `pbakaus/impeccable` (`e5dff61e`, Apache License 2.0): workflow concepts (edit-mode triage, caller-first deep modules, tight red-loop debugging, untrusted-log boundaries, stamped fresh-reader checks) authored in Legion Markdown.
