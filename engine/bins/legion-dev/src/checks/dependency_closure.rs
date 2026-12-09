// Every packaged semantic bundle owns one typed dependency declaration that
// classifies package resources, host capabilities, project overlays, and
// historical evidence before a host projects or invokes that bundle.

use super::{read_json, read_text_checked};
use crate::shared::capabilities::{command_capability_map, load_capability_registry};
use crate::shared::route_resources::scoped_host_capabilities;
use crate::shared::skill_frontmatter::parse_skill_frontmatter;
use regex::Regex;
use serde_json::Value;
use std::collections::{HashMap, HashSet};
use std::path::{Path, PathBuf};

pub const DEPENDENCY_DECLARATION: &str = "dependencies.json";
const DEPENDENCY_CLASSES: &[&str] = &[
    "PACKAGE_INTERNAL",
    "HOST_CAPABILITY",
    "PROJECT_OVERLAY",
    "HISTORICAL_EVIDENCE",
];

pub struct Finding {
    pub bundle_id: Option<String>,
    pub path: Option<String>,
    pub code: String,
    pub detail: String,
}

fn finding(bundle_id: Option<&str>, path: Option<&str>, code: &str, detail: String) -> Finding {
    Finding {
        bundle_id: bundle_id.map(String::from),
        path: path.map(String::from),
        code: code.to_string(),
        detail,
    }
}

fn overlay_prefix_re() -> Regex {
    legion_pattern::regex(
        r"(?i)^(?:<project-overlay>|<workspace>|<studio-workspace-root>|<CURRENT_WORKSPACE>|<package-root>|<audit-skill-dir>|<[a-z][a-z0-9-]*>)",
    )
}
fn unresolved_marker_re() -> Regex {
    legion_pattern::regex(
        r"(?i)\b(?:TODO|FIXME|XXX)\b\s*:?\s*(?:no in-package|not available|missing|unresolved)",
    )
}
fn script_reference_re() -> Regex {
    legion_pattern::regex(r"`(?:scripts/|\.{1,2}/)[A-Za-z0-9._\-/]+\.(?:mjs|js|py|sh|ps1|vbs)`")
}
fn placeholder_re() -> Regex {
    legion_pattern::regex(r"(?i)(?:^|/)(?:xxx|yyy|foo|bar|example|placeholder)\.[a-z0-9]+$")
}
fn document_re() -> Regex {
    legion_pattern::regex(r"(?i)\.(?:md|mdx|txt)$")
}
fn inline_code_re() -> Regex {
    legion_pattern::regex(r"`([^`\r\n]+)`")
}
fn fenced_code_re() -> Regex {
    legion_pattern::regex(r"(?s)```[^\r\n]*\r?\n(.*?)```")
}
fn command_start_re() -> Regex {
    legion_pattern::regex(r"^(?:[$>]\s*)?([A-Za-z0-9][A-Za-z0-9._-]*)\b")
}
fn host_capability_directive_re() -> Regex {
    legion_pattern::regex(r"(?i)\bREQUIRES_HOST_CAPABILITY:\s*([a-z][a-z0-9-]*)")
}

pub fn parse_dependency_declaration(text: &str, path: &str) -> Result<Value, String> {
    let document: Value = serde_json::from_str(text)
        .map_err(|_| format!("{path}: dependency declaration is not valid JSON"))?;
    let Some(object) = document.as_object() else {
        return Err(format!("{path}: dependency declaration must be an object"));
    };
    let allowed: HashSet<&str> = ["schemaVersion", "kind", "resources"].into_iter().collect();
    for key in object.keys() {
        if !allowed.contains(key.as_str()) {
            return Err(format!(
                "{path}: unknown dependency declaration field {key}"
            ));
        }
    }
    if document.get("schemaVersion").and_then(|v| v.as_i64()) != Some(1)
        || document.get("kind").and_then(|v| v.as_str()) != Some("legion-skill-dependencies")
    {
        return Err(format!(
            "{path}: dependency declaration has an unsupported schema"
        ));
    }
    if !document
        .get("resources")
        .map(|v| v.is_array())
        .unwrap_or(false)
    {
        return Err(format!(
            "{path}: dependency declaration resources must be an array"
        ));
    }
    Ok(document)
}

struct LoadedDeclaration {
    document: Option<Value>,
    error: Option<String>,
}

fn load_dependency_declaration(skill_root: &Path) -> LoadedDeclaration {
    let path = skill_root.join(DEPENDENCY_DECLARATION);
    if !path.is_file() {
        return LoadedDeclaration {
            document: None,
            error: Some("missing dependency declaration".to_string()),
        };
    }
    let text = match std::fs::read_to_string(&path) {
        Ok(t) => t,
        Err(e) => {
            return LoadedDeclaration {
                document: None,
                error: Some(e.to_string()),
            }
        }
    };
    match parse_dependency_declaration(&text, &path.display().to_string()) {
        Ok(doc) => LoadedDeclaration {
            document: Some(doc),
            error: None,
        },
        Err(e) => LoadedDeclaration {
            document: None,
            error: Some(e),
        },
    }
}

