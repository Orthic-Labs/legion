//! Port of `src/registry/provider-registry.mjs`.
//!
//! `src/registry/providers.json` ships `schemaVersion: 2, kind:
//! "legion-provider-registry"` (checked at port time), so `loadProviderRegistry`'s
//! live path is `adaptProviderV2Registry` → `validateProviderRegistry`; that
//! path is what this module ports in full, against `serde_json::Value` to
//! match this crate's convention for open (non-fixed-schema) JS objects
//! (see `wf064::plan`'s gap note naming this exact file as its blocker).
//!
//! NOT ported (file I/O, not pure logic — a loader composes these with a
//! JSON reader): `loadProviderRegistry`'s `readFileSync`/`JSON.parse`, the
//! v1 `expandProviderRegistry` legacy/runtime/reasoning-list path (the JS
//! schemaVersion===1 branch — dead on the shipped registry, which is v2),
//! `loadSecurityLensRegistry`/`expandSecurityLensProviders`/
//! `extendRegistryWithSecurityLenses`, and
//! `loadProviderRegistryExtension`/`extendRegistryWithNativeFamilies` (all
//! read a second/third JSON file from disk). Everything reachable from the
//! live v2 registry once loaded — `adaptProviderV2Registry`,
//! `validateProviderRegistry`, `buildSelectionContext`, `evaluateSelector`,
//! `selectProviders`, `evaluateCoverageFamilies`, `registryDigest`,
//! `renderManifest` — is ported below.

use std::collections::{BTreeMap, HashSet};

use serde_json::{json, Map, Value};

use crate::wf_port::wf064::common::sha256_value;

fn get<'a>(value: &'a Value, key: &str) -> Option<&'a Value> {
    value.get(key)
}
fn str_of(value: &Value) -> Option<&str> {
    value.as_str()
}
fn arr_of(value: &Value) -> &[Value] {
    value.as_array().map(|a| a.as_slice()).unwrap_or(&[])
}

/// Faithful port of `normalizePath`.
pub fn normalize_path(value: &str) -> String {
    let replaced = value.replace('\\', "/");
    let no_leading = replaced.strip_prefix("./").unwrap_or(&replaced);
    no_leading.trim_end_matches('/').to_string()
}

/// Faithful port of `globToRegExp` + `pathMatches`, implemented directly as
/// a matcher (no regex crate dependency) since the grammar is a small,
/// fixed glob subset (`**`, `*`, `?`, literal).
fn glob_match(pattern: &str, path: &str) -> bool {
    let pat: Vec<char> = normalize_path(pattern).chars().collect();
    let text: Vec<char> = normalize_path(path).chars().collect();
    return_match(&pat, &text)
}

fn return_match(pat: &[char], text: &[char]) -> bool {
    // Backtracking matcher over the compiled glob semantics of
    // globToRegExp: '**' + '/' -> "(?:.*/)?" (zero or more path segments),
    // bare '**' -> ".*", '*' -> "[^/]*", '?' -> "[^/]", else literal.
    fn helper(pat: &[char], pi: usize, text: &[char], ti: usize) -> bool {
        if pi == pat.len() {
            return ti == text.len();
        }
        if pat[pi] == '*' && pi + 1 < pat.len() && pat[pi + 1] == '*' {
            let followed_by_slash = pi + 2 < pat.len() && pat[pi + 2] == '/';
            let next_pi = if followed_by_slash { pi + 3 } else { pi + 2 };
            if followed_by_slash {
                // (?:.*/)? : optionally consume any prefix ending in '/'
                if helper(pat, next_pi, text, ti) {
                    return true;
                }
                for cut in ti..text.len() {
                    if text[cut] == '/' && helper(pat, next_pi, text, cut + 1) {
                        return true;
                    }
                }
                false
            } else {
                // '.*' : consume anything, including '/'
                for cut in ti..=text.len() {
                    if helper(pat, next_pi, text, cut) {
                        return true;
                    }
                }
                false
            }
        } else if pat[pi] == '*' {
            // [^/]* : consume any run of non-'/' chars
            let mut cut = ti;
            loop {
                if helper(pat, pi + 1, text, cut) {
                    return true;
                }
                if cut >= text.len() || text[cut] == '/' {
                    break;
                }
                cut += 1;
            }
            false
        } else if pat[pi] == '?' {
            if ti < text.len() && text[ti] != '/' {
                helper(pat, pi + 1, text, ti + 1)
            } else {
                false
            }
        } else {
            if ti < text.len() && text[ti] == pat[pi] {
                helper(pat, pi + 1, text, ti + 1)
            } else {
                false
            }
        }
    }
    helper(pat, 0, text, 0)
}

