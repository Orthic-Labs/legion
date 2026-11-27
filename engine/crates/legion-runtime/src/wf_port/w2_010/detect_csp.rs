//! Port of `skills/designer/engine/scripts/detect-csp.mjs`: scan a project
//! tree for Content-Security-Policy signals and classify the shape so the
//! agent knows which patch template to propose. Mechanical (regex over file
//! contents) — no network, no dev server, no JS evaluation.
//!
//! Shapes are named by patch mechanism, not framework origin; see the
//! module-level doc comment in the source `.mjs` file for the full
//! rationale. Priority on multiple hits: append-arrays > append-string >
//! middleware > meta-tag.

use std::fs::{self, File};
use std::io::Read;
use std::path::{Path, PathBuf};

use regex::Regex;

const MAX_DEPTH: u32 = 6;
const MAX_READ_BYTES: usize = 64 * 1024;

fn skip_dirs() -> &'static [&'static str] {
    &[
        "node_modules",
        ".git",
        ".next",
        ".turbo",
        ".svelte-kit",
        ".nuxt",
        ".astro",
        "dist",
        "build",
        "out",
        ".vercel",
    ]
}

fn scan_exts() -> &'static [&'static str] {
    &["js", "mjs", "cjs", "ts", "mts", "cts", "tsx", "jsx"]
}

fn layout_exts() -> &'static [&'static str] {
    &["tsx", "jsx", "astro", "vue", "svelte", "html"]
}

#[derive(Debug, Clone, PartialEq, Eq)]
pub enum CspShape {
    AppendArrays,
    AppendString,
    Middleware,
    MetaTag,
}

impl CspShape {
    pub fn as_str(&self) -> &'static str {
        match self {
            CspShape::AppendArrays => "append-arrays",
            CspShape::AppendString => "append-string",
            CspShape::Middleware => "middleware",
            CspShape::MetaTag => "meta-tag",
        }
    }
}

#[derive(Debug, Clone)]
pub struct CspDetection {
    pub shape: Option<CspShape>,
    pub signals: Vec<String>,
}

struct Hits {
    append_arrays: Vec<String>,
    append_string: Vec<String>,
    middleware: Vec<String>,
    meta_tag: Vec<String>,
}

