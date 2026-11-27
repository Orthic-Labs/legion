//! Compiles every literal passed to `legion_pattern::regex` in the engine.

use std::fs;
use std::path::{Path, PathBuf};

fn rust_files(dir: &Path, out: &mut Vec<PathBuf>) {
    for entry in fs::read_dir(dir).expect("read engine directory") {
        let path = entry.expect("directory entry").path();
        let name = path
            .file_name()
            .and_then(|name| name.to_str())
            .unwrap_or("");
        if path.is_dir() {
            if name != "target" && name != ".git" {
                rust_files(&path, out);
            }
        } else if name.ends_with(".rs") {
            out.push(path);
        }
    }
}

/// The literal starting at `text`, as (pattern, bytes consumed).
fn literal(text: &str) -> Option<(String, usize)> {
    let bytes = text.as_bytes();
    if bytes.first() == Some(&b'r') {
        let hashes = bytes[1..].iter().take_while(|byte| **byte == b'#').count();
        if bytes.get(1 + hashes) != Some(&b'"') {
            return None;
        }
        let start = 2 + hashes;
        let close = format!("\"{}", "#".repeat(hashes));
        let end = text[start..].find(&close)?;
        return Some((
            text[start..start + end].to_owned(),
            start + end + close.len(),
        ));
    }
    if bytes.first() != Some(&b'"') {
        return None;
    }
    let mut out = String::new();
    let mut chars = text[1..].char_indices();
    while let Some((index, ch)) = chars.next() {
        match ch {
            '"' => return Some((out, index + 2)),
            '\\' => match chars.next()?.1 {
                'n' => out.push('\n'),
                'r' => out.push('\r'),
                't' => out.push('\t'),
                '0' => out.push('\0'),
                '\\' => out.push('\\'),
                '"' => out.push('"'),
                '\'' => out.push('\''),
                'x' => {
                    let hi = chars.next()?.1;
                    let lo = chars.next()?.1;
                    let value = u8::from_str_radix(&format!("{hi}{lo}"), 16).ok()?;
                    out.push(value as char);
                }
                'u' => {
                    let mut digits = String::new();
                    chars.next()?;
                    for (_, digit) in chars.by_ref() {
                        if digit == '}' {
                            break;
                        }
                        digits.push(digit);
                    }
                    out.push(char::from_u32(u32::from_str_radix(&digits, 16).ok()?)?);
                }
                '\n' => {
                    while let Some((_, next)) = chars.clone().next() {
                        if next.is_whitespace() {
                            chars.next();
                        } else {
                            break;
                        }
                    }
                }
                other => {
                    out.push('\\');
                    out.push(other);
                }
            },
            other => out.push(other),
        }
    }
    None
}

/// The pattern an argument spells: one string literal, or `concat!` of string literals.
fn pattern_argument(argument: &str) -> Option<String> {
    let Some(mut rest) = argument.strip_prefix("concat!(") else {
        return literal(argument).map(|(pattern, _)| pattern);
    };
    let mut joined = String::new();
    loop {
        rest = rest.trim_start();
        if rest.starts_with(')') {
            return Some(joined);
        }
        let (piece, used) = literal(rest)?;
        joined.push_str(&piece);
        rest = rest[used..].trim_start();
        rest = rest.strip_prefix(',').unwrap_or(rest);
    }
}

#[test]
fn every_literal_pattern_compiles() {
    let engine = Path::new(env!("CARGO_MANIFEST_DIR")).join("../..");
    let mut files = Vec::new();
    rust_files(&engine, &mut files);
    // `lazy_re!(name, "pattern")` forwards its second argument to `legion_pattern::regex`;
    // `suite_re!("pattern")` (legion-audit security suite) forwards its only argument.
    let calls = [
        ("legion_pattern::regex(", false),
        ("lazy_re!(", true),
        ("suite_re!(", false),
    ];
    let mut checked = 0usize;
    let mut failures = Vec::new();
    for file in files {
        if file.ends_with("legion-pattern/tests/patterns.rs") {
            continue;
        }
        let text = fs::read_to_string(&file).expect("read source file");
        for (call, named) in calls {
            let mut offset = 0;
            while let Some(found) = text[offset..].find(call) {
                let start = offset + found + call.len();
                offset = start;
                let mut argument = text[start..].trim_start();
                if named {
                    let Some((_, after_name)) = argument.split_once(',') else {
                        continue;
                    };
                    argument = after_name.trim_start();
                }
                if argument.starts_with('$') {
                    // A macro definition forwarding its own argument; the macro's call sites are checked.
                    continue;
                }
                let Some(pattern) = pattern_argument(argument) else {
                    failures.push(format!(
                        "{}: argument is not a string literal",
                        file.display()
                    ));
                    continue;
                };
                checked += 1;
                if let Err(error) = regex::Regex::new(&pattern) {
                    failures.push(format!("{}: {pattern:?}: {error}", file.display()));
                }
            }
        }
    }
    assert!(
        failures.is_empty(),
        "invalid patterns:\n{}",
        failures.join("\n")
    );
    assert!(
        checked > 0,
        "no literal patterns were found; the scan is broken"
    );
}
