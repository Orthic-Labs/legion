// `export-skills` and `check-export`: a generated, self-checking copy of chosen
// skills for another host. `skills/` stays the only place skills are written.
//
// The transform, per exported skill (a router skill is split into one exported
// skill per specialist, each with its own description):
//   - `legion-skill://` links, relative links and backticked document paths are
//     rewritten to relative paths inside the export; a path into a skill that
//     is not part of the export becomes a plain pointer to that skill;
//   - `skills/_shared/*.md` is copied into every exported folder as `_shared/`;
//   - the budget-key block is replaced by the six-part layout (what it is for,
//     when to use, inputs it needs, steps, what needs the user's yes, how to
//     validate the result);
//   - slash-command mentions become skill names;
//   - program calls with a declared bot alternative are replaced; any other
//     program call fails the export;
//   - a manifest records a digest per exported folder.
// Layouts: `<out>/skills/<name>/` (plain skill folders) and
// `<out>/plugin/` (the same folders plus `.cursor-plugin/plugin.json`).
// `check-export` regenerates in memory and fails on any edited, missing, extra
// or stale file.

use crate::checks::dangling_paths::program_calls;
use crate::checks::{read_json, read_text_checked};
use crate::shared::capabilities::{command_capability_map, load_capability_registry};
use crate::shared::read_dir_entries;
use serde_json::{json, Value};
use sha2::{Digest, Sha256};
use std::collections::{BTreeMap, BTreeSet, HashMap};
use std::path::Path;

const CONFIG: &str = "src/registry/skill-export.json";
const VERSION_FILE: &str = "release/version.json";
const MANIFEST_KIND: &str = "legion-skill-export-manifest";
const SKIPPED_DIRS: &[&str] = &["evals", "agents", "node_modules"];
const EXTRA_SLASH_NAMES: &[&str] = &["goal", "council", "oracle", "sage", "alchemist"];
const BUDGET_KEYS: &[&str] = &[
    "PRIMARY_DELIVERABLE",
    "SPECIALIST_REFS_MAX",
    "CHILD_AGENTS_MAX",
    "EXTERNAL_REQUESTS_MAX",
    "MAY_ADD_TASKS",
    "MAY_CALL_SKILLS",
    "REQUIRED_READS",
    "PRECEDENCE",
    "TERMINAL",
];
const SIX_PART_HEADINGS: &[&str] = &[
    "## What it is for",
    "## When to use",
    "## Inputs it needs",
    "## Steps",
    "## What needs the user's yes",
    "## How to validate the result",
];

struct HostConfig {
    default_out: String,
    plugin_name: String,
    plugin_description: String,
    skills: Vec<(String, bool)>,
    alternatives: Vec<(String, String)>,
}

struct Unit {
    name: String,
    prefix: String,
    entry: String,
    exclude: Vec<String>,
    description: String,
    host_requirements: Vec<String>,
}

impl Unit {
    fn owns(&self, file: &str) -> bool {
        if !file.starts_with(&self.prefix) || !file.ends_with(".md") {
            return false;
        }
        if self.exclude.iter().any(|e| file.starts_with(e.as_str())) {
            return false;
        }
        !file[self.prefix.len()..]
            .split('/')
            .any(|part| SKIPPED_DIRS.contains(&part))
    }

    fn path_in_unit(&self, file: &str) -> String {
        if file == self.entry {
            "SKILL.md".to_string()
        } else {
            file[self.prefix.len()..].to_string()
        }
    }
}

struct Ctx<'a> {
    root: &'a Path,
    host: &'a str,
    units: &'a [Unit],
    cfg: &'a HostConfig,
    commands: &'a HashMap<String, String>,
    slash_names: &'a BTreeSet<String>,
    registry: &'a Value,
}

enum Target {
    Unit(String, String),
    Shared(String),
    Outside(String, String),
    Missing,
}

enum Rewrite {
    Path(String),
    Pointer(String, String),
    Missing,
}

#[derive(Default)]
struct Budget {
    primary: Option<String>,
    terminal: Option<String>,
    reads: Vec<String>,
}

// ---------------------------------------------------------------- reading

fn read_source(root: &Path, rel: &str) -> Result<String, String> {
    let text =
        read_text_checked(&root.join(rel))?.ok_or_else(|| format!("{rel}: not a text file"))?;
    Ok(text.replace("\r\n", "\n"))
}

fn split_frontmatter(text: &str) -> Option<(&str, &str)> {
    let rest = text.strip_prefix("---\n")?;
    let end = rest.find("\n---")?;
    let after = &rest[end + 4..];
    let body = after.split_once('\n').map(|(_, b)| b).unwrap_or("");
    Some((&rest[..end], body))
}

fn unquote(value: &str) -> String {
    let v = value.trim();
    if v.len() >= 2 && v.starts_with('"') && v.ends_with('"') {
        return v[1..v.len() - 1].replace("\\\"", "\"");
    }
    if v.len() >= 2 && v.starts_with('\'') && v.ends_with('\'') {
        return v[1..v.len() - 1].to_string();
    }
    v.to_string()
}

