#![forbid(unsafe_code)]

//! The one owner of fixed regular expressions in the engine.
//!
//! Product code may not call `unwrap` or `expect`. A pattern written as a
//! string literal is either valid forever or wrong forever, so compiling it
//! is not a runtime failure to handle. Every such pattern goes through
//! [`regex()`], and `tests/patterns.rs` compiles every literal passed to it
//! anywhere in the engine, so an invalid pattern fails the test stage and
//! never reaches a release.
//!
//! A pattern built at run time (from input, `format!`, configuration) is
//! fallible and must use `regex::Regex::new` with its error handled.

use regex::Regex;

/// Compile a pattern written as a literal in the source.
pub fn regex(pattern: &'static str) -> Regex {
    Regex::new(pattern).expect("a literal pattern that tests/patterns.rs compiles")
}
