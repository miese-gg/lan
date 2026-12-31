// Without this, Windows opens a console window next to the app.
#![cfg_attr(not(debug_assertions), windows_subsystem = "windows")]

mod account;
mod admin;
mod commands;
mod deploy;
mod games;
mod hub;
mod keys;
mod manifest;
#[cfg(target_os = "linux")]
mod menu;
mod names;
mod publish;
mod update;

/// Turns off a way of drawing that fails with some graphics drivers.
const WEBKIT_SETTING: &str = "WEBKIT_DISABLE_DMABUF_RENDERER";

fn main() {
    update::program(); // Remembers the path before anything can move.
    #[cfg(target_os = "linux")]
    {
        avoid_blank_window_on_nvidia();
        menu::update();
    }

    tauri::Builder::default()
        .plugin(tauri_plugin_dialog::init())
        .manage(commands::App::default())
        .invoke_handler(tauri::generate_handler![
            commands::version,
            commands::open_source,
            commands::session,
            commands::check_hub,
            commands::join,
            commands::unlock,
            commands::list_games,
            commands::get_game,
            commands::get_release,
            commands::games,
            commands::install,
            commands::play,
            commands::uninstall,
            commands::browse_game,
            commands::create_game,
            commands::edit_game,
            commands::set_picture,
            commands::add_screenshot,
            commands::remove_screenshot,
            commands::list_releases,
            commands::get_picture,
            commands::choose_build,
            commands::publish,
            commands::choose_client,
            commands::publish_client,
            commands::check_update,
            commands::restart_update,
            commands::list_users,
            commands::list_invites,
            commands::create_invite,
            commands::revoke_invite,
            commands::withdraw_game,
            commands::withdraw_release,
            commands::choose_version,
        ])
        .run(tauri::generate_context!())
        .expect("the app window could not be opened");
}

/// WebKit's fast way to share pictures with the graphics card fails with NVIDIA's driver and
/// leaves the window empty. The slower way is more than enough for this interface.
#[cfg(target_os = "linux")]
fn avoid_blank_window_on_nvidia() {
    let nvidia = std::path::Path::new("/proc/driver/nvidia/version").exists();
    if nvidia && std::env::var_os(WEBKIT_SETTING).is_none() {
        // SAFETY: this runs first in main, before any other thread exists.
        unsafe { std::env::set_var(WEBKIT_SETTING, "1") };
    }
}
