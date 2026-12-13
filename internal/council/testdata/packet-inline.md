# EXTERNAL REVIEW PACKET — Inline sample

## 0. Packet Control

- **Created:** 2026-12-14T10:00:00Z
- **Mode:** PACKET_ONLY — DO_NOT_RUN_COUNCIL
- **Audience:** outside reviewer
- **Packet path:** INLINE
- **Requested response:** review

## 1. Problem in Plain Language

The release script drops a file.

## 2. User Intent

### Exact request

> Make the release script keep every file it packs, always.

### Desired outcome

All files kept.

### Definition of success

Count matches.

## 3. What Went Wrong

| Failure | Exact symptom/evidence | Consequence |
|---|---|---|
| File dropped | missing: a.txt | Broken release |

## 4. Current System & State

A script packs files.

## 5. Constraints & Invariants

- Output format
- Delete files
- No network

## 6. Existing Attempts & Inputs

| Attempt/input | Result | Keep, reject, or reconsider |
|---|---|---|
| Retry pack | Same failure | Reject it |

## 7. Evidence Bundle

Embed essential text, code, errors, schemas, or excerpts here. Do not rely on local-only path access.

```text
pack.sh: line 12: cp: cannot stat 'a.txt': No such file or directory; exit status 1 after the third retry attempt.
```

## 8. Known Unknowns

- None

## 9. Questions for Reviewer

1. What is root cause?
2. What exact design or wording changes close it?
3. Which bypasses or failure paths remain?
4. What should be enforced mechanically rather than requested in prose?
5. Which recommendations are must-fix vs optional value additions?

## 10. Response Contract

Return:

1. concise diagnosis;
2. must-fix findings with evidence;
3. concrete proposed changes;
4. failure-path / bypass analysis;
5. optional value additions;
6. final verdict: `READY_TO_IMPLEMENT` or `REVISE_PACKET`.

Do not assume access to old chat, local filesystem, or unstated context.