fn fm_scalar(fm: &str, key: &str) -> Option<String> {
    let lines: Vec<&str> = fm.lines().collect();
    let prefix = format!("{key}:");
    let idx = lines.iter().position(|l| l.starts_with(&prefix))?;
    let value = lines[idx][prefix.len()..].trim();
    if value.starts_with('>') || value.starts_with('|') {
        let folded = value.starts_with('>');
        let mut parts: Vec<&str> = Vec::new();
        for line in &lines[idx + 1..] {
            if line.trim().is_empty() {
                continue;
            }
            if line.starts_with(char::is_whitespace) {
                parts.push(line.trim());
            } else {
                break;
            }
        }
        return Some(parts.join(if folded { " " } else { "\n" }));
    }
    Some(unquote(value))
}

fn fm_list(fm: &str, key: &str) -> Vec<String> {
    let lines: Vec<&str> = fm.lines().collect();
    let prefix = format!("{key}:");
    let Some(idx) = lines.iter().position(|l| l.starts_with(&prefix)) else {
        return Vec::new();
    };
    let mut out = Vec::new();
    for line in &lines[idx + 1..] {
        if line.trim().is_empty() {
            continue;
        }
        let trimmed = line.trim_start();
        if line.starts_with(char::is_whitespace) && trimmed.starts_with("- ") {
            out.push(unquote(&trimmed[2..]));
        } else {
            break;
        }
    }
    out
}

fn list_files(root: &Path, rel_dir: &str, out: &mut Vec<String>) -> Result<(), String> {
    let mut entries = read_dir_entries(&root.join(rel_dir))?;
    entries.sort_by(|a, b| a.0.cmp(&b.0));
    for (name, file_type) in entries {
        if name.starts_with('.') {
            continue;
        }
        let rel = format!("{rel_dir}{name}");
        if file_type.is_dir() {
            list_files(root, &format!("{rel}/"), out)?;
        } else if file_type.is_file() {
            out.push(rel);
        }
    }
    Ok(())
}

fn read_tree(dir: &Path, rel_dir: &str, out: &mut BTreeMap<String, Vec<u8>>) -> Result<(), String> {
    for (name, file_type) in read_dir_entries(dir)? {
        let rel = format!("{rel_dir}{name}");
        let path = dir.join(&name);
        if file_type.is_dir() {
            read_tree(&path, &format!("{rel}/"), out)?;
        } else if file_type.is_file() {
            let bytes = std::fs::read(&path).map_err(|e| format!("{}: {e}", path.display()))?;
            out.insert(rel, bytes);
        }
    }
    Ok(())
}

// ---------------------------------------------------------------- config & units

fn load_config(root: &Path, host: &str) -> Result<HostConfig, String> {
    let doc = read_json(&root.join(CONFIG))?;
    if doc.get("kind").and_then(Value::as_str) != Some("legion-skill-export") {
        return Err(format!("{CONFIG}: unsupported kind"));
    }
    let h = doc
        .get("hosts")
        .and_then(|v| v.get(host))
        .ok_or_else(|| format!("{CONFIG}: no host `{host}`"))?;
    let text = |key: &str| -> Result<String, String> {
        h.get(key)
            .and_then(Value::as_str)
            .filter(|s| !s.is_empty())
            .map(str::to_string)
            .ok_or_else(|| format!("{CONFIG}: hosts.{host}.{key} must be a non-empty string"))
    };
    let skills = h
        .get("skills")
        .and_then(Value::as_array)
        .ok_or_else(|| format!("{CONFIG}: hosts.{host}.skills must be an array"))?
        .iter()
        .map(|e| -> Result<(String, bool), String> {
            let id = e
                .get("id")
                .and_then(Value::as_str)
                .ok_or_else(|| format!("{CONFIG}: a skills entry has no id"))?;
            Ok((
                id.to_string(),
                e.get("ready").and_then(Value::as_bool).unwrap_or(false),
            ))
        })
        .collect::<Result<Vec<_>, String>>()?;
    let mut alternatives = Vec::new();
    if let Some(list) = h.get("programAlternatives").and_then(Value::as_array) {
        for e in list {
            let call = e.get("call").and_then(Value::as_str);
            let replacement = e.get("replacement").and_then(Value::as_str);
            match (call, replacement) {
                (Some(c), Some(r)) if !c.is_empty() && !r.is_empty() => {
                    alternatives.push((c.to_string(), r.to_string()))
                }
                _ => {
                    return Err(format!(
                        "{CONFIG}: a programAlternatives entry needs call and replacement"
                    ))
                }
            }
        }
    }
    // Longest call first so `gsc_query_v2` is replaced before `gsc_query`.
    alternatives.sort_by_key(|a| std::cmp::Reverse(a.0.len()));
    Ok(HostConfig {
        default_out: text("defaultOut")?,
        plugin_name: text("pluginName")?,
        plugin_description: text("pluginDescription")?,
        skills,
        alternatives,
    })
}

