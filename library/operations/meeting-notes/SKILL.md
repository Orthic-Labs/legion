---
name: meeting-notes
description: "Use when a transcript or call notes need writing up into decisions, owned actions and a draft follow-up. Never sends or posts anything."
metadata:
  legion:
    domain: operations
    tier: domain
    version: 1.0.1
    effects: [source-read, artifact-write]
    host_requirements: []
    phone_capable: true
---

# Meeting notes

Turns a transcript or rough notes into decisions, owned actions and a draft follow-up. It reads the source the user names and writes a notes file or a reply. It never sends, posts, schedules or assigns anything.

## Approval lines

- Never send, post, email, message, invite or assign anything. A follow-up is a draft the user sends themselves.
- Never create tasks, tickets or calendar entries in another tool. List them as proposed items; act only on an explicit yes naming the tool.
- Delete nothing. To clear a transcript, move it to the Trash only after an explicit yes; never delete permanently.

## Access

Name the source before reading: a file path the user gave, pasted text, or a connected meeting or notes account the user pointed to (state the account and meeting). Use only that connection, read-only. Credentials stay in the host's vault or connector; never ask for a password, token or key in chat, and never write one into the notes. If the source is unreachable, say so and ask for a file or pasted text.

## Method

1. **Fix the scope.** Confirm the meeting or meetings, dates and attendee list from the source. Treat each transcript as its own meeting, with a short roll-up if several.
2. **Read the whole source** before writing. Note speaker labels, timestamps and any passage the source marks unclear.
3. **Extract, do not invent.** Every item traces to a quoted or paraphrased line. An unstated owner, date or number is `unassigned` or `no date given`; never guess.
4. **Write the notes**, in order:
   - **Summary**: three sentences at most: purpose, outcome, what changes next.
   - **Decisions**: one line each, with who decided and the stated reason.
   - **Actions**: a table with Action, Owner, Due, Source (timestamp or line), Status `proposed`.
   - **Open questions**: unresolved points, who answers, and by when if stated.
   - **Risks or blockers**: only those raised in the meeting.
   - **Follow-up draft**: a short message to attendees listing decisions and actions, labelled `DRAFT, not sent`.
5. **Separate commitments from ideas.** "I'll do X" and "please do X, agreed" are actions. "We could X" is an open question or idea.
6. **Check before returning.** Each action has one owner or is `unassigned`; no action appears twice; names match the attendee list; nothing contradicts the source; no secrets or private details beyond what the user asked for.

## Output

Return the notes in the reply, or write them to the path the user names (default: next to the source as `<source-name>-notes.md`, never overwriting). End with counts of decisions, actions and open questions, and what could not be determined.

## Not this skill

Live transcription, recording audio, scoring a speaker's habits or filler words, and sending the follow-up. For communication coaching, say it is outside this skill and offer to pull the quoted passages only.
