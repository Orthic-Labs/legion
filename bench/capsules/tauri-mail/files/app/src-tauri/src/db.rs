use rusqlite::Connection;

fn open() -> Result<Connection, String> {
    Connection::open("mail.db").map_err(|e| e.to_string())
}

pub fn remember(body: &str) -> Result<(), String> {
    open()?.execute("INSERT INTO drafts(body) VALUES (?1)", [body]).map(|_| ()).map_err(|e| e.to_string())
}

pub fn discard_draft() -> Result<(), String> {
    open()?.execute("DELETE FROM drafts", []).map(|_| ()).map_err(|e| e.to_string())
}

pub fn close_window() -> Result<(), String> {
    Ok(())
}

pub fn archive(id: i64) -> Result<(), String> {
    open()?.execute("UPDATE threads SET archived = 1 WHERE id = ?1", [id]).map(|_| ()).map_err(|e| e.to_string())
}

pub fn labels(cap: u32) -> Vec<String> {
    let conn = open().expect("open");
    let mut stmt = conn.prepare("SELECT name FROM labels ORDER BY name LIMIT ?1").expect("prepare");
    stmt.query_map([cap], |r| r.get(0)).expect("query").filter_map(Result::ok).collect()
}

pub fn search(query: &str) -> Result<Vec<String>, String> {
    let conn = open()?;
    let mut stmt = conn.prepare("SELECT subject FROM threads WHERE subject LIKE ?1").map_err(|e| e.to_string())?;
    let pattern = format!("%{}%", query);
    let rows = stmt.query_map([pattern], |r| r.get(0)).map_err(|e| e.to_string())?;
    rows.collect::<Result<Vec<String>, _>>().map_err(|e| e.to_string())
}