fn collect_units(root: &Path, skill: &str) -> Result<Vec<Unit>, String> {
    let entry = format!("skills/{skill}/SKILL.md");
    let text = read_source(root, &entry)?;
    let (fm, _) =
        split_frontmatter(&text).ok_or_else(|| format!("{entry}: missing frontmatter"))?;
    let description = fm_scalar(fm, "description")
        .filter(|d| !d.is_empty())
        .ok_or_else(|| format!("{entry}: missing description"))?;
    let host_requirements = fm_list(fm, "hostRequirements");
    let spec_root = format!("skills/{skill}/specialists/");
    let mut units = vec![Unit {
        name: skill.to_string(),
        prefix: format!("skills/{skill}/"),
        entry,
        exclude: vec![spec_root.clone()],
        description,
        host_requirements: host_requirements.clone(),
    }];
    let spec_dir = root.join(&spec_root);
    if spec_dir.is_dir() {
        let mut dirs: Vec<String> = read_dir_entries(&spec_dir)?
            .into_iter()
            .filter(|(_, file_type)| file_type.is_dir())
            .map(|(name, _)| name)
            .collect();
        dirs.sort();
        for dir in dirs {
            let guide = format!("{spec_root}{dir}/GUIDE.md");
            if !root.join(&guide).is_file() {
                continue;
            }
            let guide_text = read_source(root, &guide)?;
            let (guide_fm, _) = split_frontmatter(&guide_text)
                .ok_or_else(|| format!("{guide}: missing frontmatter"))?;
            let name = fm_scalar(guide_fm, "name")
                .filter(|n| !n.is_empty())
                .unwrap_or_else(|| format!("{skill}-{dir}"));
            let description = fm_scalar(guide_fm, "description")
                .filter(|d| !d.is_empty())
                .ok_or_else(|| format!("{guide}: missing description"))?;
            units.push(Unit {
                name,
                prefix: format!("{spec_root}{dir}/"),
                entry: guide,
                exclude: Vec::new(),
                description,
                host_requirements: host_requirements.clone(),
            });
        }
    }
    Ok(units)
}

// ---------------------------------------------------------------- paths

fn normalize(path: &str) -> Option<String> {
    let mut parts: Vec<&str> = Vec::new();
    for seg in path.split('/') {
        match seg {
            "" | "." => {}
            ".." => {
                parts.pop()?;
            }
            s => parts.push(s),
        }
    }
    Some(parts.join("/"))
}

fn is_external(target: &str) -> bool {
    target.contains("://")
        || target.starts_with('#')
        || target.starts_with("mailto:")
        || target.starts_with("tel:")
        || target.contains(['{', '}', '<', '>', '$', '*'])
}

fn classify(ctx: &Ctx, norm: &str) -> Target {
    if let Some(rest) = norm.strip_prefix("skills/_shared/") {
        return Target::Shared(rest.to_string());
    }
    let owner = ctx
        .units
        .iter()
        .filter(|u| u.owns(norm))
        .max_by_key(|u| u.prefix.len());
    if let Some(unit) = owner {
        return Target::Unit(unit.name.clone(), unit.path_in_unit(norm));
    }
    let base = norm.rsplit('/').next().unwrap_or(norm).to_string();
    let skill = norm
        .strip_prefix("skills/")
        .and_then(|rest| rest.split('/').next())
        .unwrap_or("")
        .to_string();
    Target::Outside(skill, base)
}

fn resolve(ctx: &Ctx, cur_src: &str, path: &str) -> Target {
    let dir = cur_src.rsplit_once('/').map(|(d, _)| d).unwrap_or("");
    let mut candidates = vec![format!("{dir}/{path}")];
    if cur_src.starts_with("skills/") {
        let skill_dir: Vec<&str> = cur_src.split('/').take(2).collect();
        candidates.push(format!("{}/{path}", skill_dir.join("/")));
    }
    candidates.push(path.to_string());
    for candidate in candidates {
        let Some(norm) = normalize(&candidate) else {
            continue;
        };
        if ctx.root.join(&norm).is_file() {
            return classify(ctx, &norm);
        }
    }
    Target::Missing
}

fn relative_link(from_unit: &str, from_dest: &str, to_unit: &str, to_path: &str) -> String {
    let mut from: Vec<&str> = vec![from_unit];
    let from_dir = from_dest.rsplit_once('/').map(|(d, _)| d).unwrap_or("");
    from.extend(from_dir.split('/').filter(|s| !s.is_empty()));
    let mut to: Vec<&str> = vec![to_unit];
    to.extend(to_path.split('/').filter(|s| !s.is_empty()));
    let common = from
        .iter()
        .zip(to.iter())
        .take_while(|(a, b)| a == b)
        .count()
        .min(to.len() - 1);
    let mut parts: Vec<&str> = vec![".."; from.len() - common];
    parts.extend(&to[common..]);
    parts.join("/")
}

fn rewrite_token(ctx: &Ctx, unit: &Unit, cur_src: &str, cur_dest: &str, token: &str) -> Rewrite {
    let (path, anchor) = match token.split_once('#') {
        Some((p, a)) => (p, format!("#{a}")),
        None => (token, String::new()),
    };
    if path.is_empty() {
        return Rewrite::Missing;
    }
    match resolve(ctx, cur_src, path) {
        Target::Unit(u, p) => Rewrite::Path(format!(
            "{}{anchor}",
            relative_link(&unit.name, cur_dest, &u, &p)
        )),
        Target::Shared(rest) => Rewrite::Path(format!(
            "{}{anchor}",
            relative_link(&unit.name, cur_dest, &unit.name, &format!("_shared/{rest}"))
        )),
        Target::Outside(skill, file) => Rewrite::Pointer(skill, file),
        Target::Missing => Rewrite::Missing,
    }
}

