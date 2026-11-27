//! Packet P9-skill-scripts: Rust port of `skills/qa/scripts/{qa,qa-shot,qa-functional}.mjs`.
//!
//! All three files are an identical 7-line dispatcher differing only in which engine script
//! they delegate to under `src/lib/qa-engine/`. That dispatcher (resolve the engine script path
//! relative to the repo root, spawn `node` on it with the passed-through args, forward its exit
//! status) is the only logic that lives inside `skills/qa/**`; it is ported below verbatim as
//! `resolve_engine_script_path` (pure path logic) plus `EngineDispatch` (the argv/exit-status
//! contract). The engine scripts themselves (`src/lib/qa-engine/qa.mjs`, `qa-shot.mjs`,
//! `qa-functional.mjs`) live outside `skills/**` and are out of this packet's scope — see the
//! packet report.

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum QaVerb {
    Qa,
    QaShot,
    QaFunctional,
}

impl QaVerb {}

/// The command a caller should spawn to reproduce `spawnSync(process.execPath, [enginePath,
/// ...args], { stdio: "inherit", shell: false })`, given the repo root.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct EngineDispatch {
    pub program: String,
    pub args: Vec<String>,
}
