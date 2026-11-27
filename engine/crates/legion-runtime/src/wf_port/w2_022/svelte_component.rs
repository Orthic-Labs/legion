//! Port of `skills/designer/engine/scripts/live/svelte-component.mjs`.
//!
//! This chunk ports the pure, testable parsing/rewriting core: mustache
//! expression extraction, prop-contract derivation, `.svelte` file
//! parsing, opening-tag/attribute merging, the accepted-variant CSS
//! sanitizer (a hand-rolled CSS rule parser + selector rewriter), and the
//! static authoring-guidance payload.
//!
//! Packet r31 additionally ports the filesystem/session orchestration layer
//! that sits on top of that pure core: `ensureRuntimeHelper`,
//! `scaffoldSvelteComponentSession`, `scaffoldSvelteComponentInsertSession`,
//! `findSvelteComponentManifest`, `readManifest`, `resolveSourceFile`,
//! `inlineSvelteComponentAccept`, `inlineSvelteComponentInsertAccept`,
//! `removeSvelteComponentSession`, `removeAllSvelteComponentSessions`,
//! `deferredAcceptsPath`, `readDeferredAccepts`, `writeDeferredAccept`, and
//! `applyDeferredSvelteComponentAccepts`. One faithful-but-documented
//! deviation: `deferredAcceptsPath` hashes the resolved cwd with SHA-1
//! (Node `crypto.createHash('sha1')`) to build a per-project temp-dir key;
//! this workspace has no `sha1` crate (only `sha2`, already a dependency
//! here), and the hash is a private cache key never compared against the
//! Node output on disk, so it is computed with SHA-256 truncated to the
//! same 16 hex chars instead. Every other function is a line-for-line
//! behavioural port (same on-disk layout, same JSON shapes, same error
//! strings).

use std::collections::HashSet;
use std::io;
use std::path::{Path, PathBuf};

use serde::{Deserialize, Serialize};
use serde_json::{Map, Value};
use sha2::{Digest, Sha256};

pub const SVELTE_COMPONENT_ROOT: &str = "node_modules/.impeccable-live";

/// One entry of a prop contract: `{ prop, expr, placeholder }` in the JS.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct PropContractEntry {
    pub prop: String,
    pub expr: String,
    pub placeholder: String,
}

/// Port of `extractMustacheExpressions`: ordered, unique `{expr}` mustache
/// expressions found in markup, skipping lines that start with `<!--`
/// after trimming.
pub fn extract_mustache_expressions(text: &str) -> Vec<String> {
    let mut expressions = Vec::new();
    let mut seen = HashSet::new();
    for line in text.split('\n') {
        let trimmed = line.trim();
        if trimmed.starts_with("<!--") {
            continue;
        }
        for expr in mustache_matches(line) {
            let expr = expr.trim().to_string();
            if expr.is_empty() || seen.contains(&expr) {
                continue;
            }
            seen.insert(expr.clone());
            expressions.push(expr);
        }
    }
    expressions
}

/// Finds `{...}` spans with no nested `{`/`}` (matches JS `/\{([^{}]+)\}/g`).
fn mustache_matches(line: &str) -> Vec<&str> {
    let mut out = Vec::new();
    let bytes = line.as_bytes();
    let mut i = 0usize;
    while i < bytes.len() {
        if bytes[i] == b'{' {
            let start = i + 1;
            let mut j = start;
            while j < bytes.len() && bytes[j] != b'{' && bytes[j] != b'}' {
                j += 1;
            }
            if j < bytes.len() && bytes[j] == b'}' {
                out.push(&line[start..j]);
                i = j + 1;
                continue;
            }
        }
        i += 1;
    }
    out
}

/// Port of `buildPropContract`.
pub fn build_prop_contract(expressions: &[String]) -> Vec<PropContractEntry> {
    expressions
        .iter()
        .enumerate()
        .map(|(index, expr)| {
            let prop = derive_prop_name(expr, index);
            PropContractEntry {
                prop,
                expr: expr.clone(),
                placeholder: format!("{{{}}}", expr),
            }
        })
        .collect()
}

/// Port of `derivePropName`: matches trailing `.ident` or `[ident]` (plain
/// identifier only — JS regex is `/(?:\.|\[)(\w+)\s*\]?$/` then validated
/// against `/^[A-Za-z_$][\w$]*$/`).
fn derive_prop_name(expr: &str, index: usize) -> String {
    if let Some(tail) = trailing_dot_or_bracket_ident(expr) {
        if is_valid_ident(&tail) {
            return tail;
        }
    }
    format!("prop{}", index)
}

fn trailing_dot_or_bracket_ident(expr: &str) -> Option<String> {
    // Reproduce `(?:\.|\[)(\w+)\s*\]?$`: find the LAST '.' or '[' such that
    // everything after it is `\w+` optionally followed by whitespace and an
    // optional trailing ']'.
    let chars: Vec<char> = expr.chars().collect();
    let mut end = chars.len();
    // Strip an optional trailing ']'.
    if end > 0 && chars[end - 1] == ']' {
        end -= 1;
    }
    // Strip trailing whitespace before that.
    let mut word_end = end;
    while word_end > 0 && chars[word_end - 1].is_whitespace() {
        word_end -= 1;
    }
    // Walk back over \w characters.
    let mut word_start = word_end;
    while word_start > 0
        && (chars[word_start - 1].is_alphanumeric() || chars[word_start - 1] == '_')
    {
        word_start -= 1;
    }
    if word_start == word_end {
        return None;
    }
    if word_start == 0 {
        return None;
    }
    let sep = chars[word_start - 1];
    if sep != '.' && sep != '[' {
        return None;
    }
    Some(chars[word_start..word_end].iter().collect())
}

fn is_valid_ident(s: &str) -> bool {
    let mut chars = s.chars();
    match chars.next() {
        Some(c) if c.is_ascii_alphabetic() || c == '_' || c == '$' => {}
        _ => return false,
    }
    chars.all(|c| c.is_alphanumeric() || c == '_' || c == '$')
}

/// Port of `substituteExprsWithProps`.
pub fn substitute_exprs_with_props(markup: &str, contract: &[PropContractEntry]) -> String {
    let mut out = markup.to_string();
    for entry in contract {
        out = out.replace(&entry.placeholder, &format!("{{{}}}", entry.prop));
    }
    out
}

/// Port of `substitutePropsWithExprs`.
pub fn substitute_props_with_exprs(markup: &str, contract: &[PropContractEntry]) -> String {
    let mut out = markup.to_string();
    for entry in contract {
        let prop_placeholder = format!("{{{}}}", entry.prop);
        out = out.replace(&prop_placeholder, &format!("{{{}}}", entry.expr));
    }
    out
}

/// Result of `parseSvelteComponentFile`.
#[derive(Debug, Clone, PartialEq, Eq, Default)]
pub struct ParsedSvelteFile {
    pub markup: String,
    pub css_lines: Vec<String>,
    pub style_block: String,
}

/// Port of `parseSvelteComponentFile`.
pub fn parse_svelte_component_file(content: &str) -> ParsedSvelteFile {
    let script_re = script_block_regex();
    let without_script = if let Some(m) = script_re.find(content) {
        &content[m.end()..]
    } else {
        content
    };

    let style_re = style_block_regex();
    let style_match = style_re.find(without_script);
    let (markup, style_block) = match style_match {
        Some(m) => (
            without_script[..m.start()].trim().to_string(),
            m.as_str().to_string(),
        ),
        None => (without_script.trim().to_string(), String::new()),
    };

    let mut css_lines: Vec<String> = if !style_block.is_empty() {
        let inner = strip_style_tags(&style_block);
        inner
            .split('\n')
            .map(|l| l.trim_end().to_string())
            .collect()
    } else {
        Vec::new()
    };
    while css_lines.first().is_some_and(|l| l.trim().is_empty()) {
        css_lines.remove(0);
    }
    while css_lines.last().is_some_and(|l| l.trim().is_empty()) {
        css_lines.pop();
    }

    ParsedSvelteFile {
        markup,
        css_lines,
        style_block,
    }
}

