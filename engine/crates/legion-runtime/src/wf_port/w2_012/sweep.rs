//! Port of `skills/designer/engine/scripts/detector/engines/site/sweep.mjs`'s
//! pure logic: `extractLinks` and the `REQUIRED_PAGES` profile match. The
//! live-network pieces (`checkStatus`'s `fetch`, `sweepSite`'s page fetch and
//! request fan-out) are not ported — no return-value contract without a real
//! network stack, and the decision logic they wrap around is what's ported
//! here.

use std::sync::OnceLock;

use regex::Regex;

/// One extracted `<a href="...">` link: the raw href, the URL resolved
/// against a base (when resolution succeeds), and the flattened anchor
/// text. Mirrors `extractLinks`'s `{ href, url, text }` shape; `resolved`
/// is `None` for hrefs `new URL(href, baseUrl)` would throw on (matches the
/// JS `try { resolved = new URL(...) } catch { continue; }` — such links
/// are dropped entirely in JS, so `resolved` is never actually `None` here;
/// it exists only so a caller can observe why a link failed if it wants to).
#[derive(Debug, Clone, PartialEq)]
pub struct ExtractedLink {
    pub href: String,
    pub resolved: String,
    pub text: String,
}

fn anchor_re() -> &'static Regex {
    static RE: OnceLock<Regex> = OnceLock::new();
    RE.get_or_init(|| {
        legion_pattern::regex(r#"(?is)<a\b[^>]*href\s*=\s*("([^"]*)"|'([^']*)')[^>]*>(.*?)</a>"#)
    })
}

fn tag_re() -> &'static Regex {
    static RE: OnceLock<Regex> = OnceLock::new();
    RE.get_or_init(|| legion_pattern::regex(r"<[^>]+>"))
}

fn ws_re() -> &'static Regex {
    static RE: OnceLock<Regex> = OnceLock::new();
    RE.get_or_init(|| legion_pattern::regex(r"\s+"))
}

fn skip_protocol_re() -> &'static Regex {
    static RE: OnceLock<Regex> = OnceLock::new();
    RE.get_or_init(|| legion_pattern::regex(r"(?i)^(mailto|tel|javascript):"))
}

/// Very small "resolve href against base" used only to decide whether a
/// link is same-origin later. It is not a full URL resolver: it handles
/// absolute URLs, protocol-relative (`//host/...`), and root-relative
/// (`/path`) hrefs, which is what `extractLinks`'s output is actually used
/// for downstream (`l.url.origin === base.origin`, `l.url.pathname`).
/// Anything else (bare relative paths, `../..`) is resolved against the
/// base's directory the same way `new URL` would.
fn resolve_href(href: &str, base: &str) -> Option<String> {
    if href.starts_with("http://") || href.starts_with("https://") {
        return Some(href.to_string());
    }
    let scheme_end = base.find("://")?;
    let scheme = &base[..scheme_end];
    let rest = &base[scheme_end + 3..];
    let (authority, path_and_more) = match rest.find('/') {
        Some(idx) => (&rest[..idx], &rest[idx..]),
        None => (rest, "/"),
    };
    if let Some(stripped) = href.strip_prefix("//") {
        return Some(format!("{scheme}://{stripped}"));
    }
    if let Some(root) = href.strip_prefix('/') {
        return Some(format!("{scheme}://{authority}/{root}"));
    }
    // Relative href: resolve against the base path's directory.
    let dir = match path_and_more.rfind('/') {
        Some(idx) => &path_and_more[..=idx],
        None => "/",
    };
    Some(format!("{scheme}://{authority}{dir}{href}"))
}

/// Origin (`scheme://authority`) of a resolved URL string, as
/// `new URL(...).origin` would report it (ignoring the default-port
/// normalization `URL` does, which this chunk's callers never rely on).
pub fn url_origin(url: &str) -> Option<String> {
    let scheme_end = url.find("://")?;
    let rest = &url[scheme_end + 3..];
    let authority_end = rest.find('/').unwrap_or(rest.len());
    Some(format!(
        "{}://{}",
        &url[..scheme_end],
        &rest[..authority_end]
    ))
}

/// Path portion of a resolved URL string, as `new URL(...).pathname` would
/// report it (query/fragment stripped).
pub fn url_pathname(url: &str) -> String {
    let scheme_end = match url.find("://") {
        Some(i) => i,
        None => return url.to_string(),
    };
    let rest = &url[scheme_end + 3..];
    let path_start = rest.find('/').unwrap_or(rest.len());
    let path = &rest[path_start..];
    let path = path.split(['?', '#']).next().unwrap_or("");
    if path.is_empty() {
        "/".to_string()
    } else {
        path.to_string()
    }
}

/// Port of `extractLinks(html, baseUrl)`: same-document `<a href>` scrape,
/// skipping empty/`#`-only/`mailto:`/`tel:`/`javascript:` hrefs and
/// Cloudflare's `/cdn-cgi/` obfuscation endpoints, and dropping any href
/// that fails to resolve against `baseUrl`.
pub fn extract_links(html: &str, base_url: &str) -> Vec<ExtractedLink> {
    let mut links = Vec::new();
    for caps in anchor_re().captures_iter(html) {
        let href_raw = caps
            .get(2)
            .or_else(|| caps.get(3))
            .map(|m| m.as_str())
            .unwrap_or("")
            .trim()
            .to_string();
        let inner = caps.get(4).map(|m| m.as_str()).unwrap_or("");
        let text = ws_re()
            .replace_all(&tag_re().replace_all(inner, " "), " ")
            .trim()
            .to_string();

        if href_raw.is_empty() || href_raw.starts_with('#') {
            continue;
        }
        if skip_protocol_re().is_match(&href_raw) {
            continue;
        }
        if href_raw.contains("/cdn-cgi/") {
            continue;
        }
        let resolved = match resolve_href(&href_raw, base_url) {
            Some(r) => r,
            None => continue,
        };
        links.push(ExtractedLink {
            href: href_raw,
            resolved,
            text,
        });
    }
    links
}

