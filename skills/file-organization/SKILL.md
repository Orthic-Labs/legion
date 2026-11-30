---
name: file-organization
description: "Use when the user's files or folders are a mess and they want them tidied: \"clean up my Downloads\", \"organise these folders\", \"find duplicates\", \"what can I archive\", \"rename these files properly\", \"suggest a better folder structure\". Surveys a named folder, proposes a move and rename plan, and acts only on the user's yes. Nothing is deleted without an explicit yes and the Trash is used, never permanent deletion. Not for invoices and receipts (use invoice-filing) or for source-code repositories."
kind: capability
capabilityClass: workflow
discoverability: public
domain: null
operations:
  - analyze
  - produce
  - execute
effects:
  - source-read
  - repository-write
hostRequirements: []
---

# File organization

Surveys a folder the user names, proposes a structure, and carries it out only after the user
approves the plan. The default is to change nothing.

## Approval lines

- Show the full move and rename plan first and act only on the user's yes. A yes to one plan does
  not cover a later or larger one.
- Never delete without an explicit yes naming the files or the exact group. Use the Trash so the
  user can restore; never permanently delete, and never empty the Trash.
- Never touch files outside the named folders, hidden or system files, application bundles, version
  control folders, project source trees, or anything the user did not name.
- Overwrite nothing. On a name clash keep both and add a suffix, or skip and report.

## Access

Name the folders in scope before reading. Cloud drives or other accounts are used only through the
connection the user names, stated back to them. Credentials stay in the host's vault; never ask for
a password or token in chat. Personal storage the user has not named is off limits.

## Method

1. **Scope.** Confirm the folder or folders and the goal (declutter, find duplicates, new structure,
   rename only). If the goal is unclear, ask once.
2. **Survey, read-only.** List files by type, size, age and name pattern; count by extension; note
   the largest files, the oldest, and anything untouched for a long time. Report this briefly.
3. **Find duplicates** by size first, then a content hash on same-size candidates. Never judge
   duplication by name alone. Present each group with paths, sizes and dates, and recommend which to
   keep (the one in the best-named location, or newest) as a recommendation only.
4. **Propose a structure.** Prefer few levels, plain names and what the user already uses. Group by
   purpose or project first, type second. Reuse existing folders before creating new ones. Propose
   consistent names: dates as `YYYY-MM-DD`, no stray spaces or characters, descriptive stems; keep
   extensions.
5. **Show the plan** as a table: current path, proposed path, action (move, rename, archive,
   trash-candidate), reason. Mark trash-candidates separately and unselected. Report total counts
   and sizes. Wait for the user's yes; accept edits and re-show changed rows.
6. **Apply** approved rows only, in small batches. Move, do not copy, unless asked. After each batch
   verify the destinations exist and the source is gone, and stop on the first failure.
7. **Log.** Write an undo log to the destination root listing each old and new path so every move can
   be reversed. Never overwrite an existing log.
8. **Trash.** Move to the Trash only the files the user explicitly approved, through the system
   Trash, and say how to restore them.

## Output

Before acting: the survey and the plan. After acting: counts moved, renamed and trashed, anything
skipped and why, the undo log path, and what remains untidy. Do not claim a folder is clean beyond
what was listed.

## Not this skill

Invoices and receipts (use invoice-filing), source repositories and build outputs, system cleaners,
permanent deletion, and anything on storage the user did not name.
