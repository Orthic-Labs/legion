#![forbid(unsafe_code)]

//! Reusable, client-owned stdio MCP transport for the native Legion API.
//!
//! The transport deliberately owns neither release verification nor application
//! composition. Callers provide both through stable traits, allowing the CLI
//! and installed integrations to share one API instance for their full session.

mod error;
mod server;
mod tools;

pub use error::McpError;
pub use server::{run_stdio, BindingFailure, ReleaseBindingGate, Server, VerifiedReleaseBinding};
pub use tools::{NativeApi, NativeFuture, ToolService};
