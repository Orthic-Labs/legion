# Capsule: tauri-mail

A small synthetic Tauri, React, Rust and SQLite app for qualifying the audit. `capsule.json` lists
each planted defect with its clean counterpart, one insufficient-evidence case and three held-out
variations. The `.fixture` suffix on manifests keeps build tools from treating this folder as a project.

Write it out:

    sh evals/audit-bench/apps/tauri-mail/materialize.sh /path/to/scratch/capsule

Plan it with the audit under test, without a model reviewer. The first command prints the run folder:

    legion audit /path/to/scratch/capsule/app
    legion audit units <run folder> --skill-dir skill-library/library/engineering/audit --dependency-root /path/to/scratch/capsule/deps

An older `legion` has neither `--skill-dir` nor `--dependency-root`; run its `units` command without them.

Rules: a case fails if its planted defect is missed or its clean counterpart is called a defect.
Held-out cases are never used to tune a prompt or a cue. No recall number comes from this capsule.
