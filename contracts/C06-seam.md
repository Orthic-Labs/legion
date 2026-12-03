# C06: Seam

Status: frozen at tag `contracts-1.0.1`. Base: `ee742afb`.
Sources: `ARCHITECTURE.md` §9 and §12, `IMPLEMENTATION-PLAN.md` §3 (C06) and §4 (L03), `contracts/C01` for lane ownership, and ADR-BP-0001 section 2 for the query commands. The Blueprint status shape is new here. The protocol around it is C04's and is not restated.

Lines marked "(defined here)" are not in the base plan.

## Shape: affected

```python
affected(paths: list[str], tree: str) -> dict
```

`paths` are repository-relative (C13 `norm_path`). `tree` is the working-tree id (C13 `worktree_tree`).

Return keys:

| Key | Type | Rule |
| --- | --- | --- |
| `status` | `"ok"` or `"unavailable"` | Required. |
| `packages` | list of string | Empty when unavailable. |
| `tests` | list of string | Empty when unavailable. |
| `inputs` | list of string | Input files the build depends on. Empty when unavailable. |
| `provider` | `"manifest"` or `"blueprint"` | Required. |
| `precision` | `"package"` or `"symbol"` | Required. |
| `reason` | string, at most 200 characters | Required when `status` is `unavailable` (defined here). |

## Shape: diagnostics

```python
diagnostics(paths: list[str], tree: str) -> dict
```

Return keys: `status` (`"ok"` or `"unavailable"`), `items` (list), and `reason` (required when unavailable, defined here).

Each item:

| Key | Type | Rule |
| --- | --- | --- |
| `path` | string | Repository-relative. |
| `line`, `col` | integer | At least 1 (defined here). |
| `severity` | `"error"`, `"warning"` or `"info"` | Defined here. |
| `code` | string | Provider's code. |
| `message` | string | Provider's text, treated as data. |
| `source` | string | Name of the tool that produced the item. |
| `content_hash` | string | Digest of the file content the item was computed from (defined here). |

## Shape: Blueprint status (metadata only)

The status pass-through carries metadata only: revision, counts, paths, symbol names and query commands. No file content, no symbol bodies (final plan, change 12).

```json
{
  "marker": "legion:blueprint-status",
  "trust": "untrusted-data",
  "status": "ok",
  "revision": "<string, at most 40 characters>",
  "stale_paths": 0,
  "query_commands": ["pulse blueprint status", "pulse blueprint search <text>", "pulse blueprint impact <node>"],
  "label": null,
  "reason": null
}
```

| Key | Type | Rule |
| --- | --- | --- |
| `marker` | literal | Always `legion:blueprint-status` (defined here). So use can be counted. |
| `trust` | literal | Always `untrusted-data` (defined here). |
| `status` | `"ok"` or `"unavailable"` | Required. |
| `revision` | string or null | At most 40 characters. Null when unavailable. |
| `stale_paths` | integer at least 0, or null | Null when unavailable. |
| `query_commands` | list of string | At most 4 items, each at most 120 characters (defined here). Each is one of `pulse blueprint status`, `pulse blueprint search <text>` or `pulse blueprint impact <node>` (ADR-BP-0001, section 2), or the same with `membrane blueprint` in place of `pulse blueprint` (defined here; Blueprint rev 2.1). Empty when unavailable. |
| `label` | object or null | Optional (defined here; Blueprint rev 2.1). Blueprint's four-part answer label: `{"freshness": string, "coverage": string, "precision": string, "completeness": string}`, each at most 24 characters. `null` or absent in 1.0.1. |
| `reason` | string or null | At most 200 characters (defined here). Required when unavailable. |

Rendered line, at most 400 characters (the separate budget in C12):

- When `ok`: `Blueprint revision <revision>; <stale_paths> stale paths; query with: <query_commands joined by "; ">` (defined here). When `label` is present the line is `Blueprint revision <revision>; <stale_paths> stale paths; label: <freshness>/<coverage>/<precision>/<completeness>; query with: ...` (defined here; Blueprint rev 2.1). Over 400 characters, `query_commands` are dropped first, then the label.
- When unavailable, the fixed line, exact: `Blueprint unavailable: <reason>; use git and rg, say so in the output`

## Example

`affected` for a Cargo path, manifest provider:

```json
{"status":"ok","packages":["engine/crates/legion-runtime"],"tests":[],"inputs":["engine/crates/legion-runtime/src/lib.rs","engine/Cargo.lock"],"provider":"manifest","precision":"package"}
```

Illustrative input and output.

## Rules

- C06-R01. The seam has two functions, `affected` and `diagnostics`, with the arguments and keys above. Nothing else in the seam is public.
- C06-R02. `status` is `ok` or `unavailable`. Unavailable is never read as "no problems" and never as a pass. The caller records the rung as `not-run (unavailable)` (ARCH §9).
- C06-R03. `reason` is required on every unavailable result (defined here).
- C06-R04. `precision` is `package` for the manifest provider. `symbol` is possible only from the blueprint provider.
- C06-R05. The manifest provider reads Cargo, SwiftPM, npm workspaces and pyproject, plus the git diff. Its `diagnostics` always returns `unavailable`.
- C06-R06. The blueprint provider is optional. When it is not configured, the manifest provider is used, with no error.
- C06-R07. `inputs` is the list C05 uses for the input-file digest. The dedupe key is the broker job kind, that digest and the toolchain digest. The command text is not part of the key (final plan, change 8).
- C06-R08. The Blueprint status block has the keys above, and `marker` and `trust` are the literal values above (defined here).
- C06-R09. The rendered Blueprint line is at most 400 characters. The unavailable line is exact (C12 holds the budget).
- C06-R10. The Blueprint status block holds metadata only. Adding file content or symbol bodies to it is an error.
- C06-R11. The Blueprint status never refuses anything. The design rejects refusal hooks (final plan, change 12).
- C06-R12. The deadline, the one-wait rule, the kill switch and the injection points are C04's. C06 does not restate them.
- C06-R13. (Reserved; defined here; Blueprint rev 2.1.) Legion never requires `exact`, a certificate or a completeness of `exact`. Until Blueprint's work order 07.2 issues certificates, Legion acts only on conditions of rank 4 and above, and Blueprint refuses every `exact` request. No seam result is read as an `exact` answer.

## Not verified

- Blueprint rev 2.1 (`bp-final-rev2`, packages 03 to 06 and `02-architecture.md` lines 255 to 270): the `label` key, its field names and the `membrane blueprint` form of the query commands are defined here from the pack's wording (four labels: freshness, coverage, precision, completeness). The pack gives no JSON shape for them.
- The field names come from the base plan's wording: revision, stale path count and query commands. ADR-BP-0001 (architecture v2, 3 Dec 2026, Proposed) was read for the three query commands only (section 2).
- Membrane's hook output format: not verified. No sample of the hook output was read, so the commands come from the ADR, not from the hook output.
- Whether `diagnostics` from any provider other than `manifest` exists in 1.0.1. The base plan names none.
