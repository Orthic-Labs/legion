// Lint-waiver check. `allow_attributes = "deny"` in engine/Cargo.toml rejects
// `#[allow(...)]` at compile time, but not the other ways to waive a lint:
// `#[expect(...)]`, crate-level and `cfg_attr`-wrapped waivers, a `[lints]`
// level of "allow", and rustflags that disable lints. This scan closes those
// holes over git-tracked files under `engine/`. Rust attributes are matched on
// code only: string literals, char literals and comments are masked first.
//
// The one exemption is an owner crate. `rightkit-lint.json` at the repository
// root lists each owner crate and the lints it owns; a manifest of a listed crate
// may set exactly those lints to "allow" in its own `[lints]` table, as a plain
// `name = "allow"` entry. Nothing else is exempt: not another lint in an owner
// crate, not an undeclared crate, not `workspace.lints`, and never an attribute.

use super::{read_json, read_text_checked, tracked_files};
use regex::Regex;
use std::collections::{BTreeMap, BTreeSet};
use std::path::Path;

const SCOPE_PREFIX: &str = "engine/";
const FIXTURE_MARK: &str = "/tests/fixtures/";
const WAIVER_REASON: &str = "lint waiver attribute (allow/expect) is not permitted";
const CFG_ATTR_REASON: &str = "cfg_attr applies a lint waiver (allow/expect) and is not permitted";
const LINT_LEVEL_REASON: &str = "lint level set to allow";
const OWNERS_FILE: &str = "rightkit-lint.json";
const FLAG_REASON: &str =
    "rustflags disable lints (-A, --allow or --cap-lints) and are not permitted";

pub struct Issue {
    pub path: String,
    pub line: Option<usize>,
    pub reason: String,
}

pub struct Report {
    pub status: &'static str,
    pub files_scanned: usize,
    pub issues: Vec<Issue>,
}

/// Owner crate directory (repository-relative, no trailing slash) to the lints it
/// owns, from the `owners` object of `rightkit-lint.json`.
type Owners = BTreeMap<String, BTreeSet<String>>;

/// Reads the owners. A missing, unreadable or malformed file, or an entry that is
/// not a list of lint names, grants no exemption.
fn load_owners(root: &Path) -> Owners {
    let Ok(document) = read_json(&root.join(OWNERS_FILE)) else {
        return Owners::new();
    };
    let Some(owners) = document.get("owners").and_then(|value| value.as_object()) else {
        return Owners::new();
    };
    owners
        .iter()
        .filter_map(|(dir, lints)| {
            let lints = lints.as_array()?;
            let names: BTreeSet<String> = lints
                .iter()
                .filter_map(|lint| lint.as_str().map(str::to_string))
                .collect();
            Some((dir.trim_end_matches('/').to_string(), names))
        })
        .collect()
}

/// The lints a manifest path may set to "allow": those its crate owns.
fn owned_lints<'a>(manifest_path: &str, owners: &'a Owners) -> Option<&'a BTreeSet<String>> {
    let dir = manifest_path.strip_suffix("/Cargo.toml")?;
    owners.get(dir)
}

#[derive(Clone, Copy)]
enum Kind {
    Rust,
    Manifest,
    Config,
}

struct Patterns {
    waiver: Regex,
    cfg_attr: Regex,
    nested_waiver: Regex,
    table: Regex,
    key_value: Regex,
    inline_allow: Regex,
    rustflags_key: Regex,
    quoted: Regex,
}

