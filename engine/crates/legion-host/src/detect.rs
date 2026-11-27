use crate::{descriptor::HostDescriptor, error::HostError};
use std::collections::{BTreeMap, BTreeSet};

/// Running harness identity, distinct from installed-client detection. Native
/// marker/session evidence establishes this binding; config directories do not.
#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub enum CurrentHarness {
    ClaudeCode,
    Codex,
}

impl CurrentHarness {
    pub const fn as_str(self) -> &'static str {
        match self {
            Self::ClaudeCode => "claude-code",
            Self::Codex => "codex",
        }
    }
}

/// Resolve runtime identity without a default or installation-based fallback.
/// These session variables are also consumed by Legion's run/contract binding.
/// A declared unsupported harness or conflicting session families fails closed.
pub fn current_harness_from_environment(
    environment: &BTreeMap<String, String>,
) -> Result<CurrentHarness, HostError> {
    let present = |name: &str| {
        environment
            .get(name)
            .is_some_and(|value| !value.trim().is_empty())
    };
    let codex = ["CODEX_THREAD_ID", "CODEX_SESSION_ID"]
        .iter()
        .any(|name| present(name));
    let claude_marker = present("CLAUDECODE");
    let claude_session = present("CLAUDE_CODE_SESSION_ID");
    let claude_indicator = claude_marker || claude_session || present("CLAUDE_SESSION_ID");
    let fail = |reason: &str| HostError::HarnessConflict {
        path: "process environment".into(),
        reason: reason.into(),
    };
    if codex && claude_indicator {
        return Err(fail("conflicting running-harness session evidence"));
    }
    let resolved = if codex {
        CurrentHarness::Codex
    } else if claude_marker && claude_session {
        // Actual Claude desktop Bash exposes this marker + canonical session
        // pair. Legacy CLAUDE_SESSION_ID may coexist but cannot replace it.
        CurrentHarness::ClaudeCode
    } else {
        return Err(fail("running-harness marker/session binding missing"));
    };
    if let Some(declared) = environment
        .get("LEGION_HARNESS")
        .filter(|value| !value.trim().is_empty())
    {
        let declared = match declared.as_str() {
            "claude" | "claude-code" => CurrentHarness::ClaudeCode,
            "codex" => CurrentHarness::Codex,
            _ => return Err(fail("declared running harness unsupported")),
        };
        if declared != resolved {
            return Err(fail(
                "declared harness conflicts with running session evidence",
            ));
        }
    }
    Ok(resolved)
}

pub fn current_harness() -> Result<CurrentHarness, HostError> {
    // Collect only identity evidence, never auth values or unrelated process env.
    let environment = [
        "CODEX_THREAD_ID",
        "CODEX_SESSION_ID",
        "CLAUDE_CODE_SESSION_ID",
        "CLAUDE_SESSION_ID",
        "CLAUDECODE",
        "LEGION_HARNESS",
    ]
    .into_iter()
    .filter_map(|name| legion_env::value(name).map(|value| (name.into(), value.to_owned())))
    .collect();
    current_harness_from_environment(&environment)
}

#[derive(Clone, Debug, Default, Eq, PartialEq)]
pub struct HostEvidence {
    pub files: BTreeSet<String>,
    pub environment: BTreeMap<String, String>,
}

impl HostEvidence {}

pub fn detect(descriptor: &HostDescriptor, evidence: &HostEvidence) -> Result<bool, HostError> {
    descriptor.validate()?;
    Ok(descriptor
        .detect
        .any_of
        .iter()
        .any(|path| evidence.files.contains(path))
        || descriptor.detect.env.iter().any(|name| {
            evidence
                .environment
                .get(name)
                .is_some_and(|value| !value.is_empty())
        }))
}