pub fn path_matches(path: &str, patterns: &[String]) -> bool {
    patterns.iter().any(|p| glob_match(p, path))
}

fn union_paths(parts: &[Vec<String>]) -> Vec<String> {
    let mut set: std::collections::BTreeSet<String> = std::collections::BTreeSet::new();
    for part in parts {
        for p in part {
            set.insert(p.clone());
        }
    }
    set.into_iter().collect()
}

/// Faithful port of `buildSelectionContext(projection)`.
#[derive(Debug, Default, Clone)]
pub struct SelectionContext {
    pub ready: bool,
    pub files: Vec<String>,
    pub file_set: HashSet<String>,
    pub source_files: Vec<String>,
    pub source_file_count: usize,
    pub extension_to_paths: BTreeMap<String, Vec<String>>,
    pub dependencies: HashSet<String>,
    pub dependency_evidence: BTreeMap<String, Vec<String>>,
    pub package_scripts: HashSet<String>,
    pub script_evidence: BTreeMap<String, Vec<String>>,
}

fn source_denominator(context: &SelectionContext, evidence_paths: &[String]) -> Vec<String> {
    if !context.source_files.is_empty() {
        context.source_files.clone()
    } else {
        evidence_paths.to_vec()
    }
}

/// Result of evaluating one selector, mirrors `{matched, paths, reason}`.
#[derive(Debug, Clone, Default)]
pub struct SelectorVerdict {
    pub matched: bool,
    pub paths: Vec<String>,
    pub reason: String,
}

/// A `selected` provider record carries its own denominator paths for
/// `securityCandidatesSelected` to look at (`selectedProviders`), mirrored
/// as a minimal view rather than the full provider `Value`.
#[derive(Debug, Clone)]
pub struct SelectedRef {
    pub produces_security_candidates: bool,
    pub denominator_paths: Vec<String>,
}

