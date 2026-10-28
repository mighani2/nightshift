use std::fs;
use std::process::Command;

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

#[derive(serde::Serialize)]
struct TailnetMac {
    name: String,
    host: String,
}

/// Lists the other Macs on this Mac's tailnet that are online. Apps started from Finder get a bare PATH,
/// so the usual install locations are tried directly.
#[tauri::command]
fn tailnet_macs() -> Result<Vec<TailnetMac>, String> {
    let bin = [
        "/usr/local/bin/tailscale",
        "/opt/homebrew/bin/tailscale",
        "/Applications/Tailscale.app/Contents/MacOS/Tailscale",
    ]
    .into_iter()
    .find(|p| std::path::Path::new(p).exists())
    .ok_or("Tailscale is not installed on this Mac")?;
    let out = Command::new(bin)
        .args(["status", "--json"])
        .output()
        .map_err(|e| e.to_string())?;
    if !out.status.success() {
        return Err("Tailscale is not running on this Mac".into());
    }
    let status: serde_json::Value = serde_json::from_slice(&out.stdout).map_err(|e| e.to_string())?;
    let mut macs: Vec<TailnetMac> = status["Peer"]
        .as_object()
        .map(|peers| {
            peers
                .values()
                .filter(|p| p["OS"] == "macOS" && p["Online"] == true)
                .filter_map(|p| {
                    let host = p["DNSName"].as_str()?.trim_end_matches('.').to_string();
                    let name = p["HostName"].as_str().unwrap_or(&host).to_string();
                    (!host.is_empty()).then_some(TailnetMac { name, host })
                })
                .collect()
        })
        .unwrap_or_default();
    macs.sort_by(|a, b| a.name.cmp(&b.name));
    Ok(macs)
}

#[cfg_attr(mobile, tauri::mobile_entry_point)]
pub fn run() {
    tauri::Builder::default()
        .plugin(tauri_plugin_opener::init())
        .plugin(tauri_plugin_dialog::init())
        .invoke_handler(tauri::generate_handler![daemon_token, tailnet_macs])
        .run(tauri::generate_context!())
        .expect("error while running tauri application");
}