fn pointer(skill: &str, file: &str, ticks: bool) -> String {
    let shown = if ticks {
        format!("`{file}`")
    } else {
        file.to_string()
    };
    if skill.is_empty() {
        shown
    } else {
        format!("{shown} in the {skill} skill")
    }
}

// ---------------------------------------------------------------- text transform

fn rewrite_paths(
    ctx: &Ctx,
    unit: &Unit,
    cur_src: &str,
    cur_dest: &str,
    text: &str,
    errors: &mut Vec<String>,
    warnings: &mut Vec<String>,
) -> String {
    let pass = legion_pattern::regex(
        r"legion-skill://(?P<ls>[A-Za-z0-9_][A-Za-z0-9_./-]*[A-Za-z0-9_])|\[(?P<mt>[^\]\n]*)\]\((?P<ml>[^)\s]+)\)|`(?P<bt>[^`\n]+)`",
    );
    let path_like = legion_pattern::regex(
        r"^(?:(?:\.\./|\./|references/|specialists/|skills/|_shared/)[A-Za-z0-9_.\-/]*)?[A-Za-z0-9_\-]+\.(?:md|json|ya?ml|txt|csv)(?:#[A-Za-z0-9_\-]+)?$",
    );
    let label = format!("{}/{cur_dest}", unit.name);
    pass.replace_all(text, |caps: &regex::Captures| -> String {
        if let Some(ls) = caps.name("ls") {
            let token = format!("skills/{}", ls.as_str());
            return match rewrite_token(ctx, unit, cur_src, cur_dest, &token) {
                Rewrite::Path(p) => p,
                Rewrite::Pointer(s, f) => pointer(&s, &f, false),
                Rewrite::Missing => {
                    errors.push(format!(
                        "{label}: `legion-skill://{}` does not resolve to a file",
                        ls.as_str()
                    ));
                    caps[0].to_string()
                }
            };
        }
        if let (Some(mt), Some(ml)) = (caps.name("mt"), caps.name("ml")) {
            let raw = ml.as_str();
            let token = match raw.strip_prefix("legion-skill://") {
                Some(rest) => format!("skills/{rest}"),
                None => raw.to_string(),
            };
            if raw.strip_prefix("legion-skill://").is_none() && is_external(raw) {
                return caps[0].to_string();
            }
            return match rewrite_token(ctx, unit, cur_src, cur_dest, &token) {
                Rewrite::Path(p) => format!("[{}]({p})", mt.as_str()),
                Rewrite::Pointer(s, f) => format!("{} ({})", mt.as_str(), pointer(&s, &f, false)),
                Rewrite::Missing => {
                    errors.push(format!("{label}: link `{raw}` does not resolve to a file"));
                    caps[0].to_string()
                }
            };
        }
        if let Some(bt) = caps.name("bt") {
            let span = bt.as_str();
            if let Some(rest) = span.strip_prefix("legion-skill://") {
                let token = format!("skills/{rest}");
                return match rewrite_token(ctx, unit, cur_src, cur_dest, &token) {
                    Rewrite::Path(p) => format!("`{p}`"),
                    Rewrite::Pointer(s, f) => pointer(&s, &f, true),
                    Rewrite::Missing => {
                        errors.push(format!("{label}: `{span}` does not resolve to a file"));
                        caps[0].to_string()
                    }
                };
            }
            if path_like.is_match(span) {
                return match rewrite_token(ctx, unit, cur_src, cur_dest, span) {
                    Rewrite::Path(p) => format!("`{p}`"),
                    Rewrite::Pointer(s, f) => pointer(&s, &f, true),
                    Rewrite::Missing => {
                        warnings.push(format!("{label}: path `{span}` does not resolve"));
                        caps[0].to_string()
                    }
                };
            }
        }
        caps[0].to_string()
    })
    .into_owned()
}

fn slash_regex() -> regex::Regex {
    legion_pattern::regex(
        r#"(?m)(?P<pre>^|[\s(`"'])/(?P<name>[a-z][a-z0-9-]*)(?P<tail>[A-Za-z0-9_/]*(?:\.[A-Za-z0-9]+)?)"#,
    )
}

fn replace_slash(ctx: &Ctx, text: &str) -> String {
    slash_regex()
        .replace_all(text, |caps: &regex::Captures| -> String {
            let pre = &caps["pre"];
            let name = &caps["name"];
            if !caps["tail"].is_empty() || !ctx.slash_names.contains(name) {
                return caps[0].to_string();
            }
            if pre.is_empty() || pre == "`" || pre == "\"" || pre == "'" {
                format!("{pre}{name}")
            } else {
                format!("{pre}the {name} skill")
            }
        })
        .into_owned()
}

fn apply_alternatives(ctx: &Ctx, text: &str) -> String {
    let mut out = text.to_string();
    for (call, replacement) in &ctx.cfg.alternatives {
        out = out.replace(call.as_str(), replacement.as_str());
    }
    out
}

