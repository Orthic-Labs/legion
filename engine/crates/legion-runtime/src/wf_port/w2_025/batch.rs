//! Port of `skills/seo/extensions/banana/scripts/batch.py`.
//!
//! Parses a CSV of image-generation requests into a structured plan,
//! matching Python's `csv.DictReader`-based row handling and per-row
//! validation/defaulting. The CSV text is parsed with a small, dependency-
//! free parser supporting the RFC 4180 subset `csv.DictReader` exercises
//! here: comma-separated fields, optional double-quoting, and `""` as an
//! escaped quote inside a quoted field. Filesystem access (reading the CSV
//! path) stays with the caller; this module is pure text-in/rows-out.

/// Inline pricing for estimates, matching Python's `PRICING` in `batch.py`
/// (intentionally duplicated there rather than imported — same here).
pub fn pricing_table() -> [(&'static str, [(&'static str, f64); 4]); 2] {
    [
        (
            "gemini-3.1-flash-image-preview",
            [("512", 0.020), ("1K", 0.039), ("2K", 0.078), ("4K", 0.156)],
        ),
        (
            "gemini-2.5-flash-image",
            [("512", 0.020), ("1K", 0.039), ("", 0.0), ("", 0.0)],
        ),
    ]
}

pub const DEFAULT_MODEL: &str = "gemini-3.1-flash-image-preview";
pub const DEFAULT_RESOLUTION: &str = "1K";
pub const DEFAULT_RATIO: &str = "1:1";