impl Patterns {
    fn new() -> Result<Self, String> {
        Ok(Self {
            waiver: compile(r"#!?\[\s*(?:allow|expect)\s*\(")?,
            cfg_attr: compile(r"#!?\[\s*cfg_attr\s*\(")?,
            nested_waiver: compile(r"\b(?:allow|expect)\s*\(")?,
            table: compile(r"^\s*\[\[?\s*([^\[\]]+?)\s*\]\]?\s*$")?,
            key_value: compile(r"^\s*([A-Za-z0-9_.\-]+)\s*=\s*(.*?)\s*$")?,
            inline_allow: compile(r#"=\s*["']allow["']"#)?,
            rustflags_key: compile(r"^\s*rustflags\s*=")?,
            quoted: compile(r#""([^"\n]*)"|'([^'\n]*)'"#)?,
        })
    }
}

fn compile(pattern: &str) -> Result<Regex, String> {
    Regex::new(pattern).map_err(|e| format!("invalid waiver pattern {pattern}: {e}"))
}

pub fn check_waivers(root: &Path) -> Result<Report, String> {
    let patterns = Patterns::new()?;
    let owners = load_owners(root);
    let mut issues = Vec::new();
    let mut files_scanned = 0usize;
    for path in tracked_files(root)? {
        if !in_scope(&path) {
            continue;
        }
        let Some(kind) = kind_of(&path) else {
            continue;
        };
        files_scanned += 1;
        match read_text_checked(&root.join(&path)) {
            Ok(Some(text)) => issues.extend(scan(&path, kind, &text, &patterns, &owners)),
            Ok(None) => {}
            Err(e) => issues.push(mk(&path, None, e)),
        }
    }
    let status = if issues.is_empty() { "pass" } else { "fail" };
    Ok(Report {
        status,
        files_scanned,
        issues,
    })
}

fn in_scope(path: &str) -> bool {
    path.starts_with(SCOPE_PREFIX) && !path.contains(FIXTURE_MARK)
}

fn kind_of(path: &str) -> Option<Kind> {
    if path.ends_with(".rs") {
        Some(Kind::Rust)
    } else if path.rsplit('/').next() == Some("Cargo.toml") {
        Some(Kind::Manifest)
    } else if path.ends_with("/.cargo/config.toml") || path.ends_with("/.cargo/config") {
        Some(Kind::Config)
    } else {
        None
    }
}

fn scan(path: &str, kind: Kind, text: &str, patterns: &Patterns, owners: &Owners) -> Vec<Issue> {
    match kind {
        Kind::Rust => rust_issues(path, &mask_rust(text), patterns),
        Kind::Manifest => manifest_issues(
            path,
            &mask_toml_comments(text),
            patterns,
            owned_lints(path, owners),
        ),
        Kind::Config => config_issues(path, &mask_toml_comments(text), patterns),
    }
}

fn mk(path: &str, line: Option<usize>, reason: impl Into<String>) -> Issue {
    Issue {
        path: path.to_string(),
        line,
        reason: reason.into(),
    }
}

fn line_of(text: &str, offset: usize) -> usize {
    text[..offset].matches('\n').count() + 1
}

fn at(chars: &[char], index: usize) -> Option<char> {
    chars.get(index).copied()
}

fn is_ident(c: char) -> bool {
    c.is_alphanumeric() || c == '_'
}

fn blank(out: &mut [char], from: usize, to: usize) {
    for slot in &mut out[from..to] {
        if *slot != '\n' {
            *slot = ' ';
        }
    }
}

fn block_comment_end(chars: &[char], start: usize) -> usize {
    let n = chars.len();
    let mut depth = 0usize;
    let mut k = start;
    while k < n {
        if chars[k] == '/' && at(chars, k + 1) == Some('*') {
            depth += 1;
            k += 2;
        } else if chars[k] == '*' && at(chars, k + 1) == Some('/') {
            depth -= 1;
            k += 2;
            if depth == 0 {
                return k;
            }
        } else {
            k += 1;
        }
    }
    n
}

fn quote_close(chars: &[char], open: usize) -> usize {
    let n = chars.len();
    let mut k = open + 1;
    while k < n {
        match chars[k] {
            '\\' => k += 2,
            '"' => return k,
            _ => k += 1,
        }
    }
    n
}

fn raw_string_open(chars: &[char], start: usize) -> Option<(usize, usize)> {
    let r = match at(chars, start) {
        Some('b' | 'c') => start + 1,
        _ => start,
    };
    if at(chars, r) != Some('r') {
        return None;
    }
    if start > 0 && is_ident(chars[start - 1]) {
        return None;
    }
    let mut k = r + 1;
    while at(chars, k) == Some('#') {
        k += 1;
    }
    if at(chars, k) != Some('"') {
        return None;
    }
    Some((k, k - r - 1))
}

fn raw_string_close(chars: &[char], quote: usize, hashes: usize) -> usize {
    let n = chars.len();
    let mut k = quote + 1;
    while k < n {
        if chars[k] == '"' && (1..=hashes).all(|h| at(chars, k + h) == Some('#')) {
            return k;
        }
        k += 1;
    }
    n
}

fn char_literal_close(chars: &[char], open: usize) -> Option<usize> {
    let n = chars.len();
    match at(chars, open + 1)? {
        '\\' => {
            let mut k = open + 3;
            while k < n && chars[k] != '\'' && chars[k] != '\n' {
                k += 1;
            }
            (k < n && chars[k] == '\'').then_some(k)
        }
        '\n' => None,
        _ => (at(chars, open + 2) == Some('\'')).then_some(open + 2),
    }
}

/// Blanks comments, string contents and char literal contents in Rust source,
/// keeping every newline so line numbers stay exact.
fn mask_rust(text: &str) -> String {
    let chars: Vec<char> = text.chars().collect();
    let n = chars.len();
    let mut out = chars.clone();
    let mut i = 0;
    while i < n {
        let c = chars[i];
        if c == '/' && at(&chars, i + 1) == Some('/') {
            let end = chars[i..]
                .iter()
                .position(|&ch| ch == '\n')
                .map_or(n, |p| i + p);
            blank(&mut out, i, end);
            i = end;
        } else if c == '/' && at(&chars, i + 1) == Some('*') {
            let end = block_comment_end(&chars, i);
            blank(&mut out, i, end);
            i = end;
        } else if let Some((quote, hashes)) = raw_string_open(&chars, i) {
            let close = raw_string_close(&chars, quote, hashes);
            blank(&mut out, quote + 1, close);
            i = (close + 1 + hashes).min(n);
        } else if c == '"' {
            let close = quote_close(&chars, i);
            blank(&mut out, i + 1, close);
            i = (close + 1).min(n);
        } else if c == '\'' {
            match char_literal_close(&chars, i) {
                Some(close) => {
                    blank(&mut out, i + 1, close);
                    i = close + 1;
                }
                None => i += 1,
            }
        } else {
            i += 1;
        }
    }
    out.into_iter().collect()
}

fn toml_string_end(chars: &[char], start: usize) -> usize {
    let n = chars.len();
    let quote = chars[start];
    if at(chars, start + 1) == Some(quote) && at(chars, start + 2) == Some(quote) {
        let mut k = start + 3;
        while k < n {
            if quote == '"' && chars[k] == '\\' {
                k += 2;
            } else if (0..3).all(|d| at(chars, k + d) == Some(quote)) {
                return k + 3;
            } else {
                k += 1;
            }
        }
        return n;
    }
    let mut k = start + 1;
    while k < n && chars[k] != '\n' {
        if quote == '"' && chars[k] == '\\' {
            k += 2;
        } else if chars[k] == quote {
            return k + 1;
        } else {
            k += 1;
        }
    }
    k.min(n)
}

/// Blanks TOML comments, keeping string values and every newline.
fn mask_toml_comments(text: &str) -> String {
    let chars: Vec<char> = text.chars().collect();
    let n = chars.len();
    let mut out = chars.clone();
    let mut i = 0;
    while i < n {
        match chars[i] {
            '#' => {
                let end = chars[i..]
                    .iter()
                    .position(|&ch| ch == '\n')
                    .map_or(n, |p| i + p);
                blank(&mut out, i, end);
                i = end;
            }
            '"' | '\'' => i = toml_string_end(&chars, i),
            _ => i += 1,
        }
    }
    out.into_iter().collect()
}

fn rust_issues(path: &str, masked: &str, patterns: &Patterns) -> Vec<Issue> {
    let mut issues = Vec::new();
    for m in patterns.waiver.find_iter(masked) {
        issues.push(mk(path, Some(line_of(masked, m.start())), WAIVER_REASON));
    }
    for m in patterns.cfg_attr.find_iter(masked) {
        if cfg_attr_waives(masked, m.end(), &patterns.nested_waiver) {
            issues.push(mk(path, Some(line_of(masked, m.start())), CFG_ATTR_REASON));
        }
    }
    issues
}

/// `args_start` sits just after the `cfg_attr(` opener; the arguments run to
/// its balanced closing parenthesis.
fn cfg_attr_waives(masked: &str, args_start: usize, nested: &Regex) -> bool {
    let bytes = masked.as_bytes();
    let mut depth = 1usize;
    let mut k = args_start;
    while k < bytes.len() && depth > 0 {
        match bytes[k] {
            b'(' => depth += 1,
            b')' => depth -= 1,
            _ => {}
        }
        k += 1;
    }
    let end = if depth == 0 { k - 1 } else { bytes.len() };
    nested.is_match(&masked[args_start..end])
}

fn manifest_issues(
    path: &str,
    masked: &str,
    patterns: &Patterns,
    owned: Option<&BTreeSet<String>>,
) -> Vec<Issue> {
    let mut issues = lint_level_issues(path, masked, patterns, owned);
    issues.extend(rustflags_issues(path, masked, patterns));
    issues
}

fn lint_level_issues(
    path: &str,
    masked: &str,
    patterns: &Patterns,
    owned: Option<&BTreeSet<String>>,
) -> Vec<Issue> {
    let mut issues = Vec::new();
    let mut table = String::new();
    for (index, line) in masked.lines().enumerate() {
        if let Some(caps) = patterns.table.captures(line) {
            table = caps[1].to_string();
            continue;
        }
        let Some(caps) = patterns.key_value.captures(line) else {
            continue;
        };
        let key_path = if table.is_empty() {
            caps[1].to_string()
        } else {
            format!("{table}.{}", &caps[1])
        };
        if is_lints_path(&key_path)
            && value_allows(&caps[2], patterns)
            && !owner_allows(&key_path, &caps[2], owned)
        {
            issues.push(mk(
                path,
                Some(index + 1),
                format!("{LINT_LEVEL_REASON} at {key_path}"),
            ));
        }
    }
    issues
}

/// An owner crate may set one of its declared lints to a plain "allow" in its own
/// `[lints.<tool>]` table. An inline table, a `lints.<tool>.<lint>` sub-table, the
/// `workspace.lints` tables and any other lint stay refused.
fn owner_allows(key_path: &str, value: &str, owned: Option<&BTreeSet<String>>) -> bool {
    let Some(owned) = owned else {
        return false;
    };
    let mut parts = key_path.split('.');
    let (Some("lints"), Some(_tool), Some(lint), None) =
        (parts.next(), parts.next(), parts.next(), parts.next())
    else {
        return false;
    };
    !value.trim().starts_with('{') && owned.contains(lint)
}

fn is_lints_path(key_path: &str) -> bool {
    key_path == "lints"
        || key_path.starts_with("lints.")
        || key_path == "workspace.lints"
        || key_path.starts_with("workspace.lints.")
}

fn value_allows(value: &str, patterns: &Patterns) -> bool {
    let value = value.trim();
    if value.starts_with('{') {
        patterns.inline_allow.is_match(value)
    } else {
        value.trim_matches(|c: char| c == '"' || c == '\'') == "allow"
    }
}

fn rustflags_issues(path: &str, masked: &str, patterns: &Patterns) -> Vec<Issue> {
    let mut issues = Vec::new();
    let mut in_array = false;
    for (index, line) in masked.lines().enumerate() {
        if !in_array {
            let Some(m) = patterns.rustflags_key.find(line) else {
                continue;
            };
            in_array = line[m.end()..].trim_start().starts_with('[');
        }
        if flags_on_line(line, patterns) {
            issues.push(mk(path, Some(index + 1), FLAG_REASON));
        }
        if in_array && patterns.quoted.replace_all(line, "").contains(']') {
            in_array = false;
        }
    }
    issues
}

fn config_issues(path: &str, masked: &str, patterns: &Patterns) -> Vec<Issue> {
    masked
        .lines()
        .enumerate()
        .filter(|(_, line)| flags_on_line(line, patterns))
        .map(|(index, _)| mk(path, Some(index + 1), FLAG_REASON))
        .collect()
}

fn flags_on_line(line: &str, patterns: &Patterns) -> bool {
    patterns.quoted.captures_iter(line).any(|caps| {
        caps.get(1)
            .or(caps.get(2))
            .is_some_and(|m| has_allow_flag(m.as_str()))
    })
}

fn has_allow_flag(content: &str) -> bool {
    content.split_whitespace().any(is_allow_flag_token)
}

fn is_allow_flag_token(token: &str) -> bool {
    token.starts_with("-A")
        || token == "--allow"
        || token.starts_with("--allow=")
        || token == "--cap-lints"
        || token.starts_with("--cap-lints=")
}

pub fn run(root: &Path, json: bool) -> bool {
    let report = match check_waivers(root) {
        Ok(r) => r,
        Err(e) => {
            eprintln!("check-waivers: {e}");
            return false;
        }
    };
    if json {
        let issues: Vec<_> = report
            .issues
            .iter()
            .map(|i| {
                serde_json::json!({
                    "path": i.path,
                    "line": i.line,
                    "reason": i.reason,
                })
            })
            .collect();
        let out = serde_json::json!({
            "schemaVersion": 1,
            "kind": "legion-waiver-contract-report",
            "status": report.status,
            "filesScanned": report.files_scanned,
            "issues": issues,
        });
        match serde_json::to_string_pretty(&out) {
            Ok(text) => println!("{text}"),
            Err(e) => {
                eprintln!("check-waivers: cannot render JSON: {e}");
                return false;
            }
        }
    } else if report.status == "pass" {
        println!(
            "check-waivers: PASS ({} file(s) scanned under engine/, 0 issues)",
            report.files_scanned
        );
    } else {
        for issue in &report.issues {
            let line = issue.line.map(|l| format!(":{l}")).unwrap_or_default();
            eprintln!("{}{line}: {}", issue.path, issue.reason);
        }
        eprintln!("check-waivers failed: {} issue(s)", report.issues.len());
    }
    report.status == "pass"
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::fs;
    use std::path::PathBuf;

    fn hits(path: &str, kind: Kind, text: &str) -> Vec<usize> {
        hits_with(path, kind, text, &Owners::new())
    }

    fn hits_with(path: &str, kind: Kind, text: &str, owners: &Owners) -> Vec<usize> {
        let patterns = Patterns::new().unwrap();
        scan(path, kind, text, &patterns, owners)
            .iter()
            .filter_map(|i| i.line)
            .collect()
    }

    fn owners(dir: &str, lints: &[&str]) -> Owners {
        let mut owners = Owners::new();
        owners.insert(
            dir.to_string(),
            lints.iter().map(|lint| (*lint).to_string()).collect(),
        );
        owners
    }

    const OWNER_DIR: &str = "engine/crates/legion-readonly";
    const OWNER_MANIFEST: &str = "engine/crates/legion-readonly/Cargo.toml";
    const OWNER_ALLOW: &str = "[lints.clippy]\npermissions_set_readonly_false = \"allow\"\n";

    fn rust(text: &str) -> Vec<usize> {
        hits("src/lib.rs", Kind::Rust, text)
    }

    #[test]
    fn fires_on_allow_and_expect_attributes() {
        let text = "#[allow(dead_code)]\nfn a() {}\n#![expect(unused)]\n#[ allow ( clippy::x ) ]\n";
        assert_eq!(rust(text), vec![1, 3, 4]);
    }

    #[test]
    fn fires_on_cfg_attr_waivers() {
        let text =
            "#[cfg_attr(test, allow(dead_code))]\n#![cfg_attr(feature = \"x\", expect(unused))]\n";
        assert_eq!(rust(text), vec![1, 2]);
    }

    #[test]
    fn ignores_cfg_attr_without_waiver() {
        assert!(rust("#[cfg_attr(test, derive(Debug))]\n").is_empty());
    }

    #[test]
    fn ignores_string_literals() {
        let text = "const P: &str = \"#[allow(\";\nconst R: &str = r#\"#[expect(x)]\"#;\nconst B: &[u8] = b\"#[allow(x)]\";\n";
        assert!(rust(text).is_empty());
    }

    #[test]
    fn ignores_comments() {
        let text = "// #[allow(x)]\n/// #[allow(x)]\n/* #[allow(x)] */\n/* outer /* nested #[allow(x)] */ still #[allow(x)] */\nfn a() {}\n";
        assert!(rust(text).is_empty());
    }

    #[test]
    fn char_literal_does_not_hide_a_real_attribute() {
        let text = "let q = '\"';\n#[allow(dead_code)]\nfn f<'a>(x: &'a str) -> &'a str { x }\n";
        assert_eq!(rust(text), vec![2]);
    }

    #[test]
    fn fires_on_lint_levels_set_to_allow() {
        let text = "[workspace.lints.rust]\nunsafe_code = \"allow\"\n[lints.clippy]\nall = { level = \"allow\", priority = -1 }\n[workspace.lints.clippy]\nallow_attributes = \"deny\"\n# unsafe_code = \"allow\"\n[lints.rust.unexpected_cfgs]\nlevel = \"allow\"\n";
        assert_eq!(
            hits("engine/Cargo.toml", Kind::Manifest, text),
            vec![2, 4, 9]
        );
    }

    #[test]
    fn passes_lint_levels_that_are_not_allow() {
        let text = "[workspace.lints.clippy]\nallow_attributes = \"deny\"\n[workspace.lints.rust]\nunsafe_code = \"forbid\"\n";
        assert!(hits("engine/Cargo.toml", Kind::Manifest, text).is_empty());
    }

    #[test]
    fn fires_on_manifest_rustflags_that_disable_lints() {
        let text = "[target.'cfg(unix)']\nrustflags = [\"-A\", \"warnings\"]\n[build]\nrustflags = [\n  \"--cap-lints=warn\",\n  \"-Dwarnings\",\n]\n";
        assert_eq!(hits("engine/Cargo.toml", Kind::Manifest, text), vec![2, 5]);
    }

    #[test]
    fn fires_on_config_flags_and_ignores_deny_flags() {
        let text = "[build]\nrustflags = [\"--cap-lints\", \"warn\"]\n[target.x]\nrustflags = [\"-Awarnings\"]\n[alias]\nok = \"check\"\n[host]\nrustflags = [\"-D\", \"warnings\"]\n";
        assert_eq!(
            hits("engine/.cargo/config.toml", Kind::Config, text),
            vec![2, 4]
        );
    }

    #[test]
    fn owner_crate_may_allow_its_declared_lint() {
        let owners = owners(OWNER_DIR, &["permissions_set_readonly_false"]);
        assert!(hits_with(OWNER_MANIFEST, Kind::Manifest, OWNER_ALLOW, &owners).is_empty());
    }

    #[test]
    fn owner_crate_may_not_allow_another_lint() {
        let owners = owners(OWNER_DIR, &["permissions_set_readonly_false"]);
        let text =
            "[lints.clippy]\npermissions_set_readonly_false = \"allow\"\nunwrap_used = \"allow\"\n";
        assert_eq!(
            hits_with(OWNER_MANIFEST, Kind::Manifest, text, &owners),
            vec![3]
        );
    }

    #[test]
    fn undeclared_crate_may_not_allow_an_owned_lint() {
        let owners = owners(OWNER_DIR, &["permissions_set_readonly_false"]);
        assert_eq!(
            hits_with(
                "engine/crates/other/Cargo.toml",
                Kind::Manifest,
                OWNER_ALLOW,
                &owners
            ),
            vec![2]
        );
        assert_eq!(
            hits(
                "engine/crates/legion-readonly/Cargo.toml",
                Kind::Manifest,
                OWNER_ALLOW
            ),
            vec![2]
        );
    }

    #[test]
    fn owner_crate_may_not_allow_through_a_table_or_the_workspace() {
        let owners = owners(OWNER_DIR, &["permissions_set_readonly_false"]);
        let inline = "[lints.clippy]\npermissions_set_readonly_false = { level = \"allow\", priority = 1 }\n";
        assert_eq!(
            hits_with(OWNER_MANIFEST, Kind::Manifest, inline, &owners),
            vec![2]
        );
        let sub_table = "[lints.clippy.permissions_set_readonly_false]\nlevel = \"allow\"\n";
        assert_eq!(
            hits_with(OWNER_MANIFEST, Kind::Manifest, sub_table, &owners),
            vec![2]
        );
        let workspace = "[workspace.lints.clippy]\npermissions_set_readonly_false = \"allow\"\n";
        assert_eq!(
            hits_with(OWNER_MANIFEST, Kind::Manifest, workspace, &owners),
            vec![2]
        );
    }

    #[test]
    fn owner_crate_attributes_stay_refused() {
        let owners = owners(OWNER_DIR, &["permissions_set_readonly_false"]);
        let text =
            "#[allow(clippy::permissions_set_readonly_false)]\nfn a() {}\n#![expect(unused)]\n";
        assert_eq!(
            hits_with(
                "engine/crates/legion-readonly/src/lib.rs",
                Kind::Rust,
                text,
                &owners
            ),
            vec![1, 3]
        );
    }

    #[test]
    fn missing_or_unreadable_owners_file_means_no_exemptions() {
        let root = temp_tree("owners-missing");
        assert!(load_owners(&root).is_empty());
        write(&root, OWNERS_FILE, "{ not json");
        assert!(load_owners(&root).is_empty());
        write(
            &root,
            OWNERS_FILE,
            "{\"owners\": {\"engine/crates/a\": \"expect_used\"}}",
        );
        assert!(load_owners(&root).is_empty());
        write(
            &root,
            OWNERS_FILE,
            "{\"owners\": {\"engine/crates/a\": [\"expect_used\"]}}",
        );
        let loaded = load_owners(&root);
        remove_temp_tree(&root);
        assert_eq!(loaded, owners("engine/crates/a", &["expect_used"]));
    }

    #[test]
    fn tree_with_an_owner_allow_passes_only_when_declared() {
        let root = temp_tree("owner-tree");
        write(
            &root,
            "engine/Cargo.toml",
            "[workspace.lints.clippy]\nallow_attributes = \"deny\"\n",
        );
        write(&root, OWNER_MANIFEST, OWNER_ALLOW);
        let undeclared = check_waivers(&root).unwrap();
        write(
            &root,
            OWNERS_FILE,
            "{\"owners\": {\"engine/crates/legion-readonly\": [\"permissions_set_readonly_false\"]}}",
        );
        let declared = check_waivers(&root).unwrap();
        remove_temp_tree(&root);
        assert_eq!(undeclared.status, "fail");
        assert_eq!(declared.status, "pass");
    }

    fn temp_tree(name: &str) -> PathBuf {
        let dir =
            std::env::temp_dir().join(format!("legion-waivers-{}-{name}", std::process::id()));
        remove_temp_tree(&dir);
        fs::create_dir_all(&dir).unwrap();
        dir
    }

    fn remove_temp_tree(dir: &Path) {
        match rightkit_fs::remove_tree(dir, &rightkit_fs::RemoveOptions::new()) {
            Ok(report) if report.retained == 0 => {}
            Ok(report) => eprintln!(
                "cannot remove {}: {} entries retained",
                dir.display(),
                report.retained
            ),
            Err(error) => eprintln!("cannot remove {}: {error}", dir.display()),
        }
    }

    fn write(root: &Path, rel: &str, text: &str) {
        let target = root.join(rel);
        fs::create_dir_all(target.parent().unwrap()).unwrap();
        fs::write(target, text).unwrap();
    }

    #[test]
    fn clean_tree_passes_and_skips_fixtures_and_outside_paths() {
        let root = temp_tree("clean");
        write(
            &root,
            "engine/Cargo.toml",
            "[workspace.lints.clippy]\nallow_attributes = \"deny\"\n",
        );
        write(
            &root,
            "engine/crates/a/src/lib.rs",
            "pub fn a() -> &'static str { \"#[allow(dead_code)]\" }\n",
        );
        write(
            &root,
            "engine/crates/a/tests/fixtures/bad.rs",
            "#[allow(dead_code)]\n",
        );
        write(&root, "docs/outside.rs", "#[allow(dead_code)]\n");
        let result = check_waivers(&root);
        remove_temp_tree(&root);
        let report = result.unwrap();
        assert_eq!(report.status, "pass");
        assert_eq!(report.files_scanned, 2);
        assert!(report.issues.is_empty());
    }

    #[test]
    fn dirty_tree_reports_the_waiver_with_path_and_line() {
        let root = temp_tree("dirty");
        write(
            &root,
            "engine/Cargo.toml",
            "[workspace.lints.clippy]\nallow_attributes = \"deny\"\n",
        );
        write(
            &root,
            "engine/crates/b/src/lib.rs",
            "fn b() {}\n#![expect(unused)]\n",
        );
        let result = check_waivers(&root);
        remove_temp_tree(&root);
        let report = result.unwrap();
        assert_eq!(report.status, "fail");
        assert_eq!(report.issues.len(), 1);
        assert_eq!(report.issues[0].path, "engine/crates/b/src/lib.rs");
        assert_eq!(report.issues[0].line, Some(2));
    }
}
