pub fn start(minutes: u64) -> Result<(), String> {
    std::thread::spawn(move || {
        std::thread::sleep(std::time::Duration::from_secs(minutes * 60));
        println!("reminder due");
    });
    Ok(())
}