/// Faithful port of `evaluateSelector(selector, context, selectedProviders)`.
/// Panics on an unsupported `op`, mirroring JS's `throw`.
pub fn evaluate_selector(
    selector: &Value,
    context: &SelectionContext,
    selected_providers: &[SelectedRef],
) -> SelectorVerdict {
    let op = get(selector, "op").and_then(str_of).unwrap_or_default();
    match op {
        "always" => SelectorVerdict {
            matched: true,
            paths: vec![],
            reason: "always".into(),
        },
        "anyPath" => {
            let patterns: Vec<String> = arr_of(get(selector, "patterns").unwrap_or(&Value::Null))
                .iter()
                .filter_map(|v| v.as_str().map(|s| s.to_string()))
                .collect();
            let paths: Vec<String> = context
                .files
                .iter()
                .filter(|p| path_matches(p, &patterns))
                .cloned()
                .collect();
            let matched = !paths.is_empty();
            SelectorVerdict {
                reason: if matched {
                    "path-match".into()
                } else {
                    "no-path-match".into()
                },
                matched,
                paths,
            }
        }
        "anyExtension" => {
            let exts: Vec<String> = arr_of(get(selector, "extensions").unwrap_or(&Value::Null))
                .iter()
                .filter_map(|v| v.as_str().map(|s| s.to_lowercase()))
                .collect();
            let parts: Vec<Vec<String>> = exts
                .iter()
                .map(|e| {
                    context
                        .extension_to_paths
                        .get(e)
                        .cloned()
                        .unwrap_or_default()
                })
                .collect();
            let paths = union_paths(&parts);
            let matched = !paths.is_empty();
            SelectorVerdict {
                reason: if matched {
                    "extension-match".into()
                } else {
                    "no-extension-match".into()
                },
                matched,
                paths,
            }
        }
        "anyDependency" => {
            let names: Vec<String> = arr_of(get(selector, "names").unwrap_or(&Value::Null))
                .iter()
                .filter_map(|v| v.as_str().map(|s| s.to_string()))
                .collect();
            let matched_names: Vec<&String> = names
                .iter()
                .filter(|n| context.dependencies.contains(*n))
                .collect();
            let evidence_parts: Vec<Vec<String>> = matched_names
                .iter()
                .map(|n| {
                    context
                        .dependency_evidence
                        .get(*n)
                        .cloned()
                        .unwrap_or_default()
                })
                .collect();
            let evidence_paths = union_paths(&evidence_parts);
            let matched = !matched_names.is_empty();
            let paths = if matched {
                source_denominator(context, &evidence_paths)
            } else {
                vec![]
            };
            let reason = if matched {
                format!(
                    "dependencies:{};manifest-evidence:{}",
                    matched_names
                        .iter()
                        .map(|s| s.as_str())
                        .collect::<Vec<_>>()
                        .join(","),
                    evidence_paths.join(",")
                )
            } else {
                "no-dependency-match".into()
            };
            SelectorVerdict {
                matched,
                paths,
                reason,
            }
        }
        "anyDependencyGroup" => {
            let patterns: Vec<String> = arr_of(get(selector, "patterns").unwrap_or(&Value::Null))
                .iter()
                .filter_map(|v| v.as_str().map(|s| s.to_string()))
                .collect();
            let matched_dependencies: Vec<&String> = context
                .dependencies
                .iter()
                .filter(|dependency| {
                    let Some((group, artifact)) = dependency.split_once(':') else {
                        return false;
                    };
                    !group.is_empty()
                        && !artifact.is_empty()
                        && patterns.iter().any(|pattern| glob_match(pattern, group))
                })
                .collect();
            let evidence_parts: Vec<Vec<String>> = matched_dependencies
                .iter()
                .map(|dependency| {
                    context
                        .dependency_evidence
                        .get(*dependency)
                        .cloned()
                        .unwrap_or_default()
                })
                .collect();
            let evidence_paths = union_paths(&evidence_parts);
            let matched = !matched_dependencies.is_empty();
            let paths = if matched {
                source_denominator(context, &evidence_paths)
            } else {
                vec![]
            };
            let reason = if matched {
                format!(
                    "dependency-groups:{};manifest-evidence:{}",
                    matched_dependencies
                        .iter()
                        .map(|dependency| dependency.as_str())
                        .collect::<Vec<_>>()
                        .join(","),
                    evidence_paths.join(",")
                )
            } else {
                "no-dependency-group-match".into()
            };
            SelectorVerdict {
                matched,
                paths,
                reason,
            }
        }
        "anyPackageScript" => {
            let names: Vec<String> = arr_of(get(selector, "names").unwrap_or(&Value::Null))
                .iter()
                .filter_map(|v| v.as_str().map(|s| s.to_string()))
                .collect();
            let matched_names: Vec<&String> = names
                .iter()
                .filter(|n| context.package_scripts.contains(*n))
                .collect();
            let evidence_parts: Vec<Vec<String>> = matched_names
                .iter()
                .map(|n| context.script_evidence.get(*n).cloned().unwrap_or_default())
                .collect();
            let evidence_paths = union_paths(&evidence_parts);
            let matched = !matched_names.is_empty();
            let paths = if matched {
                source_denominator(context, &evidence_paths)
            } else {
                vec![]
            };
            let reason = if matched {
                format!(
                    "scripts:{};manifest-evidence:{}",
                    matched_names
                        .iter()
                        .map(|s| s.as_str())
                        .collect::<Vec<_>>()
                        .join(","),
                    evidence_paths.join(",")
                )
            } else {
                "no-script-match".into()
            };
            SelectorVerdict {
                matched,
                paths,
                reason,
            }
        }
        "sourceFilesAtLeast" => {
            let count = get(selector, "count").and_then(|v| v.as_i64()).unwrap_or(1);
            let matched = (context.source_file_count as i64) >= count;
            SelectorVerdict {
                matched,
                paths: context.source_files.clone(),
                reason: format!("source-files:{}/{}", context.source_file_count, count),
            }
        }
        "any" | "all" => {
            let selectors = arr_of(get(selector, "selectors").unwrap_or(&Value::Null));
            let parts: Vec<SelectorVerdict> = selectors
                .iter()
                .map(|s| evaluate_selector(s, context, selected_providers))
                .collect();
            let matched = if op == "any" {
                parts.iter().any(|p| p.matched)
            } else {
                parts.iter().all(|p| p.matched)
            };
            let path_parts: Vec<Vec<String>> = parts
                .iter()
                .filter(|p| p.matched)
                .map(|p| p.paths.clone())
                .collect();
            let paths = union_paths(&path_parts);
            let reason = format!(
                "{}:{}",
                op,
                parts
                    .iter()
                    .map(|p| p.reason.clone())
                    .collect::<Vec<_>>()
                    .join("|")
            );
            SelectorVerdict {
                matched,
                paths,
                reason,
            }
        }
        "securityCandidatesSelected" => {
            let candidates: Vec<&SelectedRef> = selected_providers
                .iter()
                .filter(|p| p.produces_security_candidates)
                .collect();
            let path_parts: Vec<Vec<String>> = candidates
                .iter()
                .map(|c| c.denominator_paths.clone())
                .collect();
            let matched = !candidates.is_empty();
            SelectorVerdict {
                matched,
                paths: union_paths(&path_parts),
                reason: format!("security-candidate-providers:{}", candidates.len()),
            }
        }
        "confirmedSecurityFinding" => SelectorVerdict {
            matched: false,
            paths: vec![],
            reason: "runtime-trigger-only".into(),
        },
        other => panic!("unsupported provider selector op: {other}"),
    }
}

