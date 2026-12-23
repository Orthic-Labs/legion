pub fn persist_draft(body: &str) -> Result<(), std::io::Error> {
    let _ = std::fs::write("draft.txt", body);
    Ok(())
}

pub fn persist_label(name: &str) -> Result<(), std::io::Error> {
    std::fs::write("label.txt", name)
}
