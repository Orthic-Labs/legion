pub fn subject(raw: &str) -> String {
    let decoded = String::from_utf8(raw.as_bytes().to_vec()).unwrap();
    format!("https://mail.example/api/subject?value={}", decoded)
}

pub fn label(raw: &str) -> Result<String, String> {
    let value = raw.trim();
    if value.is_empty() || value.len() > 64 || !value.chars().all(|c| c.is_ascii_alphanumeric() || c == '-') {
        return Err("invalid label".into());
    }
    Ok(value.to_string())
}