fn scan_calls(ctx: &Ctx, label: &str, text: &str) -> Vec<String> {
    let mut errors = Vec::new();
    for call in program_calls(text, ctx.commands) {
        errors.push(format!(
            "{label}:{}: program call `{}` has no `{}` alternative in {CONFIG}",
            call.line, call.text, ctx.host
        ));
    }
    let tool_names = legion_pattern::regex(r"\blegion_[a-z0-9_]+");
    for (idx, line) in text.lines().enumerate() {
        for m in tool_names.find_iter(line) {
            errors.push(format!(
                "{label}:{}: tool call `{}` has no `{}` alternative in {CONFIG}",
                idx + 1,
                m.as_str(),
                ctx.host
            ));
        }
    }
    errors
}

fn transform_text(
    ctx: &Ctx,
    unit: &Unit,
    cur_src: &str,
    cur_dest: &str,
    text: &str,
    errors: &mut Vec<String>,
    warnings: &mut Vec<String>,
) -> String {
    let rewritten = rewrite_paths(ctx, unit, cur_src, cur_dest, text, errors, warnings);
    let slashed = replace_slash(ctx, &rewritten);
    let replaced = apply_alternatives(ctx, &slashed);
    errors.extend(scan_calls(
        ctx,
        &format!("{}/{cur_dest}", unit.name),
        &replaced,
    ));
    replaced
}

// ---------------------------------------------------------------- six-part layout

fn budget_key(line: &str) -> Option<&'static str> {
    BUDGET_KEYS
        .iter()
        .copied()
        .find(|key| line.starts_with(*key) && line[key.len()..].starts_with(':'))
}

fn strip_budget_block(body: &str) -> (String, Budget) {
    let lines: Vec<&str> = body.lines().collect();
    let Some(start) = lines.iter().position(|l| budget_key(l).is_some()) else {
        return (body.to_string(), Budget::default());
    };
    let mut end = start;
    while end < lines.len() && !lines[end].trim().is_empty() {
        end += 1;
    }
    let mut budget = Budget::default();
    let mut current: Option<&str> = None;
    for line in &lines[start..end] {
        if let Some(key) = budget_key(line) {
            let value = line[key.len() + 1..].trim().to_string();
            current = Some(key);
            match key {
                "PRIMARY_DELIVERABLE" => budget.primary = Some(value),
                "TERMINAL" => budget.terminal = Some(value),
                "REQUIRED_READS" if !value.is_empty() => budget.reads.push(value),
                _ => {}
            }
        } else if current == Some("REQUIRED_READS") {
            let item = line.trim().trim_start_matches("- ").trim();
            if !item.is_empty() {
                budget.reads.push(item.to_string());
            }
        }
    }
    let mut rest: Vec<&str> = lines[..start].to_vec();
    rest.extend_from_slice(&lines[end..]);
    (rest.join("\n"), budget)
}

fn take_section(body: &str, needle: &str) -> (String, Option<String>) {
    let lines: Vec<&str> = body.lines().collect();
    let Some(start) = lines
        .iter()
        .position(|l| l.starts_with("## ") && l.to_lowercase().contains(needle))
    else {
        return (body.to_string(), None);
    };
    let mut end = start + 1;
    while end < lines.len() && !lines[end].starts_with("## ") && !lines[end].starts_with("# ") {
        end += 1;
    }
    let section = lines[start + 1..end].join("\n").trim().to_string();
    let mut rest: Vec<&str> = lines[..start].to_vec();
    rest.extend_from_slice(&lines[end..]);
    (rest.join("\n"), Some(section))
}

fn take_title(body: &str, fallback: &str) -> (String, String) {
    let lines: Vec<&str> = body.lines().collect();
    match lines.iter().position(|l| l.starts_with("# ")) {
        Some(idx) => {
            let title = lines[idx][2..].trim().to_string();
            let mut rest: Vec<&str> = lines[..idx].to_vec();
            rest.extend_from_slice(&lines[idx + 1..]);
            (rest.join("\n"), title)
        }
        None => (body.to_string(), fallback.to_string()),
    }
}

fn first_sentence(text: &str) -> String {
    match text.find(". ") {
        Some(i) => text[..=i].trim().to_string(),
        None => text.trim().to_string(),
    }
}

fn capability_lines(ctx: &Ctx, unit: &Unit, errors: &mut Vec<String>) -> Vec<String> {
    let mut lines = Vec::new();
    for id in &unit.host_requirements {
        let column = ctx
            .registry
            .get("capabilities")
            .and_then(|c| c.get(id))
            .and_then(|e| e.get(ctx.host));
        let Some(column) = column else {
            errors.push(format!(
                "{}: capability `{id}` has no `{}` column in src/registry/capabilities.json",
                unit.name, ctx.host
            ));
            continue;
        };
        let provider = column.get("provider").and_then(Value::as_str);
        let fallback = column.get("fallback").and_then(Value::as_str).unwrap_or("");
        lines.push(match provider {
            Some(p) => format!("- {id} ({p}): {fallback}"),
            None => format!("- {id}: {fallback}"),
        });
    }
    lines
}

