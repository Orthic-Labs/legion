use super::baseline;
use super::list_line;
use super::model::{
    analyse, code_only, comments_of, from_lf, language_of, line_starts, strip_text, to_lf, Lang,
    Rules,
};

fn rules() -> Rules {
    Rules::new(&[]).unwrap()
}

fn found(lang: Lang, src: &str) -> Vec<String> {
    let chars: Vec<char> = src.chars().collect();
    let starts = line_starts(&chars);
    comments_of(&chars, &starts, lang, false)
        .into_iter()
        .map(|c| c.text)
        .collect()
}

fn found_ps1(src: &str) -> Vec<String> {
    let chars: Vec<char> = src.chars().collect();
    let starts = line_starts(&chars);
    comments_of(&chars, &starts, Lang::Hash, true)
        .into_iter()
        .map(|c| c.text)
        .collect()
}

fn yes(lang: Lang, src: &str) {
    assert_eq!(found(lang, src), vec!["// yes".to_string()], "{src}");
}

#[test]
fn rust_line_and_nested_block() {
    assert_eq!(
        found(Lang::Rust, "a // x\n/* b /* c */ d */ e"),
        vec!["// x".to_string(), "/* b /* c */ d */".to_string()]
    );
}

#[test]
fn rust_strings_and_raw_strings_hide_comment_markers() {
    yes(Lang::Rust, "let s = \"// no\"; // yes");
    yes(Lang::Rust, "let s = r#\"a \"// no\" b\"#; // yes");
    yes(Lang::Rust, "let s = br\"// no\"; // yes");
    yes(Lang::Rust, "let s = cr\"// no\"; // yes");
    yes(Lang::Rust, "let var = \"a\"; // yes");
}

#[test]
fn rust_lifetimes_and_char_literals() {
    yes(Lang::Rust, "let a: &'a str = \"'\"; // yes");
    yes(Lang::Rust, "let c = '\"'; // yes");
    yes(Lang::Rust, "let c = '\\''; // yes");
    yes(Lang::Rust, "let c = '\\n'; // yes");
}

#[test]
fn rust_non_ascii_positions() {
    yes(Lang::Rust, "let c = 'é'; let e = '😀'; // yes");
    yes(Lang::Rust, "let s = \"日本 // no 😀\"; // yes");
    let chars: Vec<char> = "let e = '😀'; // yes".chars().collect();
    let starts = line_starts(&chars);
    let c = comments_of(&chars, &starts, Lang::Rust, false);
    assert_eq!(c.len(), 1);
    assert_eq!(c[0].start, 13);
    assert_eq!(c[0].end, 19);
}

#[test]
fn swift_nested_blocks_raw_strings_and_interpolation() {
    assert_eq!(
        found(Lang::Swift, "/* a /* b */ c */ let x = 1"),
        vec!["/* a /* b */ c */".to_string()]
    );
    yes(Lang::Swift, "let a = #\"// no\"# // yes");
    yes(Lang::Swift, "let a = \"x\\(f(\"// no\"))y\" // yes");
    yes(Lang::Swift, "let a = \"\"\"\n// no\n\"\"\" // yes");
}

#[test]
fn kotlin_templates_chars_and_nesting() {
    yes(Lang::Kotlin, "val a = \"${\"// no\"}\" // yes");
    yes(Lang::Kotlin, "val c = '\\n' // yes");
    yes(Lang::Kotlin, "val q = '\"' // yes");
    yes(Lang::Kotlin, "val m = \"\"\"a // no\nb\"\"\" // yes");
    assert_eq!(
        found(Lang::Kotlin, "/* a /* b */ c */ val x = 1"),
        vec!["/* a /* b */ c */".to_string()]
    );
}