fn script_block_regex() -> regex::Regex {
    // JS: /^([\s\S]*?)<script\b[^>]*>[\s\S]*?<\/script>/i (non-greedy, from start)
    legion_pattern::regex(r"(?is)^.*?<script\b[^>]*>.*?</script>")
}

fn style_block_regex() -> regex::Regex {
    legion_pattern::regex(r"(?is)<style\b[^>]*>.*?</style\s*>")
}

fn strip_style_tags(style_block: &str) -> String {
    let open_re = legion_pattern::regex(r"(?i)^<style\b[^>]*>");
    let close_re = legion_pattern::regex(r"(?i)</style\s*>$");
    let s = open_re.replace(style_block, "");
    close_re.replace(&s, "").into_owned()
}

/// Port of the private `buildPropsScript` helper.
pub fn build_props_script(contract: &[PropContractEntry]) -> String {
    if contract.is_empty() {
        return "<script>\n  /** @type {Record<string, never>} */\n  let {} = $props();\n</script>\n"
            .to_string();
    }
    let names = contract
        .iter()
        .map(|c| c.prop.as_str())
        .collect::<Vec<_>>()
        .join(", ");
    let type_fields = contract
        .iter()
        .map(|c| format!("    {}: string;", c.prop))
        .collect::<Vec<_>>()
        .join("\n");
    format!(
        "<script>\n  /** @type {{{{\n{}\n  }}}} */\n  let {{ {} }} = $props();\n</script>\n",
        type_fields, names
    )
}

/// Port of `buildVariantStub`.
pub fn build_variant_stub(
    variant_num: i64,
    original_with_props: &str,
    contract: &[PropContractEntry],
) -> String {
    let props_comment = if !contract.is_empty() {
        let joined = contract
            .iter()
            .map(|c| format!("{} <- {{{}}}", c.prop, c.expr))
            .collect::<Vec<_>>()
            .join(", ");
        format!("\n<!-- Props: {} -->\n", joined)
    } else {
        String::new()
    };
    format!(
        "{}{}{}\n\n<style>\n  /* Variant {}: add scoped CSS here */\n</style>\n",
        build_props_script(contract),
        props_comment,
        original_with_props.trim(),
        variant_num
    )
}

/// Port of `buildInsertVariantStub`.
pub fn build_insert_variant_stub(variant_num: i64) -> String {
    format!(
        "{}<div class=\"impeccable-insert-preview\">Insert variant {}</div>\n\n<style>\n  .impeccable-insert-preview {{ display: block; }}\n</style>\n",
        build_props_script(&[]),
        variant_num
    )
}

/// Result of `matchOpeningTag`.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct OpeningTag {
    pub raw: String,
    pub prefix: String,
    pub tag: String,
    pub attrs: String,
    pub close: String,
    pub index: usize,
}

/// Port of `matchOpeningTag`.
pub fn match_opening_tag(markup: &str) -> Option<OpeningTag> {
    let re = legion_pattern::regex(r"^(\s*<)([A-Za-z][\w:-]*)([^>]*?)(/?>)");
    let caps = re.captures(markup)?;
    let whole = caps.get(0)?;
    Some(OpeningTag {
        raw: whole.as_str().to_string(),
        prefix: caps.get(1)?.as_str().to_string(),
        tag: caps.get(2)?.as_str().to_string(),
        attrs: caps
            .get(3)
            .map(|m| m.as_str().to_string())
            .unwrap_or_default(),
        close: caps.get(4)?.as_str().to_string(),
        index: whole.start(),
    })
}

/// One parsed attribute segment (mirrors the JS `Map` entries).
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct AttrSegment {
    pub name: String,
    pub raw: String,
    pub start: usize,
    pub end: usize,
}

/// Port of `parseAttrSegments`: ordered map keyed by attribute name (last
/// occurrence wins, matching JS `Map.set` semantics), values keep insertion
/// order of first-seen positions via a parallel `Vec` for iteration.
pub fn parse_attr_segments(attrs: &str) -> Vec<AttrSegment> {
    let re = legion_pattern::regex(
        r#"(?x)
        ([A-Za-z_:][\w:.\-]*)
        (?:\s*=\s*(?:"[^"]*"|'[^']*'|\{[^}]*\}|[^\s"'>=]+))?
        "#,
    );
    let mut out: Vec<AttrSegment> = Vec::new();
    for caps in re.captures_iter(attrs) {
        let (Some(m), Some(name_group)) = (caps.get(0), caps.get(1)) else {
            continue;
        };
        let raw = m.as_str().to_string();
        let name = name_group.as_str().to_string();
        let seg = AttrSegment {
            name: name.clone(),
            raw,
            start: m.start(),
            end: m.end(),
        };
        if let Some(existing) = out.iter_mut().find(|s| s.name == name) {
            *existing = seg;
        } else {
            out.push(seg);
        }
    }
    out
}

fn find_attr<'a>(segs: &'a [AttrSegment], name: &str) -> Option<&'a AttrSegment> {
    segs.iter().find(|s| s.name == name)
}