fn build_entry(
    ctx: &Ctx,
    unit: &Unit,
    errors: &mut Vec<String>,
    warnings: &mut Vec<String>,
) -> Result<String, String> {
    let text = read_source(ctx.root, &unit.entry)?;
    let (_, body) =
        split_frontmatter(&text).ok_or_else(|| format!("{}: missing frontmatter", unit.entry))?;
    let description = apply_alternatives(ctx, &replace_slash(ctx, &unit.description));
    let transformed = transform_text(ctx, unit, &unit.entry, "SKILL.md", body, errors, warnings);
    let (rest, title) = take_title(&transformed, &unit.name);
    let (rest, budget) = strip_budget_block(&rest);
    let (rest, approval) = take_section(&rest, "approval");

    let sentence = first_sentence(&description);
    let remainder = description[sentence.len().min(description.len())..]
        .trim()
        .to_string();
    let purpose = match &budget.primary {
        Some(p) if !p.is_empty() => format!("{sentence} Deliverable: {p}"),
        _ => sentence.clone(),
    };
    let when = if remainder.is_empty() {
        description.clone()
    } else {
        remainder
    };

    let mut inputs: Vec<String> = Vec::new();
    inputs.push(
        "- The request, the audience, and any facts or sources the user supplies. Ask for anything missing before starting."
            .to_string(),
    );
    for read in &budget.reads {
        inputs.push(format!("- Read first: {read}"));
    }
    let capability = capability_lines(ctx, unit, errors);
    if !capability.is_empty() {
        inputs.push("- Tools it can use, and what to do without them:".to_string());
        for line in capability {
            inputs.push(format!("  {line}"));
        }
    }

    let yes = approval.filter(|a| !a.is_empty()).unwrap_or_else(|| {
        "Do not send, post, publish, delete or spend on the user's behalf without a clear yes for that specific action. Never ask for or print passwords, keys or tokens."
            .to_string()
    });
    let validate = match &budget.terminal {
        Some(t) if !t.is_empty() => format!(
            "Check that: {t}\nThen re-read the result against the request, confirm every fact has a source or is marked as needed, and report anything you could not verify."
        ),
        _ => "Re-read the result against the request, confirm every fact has a source or is marked as needed, and report anything you could not verify."
            .to_string(),
    };

    let escaped = description.replace('\\', "\\\\").replace('"', "\\\"");
    Ok(format!(
        "---\nname: {name}\ndescription: \"{escaped}\"\n---\n\n# {title}\n\n## What it is for\n\n{purpose}\n\n## When to use\n\n{when}\n\n## Inputs it needs\n\n{inputs}\n\n## Steps\n\n{steps}\n\n## What needs the user's yes\n\n{yes}\n\n## How to validate the result\n\n{validate}\n",
        name = unit.name,
        inputs = inputs.join("\n"),
        steps = rest.trim(),
    ))
}

// ---------------------------------------------------------------- validation

fn validate_text(ctx: &Ctx, label: &str, text: &str, is_entry: bool) -> Vec<String> {
    let mut errors = Vec::new();
    if text.contains("legion-skill://") {
        errors.push(format!("{label}: a private `legion-skill://` link remains"));
    }
    let private = legion_pattern::regex(r"\bskills/[A-Za-z0-9_-]+/");
    if let Some(m) = private.find(text) {
        errors.push(format!(
            "{label}: a private path remains (`{}`)",
            m.as_str()
        ));
    }
    for caps in slash_regex().captures_iter(text) {
        if caps["tail"].is_empty() && ctx.slash_names.contains(&caps["name"]) {
            errors.push(format!(
                "{label}: a slash command remains (`/{}`)",
                &caps["name"]
            ));
        }
    }
    for (idx, line) in text.lines().enumerate() {
        if let Some(key) = budget_key(line) {
            errors.push(format!(
                "{label}:{}: a budget key remains (`{key}`)",
                idx + 1
            ));
        }
    }
    errors.extend(scan_calls(ctx, label, text));
    if is_entry {
        let mut cursor = 0usize;
        for heading in SIX_PART_HEADINGS {
            match text[cursor..].find(&format!("\n{heading}\n")) {
                Some(i) => cursor += i + heading.len(),
                None => {
                    errors.push(format!("{label}: six-part layout is missing `{heading}`"));
                    break;
                }
            }
        }
    }
    errors
}

fn check_links(unit: &str, path: &str, text: &str, tree: &BTreeSet<String>) -> Vec<String> {
    let link = legion_pattern::regex(r"\]\(([^)\s]+)\)");
    let dir = path.rsplit_once('/').map(|(d, _)| d).unwrap_or("");
    let mut errors = Vec::new();
    for cap in link.captures_iter(text) {
        let target = &cap[1];
        if is_external(target) {
            continue;
        }
        let file = target.split('#').next().unwrap_or("");
        if file.is_empty() {
            continue;
        }
        let joined = format!("{unit}/{dir}/{file}");
        match normalize(&joined) {
            Some(norm) if tree.contains(&norm) => {}
            _ => errors.push(format!(
                "{unit}/{path}: link `{target}` does not resolve inside the export"
            )),
        }
    }
    errors
}

// ---------------------------------------------------------------- build

fn sha256_hex(bytes: &[u8]) -> String {
    hex::encode(Sha256::digest(bytes))
}

fn unit_digest(files: &BTreeMap<String, String>) -> String {
    let mut hasher = Sha256::new();
    for (path, text) in files {
        hasher.update(path.as_bytes());
        hasher.update([0u8]);
        hasher.update(sha256_hex(text.as_bytes()).as_bytes());
        hasher.update(b"\n");
    }
    format!("sha256:{}", hex::encode(hasher.finalize()))
}

