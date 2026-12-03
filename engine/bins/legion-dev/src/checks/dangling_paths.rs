// Dangling-reference gate, second half (run by `check-skill-references`).
// Every non-sealed `skills/**/*.md` must satisfy:
//   1. every `legion-skill://<path>` link names something under `skills/`;
//   2. every backticked relative path to a document (`references/x.md`,
//      `../_shared/x.md`, `specialists/y/GUIDE.md`, `skills/z/x.md`) exists;
//   3. every program call (the first word of a code span or of a fenced line)
//      that names a registry command is declared by the bundle, through
//      `hostRequirements`, `references/route-resources.json` or
//      `dependencies.json`;
//   4. every `hostRequirements` entry is used: a call to one of its commands,
//      or its id (or the id with spaces) written in the bundle text.
// Failures print as `file:line: message` through the caller.

use super::read_json;
use super::read_text_checked;
use super::skill_references::{sealed_by_receipt, Failure};
use crate::shared::capabilities::{command_capability_map, load_capability_registry};
use crate::shared::route_resources::scoped_host_capabilities;
use crate::shared::skill_frontmatter::parse_skill_frontmatter;
use std::collections::{BTreeMap, BTreeSet, HashMap, HashSet};
use std::path::Path;

fn failure(file: &str, line: usize, message: String) -> Failure {
    Failure {
        file: file.to_string(),
        line,
        message,
    }
}

fn is_skill_markdown(path: &str) -> bool {
    path.starts_with("skills/") && path.ends_with(".md") && !path.starts_with("skills/manifests/")
}

/// One program call found in markdown: the command word, the first three words
/// of the call, and the 1-based line.
pub struct Call {
    pub line: usize,
    pub command: String,
    pub text: String,
}

fn push_call(
    calls: &mut Vec<Call>,
    line: usize,
    candidate: &str,
    commands: &HashMap<String, String>,
) {
    let first = candidate.split_whitespace().next().unwrap_or("");
    if first.is_empty() || !commands.contains_key(first) {
        return;
    }
    let text = candidate
        .split_whitespace()
        .take(3)
        .collect::<Vec<_>>()
        .join(" ");
    calls.push(Call {
        line,
        command: first.to_string(),
        text,
    });
}

/// Program calls in a markdown text. A call is the first word of an inline
/// code span, or of a line inside a fenced block (after an optional `$ `),
/// when that word is a command declared in the capability registry.
pub fn program_calls(text: &str, commands: &HashMap<String, String>) -> Vec<Call> {
    let mut calls = Vec::new();
    let mut in_fence = false;
    for (idx, line) in text.lines().enumerate() {
        let trimmed = line.trim_start();
        if trimmed.starts_with("```") || trimmed.starts_with("~~~") {
            in_fence = !in_fence;
            continue;
        }
        if in_fence {
            let candidate = trimmed.strip_prefix("$ ").unwrap_or(trimmed);
            push_call(&mut calls, idx + 1, candidate, commands);
        } else {
            for (n, span) in line.split('`').enumerate() {
                if n % 2 == 1 {
                    push_call(&mut calls, idx + 1, span.trim(), commands);
                }
            }
        }
    }
    calls
}

fn path_resolves(root: &Path, rel: &str, token: &str) -> bool {
    let path = token.split('#').next().unwrap_or("");
    if path.is_empty() {
        return true;
    }
    let full = root.join(rel);
    let file_dir = full.parent().unwrap_or(root).to_path_buf();
    let bundle = root
        .join("skills")
        .join(rel.split('/').nth(1).unwrap_or(""));
    [file_dir.join(path), bundle.join(path), root.join(path)]
        .iter()
        .any(|candidate| candidate.exists())
}

fn scan_paths(root: &Path, rel: &str, text: &str, out: &mut Vec<Failure>) {
    let skill_link =
        legion_pattern::regex(r"legion-skill://([A-Za-z0-9_][A-Za-z0-9_./-]*[A-Za-z0-9_])");
    let path_token = legion_pattern::regex(
        r"^(?:\.\./|\./|references/|specialists/|skills/|_shared/)[A-Za-z0-9_.\-/]*[A-Za-z0-9_\-]\.(?:md|json|ya?ml|txt|csv)(?:#[A-Za-z0-9_\-]+)?$",
    );
    let mut in_fence = false;
    for (idx, line) in text.lines().enumerate() {
        let line_no = idx + 1;
        let trimmed = line.trim_start();
        if trimmed.starts_with("```") || trimmed.starts_with("~~~") {
            in_fence = !in_fence;
            continue;
        }
        for cap in skill_link.captures_iter(line) {
            let target = format!("skills/{}", &cap[1]);
            if !root.join(&target).exists() {
                out.push(failure(
                    rel,
                    line_no,
                    format!(
                        "`legion-skill://{}` does not resolve to `{target}`",
                        &cap[1]
                    ),
                ));
            }
        }
        if in_fence {
            continue;
        }
        for (n, span) in line.split('`').enumerate() {
            if n % 2 == 1 && path_token.is_match(span) && !path_resolves(root, rel, span) {
                out.push(failure(rel, line_no, format!("dangling path `{span}`")));
            }
        }
    }
}

