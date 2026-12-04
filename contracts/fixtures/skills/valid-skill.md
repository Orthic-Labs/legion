---
name: example-skill
description: Use when a change touches several packages and needs a plan before any edit. Names the packages, the order and the checks, and keeps the plan to one page.
allowed-tools: [Read, Grep, Glob, lg-verify]
argument-hint: <change description>
metadata:
  legion:
    domain: engineering
    tier: always
    triggers: [plan, multi-package]
    roles: [alchemist]
    version: 1.0.1
    effects: [source-read]
    host_requirements: [lg-verify]
    phone_capable: false
---
Plan a change before editing.

1. List every package the change touches.
2. Order the edits so each package builds on the last.
3. Name the check that proves each edit.
4. Write the plan in one page and stop.
