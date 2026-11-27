//! Port of `skills/seo/extensions/banana/scripts/batch.py`.
//!
//! Parses a CSV of image-generation requests into a structured plan,
//! matching Python's `csv.DictReader`-based row handling and per-row
//! validation/defaulting. The CSV text is parsed with a small, dependency-
//! free parser supporting the RFC 4180 subset `csv.DictReader` exercises
//! here: comma-separated fields, optional double-quoting, and `""` as an
//! escaped quote inside a quoted field. Filesystem access (reading the CSV
//! path) stays with the caller; this module is pure text-in/rows-out.

use serde::{Deserialize, Serialize};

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

/// Estimate cost for a single image, matching `estimate_cost`: falls back
/// to `DEFAULT_MODEL`'s table when `model` is unrecognized, then to that
/// table's `"1K"` price (or `0.039`) when `resolution` is unrecognized.
pub fn estimate_cost(model: &str, resolution: &str) -> f64 {
    let table = pricing_table();
    let model_table = table
        .iter()
        .find(|(name, _)| *name == model)
        .map(|(_, prices)| *prices)
        .unwrap_or_else(|| {
            table
                .iter()
                .find(|(name, _)| *name == DEFAULT_MODEL)
                .unwrap()
                .1
        });
    model_table
        .iter()
        .find(|(res, _)| *res == resolution)
        .map(|(_, price)| *price)
        .unwrap_or_else(|| {
            model_table
                .iter()
                .find(|(res, _)| *res == "1K")
                .map(|(_, price)| *price)
                .unwrap_or(0.039)
        })
}

#[derive(Debug, Clone, PartialEq, Eq)]
pub enum BatchCsvError {
    /// Mirrors `"CSV must have a 'prompt' column header"`.
    MissingPromptColumn,
}

impl std::fmt::Display for BatchCsvError {
    fn fmt(&self, f: &mut std::fmt::Formatter<'_>) -> std::fmt::Result {
        match self {
            Self::MissingPromptColumn => write!(f, "CSV must have a 'prompt' column header"),
        }
    }
}

impl std::error::Error for BatchCsvError {}

/// Parse CSV text into rows of fields, honoring RFC 4180-style quoting:
/// a field starting with `"` may contain commas/newlines and escapes an
/// embedded quote as `""`. This covers everything `csv.DictReader` needs
/// for the fixtures/examples this script documents.
fn parse_csv(text: &str) -> Vec<Vec<String>> {
    let mut rows = Vec::new();
    let mut field = String::new();
    let mut row = Vec::new();
    let mut in_quotes = false;
    let mut chars = text.chars().peekable();
    let mut any_content_on_row = false;

    while let Some(c) = chars.next() {
        if in_quotes {
            if c == '"' {
                if chars.peek() == Some(&'"') {
                    field.push('"');
                    chars.next();
                } else {
                    in_quotes = false;
                }
            } else {
                field.push(c);
            }
            continue;
        }

        match c {
            '"' if field.is_empty() => {
                in_quotes = true;
                any_content_on_row = true;
            }
            ',' => {
                row.push(std::mem::take(&mut field));
                any_content_on_row = true;
            }
            '\r' => {
                // Swallow bare CR; handled together with following \n below.
            }
            '\n' => {
                row.push(std::mem::take(&mut field));
                if any_content_on_row || row.len() > 1 || !row[0].is_empty() {
                    rows.push(std::mem::take(&mut row));
                } else {
                    row.clear();
                }
                any_content_on_row = false;
            }
            other => {
                field.push(other);
                any_content_on_row = true;
            }
        }
    }

    if any_content_on_row || !field.is_empty() || !row.is_empty() {
        row.push(field);
        rows.push(row);
    }

    rows
}