fn body_of(text: &str) -> &str {
    text.strip_prefix("---\n")
        .and_then(|rest| rest.find("\n---").map(|i| &rest[i + 4..]))
        .unwrap_or(text)
}

fn dependency_capabilities(skill_root: &Path) -> HashSet<String> {
    let mut out = HashSet::new();
    let Ok(doc) = read_json(&skill_root.join("dependencies.json")) else {
        return out;
    };
    let Some(resources) = doc.get("resources").and_then(|v| v.as_array()) else {
        return out;
    };
    for entry in resources {
        if entry.get("class").and_then(|v| v.as_str()) == Some("HOST_CAPABILITY") {
            if let Some(cap) = entry.get("capability").and_then(|v| v.as_str()) {
                out.insert(cap.to_string());
            }
        }
    }
    out
}

/// Runs the path, call and `hostRequirements` checks over the tracked files.
pub fn check(root: &Path, files: &[String]) -> Result<Vec<Failure>, String> {
    let registry = load_capability_registry(root)?;
    let commands = command_capability_map(&registry)?;
    let mut failures = Vec::new();
    let mut bundles: BTreeMap<String, Vec<(String, String)>> = BTreeMap::new();

    for rel in files.iter().filter(|f| is_skill_markdown(f)) {
        if sealed_by_receipt(root, rel) {
            continue;
        }
        let Some(text) = read_text_checked(&root.join(rel))? else {
            continue;
        };
        scan_paths(root, rel, &text, &mut failures);
        let bundle = rel.split('/').nth(1).unwrap_or("").to_string();
        bundles.entry(bundle).or_default().push((rel.clone(), text));
    }

    for (bundle, docs) in &bundles {
        let skill_rel = format!("skills/{bundle}/SKILL.md");
        let Some((_, skill_text)) = docs.iter().find(|(rel, _)| *rel == skill_rel) else {
            continue;
        };
        // Malformed frontmatter is reported by check-dependency-closure.
        let Ok(frontmatter) = parse_skill_frontmatter(skill_text, &skill_rel) else {
            continue;
        };
        let skill_root = root.join("skills").join(bundle);
        let mut declared: HashSet<String> = frontmatter.host_requirements.iter().cloned().collect();
        declared.extend(scoped_host_capabilities(&skill_root));
        declared.extend(dependency_capabilities(&skill_root));

        let mut used: HashSet<String> = HashSet::new();
        let mut reported: BTreeSet<(String, String)> = BTreeSet::new();
        let mut corpus = String::new();
        for (rel, text) in docs {
            for call in program_calls(text, &commands) {
                let Some(capability) = commands.get(&call.command) else {
                    continue;
                };
                used.insert(capability.clone());
                if !declared.contains(capability)
                    && reported.insert((rel.clone(), capability.clone()))
                {
                    failures.push(failure(
                        rel,
                        call.line,
                        format!(
                            "program call `{}` needs host capability `{capability}`, which this bundle does not declare in hostRequirements, route-resources or dependencies.json",
                            call.text
                        ),
                    ));
                }
            }
            corpus.push_str(&body_of(text).to_lowercase());
            corpus.push('\n');
        }

        let line_no = skill_text
            .lines()
            .position(|l| l.trim_start().starts_with("hostRequirements"))
            .map(|i| i + 1)
            .unwrap_or(1);
        for id in &frontmatter.host_requirements {
            let spaced = id.replace('-', " ");
            if !used.contains(id)
                && !corpus.contains(id.as_str())
                && !corpus.contains(spaced.as_str())
            {
                failures.push(failure(
                    &skill_rel,
                    line_no,
                    format!("hostRequirements id `{id}` is never used in the bundle"),
                ));
            }
        }
    }
    Ok(failures)
}
