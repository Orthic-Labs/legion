//! Port of src/lib/coverage/index.mjs.
//!
//! `validateCoverageEvidence` is pure and ported directly. `validateCoverageRegistry`
//! in JS reads corpus/artifact/qualification files off disk (`corpusDigest`,
//! `readFileSync`) and a provider registry; those reads are injected here via
//! `CoverageIo` so the tier-ordering and cross-record rules are testable
//! without a real repository tree. `accountCoverage` is pure and ported
//! directly.

pub const TIERS: [&str; 7] = [
    "inventory",
    "parser",
    "native",
    "cross-file",
    "measured-pack",
    "runtime",
    "remediation",
];
