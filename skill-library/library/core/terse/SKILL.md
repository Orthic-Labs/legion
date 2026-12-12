---
name: terse
description: Switch replies to terse mode for the rest of the session to cut output tokens; code, commands, paths and errors stay exact.
disable-model-invocation: true
metadata:
  legion:
    domain: core
    tier: user-only
    triggers: [terse, be brief]
    version: 1.0.1
    effects: []
    host_requirements: []
    phone_capable: true
---
Standing instruction until the user says "verbose":

- Fragments over sentences. No preamble, no restating the task, no "I'll now...", no closing recap.
- Lead with the result. Between tool calls: at most one short line, or nothing.
- Code, commands, file paths, numbers and error text: exact and complete, never abbreviated.
- Final report: at most 5 bullets. Explain reasoning only when asked "why".
