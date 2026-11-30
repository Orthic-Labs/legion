use super::model::Lang;

#[derive(Clone, Copy, Debug)]
pub(super) struct Raw {
    pub start: usize,
    pub end: usize,
    pub block: bool,
}

pub(super) fn is_js_space(c: char) -> bool {
    matches!(
        c,
        '\t' | '\n'
            | '\u{b}'
            | '\u{c}'
            | '\r'
            | ' '
            | '\u{a0}'
            | '\u{1680}'
            | '\u{2000}'..='\u{200a}'
            | '\u{2028}'
            | '\u{2029}'
            | '\u{202f}'
            | '\u{205f}'
            | '\u{3000}'
            | '\u{feff}'
    )
}

pub(super) fn is_word(c: Option<char>) -> bool {
    matches!(c, Some(x) if x.is_ascii_alphanumeric() || x == '_')
}

fn get(s: &[char], i: isize) -> Option<char> {
    usize::try_from(i).ok().and_then(|u| s.get(u).copied())
}

fn at(s: &[char], i: usize) -> Option<char> {
    s.get(i).copied()
}

pub(super) fn line_end(s: &[char], i: usize) -> usize {
    match s.get(i..) {
        Some(rest) => rest
            .iter()
            .position(|&c| c == '\n')
            .map_or(s.len(), |p| i + p),
        None => s.len(),
    }
}

fn find_seq(s: &[char], pat: &[char], from: usize) -> Option<usize> {
    if pat.is_empty() {
        return Some(from.min(s.len()));
    }
    s.get(from..)?
        .windows(pat.len())
        .position(|w| w == pat)
        .map(|p| p + from)
}

fn starts_with_at(s: &[char], pat: &[char], i: usize) -> bool {
    match s.get(i..i + pat.len()) {
        Some(w) => w == pat,
        None => false,
    }
}

fn nested_block_end(s: &[char], i: usize, nested: bool) -> usize {
    let mut depth = 1;
    let mut j = i + 2;
    while j < s.len() && depth > 0 {
        if nested && s[j] == '/' && at(s, j + 1) == Some('*') {
            depth += 1;
            j += 2;
        } else if s[j] == '*' && at(s, j + 1) == Some('/') {
            depth -= 1;
            j += 2;
        } else {
            j += 1;
        }
    }
    j
}

fn quoted_end(s: &[char], i: usize, quote: char) -> usize {
    let mut j = i + 1;
    while j < s.len() {
        if s[j] == '\\' {
            j += 2;
        } else if s[j] == quote {
            return j + 1;
        } else {
            j += 1;
        }
    }
    s.len()
}

pub(super) fn lex_rust(s: &[char]) -> Vec<Raw> {
    let mut out = Vec::new();
    let mut i = 0usize;
    while i < s.len() {
        let c = s[i];
        let d = at(s, i + 1);
        if c == '/' && d == Some('/') {
            let e = line_end(s, i);
            out.push(Raw {
                start: i,
                end: e,
                block: false,
            });
            i = e;
            continue;
        }
        if c == '/' && d == Some('*') {
            let e = nested_block_end(s, i, true);
            out.push(Raw {
                start: i,
                end: e,
                block: true,
            });
            i = e;
            continue;
        }
        if c == '"' {
            i = quoted_end(s, i, '"');
            continue;
        }
        if c == 'r' {
            let mut p = i as isize - 1;
            if matches!(get(s, p), Some('b') | Some('c')) {
                p -= 1;
            }
            if !is_word(get(s, p)) {
                let mut k = i + 1;
                let mut hashes = 0usize;
                while at(s, k) == Some('#') {
                    hashes += 1;
                    k += 1;
                }
                if at(s, k) == Some('"') {
                    let mut close = vec!['"'];
                    close.extend(std::iter::repeat_n('#', hashes));
                    i = match find_seq(s, &close, k + 1) {
                        Some(e) => e + close.len(),
                        None => s.len(),
                    };
                    continue;
                }
            }
        }
        if c == '\'' {
            if d == Some('\\') {
                let mut j = i + 3;
                while j < s.len() && s[j] != '\'' {
                    j += 1;
                }
                i = j + 1;
                continue;
            }
            if at(s, i + 2) == Some('\'') {
                i += 3;
                continue;
            }
            i += 1;
            continue;
        }
        i += 1;
    }
    out
}