#[test]
fn js_regex_division_templates_and_flat_blocks() {
    yes(Lang::Js, "const a = b / c; // yes");
    yes(Lang::Js, "const r = /\\/\\/ no/g; // yes");
    yes(Lang::Js, "const r = /[//]/; // yes");
    yes(Lang::Js, "return /[//]/.test(x); // yes");
    yes(Lang::Js, "const t = `a ${ `b ${x} // no` } // no2`; // yes");
    yes(Lang::Js, "const s = 'a // no'; // yes");
    assert_eq!(
        found(Lang::Js, "/* a /* b */ c */"),
        vec!["/* a /* b */".to_string()]
    );
}

#[test]
fn c_char_literal_and_flat_blocks() {
    yes(Lang::C, "char q = '\"'; // yes");
    assert_eq!(
        found(Lang::C, "/* a /* b */ x"),
        vec!["/* a /* b */".to_string()]
    );
}

#[test]
fn hash_comments_need_whitespace_or_line_start() {
    assert_eq!(
        found(Lang::Hash, "echo \"a # b\" # yes\nx=a#b\necho $# \n"),
        vec!["# yes".to_string()]
    );
    assert_eq!(
        found(Lang::Hash, "#!/bin/sh\n# yes"),
        vec!["# yes".to_string()]
    );
    assert_eq!(found(Lang::Hash, "x\n#!y"), vec!["#!y".to_string()]);
}

#[test]
fn powershell_blocks() {
    assert_eq!(
        found_ps1("a\n<#\nblock # inside\n#>\nb # yes"),
        vec!["<#\nblock # inside\n#>".to_string(), "# yes".to_string()]
    );
}

#[test]
fn adjacent_own_line_comments_group_and_safety_opens_a_group() {
    let src = "// one\n// two\nlet x = 1; // trailing\n// SAFETY: a\n// SAFETY: b\nunsafe {}";
    let r = rules();
    let a = analyse(&r, Lang::Rust, false, src);
    assert_eq!(a.groups.len(), 4);
    assert_eq!(a.groups[0].text, "// one\n// two");
    assert_eq!(a.groups[0].first_line, 0);
    assert_eq!(a.groups[0].last_line, 1);
    assert_eq!(a.groups[0].next, "let x = 1; // trailing");
    assert_eq!(a.groups[1].text, "// trailing");
    assert!(!a.groups[1].own_line);
    assert_eq!(a.groups[2].text, "// SAFETY: a");
    assert_eq!(a.groups[3].text, "// SAFETY: b");
    assert_eq!(a.groups[3].next, "unsafe {}");
    assert!(r.required_by(Lang::Rust, &a.groups[0]).is_none());
    assert!(r.required_by(Lang::Rust, &a.groups[2]).is_some());
    assert!(r.required_by(Lang::Rust, &a.groups[3]).is_some());
    assert_eq!(a.lines, 3);
}

#[test]
fn a_plain_line_after_safety_joins_it() {
    let r = rules();
    let a = analyse(&r, Lang::Rust, false, "// SAFETY: a\n// more\nunsafe {}");
    assert_eq!(a.groups.len(), 1);
    assert_eq!(a.groups[0].text, "// SAFETY: a\n// more");
    assert!(r.required_by(Lang::Rust, &a.groups[0]).is_some());
}

#[test]
fn next_is_trimmed_and_cut_to_140_characters() {
    let r = rules();
    let src = format!("// c\n    {}", "x".repeat(200));
    let a = analyse(&r, Lang::Rust, false, &src);
    assert_eq!(a.groups[0].next, "x".repeat(140));
}

#[test]
fn required_comments_by_language() {
    let r = rules();
    let req = |lang: Lang, text: &str| {
        let a = analyse(&r, lang, false, text);
        a.groups
            .first()
            .map(|g| r.required_by(lang, g).is_some())
            .unwrap_or(false)
    };
    assert!(req(Lang::Rust, "// SAFETY: x"));
    assert!(req(Lang::Rust, "// safety note"));
    assert!(req(Lang::Rust, "/// # Safety"));
    assert!(!req(Lang::Rust, "// SAFETYX"));
    assert!(req(Lang::Rust, "// SAFETYé"));
    assert!(!req(Lang::Rust, "// plain"));
    assert!(req(Lang::Swift, "// swift-tools-version:5.9"));
    assert!(req(Lang::Swift, "// swiftlint:disable all"));
    assert!(req(Lang::Kotlin, "// ktlint-disable"));
    assert!(req(Lang::Js, "// @ts-expect-error x"));
    assert!(req(Lang::Js, "/** @param x */"));
    assert!(!req(Lang::Js, "// plain"));
    assert!(req(Lang::Hash, "# shellcheck disable=SC2086"));
    assert!(req(Lang::Hash, "#REQUIRES -Version 5"));
    assert!(!req(Lang::Rust, "// @ts-expect-error x"));
}