/// Port of `mergeStaticClassAttr`.
pub fn merge_static_class_attr(
    original_class: &AttrSegment,
    variant_class: &AttrSegment,
) -> Option<String> {
    // JS uses a backreference (`(["'])(.*?)\1`) to require the same quote
    // character on both sides; the `regex` crate has no backreference
    // support, so this expands into an explicit alternation over the two
    // quote characters, which is equivalent.
    let class_value_re = legion_pattern::regex(r#"class\s*=\s*(?:"([^"]*)"|'([^']*)')"#);
    let original_value = class_value_re.captures(&original_class.raw)?;
    let variant_value = class_value_re.captures(&variant_class.raw)?;
    let (quote, variant_text) = match (variant_value.get(1), variant_value.get(2)) {
        (Some(m), _) => ("\"", m.as_str()),
        (_, Some(m)) => ("'", m.as_str()),
        _ => return None,
    };
    let original_text = original_value
        .get(1)
        .or_else(|| original_value.get(2))?
        .as_str();
    let mut seen = HashSet::new();
    let mut classes = Vec::new();
    for cls in variant_text
        .split_whitespace()
        .chain(original_text.split_whitespace())
    {
        if !cls.is_empty() && seen.insert(cls) {
            classes.push(cls);
        }
    }
    Some(format!("class={}{}{}", quote, classes.join(" "), quote))
}

/// Port of `mergeOriginalTopLevelAttrs`.
pub fn merge_original_top_level_attrs(markup: &str, original_markup: &str) -> String {
    let variant_open = match match_opening_tag(markup) {
        Some(v) => v,
        None => return markup.to_string(),
    };
    let original_open = match match_opening_tag(original_markup) {
        Some(v) => v,
        None => return markup.to_string(),
    };
    if variant_open.tag.to_lowercase() != original_open.tag.to_lowercase() {
        return markup.to_string();
    }

    let variant_attrs_segs = parse_attr_segments(&variant_open.attrs);
    let original_attrs_segs = parse_attr_segments(&original_open.attrs);

    let mut additions: Vec<String> = Vec::new();
    let mut attrs = variant_open.attrs.clone();

    let original_class = find_attr(&original_attrs_segs, "class");
    let variant_class = find_attr(&variant_attrs_segs, "class");
    let attrs_changed;
    if let (Some(oc), Some(vc)) = (original_class, variant_class) {
        if let Some(merged) = merge_static_class_attr(oc, vc) {
            attrs = format!("{}{}{}", &attrs[..vc.start], merged, &attrs[vc.end..]);
        }
        attrs_changed = attrs != variant_open.attrs;
    } else {
        attrs_changed = false;
        if let Some(oc) = original_class {
            if variant_class.is_none() {
                additions.push(oc.raw.clone());
            }
        }
    }

    for seg in &original_attrs_segs {
        if seg.name == "class" {
            continue;
        }
        if find_attr(&variant_attrs_segs, &seg.name).is_none() {
            additions.push(seg.raw.clone());
        }
    }

    if additions.is_empty() && !attrs_changed {
        return markup.to_string();
    }

    let addition_str: String = additions.iter().map(|a| format!(" {}", a.trim())).collect();
    let next_open = format!(
        "{}{}{}{}{}",
        variant_open.prefix, variant_open.tag, attrs, addition_str, variant_open.close
    );
    format!(
        "{}{}{}",
        &markup[..variant_open.index],
        next_open,
        &markup[variant_open.index + variant_open.raw.len()..]
    )
}

/// Port of `svelteMarkupHasVisibleContent`.
pub fn svelte_markup_has_visible_content(markup: &str) -> bool {
    let script_re = legion_pattern::regex(r"(?is)<script[\s\S]*?</script>");
    let style_re = legion_pattern::regex(r"(?is)<style[\s\S]*?</style>");
    let comment_re = legion_pattern::regex(r"(?s)<!--[\s\S]*?-->");
    let tag_re = legion_pattern::regex(r"<[^>]+>");
    let ws_re = legion_pattern::regex(r"\s+");

    let mut text = script_re.replace_all(markup, "").into_owned();
    text = style_re.replace_all(&text, "").into_owned();
    text = comment_re.replace_all(&text, "").into_owned();
    text = tag_re.replace_all(&text, " ").into_owned();
    text = ws_re.replace_all(&text, " ").trim().to_string();
    if !text.is_empty() {
        return true;
    }
    let media_re = legion_pattern::regex(
        r"(?i)<(img|svg|canvas|video|audio|picture|input|button|select|textarea)\b",
    );
    media_re.is_match(markup)
}

// ---------------------------------------------------------------------
// CSS rule parsing / sanitization (accepted-variant CSS)
// ---------------------------------------------------------------------

/// One parsed `{ prelude { body } }` CSS rule (mirrors JS `{prelude, body}`).
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct CssRule {
    pub prelude: String,
    pub body: String,
}

/// Port of `parseCssRules`: a hand-rolled brace-depth CSS rule splitter
/// that respects quoted strings and `/* comments */`.
pub fn parse_css_rules(css: &str) -> Vec<CssRule> {
    let chars: Vec<char> = css.chars().collect();
    let n = chars.len();
    let mut rules = Vec::new();
    let mut i = 0usize;
    while i < n {
        while i < n && chars[i].is_whitespace() {
            i += 1;
        }
        let prelude_start = i;
        while i < n && chars[i] != '{' {
            i += 1;
        }
        if i >= n {
            break;
        }
        let prelude: String = chars[prelude_start..i]
            .iter()
            .collect::<String>()
            .trim()
            .to_string();
        i += 1;
        let body_start = i;
        let mut depth = 1i32;
        let mut quote: Option<char> = None;
        let mut comment = false;
        while i < n && depth > 0 {
            let ch = chars[i];
            let next = if i + 1 < n { Some(chars[i + 1]) } else { None };
            if comment {
                if ch == '*' && next == Some('/') {
                    comment = false;
                    i += 2;
                    continue;
                }
                i += 1;
                continue;
            }
            if let Some(q) = quote {
                if ch == '\\' {
                    i += 2;
                    continue;
                }
                if ch == q {
                    quote = None;
                }
                i += 1;
                continue;
            }
            if ch == '/' && next == Some('*') {
                comment = true;
                i += 2;
                continue;
            }
            if ch == '"' || ch == '\'' {
                quote = Some(ch);
                i += 1;
                continue;
            }
            if ch == '{' {
                depth += 1;
            } else if ch == '}' {
                depth -= 1;
            }
            i += 1;
        }
        let body_end = std::cmp::max(body_start, i.saturating_sub(1));
        let body: String = chars[body_start..body_end].iter().collect();
        if !prelude.is_empty() {
            rules.push(CssRule { prelude, body });
        }
    }
    rules
}

fn escape_regexp(value: &str) -> String {
    let mut out = String::with_capacity(value.len());
    for c in value.chars() {
        if ".*+?^${}()|[]\\".contains(c) {
            out.push('\\');
        }
        out.push(c);
    }
    out
}

/// The two literal spellings of the exact variant attribute selector. JS
/// uses a backreference (`(["'])N\1`) to require the same quote character on
/// both sides; the two literals below are the equivalent.
fn variant_selector_literals(variant_num: i64) -> (String, String) {
    (
        format!(r#"[data-impeccable-variant="{variant_num}"]"#),
        format!("[data-impeccable-variant='{variant_num}']"),
    )
}

fn selector_has_variant(selector: &str, variant_num: i64) -> bool {
    let (dq, sq) = variant_selector_literals(variant_num);
    selector.contains(&dq) || selector.contains(&sq)
}

/// Removes every exact variant attribute selector in one left-to-right
/// pass, so text joined by a removal is never re-scanned.
fn strip_exact_variant_selector(selector: &str, variant_num: i64) -> String {
    let (dq, sq) = variant_selector_literals(variant_num);
    let mut out = String::with_capacity(selector.len());
    let mut rest = selector;
    loop {
        let next = [(rest.find(&dq), dq.len()), (rest.find(&sq), sq.len())]
            .into_iter()
            .filter_map(|(at, len)| at.map(|at| (at, len)))
            .min_by_key(|(at, _)| *at);
        let Some((at, len)) = next else {
            out.push_str(rest);
            return out;
        };
        out.push_str(&rest[..at]);
        rest = &rest[at + len..];
    }
}

/// Port of `splitSelectorList`.
pub fn split_selector_list(prelude: &str) -> Vec<String> {
    let chars: Vec<char> = prelude.chars().collect();
    let mut selectors = Vec::new();
    let mut start = 0usize;
    let mut bracket = 0i32;
    let mut paren = 0i32;
    let mut quote: Option<char> = None;
    let mut i = 0usize;
    while i < chars.len() {
        let ch = chars[i];
        if let Some(q) = quote {
            if ch == '\\' {
                i += 1;
            } else if ch == q {
                quote = None;
            }
            i += 1;
            continue;
        }
        match ch {
            '"' | '\'' => quote = Some(ch),
            '[' => bracket += 1,
            ']' => bracket = (bracket - 1).max(0),
            '(' => paren += 1,
            ')' => paren = (paren - 1).max(0),
            ',' if bracket == 0 && paren == 0 => {
                selectors.push(chars[start..i].iter().collect::<String>());
                start = i + 1;
            }
            _ => {}
        }
        i += 1;
    }
    selectors.push(chars[start..].iter().collect::<String>());
    selectors
}

/// Result of `rewriteParamSelectors`.
struct ParamRewrite {
    keep: bool,
    selector: String,
}

/// Port of `rewriteParamSelectors`. `param_values` maps param key -> raw
/// JSON-ish string value (JS receives arbitrary JSON values coerced with
/// `String(actual)`); callers pass the already-stringified value plus a
/// `false_like` flag for the falsy-check branch.
fn rewrite_param_selectors(
    selector: &str,
    param_values: Option<&std::collections::HashMap<String, ParamValue>>,
) -> ParamRewrite {
    // JS uses a backreference (`=(["'])(.*?)\2`) to require the same quote
    // character on both sides; the `regex` crate has no backreference
    // support, so this expands into an explicit alternation over the two
    // quote characters (mirrors the analogous fix in w2_018's `get_attr`).
    let re = legion_pattern::regex(r#"\[data-p-([A-Za-z0-9_-]+)(?:="(.*?)"|='(.*?)')?\]"#);
    let mut keep = true;
    let result = {
        let mut out = String::new();
        let mut last = 0usize;
        for caps in re.captures_iter(selector) {
            let (Some(m), Some(key)) = (caps.get(0), caps.get(1)) else {
                continue;
            };
            out.push_str(&selector[last..m.start()]);
            last = m.end();
            let key = key.as_str();
            let expected = caps.get(2).or_else(|| caps.get(3)).map(|c| c.as_str());
            match param_values.and_then(|pv| pv.get(key)) {
                None => {
                    // attribute not in paramValues -> drop it (replacement is "")
                }
                Some(actual) => {
                    if let Some(expected) = expected {
                        if actual.as_display() != expected {
                            keep = false;
                        }
                    } else if actual.is_falsy() {
                        keep = false;
                    }
                }
            }
        }
        out.push_str(&selector[last..]);
        out
    };
    ParamRewrite {
        keep,
        selector: result,
    }
}

/// A param value as passed to CSS rewriting: mirrors JS's loose typing
/// (`false`, `null`/`undefined`, the strings `"false"`/`"off"`/`"0"` are
/// all falsy per `bakeParamValuesInCss`/selector-rewrite semantics).
#[derive(Debug, Clone, PartialEq)]
pub enum ParamValue {
    Bool(bool),
    Null,
    Str(String),
    Num(f64),
}

impl ParamValue {
    fn as_display(&self) -> String {
        match self {
            ParamValue::Bool(b) => b.to_string(),
            ParamValue::Null => "null".to_string(),
            ParamValue::Str(s) => s.clone(),
            ParamValue::Num(n) => {
                if n.fract() == 0.0 {
                    format!("{}", *n as i64)
                } else {
                    n.to_string()
                }
            }
        }
    }

    fn is_falsy(&self) -> bool {
        match self {
            ParamValue::Bool(b) => !*b,
            ParamValue::Null => true,
            ParamValue::Str(s) => s == "false" || s == "off" || s == "0",
            ParamValue::Num(_) => false,
        }
    }
}

/// Port of `rewriteAcceptedSvelteSelectorPart`.
fn rewrite_accepted_svelte_selector_part(
    selector: &str,
    variant_num: i64,
    param_values: Option<&std::collections::HashMap<String, ParamValue>>,
    root_tag: &str,
    from_scope: bool,
) -> String {
    let mut out = selector.trim().to_string();
    let has_variant = legion_pattern::regex(r"data-impeccable-variant").is_match(&out);
    if has_variant && !selector_has_variant(&out, variant_num) {
        return String::new();
    }
    if has_variant {
        out = strip_exact_variant_selector(&out, variant_num);
        let attr_re = legion_pattern::regex(r#"\[data-impeccable-variant=(?:"[^"]*"|'[^']*')\]"#);
        out = attr_re.replace_all(&out, "").into_owned();
    }

    let param_result = rewrite_param_selectors(&out, param_values);
    if !param_result.keep {
        return String::new();
    }
    out = param_result.selector;

    let scope_child_re = legion_pattern::regex(r":scope(?:\[[^\]]+\])?\s*>\s*");
    out = scope_child_re.replace_all(&out, "").into_owned();
    let scope_re = legion_pattern::regex(r":scope(?:\[[^\]]+\])?");
    out = scope_re.replace_all(&out, root_tag).into_owned();
    let ws_re = legion_pattern::regex(r"\s+");
    out = ws_re.replace_all(&out, " ").trim().to_string();

    let combinator_re = legion_pattern::regex(r"^[>+~]\s*");
    out = combinator_re.replace(&out, "").trim().to_string();

    if out.is_empty() && (has_variant || from_scope) {
        return if !root_tag.is_empty() {
            root_tag.to_string()
        } else {
            ":global(*)".to_string()
        };
    }
    out
}

/// Port of `rewriteAcceptedSvelteSelector`.
fn rewrite_accepted_svelte_selector(
    prelude: &str,
    variant_num: i64,
    param_values: Option<&std::collections::HashMap<String, ParamValue>>,
    root_tag: &str,
    from_scope: bool,
) -> String {
    split_selector_list(prelude)
        .into_iter()
        .filter_map(|selector| {
            let next = rewrite_accepted_svelte_selector_part(
                &selector,
                variant_num,
                param_values,
                root_tag,
                from_scope,
            );
            if next.is_empty() {
                None
            } else {
                Some(next)
            }
        })
        .collect::<Vec<_>>()
        .join(", ")
}

fn format_css_rule(selector: &str, body: &str) -> String {
    format!("{} {{ {} }}", selector, body.trim())
}

/// Port of `appendSanitizedCssRule`.
fn append_sanitized_css_rule(
    output: &mut Vec<String>,
    rule: &CssRule,
    variant_num: i64,
    param_values: Option<&std::collections::HashMap<String, ParamValue>>,
    root_tag: &str,
) {
    let prelude = rule.prelude.trim();
    let body = rule.body.trim();
    let ready_re = legion_pattern::regex(r"--impeccable-variant-ready\s*:");
    if prelude.is_empty() || body.is_empty() || ready_re.is_match(body) {
        return;
    }

    let scope_re = legion_pattern::regex(r"(?i)^@scope\b");
    if scope_re.is_match(prelude) {
        let variant_attr_re = legion_pattern::regex(r"data-impeccable-variant");
        if variant_attr_re.is_match(prelude) && !selector_has_variant(prelude, variant_num) {
            return;
        }
        let inner = parse_css_rules(body);
        for inner_rule in inner {
            let rewritten_prelude = rewrite_accepted_svelte_selector(
                &inner_rule.prelude,
                variant_num,
                param_values,
                root_tag,
                true,
            );
            if rewritten_prelude.is_empty() || ready_re.is_match(inner_rule.body.trim()) {
                continue;
            }
            output.push(format_css_rule(&rewritten_prelude, inner_rule.body.trim()));
        }
        return;
    }

    let rewritten_prelude =
        rewrite_accepted_svelte_selector(prelude, variant_num, param_values, root_tag, false);
    if rewritten_prelude.is_empty() {
        return;
    }
    output.push(format_css_rule(&rewritten_prelude, body));
}

/// Port of `sanitizeAcceptedSvelteCss`.
pub fn sanitize_accepted_svelte_css(
    css_lines: &[String],
    variant_num: i64,
    param_values: Option<&std::collections::HashMap<String, ParamValue>>,
    root_tag: &str,
) -> Vec<String> {
    let css = css_lines.join("\n");
    let marker_re = legion_pattern::regex(r"data-impeccable-variant|impeccable-variant-ready");
    if !marker_re.is_match(&css) {
        return css_lines.to_vec();
    }

    let rules = parse_css_rules(&css);
    let mut output = Vec::new();
    for rule in &rules {
        append_sanitized_css_rule(&mut output, rule, variant_num, param_values, root_tag);
    }
    output
        .join("\n")
        .split('\n')
        .map(|l| l.trim_end().to_string())
        .filter(|l| !l.trim().is_empty())
        .collect()
}

/// Port of `bakeParamValuesInCss`.
pub fn bake_param_values_in_css(
    css_lines: &[String],
    param_values: Option<&std::collections::HashMap<String, ParamValue>>,
) -> Result<Vec<String>, regex::Error> {
    let Some(param_values) = param_values else {
        return Ok(css_lines.to_vec());
    };
    if param_values.is_empty() {
        return Ok(css_lines.to_vec());
    }
    css_lines
        .iter()
        .map(|line| {
            let mut out = line.clone();
            for (key, value) in param_values {
                let var_name = format!("--p-{}", key);
                let pat = format!(r"var\({}(?:,\s*[^)]+)?\)", escape_regexp(&var_name));
                let re = regex::Regex::new(&pat)?;
                out = re
                    .replace_all(&out, value.as_display().as_str())
                    .into_owned();
            }
            Ok(out)
        })
        .collect()
}

/// Port of `findLastStyleCloseLine`.
fn find_last_style_close_line(lines: &[String]) -> Option<usize> {
    let re = legion_pattern::regex(r"</style\s*>");
    lines.iter().rposition(|line| re.is_match(line))
}

/// Port of `appendCssToSvelteStyle`.
pub fn append_css_to_svelte_style(lines: &[String], css_lines: &[String]) -> Vec<String> {
    let close_idx = find_last_style_close_line(lines);
    let mut prepared: Vec<String> = vec![String::new()];
    for line in css_lines {
        if line.trim().is_empty() {
            prepared.push(String::new());
        } else {
            prepared.push(format!("  {}", line.trim_start()));
        }
    }
    match close_idx {
        None => {
            let mut out = lines.to_vec();
            out.push(String::new());
            out.push("<style>".to_string());
            out.extend(prepared[1..].iter().cloned());
            out.push("</style>".to_string());
            out
        }
        Some(idx) => {
            let mut out = lines[..idx].to_vec();
            out.extend(prepared);
            out.extend(lines[idx..].iter().cloned());
            out
        }
    }
}

/// Static CSS-authoring guidance payload, mirroring `buildSvelteComponentCssAuthoring`.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct SvelteComponentCssAuthoring {
    pub mode: &'static str,
    pub strategy: &'static str,
    pub rule_pattern: &'static str,
    pub selector_examples: Vec<&'static str>,
    pub requirements: Vec<&'static str>,
    pub forbidden: Vec<&'static str>,
    pub params_file: &'static str,
}

/// Port of `buildSvelteComponentCssAuthoring`.
pub fn build_svelte_component_css_authoring(count: usize) -> SvelteComponentCssAuthoring {
    SvelteComponentCssAuthoring {
        mode: "svelte-component",
        strategy: "component-style-block",
        rule_pattern: ".semantic-class { ... }",
        selector_examples: vec![".expense-row { padding: 22px; }"; count],
        requirements: vec![
            "Write each variant as a real Svelte component file (v1.svelte, v2.svelte, ...).",
            "Keep the prop names from propContract; bind dynamic text with {propName}, not literal snapshot text.",
            "Put variant CSS in the component <style> block using semantic class selectors.",
            "Author param-driven CSS against var(--p-<id>, default) and [data-p-<id>] using :global(...) so the runtime knob values reach the mounted root.",
            "Declare params in componentDir/params.json keyed by variant number (e.g. {\"1\": [...], \"2\": [...]}), NOT as a data-impeccable-params attribute.",
            "Do not use @scope or data-impeccable-variant selectors in component files.",
            "Do not edit the route source file during generation; only edit files under componentDir.",
        ],
        forbidden: vec![
            "Do not use @scope blocks in Svelte component variants.",
            "Do not copy live DOM snapshot text into markup when propContract provides bindings.",
            "Do not add data-impeccable-* attributes inside component files. Svelte parses { in attribute values as an expression, so data-impeccable-params with JSON breaks the build; use componentDir/params.json instead.",
        ],
        params_file: "params.json",
    }
}

// ---------------------------------------------------------------------
// Filesystem / session orchestration
// ---------------------------------------------------------------------

pub const SVELTE_RUNTIME_FILE: &str = "node_modules/.impeccable-live/__runtime.js";

/// Port of `componentSessionDir`.
/// Port of `shouldUseSvelteComponentInjection(filePath)`. `env` mirrors
/// `process.env`; a truthy-looking `IMPECCABLE_LIVE_SVELTE_COMPONENT` of
/// `"0"`/`"false"`/`"no"` (case-insensitive) disables the branch entirely.
pub fn should_use_svelte_component_injection(
    file_path: &str,
    env: &std::collections::HashMap<String, String>,
) -> bool {
    let flag = env
        .get("IMPECCABLE_LIVE_SVELTE_COMPONENT")
        .map(String::as_str)
        .unwrap_or("");
    if matches!(flag.to_lowercase().as_str(), "0" | "false" | "no") {
        return false;
    }
    Path::new(file_path)
        .extension()
        .map(|e| e.to_string_lossy().to_lowercase() == "svelte")
        .unwrap_or(false)
}

pub fn component_session_dir(id: &str, cwd: &Path) -> PathBuf {
    cwd.join(SVELTE_COMPONENT_ROOT).join(id)
}

/// Port of `manifestPathForSession`.
pub fn manifest_path_for_session(id: &str, cwd: &Path) -> PathBuf {
    component_session_dir(id, cwd).join("manifest.json")
}

/// Port of `ensureRuntimeHelper`.
pub fn ensure_runtime_helper(cwd: &Path) -> io::Result<PathBuf> {
    let file = cwd.join(SVELTE_RUNTIME_FILE);
    if file.exists() {
        return Ok(file);
    }
    if let Some(parent) = file.parent() {
        std::fs::create_dir_all(parent)?;
    }
    std::fs::write(&file, "export { mount, unmount } from 'svelte';\n")?;
    Ok(file)
}

fn to_forward_slashes(p: &Path) -> String {
    p.components()
        .map(|c| c.as_os_str().to_string_lossy().into_owned())
        .collect::<Vec<_>>()
        .join("/")
}

/// Input for `scaffoldSvelteComponentSession`.
pub struct ScaffoldSessionInput<'a> {
    pub id: &'a str,
    pub count: i64,
    pub source_file: &'a str,
    pub source_start_line: i64,
    pub source_end_line: i64,
    pub original_lines: &'a [String],
}

/// Result of `scaffoldSvelteComponentSession` / `...InsertSession`.
pub struct ScaffoldSessionResult {
    pub manifest: Value,
    pub manifest_file: String,
    pub component_dir: String,
    pub prop_contract: Vec<PropContractEntry>,
}

/// Port of `scaffoldSvelteComponentSession`.
pub fn scaffold_svelte_component_session(
    input: ScaffoldSessionInput,
    cwd: &Path,
) -> io::Result<ScaffoldSessionResult> {
    ensure_runtime_helper(cwd)?;
    let dir = component_session_dir(input.id, cwd);
    std::fs::create_dir_all(&dir)?;

    let original_markup = input.original_lines.join("\n");
    let contract = build_prop_contract(&extract_mustache_expressions(&original_markup));
    let original_with_props = substitute_exprs_with_props(&original_markup, &contract);

    let contract_json: Vec<Value> = contract
        .iter()
        .map(|c| {
            let mut m = Map::new();
            m.insert("prop".into(), Value::String(c.prop.clone()));
            m.insert("expr".into(), Value::String(c.expr.clone()));
            m.insert("placeholder".into(), Value::String(c.placeholder.clone()));
            Value::Object(m)
        })
        .collect();

    let component_dir_rel = to_forward_slashes(dir.strip_prefix(cwd).unwrap_or(&dir));

    let mut manifest = Map::new();
    manifest.insert("id".into(), Value::String(input.id.to_string()));
    manifest.insert(
        "previewMode".into(),
        Value::String("svelte-component".into()),
    );
    manifest.insert(
        "sourceFile".into(),
        Value::String(input.source_file.replace('\\', "/")),
    );
    manifest.insert(
        "sourceStartLine".into(),
        Value::from(input.source_start_line),
    );
    manifest.insert("sourceEndLine".into(), Value::from(input.source_end_line));
    manifest.insert("count".into(), Value::from(input.count));
    manifest.insert("propContract".into(), Value::Array(contract_json));
    manifest.insert("originalMarkup".into(), Value::String(original_markup));
    manifest.insert(
        "componentDir".into(),
        Value::String(component_dir_rel.clone()),
    );
    manifest.insert(
        "runtimeModule".into(),
        Value::String(format!("/{}", SVELTE_RUNTIME_FILE)),
    );
    let manifest = Value::Object(manifest);

    let manifest_path = dir.join("manifest.json");
    std::fs::write(
        &manifest_path,
        format!("{}\n", serde_json::to_string_pretty(&manifest)?),
    )?;

    for n in 1..=input.count {
        let variant_file = dir.join(format!("v{n}.svelte"));
        if !variant_file.exists() {
            std::fs::write(
                &variant_file,
                build_variant_stub(n, &original_with_props, &contract),
            )?;
        }
    }

    Ok(ScaffoldSessionResult {
        manifest,
        manifest_file: to_forward_slashes(
            manifest_path.strip_prefix(cwd).unwrap_or(&manifest_path),
        ),
        component_dir: component_dir_rel,
        prop_contract: contract,
    })
}

/// Input for `scaffoldSvelteComponentInsertSession`.
pub struct ScaffoldInsertSessionInput<'a> {
    pub id: &'a str,
    pub count: i64,
    pub source_file: &'a str,
    pub insert_line: i64,
    pub position: &'a str,
    pub anchor_start_line: Option<i64>,
    pub anchor_end_line: Option<i64>,
    pub anchor_lines: &'a [String],
}

/// Port of `scaffoldSvelteComponentInsertSession`.
pub fn scaffold_svelte_component_insert_session(
    input: ScaffoldInsertSessionInput,
    cwd: &Path,
) -> io::Result<ScaffoldSessionResult> {
    ensure_runtime_helper(cwd)?;
    let dir = component_session_dir(input.id, cwd);
    std::fs::create_dir_all(&dir)?;

    let anchor_markup = input.anchor_lines.join("\n");
    let component_dir_rel = to_forward_slashes(dir.strip_prefix(cwd).unwrap_or(&dir));

    let mut manifest = Map::new();
    manifest.insert("id".into(), Value::String(input.id.to_string()));
    manifest.insert("mode".into(), Value::String("insert".into()));
    manifest.insert(
        "previewMode".into(),
        Value::String("svelte-component".into()),
    );
    manifest.insert(
        "sourceFile".into(),
        Value::String(input.source_file.replace('\\', "/")),
    );
    manifest.insert("insertLine".into(), Value::from(input.insert_line));
    manifest.insert("position".into(), Value::String(input.position.to_string()));
    manifest.insert(
        "anchorStartLine".into(),
        input
            .anchor_start_line
            .map(Value::from)
            .unwrap_or(Value::Null),
    );
    manifest.insert(
        "anchorEndLine".into(),
        input
            .anchor_end_line
            .map(Value::from)
            .unwrap_or(Value::Null),
    );
    manifest.insert(
        "originalMarkup".into(),
        Value::String(anchor_markup.clone()),
    );
    manifest.insert("anchorMarkup".into(), Value::String(anchor_markup));
    manifest.insert("count".into(), Value::from(input.count));
    manifest.insert("propContract".into(), Value::Array(Vec::new()));
    manifest.insert(
        "componentDir".into(),
        Value::String(component_dir_rel.clone()),
    );
    manifest.insert(
        "runtimeModule".into(),
        Value::String(format!("/{}", SVELTE_RUNTIME_FILE)),
    );
    let manifest = Value::Object(manifest);

    let manifest_path = dir.join("manifest.json");
    std::fs::write(
        &manifest_path,
        format!("{}\n", serde_json::to_string_pretty(&manifest)?),
    )?;

    for n in 1..=input.count {
        let variant_file = dir.join(format!("v{n}.svelte"));
        if !variant_file.exists() {
            std::fs::write(&variant_file, build_insert_variant_stub(n))?;
        }
    }

    Ok(ScaffoldSessionResult {
        manifest,
        manifest_file: to_forward_slashes(
            manifest_path.strip_prefix(cwd).unwrap_or(&manifest_path),
        ),
        component_dir: component_dir_rel,
        prop_contract: Vec::new(),
    })
}

/// Port of `readManifest`: parses the manifest JSON and stamps in
/// `manifestPath` (mirrors the JS spread `{ ...data, manifestPath }`).
pub fn read_manifest(manifest_path: &Path) -> io::Result<Value> {
    let data = std::fs::read_to_string(manifest_path)?;
    let mut value: Value =
        serde_json::from_str(&data).map_err(|e| io::Error::new(io::ErrorKind::InvalidData, e))?;
    if let Value::Object(map) = &mut value {
        map.insert(
            "manifestPath".into(),
            Value::String(manifest_path.to_string_lossy().into_owned()),
        );
    }
    Ok(value)
}

/// Port of `findSvelteComponentManifest`.
pub fn find_svelte_component_manifest(id: &str, cwd: &Path) -> Option<Value> {
    let direct = manifest_path_for_session(id, cwd);
    if direct.exists() {
        return read_manifest(&direct).ok();
    }
    let root = cwd.join(SVELTE_COMPONENT_ROOT);
    if !root.exists() {
        return None;
    }
    let entries = std::fs::read_dir(&root).ok()?;
    for entry in entries.flatten() {
        let path = entry.path();
        if !path.is_dir() {
            continue;
        }
        let candidate = path.join("manifest.json");
        if !candidate.exists() {
            continue;
        }
        if let Ok(manifest) = read_manifest(&candidate) {
            if manifest.get("id").and_then(Value::as_str) == Some(id) {
                return Some(manifest);
            }
        }
    }
    None
}

/// Port of `resolveSourceFile`.
pub fn resolve_source_file(source_file: &str, cwd: &Path) -> Result<PathBuf, String> {
    if source_file.is_empty() || Path::new(source_file).is_absolute() {
        return Err("Invalid svelte-component source file".to_string());
    }
    let full = cwd.join(source_file);
    let full = std::path::absolute(&full).unwrap_or(full);
    let cwd_abs = std::path::absolute(cwd).unwrap_or_else(|_| cwd.to_path_buf());
    let rel = full.strip_prefix(&cwd_abs);
    match rel {
        Ok(rel) if !rel.as_os_str().is_empty() => {}
        _ => return Err("Svelte-component source file escapes project root".to_string()),
    }
    if !full.exists() {
        return Err(format!(
            "Svelte-component source file not found: {source_file}"
        ));
    }
    Ok(full)
}

/// Result of `inlineSvelteComponentAccept` / `inlineSvelteComponentInsertAccept`.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct InlineAcceptResult {
    pub handled: bool,
    pub error: Option<String>,
    pub file: String,
    pub source_file: String,
    pub preview_mode: &'static str,
    pub component_dir: String,
    pub carbonize: bool,
}

