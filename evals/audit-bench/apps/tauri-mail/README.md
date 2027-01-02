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
It is a synthetic fixture, not a measured recall gain: the old-versus-new comparison has not been run.

`deps/mailstore-0.3.1/.cargo-checksum.json` carries the made-up checksum of the app's `Cargo.lock` and the
SHA-256 of each source file, as `cargo vendor` writes them. Update it when a file there changes.

H03 keeps label persistence and its tests in the shared dependency. The Go label
package replaces the fixture's Rust label helper and its only caller. The former
test checked a successful inbox write despite its failure-oriented name.
`TestPersistLabel` checks that write and replacement bytes.
`TestPersistLabelReportsWriteFailure` checks the error on a directory target.
The separate Rust draft path still contains C03's planted write defect.
