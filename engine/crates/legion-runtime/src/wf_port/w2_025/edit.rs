//! Port of `skills/seo/extensions/banana/scripts/edit.py`.
//!
//! Same shape as [`super::generate`]: a stdlib-only Gemini REST fallback
//! for image editing. This module ports the deterministic, side-effect-
//! free pieces — MIME-type detection, request-body construction, response
//! extraction, output filename construction — as pure functions. The
//! actual file read, HTTP call, and file write stay with the caller; see
//! [`super::generate`]'s module doc for why (no HTTP client dependency in
//! this crate, and this port may not edit `Cargo.toml`).

use crate::wf_port::w2_025::generate::{ExtractError, ExtractedImage, ResponsePart};
use serde::Serialize;

pub const DEFAULT_MODEL: &str = "gemini-3.1-flash-image-preview";
pub const API_BASE: &str = "https://generativelanguage.googleapis.com/v1beta/models";

/// Build the request URL, matching
/// `f"{API_BASE}/{model}:generateContent?key={api_key}"`.
pub fn request_url(model: &str, api_key: &str) -> String {
    format!("{API_BASE}/{model}:generateContent?key={api_key}")
}

/// Extract the edited image and any text response, matching
/// `edit_image`'s response-walking loop. Delegates to
/// [`super::generate::extract_image`] since the extraction logic is
/// identical between `generate.py` and `edit.py`.
pub fn extract_image(
    candidates: &[(Option<String>, Vec<ResponsePart>)],
    prompt_feedback_block_reason: Option<&str>,
) -> Result<ExtractedImage, ExtractError> {
    crate::wf_port::w2_025::generate::extract_image(candidates, prompt_feedback_block_reason)
}

/// Build the output filename, matching
/// `f"banana_edit_{timestamp}.png"` with `timestamp` from
/// `datetime.now().strftime("%Y%m%d_%H%M%S_%f")`.
pub fn output_filename(timestamp: &str) -> String {
    format!("banana_edit_{timestamp}.png")
}

/// The final JSON-able result Python prints, matching the dict
/// `edit_image` returns (minus `path`, filesystem-dependent).
#[derive(Debug, Clone, PartialEq)]
pub struct EditResult {
    pub model: String,
    pub source: String,
    pub text: String,
}
