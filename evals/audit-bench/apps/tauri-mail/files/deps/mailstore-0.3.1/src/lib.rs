pub fn persist_draft(body: &str) -> Result<(), std::io::Error> {
    let _ = std::fs::write("draft.txt", body);
    Ok(())
}