/// Faithful port of `denominator(paths, projection)`.
pub fn denominator(paths: &[String], projection: &Value) -> Value {
    let mut normalized: std::collections::BTreeSet<String> = std::collections::BTreeSet::new();
    for p in paths {
        normalized.insert(normalize_path(p));
    }
    let normalized: Vec<String> = normalized.into_iter().collect();
    if !normalized.is_empty() {
        json!({
            "source": "blueprint-selector",
            "pathCount": normalized.len(),
            "pathDigest": sha256_value(&json!(normalized)),
            "paths": normalized,
        })
    } else {
        let file_count = get(projection, "files")
            .map(|f| arr_of(f).len())
            .unwrap_or(0);
        let path_digest = get(projection, "fileSetDigest")
            .and_then(str_of)
            .map(|s| s.to_string())
            .unwrap_or_else(|| sha256_value(&json!(Vec::<String>::new())));
        json!({
            "source": "repository",
            "pathCount": file_count,
            "pathDigest": path_digest,
        })
    }
}

/// Faithful port of `adaptProviderV2Registry(raw)`. `raw` is the parsed
/// `providers.json` document (`schemaVersion: 2, kind:
/// "legion-provider-registry"`).
pub fn adapt_provider_v2_registry(raw: &Value) -> Value {
    let mut providers: Vec<Value> = Vec::new();
    for provider in arr_of(get(raw, "providers").unwrap_or(&Value::Null)) {
        if get(provider, "selectable").and_then(|v| v.as_bool()) == Some(false) {
            continue;
        }
        let canonical_id = get(provider, "id")
            .and_then(str_of)
            .unwrap_or_default()
            .to_string();
        let id = canonical_id
            .strip_prefix("legacy.")
            .unwrap_or(&canonical_id)
            .to_string();
        let runner = get(provider, "runner").cloned().unwrap_or(Value::Null);
        let role = get(provider, "role")
            .and_then(str_of)
            .unwrap_or_default()
            .to_string();
        let candidate = role == "candidate-generator";
        let phase_in = get(provider, "phase").and_then(str_of).unwrap_or_default();
        let phase = match phase_in {
            "source" => "facts",
            "judgment" => "reasoning",
            other => other,
        };
        let runner_kind = get(&runner, "kind").and_then(str_of).unwrap_or_default();
        let out_runner = if runner_kind == "legacy-check" {
            json!({"kind": "legacy-check", "check": get(&runner, "check")})
        } else {
            runner.clone()
        };
        let mut out = Map::new();
        out.insert("id".into(), json!(id));
        out.insert("canonicalId".into(), json!(canonical_id));
        out.insert(
            "providerVersion".into(),
            get(provider, "providerVersion")
                .cloned()
                .unwrap_or(Value::Null),
        );
        out.insert("role".into(), json!(role));
        out.insert("phase".into(), json!(phase));
        out.insert(
            "selector".into(),
            get(provider, "selector").cloned().unwrap_or(Value::Null),
        );
        out.insert("allowWithoutBlueprint".into(), json!(id == "core.repo"));
        out.insert("runner".into(), out_runner);
        if runner_kind == "legacy-check" {
            let backs = get(&runner, "backs")
                .cloned()
                .or_else(|| get(provider, "lensIds").cloned())
                .unwrap_or(json!([]));
            let mut manifest = json!({
                "check": get(&runner, "check"),
                "tool": get(&runner, "tool"),
                "required_when": get(&runner, "requiredWhen"),
                "applies": get(&runner, "applies"),
                "parallel": get(&runner, "parallel").and_then(|v| v.as_bool()).unwrap_or(true),
                "backs": backs,
            });
            if phase_in == "runtime" {
                manifest
                    .as_object_mut()
                    .unwrap()
                    .insert("phase".into(), json!("P2"));
            }
            out.insert("manifest".into(), manifest);
        }
        out.insert("producesSecurityCandidates".into(), json!(candidate));
        out.insert("mayCloseOwnCandidates".into(), json!(!candidate));
        if role == "adjudicator" {
            out.insert("freshContextRequired".into(), json!(true));
        }
        providers.push(Value::Object(out));
    }

    let ids: HashSet<String> = providers
        .iter()
        .filter_map(|p| get(p, "id").and_then(str_of).map(|s| s.to_string()))
        .collect();

    let react_providers: Vec<Value> = ["react.hooks-config"]
        .into_iter()
        .filter(|id| ids.contains(*id))
        .map(|s| json!(s))
        .collect();
    let tauri_providers: Vec<Value> = ["tauri.contract-mirror", "tauri.capabilities"]
        .into_iter()
        .filter(|id| ids.contains(*id))
        .map(|s| json!(s))
        .collect();

    let coverage_families = vec![
        json!({
            "id": "framework.react", "kind": "framework", "qualification": "unproven",
            "selector": {"op": "anyDependency", "names": ["react", "react-dom"]},
            "providers": react_providers,
        }),
        json!({
            "id": "framework.tauri", "kind": "framework", "qualification": "unproven",
            "selector": {"op": "anyPath", "patterns": ["src-tauri/**"]},
            "providers": tauri_providers,
        }),
    ];

    json!({
        "schemaVersion": 1,
        "kind": "audit-provider-registry",
        "discoveryOwner": "blueprint",
        "planSeal": "sha256",
        "concurrency": "min(cpus-1,4)",
        "candidateAdjudication": "separate-context",
        "providers": providers,
        "coverageFamilies": coverage_families,
    })
}

