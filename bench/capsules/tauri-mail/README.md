# Capsule: tauri-mail

A small synthetic Tauri, React, Rust and SQLite app for qualifying the audit. `capsule.json` lists
each planted defect with its clean counterpart, one insufficient-evidence case and three held-out
variations. The `.fixture` suffix on manifests keeps build tools from treating this folder as a project.

Write it out:

    sh bench/capsules/tauri-mail/materialize.sh /path/to/scratch/capsule

Plan it with the audit under test, without a model reviewer:

    legion audit /path/to/scratch/capsule/app --out /path/to/scratch/run
    legion audit units /path/to/scratch/run --skill-dir skill-library/library/engineering/audit --dependency-root /path/to/scratch/capsule/deps

An older `legion` has no `--skill-dir` or `--dependency-root`; run it with the first line and `legion audit units` alone.

Rules: a case fails if its planted defect is missed or its clean counterpart is called a defect.
Held-out cases are never used to tune a prompt or a cue. No recall number comes from this capsule.
