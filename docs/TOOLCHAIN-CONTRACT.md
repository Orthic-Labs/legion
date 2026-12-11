# Toolchain contract

## [TC-01] Latest stable node and pnpm

Adrian, 2026-12-11: "do latest node and pnpm yes, move every single app to them, i don't want to find a single file with anything older causing issues down the line." Then: "when i asked for latest version, i expect latest version."

This repository pins the latest stable node and pnpm: node 26.15.0 and pnpm 12.29.0 on 2026-12-11. The pins are `packageManager` and `engines` in each `package.json`, CI `node-version` and `pnpm/action-setup`, `.nvmrc`, `.node-version`, Dockerfiles, setup scripts, docs that tell an agent what to run, and the pnpm self-pin in each pnpm 12 lockfile. When a newer stable release ships, every pin moves together. Dated records (audits, evidence, handoffs, dispatch packets, changelogs) keep the versions they recorded.

The workspace decision is RightKit GATE-CONTRACT GC-T26 (bogusyogi/rightkit#2239).
