# Legion delivery checklist

**Owner** Dell Codex · **Latest checked source** local `2a3ec835`, public `b92ebc1e` · **Updated** 13 Dec 2026 IST

[Execution plan](GO-MIGRATION.md) · [Dispatch cards](dispatch/README.md) · [Board](https://github.com/bogusyogi/orthic/issues/36) · [Board checklist](https://github.com/bogusyogi/orthic/issues/38#issuecomment-7654731643) · [CI](https://github.com/bogusyogi/orthic/issues/79) · [Go](https://github.com/Orthic-Labs/legion/issues/175) · [Dispatch](https://github.com/Orthic-Labs/legion/issues/176)

Keep all skill development in Legion through Z1. At Z2 move the complete system to Membrane. Legion keeps role identity, authority, cards, SOUL & doctrine. Prana runs persistent jobs. No permanent Legion skill engine.

## Delivery loop

Every 15 minutes in this chat, & on worker return while active, reconcile the checkout, evidence, board & current assignments. Review returns, fix or reassign failures, integrate verified work, commit scoped changes & update this checklist. Assign up to ten independent ready tasks, one writer per file. Never idle behind one blocked dependency or count an exit as acceptance. Pause on Adrian's stop. Retire the wake after Z2.

Keep receipts in `D:/scratch/legion-integration-20261212/` by assignment ID. Compare worker briefs, process IDs, logs, exit files & actual diffs. Read earlier edits before assigning replacements. Rebind every assignment to current HEAD, dirty paths & Blueprint status. Record release blockers separately. Report changes, blockers, action, batch & full ETA in IST from comparable measured critical paths, then worker assignments & state. If unmeasured, give the first dependency.

## Current queue

- [x] A · Mac owner handed off. Board #36 & issues #38, #79 reflect Dell responsibility. Public Go scaffolding through `acecea27` passed eight Go packages at that revision.
- [x] I1 · Restore 999 source files, 45 skills & pending A3. Local `234c1a5a` passed 10 Class A checks, seven focused tests & independent source review. Keep released pin unchanged.
- [x] Collect w15 · Nine Claude returns & Savant review. Four Go files integrated in H1.
- [x] Integrate H1 & N1 source · `fbbcecb9` adds eight Go files, including `cmd/lg-verify-skills/` & source plus pin cache inputs. 10 Class A checks passed. No Go test verdict follows from Class A.
- [x] Fix CLI test fixture nesting & require clean real-checkout results in `f2a72169`. Class A passed 10/10. Compilation & Go tests remain separate.
- [ ] **H1 blocked in independent review.** Oracle r1 & Savant r2 identified discrepancies. Reproduce each against the Python authority. Do not claim parity from a Class A pass.
  - [x] r3alias source · handle quoted scalar values, reject duplicate description or invocation keys & structurally invalid alias metadata.
  - [x] r3library source · check parent links, domain roots, shared content & executable policy against the canonical scanner.
  - [x] r5links source · reject symlinks at root, stub, lock & intervening directories. Added missing, link, duplicate & malformed cases. Execution pending.
  - [ ] After r3library · compare required fields against manifest.py, fix incomplete fixture metadata with the CLI owner, test real and malformed inputs.
  - [ ] Get fresh Oracle verdict on repaired scope & run authorized Go gate on the exact commit. Do not activate or repin until all host evidence passes.
- [x] R2 source integration · `c26f6781` passed 10 Class A checks & one Windows launcher source assertion. Go behavior & installed hosts await verification.
- [ ] Independently verify R2 returns · r2a2 ShellCheck inventory, r2hook Windows child status, r2hookgo event decoder, r2gaps Go gaps. Inspect against C04, preserve silent missing-interpreter contract until changed by its owner.
- [x] Record [stack counterexamples](dispatch/STACK-PARITY.md), [reasoning coverage](dispatch/REASONING-PARITY.md), [Dispatch cases](dispatch/DISPATCH-CASES.md) & [benchmark protocol](dispatch/BENCHMARK.md).
- [ ] Verify each proposed loss against real inputs. Keep unverified entries open. Record failed checks & negative controls before any provider retirement.
- [ ] Refill after R2 · K2 report decoder & matching, Q2 reasoning packet reconciliation, T1 shared skill eval inventory, F1 state compatibility, B1 surface inventory, V1 gate input proof. Resolve prerequisites per file first.
- [x] Collect R3 & R4 · all 12 Claude jobs returned. Preserve schema-2 data until F1 verifies writer & history. TS zero-diagnostic success needs a process check. Kotlin refusal is Partial. Existing Go modules still need callers.
- [x] Collect R5 · ten Claude returns & Savant. Oracle R2 identified padded revisions accepted as equal. Fixed in `44befc78`. R3 missed three human evaluations. Corrected group, output mode, invalid arrays, duplicate or absent IDs, card modes & linked CLI root in `8ffa1670`. Class A passed 10/10 on that commit, six ran. [Board update](https://github.com/bogusyogi/orthic/issues/38#issuecomment-7655419730).
- [x] T1 declaration census · independent manifest read counted 845 suite cases plus 144 audit patterns in 65 files across 45 skills. Go CLI now has opt-in `--eval-inventory`. No execution, full structural parity or model proof implied.
- [x] R5–R8 source · `4624c2ca` enforces package name, format, compat, alias domain & Dispatch invocation policy. `df4ed738` binds receipt identities and keeps cwd payload-only under C04. `df3c0d5a` adds schema-1 inventory hashing, ShellCheck path selection, retained unresolved records & malformed Unicode rejection. Class A 10/10 on 4624c2ca & df3c0d5a, each six ran. Independent source review covered digest, hook cwd & receipt structure. No runtime verdict.
- [x] R11–R14 source · `3aaa71d8` reads SQLite schema versions without opening either store for writing. `551c627a` checks Git object widths, reconciles supplied workspace operands & exposes structural receipt checks. `8e1479e3` compares derived library metadata, checks eval routing & retains native CodeRight fields. Class A passed 10/10 at 551c627a & 8e1479e3, six executed each. Runtime proof pending.
- [x] Source R15–20 · `ea12f5fc` alias pin validation, `72db218f` & `79069250` loop recovery, `21e3d6e3` benchmark fixtures 1–9 & Dispatch launch-failure case, `21c1fec2` ordered ShellCheck evidence, `467f74dd` required Go check matrix & orphan accounting. Class A 10/10 at ea12f5fc, 79069250, 21c1fec2 & 467f74dd. Comment check at 72db218f failed before repair. All local.
- [ ] #178 · verify Go test names, successful scoped recovery, same-batch dedup & cross-session ledger with real host. RustRight Dell sent local commit refs via Pulse bf8c7ac3. No installation or runtime proof. Check r21hook.
- [ ] H1/T1 · verify 845 suite declarations & 144 pattern cases through actual Go consumer. Run and score blind benchmarks. Wire Dispatch launch-failure eval after schema review. R15 & R17 Savant misread the request. No review credit.
- [ ] G1 · verify installed host entry paths & C04 native payload handling. Test actual Go host adapter before retirement.
- [ ] K/L · shell source digest, evidence digest & ordinal checks wired for full root array. Compare to independently captured raw report, prove denominator, root normalization & tool execution. R21 pair, Kotlin & receipt work pending. No scanner retirement.
- [ ] N1 · verify matrix & workspace via execution. Evidence inputs remain caller supplied. Target syntax alone cannot prove availability.
- [x] R21–24 source · `0a4c90fc` compares supplied receipt result fields. `197d3d8a` checks persisted records against raw ShellCheck reports by ordinal. `93567673` accounts for Go package failures hidden by successful tail pipelines. `478aff4b` separates Kotlin source selection from typed readiness. Class A 10/10 on each, six executed. No runtime or installation proof.
- [x] R25–26 source · `dfebeaca` scopes #178 to Go package & filter, including simple named alternatives. `0c303cc8` adds --provider-result, canonical digest computation, strict wire parsing, coverage binding, independent positive vector & tamper cases. Both passed Class A 10/10, six ran. No runtime proof. RightKit 0.1.1 evidence source is ../rightkit/crates/rightkit-evidence-contracts/src/provider.rs & canonical.rs.
- [ ] Result parity · Oracle source review cleared finite float formatting, duplicate rejection & overcounts. Run malformed & mismatch fixtures after approval. Still missing MAC verification, independent request gaps, delivery & lens evidence.
- [x] R27–28 · Collected 11 returns in D:/scratch/legion-integration-20261212. `8d5a34ee` preserves eight packet gap families. `5fcfc1ce` binds Kotlin inventory & reports counts only. Class A 10/10 on combined source, six ran. Oracle reviewed packet rules, Kotlin wiring & receipt math. Retained leading plus in oversize parsing after checking [Rust u64](https://doc.rust-lang.org/std/primitive.u64.html#method.from_str_radix). Blueprint `xxh128:fc8f570bb5d40e5c1d7e5f37d5506595` indexed dfebeaca, refresh timed out, search partial.
- [x] R29–32 source · `b6bc193d` verifies packet digests & extracts eight gap families. `7860db33` ports Go failure families, signatures & explicit pass recovery. Corrected unknown exit handling & Python Unicode hash vector. Each passed 10 Class A checks, six ran. Runtime & hook dispatch open. Blueprint `xxh128:b7d323cbfce46fd96a9345ee9a759b34` at 9dcc1689, search partial.
- [x] [Queue #85](https://github.com/bogusyogi/orthic/issues/85) · RightKit #1292 & #1495 have source, #1849 partial. Evidence posted. No package qualification claimed.
- [ ] Mac hook reports · RightKit owns git apply & redirect parsing. Investigate assertion count in core/lib/checks.py:249, require evidence before exempting removed helpers. #178 local only, install outstanding.
- [x] R33–35 · `346aa062` JS Unicode version matching & digest pin checks. `86f71d91` accepts a separate packet & expected digest with full provider results, rejects gaps & withholds values. `696cac66` binds Python file selection, nested package decisions & missing facts to inventory. Oracle source reviews returned. Class A 10/10 each, six executed. No tool ran on target code. Blueprint `xxh128:b7d323cbfce46fd96a9345ee9a759b34` at 9dcc1689 stale after resident timeout, search partial.
- [x] R36–38 source · `8b19629a` checks content SHA-256 & Git oversize identities. `67695884` binds Python byte staging to inventory & checks JS probe exits. `102e6d75` ports Go failure entries & refusal signatures. Combined Class A 10/10 on 102e6d75, six ran. The mixed-error objection was not reproduced in source. Only Go test/assert evidence counts against package-only scope in both implementations. Added a two-fingerprint fixture, pending execution.
- [x] R38–39 source · `76793e06` MAC verification, `e071b5bf` authenticated comparison & Python input manifests, `2a3ec835` JS/TS selection, source verification, Oxlint & Biome. Recovered both DNS-interrupted workers through Codex. Fixed malformed reports, zero-file ambiguity, invalid Unicode, gapped units & receipt fixture. Combined Class A 10/10 at 2a3ec835, six ran. No runtime proof. Blueprint refresh failed, partial search, last stale generation `xxh128:f33edb82d42254528eaa855c1ebdb4c5`, revision unavailable.
- [x] R40–41 local source · dfde1b4e binds Python source & staged bytes to frozen manifest, rejects NUL & separator aliases. 658900e3 parses recorded Ruff & mypy reports, rejects null Ruff arrays & duplicate fields, preserves Rust diagnostic limits. Formatting & scoped whitespace checks only. Blueprint generation xxh128:882c63983a5794a5bb0e793ab40c7c8e stale at checkout 7b43d9db, indexed revision unavailable, refresh timed out, search partial.
- [x] R42–43 local source · 1fc5bc83 pins source & stage roots, bounds directory reads, checks file identity before/after reads & shares host path policy with selector. 2d2218c7 reconciles mypy affected paths, checked files & errors. gofmt & scoped whitespace checks only. Blueprint status/refresh timed out at e0a82662, partial inventory search, last stale generation xxh128:882c63983a5794a5bb0e793ab40c7c8e, indexed revision unavailable.
- [x] R44 local source · b49d24ac Python compile JSONL exact file completion & diagnostics. 640c22f8 JS unit reports require frozen inventory, keep unrelated gaps visible with valid findings, validate paths before truncation. Scoped whitespace checks & gofmt only. At 329e9441 Blueprint refresh timed out, inventory search partial, last stale generation xxh128:882c63983a5794a5bb0e793ab40c7c8e, indexed revision unavailable.
- [x] R45 local source · c6f4bb97 wheel metadata, expanded-size limit including directory headers, RECORD hashes & membership. 60d8d990 staged compile, Ruff & mypy report validation. No execution proof. Formatting & scoped whitespace checks only. Blueprint at 9f285ac0 timed out, search partial, last stale generation xxh128:882c63983a5794a5bb0e793ab40c7c8e, indexed revision unavailable.
- [x] Board #85 comment 7659643129 · posted requested split through 9f285ac0. Of first 35, one restores 999 library files, six depend on or mix verifier changes, 18 implementation candidates, ten docs. Every descendant carries private history. No push.
- [ ] R46 · Reconcile Oracle on JS recorded CLI, Python reports, hook policy & publication dependencies. Wire real consumers, verify parity under authorized gate. Keep host & epoch provenance separate from receipt MAC.
- [ ] Go route · Installed Dell gate.exe run --help confirms --workspace support. Required D:/scratch/gate-ready/run-batch.sh absent. Mac SSH failed hostname resolution. Recover wrapper route before requesting Go qualification. No build authorization from this record.
- [ ] F1 · verify both SQLite stores against observed version, investigate newer store independently. No driver or migration authority assumed.
- [x] Blueprint · `551c627a` generation `xxh128:5006eac110bfe7b90a1dac3450b9b815`, `8e1479e3` generation `xxh128:776b62d8c6b9fb444146242faf5eb766`. Inventory search partial after refresh, direct sources checked.
- [ ] Codex discovery · installed 1.0.1 cache has ten SKILL.md files. Four omitted from this thread all set allow_implicit_invocation to false. Trace host visibility before changing any install.
- [x] Blueprint · `b155b751` generation `xxh128:8e15ba70b19c7af4751c059077d8fe9b`, `44befc78` generation `xxh128:e6f3579e105bcd8812fcd30a91df368d`, `8ffa1670` generation `xxh128:497eef6999bd3687cacce83755959793`. Last search partial, checked direct sources.
- [ ] H1 · r1library, r1alias, r1cli. Verify source manifest & alias integrity, reject malformed metadata, missing targets & parent symlinks. Wire separate CLI outcomes. Go gate already declares skill-library/library & adapters/plugin/library.lock.json inputs. Verify against real checkout & adverse cases.
- [ ] G1 · r1hooks. Preserve child refusal on Windows. Verify missing-runtime behavior in each host. Keep mandatory & optional outcomes distinct.
- [ ] K1 · r1a2 & r1savant. Establish real persisted inventory, selectors, result fields & provenance. Reject circular denominators. Retain UNKNOWN where evidence is absent.
- [ ] N1 · r1go. Reconcile Go module & variant evidence including nested modules. Keep separate from activation.
- [ ] O1 · r1matrix. Verify Python selectors, TypeScript tool failure, Rust tool availability, Tauri frontend reachability & Go gaps against source. Record a failing case & control for each.
- [ ] J1 · r1dispatch. Capture behavior tests for real assignment, guide-only, disjoint ownership, cap, refill, stale base, unavailable executor & cancellation.
- [ ] Q1 · r1reasons. Trace 17 model obligations & variant follow-up to actual providers. Identify required proof per trigger.
- [ ] Integration · inspect each changed path, repair defects, obtain independent Oracle review, commit by owner, run authorized checks on exact SHA, record failures & repair. No public push containing the restored library while visibility remains unresolved.

## Remaining work in dependency order

Independent rows may proceed together. Use the linked plan for prerequisites & evidence per surface.

- [ ] B · Inventory all binaries, hooks, Python & shell tools, Rust crates, Apple helpers, projections, consumers, workflows & releases. Record owner, successor, retirement rationale & rollback.
- [ ] C · Freeze real positive, negative, interruption & unavailable cases per CLI, hook & report. Save inputs, outputs, exit codes, revisions & side effects.
- [ ] D · Check ten commands, five aliases, host discovery, dependency declarations, Wake policy, Oracle duplication & stale catalog. Verify Codex plugin plus standalone mode against actual install.
- [ ] E · Confirm Go version, single module, invocation map, supported hosts & reversible switch for every executable.
- [ ] F · Port paths, identity, state & configuration. Verify historical stores, schema rejection without mutation, Mac schema-2 issue & recovery.
- [ ] G · Replace Python hooks, Guard, stop/retry, session isolation & cancellation with Go. Verify denial, timeout, missing runtime & latency on Windows, macOS & supported Linux hosts.
- [ ] H · Port developer CLI, generator, adapter validation, lock handling, packaging, manifest & dependency closure to Go. Compare byte-level artifacts & install behavior.
- [ ] I2 · Confirm 45 shared skills, ten entries & one resolution per host. Verify Dell plugin refresh, Mac compatibility, terminal & Prana job with same pin, memory isolation, revoked grants, retries & rollback.
- [ ] J · Prove Dispatch works on real executor connections including offline/manual returns, cap four by default, user-directed ten & immediate independent refill. Verify before closure of #176.
- [ ] K · Bind Git scope to immutable inputs. Implement Go comparison reader with redacted output, malformed-input handling & complete missing/extra accounting. Inventory alone never proves coverage.
- [ ] L · Compare actual ShellCheck run without rerunning scanner. Then source-only vs typed Kotlin & disputed model findings. Require match, mismatch & incomplete cases.
- [ ] M · [Provider map](audit-provider-map.md). Verify every rule, selector, severity, exclusion, candidate consumer, alias & runtime entry for 52 deterministic checks & 30 generators. No retirement from metadata alone.
- [ ] N · Verify modules, workspaces, packages, tags, target OS/architecture, CGO, skipped packages, race support, vet, dependency & concurrency checks on real projects.
- [ ] O · [Coverage floor](audit-coverage.md). Prove Python, JS/TS, Node, React, Rust, Tauri & IPC findings with historical defects, controls, real tools & independent semantic review.
- [ ] P · Prove SQL, native, mobile, JVM, .NET, shell, infrastructure, automation, runtime & visual coverage where applicable. Account for unavailable tools explicitly.
- [ ] Q · Port reasoning contracts, blind reviewer isolation, sealed inputs, capability & independent follow-up. Reconcile every expected packet & preserve material gaps.
- [ ] R · Keep review, PR review & Audit separate. Verify trusted base policy, stale revision rejection, adjudication, deduplication, P0/BLOCK, P1, UNKNOWN & no implicit posting.
- [ ] S · Port remaining CLI, research, platform integration & Apple helper behavior with host-specific negative tests.
- [ ] T · Exercise every skill, command & role against trigger, misuse, missing context, pressure & recovery cases. Wire live model observations. Static checks alone cannot close evals.
- [ ] U · Benchmark pinned pstack, Matt Pocock & Superpowers with held-out tasks, matched models/tools, blind scoring, time, usage & reruns. Compare Spark/Haiku separately.
- [ ] V · Extract Legion-specific policy from RightKit. Preserve shared mechanics. Reconcile Orthic #62, #67, #68, #69 responsibilities. Submit actual RightKit changes to reviewer with PR, SHA, evidence & blockers. Own any resulting authorized package release.
- [ ] W · Replace Rust CI, build, installer, update & rollback routes. Resolve #79 with no-Rust-change & single-crate evidence. Keep CI disabled until authorized. Check release-candidate & regenerate caches separately.
- [ ] X · Compare old/new on identical inputs. Investigate missing detections, extra false positives, classification & availability losses. Require real evidence for every retained obligation.
- [ ] Y · Reconcile C09 & ownership contracts. Remove only proven replacements, Rust implementation, Cargo plumbing, obsolete Python & unused dependencies. Record retirement fragments, retain inert regression data & readable reports.
- [ ] Z1 · After A–Y, independently verify no Rust implementation or Cargo requirement, installed Go workflows, deterministic & model coverage, recovery & host compatibility.
- [ ] Z2 · Only after Z1, coordinate Prana Dell & Membrane Mac. Freeze digests, move all skill assets, code, hooks, scripts, binaries, aliases, providers, tests, evals, schemas, packaging & projections together. Verify consumers once each, rollback & retire obsolete copies. Leave Legion roles & doctrine. Close issues & stop wake after proof.

## Holds & evidence

- [ ] Resolve [Orthic #41](https://github.com/bogusyogi/orthic/issues/41) distribution status for audit, audit-fix, audit-visual, brand & foundation before publishing library content. Separate release authorization from source development.
- [ ] Keep gate, build, install, publication & CI actions within live permissions. Record exact commit, scan results, commands & evidence for decisions.
- [ ] R40-41 source integration took 17 minutes from wake to commit. Use that for comparable batches only. Overall ETA unmeasured until a representative provider reaches verified parity. Never sum concurrent worker times.
