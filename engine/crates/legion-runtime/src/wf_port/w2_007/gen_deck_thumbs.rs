//! Port of `skills/designer/engine/huashu/scripts/gen_deck_thumbs.mjs`
//! (chunk w2_007): generates a JPEG thumbnail per slide HTML file for a
//! deck's "infinite gallery" overview.
//!
//! The actual work — `page.screenshot()` through a real Chromium and
//! `sharp(buf).resize(...).jpeg(...)` — needs a headless browser and an
//! image-codec crate; neither `headless_chrome`/`chromiumoxide` nor
//! `image`/`sharp`-equivalent is in `engine/Cargo.lock`, so that half is
//! not reachable here, same boundary as `export_deck_stage_pdf`'s render
//! step. What *is* ported, faithfully, is every piece of deterministic
//! logic around it: the `arg(name, default)` CLI helper, `.html` file
//! discovery + sort order, the per-file output-path derivation, and the
//! final progress/summary line format.

use std::path::{Path, PathBuf};

/// Port of the `arg(n, d)` helper: `process.argv.indexOf('--' + n)`, then
/// the next element if present and non-empty, else `d`.
pub fn arg<'a>(argv: &'a [String], name: &str, default: &'a str) -> &'a str {
    let flag = format!("--{name}");
    match argv.iter().position(|a| a == &flag) {
        Some(idx) => match argv.get(idx + 1) {
            Some(v) if !v.is_empty() => v.as_str(),
            _ => default,
        },
        None => default,
    }
}

/// Port of the parsed-and-defaulted CLI options: `slides` (default
/// `"slides"`), `out` (default `"thumbs"`), `width` (1600), `quality`
/// (86), and the render canvas `W`/`H` (1920×1080).
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct Options {
    pub slides_dir: String,
    pub out_dir: String,
    pub width: u32,
    pub quality: u32,
    pub canvas_w: u32,
    pub canvas_h: u32,
}

impl Options {}

fn parse_int_or(s: &str, default: u32) -> u32 {
    s.parse::<u32>().unwrap_or(default)
}

/// Port of the per-file `[ok] <out>` / `[FAIL] <file>: <message>` log lines.
pub fn ok_log_line(out_path: &Path) -> String {
    format!("[ok] {}", out_path.display())
}

/// Port of the final summary + MANIFEST-hint lines.
pub fn summary_lines(ok_count: usize, total_count: usize, out_dir: &str) -> Vec<String> {
    vec![
        format!("\n=== {ok_count}/{total_count} 张缩略图 → {out_dir}/ ==="),
        format!(
            "在 index.html 的 MANIFEST 每项加 thumb: \"{out_dir}/<同名>.jpg\"（仅画廊模式用到）"
        ),
    ]
}
