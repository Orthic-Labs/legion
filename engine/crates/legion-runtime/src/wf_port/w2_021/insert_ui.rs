//! Port of `skills/designer/engine/scripts/live/insert-ui.mjs`.
//!
//! Pure geometry/state helpers for live-mode insert UI. `findInsertAnchorInDom`
//! is ported behind a `DomQuery` trait (see below) so it stays testable
//! without a live `Document`.

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum InsertPosition {
    Before,
    After,
}

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum InsertAxis {
    Row,
    Column,
}

#[derive(Debug, Clone, Copy, Default)]
pub struct Rect {
    pub top: f64,
    pub left: f64,
    pub width: f64,
    pub height: f64,
    pub bottom: Option<f64>,
    pub right: Option<f64>,
}

impl Rect {
    fn bottom(&self) -> f64 {
        self.bottom.unwrap_or(self.top + self.height)
    }
    fn right(&self) -> f64 {
        self.right.unwrap_or(self.left + self.width)
    }
}

pub struct CanCreateInsertInput<'a> {
    pub prompt: Option<&'a str>,
    pub comments: &'a [serde_json::Value],
    pub strokes: &'a [Vec<(f64, f64)>],
}

/// Whether Create is allowed for an insert session: requires a non-empty
/// prompt OR at least one annotation (a comment, or a stroke with >= 2
/// points).
pub fn can_create_insert(input: &CanCreateInsertInput) -> bool {
    let has_prompt = input.prompt.map(|p| !p.trim().is_empty()).unwrap_or(false);
    let has_comments = !input.comments.is_empty();
    let has_strokes = input.strokes.iter().any(|s| s.len() >= 2);
    has_prompt || has_comments || has_strokes
}

#[derive(Debug, Clone)]
pub struct Sibling<T: Clone> {
    pub el: T,
    pub rect: Rect,
}

fn group_sibling_rows<T: Clone>(
    siblings: &[Sibling<T>],
    row_threshold: f64,
) -> Vec<Vec<Sibling<T>>> {
    let mut sorted: Vec<Sibling<T>> = siblings.to_vec();
    sorted.sort_by(|a, b| {
        a.rect
            .top
            .partial_cmp(&b.rect.top)
            .unwrap()
            .then(a.rect.left.partial_cmp(&b.rect.left).unwrap())
    });
    let mut rows: Vec<Vec<Sibling<T>>> = Vec::new();
    for entry in sorted {
        let mut placed = false;
        for row in rows.iter_mut() {
            if (entry.rect.top - row[0].rect.top).abs() <= row_threshold {
                row.push(entry.clone());
                placed = true;
                break;
            }
        }
        if !placed {
            rows.push(vec![entry]);
        }
    }
    rows
}

fn horizontal_overlap(a: &Rect, b: &Rect) -> f64 {
    let left = a.left.max(b.left);
    let right = a.right().min(b.right());
    (right - left).max(0.0)
}

#[derive(Debug, Clone, Copy)]
pub struct GapOpts {
    pub slop: f64,
    pub min_overlap: f64,
}

impl Default for GapOpts {
    fn default() -> Self {
        Self {
            slop: 12.0,
            min_overlap: 0.25,
        }
    }
}

/// Element-mutation surface for [`set_variant_shown`], mirroring the DOM
/// calls the JS made directly (`hidden` attr, `removeAttribute`,
/// `style.display`).
pub trait VariantElement {
    fn remove_hidden_attr(&mut self);
    fn set_hidden_attr(&mut self);
    fn set_style_display(&mut self, value: &str);
}

/// Show or hide a variant wrapper for cycling.
pub fn set_variant_shown<T: VariantElement>(el: Option<&mut T>, shown: bool) {
    let Some(el) = el else { return };
    if shown {
        el.remove_hidden_attr();
        el.set_style_display("");
    } else {
        el.set_hidden_attr();
        el.set_style_display("none");
    }
}

type PickVariant<'a, T> = &'a dyn Fn(&T, i64) -> Option<T>;

/// Parse a leading numeric prefix the way JS `parseFloat` does (e.g. `"12px"`
/// -> `12.0`), returning `None` (JS `NaN` -> `0` by the caller) when there is
/// no leading number.
fn parse_leading_float(s: &str) -> Option<f64> {
    let s = s.trim();
    let bytes = s.as_bytes();
    let mut i = 0;
    if i < bytes.len() && (bytes[i] == b'+' || bytes[i] == b'-') {
        i += 1;
    }
    let mut seen_digit = false;
    let mut seen_dot = false;
    while i < bytes.len() {
        let c = bytes[i];
        if c.is_ascii_digit() {
            seen_digit = true;
            i += 1;
        } else if c == b'.' && !seen_dot {
            seen_dot = true;
            i += 1;
        } else {
            break;
        }
    }
    if !seen_digit {
        return None;
    }
    s[..i].parse::<f64>().ok()
}

/// Snapshot placeholder geometry + anchor fingerprint so HMR can recreate
/// the box.
#[derive(Debug, Clone)]
pub struct InsertPlaceholderSnapshot {
    pub width: i64,
    pub height: i64,
    pub margin_left: f64,
    pub margin_top: f64,
    pub position: InsertPosition,
    pub layout_axis: InsertAxis,
    pub anchor_tag: String,
    pub anchor_classes: String,
    pub anchor_text: String,
}

/// Minimal `Document`-shaped surface [`find_insert_anchor_in_dom`] needs:
/// `body.contains(el)` and `querySelectorAll(sel)`, plus a `textContent`
/// reader. Real callers implement this against a live DOM (e.g. via
/// `headless_chrome`); tests use a fake.
pub trait DomQuery<E> {
    fn body_contains(&self, el: &E) -> bool;
    fn query_selector_all(&self, selector: &str) -> Vec<E>;
    fn text_content(&self, el: &E) -> String;
}

/// Re-find an insert anchor after framework HMR replaced the live DOM node.
pub fn find_insert_anchor_in_dom<E: Clone, D: DomQuery<E>>(
    doc: &D,
    snapshot: Option<&InsertPlaceholderSnapshot>,
    live_anchor: Option<&E>,
) -> Option<E> {
    if let Some(anchor) = live_anchor {
        if doc.body_contains(anchor) {
            return Some(anchor.clone());
        }
    }
    let snapshot = snapshot?;
    let tag = if snapshot.anchor_tag.is_empty() {
        "div".to_string()
    } else {
        snapshot.anchor_tag.to_lowercase()
    };
    let cls = snapshot.anchor_classes.split_whitespace().next();
    let needle = snapshot.anchor_text.as_str();
    let sel = match cls {
        Some(c) => format!("{tag}.{c}"),
        None => tag,
    };
    let candidates = doc.query_selector_all(&sel);
    for candidate in candidates {
        if !needle.is_empty() {
            let prefix: String = needle.chars().take(40).collect();
            let text = doc.text_content(&candidate);
            if !text.contains(&prefix) {
                continue;
            }
        }
        return Some(candidate);
    }
    None
}