fn inline_result_base(manifest: &Value) -> InlineAcceptResult {
    let source_file = manifest
        .get("sourceFile")
        .and_then(Value::as_str)
        .unwrap_or_default()
        .to_string();
    let component_dir = manifest
        .get("componentDir")
        .and_then(Value::as_str)
        .unwrap_or_default()
        .to_string();
    InlineAcceptResult {
        handled: true,
        error: None,
        file: source_file.clone(),
        source_file,
        preview_mode: "svelte-component",
        component_dir,
        carbonize: false,
    }
}

fn manifest_prop_contract(manifest: &Value) -> Vec<PropContractEntry> {
    manifest
        .get("propContract")
        .and_then(Value::as_array)
        .map(|arr| {
            arr.iter()
                .filter_map(|v| {
                    Some(PropContractEntry {
                        prop: v.get("prop")?.as_str()?.to_string(),
                        expr: v.get("expr")?.as_str()?.to_string(),
                        placeholder: v.get("placeholder")?.as_str()?.to_string(),
                    })
                })
                .collect()
        })
        .unwrap_or_default()
}

/// Port of `inlineSvelteComponentAccept` (dispatches to the insert-mode
/// variant when `manifest.mode === 'insert'`).
pub fn inline_svelte_component_accept(
    manifest: &Value,
    variant_num: i64,
    param_values: Option<&std::collections::HashMap<String, ParamValue>>,
    cwd: &Path,
) -> InlineAcceptResult {
    let source_file_str = manifest
        .get("sourceFile")
        .and_then(Value::as_str)
        .unwrap_or_default();
    let mut base = inline_result_base(manifest);

    let source_file = match resolve_source_file(source_file_str, cwd) {
        Ok(p) => p,
        Err(e) => {
            base.handled = false;
            base.error = Some(e);
            return base;
        }
    };

    let component_dir = manifest
        .get("componentDir")
        .and_then(Value::as_str)
        .unwrap_or_default();
    let variant_path = cwd
        .join(component_dir)
        .join(format!("v{variant_num}.svelte"));
    if !variant_path.exists() {
        base.handled = false;
        base.error = Some(format!("Variant {variant_num} not found"));
        return base;
    }

    let content = match std::fs::read_to_string(&variant_path) {
        Ok(c) => c,
        Err(e) => {
            base.handled = false;
            base.error = Some(format!("Failed to read variant: {e}"));
            return base;
        }
    };
    let parsed = parse_svelte_component_file(&content);

    if manifest.get("mode").and_then(Value::as_str) == Some("insert") {
        return inline_svelte_component_insert_accept(
            manifest,
            &parsed,
            variant_num,
            param_values,
            &source_file,
            cwd,
            base,
        );
    }

    let root_tag = match_opening_tag(&parsed.markup)
        .map(|t| t.tag)
        .unwrap_or_else(|| "div".to_string());
    let contract = manifest_prop_contract(manifest);
    let original_markup = manifest
        .get("originalMarkup")
        .and_then(Value::as_str)
        .unwrap_or_default();
    let merged_markup = merge_original_top_level_attrs(&parsed.markup, original_markup);
    let restored_markup: Vec<String> = substitute_props_with_exprs(&merged_markup, &contract)
        .split('\n')
        .map(|l| l.trim_end().to_string())
        .collect();

    let source_content = match std::fs::read_to_string(&source_file) {
        Ok(c) => c,
        Err(e) => {
            base.handled = false;
            base.error = Some(format!("Failed to read Svelte source: {e}"));
            return base;
        }
    };
    let source_lines: Vec<String> = source_content.split('\n').map(String::from).collect();
    let start = manifest
        .get("sourceStartLine")
        .and_then(Value::as_i64)
        .unwrap_or(0)
        - 1;
    let end = manifest
        .get("sourceEndLine")
        .and_then(Value::as_i64)
        .unwrap_or(0)
        - 1;
    if start < 0 || end < start || end as usize >= source_lines.len() {
        base.handled = false;
        base.error = Some(format!(
            "Invalid source line range for {}",
            manifest
                .get("sourceFile")
                .and_then(Value::as_str)
                .unwrap_or_default()
        ));
        return base;
    }
    let (start, end) = (start as usize, end as usize);

    let indent_re = legion_pattern::regex(r"^(\s*)");
    let indent = indent_re
        .captures(&source_lines[start])
        .and_then(|c| c.get(1))
        .map(|m| m.as_str().to_string())
        .unwrap_or_default();
    let indented_markup: Vec<String> = restored_markup
        .iter()
        .map(|line| {
            if line.trim().is_empty() {
                String::new()
            } else {
                format!("{indent}{}", line.trim_start())
            }
        })
        .collect();

    let mut new_lines: Vec<String> = source_lines[..start]
        .iter()
        .cloned()
        .chain(indented_markup)
        .chain(source_lines[end + 1..].iter().cloned())
        .collect();

    let sanitized_css =
        sanitize_accepted_svelte_css(&parsed.css_lines, variant_num, param_values, &root_tag);
    let baked_css = match bake_param_values_in_css(&sanitized_css, param_values) {
        Ok(baked) => baked,
        Err(e) => {
            base.handled = false;
            base.error = Some(format!("Failed to bake parameter values into CSS: {e}"));
            return base;
        }
    };
    if !baked_css.is_empty() {
        new_lines = append_css_to_svelte_style(&new_lines, &baked_css);
    }

    if let Err(e) = std::fs::write(&source_file, new_lines.join("\n")) {
        base.handled = false;
        base.error = Some(format!("Failed to write Svelte source: {e}"));
        return base;
    }

    let id = manifest
        .get("id")
        .and_then(Value::as_str)
        .unwrap_or_default();
    if let Err(e) = remove_svelte_component_session(id, cwd) {
        base.error = Some(format!(
            "Accepted, but failed to remove the Svelte component session: {e}"
        ));
    }

    base
}

