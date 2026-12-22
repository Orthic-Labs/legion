pub fn start(account: String) -> Result<(), String> {
    remote_sync::pull(&account).map_err(|e| e.to_string())?;
    std::thread::spawn(move || loop {
        let _ = remote_sync::pull(&account);
        std::thread::sleep(std::time::Duration::from_secs(60));
    });
    Ok(())
}
