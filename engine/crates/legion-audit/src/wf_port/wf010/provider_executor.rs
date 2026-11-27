//! Port of `src/lib/providers/provider-executor.mjs`'s dispatcher and its
//! `resolveRepositoryModule` path-safety guard.
//!
//! `legacy-check` and `reasoning-contract` are ported as a generic dispatch
//! over host-supplied async hooks (there is no native `host.processRunner`
//! / `host.reviewer` equivalent in this crate to call directly).
//!
//! `runtime-script` / `security-pack` (`runRuntimeScript`) and
//! `external-process` (`runExternal`, ported in
//! [`super::external_process::run_external`]) dispatch the same way the JS
//! does; `imported-artifact` is a pure function ported directly.
//!
//! GAP: JS `runRuntimeScript` performs a dynamic `import()` of a
//! JS-language provider module at a sealed, digest-pinned path, then invokes
//! its exported `analyze` function. There is no Rust analogue of loading and
//! invoking an arbitrary JS module at runtime; a native `runtime-script`
//! provider is instead a compiled Rust function the plan's runner record
//! names by key. That lookup/dispatch is out of this chunk's scope (it
//! lives with whatever registers native providers), so this port only
//! carries over `resolveRepositoryModule`'s path-safety check, which is
//! reusable by such a lookup.

use std::path::{Path, PathBuf};

use serde_json::Value;

fn gap(kind: &str) -> Value {
    serde_json::json!({ "kind": kind })
}

fn gap_with(kind: &str, key: &str, value: &str) -> Value {
    serde_json::json!({ "kind": kind, key: value })
}
