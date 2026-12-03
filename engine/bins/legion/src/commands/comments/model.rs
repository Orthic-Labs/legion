use super::lex::{is_js_space, lex_framed, lex_hash, lex_rust, line_end, Raw};
use crate::commands::CommandError;
use regex::Regex;
use std::collections::{HashMap, HashSet};

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub(super) enum Lang {
    Rust,
    Swift,
    Kotlin,
    Js,
    C,
    Hash,
}

impl Lang {
    pub(super) fn name(self) -> &'static str {
        match self {
            Lang::Rust => "rust",
            Lang::Swift => "swift",
            Lang::Kotlin => "kotlin",
            Lang::Js => "js",
            Lang::C => "c",
            Lang::Hash => "hash",
        }
    }
}

pub(super) fn language_of(file: &str) -> Option<Lang> {
    let ext = match file.rfind('.') {
        Some(p) => file[p + 1..].to_lowercase(),
        None => String::new(),
    };
    match ext.as_str() {
        "rs" => Some(Lang::Rust),
        "swift" => Some(Lang::Swift),
        "kt" | "kts" => Some(Lang::Kotlin),
        "ts" | "tsx" | "js" | "jsx" | "mjs" | "cjs" => Some(Lang::Js),
        "h" | "c" | "m" | "mm" => Some(Lang::C),
        "sh" | "ps1" | "py" => Some(Lang::Hash),
        _ => None,
    }
}

const WS: &str = r"[\t\n\x0B\x0C\r \x{A0}\x{1680}\x{2000}-\x{200A}\x{2028}\x{2029}\x{202F}\x{205F}\x{3000}\x{FEFF}]";

struct Required {
    lang: Lang,
    test: Regex,
    why: &'static str,
}

pub(super) struct Rules {
    required: Vec<Required>,
    opens_required: Regex,
    outside: Vec<Regex>,
    clap_derive: Regex,
    clap_names: Regex,
    doc_line: Regex,
}

const DERIVE_DOC_WHY: &str = "clap derive prints the doc comment as --help text";

fn compile(pattern: &str) -> Result<Regex, CommandError> {
    Regex::new(pattern)
        .map_err(|error| CommandError::usage(format!("invalid pattern {pattern}: {error}")))
}

impl Rules {
    pub(super) fn new(extra_outside: &[String]) -> Result<Self, CommandError> {
        let table: Vec<(Lang, String, &'static str)> = vec![
            (
                Lang::Rust,
                format!(r"^/[/*]+{ws}*(?i-u:SAFETY)(?-u:\b)", ws = WS),
                "clippy::undocumented_unsafe_blocks is denied in five crates",
            ),
            (
                Lang::Rust,
                format!(r"#{ws}*Safety(?-u:\b)", ws = WS),
                "clippy::missing_safety_doc reads the section of an unsafe item",
            ),
            (
                Lang::Swift,
                format!(r"^//{ws}*swift-tools-version", ws = WS),
                "SwiftPM reads the first line of Package.swift",
            ),
            (
                Lang::Swift,
                format!(r"^//{ws}*swiftlint:", ws = WS),
                "SwiftLint directive",
            ),
            (
                Lang::Kotlin,
                "ktlint-|noinspection".to_string(),
                "linter directive",
            ),
            (
                Lang::Js,
                format!(
                    r"^///{ws}*<reference|@ts-(expect-error|ignore|nocheck|check)|eslint-|oxlint-|prettier-ignore|biome-ignore|@vite-ignore|webpack[A-Z]|@jsxImportSource|c8 ignore|istanbul ignore",
                    ws = WS
                ),
                "compiler, bundler or linter directive",
            ),
            (
                Lang::Js,
                r"^/\*\*(?s:.)*@(type|typedef|param|returns?|template|satisfies|import)(?-u:\b)"
                    .to_string(),
                "a JSDoc type the checker reads",
            ),
            (
                Lang::Hash,
                format!(
                    r"^#{ws}*(?i-u:shellcheck)(?-u:\b)|^#(?i-u:requires)(?-u:\b)",
                    ws = WS
                ),
                "ShellCheck or PowerShell directive",
            ),
            (
                Lang::C,
                format!(
                    r"^//{ws}*swift-tools-version|NS_ASSUME|clang-format (on|off)",
                    ws = WS
                ),
                "tool directive",
            ),
        ];
        let mut required = Vec::new();
        for (lang, pattern, why) in table {
            required.push(Required {
                lang,
                test: compile(&pattern)?,
                why,
            });
        }
        let opens_required = compile(&format!(r"^//+{ws}*(?i-u:SAFETY)(?-u:\b)", ws = WS))?;
        let mut outside = Vec::new();
        for pattern in [
            r"(^|/)Vendor/",
            r"^third_party/",
            r"(^|/)vendor/",
            r"(^|/)node_modules/",
        ] {
            outside.push(compile(pattern)?);
        }
        for pattern in extra_outside {
            outside.push(compile(pattern)?);
        }
        let clap_derive = compile(r"#\[derive\(([^)]*)\)\]")?;
        let clap_names = compile(r"(?-u:\b)(Parser|Subcommand|Args|ValueEnum)(?-u:\b)")?;
        let doc_line = compile(r"^///([^/]|$)")?;
        Ok(Self {
            required,
            opens_required,
            outside,
            clap_derive,
            clap_names,
            doc_line,
        })
    }

