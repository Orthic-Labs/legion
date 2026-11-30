use crate::commands::{io_error, CommandError};
use serde::Serialize;
use serde_json::{ser::PrettyFormatter, Map, Serializer, Value};
use std::{
    collections::HashMap,
    fs,
    path::{Path, PathBuf},
};

pub(super) const RULE: &str = "no comments in code; a number here may only fall";

pub(super) struct Baseline {
    pub files: Vec<(String, usize)>,
    pub outside: Option<Vec<String>>,
}

pub(super) fn path(root: &Path) -> PathBuf {
    root.join("ci").join("comment-baseline.json")
}

impl Baseline {
    pub(super) fn load(root: &Path) -> Result<Option<Baseline>, CommandError> {
        let file = path(root);
        if !file.exists() {
            return Ok(None);
        }
        let raw = fs::read_to_string(&file).map_err(io_error)?;
        let bad = |why: &str| {
            CommandError::incomplete(format!("{}: {why}", file.display()))
        };
        let value: Value = serde_json::from_str(&raw).map_err(|error| bad(&error.to_string()))?;
        let object = value
            .get("files")
            .and_then(Value::as_object)
            .ok_or_else(|| bad("no files object"))?;
        let mut files = Vec::with_capacity(object.len());
        for (name, count) in object {
            let n = count
                .as_u64()
                .and_then(|n| usize::try_from(n).ok())
                .ok_or_else(|| bad(&format!("{name} is not a whole number")))?;
            files.push((name.clone(), n));
        }
        let outside = match value.get("outside") {
            None => None,
            Some(list) => {
                let list = list
                    .as_array()
                    .ok_or_else(|| bad("outside is not an array"))?;
                let mut patterns = Vec::with_capacity(list.len());
                for item in list {
                    patterns.push(
                        item.as_str()
                            .ok_or_else(|| bad("outside holds a non-string"))?
                            .to_string(),
                    );
                }
                Some(patterns)
            }
        };
        Ok(Some(Baseline { files, outside }))
    }

    pub(super) fn allowed(&self) -> HashMap<&str, usize> {
        self.files.iter().map(|(f, n)| (f.as_str(), *n)).collect()
    }

    pub(super) fn sum(&self) -> usize {
        self.files.iter().map(|(_, n)| *n).sum()
    }
}

pub(super) fn render(
    total: usize,
    files: &[(String, usize)],
    outside: Option<&[String]>,
) -> Result<String, CommandError> {
    let mut sorted: Vec<&(String, usize)> = files.iter().collect();
    sorted.sort_by(|a, b| a.0.encode_utf16().cmp(b.0.encode_utf16()));
    let mut map = Map::new();
    map.insert("rule".to_string(), Value::String(RULE.to_string()));
    map.insert("total".to_string(), Value::from(total as u64));
    let mut listed = Map::new();
    for (name, n) in sorted {
        listed.insert(name.clone(), Value::from(*n as u64));
    }
    map.insert("files".to_string(), Value::Object(listed));
    if let Some(patterns) = outside {
        map.insert(
            "outside".to_string(),
            Value::Array(patterns.iter().cloned().map(Value::String).collect()),
        );
    }
    let mut buffer = Vec::new();
    let mut serializer = Serializer::with_formatter(&mut buffer, PrettyFormatter::with_indent(b" "));
    Value::Object(map)
        .serialize(&mut serializer)
        .map_err(io_error)?;
    let mut text = String::from_utf8(buffer).map_err(io_error)?;
    text.push('\n');
    Ok(text)
}

pub(super) fn write(
    root: &Path,
    total: usize,
    files: &[(String, usize)],
    outside: Option<&[String]>,
) -> Result<(), CommandError> {
    let file = path(root);
    if let Some(parent) = file.parent() {
        fs::create_dir_all(parent).map_err(io_error)?;
    }
    fs::write(&file, render(total, files, outside)?).map_err(io_error)
}
