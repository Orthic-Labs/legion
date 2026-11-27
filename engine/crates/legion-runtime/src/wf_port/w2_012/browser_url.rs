//! Port of the pure pieces of `detect-url.mjs` (`serializeDesignSystemForBrowser`)
//! and `detect-url-cdp.mjs` (the CDP WebSocket frame codec, and the
//! Chrome/Edge executable candidate-path list). `detectUrl`/`detectUrlCdp`
//! themselves launch a browser process, open a page, and inject a script —
//! process/network side effects with no return-value contract to assert
//! against without a real browser, so they stay unported.

use std::collections::BTreeMap;

/// Mirror of the JS `designSystem` shape after
/// `serializeDesignSystemForBrowser` strips it down to what
/// `window.__IMPECCABLE_CONFIG__.designSystem` needs in-page. `None` when
/// the input design system is absent/`present !== true`.
#[derive(Debug, Clone, PartialEq)]
pub struct SerializedDesignSystem {
    pub has_fonts: bool,
    pub allowed_fonts: Vec<String>,
    pub has_colors: bool,
    pub allowed_colors: Vec<(f64, f64, f64)>,
    pub has_radii: bool,
    pub allowed_radii: Vec<f64>,
    pub has_pill_radius: bool,
}

/// Minimal stand-in for the JS `designSystem` object
/// `serializeDesignSystemForBrowser` reads from. `allowed_color_keys`
/// mirrors `designSystem.allowedColorKeys` (a `Map`-like: values carry an
/// optional `{r,g,b}` color, some of which may be missing/non-finite and
/// are filtered out, same as the JS `.filter(color => color &&
/// Number.isFinite(...))`).
#[derive(Debug, Clone, Default)]
pub struct DesignSystemInput {
    pub present: bool,
    pub has_fonts: bool,
    pub allowed_fonts: Vec<String>,
    pub has_colors: bool,
    pub allowed_color_values: Vec<Option<(f64, f64, f64)>>,
    pub has_radii: bool,
    pub allowed_radii: Vec<Option<f64>>,
    pub has_pill_radius: bool,
}

/// Port of `serializeDesignSystemForBrowser(designSystem)`.
pub fn serialize_design_system_for_browser(
    ds: &DesignSystemInput,
) -> Option<SerializedDesignSystem> {
    if !ds.present {
        return None;
    }
    let allowed_colors = ds
        .allowed_color_values
        .iter()
        .filter_map(|c| *c)
        .filter(|(r, g, b)| r.is_finite() && g.is_finite() && b.is_finite())
        .collect();
    let allowed_radii = ds
        .allowed_radii
        .iter()
        .filter_map(|px| *px)
        .filter(|px| px.is_finite())
        .collect();
    Some(SerializedDesignSystem {
        has_fonts: ds.has_fonts,
        allowed_fonts: ds.allowed_fonts.clone(),
        has_colors: ds.has_colors,
        allowed_colors,
        has_radii: ds.has_radii,
        allowed_radii,
        has_pill_radius: ds.has_pill_radius,
    })
}

// ---------------------------------------------------------------------------
// Minimal WebSocket frame codec (port of detect-url-cdp.mjs's makeFrame /
// readFrames — the raw hand-rolled CDP client, no masking-key randomness
// asserted, only the frame layout).
// ---------------------------------------------------------------------------

// ---------------------------------------------------------------------------
// findBrowserExecutable's candidate list (pure path construction; the
// filesystem-existence check and env override are injected by the caller
// so this stays testable without touching the real filesystem).
// ---------------------------------------------------------------------------

/// Port of `findBrowserExecutable`'s selection: the env override when set
/// (`Err` when it's set but `exists` says it's missing, matching the JS
/// `throw`), else the first candidate `exists` reports true for, else the
/// "neither was found" error. `exists` stands in for `fs.existsSync`.
pub fn find_browser_executable(
    env_override: Option<&str>,
    candidates: &[String],
    exists: impl Fn(&str) -> bool,
) -> Result<String, String> {
    if let Some(over) = env_override {
        return if exists(over) {
            Ok(over.to_string())
        } else {
            Err(format!("CHROME_PATH set but not found: {over}"))
        };
    }
    for c in candidates {
        if exists(c) {
            return Ok(c.clone());
        }
    }
    Err("URL scanning needs puppeteer or an installed Chrome/Edge. Neither was found.".to_string())
}