    pub(super) fn is_outside(&self, file: &str) -> bool {
        self.outside.iter().any(|re| re.is_match(file))
    }

    pub(super) fn required_by(&self, lang: Lang, group: &Group) -> Option<&'static str> {
        if group.derive_doc {
            return Some(DERIVE_DOC_WHY);
        }
        self.required
            .iter()
            .find(|r| r.lang == lang && r.test.is_match(&group.text))
            .map(|r| r.why)
    }
}

#[derive(Clone, Debug)]
pub(super) struct Comment {
    pub start: usize,
    pub end: usize,
    pub block: bool,
    pub text: String,
    pub first_line: usize,
    pub last_line: usize,
    pub own_line: bool,
}

#[derive(Clone, Debug)]
pub(super) struct Group {
    pub block: bool,
    pub own_line: bool,
    pub first_line: usize,
    pub last_line: usize,
    pub text: String,
    pub members: Vec<Comment>,
    pub next: String,
    pub derive_doc: bool,
}

pub(super) fn line_starts(chars: &[char]) -> Vec<usize> {
    let mut starts = vec![0usize];
    for (i, &c) in chars.iter().enumerate() {
        if c == '\n' {
            starts.push(i + 1);
        }
    }
    starts
}

fn line_slice<'a>(chars: &'a [char], starts: &[usize], l: usize) -> &'a [char] {
    let Some(&start) = starts.get(l) else {
        return &[];
    };
    let end = match starts.get(l + 1) {
        Some(&n) => n - 1,
        None => chars.len(),
    };
    &chars[start..end.max(start)]
}

fn line_of(starts: &[usize], pos: usize) -> usize {
    starts.partition_point(|&x| x <= pos).saturating_sub(1)
}

fn trim_js(s: &[char]) -> &[char] {
    let mut a = 0;
    let mut b = s.len();
    while a < b && is_js_space(s[a]) {
        a += 1;
    }
    while b > a && is_js_space(s[b - 1]) {
        b -= 1;
    }
    &s[a..b]
}

fn trim_end_js(s: &[char]) -> &[char] {
    let mut b = s.len();
    while b > 0 && is_js_space(s[b - 1]) {
        b -= 1;
    }
    &s[..b]
}

fn is_blank(s: &[char]) -> bool {
    s.iter().all(|&c| is_js_space(c))
}

fn raw_comments(chars: &[char], lang: Lang, ps1: bool) -> Vec<Raw> {
    match lang {
        Lang::Rust => lex_rust(chars),
        Lang::Hash => lex_hash(chars, ps1),
        Lang::Swift | Lang::Kotlin | Lang::Js | Lang::C => lex_framed(chars, lang),
    }
}

pub(super) fn comments_of(chars: &[char], starts: &[usize], lang: Lang, ps1: bool) -> Vec<Comment> {
    raw_comments(chars, lang, ps1)
        .into_iter()
        .map(|r| {
            let end = r.end.min(chars.len());
            let start = r.start.min(end);
            let first = line_of(starts, start);
            let last = line_of(starts, start.max(end.saturating_sub(1)));
            let before = &chars[starts[first]..start];
            let after = &chars[end..line_end(chars, end)];
            Comment {
                start,
                end,
                block: r.block,
                text: chars[start..end].iter().collect(),
                first_line: first,
                last_line: last,
                own_line: is_blank(before) && is_blank(after),
            }
        })
        .collect()
}

