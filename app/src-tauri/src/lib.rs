use std::fs;

/// Reads the daemon's auth token from ~/Library/Application Support/Nightshift/token.
#[tauri::command]
fn daemon_token() -> Result<String, String> {
    let path = dirs::home_dir()
        .ok_or("could not resolve the home directory")?
        .join("Library/Application Support/Nightshift/token");
    let token = fs::read_to_string(&path)
        .map_err(|e| format!("cannot read {}: {}", path.display(), e))?;
    let token = token.trim().to_string();
    if token.is_empty() {
        return Err(format!("{} is empty", path.display()));
    }
    Ok(token)
}

#[cfg_attr(mobile, tauri::mobile_entry_point)]
pub fn run() {
    tauri::Builder::default()
        .plugin(tauri_plugin_opener::init())
        .plugin(tauri_plugin_dialog::init())
        .invoke_handler(tauri::generate_handler![daemon_token])
        .run(tauri::generate_context!())
        .expect("error while running tauri application");
}
