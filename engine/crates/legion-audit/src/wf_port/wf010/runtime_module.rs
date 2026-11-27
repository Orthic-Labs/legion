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