pub struct ClassifyResult {
    pub ok: bool,
    pub code: String,
    pub detail: String,
}

/// JS truthiness for a JSON value (undefined/null/false/0/""/NaN are falsy).
fn truthy(value: Option<&Value>) -> bool {
    match value {
        None => false,
        Some(Value::Null) => false,
        Some(Value::Bool(b)) => *b,
        Some(Value::Number(n)) => n.as_f64().map(|f| f != 0.0).unwrap_or(true),
        Some(Value::String(s)) => !s.is_empty(),
        Some(_) => true,
    }
}

fn ok() -> ClassifyResult {
    ClassifyResult {
        ok: true,
        code: String::new(),
        detail: String::new(),
    }
}
fn bad(code: &str, detail: String) -> ClassifyResult {
    ClassifyResult {
        ok: false,
        code: code.to_string(),
        detail,
    }
}

pub fn classify_resource(
    entry: &Value,
    package_root: &Path,
    skill_root: &Path,
    capabilities: &Value,
) -> ClassifyResult {
    if let Some(text) = entry.as_str() {
        return bad(
            "untyped-resource",
            format!("resource is a bare string, not a typed entry: {text}"),
        );
    }
    if !entry.is_object() {
        return bad(
            "invalid-resource",
            format!("resource is not an object: {entry}"),
        );
    }
    let klass = entry.get("class").and_then(|v| v.as_str()).unwrap_or("");
    if !DEPENDENCY_CLASSES.contains(&klass) {
        return bad(
            "unknown-class",
            format!("resource declares no known dependency class: {entry}"),
        );
    }
    match klass {
        "PACKAGE_INTERNAL" => {
            let path_str = match entry.get("path").and_then(|v| v.as_str()) {
                Some(p) if !p.is_empty() => p,
                _ => {
                    return bad(
                        "invalid-resource",
                        "PACKAGE_INTERNAL declares no path".to_string(),
                    )
                }
            };
            let target = normalize(&skill_root.join(path_str));
            let package_root_n = normalize(package_root);
            if !target.starts_with(&package_root_n) {
                return bad(
                    "escapes-package",
                    format!("PACKAGE_INTERNAL escapes the package: {path_str}"),
                );
            }
            if !target.exists() {
                return bad(
                    "missing-internal",
                    format!("PACKAGE_INTERNAL does not exist: {path_str}"),
                );
            }
            ok()
        }
        "HOST_CAPABILITY" => {
            let capability = match entry.get("capability").and_then(|v| v.as_str()) {
                Some(c) if !c.is_empty() => c,
                _ => {
                    return bad(
                        "invalid-resource",
                        "HOST_CAPABILITY names no capability".to_string(),
                    )
                }
            };
            if capabilities.get(capability).is_none() {
                return bad(
                    "undeclared-capability",
                    format!("HOST_CAPABILITY is absent from the registry: {capability}"),
                );
            }
            ok()
        }
        "PROJECT_OVERLAY" => {
            if entry.get("optional").and_then(|v| v.as_bool()) != Some(true) {
                let p = entry
                    .get("path")
                    .and_then(|v| v.as_str())
                    .unwrap_or("(no path)");
                return bad(
                    "mandatory-overlay",
                    format!("PROJECT_OVERLAY must be optional: {p}"),
                );
            }
            if !truthy(entry.get("absent")) {
                let p = entry
                    .get("path")
                    .and_then(|v| v.as_str())
                    .unwrap_or("(no path)");
                return bad(
                    "undeclared-degradation",
                    format!("PROJECT_OVERLAY states no behaviour when absent: {p}"),
                );
            }
            if let Some(p) = entry.get("path") {
                if !p.is_null() && !p.as_str().is_some_and(|s| overlay_prefix_re().is_match(s)) {
                    return bad(
                        "concrete-overlay-path",
                        format!(
                            "PROJECT_OVERLAY must use a placeholder root, not a concrete path: {p}"
                        ),
                    );
                }
            }
            ok()
        }
        _ => ok(), // HISTORICAL_EVIDENCE is inert by definition.
    }
}