fn build_unit(
    ctx: &Ctx,
    unit: &Unit,
    errors: &mut Vec<String>,
    warnings: &mut Vec<String>,
) -> Result<BTreeMap<String, String>, String> {
    let mut files = BTreeMap::new();
    files.insert(
        "SKILL.md".to_string(),
        build_entry(ctx, unit, errors, warnings)?,
    );
    let mut own = Vec::new();
    list_files(ctx.root, &unit.prefix, &mut own)?;
    for file in own {
        if file == unit.entry || !unit.owns(&file) {
            continue;
        }
        let dest = unit.path_in_unit(&file);
        let text = read_source(ctx.root, &file)?;
        let out = transform_text(ctx, unit, &file, &dest, &text, errors, warnings);
        files.insert(dest, out);
    }
    let mut shared = Vec::new();
    list_files(ctx.root, "skills/_shared/", &mut shared)?;
    for file in shared.into_iter().filter(|f| f.ends_with(".md")) {
        let name = file.rsplit('/').next().unwrap_or(&file).to_string();
        let dest = format!("_shared/{name}");
        let text = read_source(ctx.root, &file)?;
        let out = transform_text(ctx, unit, &file, &dest, &text, errors, warnings);
        files.insert(dest, out);
    }
    Ok(files)
}

type Export = (BTreeMap<String, Vec<u8>>, Vec<String>);

/// The full expected export, path (relative to the export root) to bytes, plus
/// non-fatal warnings. `Err` carries every reason the export cannot be built.
fn build_export(
    root: &Path,
    host: &str,
    selected: &[String],
    include_pending: bool,
) -> Result<Export, Vec<String>> {
    let cfg = load_config(root, host).map_err(|e| vec![e])?;
    let chosen: Vec<String> = if selected.is_empty() {
        cfg.skills
            .iter()
            .filter(|(_, ready)| *ready || include_pending)
            .map(|(id, _)| id.clone())
            .collect()
    } else {
        for id in selected {
            if !cfg.skills.iter().any(|(s, _)| s == id) {
                return Err(vec![format!(
                    "{CONFIG}: `{id}` is not listed for host `{host}`"
                )]);
            }
        }
        selected.to_vec()
    };
    if chosen.is_empty() {
        return Err(vec![format!(
            "no skill is ready to export for host `{host}`"
        )]);
    }
    let registry = load_capability_registry(root).map_err(|e| vec![e])?;
    let commands = command_capability_map(&registry).map_err(|e| vec![e])?;

    let mut slash_names: BTreeSet<String> =
        EXTRA_SLASH_NAMES.iter().map(|s| s.to_string()).collect();
    let skills_dir = root.join("skills");
    for (name, file_type) in read_dir_entries(&skills_dir).map_err(|e| vec![e])? {
        if file_type.is_dir() && name != "_shared" && name != "manifests" {
            slash_names.insert(name);
        }
    }

    let mut units: Vec<Unit> = Vec::new();
    for id in &chosen {
        units.extend(collect_units(root, id).map_err(|e| vec![e])?);
    }
    let mut seen = BTreeSet::new();
    for unit in &units {
        if !seen.insert(unit.name.clone()) {
            return Err(vec![format!(
                "two exported skills are named `{}`",
                unit.name
            )]);
        }
    }

    let ctx = Ctx {
        root,
        host,
        units: &units,
        cfg: &cfg,
        commands: &commands,
        slash_names: &slash_names,
        registry: &registry,
    };
    let mut errors: Vec<String> = Vec::new();
    let mut warnings: Vec<String> = Vec::new();
    let mut built: Vec<(&Unit, BTreeMap<String, String>)> = Vec::new();
    for unit in &units {
        match build_unit(&ctx, unit, &mut errors, &mut warnings) {
            Ok(files) => built.push((unit, files)),
            Err(e) => errors.push(e),
        }
    }

    let mut tree: BTreeSet<String> = BTreeSet::new();
    for (unit, files) in &built {
        for path in files.keys() {
            tree.insert(format!("{}/{path}", unit.name));
        }
    }
    for (unit, files) in &built {
        for (path, text) in files {
            let label = format!("{}/{path}", unit.name);
            errors.extend(validate_text(&ctx, &label, text, path == "SKILL.md"));
            errors.extend(check_links(&unit.name, path, text, &tree));
        }
    }
    errors.sort();
    errors.dedup();
    if !errors.is_empty() {
        return Err(errors);
    }

    let version = read_json(&root.join(VERSION_FILE))
        .map_err(|e| vec![e])?
        .get("version")
        .and_then(Value::as_str)
        .map(str::to_string)
        .ok_or_else(|| vec![format!("{VERSION_FILE}: no version")])?;

    let mut out: BTreeMap<String, Vec<u8>> = BTreeMap::new();
    let mut manifest_skills = Vec::new();
    for (unit, files) in &built {
        for (path, text) in files {
            out.insert(
                format!("skills/{}/{path}", unit.name),
                text.clone().into_bytes(),
            );
            out.insert(
                format!("plugin/skills/{}/{path}", unit.name),
                text.clone().into_bytes(),
            );
        }
        manifest_skills.push(json!({
            "name": unit.name,
            "source": unit.entry,
            "files": files.len(),
            "digest": unit_digest(files),
        }));
    }
    let plugin = json!({
        "name": cfg.plugin_name,
        "version": version,
        "description": cfg.plugin_description,
        "skills": "./skills/",
    });
    let manifest = json!({
        "schemaVersion": 1,
        "kind": MANIFEST_KIND,
        "host": host,
        "layouts": { "skills": "skills/", "plugin": "plugin/" },
        "skills": manifest_skills,
    });
    for (path, value) in [
        ("plugin/.cursor-plugin/plugin.json", &plugin),
        ("manifest.json", &manifest),
    ] {
        let rendered =
            serde_json::to_string_pretty(value).map_err(|e| vec![format!("{path}: {e}")])?;
        out.insert(path.to_string(), format!("{rendered}\n").into_bytes());
    }
    Ok((out, warnings))
}

