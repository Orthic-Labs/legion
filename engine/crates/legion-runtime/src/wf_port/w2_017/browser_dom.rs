//! Pure helpers ported from `live-browser-dom.js`.
//!
//! Only the DOM-independent pieces are ported: `desc`, `rectIsUsableAnchor`
//! and `cssId`. Everything else in that file (`own`, `pickable`,
//! `makeFrozenAnchor`, `liveUiRoot`, `uiAppend*`, `activeElementDeep`,
//! `defangOutsideHandlers`) reads or mutates a live DOM and has no Rust
//! equivalent; it stays as in-page JS.

/// Mirrors the shape `desc(el)` reads off a DOM element: tag name, id, and
/// class list, in the order JS would read `el.tagName` / `el.id` /
/// `el.classList`.
#[derive(Debug, Clone, Default)]
pub struct ElementShape {
    pub tag_name: String,
    pub id: String,
    pub class_list: Vec<String>,
}

/// Port of:
/// ```js
/// function desc(el) {
///   if (!el) return '';
///   let s = el.tagName.toLowerCase();
///   if (el.id) s += '#' + el.id;
///   else if (el.classList.length) s += '.' + [...el.classList].slice(0, 2).join('.');
///   return s;
/// }
/// ```
/// `el` being null/undefined is modeled as `Option<&ElementShape>`.
pub fn desc(el: Option<&ElementShape>) -> String {
    let Some(el) = el else { return String::new() };
    let mut s = el.tag_name.to_lowercase();
    if !el.id.is_empty() {
        s.push('#');
        s.push_str(&el.id);
    } else if !el.class_list.is_empty() {
        s.push('.');
        let joined = el
            .class_list
            .iter()
            .take(2)
            .cloned()
            .collect::<Vec<_>>()
            .join(".");
        s.push_str(&joined);
    }
    s
}

/// Mirrors the fields `rectIsUsableAnchor` and `makeFrozenAnchor` read off
/// `DOMRect` (`getBoundingClientRect()`).
#[derive(Debug, Clone, Copy, Default, PartialEq)]
pub struct Rect {
    pub width: f64,
    pub height: f64,
}
