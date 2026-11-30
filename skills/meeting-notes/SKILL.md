---
name: meeting-notes
description: "Use when the user has a meeting transcript, recording summary, call notes or chat thread and wants the notes written up: \"turn this meeting into actions\", \"what did we decide\", \"who owns what\", \"summarise this call\", \"write the follow-up\". Produces decisions, action items with owner and due date, open questions and a draft follow-up message from the source, and never sends or posts anything. Not for live transcription or for coaching a speaker's style."
kind: capability
capabilityClass: workflow
discoverability: public
domain: null
operations:
  - analyze
  - produce
effects:
  - source-read
  - artifact-write
hostRequirements: []
---

# Meeting notes

Turns a transcript or rough notes into decisions, owned actions and a draft follow-up. It reads the
source the user names and writes a notes file or a reply. It never sends, posts, schedules or
assigns anything.

## Approval lines

- Never send, post, email, message, invite or assign anything. A follow-up is a draft for the user
  to send themselves.
- Never create tasks, tickets or calendar entries in another tool. List them as proposed items; act
  only on the user's explicit yes naming the tool.
- Delete nothing. If the user asks to clear a transcript, move it to the Trash only after an
  explicit yes; never delete permanently.

## Access

Name the source before reading it: a file path the user gave, a pasted text, or a connected meeting
or notes account the user pointed to (state which account and which meeting). Use only that
connection, read-only. Credentials stay in the host's vault or connector; never ask for a password,
token or key in chat, and never write one into the notes. If the source is not reachable, say so
and ask for a file or pasted text.

## Method

1. **Fix the scope.** Confirm which meeting or meetings, their dates and the attendee list from the
   source. If several transcripts are given, treat each as its own meeting and add a short roll-up.
2. **Read the whole source** before writing. Note speaker labels, timestamps and any language the
   source marks as unclear.
3. **Extract, do not invent.** Every item must trace to a quoted or paraphrased line in the source.
   If an owner, date or number is not stated, write `unassigned` or `no date given`; never guess.
4. **Write the notes** in this order:
   - **Summary**: three sentences at most: purpose, outcome, what changes next.
   - **Decisions**: one line each, with who decided and the reason if it was stated.
   - **Actions**: a table with Action, Owner, Due, Source (timestamp or line), Status `proposed`.
   - **Open questions**: unresolved points, who was to answer, and by when if stated.
   - **Risks or blockers**: only those raised in the meeting.
   - **Follow-up draft**: a short message to the attendees listing decisions and actions. Label it
     `DRAFT, not sent`.
5. **Separate commitments from ideas.** "I'll do X" and "please do X, agreed" are actions. "We could
   X" is an open question or an idea, not an action.
6. **Check before returning.** Each action has one owner or is marked unassigned; no action appears
   twice; names match the attendee list; nothing in the notes contradicts the source; no secrets or
   private details beyond what the user asked for.

## Output

Return the notes in the reply, or write them to the file path the user names (default: next to the
source, named `<source-name>-notes.md`, never overwriting an existing file). End with the count of
decisions, actions and open questions, and what you could not determine.

## Not this skill

Live transcription, recording audio, scoring a person's speaking habits or filler words, and any
sending of the follow-up. If the user wants communication coaching, say it is outside this skill and
offer to pull the quoted passages only.