/// Port of `inlineSvelteComponentInsertAccept`.
fn inline_svelte_component_insert_accept(
    manifest: &Value,
    parsed: &ParsedSvelteFile,
    variant_num: i64,
    param_values: Option<&std::collections::HashMap<String, ParamValue>>,
    source_file: &Path,
    cwd: &Path,
    mut base: InlineAcceptResult,
) -> InlineAcceptResult {
    let markup: &str = &parsed.markup;
    let css_lines: &[String] = &parsed.css_lines;
    if !svelte_markup_has_visible_content(markup) {
        base.handled = false;
        base.error = Some("Accepted Svelte insert variant is empty".to_string());
        return base;
    }
    let data_impeccable_re = legion_pattern::regex(r"\bdata-impeccable-[\w-]*\s*=");
    if data_impeccable_re.is_match(markup) {
        base.handled = false;
        base.error = Some(
            "Accepted Svelte insert variant contains preview-only data-impeccable attributes"
                .to_string(),
        );
        return base;
    }

    let root_tag = match_opening_tag(markup)
        .map(|t| t.tag)
        .unwrap_or_else(|| "div".to_string());
    let restored_markup: Vec<String> = markup
        .split('\n')
        .map(|l| l.trim_end().to_string())
        .collect();

    let source_content = match std::fs::read_to_string(source_file) {
        Ok(c) => c,
        Err(e) => {
            base.handled = false;
            base.error = Some(format!("Failed to read Svelte source: {e}"));
            return base;
        }
    };
    let source_lines: Vec<String> = source_content.split('\n').map(String::from).collect();
    let insert_index = manifest
        .get("insertLine")
        .and_then(Value::as_i64)
        .unwrap_or(0)
        - 1;
    if insert_index < 0 || insert_index as usize > source_lines.len() {
        base.handled = false;
        base.error = Some(format!(
            "Invalid insert line for {}",
            manifest
                .get("sourceFile")
                .and_then(Value::as_str)
                .unwrap_or_default()
        ));
        return base;
    }
    let insert_index = insert_index as usize;

    let nearby_line = source_lines
        .get(insert_index)
        .or_else(|| {
            insert_index
                .checked_sub(1)
                .and_then(|i| source_lines.get(i))
        })
        .cloned()
        .unwrap_or_default();
    let indent_re = legion_pattern::regex(r"^(\s*)");
    let indent = indent_re
        .captures(&nearby_line)
        .and_then(|c| c.get(1))
        .map(|m| m.as_str().to_string())
        .unwrap_or_default();
    let indented_markup: Vec<String> = restored_markup
        .iter()
        .map(|line| {
            if line.trim().is_empty() {
                String::new()
            } else {
                format!("{indent}{}", line.trim_start())
            }
        })
        .collect();

    let mut new_lines: Vec<String> = source_lines[..insert_index]
        .iter()
        .cloned()
        .chain(indented_markup)
        .chain(source_lines[insert_index..].iter().cloned())
        .collect();

    let sanitized_css =
        sanitize_accepted_svelte_css(css_lines, variant_num, param_values, &root_tag);
    let baked_css = match bake_param_values_in_css(&sanitized_css, param_values) {
        Ok(baked) => baked,
        Err(e) => {
            base.handled = false;
            base.error = Some(format!("Failed to bake parameter values into CSS: {e}"));
            return base;
        }
    };
    if !baked_css.is_empty() {
        new_lines = append_css_to_svelte_style(&new_lines, &baked_css);
    }

    if let Err(e) = std::fs::write(source_file, new_lines.join("\n")) {
        base.handled = false;
        base.error = Some(format!("Failed to write Svelte source: {e}"));
        return base;
    }

    let id = manifest
        .get("id")
        .and_then(Value::as_str)
        .unwrap_or_default();
    if let Err(e) = remove_svelte_component_session(id, cwd) {
        base.error = Some(format!(
            "Accepted, but failed to remove the Svelte component session: {e}"
        ));
    }

    base
}