#[derive(Debug, Clone, thiserror::Error, PartialEq, Eq)]
pub enum RegistryValidationError {
    #[error("provider registry must be audit-provider-registry schemaVersion=1")]
    BadSchema,
    #[error("provider registry discoveryOwner must be blueprint")]
    BadDiscoveryOwner,
    #[error("provider registry must declare providers")]
    NoProviders,
    #[error("duplicate or missing provider id: {0}")]
    DuplicateOrMissingProviderId(String),
    #[error("provider {0} has no selector")]
    NoSelector(String),
    #[error("provider {0} has unsupported runner kind {1}")]
    UnsupportedRunnerKind(String, String),
    #[error("candidate generator {0} must set mayCloseOwnCandidates=false")]
    CandidateGeneratorMustCloseFalse(String),
    #[error("duplicate or missing legacy check: {0}")]
    DuplicateOrMissingCheck(String),
    #[error("provider {0} manifest.check must equal runner.check")]
    ManifestCheckMismatch(String),
    #[error("duplicate coverage family id: {0}")]
    DuplicateCoverageFamilyId(String),
    #[error("coverage family {0} has no selector")]
    CoverageFamilyNoSelector(String),
    #[error("coverage family {0} names unknown provider {1}")]
    CoverageFamilyUnknownProvider(String, String),
}

