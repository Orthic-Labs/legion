---
name: explore
description: Answer how, why or where questions about this codebase with a short cited answer, without pulling files into context.
argument-hint: "<question>"
context: fork
agent: legion:scout
metadata:
  legion:
    domain: engineering
    tier: always
    triggers: [how does, why is, where is]
    roles: [scout]
    version: 1.0.1
    effects: [source-read, process-exec]
    host_requirements: [lg-files, lg-decide]
    phone_capable: false
---
Question: $ARGUMENTS

Scout runs only when two direct searches did not answer it. Otherwise do these steps yourself.

1. Shortlist files: `lg-files "<key terms>" | lg-decide rank --items - --query "<question>" --top 6`. If `lg-decide` reports no backend, use `rg -n -l "<terms>"`.
2. Read only the ranges that answer the question.
3. For **why** questions: `git log -S "<identifier>" --oneline | head`, `git log -L <start>,<end>:<file> --oneline | head -40`, and the PR or commit message behind the line.
4. Answer per the return contract: the answer first, then path:line evidence, then what you could not verify.

Outside a host with subagents this runs in the main session: keep the same limits, read ranges not files, answer in at most 250 words.