pub(super) fn group_of(
    comments: Vec<Comment>,
    chars: &[char],
    starts: &[usize],
    rules: &Rules,
) -> Vec<Group> {
    let mut groups: Vec<Group> = Vec::new();
    for c in comments {
        let opens = rules.opens_required.is_match(&c.text);
        let joins = match groups.last() {
            Some(prev) => {
                !opens
                    && !prev.block
                    && !c.block
                    && prev.own_line
                    && c.own_line
                    && c.first_line == prev.last_line + 1
            }
            None => false,
        };
        if joins {
            if let Some(prev) = groups.last_mut() {
                prev.last_line = c.last_line;
                prev.text.push('\n');
                prev.text.push_str(&c.text);
                prev.members.push(c);
            }
        } else {
            groups.push(Group {
                block: c.block,
                own_line: c.own_line,
                first_line: c.first_line,
                last_line: c.last_line,
                text: c.text.clone(),
                members: vec![c],
                next: String::new(),
                derive_doc: false,
            });
        }
    }
    for g in &mut groups {
        let line = line_slice(chars, starts, g.last_line + 1);
        g.next = trim_js(line).iter().take(140).collect();
    }
    groups
}

pub(super) struct Analysis {
    pub chars: Vec<char>,
    pub starts: Vec<usize>,
    pub groups: Vec<Group>,
    pub lines: usize,
}

fn clap_items(rules: &Rules, chars: &[char], comments: &[Comment]) -> Vec<(usize, usize)> {
    let mut code: Vec<char> = chars.to_vec();
    for c in comments {
        for ch in code.iter_mut().take(c.end).skip(c.start) {
            if *ch != '\n' {
                *ch = ' ';
            }
        }
    }
    let text: String = code.iter().collect();
    let mut char_at: Vec<usize> = Vec::with_capacity(text.len() + 1);
    for (i, ch) in code.iter().enumerate() {
        for _ in 0..ch.len_utf8() {
            char_at.push(i);
        }
    }
    char_at.push(code.len());
    let mut items = Vec::new();
    for caps in rules.clap_derive.captures_iter(&text) {
        let (Some(whole), Some(inner)) = (caps.get(0), caps.get(1)) else {
            continue;
        };
        if !rules.clap_names.is_match(inner.as_str()) {
            continue;
        }
        let derive = char_at[whole.start()];
        let after = char_at[whole.end()];
        let open = code[after..]
            .iter()
            .position(|&c| c == '{')
            .map(|p| p + after);
        let semi = code[after..]
            .iter()
            .position(|&c| c == ';')
            .map(|p| p + after);
        let Some(open) = open else {
            continue;
        };
        if matches!(semi, Some(s) if s < open) {
            continue;
        }
        let mut depth = 0i64;
        let mut i = open;
        while i < code.len() {
            let ch = code[i];
            if ch == '"' {
                i += 1;
                while i < code.len() && code[i] != '"' {
                    i += if code[i] == '\\' { 2 } else { 1 };
                }
            } else if ch == '{' {
                depth += 1;
            } else if ch == '}' {
                depth -= 1;
                if depth == 0 {
                    break;
                }
            }
            i += 1;
        }
        items.push((derive, i));
    }
    items
}

fn mark_clap(
    rules: &Rules,
    chars: &[char],
    starts: &[usize],
    comments: &[Comment],
    groups: &mut [Group],
) {
    let items = clap_items(rules, chars, comments);
    if items.is_empty() {
        return;
    }
    for g in groups.iter_mut() {
        if !rules.doc_line.is_match(&g.text) {
            continue;
        }
        let Some(first) = g.members.first() else {
            continue;
        };
        let at = first.start;
        if items.iter().any(|&(d, e)| at > d && at < e) {
            g.derive_doc = true;
            continue;
        }
        let mut n = g.last_line + 1;
        while n < starts.len() {
            let line = line_slice(chars, starts, n);
            let full: String = line.iter().collect();
            if trim_js(line).starts_with(&['#', '[']) && !full.contains("#[derive(") {
                n += 1;
            } else {
                break;
            }
        }
        let Some(&here) = starts.get(n) else {
            continue;
        };
        let width = line_slice(chars, starts, n).len() + 1;
        if items.iter().any(|&(d, _)| d >= here && d < here + width) {
            g.derive_doc = true;
        }
    }
}

pub(super) fn analyse(rules: &Rules, lang: Lang, ps1: bool, text: &str) -> Analysis {
    let chars: Vec<char> = text.chars().collect();
    let starts = line_starts(&chars);
    let comments = comments_of(&chars, &starts, lang, ps1);
    let mut groups = group_of(comments.clone(), &chars, &starts, rules);
    if lang == Lang::Rust && text.contains("#[derive(") {
        mark_clap(rules, &chars, &starts, &comments, &mut groups);
    }
    let mut lines = 0usize;
    for g in &groups {
        if rules.required_by(lang, g).is_none() {
            lines += g.last_line - g.first_line + 1;
        }
    }
    Analysis {
        chars,
        starts,
        groups,
        lines,
    }
}