fn print_errors(command: &str, errors: &[String]) {
    for e in errors {
        eprintln!("{command}: {e}");
    }
    eprintln!("\n{command} failed: {} problem(s)", errors.len());
}

fn export_root_is_safe(out: &Path) -> bool {
    if !out.exists() {
        return true;
    }
    let manifest = out.join("manifest.json");
    if let Ok(doc) = read_json(&manifest) {
        return doc.get("kind").and_then(Value::as_str) == Some(MANIFEST_KIND);
    }
    match std::fs::read_dir(out) {
        Ok(mut entries) => entries.next().is_none(),
        Err(_) => false,
    }
}

pub fn run_export(
    root: &Path,
    host: &str,
    out: Option<&Path>,
    skills: &[String],
    include_pending: bool,
) -> bool {
    let (tree, warnings) = match build_export(root, host, skills, include_pending) {
        Ok(built) => built,
        Err(errors) => {
            print_errors("export-skills", &errors);
            return false;
        }
    };
    let out_dir = match out {
        Some(p) => p.to_path_buf(),
        None => match load_config(root, host) {
            Ok(cfg) => root.join(cfg.default_out),
            Err(e) => {
                eprintln!("export-skills: {e}");
                return false;
            }
        },
    };
    if !export_root_is_safe(&out_dir) {
        eprintln!(
            "export-skills: {} exists and is not a previous export; refusing to clear it",
            out_dir.display()
        );
        return false;
    }
    if out_dir.exists() {
        match rightkit_fs::remove_tree(&out_dir, &rightkit_fs::RemoveOptions::new()) {
            Ok(report) if report.retained == 0 => {}
            Ok(report) => {
                eprintln!(
                    "export-skills: cannot clear {}: {} entries retained",
                    out_dir.display(),
                    report.retained
                );
                return false;
            }
            Err(e) => {
                eprintln!("export-skills: cannot clear {}: {e}", out_dir.display());
                return false;
            }
        }
    }
    for (rel, bytes) in &tree {
        let target = out_dir.join(rel);
        if let Some(parent) = target.parent() {
            if let Err(e) = std::fs::create_dir_all(parent) {
                eprintln!("export-skills: {}: {e}", parent.display());
                return false;
            }
        }
        if let Err(e) = std::fs::write(&target, bytes) {
            eprintln!("export-skills: {}: {e}", target.display());
            return false;
        }
    }
    for w in &warnings {
        eprintln!("export-skills: warning: {w}");
    }
    println!(
        "export-skills: wrote {} files for host `{host}` to {}",
        tree.len(),
        out_dir.display()
    );
    true
}

pub fn run_check(
    root: &Path,
    host: &str,
    out: Option<&Path>,
    skills: &[String],
    include_pending: bool,
) -> bool {
    let (expected, _) = match build_export(root, host, skills, include_pending) {
        Ok(built) => built,
        Err(errors) => {
            print_errors("check-export", &errors);
            return false;
        }
    };
    let out_dir = match out {
        Some(p) => p.to_path_buf(),
        None => match load_config(root, host) {
            Ok(cfg) => root.join(cfg.default_out),
            Err(e) => {
                eprintln!("check-export: {e}");
                return false;
            }
        },
    };
    if !out_dir.is_dir() {
        eprintln!(
            "check-export: {} is missing. Run: legion-dev export-skills --host {host}",
            out_dir.display()
        );
        return false;
    }
    let mut actual: BTreeMap<String, Vec<u8>> = BTreeMap::new();
    if let Err(e) = read_tree(&out_dir, "", &mut actual) {
        eprintln!("check-export: {e}");
        return false;
    }
    let mut problems = Vec::new();
    for (path, bytes) in &expected {
        match actual.get(path) {
            None => problems.push(format!("{path}: missing from the export (stale)")),
            Some(found) if found != bytes => problems.push(format!(
                "{path}: differs from the generated copy (edited or stale)"
            )),
            Some(_) => {}
        }
    }
    for path in actual.keys() {
        if !expected.contains_key(path) {
            problems.push(format!("{path}: not part of the generated export"));
        }
    }
    if problems.is_empty() {
        println!(
            "check-export: {} files match the skill sources for host `{host}`",
            expected.len()
        );
        return true;
    }
    print_errors("check-export", &problems);
    eprintln!("Run: legion-dev export-skills --host {host}");
    false
}