fn normalize(path: &Path) -> PathBuf {
    // `resolve()`-equivalent lexical normalization (no symlink resolution),
    // matching Node's `path.resolve`/`path.relative` semantics closely
    // enough for the escapes-package containment check.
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

pub fn scan_packaged_text(
    text: &str,
    path: &str,
    skill_root: &Path,
    package_root: &Path,
) -> Vec<Finding> {
    let mut findings = Vec::new();
    if unresolved_marker_re().is_match(text) {
        findings.push(finding(
            None,
            Some(path),
            "unresolved-marker",
            "packaged text ships an unresolved TODO in place of a real reference".to_string(),
        ));
    }
    if document_re().is_match(path) {
        let placeholder = placeholder_re();
        for m in script_reference_re().find_iter(text) {
            let reference = &m.as_str()[1..m.as_str().len() - 1];
            if placeholder.is_match(reference) {
                continue;
            }
            let mut candidates = vec![normalize(&package_root.join(reference))];
            let doc_dir = Path::new(path).parent().unwrap_or(Path::new(""));
            let mut dir = normalize(&skill_root.join(doc_dir));
            loop {
                candidates.push(normalize(&dir.join(reference)));
                if dir == skill_root || !dir.starts_with(skill_root) {
                    break;
                }
                let parent = match dir.parent() {
                    Some(p) => p.to_path_buf(),
                    None => break,
                };
                if parent == dir {
                    break;
                }
                dir = parent;
            }
            if !candidates.iter().any(|c| c.exists()) {
                findings.push(finding(
                    None,
                    Some(path),
                    "dangling-script",
                    format!("document promises a script that does not exist: {reference}"),
                ));
            }
        }
    }
    findings
}

fn code_snippets(text: &str) -> Vec<String> {
    let mut snippets = Vec::new();
    for cap in fenced_code_re().captures_iter(text) {
        snippets.push(cap[1].to_string());
    }
    for cap in inline_code_re().captures_iter(text) {
        snippets.push(cap[1].to_string());
    }
    snippets
}

pub fn scan_host_command_references(
    text: &str,
    path: &str,
    command_capabilities: &HashMap<String, String>,
    host_requirements: &HashSet<String>,
    scoped_capabilities: &HashSet<String>,
) -> Vec<Finding> {
    let mut findings = Vec::new();
    let mut seen = HashSet::new();
    let declared: HashSet<&String> = if !scoped_capabilities.is_empty() {
        host_requirements
            .iter()
            .chain(scoped_capabilities.iter())
            .collect()
    } else {
        host_requirements.iter().collect()
    };
    let start_re = command_start_re();
    for snippet in code_snippets(text) {
        for line in snippet.split(['\n']) {
            let line = line.trim_end_matches('\r');
            let trimmed = line.trim();
            // `legion:oracle` is a plugin agent type, not a shell command.
            let command = start_re
                .captures(trimmed)
                .and_then(|c| c.get(1))
                .filter(|m| !trimmed[m.end()..].starts_with(':'))
                .map(|m| m.as_str().to_lowercase());
            let Some(command) = command else { continue };
            let Some(capability) = command_capabilities.get(&command) else {
                continue;
            };
            if declared.contains(capability) {
                continue;
            }
            let key = format!("{command}:{capability}");
            if !seen.insert(key) {
                continue;
            }
            findings.push(finding(
                None,
                Some(path),
                "undeclared-host-command",
                format!("command {command} requires declared host capability {capability}"),
            ));
        }
    }
    for cap in host_capability_directive_re().captures_iter(text) {
        let capability = &cap[1];
        if host_requirements.contains(capability) {
            continue;
        }
        findings.push(finding(
            None,
            Some(path),
            "undeclared-host-capability",
            format!("REQUIRES_HOST_CAPABILITY {capability} is absent from dependencies.json and hostRequirements"),
        ));
    }
    findings
}

struct BundleResult {
    findings: Vec<Finding>,
    declaration_count: usize,
    typed_resource_count: usize,
}

fn verify_bundle_dependencies(
    package_root: &Path,
    manifest_id: &str,
    capabilities: &Value,
    command_capabilities: &HashMap<String, String>,
) -> BundleResult {
    let mut findings = Vec::new();
    let bundle_dir = bundle_dir(package_root, manifest_id);
    let skill_root = package_root.join(&bundle_dir);
    let declaration = load_dependency_declaration(&skill_root);
    let relative_path = format!("{bundle_dir}/{DEPENDENCY_DECLARATION}");
    let skill_text = read_text_checked(&skill_root.join("SKILL.md"));
    let legion_frontmatter = match &skill_text {
        Ok(Some(text)) => legion_host_requirements(text),
        _ => None,
    };
    let missing = declaration.error.as_deref() == Some("missing dependency declaration");
    // A 1.0.1 skill states its host requirements in `metadata.legion`
    // (C02), so one with no declaration file declares no package resource and
    // exactly the host capabilities its frontmatter names.
    let undeclared = missing && legion_frontmatter.is_some();
    // An agent command carries no `host_requirements` key (C02-R13): its
    // declaration file alone states what it needs from the host.
    let declaration_only = matches!(legion_frontmatter, Some(None));
    let document = if undeclared {
        Some(serde_json::json!({ "resources": [] }))
    } else {
        declaration.document
    };
    let Some(document) = document else {
        let code = if missing {
            "missing-dependency-declaration"
        } else {
            "invalid-dependency-declaration"
        };
        findings.push(finding(
            Some(manifest_id),
            Some(&relative_path),
            code,
            declaration.error.unwrap_or_default(),
        ));
        return BundleResult {
            findings,
            declaration_count: 0,
            typed_resource_count: 0,
        };
    };

    let mut declared: HashSet<String> = HashSet::new();
    let resources = document
        .get("resources")
        .and_then(|v| v.as_array())
        .cloned()
        .unwrap_or_default();
    for (index, entry) in resources.iter().enumerate() {
        let result = classify_resource(entry, package_root, &skill_root, capabilities);
        if !result.ok {
            findings.push(finding(
                Some(manifest_id),
                Some(&format!("{DEPENDENCY_DECLARATION}#resources.{index}")),
                &result.code,
                result.detail,
            ));
        }
        if entry.get("class").and_then(|v| v.as_str()) == Some("HOST_CAPABILITY") {
            if let Some(cap) = entry.get("capability").and_then(|v| v.as_str()) {
                if declared.contains(cap) {
                    findings.push(finding(
                        Some(manifest_id),
                        Some(&format!("{DEPENDENCY_DECLARATION}#resources.{index}")),
                        "duplicate-host-capability",
                        format!("HOST_CAPABILITY is declared more than once: {cap}"),
                    ));
                }
                declared.insert(cap.to_string());
            }
        }
    }

    let skill_path = skill_root.join("SKILL.md");
    match skill_text {
        Ok(Some(text)) => {
            let parsed = match legion_frontmatter {
                Some(host_requirements) => Ok(host_requirements.unwrap_or_default()),
                None => parse_skill_frontmatter(&text, &format!("{bundle_dir}/SKILL.md"))
                    .map(|frontmatter| frontmatter.host_requirements),
            };
            match parsed {
                Ok(host_requirements) => {
                    let mut required: HashSet<String> = host_requirements.into_iter().collect();
                    if undeclared {
                        declared = required.clone();
                    } else if declaration_only {
                        required = declared.clone();
                    }
                    if declared != required {
                        let mut declared_sorted: Vec<&String> = declared.iter().collect();
                        declared_sorted.sort();
                        let mut required_sorted: Vec<&String> = required.iter().collect();
                        required_sorted.sort();
                        let d = declared_sorted
                            .iter()
                            .map(|s| s.as_str())
                            .collect::<Vec<_>>()
                            .join(", ");
                        let r = required_sorted
                            .iter()
                            .map(|s| s.as_str())
                            .collect::<Vec<_>>()
                            .join(", ");
                        findings.push(finding(
                        Some(manifest_id),
                        Some("SKILL.md"),
                        "host-requirement-mismatch",
                        format!(
                            "SKILL.md hostRequirements ({}) do not match dependencies.json HOST_CAPABILITY entries ({})",
                            if r.is_empty() { "none" } else { &r },
                            if d.is_empty() { "none" } else { &d }
                        ),
                    ));
                    }
                    let scoped = scoped_host_capabilities(&skill_root);
                    for f in scan_host_command_references(
                        &text,
                        "SKILL.md",
                        command_capabilities,
                        &required,
                        &scoped,
                    ) {
                        findings.push(Finding {
                            bundle_id: Some(manifest_id.to_string()),
                            ..f
                        });
                    }
                }
                Err(e) => findings.push(finding(
                    Some(manifest_id),
                    Some("SKILL.md"),
                    "invalid-skill-frontmatter",
                    e,
                )),
            }
        }
        Ok(None) => findings.push(finding(
            Some(manifest_id),
            Some("SKILL.md"),
            "invalid-skill-frontmatter",
            format!("{}: missing YAML frontmatter opener", skill_path.display()),
        )),
        Err(e) => findings.push(finding(
            Some(manifest_id),
            Some("SKILL.md"),
            "unreadable-skill-file",
            e,
        )),
    }

    BundleResult {
        findings,
        declaration_count: usize::from(!undeclared),
        typed_resource_count: resources.len(),
    }
}

/// Host requirements of a Legion 1.0.1 skill, whose frontmatter keeps
/// Legion's keys under `metadata.legion` (C02). `None` when the text is not
/// in that form, so the older top-level form is parsed instead. The inner
/// `None` is a 1.0.1 skill with no `host_requirements` key: an agent command.
fn legion_host_requirements(text: &str) -> Option<Option<Vec<String>>> {
    let mut lines = text.lines();
    if lines.next()?.trim_end() != "---" {
        return None;
    }
    let mut metadata = false;
    let mut top_level_kind = false;
    let mut requirements = None;
    for line in lines {
        if line.trim_end() == "---" {
            return (metadata && !top_level_kind).then_some(requirements);
        }
        if line.starts_with("metadata:") {
            metadata = true;
        } else if line.starts_with("kind:") {
            top_level_kind = true;
        } else if let Some(value) = line.trim_start().strip_prefix("host_requirements:") {
            if line.starts_with(' ') {
                requirements = Some(
                    value
                        .trim()
                        .trim_start_matches('[')
                        .trim_end_matches(']')
                        .split(',')
                        .map(|item| item.trim().trim_matches('"').to_string())
                        .filter(|item| !item.is_empty())
                        .collect(),
                );
            }
        }
    }
    None
}

pub fn verify_capability_aliases(package_root: &Path) -> Vec<Finding> {
    let mut findings = Vec::new();
    let path = package_root.join("src/config/capability-aliases.json");
    if !path.is_file() {
        findings.push(finding(
            None,
            Some("src/config/capability-aliases.json"),
            "invalid-alias-document",
            "capability alias document is missing".to_string(),
        ));
        return findings;
    }
    let document = match read_json(&path) {
        Ok(document) => document,
        Err(error) => {
            findings.push(finding(
                None,
                Some("src/config/capability-aliases.json"),
                "invalid-alias-document",
                format!("capability alias document is invalid: {error}"),
            ));
            return findings;
        }
    };
    let Some(aliases) = document.get("aliases").and_then(Value::as_object) else {
        findings.push(finding(
            None,
            Some("src/config/capability-aliases.json"),
            "invalid-alias-document",
            "capability aliases must be an object".to_string(),
        ));
        return findings;
    };
    let mut packages: HashSet<String> = semantic_bundle_ids(package_root).into_iter().collect();
    packages.extend(pinned_library_ids(package_root));

    for (alias, target) in aliases {
        let valid_alias = alias.starts_with('/')
            && alias.len() > 1
            && alias.as_bytes()[1].is_ascii_lowercase()
            && alias[1..].bytes().all(|b| {
                (b as char).is_ascii_lowercase() || (b as char).is_ascii_digit() || b == b'-'
            });
        if !valid_alias {
            findings.push(finding(
                None,
                Some("src/config/capability-aliases.json"),
                "invalid-alias",
                format!("invalid capability alias {alias}"),
            ));
            continue;
        }
        let Some(target) = target.as_str() else {
            findings.push(finding(
                None,
                Some("src/config/capability-aliases.json"),
                "invalid-alias-target",
                format!("alias {alias} target must be a string"),
            ));
            continue;
        };
        let mut resolved = target.split_whitespace().next().unwrap_or("").to_string();
        let mut seen = HashSet::from([alias.clone()]);
        let mut malformed_chain = false;
        while resolved.starts_with('/') {
            if let Some(next) = aliases.get(&resolved) {
                if !seen.insert(resolved.clone()) {
                    findings.push(finding(
                        None,
                        Some("src/config/capability-aliases.json"),
                        "alias-cycle",
                        format!("capability alias cycle at {resolved}"),
                    ));
                    malformed_chain = true;
                    break;
                }
                let Some(next) = next.as_str() else {
                    findings.push(finding(
                        None,
                        Some("src/config/capability-aliases.json"),
                        "invalid-alias-target",
                        format!("alias {resolved} target must be a string"),
                    ));
                    malformed_chain = true;
                    break;
                };
                resolved = next.split_whitespace().next().unwrap_or("").to_string();
            } else {
                break;
            }
        }
        if malformed_chain {
            continue;
        }
        if let Some(_prefix) = resolved.split_once(':') {
            findings.push(finding(
                None,
                Some("src/config/capability-aliases.json"),
                "unsupported-alias-target",
                format!("alias {alias} has unsupported target {resolved}"),
            ));
            continue;
        }
        if !resolved.starts_with('/') {
            findings.push(finding(
                None,
                Some("src/config/capability-aliases.json"),
                "unsupported-alias-target",
                format!("alias {alias} has unsupported target {resolved}"),
            ));
            continue;
        }
        let skill = resolved[1..].split_whitespace().next().unwrap_or("");
        if skill.is_empty() || !packages.contains(skill) {
            findings.push(finding(
                None,
                Some("src/config/capability-aliases.json"),
                "dangling-alias",
                format!("alias {alias} routes to a skill this package does not ship: {resolved}"),
            ));
        }
    }
    findings
}

pub fn verify_manifest_consumers(
    package_root: &Path,
    manifests: &HashMap<String, Value>,
) -> Vec<Finding> {
    let mut findings = Vec::new();
    for manifest in manifests.values() {
        let id = manifest.get("id").and_then(|v| v.as_str()).unwrap_or("");
        let consumers = manifest
            .pointer("/parity/consumers")
            .and_then(|v| v.as_array())
            .cloned()
            .unwrap_or_default();
        for consumer in consumers {
            let Some(consumer) = consumer.as_str() else {
                continue;
            };
            if !package_root.join(consumer).exists() {
                findings.push(finding(
                    Some(id),
                    Some(consumer),
                    "stale-consumer",
                    format!("manifest declares a consumer that no longer exists: {consumer}"),
                ));
            }
        }
    }
    findings
}

/// Ids of the library skills the plugin pins in `adapters/plugin/library.lock.json`.
/// Legion does not carry the library; an alias may still route to a pinned skill.
fn pinned_library_ids(package_root: &Path) -> Vec<String> {
    let lock = package_root.join("adapters/plugin/library.lock.json");
    let Ok(text) = std::fs::read_to_string(lock) else {
        return Vec::new();
    };
    let Ok(value) = serde_json::from_str::<Value>(&text) else {
        return Vec::new();
    };
    value["entries"]
        .as_array()
        .map(|entries| {
            entries
                .iter()
                .filter_map(|entry| entry["id"].as_str().map(str::to_owned))
                .collect()
        })
        .unwrap_or_default()
}

fn skill_dirs(parent: &Path) -> Vec<String> {
    let mut ids: Vec<String> = std::fs::read_dir(parent)
        .into_iter()
        .flatten()
        .flatten()
        .filter(|entry| entry.path().is_dir() && entry.path().join("SKILL.md").is_file())
        .map(|entry| entry.file_name().to_string_lossy().to_string())
        .collect();
    ids.sort();
    ids
}

/// Every packaged semantic bundle as `(id, directory relative to the package
/// root)`: agent commands at `skills/<id>` and library skills at
/// `library/<domain>/<id>`. An agent command wins a name both would claim.
fn semantic_bundles(package_root: &Path) -> Vec<(String, String)> {
    let mut bundles: Vec<(String, String)> = skill_dirs(&package_root.join("skills"))
        .into_iter()
        .map(|id| {
            let dir = format!("skills/{id}");
            (id, dir)
        })
        .collect();
    let library = package_root.join("library");
    let mut domains: Vec<String> = std::fs::read_dir(&library)
        .into_iter()
        .flatten()
        .flatten()
        .filter(|entry| entry.path().is_dir())
        .map(|entry| entry.file_name().to_string_lossy().to_string())
        .collect();
    domains.sort();
    for domain in domains {
        for id in skill_dirs(&library.join(&domain)) {
            if !bundles.iter().any(|(known, _)| known == &id) {
                let dir = format!("library/{domain}/{id}");
                bundles.push((id, dir));
            }
        }
    }
    bundles.sort();
    bundles
}

fn semantic_bundle_ids(package_root: &Path) -> Vec<String> {
    semantic_bundles(package_root)
        .into_iter()
        .map(|(id, _)| id)
        .collect()
}

/// The directory of bundle `id` relative to the package root. An id that
/// names no bundle keeps the agent-command location, so its absence is
/// reported against that path.
fn bundle_dir(package_root: &Path, id: &str) -> String {
    semantic_bundles(package_root)
        .into_iter()
        .find(|(known, _)| known == id)
        .map(|(_, dir)| dir)
        .unwrap_or_else(|| format!("skills/{id}"))
}

pub fn verify_manifest_coverage(
    package_root: &Path,
    manifests: &HashMap<String, Value>,
) -> Vec<Finding> {
    let mut findings = Vec::new();
    let declared: HashSet<&String> = manifests.keys().collect();
    for (id, dir) in semantic_bundles(package_root) {
        if !declared.contains(&id) {
            findings.push(finding(
                Some(&id),
                Some(&format!("{dir}/SKILL.md")),
                "missing-skill-manifest",
                "semantic bundle has no manifest and cannot enter dependency closure".to_string(),
            ));
        }
    }
    for manifest in manifests.values() {
        let id = manifest.get("id").and_then(|v| v.as_str()).unwrap_or("");
        let dir = bundle_dir(package_root, id);
        if !package_root.join(&dir).join("SKILL.md").is_file() {
            findings.push(finding(
                Some(id),
                Some(&format!("{dir}/SKILL.md")),
                "missing-skill-entry",
                "manifest declares a semantic bundle whose SKILL.md is absent".to_string(),
            ));
        }
    }
    findings
}

fn verify_route_resources(
    text: &str,
    package_root: &Path,
    skill_root: &Path,
    capabilities: &Value,
    manifest_id: &str,
) -> Vec<Finding> {
    let document: Value = match serde_json::from_str(text) {
        Ok(v) => v,
        Err(_) => {
            return vec![finding(
                Some(manifest_id),
                Some("references/route-resources.json"),
                "invalid-resource-document",
                "route resource table is not valid JSON".to_string(),
            )]
        }
    };
    let Some(sections) = document.as_object() else {
        return vec![finding(
            Some(manifest_id),
            Some("references/route-resources.json"),
            "invalid-resource-document",
            "route resource table is not a JSON object".to_string(),
        )];
    };
    let mut findings = Vec::new();
    for (section, table) in sections {
        let Some(table) = table.as_object() else {
            continue;
        };
        for (key, entries) in table {
            let Some(entries) = entries.as_array() else {
                continue;
            };
            for entry in entries {
                let result = classify_resource(entry, package_root, skill_root, capabilities);
                if !result.ok {
                    findings.push(finding(
                        Some(manifest_id),
                        Some(&format!("references/route-resources.json#{section}.{key}")),
                        &result.code,
                        result.detail,
                    ));
                }
            }
        }
    }
    findings
}

fn all_files(directory: &Path) -> Vec<PathBuf> {
    let mut out = Vec::new();
    let Ok(entries) = std::fs::read_dir(directory) else {
        return out;
    };
    for entry in entries.flatten() {
        let path = entry.path();
        if path.is_dir() {
            out.extend(all_files(&path));
        } else if path.is_file() {
            out.push(path);
        }
    }
    out
}

pub struct ClosureResult {
    pub ok: bool,
    pub findings: Vec<Finding>,
    pub semantic_bundles: usize,
    pub dependency_declarations: usize,
    pub typed_resources: usize,
}

pub fn verify_dependency_closure(
    package_root: &Path,
    manifests: &HashMap<String, Value>,
) -> Result<ClosureResult, String> {
    let registry = load_capability_registry(package_root)?;
    let capabilities = registry
        .get("capabilities")
        .cloned()
        .unwrap_or_else(|| serde_json::json!({}));
    let command_capabilities = command_capability_map(&registry)?;

    let mut findings = Vec::new();
    findings.extend(verify_manifest_consumers(package_root, manifests));
    findings.extend(verify_manifest_coverage(package_root, manifests));
    findings.extend(verify_capability_aliases(package_root));

    let mut declaration_count = 0usize;
    let mut typed_resource_count = 0usize;

    let file_ext_re = legion_pattern::regex(
        r"(?i)\.(?:md|mdx|txt|json|ya?ml|mjs|js|cjs|ts|tsx|toml|html|py|sh|ps1|vbs)$",
    );

    for manifest in manifests.values() {
        let id = manifest
            .get("id")
            .and_then(|v| v.as_str())
            .unwrap_or("")
            .to_string();
        let dir = bundle_dir(package_root, &id);
        let skill_root = package_root.join(&dir);
        if !skill_root.is_dir() {
            findings.push(finding(
                Some(id.as_str()),
                Some(&dir),
                "missing-skill-directory",
                "manifest declares a semantic bundle whose skill directory is absent".to_string(),
            ));
            continue;
        }
        let declaration =
            verify_bundle_dependencies(package_root, &id, &capabilities, &command_capabilities);
        findings.extend(declaration.findings);
        declaration_count += declaration.declaration_count;
        typed_resource_count += declaration.typed_resource_count;

        for file in all_files(&skill_root) {
            let relative_path = file
                .strip_prefix(&skill_root)
                .map(|p| p.to_string_lossy().replace('\\', "/"))
                .unwrap_or_default();
            if !file_ext_re.is_match(&relative_path) {
                continue;
            }
            let text = match std::fs::read_to_string(&file) {
                Ok(text) => text,
                Err(e) => {
                    findings.push(finding(
                        Some(id.as_str()),
                        Some(&relative_path),
                        "unreadable-packaged-file",
                        format!("packaged text file cannot be read: {e}"),
                    ));
                    continue;
                }
            };
            for f in scan_packaged_text(&text, &relative_path, &skill_root, package_root) {
                findings.push(Finding {
                    bundle_id: Some(id.clone()),
                    ..f
                });
            }
            if relative_path.ends_with("route-resources.json") {
                findings.extend(verify_route_resources(
                    &text,
                    package_root,
                    &skill_root,
                    &capabilities,
                    &id,
                ));
            }
        }
    }

    Ok(ClosureResult {
        ok: findings.is_empty(),
        findings,
        semantic_bundles: semantic_bundle_ids(package_root).len(),
        dependency_declarations: declaration_count,
        typed_resources: typed_resource_count,
    })
}

/// Every `skills/_shared/<file>` a bundle depends on must also exist under
/// the assembled portable plugin tree (`<plugin_root>/skills/_shared/<file>`).
pub fn verify_plugin_shared_closure(
    package_root: &Path,
    plugin_root: &Path,
    manifests: &HashMap<String, Value>,
) -> Vec<Finding> {
    let mut findings = Vec::new();
    let shared_root = normalize(&package_root.join("skills").join("_shared"));
    let mut ids: Vec<&String> = manifests.keys().collect();
    ids.sort();
    for id in ids {
        let skill_root = package_root.join("skills").join(id);
        let Some(document) = load_dependency_declaration(&skill_root).document else {
            continue;
        };
        let resources = document
            .get("resources")
            .and_then(|v| v.as_array())
            .cloned()
            .unwrap_or_default();
        for entry in resources {
            if entry.get("class").and_then(|v| v.as_str()) != Some("PACKAGE_INTERNAL") {
                continue;
            }
            let Some(path_str) = entry.get("path").and_then(|v| v.as_str()) else {
                continue;
            };
            let target = normalize(&skill_root.join(path_str));
            let Ok(relative) = target.strip_prefix(&shared_root) else {
                continue;
            };
            let relative = relative.to_string_lossy().replace('\\', "/");
            if !plugin_root.join("skills/_shared").join(&relative).is_file() {
                findings.push(finding(
                    Some(id),
                    Some(path_str),
                    "missing-plugin-shared",
                    format!(
                        "skills/_shared/{relative} is declared but absent from the portable plugin tree {}",
                        plugin_root.display()
                    ),
                ));
            }
        }
    }
    findings
}

pub fn run(root: &Path, plugin_root: Option<&Path>) -> bool {
    let manifest_dir = root.join("skills/manifests");
    let mut manifests: HashMap<String, Value> = HashMap::new();
    if !manifest_dir.is_dir() {
        // Legion 1.0.1 keeps no per-skill manifest registry: a bundle is a
        // directory with a SKILL.md, and each one enters the closure.
        for (id, _) in semantic_bundles(root) {
            manifests.insert(id.clone(), serde_json::json!({ "id": id }));
        }
    } else if let Ok(entries) = std::fs::read_dir(&manifest_dir) {
        for entry in entries.flatten() {
            let name = entry.file_name().to_string_lossy().to_string();
            if !name.ends_with(".json") || name.ends_with(".import-receipt.json") {
                continue;
            }
            match read_json(&entry.path()) {
                Ok(manifest) => {
                    if let Some(id) = manifest.get("id").and_then(|v| v.as_str()) {
                        manifests.insert(id.to_string(), manifest);
                    }
                }
                Err(e) => {
                    eprintln!("dependency closure failed: {e}");
                    return false;
                }
            }
        }
    }

    let mut result = match verify_dependency_closure(root, &manifests) {
        Ok(r) => r,
        Err(e) => {
            eprintln!("dependency closure failed: {e}");
            return false;
        }
    };

    if let Some(plugin_root) = plugin_root {
        result
            .findings
            .extend(verify_plugin_shared_closure(root, plugin_root, &manifests));
        result.ok = result.findings.is_empty();
    }

    if result.ok {
        println!(
            "dependency closure ok: {}/{} declarations, {} typed resources",
            result.dependency_declarations, result.semantic_bundles, result.typed_resources
        );
        return true;
    }
    for f in &result.findings {
        eprintln!(
            "{}: {}/{} — {}",
            f.code,
            f.bundle_id.as_deref().unwrap_or("-"),
            f.path.as_deref().unwrap_or("-"),
            f.detail
        );
    }
    eprintln!(
        "\ndependency closure failed: {} finding(s)",
        result.findings.len()
    );
    // JS exits 6 specifically on findings (vs. 1 for other failures); exit
    // directly here so the caller sees the same code.
    std::process::exit(6);
}

#[cfg(test)]
mod tests {
    use super::legion_host_requirements;

    #[test]
    fn library_skill_states_its_host_requirements() {
        let text = "---\nname: qa\nmetadata:\n  legion:\n    host_requirements: [legion, lg-qa]\n---\nbody\n";
        assert_eq!(
            legion_host_requirements(text),
            Some(Some(vec!["legion".to_string(), "lg-qa".to_string()]))
        );
    }

    #[test]
    fn library_skill_may_require_nothing() {
        let text = "---\nname: terse\nmetadata:\n  legion:\n    host_requirements: []\n---\n";
        assert_eq!(legion_host_requirements(text), Some(Some(Vec::new())));
    }

    #[test]
    fn agent_command_has_no_host_requirements_key() {
        let text = "---\nname: oracle\nmetadata:\n  legion:\n    tier: always\n---\n";
        assert_eq!(legion_host_requirements(text), Some(None));
    }

    #[test]
    fn older_top_level_form_is_left_to_its_own_parser() {
        let text = "---\nname: old\nkind: capability\nhostRequirements:\n  - legion\n---\n";
        assert_eq!(legion_host_requirements(text), None);
        assert_eq!(legion_host_requirements("no frontmatter"), None);
    }
}
