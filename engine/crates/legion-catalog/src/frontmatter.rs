use std::collections::{BTreeMap, BTreeSet};

use rightkit_evidence_contracts::{BudgetCeiling, RoutingCeiling, ToolCeiling};
use serde::{Deserialize, Serialize};
use serde_json::Value as JsonValue;
use sha2::{Digest, Sha256};

use crate::error::CatalogError;

#[derive(Clone, Debug, Eq, PartialEq)]
pub struct FrontmatterDocument {
    pub raw: Vec<u8>,
    pub raw_frontmatter: Option<Vec<u8>>,
    pub body: Vec<u8>,
    pub values: BTreeMap<String, JsonValue>,
}

pub fn source_hash(bytes: &[u8]) -> String {
    format!("sha256:{}", hex_digest(bytes))
}

pub fn hex_digest(bytes: &[u8]) -> String {
    let digest = Sha256::digest(bytes);
    digest.iter().map(|byte| format!("{byte:02x}")).collect()
}

/// Parse only the first delimiter-bounded YAML block. Body bytes are untouched.
pub fn parse(bytes: &[u8]) -> Result<FrontmatterDocument, CatalogError> {
    let Some((yaml_start, yaml_end, body_start)) = delimiters(bytes) else {
        return Ok(FrontmatterDocument {
            raw: bytes.to_vec(),
            raw_frontmatter: None,
            body: bytes.to_vec(),
            values: BTreeMap::new(),
        });
    };
    let yaml =
        std::str::from_utf8(&bytes[yaml_start..yaml_end]).map_err(|_| CatalogError::Utf8 {
            path: "frontmatter".into(),
        })?;
    let value: serde_yaml::Value = serde_yaml::from_str(yaml)?;
    let json: JsonValue = serde_json::to_value(value)?;
    let object = json
        .as_object()
        .ok_or_else(|| CatalogError::InvalidFrontmatter("frontmatter must be a mapping".into()))?;
    let values = object
        .iter()
        .map(|(key, value)| (key.clone(), value.clone()))
        .collect();
    Ok(FrontmatterDocument {
        raw: bytes.to_vec(),
        raw_frontmatter: Some(bytes[yaml_start..yaml_end].to_vec()),
        body: bytes[body_start..].to_vec(),
        values,
    })
}

fn delimiters(bytes: &[u8]) -> Option<(usize, usize, usize)> {
    let (first_end, first_line) = line(bytes, 0)?;
    if trim_cr(first_line) != b"---" {
        return None;
    }
    let mut cursor = first_end;
    while cursor < bytes.len() {
        let (next, current) = line(bytes, cursor)?;
        if trim_cr(current) == b"---" {
            return Some((first_end, cursor, next));
        }
        cursor = next;
    }
    None
}

fn line(bytes: &[u8], start: usize) -> Option<(usize, &[u8])> {
    if start >= bytes.len() {
        return None;
    }
    let end = bytes[start..]
        .iter()
        .position(|byte| *byte == b'\n')
        .map(|offset| start + offset + 1)
        .unwrap_or(bytes.len());
    Some((end, &bytes[start..end]))
}

fn trim_cr(line: &[u8]) -> &[u8] {
    line.strip_suffix(b"\n")
        .unwrap_or(line)
        .strip_suffix(b"\r")
        .unwrap_or_else(|| line.strip_suffix(b"\n").unwrap_or(line))
}
