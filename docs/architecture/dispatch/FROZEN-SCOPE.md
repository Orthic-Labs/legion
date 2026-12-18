# Frozen scope

`legion audit <folder>` freezes the files it will judge before any check runs. The list is `files.json` in the run folder `<folder>/.audit/<id>/`: one row per file with its path, its SHA-256 and whether a reviewer can read it. Files that are binary, over 256 KiB, symlinks or unreadable are listed with the reason and are not judged. Git-tracked files and untracked files that git does not ignore are listed; `.git`, `.audit`, `node_modules` and `target` are not.

`facts.json` records the commit, the tree and whether the working tree differs from that commit, and the digest of `files.json`. The same folder at the same commit gives the same `facts.json`.

A reviewer result is accepted only against this list: its `planDigest` must be the digest of `files.json`, every file of its unit must still match the frozen SHA-256, and every quote must equal whole lines of a file in the unit.

Classification reads paths only. It runs no scanner and no model. A frozen list alone never grants PASS.
