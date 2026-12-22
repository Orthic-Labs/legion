# audit-bench

Benchmark seed for Audit v2 (design ADR-6, phase 1). It measures what an installed `legion audit`
finds in small repositories whose defects were planted on purpose, so engine changes can be gated
on recall, location recall, clean rate and precision bounds instead of on impressions.

## Layout

```
evals/audit-bench/
  README.md
  build-fixtures.sh              rebuilds the bundles deterministically
  fixtures/
    <name>.bundle                git bundle of the fixture repository
    <name>.cases.json            planted and clean cases for that bundle
  apps/
    tauri-mail/                  one small synthetic app with planted defects that cross files, a clean
                                 counterpart for each and a pinned dependency (see its README)
```

`apps/tauri-mail` is a synthetic fixture. It is not a measured recall gain: no old-versus-new
comparison has been run on it.

Seed corpus: `rust-ledger`, `ts-orders`, `py-inventory`, `audit-behavior`, `heldout-controls` (see
`build-fixtures.sh` for sources).

## Fixture repositories

Each bundle holds `main` (the base commit, tagged `base`) and one tag per case. A case is exactly one
commit on a detached branch off `base`, so cases never see one another's changes. Commit ids are
stable because the build fixes author, date and file content.

Rebuild (work dir must be new or empty, and on a large volume):

```
evals/audit-bench/build-fixtures.sh <work-dir>
```

## cases.json

```json
{
  "schema": "legion-audit-bench-cases/1",
  "fixture": "rust-ledger",
  "split": "tuning",
  "language": "rust",
  "base": "base",
  "cases": [
    {
      "id": "rust-cr-frozen-debit",
      "kind": "planted",
      "scope": "range:base..rust-cr-frozen-debit",
      "category": "caller-regression",
      "ruled": true,
      "ruling": "construction",
      "summary": "one line on what was planted",
      "expected": [
        {
          "path": "src/transfer.rs",
          "lineRange": [11, 11],
          "lens": "read-beyond-diff",
          "severity": "high",
          "alt": [{ "path": "src/account.rs", "lineRange": [20, 30] }]
        }
      ],
      "rulings": []
    }
  ]
}
```

| Field | Meaning |
| --- | --- |
| `split` | Fixture-level `tuning` or `heldout`; omitted metadata is reported as `unknown`. |
| `kind` | `planted` (a known defect) or `clean` (a change a human ruled defect-free). |
| `scope` | `range:A..B` audits `A..B` with `B` checked out; `commit:X` audits `X^..X`. Refs are tags or commit ids. |
| `category` | Planted cases only: `security`, `correctness`, `perf`, `lean` or `caller-regression`. |
| `ruled` | Defaults to `true`. `false` marks a row without a human ruling; it is never scored. |
| `ruling` | Free text naming the basis of the ruling. The seed rows use `construction`: the planter built the defect and wrote the expectation. |
| `expected[]` | One item per planted defect: location, rule or lens, severity. Clean cases list none. |
| `expected[].alt` | Other locations that also count as finding the item. |
| `rulings[]` | Optional rulings on extra finding locations in a planted case: `{path, lineRange, verdict: right\|wrong}`. They override expectation matching and resolve findings that would otherwise be unresolved. |

A caller regression is a change in one file that breaks behaviour in an unchanged caller. Its
primary expected site is the unchanged caller (finding it needs read-beyond-diff); the changed line
is listed under `alt`, so a reviewer that only flags the diff still gets recall credit but not caller
recall.

The seed contains 23 planted cases (4 caller regressions) and 14 clean changes. `audit-behavior`
adds Redis session TTL positives & controls, local `Map.set` & documentation URL controls, an
executable unpinned download, & two distinct Redis finding locations. `heldout-controls` is a separate
five-case held-out split with paired Redis expiry & executable-bootstrap controls. Unknown JSON fields
are rejected so a typo cannot silently drop a ruling.

## Run against the Go CLI

The [recovery evidence](../../docs/plans/2026-12-14-audit-recovery/RECOVERY-EVIDENCE.md) records measured runs. The original Rust benchmark driver has been retired. Use the same fixture bundles, labels, primary caller sites, alternatives & clean controls. Freeze the case list before running any review. Keep tuning, held-out & unruled populations distinct.

1. For each case, clone its bundle into a new private scratch directory. Resolve the tags from `scope` locally, check out the head detached & record both full commit IDs. Disable checkout hooks, external diffs & text conversion. Keep scoring files outside the checkout.
2. Run `legion audit <checkout>`. Save the printed run folder. Match the commit in `facts.json` to the case head & require a clean frozen checkout. Preserve raw scanner evidence separately from the review score.
3. Use `legion audit units <run> --unit-files 42 --unit-bytes 262144` for the paired fixture runs. Include unchanged files. A diff alone omits the primary site in caller regressions. Give the reviewer the diff & assigned source with no case ID, expected findings, rulings, split or clean labels.
4. Use a fresh context for each assigned lens & a separate reviewer for each group. The [host protocol](../../skill-library/library/engineering/audit/references/lens-subagents.md) covers `ingest`, `groups`, `challenge` & quote requirements. The fixture comparison uses correctness, minimize, performance & security. Keep each lens's obligation distinct. This restricted comparison cannot certify a whole audit.
5. Run `legion audit report <run>` then `legion audit verify <run>`. Check `status`, `problems` & `drift`. Exit 1 means BLOCK & 2 means UNKNOWN when the run is consistent. A missing, inconsistent or unfinished run remains in its planned denominator.

## Score paired runs

Measure each comparison arm separately on the exact same frozen inputs. Keep the model, parameters, source, reviewer questions & challenge rubric fixed within a pair. Preserve the first attempt. Report retries or prompt changes as separate experiments. Missing model usage, timing or price data stays unknown.

- Count a path hit when a confirmed finding names an expected or alternate path. Count a location hit only when the source line overlaps the corresponding range. These proxies still require semantic review.
- Count caller credit only at the primary unchanged caller. Record missed defects & caller misses by case. Two expected locations count separately.
- Count a clean case once even when it has several findings. Apply explicit rulings first. On planted cases, keep extra findings unresolved until checked. For precision bounds, count unresolved items first as wrong, then as right.
- Compare raw candidate locations separately. Never infer final model recall from scanner hits. Keep confirmed, refuted, uncertain, rejected, missing & unstarted answers distinct.
- Report differences by split & case, then resolve disagreements against the source independently. Report observed variation without extrapolating a confidence interval or accepting a missed regression on aggregate scores.

## Constructed lens controls

The files in `capsules/` define one planted & one clean case per ordinary lens. Freeze every `files` entry exactly in its own scratch directory. Keep expectations, forbidden claims, case identity & scoring metadata outside the directory. Validate each `requiredEvidence` path & line range against those source bytes before calling a reviewer.

Run the ordinary command, then plan units with repeated `--context-file <relative-path>` arguments for supporting Markdown. Verify every required path appears in the assigned lens's files or explicit context with a matching digest. Context earns no assignment credit. Send the assigned source, applicable contract & supporting files to a fresh reviewer, withhold expected answers, then independently challenge findings. Repeat both sides of every pair. Score missing evidence, forbidden claims & wrong locations separately.

These controls exercise the 15 source lenses. Independent observation decisions, relationship assessments & follow-up after confirmation have separate triggers. No model calls run as part of compilation or unit tests.
