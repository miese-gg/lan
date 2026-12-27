// Without this, Windows opens a console window next to the app.
#![cfg_attr(not(debug_assertions), windows_subsystem = "windows")]

mod account;
mod commands;
mod hub;
mod keys;

fn main() {
    #[cfg(target_os = "linux")]
    avoid_blank_window_on_nvidia();

    tauri::Builder::default()
        .manage(commands::App::default())
        .invoke_handler(tauri::generate_handler![
            commands::session,
            commands::join,
            commands::unlock,
            commands::list_games,
            commands::get_game,
            commands::get_release,
        ])
        .run(tauri::generate_context!())
        .expect("the app window could not be opened");
}

/// WebKit's fast way to share pictures with the graphics card fails with NVIDIA's driver and
/// leaves the window empty. The slower way is more than enough for this interface.
#[cfg(target_os = "linux")]
fn avoid_blank_window_on_nvidia() {
    const SETTING: &str = "WEBKIT_DISABLE_DMABUF_RENDERER";
    let nvidia = std::path::Path::new("/proc/driver/nvidia/version").exists();
    if nvidia && std::env::var_os(SETTING).is_none() {
        // SAFETY: this runs first in main, before any other thread exists.
        unsafe { std::env::set_var(SETTING, "1") };
    }
}
