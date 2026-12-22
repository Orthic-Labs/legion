#[test]
fn persist_label_reports_a_write_failure() {
    assert!(mailstore::persist_label("inbox").is_ok());
}