/// Port of `removeSvelteComponentSession`.
pub fn remove_svelte_component_session(id: &str, cwd: &Path) -> io::Result<()> {
    let dir = component_session_dir(id, cwd);
    match std::fs::remove_dir_all(dir) {
        Ok(()) => Ok(()),
        Err(error) if error.kind() == io::ErrorKind::NotFound => Ok(()),
        Err(error) => Err(error),
    }
}

/// Port of `removeAllSvelteComponentSessions`.
pub fn remove_all_svelte_component_sessions(cwd: &Path) {
    let root = cwd.join(SVELTE_COMPONENT_ROOT);
    let Ok(entries) = std::fs::read_dir(&root) else {
        return;
    };
    for entry in entries.flatten() {
        let path = entry.path();
        if !path.is_dir() {
            continue;
        }
        let name = entry.file_name();
        let name = name.to_string_lossy();
        if name.starts_with("__") {
            continue;
        }
        match std::fs::remove_dir_all(&path) {
            Ok(()) => {}
            Err(error) if error.kind() == io::ErrorKind::NotFound => {}
            Err(error) => eprintln!(
                "Failed to remove Svelte component session {}: {error}",
                path.display()
            ),
        }
    }
}

/// Port of `deferredAcceptsPath`. See module docs for the SHA-1 -> SHA-256
/// deviation (this is a private cache key, not a cross-process contract).
pub fn deferred_accepts_path(cwd: &Path) -> PathBuf {
    let resolved = std::path::absolute(cwd).unwrap_or_else(|_| cwd.to_path_buf());
    let mut hasher = Sha256::new();
    hasher.update(resolved.to_string_lossy().as_bytes());
    let digest = hasher.finalize();
    let key: String = digest
        .iter()
        .map(|b| format!("{b:02x}"))
        .collect::<String>()[..16]
        .to_string();
    std::env::temp_dir()
        .join("impeccable-live")
        .join(key)
        .join("deferred-svelte-component-accepts.json")
}