/// One required-page rule: a display name plus the pattern its href
/// path/anchor text must match for the page to count as "present".
/// `pattern` returns a case-insensitive compiled regex, mirroring the `/i`
/// JS `RegExp` literals in `REQUIRED_PAGES`.
#[derive(Debug, Clone, Copy)]
pub struct RequiredPage {
    pub name: &'static str,
    pub pattern: fn() -> &'static Regex,
}

fn privacy_page_re() -> &'static Regex {
    static RE: OnceLock<Regex> = OnceLock::new();
    RE.get_or_init(|| legion_pattern::regex(r"(?i)privacy"))
}

fn terms_page_re() -> &'static Regex {
    static RE: OnceLock<Regex> = OnceLock::new();
    RE.get_or_init(|| legion_pattern::regex(r"(?i)terms|conditions|tos\b"))
}

fn pricing_page_re() -> &'static Regex {
    static RE: OnceLock<Regex> = OnceLock::new();
    RE.get_or_init(|| legion_pattern::regex(r"(?i)pricing|price"))
}

fn download_page_re() -> &'static Regex {
    static RE: OnceLock<Regex> = OnceLock::new();
    RE.get_or_init(|| legion_pattern::regex(r"(?i)download"))
}

fn returns_page_re() -> &'static Regex {
    static RE: OnceLock<Regex> = OnceLock::new();
    RE.get_or_init(|| legion_pattern::regex(r"(?i)return|refund"))
}

fn shipping_page_re() -> &'static Regex {
    static RE: OnceLock<Regex> = OnceLock::new();
    RE.get_or_init(|| legion_pattern::regex(r"(?i)shipping|delivery"))
}

fn contact_page_re() -> &'static Regex {
    static RE: OnceLock<Regex> = OnceLock::new();
    RE.get_or_init(|| legion_pattern::regex(r"(?i)contact"))
}

fn about_page_re() -> &'static Regex {
    static RE: OnceLock<Regex> = OnceLock::new();
    RE.get_or_init(|| legion_pattern::regex(r"(?i)about"))
}

pub const UNIVERSAL_PAGES: &[RequiredPage] = &[
    RequiredPage {
        name: "privacy policy",
        pattern: privacy_page_re,
    },
    RequiredPage {
        name: "terms / T&C",
        pattern: terms_page_re,
    },
];

pub const APP_PAGES: &[RequiredPage] = &[
    RequiredPage {
        name: "pricing",
        pattern: pricing_page_re,
    },
    RequiredPage {
        name: "download",
        pattern: download_page_re,
    },
];

pub const ECOMMERCE_PAGES: &[RequiredPage] = &[
    RequiredPage {
        name: "returns/refunds",
        pattern: returns_page_re,
    },
    RequiredPage {
        name: "shipping",
        pattern: shipping_page_re,
    },
    RequiredPage {
        name: "contact",
        pattern: contact_page_re,
    },
    RequiredPage {
        name: "about",
        pattern: about_page_re,
    },
];

pub const CONTENT_PAGES: &[RequiredPage] = &[RequiredPage {
    name: "about",
    pattern: about_page_re,
}];

/// Port of the `REQUIRED_PAGES` lookup by site-type key (`"universal"` is
/// always available; the rest match `siteType`). Returns `None` for an
/// unknown key, mirroring `REQUIRED_PAGES[siteType]` being `undefined`.
pub fn required_pages_for(site_type: &str) -> Option<&'static [RequiredPage]> {
    match site_type {
        "universal" => Some(UNIVERSAL_PAGES),
        "app" => Some(APP_PAGES),
        "ecommerce" => Some(ECOMMERCE_PAGES),
        "content" => Some(CONTENT_PAGES),
        _ => None,
    }
}

/// Port of the profile list `sweepSite` builds: `["universal", ...(siteType
/// present in REQUIRED_PAGES ? [siteType] : [])]`.
pub fn profiles_for(site_type: Option<&str>) -> Vec<&'static str> {
    let mut out = vec!["universal"];
    if let Some(st) = site_type {
        if required_pages_for(st).is_some() && st != "universal" {
            if let Some(profile) = match st {
                "app" => Some("app"),
                "ecommerce" => Some("ecommerce"),
                "content" => Some("content"),
                _ => None,
            } {
                out.push(profile);
            }
        }
    }
    out
}

/// Port of the `found` test inside `sweepSite`'s required-pages loop:
/// `page.pattern.test(l.url.pathname) || page.pattern.test(l.text)`,
/// case-insensitive.
pub fn page_is_linked(page: &RequiredPage, links: &[ExtractedLink]) -> bool {
    let re = (page.pattern)();
    links.iter().any(|l| {
        let pathname = url_pathname(&l.resolved);
        re.is_match(&pathname) || re.is_match(&l.text)
    })
}

/// Port of the "missing required page" scan across the given profiles:
/// returns the `RequiredPage`s (and the profile they came from) that have
/// no matching link among `internal` (same-origin) links. Callers turn
/// each miss into a `missing-required-page` finding.
pub fn missing_required_pages(
    profiles: &[&'static str],
    internal: &[ExtractedLink],
) -> Vec<(&'static str, RequiredPage)> {
    let mut out = Vec::new();
    for &profile in profiles {
        let Some(pages) = required_pages_for(profile) else {
            continue;
        };
        for &page in pages {
            if !page_is_linked(&page, internal) {
                out.push((profile, page));
            }
        }
    }
    out
}