#[test]
fn strip_layout_drops_own_lines_trims_and_collapses_blanks() {
    let src = "fn a() {\n    // gone\n    let x = 1; // gone too\n    // SAFETY: keep\n    unsafe {}\n\n    // gone\n\n}";
    let (out, removed) = strip_text(&rules(), Lang::Rust, false, src);
    assert_eq!(
        out,
        "fn a() {\n    let x = 1;\n    // SAFETY: keep\n    unsafe {}\n}"
    );
    assert_eq!(removed, 4);
}

#[test]
fn strip_removes_an_inline_block_comment_in_place() {
    let (out, removed) = strip_text(&rules(), Lang::Rust, false, "let a = /* c */ 1;");
    assert_eq!(out, "let a =  1;");
    assert_eq!(removed, 0);
}

#[test]
fn strip_leaves_a_file_with_only_required_comments_untouched() {
    let src = "// SAFETY: keep\nunsafe {}\n";
    let (out, removed) = strip_text(&rules(), Lang::Rust, false, src);
    assert_eq!(out, src);
    assert_eq!(removed, 0);
}

#[test]
fn crlf_round_trips() {
    let (lf, crlf) = to_lf("a\r\nb\r\n");
    assert!(crlf);
    assert_eq!(lf, "a\nb\n");
    assert_eq!(from_lf(&lf, crlf), "a\r\nb\r\n");
    let (same, flat) = to_lf("a\nb\n");
    assert!(!flat);
    assert_eq!(from_lf(&same, flat), "a\nb\n");
}

#[test]
fn code_only_ignores_comments_whitespace_and_trailing_commas() {
    let a = "fn f() {\n    // note\n    g(1, 2,); // t\n}\n";
    let b = "fn f() {\n    g(1, 2);\n}\n";
    let c = "fn f() {\n    g(1, 3);\n}\n";
    assert_eq!(code_only("x.rs", a), "fnf(){g(1,2);}");
    assert_eq!(code_only("x.rs", a), code_only("x.rs", b));
    assert_ne!(code_only("x.rs", a), code_only("x.rs", c));
    assert_eq!(code_only("x.rs", "g(1,,)"), "g(1,)");
}

#[test]
fn language_map() {
    assert_eq!(language_of("a.TS"), Some(Lang::Js));
    assert_eq!(language_of("a/b.kts"), Some(Lang::Kotlin));
    assert_eq!(language_of("a.mm"), Some(Lang::C));
    assert_eq!(language_of("a.ps1"), Some(Lang::Hash));
    assert_eq!(language_of("Makefile"), None);
    assert_eq!(language_of("dir.d/file"), None);
}

#[test]
fn outside_patterns() {
    let r = Rules::new(&["^gen/".to_string()]).unwrap();
    assert!(r.is_outside("mac/Notch/Sources/Vendor/x.swift"));
    assert!(r.is_outside("Vendor/x.swift"));
    assert!(r.is_outside("third_party/x.c"));
    assert!(!r.is_outside("a/third_party/x.c"));
    assert!(r.is_outside("a/vendor/x.js"));
    assert!(r.is_outside("web/node_modules/x.js"));
    assert!(r.is_outside("gen/a.rs"));
    assert!(!r.is_outside("src/gen/a.rs"));
    assert!(!rules().is_outside("gen/a.rs"));
}

#[test]
fn bad_outside_pattern_is_refused() {
    assert!(Rules::new(&["(".to_string()]).is_err());
}

