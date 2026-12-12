---
name: file-organization
description: "Use when a named folder needs tidying: clean up, find duplicates, rename or restructure. Plans first; moves and trash only on a yes."
metadata:
  legion:
    domain: operations
    tier: domain
    version: 1.0.1
    effects: [source-read, repository-write]
    host_requirements: []
    phone_capable: true
---

# File organization

Surveys a folder the user names, proposes a structure, and carries it out only after the user approves the plan. The default is to change nothing.

## Approval lines

- Show the full move and rename plan first and act only on the user's yes. A yes to one plan does not cover a later or larger one.
- Never delete without an explicit yes naming the files or the exact group. Use the Trash so the user can restore; never permanently delete, and never empty the Trash.
- Never touch files outside the named folders, hidden or system files, application bundles, version control folders, project source trees, or anything the user did not name.
- Overwrite nothing. On a name clash keep both with a suffix, or skip and report.

## Access

Name the folders in scope before reading. Cloud drives or other accounts are used only through the connection the user names, stated back to them. Credentials stay in the host's vault; never ask for a password or token in chat. Personal storage the user has not named is off limits.

## Method

1. **Scope.** Confirm the folders and the goal (declutter, find duplicates, new structure, rename only). If the goal is unclear, ask once.
2. **Survey, read-only.** List files by type, size, age and name pattern; count by extension; note the largest, the oldest, and anything untouched for a long time. Report briefly.
3. **Find duplicates** by size first, then a content hash on same-size candidates; never judge by name alone. Present each group with paths, sizes and dates, and recommend which to keep (best-named location, or newest) as a recommendation only.
4. **Propose a structure.** Few levels, plain names, what the user already uses. Group by purpose or project, then type. Reuse existing folders before creating new ones. Dates as `YYYY-MM-DD`, no stray spaces or characters, descriptive stems; keep extensions.
5. **Show the plan** as a table: current path, proposed path, action (move, rename, archive, trash-candidate), reason. Mark trash-candidates separately and unselected, with total counts and sizes. Wait for the yes; accept edits and re-show changed rows.
6. **Apply** approved rows only, in small batches. Move, do not copy, unless asked. After each batch verify destinations exist and sources are gone; stop on the first failure.
7. **Log.** Write an undo log to the destination root listing each old and new path. Never overwrite an existing log.
8. **Trash.** Move to the system Trash only the files the user explicitly approved, and say how to restore them.

## Output

Before acting: the survey and the plan. After: counts moved, renamed and trashed; anything skipped and why; the undo log path; what remains untidy. Do not claim a folder is clean beyond what was listed.

## Not this skill

Invoices and receipts (use invoice-filing), source repositories and build outputs, system cleaners, permanent deletion, and storage the user did not name.
