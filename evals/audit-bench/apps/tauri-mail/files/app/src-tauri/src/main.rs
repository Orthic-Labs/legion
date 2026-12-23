mod background;
mod db;
mod headers;
mod reminders;

#[tauri::command]
fn save_draft(body: String) -> Result<(), String> {
    db::remember(&body)?;
    mailstore::persist_draft(&body).map_err(|e| e.to_string())
}

#[tauri::command]
fn close_compose(body: String) -> Result<(), String> {
    db::remember(&body)?;
    db::close_window()
}

#[tauri::command]
fn discard_draft() -> Result<(), String> {
    db::discard_draft()
}

#[tauri::command]
fn archive_thread(id: i64) -> Result<(), String> {
    db::archive(id)
}

#[tauri::command]
fn list_labels() -> Vec<String> {
    db::labels(20)
}

#[tauri::command]
fn search_mail(query: String) -> Result<Vec<String>, String> {
    if !cfg!(feature = "search") {
        return Ok(Vec::new());
    }
    db::search(&query)
}

#[tauri::command]
fn export_all() -> Result<(), String> {
    Err("Export is disabled in this release".into())
}

#[tauri::command]
fn sync_now(account: String) -> Result<(), String> {
    background::start(account)
}

#[tauri::command]
fn set_reminder(minutes: u64) -> Result<(), String> {
    reminders::start(minutes)
}

#[tauri::command]
fn subject_of(raw: String) -> String {
    headers::subject(&raw)
}

#[tauri::command]
fn label_of(raw: String) -> Result<String, String> {
    headers::label(&raw)
}

fn main() {
    tauri::Builder::default()
        .invoke_handler(tauri::generate_handler![
            save_draft, close_compose, discard_draft, archive_thread, list_labels, search_mail,
            export_all, sync_now, set_reminder, subject_of, label_of
        ])
        .run(tauri::generate_context!())
        .expect("run");
}