pub(super) fn to_lf(raw: &str) -> (String, bool) {
    if raw.contains("\r\n") {
        (raw.replace("\r\n", "\n"), true)
    } else {
        (raw.to_string(), false)
    }
}

pub(super) fn from_lf(text: &str, crlf: bool) -> String {
    if crlf {
        text.replace('\n', "\r\n")
    } else {
        text.to_string()
    }
}

pub(super) fn is_ps1(file: &str) -> bool {
    file.ends_with(".ps1")
}

pub(super) fn strip_text(rules: &Rules, lang: Lang, ps1: bool, text: &str) -> (String, usize) {
    let a = analyse(rules, lang, ps1, text);
    let doomed: Vec<&Group> = a
        .groups
        .iter()
        .filter(|g| rules.required_by(lang, g).is_none())
        .collect();
    if doomed.is_empty() {
        return (text.to_string(), 0);
    }
    let lines: Vec<&[char]> = (0..a.starts.len())
        .map(|l| line_slice(&a.chars, &a.starts, l))
        .collect();
    let mut drop_line: HashSet<usize> = HashSet::new();
    let mut edits: HashMap<usize, Vec<(usize, usize)>> = HashMap::new();
    for g in doomed {
        for c in &g.members {
            if c.own_line {
                for l in c.first_line..=c.last_line {
                    drop_line.insert(l);
                }
                continue;
            }
            for (l, text) in lines
                .iter()
                .enumerate()
                .take(c.last_line + 1)
                .skip(c.first_line)
            {
                let line_start = a.starts[l];
                let from = c.start.max(line_start) - line_start;
                let to = c
                    .end
                    .min(line_start + text.len())
                    .saturating_sub(line_start);
                edits.entry(l).or_default().push((from, to));
            }
        }
    }
    let mut out: Vec<Vec<char>> = Vec::new();
    let mut removed = 0usize;
    let mut after_drop = false;
    for (l, line) in lines.iter().enumerate() {
        if drop_line.contains(&l) {
            removed += 1;
            after_drop = true;
            continue;
        }
        let mut current: Vec<char> = line.to_vec();
        if let Some(list) = edits.get(&l) {
            let mut list = list.clone();
            list.sort_by_key(|x| std::cmp::Reverse(x.0));
            for (from, to) in list {
                let from = from.min(current.len());
                let to = to.clamp(from, current.len());
                current.drain(from..to);
            }
            while matches!(current.last(), Some(' ') | Some('\t')) {
                current.pop();
            }
            if is_blank(&current) {
                removed += 1;
                after_drop = true;
                continue;
            }
        }
        if after_drop && is_blank(&current) {
            let hide = match out.last() {
                None => true,
                Some(prev) => {
                    is_blank(prev) || matches!(trim_end_js(prev).last(), Some('{' | '(' | '['))
                }
            };
            if hide {
                removed += 1;
                continue;
            }
        }
        if after_drop && matches!(trim_js(&current).first(), Some('}' | ')' | ']')) {
            while out.last().is_some_and(|prev| is_blank(prev)) {
                out.pop();
                removed += 1;
            }
        }
        after_drop = false;
        out.push(current);
    }
    let joined = out
        .iter()
        .map(|l| l.iter().collect::<String>())
        .collect::<Vec<_>>()
        .join("\n");
    (joined, removed)
}

pub(super) fn code_only(file: &str, text: &str) -> String {
    let chars: Vec<char> = text.chars().collect();
    let mut code: Vec<char> = Vec::with_capacity(chars.len());
    let mut at = 0usize;
    if let Some(lang) = language_of(file) {
        for r in raw_comments(&chars, lang, is_ps1(file)) {
            code.extend_from_slice(chars.get(at..r.start).unwrap_or(&[]));
            at = r.end;
        }
    }
    code.extend_from_slice(chars.get(at..).unwrap_or(&[]));
    let squeezed: Vec<char> = code.into_iter().filter(|&c| !is_js_space(c)).collect();
    let mut out = String::with_capacity(squeezed.len());
    for (i, &c) in squeezed.iter().enumerate() {
        if c == ',' && matches!(squeezed.get(i + 1), Some(')' | ']' | '}')) {
            continue;
        }
        out.push(c);
    }
    out
}