/// Port of the `{ accepts: [...] }` deferred-accepts document.
#[derive(Debug, Clone, Serialize, Deserialize, Default, PartialEq)]
pub struct DeferredAccepts {
    #[serde(default)]
    pub accepts: Vec<Value>,
}

/// Port of `readDeferredAccepts`.
pub fn read_deferred_accepts(cwd: &Path) -> DeferredAccepts {
    let file = deferred_accepts_path(cwd);
    std::fs::read_to_string(&file)
        .ok()
        .and_then(|s| serde_json::from_str(&s).ok())
        .unwrap_or_default()
}

/// Port of `writeDeferredAccept`.
pub fn write_deferred_accept(entry: Value, cwd: &Path) -> io::Result<()> {
    let file = deferred_accepts_path(cwd);
    if let Some(parent) = file.parent() {
        std::fs::create_dir_all(parent)?;
    }
    let mut data = read_deferred_accepts(cwd);
    let entry_id = entry
        .get("id")
        .and_then(Value::as_str)
        .map(|s| s.to_string());
    data.accepts.retain(|item| {
        item.get("id")
            .and_then(Value::as_str)
            .map(|s| s.to_string())
            != entry_id
    });
    let mut entry = entry;
    if let Value::Object(map) = &mut entry {
        map.insert("createdAt".into(), Value::String(chrono_like_now_iso8601()));
    }
    data.accepts.push(entry);
    std::fs::write(&file, format!("{}\n", serde_json::to_string_pretty(&data)?))
}