pub fn detect_csp(cwd: &Path) -> CspDetection {
    let monorepo_helper_signals: Vec<Regex> = vec![
        legion_pattern::regex(r"\bbuildCSPConfig\b"),
        legion_pattern::regex(r"\bbuildSecurityHeaders\b"),
        legion_pattern::regex(r"\badditionalScriptSrc\b"),
        legion_pattern::regex(r"\badditionalConnectSrc\b"),
        legion_pattern::regex(r"\bcreateBaseNextConfig\b"),
    ];
    let sveltekit_csp_signals: Vec<Regex> = vec![
        legion_pattern::regex(r"\bkit\s*:"),
        legion_pattern::regex(r"\bcsp\s*:"),
        legion_pattern::regex(r"\bdirectives\s*:"),
    ];
    let nuxt_security_signals: Vec<Regex> = vec![
        legion_pattern::regex(r#"['"]nuxt-security['"]"#),
        legion_pattern::regex(r"\bcontentSecurityPolicy\b"),
    ];
    let inline_header_signals: Vec<Regex> = vec![
        legion_pattern::regex(r#"(?i)["']Content-Security-Policy["']"#),
        legion_pattern::regex(r"\bscript-src\b"),
        legion_pattern::regex(r"\bconnect-src\b"),
    ];
    let svelte_config_re = legion_pattern::regex(r"(^|/)svelte\.config\.");
    let nuxt_config_re = legion_pattern::regex(r"(^|/)nuxt\.config\.");
    let monorepo_path_re =
        legion_pattern::regex(r"packages/[^/]+/src/.*(config|next-config|security)");
    let config_ext_re = legion_pattern::regex(r"(^|/)(next|nuxt|vite|astro|svelte)\.config\.");
    let middleware_hint =
        legion_pattern::regex(r#"(?i)headers\.set\(\s*["']Content-Security-Policy["']"#);
    let meta_tag_hint =
        legion_pattern::regex(r#"(?i)http-equiv\s*=\s*["']Content-Security-Policy["']"#);

    let mut hits = Hits {
        append_arrays: vec![],
        append_string: vec![],
        middleware: vec![],
        meta_tag: vec![],
    };

    walk(cwd, cwd, 0, &mut |abs_path: &Path,
                            rel_path: &str,
                            body: &str| {
        let ext = abs_path
            .extension()
            .map(|e| e.to_string_lossy().to_lowercase())
            .unwrap_or_default();
        let base = abs_path
            .file_name()
            .map(|n| n.to_string_lossy().to_lowercase())
            .unwrap_or_default();
        // === append-arrays candidates ===
        if scan_exts().contains(&ext.as_str())
            && monorepo_path_re.is_match(rel_path)
            && monorepo_helper_signals.iter().any(|re| re.is_match(body))
        {
            hits.append_arrays.push(rel_path.to_string());
            return;
        }

        if scan_exts().contains(&ext.as_str())
            && svelte_config_re.is_match(rel_path)
            && sveltekit_csp_signals.iter().all(|re| re.is_match(body))
        {
            hits.append_arrays.push(rel_path.to_string());
            return;
        }

        if scan_exts().contains(&ext.as_str())
            && nuxt_config_re.is_match(rel_path)
            && nuxt_security_signals.iter().all(|re| re.is_match(body))
        {
            hits.append_arrays.push(rel_path.to_string());
            return;
        }

        // === append-string candidates ===
        if scan_exts().contains(&ext.as_str())
            && config_ext_re.is_match(rel_path)
            && inline_header_signals.iter().all(|re| re.is_match(body))
        {
            hits.append_string.push(rel_path.to_string());
            return;
        }

        // === detect-only shapes ===
        if (base == "middleware.ts" || base == "middleware.js" || base == "middleware.mjs")
            && middleware_hint.is_match(body)
        {
            hits.middleware.push(rel_path.to_string());
        }

        if layout_exts().contains(&ext.as_str()) && meta_tag_hint.is_match(body) {
            hits.meta_tag.push(rel_path.to_string());
        }
    });

    if !hits.append_arrays.is_empty() {
        return CspDetection {
            shape: Some(CspShape::AppendArrays),
            signals: hits.append_arrays,
        };
    }
    if !hits.append_string.is_empty() {
        return CspDetection {
            shape: Some(CspShape::AppendString),
            signals: hits.append_string,
        };
    }
    if !hits.middleware.is_empty() {
        return CspDetection {
            shape: Some(CspShape::Middleware),
            signals: hits.middleware,
        };
    }
    if !hits.meta_tag.is_empty() {
        return CspDetection {
            shape: Some(CspShape::MetaTag),
            signals: hits.meta_tag,
        };
    }
    CspDetection {
        shape: None,
        signals: vec![],
    }
}

fn walk(root: &Path, dir: &Path, depth: u32, visit: &mut dyn FnMut(&Path, &str, &str)) {
    if depth > MAX_DEPTH {
        return;
    }
    let entries = match fs::read_dir(dir) {
        Ok(e) => e,
        Err(_) => return,
    };
    let mut entries: Vec<PathBuf> = entries.flatten().map(|e| e.path()).collect();
    entries.sort();
    for abs in entries {
        let file_name = abs
            .file_name()
            .map(|n| n.to_string_lossy().to_string())
            .unwrap_or_default();
        if abs.is_dir() {
            if skip_dirs().contains(&file_name.as_str()) {
                continue;
            }
            walk(root, &abs, depth + 1, visit);
            continue;
        }
        if !abs.is_file() {
            continue;
        }
        let ext = abs
            .extension()
            .map(|e| e.to_string_lossy().to_lowercase())
            .unwrap_or_default();
        if !scan_exts().contains(&ext.as_str()) && !layout_exts().contains(&ext.as_str()) {
            continue;
        }
        let body = match read_head(&abs, MAX_READ_BYTES) {
            Some(b) => b,
            None => continue,
        };
        let rel_path = pathdiff_posix(root, &abs);
        visit(&abs, &rel_path, &body);
    }
}

fn read_head(path: &Path, max_bytes: usize) -> Option<String> {
    let mut file = File::open(path).ok()?;
    let mut buf = vec![0u8; max_bytes];
    let mut total = 0usize;
    loop {
        let n = file.read(&mut buf[total..]).ok()?;
        if n == 0 {
            break;
        }
        total += n;
        if total >= max_bytes {
            break;
        }
    }
    buf.truncate(total);
    Some(String::from_utf8_lossy(&buf).to_string())
}

fn pathdiff_posix(root: &Path, abs: &Path) -> String {
    let rel = abs.strip_prefix(root).unwrap_or(abs);
    rel.components()
        .map(|c| c.as_os_str().to_string_lossy().to_string())
        .collect::<Vec<_>>()
        .join("/")
}