#[derive(Clone, Copy, PartialEq, Eq)]
enum Mode {
    Code,
    Str,
    Tmpl,
}

#[derive(Clone, Copy)]
struct Frame {
    mode: Mode,
    interp: bool,
    open: char,
    close: char,
    depth: i32,
    hashes: usize,
    multi: bool,
}

impl Frame {
    fn code() -> Self {
        Self {
            mode: Mode::Code,
            interp: false,
            open: '\0',
            close: '\0',
            depth: 0,
            hashes: 0,
            multi: false,
        }
    }

    fn interp(open: char, close: char) -> Self {
        Self {
            mode: Mode::Code,
            interp: true,
            open,
            close,
            depth: 1,
            hashes: 0,
            multi: false,
        }
    }

    fn string(hashes: usize, multi: bool) -> Self {
        Self {
            mode: Mode::Str,
            interp: false,
            open: '\0',
            close: '\0',
            depth: 0,
            hashes,
            multi,
        }
    }

    fn tmpl() -> Self {
        Self {
            mode: Mode::Tmpl,
            interp: false,
            open: '\0',
            close: '\0',
            depth: 0,
            hashes: 0,
            multi: false,
        }
    }
}

const REGEX_AFTER: &[&str] = &[
    "return",
    "typeof",
    "instanceof",
    "in",
    "of",
    "new",
    "delete",
    "void",
    "throw",
    "case",
    "do",
    "else",
    "yield",
    "await",
];

const REGEX_PUNCT: &str = "(,=:[!&|?{};+-*%>~^";

fn string_token() -> Option<String> {
    Some("\"".to_string())
}

pub(super) fn lex_framed(s: &[char], lang: Lang) -> Vec<Raw> {
    let mut out = Vec::new();
    let mut stack = vec![Frame::code()];
    let mut i = 0usize;
    let mut last: Option<String> = None;
    while i < s.len() {
        let top = match stack.last() {
            Some(t) => *t,
            None => break,
        };
        let c = s[i];
        let d = at(s, i + 1);
        if top.mode == Mode::Str {
            let hashes: Vec<char> = std::iter::repeat_n('#', top.hashes).collect();
            let closes = if top.multi {
                let mut close = vec!['"', '"', '"'];
                close.extend(hashes.iter().copied());
                starts_with_at(s, &close, i)
            } else {
                c == '"' && starts_with_at(s, &hashes, i + 1)
            };
            if closes {
                stack.pop();
                i += (if top.multi { 3 } else { 1 }) + top.hashes;
                last = string_token();
                continue;
            }
            if lang == Lang::Swift && c == '\\' && starts_with_at(s, &hashes, i + 1) {
                let after = i + 1 + top.hashes;
                if at(s, after) == Some('(') {
                    stack.push(Frame::interp('(', ')'));
                    i = after + 1;
                    continue;
                }
                i = after + 1;
                continue;
            }
            if lang == Lang::Kotlin {
                if !top.multi && c == '\\' {
                    i += 2;
                    continue;
                }
                if c == '$' && d == Some('{') {
                    stack.push(Frame::interp('{', '}'));
                    i += 2;
                    continue;
                }
            }
            if !top.multi && c == '\n' {
                stack.pop();
                continue;
            }
            i += 1;
            continue;
        }
        if top.mode == Mode::Tmpl {
            if c == '\\' {
                i += 2;
                continue;
            }
            if c == '`' {
                stack.pop();
                i += 1;
                last = string_token();
                continue;
            }
            if c == '$' && d == Some('{') {
                stack.push(Frame::interp('{', '}'));
                i += 2;
                continue;
            }
            i += 1;
            continue;
        }
        if c == '/' && d == Some('/') {
            let e = line_end(s, i);
            out.push(Raw {
                start: i,
                end: e,
                block: false,
            });
            i = e;
            continue;
        }
        if c == '/' && d == Some('*') {
            let e = nested_block_end(s, i, lang != Lang::Js && lang != Lang::C);
            out.push(Raw {
                start: i,
                end: e,
                block: true,
            });
            i = e;
            continue;
        }
        if lang == Lang::Swift {
            let mut k = i;
            let mut hashes = 0usize;
            while at(s, k) == Some('#') {
                hashes += 1;
                k += 1;
            }
            if at(s, k) == Some('"') && (hashes == 0 || !is_word(get(s, i as isize - 1))) {
                let multi = starts_with_at(s, &['"', '"', '"'], k);
                stack.push(Frame::string(hashes, multi));
                i = k + if multi { 3 } else { 1 };
                continue;
            }
        }
        if lang == Lang::Kotlin && c == '"' {
            let multi = starts_with_at(s, &['"', '"', '"'], i);
            stack.push(Frame::string(0, multi));
            i += if multi { 3 } else { 1 };
            continue;
        }
        if lang == Lang::Kotlin && c == '\'' {
            if d == Some('\\') {
                let mut j = i + 3;
                while j < s.len() && s[j] != '\'' {
                    j += 1;
                }
                i = j + 1;
                continue;
            }
            i += 3;
            continue;
        }
        if lang == Lang::Js || lang == Lang::C {
            if c == '"' || c == '\'' {
                i = quoted_end(s, i, c).min(line_end(s, i) + 1);
                last = string_token();
                continue;
            }
            if lang == Lang::Js && c == '`' {
                stack.push(Frame::tmpl());
                i += 1;
                continue;
            }
            if lang == Lang::Js && c == '/' {
                let allowed = match &last {
                    None => true,
                    Some(l) => {
                        REGEX_AFTER.contains(&l.as_str())
                            || (l.chars().count() == 1 && REGEX_PUNCT.contains(l.as_str()))
                    }
                };
                if allowed {
                    let mut j = i + 1;
                    let mut in_class = false;
                    let mut closed = false;
                    while j < s.len() && s[j] != '\n' {
                        if s[j] == '\\' {
                            j += 2;
                            continue;
                        }
                        if s[j] == '[' {
                            in_class = true;
                        } else if s[j] == ']' {
                            in_class = false;
                        } else if s[j] == '/' && !in_class {
                            closed = true;
                            break;
                        }
                        j += 1;
                    }
                    if closed {
                        i = j + 1;
                        while is_word(at(s, i)) {
                            i += 1;
                        }
                        last = string_token();
                        continue;
                    }
                }
            }
        }
        if top.interp {
            if c == top.open {
                if let Some(frame) = stack.last_mut() {
                    frame.depth += 1;
                }
            } else if c == top.close {
                let depth = top.depth - 1;
                if depth == 0 {
                    stack.pop();
                    i += 1;
                    continue;
                }
                if let Some(frame) = stack.last_mut() {
                    frame.depth = depth;
                }
            }
        }
        if is_word(Some(c)) {
            let mut j = i;
            while is_word(at(s, j)) {
                j += 1;
            }
            last = Some(s[i..j].iter().collect());
            i = j;
            continue;
        }
        if !is_js_space(c) {
            last = Some(c.to_string());
        }
        i += 1;
    }
    out
}