/// Minimal RFC3339 "now" stamp (`YYYY-MM-DDTHH:MM:SS.sssZ`) without pulling
/// in a datetime crate, matching JS `new Date().toISOString()` shape.
fn chrono_like_now_iso8601() -> String {
    let now = std::time::SystemTime::now()
        .duration_since(std::time::UNIX_EPOCH)
        .unwrap_or_default();
    let secs = now.as_secs();
    let millis = now.subsec_millis();
    let days = secs / 86_400;
    let rem = secs % 86_400;
    let (h, m, s) = (rem / 3600, (rem % 3600) / 60, rem % 60);
    let (y, mo, d) = civil_from_days(days as i64);
    format!("{y:04}-{mo:02}-{d:02}T{h:02}:{m:02}:{s:02}.{millis:03}Z")
}

/// Howard Hinnant's `civil_from_days` algorithm (days since epoch -> y/m/d).
fn civil_from_days(z: i64) -> (i64, u32, u32) {
    let z = z + 719_468;
    let era = if z >= 0 { z } else { z - 146_096 } / 146_097;
    let doe = (z - era * 146_097) as u64;
    let yoe = (doe - doe / 1460 + doe / 36524 - doe / 146_096) / 365;
    let y = yoe as i64 + era * 400;
    let doy = doe - (365 * yoe + yoe / 4 - yoe / 100);
    let mp = (5 * doy + 2) / 153;
    let d = (doy - (153 * mp + 2) / 5 + 1) as u32;
    let m = if mp < 10 { mp + 3 } else { mp - 9 } as u32;
    (if m <= 2 { y + 1 } else { y }, m, d)
}

/// Result of `applyDeferredSvelteComponentAccepts`.
pub struct ApplyDeferredResult {
    pub applied: usize,
    pub failed: usize,
}

/// Port of `applyDeferredSvelteComponentAccepts`.
pub fn apply_deferred_svelte_component_accepts(cwd: &Path) -> io::Result<ApplyDeferredResult> {
    let file = deferred_accepts_path(cwd);
    let data = read_deferred_accepts(cwd);
    let mut applied = 0usize;
    let mut failed = 0usize;
    let mut remaining = Vec::new();

    for entry in data.accepts {
        let Some(id) = entry
            .get("id")
            .and_then(Value::as_str)
            .map(|s| s.to_string())
        else {
            failed += 1;
            remaining.push(entry);
            continue;
        };
        let Some(manifest) = find_svelte_component_manifest(&id, cwd) else {
            failed += 1;
            remaining.push(entry);
            continue;
        };
        let variant_num = entry.get("variantNum").and_then(Value::as_i64).unwrap_or(0);
        let param_values = entry.get("paramValues").and_then(parse_param_values_json);
        let result =
            inline_svelte_component_accept(&manifest, variant_num, param_values.as_ref(), cwd);
        if result.handled {
            applied += 1;
        } else {
            failed += 1;
            remaining.push(entry);
        }
    }

    if !remaining.is_empty() {
        let doc = DeferredAccepts { accepts: remaining };
        if let Some(parent) = file.parent() {
            std::fs::create_dir_all(parent)?;
        }
        std::fs::write(&file, format!("{}\n", serde_json::to_string_pretty(&doc)?))?;
    } else {
        match std::fs::remove_file(&file) {
            Ok(()) => {}
            Err(error) if error.kind() == io::ErrorKind::NotFound => {}
            Err(error) => return Err(error),
        }
    }

    Ok(ApplyDeferredResult { applied, failed })
}

fn parse_param_values_json(v: &Value) -> Option<std::collections::HashMap<String, ParamValue>> {
    let obj = v.as_object()?;
    Some(
        obj.iter()
            .map(|(k, val)| {
                let pv = match val {
                    Value::Bool(b) => ParamValue::Bool(*b),
                    Value::Null => ParamValue::Null,
                    Value::Number(n) => ParamValue::Num(n.as_f64().unwrap_or_default()),
                    Value::String(s) => ParamValue::Str(s.clone()),
                    other => ParamValue::Str(other.to_string()),
                };
                (k.clone(), pv)
            })
            .collect(),
    )
}