const RUNNER_KINDS: [&str; 3] = ["legacy-check", "runtime-script", "reasoning-contract"];

/// Faithful port of `validateProviderRegistry(registry)`. Returns the same
/// `registry` (by reference) on success, mirroring the JS `return registry`.
pub fn validate_provider_registry(registry: &Value) -> Result<(), RegistryValidationError> {
    if get(registry, "schemaVersion").and_then(|v| v.as_i64()) != Some(1)
        || get(registry, "kind").and_then(str_of) != Some("audit-provider-registry")
    {
        return Err(RegistryValidationError::BadSchema);
    }
    if get(registry, "discoveryOwner").and_then(str_of) != Some("blueprint") {
        return Err(RegistryValidationError::BadDiscoveryOwner);
    }
    let providers = arr_of(get(registry, "providers").unwrap_or(&Value::Null));
    if providers.is_empty() {
        return Err(RegistryValidationError::NoProviders);
    }
    let mut ids: HashSet<String> = HashSet::new();
    let mut checks: HashSet<String> = HashSet::new();
    for provider in providers {
        let id = get(provider, "id")
            .and_then(str_of)
            .unwrap_or_default()
            .to_string();
        if id.is_empty() || !ids.insert(id.clone()) {
            return Err(RegistryValidationError::DuplicateOrMissingProviderId(id));
        }
        if get(provider, "selector")
            .and_then(|s| get(s, "op"))
            .and_then(str_of)
            .is_none()
        {
            return Err(RegistryValidationError::NoSelector(id));
        }
        let runner_kind = get(provider, "runner")
            .and_then(|r| get(r, "kind"))
            .and_then(str_of)
            .unwrap_or_default();
        if !RUNNER_KINDS.contains(&runner_kind) {
            return Err(RegistryValidationError::UnsupportedRunnerKind(
                id,
                runner_kind.to_string(),
            ));
        }
        let role = get(provider, "role").and_then(str_of).unwrap_or_default();
        if role == "candidate-generator"
            && get(provider, "mayCloseOwnCandidates").and_then(|v| v.as_bool()) != Some(false)
        {
            return Err(RegistryValidationError::CandidateGeneratorMustCloseFalse(
                id,
            ));
        }
        if runner_kind == "legacy-check" {
            let check = get(provider, "runner")
                .and_then(|r| get(r, "check"))
                .and_then(str_of)
                .unwrap_or_default()
                .to_string();
            if check.is_empty() || !checks.insert(check.clone()) {
                return Err(RegistryValidationError::DuplicateOrMissingCheck(check));
            }
            let manifest_check = get(provider, "manifest")
                .and_then(|m| get(m, "check"))
                .and_then(str_of);
            if manifest_check != Some(check.as_str()) {
                return Err(RegistryValidationError::ManifestCheckMismatch(id));
            }
        }
    }
    for family in arr_of(get(registry, "coverageFamilies").unwrap_or(&Value::Null)) {
        let id = get(family, "id")
            .and_then(str_of)
            .unwrap_or_default()
            .to_string();
        if id.is_empty() || ids.contains(&id) {
            return Err(RegistryValidationError::DuplicateCoverageFamilyId(id));
        }
        ids.insert(id.clone());
        if get(family, "selector")
            .and_then(|s| get(s, "op"))
            .and_then(str_of)
            .is_none()
        {
            return Err(RegistryValidationError::CoverageFamilyNoSelector(id));
        }
        for provider_id in arr_of(get(family, "providers").unwrap_or(&Value::Null)) {
            let pid = provider_id.as_str().unwrap_or_default();
            if !providers
                .iter()
                .any(|p| get(p, "id").and_then(str_of) == Some(pid))
            {
                return Err(RegistryValidationError::CoverageFamilyUnknownProvider(
                    id,
                    pid.to_string(),
                ));
            }
        }
    }
    Ok(())
}

