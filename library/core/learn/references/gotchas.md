# gotchas.md: recording a recurring agent failure

`legion:learn` absorbs the retired gotchas skill. A gotcha turns a repeated agent failure into one durable repository lesson. It does not replace incident diagnosis, write speculation, or rewrite an existing history of lessons. Diagnosis, wake or ordinary delivery never creates a gotcha automatically. Phrases such as "record this gotcha", "save this lesson for future agents" or "we hit this failure again" route here only when the lesson is evidence-backed.

## Eligibility

All of the following before appending:

- at least two observed occurrences tied to the same symptom or failure pattern;
- a root cause established from source, command output, artifacts or other inspectable evidence;
- user-confirmed reasoning or correction, not an agent-only hypothesis;
- a concrete correction and prevention rule;
- evidence references another agent can inspect.

If any is missing, keep the observation transient, state what is missing, and write nothing durable. Never invent a root cause, occurrence, user confirmation or evidence reference.

## Append protocol

1. Resolve the repository root from the current workspace or git state. Target exactly `<repository-root>/gotchas.md`, never this skill's directory or an unrelated workspace.
2. Retrieve the applicable sections before writing. Read enough surrounding text to compare the normalized symptom, root cause, affected area and prevention; an exact or materially equivalent lesson is a duplicate. Do not inventory a whole gotchas file when the relevant sections are identifiable. For a duplicate, do not append or rewrite it: report its heading and any new evidence separately.
3. Append one concise Markdown entry at the end of the file. If the file is absent, create it with a `# Gotchas` heading followed by the entry. Preserve existing entries, formatting and unrelated changes.
4. Use exactly this field set, with concrete values rather than generic advice:

```markdown
### YYYY-MM-DD — short lesson title
- Symptom: <what repeated>
- Root cause: <confirmed cause>
- Correction: <what fixed or mitigated it>
- Prevention: <check or rule future agents must follow>
- Evidence: <paths, line numbers, command output, artifact ids, or user-confirmed observation>
```

5. Route the prevention by failure type: a mechanical miss gets a proposed deterministic check (test, lint or validator) in the entry or as a follow-up for the user; a miss of judgment gets a proposed reviewer standard, not a rule an agent can only self-attest.
6. Verify only that one entry was appended to the intended file and that no secret values were recorded. Do not run generators or alter source, tests, manifests or unrelated documentation.

## Evidence and safety

Evidence may cite a path, a line, a command and result, a task id or a concise user-confirmed observation. Redact credentials, tokens, personal data and proprietary payloads. "It probably..." is not evidence. A useful prevention rule is specific enough to check before the failure recurs.

When a duplicate exists, prefer no mutation. Update it only if the user explicitly asks to enrich that entry and the new material is verified. Treat dated machinery states, executable paths and enforcement claims in historic lessons as leads: verify them against current source or command evidence before using them as live facts. A gotcha entry is a lesson, not a license to broaden the current task's scope.

## Result contract

Return a compact result:

```text
status: appended | duplicate | not-ready
path: <repository-root>/gotchas.md
entry: <heading or none>
symptom: <short description>
root_cause: <confirmed cause or none>
evidence: <references or missing requirement>
```

Say `appended` only after the file contains the new entry. Say `duplicate` when equivalent content already exists. Say `not-ready` when repetition, user reasoning, correction, prevention or evidence is insufficient.
