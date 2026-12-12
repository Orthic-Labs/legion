# Frozen scope

Run the qualified `lg-audit-scope` on the exact Git tree. In Git Bash or Bash, set `OUTPUT` to a new path outside the checkout. Preserve NUL separators & fail if either process fails.

```bash
set -euo pipefail
sha=$(git rev-parse --verify "HEAD^{commit}")
git ls-tree -rz --full-tree "$sha" | lg-audit-scope "$sha" > "${OUTPUT:?set OUTPUT}"
```

The caller supplies the revision. Bind `declaredRevision` to the command transcript & compare `treeDigest` against the SHA-256 of the same raw stream. The CLI cannot authenticate a revision based on stdin.

Inspect totals, unclassified paths, nested Go modules, workspaces, other stacks, symlinks & submodules. Keep vendor, hidden, fixture & nonportable flags visible. JSX or TSX alone cannot confirm React. Classification reads paths only. It runs no scanner or model.

Invalid arguments, an input over 64 MiB or malformed records return 2. Discard partial output on failure. Account for every path before selecting checks. An inventory alone never grants PASS.
