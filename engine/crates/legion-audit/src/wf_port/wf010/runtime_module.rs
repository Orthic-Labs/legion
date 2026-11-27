//! Port of `src/lib/providers/executor/runtime-module.mjs`'s sealing guard
//! clauses: a sealed module path plus a pinned digest are required, the
//! resolved module path must stay inside `package_root`, and the module's
//! bytes must hash to the pinned digest before it would be loaded.
//!
//! GAP: `runRuntimeModule` goes on to `import()` the now-verified module and
//! invoke its exported `render`/`analyze` function. There is no Rust
//! analogue of dynamically importing and invoking an arbitrary JS ES module;
//! a native renderer/analyzer is a compiled Rust function, so that final
//! dispatch step has no port here (see the equivalent gap note on
//! [`super::provider_executor`]). Everything provable ahead of that dynamic
//! `import()` — the sealing guard clauses — is ported faithfully below.

use std::path::{Path, PathBuf};

use sha2::{Digest, Sha256};

fn sha256_digest(bytes: &[u8]) -> String {
    format!("sha256:{}", hex::encode(Sha256::digest(bytes)))
}

/// Lexical `..`/`.` normalization (no filesystem access, so it also works
/// for paths that do not exist yet), matching `node:path`'s `resolve`
/// enough to detect escape via `..` segments the way JS `relative(...)
/// .startsWith('..')` does.
fn normalize_path(path: &Path) -> PathBuf {
    let mut out = PathBuf::new();
    for component in path.components() {
        match component {
            std::path::Component::ParentDir => {
                out.pop();
            }
            std::path::Component::CurDir => {}
            other => out.push(other.as_os_str()),
        }
    }
    out
}
