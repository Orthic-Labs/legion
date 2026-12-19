# Skill evidence

Use `legion skill-evidence [repo-root]` for a static inventory of `skills/`. This command does not cover the 45 skills in `skill-library/library/`. Count those separately. A skipped model case is still unverified.

| Result | What it establishes |
|---|---|
| Static assertion | A required or forbidden literal in the skill body matched its expectation |
| Manifest check | Files, metadata & digests agree with the selected source |
| Alias resolution | The requested command resolved to its intended target |
| Supplied observation | A recorded response met the scored expectations |
| Live run | A named model & host produced observable behavior on the frozen case |

The Go command reads top-level static cases from `evals/evals.json`. It checks `required_text` & `forbidden_text` against the case-sensitive body after frontmatter. Other modes are skipped. Unsupported or missing assertions remain unverified. Inspect the returned inventory, cases & counts even on success.

| Exit | Meaning |
|---|---|
| 0 | At least one static case passed & all evaluated cases passed |
| 1 | A static assertion failed |
| 2 | Invalid input, unverified assertion or no passing checks without a failure |

For model cases, record revision, bundle & input hashes, model, permissions, host, observed effects, output & trace. Verify these against the original task. The legacy `legion-dev run-skill-evals --observations` consumes supplied evidence. It does not run a model. A pressure test needs a fresh session, a realistic temptation to break the rule & independent scoring. Include a control where the requested action should succeed.