pub(super) fn lex_hash(s: &[char], ps1: bool) -> Vec<Raw> {
    let mut out = Vec::new();
    let mut offset = 0usize;
    let mut in_block = false;
    let mut block_start = 0usize;
    let close_block = ['#', '>'];
    let open_block = ['<', '#'];
    for (index, line) in s.split(|&c| c == '\n').enumerate() {
        if ps1 {
            if in_block {
                if let Some(e) = find_seq(line, &close_block, 0) {
                    out.push(Raw {
                        start: block_start,
                        end: offset + e + 2,
                        block: true,
                    });
                    in_block = false;
                }
                offset += line.len() + 1;
                continue;
            }
            if let Some(b) = find_seq(line, &open_block, 0) {
                if find_seq(line, &close_block, b).is_none() {
                    in_block = true;
                    block_start = offset + b;
                    offset += line.len() + 1;
                    continue;
                }
            }
        }
        let mut quote: Option<char> = None;
        let mut k = 0usize;
        while k < line.len() {
            let c = line[k];
            if let Some(q) = quote {
                if c == '\\' && q == '"' {
                    k += 1;
                } else if c == q {
                    quote = None;
                }
                k += 1;
                continue;
            }
            if c == '"' || c == '\'' {
                quote = Some(c);
                k += 1;
                continue;
            }
            if c == '#' && (k == 0 || is_js_space(line[k - 1])) {
                let shebang = index == 0 && starts_with_at(line, &['#', '!'], 0);
                if !shebang {
                    out.push(Raw {
                        start: offset + k,
                        end: offset + line.len(),
                        block: false,
                    });
                }
                break;
            }
            k += 1;
        }
        offset += line.len() + 1;
    }
    out
}