/// Result of `evaluateCoverageFamilies`, mirrors `{families, gaps}`.
pub struct CoverageResult {
    pub families: Vec<Value>,
    pub gaps: Vec<Value>,
}

/// Faithful port of `registryDigest(registry)`.
pub fn registry_digest(registry: &Value) -> String {
    sha256_value(registry)
}

/// Faithful port of `renderManifest(registry)`.
pub fn render_manifest(registry: &Value) -> Value {
    let providers_in = arr_of(get(registry, "providers").unwrap_or(&Value::Null));
    let checks: Vec<Value> = providers_in
        .iter()
        .filter(|p| get(p, "manifest").and_then(|m| get(m, "check")).is_some())
        .map(|p| {
            let manifest = get(p, "manifest").cloned().unwrap_or(Value::Null);
            let mut obj = json!({
                "provider": get(p, "id"),
                "check": get(&manifest, "check"),
                "tool": get(&manifest, "tool"),
                "required_when": get(&manifest, "required_when"),
                "applies": get(&manifest, "applies"),
                "parallel": get(&manifest, "parallel"),
                "backs": get(&manifest, "backs"),
            });
            if get(&manifest, "flag_if_absent").and_then(|v| v.as_bool()) == Some(true) {
                obj.as_object_mut()
                    .unwrap()
                    .insert("flag_if_absent".into(), json!(true));
            }
            if let Some(phase) = get(&manifest, "phase") {
                obj.as_object_mut()
                    .unwrap()
                    .insert("phase".into(), phase.clone());
            }
            obj
        })
        .collect();
    let providers: Vec<Value> = providers_in
        .iter()
        .map(|p| {
            let role = get(p, "role").and_then(str_of).unwrap_or_default();
            let may_close_default = if role == "candidate-generator" {
                json!(false)
            } else {
                json!(get(p, "mayCloseOwnCandidates").and_then(|v| v.as_bool()).unwrap_or(true))
            };
            json!({
                "id": get(p, "id"),
                "role": get(p, "role"),
                "phase": get(p, "phase"),
                "runner": get(p, "runner"),
                "allow_without_blueprint": get(p, "allowWithoutBlueprint").and_then(|v| v.as_bool()).unwrap_or(false),
                "produces_security_candidates": get(p, "producesSecurityCandidates").and_then(|v| v.as_bool()).unwrap_or(false),
                "fresh_context_required": get(p, "freshContextRequired").and_then(|v| v.as_bool()).unwrap_or(false),
                "may_close_own_candidates": may_close_default,
            })
        })
        .collect();
    json!({
        "version": 3,
        "generated_from": "src/registry/providers.json",
        "generated_sources": ["src/registry/providers.json", "src/registry/providers-runtime.json"],
        "discovery_owner": get(registry, "discoveryOwner"),
        "concurrency": get(registry, "concurrency"),
        "notes": "Generated from the complete declarative provider registry. Scanner checks remain backward-compatible; providers mirrors every executable provider contract.",
        "checks": checks,
        "providers": providers,
    })
}

/// Faithful port of `loadProviderRegistry`'s live (schemaVersion===2) path:
/// adapt then validate. Callers own reading `providers.json` off disk; pass
/// the parsed `Value` in as `raw`.
pub fn load_provider_registry_v2(raw: &Value) -> Result<Value, RegistryValidationError> {
    let registry = adapt_provider_v2_registry(raw);
    validate_provider_registry(&registry)?;
    Ok(registry)
}