#[test]
fn baseline_matches_the_javascript_format() {
    let files = vec![("b.rs".to_string(), 2usize), ("a.rs".to_string(), 1usize)];
    assert_eq!(
        baseline::render(3, &files, None).unwrap(),
        "{\n \"rule\": \"no comments in code; a number here may only fall\",\n \"total\": 3,\n \"files\": {\n  \"a.rs\": 1,\n  \"b.rs\": 2\n }\n}\n"
    );
    assert_eq!(
        baseline::render(0, &[], None).unwrap(),
        "{\n \"rule\": \"no comments in code; a number here may only fall\",\n \"total\": 0,\n \"files\": {}\n}\n"
    );
}

#[test]
fn baseline_keeps_the_outside_list() {
    let files = vec![("a.rs".to_string(), 1usize)];
    let outside = vec!["^gen/".to_string()];
    assert_eq!(
        baseline::render(1, &files, Some(&outside)).unwrap(),
        "{\n \"rule\": \"no comments in code; a number here may only fall\",\n \"total\": 1,\n \"files\": {\n  \"a.rs\": 1\n },\n \"outside\": [\n  \"^gen/\"\n ]\n}\n"
    );
}

#[test]
fn list_line_fields_are_in_order() {
    let r = rules();
    let a = analyse(&r, Lang::Rust, false, "// x\nfn a() {}");
    let line = list_line("a.rs", &a.groups[0], None).unwrap();
    assert_eq!(
        line,
        "{\"id\":\"a.rs:1\",\"lines\":1,\"ownLine\":true,\"required\":null,\"text\":\"// x\",\"next\":\"fn a() {}\"}"
    );
    let safety = analyse(&r, Lang::Rust, false, "// SAFETY: a\nunsafe {}");
    let why = r.required_by(Lang::Rust, &safety.groups[0]);
    let line = list_line("a.rs", &safety.groups[0], why).unwrap();
    assert!(line
        .contains("\"required\":\"clippy::undocumented_unsafe_blocks is denied in five crates\""));
}

#[test]
fn clap_doc_comments_are_required_only_on_clap_items() {
    let r = rules();
    let why = Some("clap derive prints the doc comment as --help text");
    let src = "#[derive(Parser)]\nstruct Cli {\n    /// Root folder.\n    root: String,\n    // plain\n    //// banner\n}\n\n/// Adds.\nfn add() {}\n";
    let a = analyse(&r, Lang::Rust, false, src);
    assert_eq!(a.groups.len(), 3);
    assert_eq!(r.required_by(Lang::Rust, &a.groups[0]), why);
    assert!(r.required_by(Lang::Rust, &a.groups[1]).is_none());
    assert!(r.required_by(Lang::Rust, &a.groups[2]).is_none());
    assert_eq!(a.lines, 3);
    let (out, removed) = strip_text(&r, Lang::Rust, false, src);
    assert!(out.contains("/// Root folder."));
    assert!(!out.contains("/// Adds."));
    assert!(removed >= 3);
    let above = analyse(
        &r,
        Lang::Rust,
        false,
        "/// The CLI.\n#[command(name = \"x\")]\n#[derive(Debug, Parser)]\nstruct Cli {\n}\n",
    );
    assert_eq!(r.required_by(Lang::Rust, &above.groups[0]), why);
    let unit = analyse(
        &r,
        Lang::Rust,
        false,
        "/// Unit.\n#[derive(Parser)]\nstruct Unit;\n",
    );
    assert!(r.required_by(Lang::Rust, &unit.groups[0]).is_none());
    let schema = analyse(
        &r,
        Lang::Rust,
        false,
        "#[derive(Debug, JsonSchema)]\nstruct Row {\n    /// A cell.\n    cell: u8,\n}\n",
    );
    assert!(r.required_by(Lang::Rust, &schema.groups[0]).is_none());
    let plain = analyse(&r, Lang::Rust, false, "/// Adds.\nfn add() {}\n");
    assert!(r.required_by(Lang::Rust, &plain.groups[0]).is_none());
}
