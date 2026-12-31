//! Everything the interface can ask for. Secrets go in, but never come back out.

use std::collections::HashMap;
use std::path::PathBuf;
use std::process::Command;
use std::sync::Arc;

use base64::prelude::{BASE64_STANDARD, Engine};
use reqwest::Method;
use serde::{Deserialize, Serialize};
use serde_json::{Value, json};
use tauri::ipc::Channel;
use tauri::{AppHandle, Manager, State};
use tauri_plugin_dialog::DialogExt;
use tokio::sync::{Mutex, OnceCell};
use url::form_urlencoded;
use zeroize::Zeroizing;

use crate::account::{Account, Connection, Session, SystemStore, blocking};
use crate::admin;
use crate::deploy::{Bundle, BundleSummary};
use crate::games::{Games, InstalledGame, PLATFORM, Platform};
use crate::hub::{Body, Failure};
use crate::publish::{Build, BuildSummary, NewRelease, Progress, System};
use crate::update::{self, Ready};

/// Both are opened on first use, because disks and password stores can be slow.
#[derive(Default)]
pub struct App {
    account: Mutex<Option<Account>>,
    games: OnceCell<Games>,
    /// Folders the author chose for publishing.
    builds: Mutex<HashMap<u64, Build>>,
    /// The archives of the client that an admin chose for everyone.
    bundle: Mutex<Bundle>,
    /// A newer version of the client itself.
    update: Mutex<Option<Ready>>,
}

type Result<T> = std::result::Result<T, Failure>;

/// Where games and the app's own data are. MIESE_DIR allows a second account for trying things out.
fn folder(app: &AppHandle) -> Result<PathBuf> {
    if let Some(folder) = std::env::var_os("MIESE_DIR") {
        return Ok(folder.into());
    }
    Ok(app.path().local_data_dir().map_err(|_| Failure::new("storage_failed"))?.join("miese"))
}

async fn opened_games<'a>(app: &AppHandle, state: &'a App) -> Result<&'a Games> {
    let folder = folder(app)?;
    let open = || blocking(move || Games::open(folder.join("games"), folder.join("state")));
    state.games.get_or_try_init(open).await
}

async fn opened<'a>(app: &AppHandle, account: &'a mut Option<Account>) -> Result<&'a mut Account> {
    if account.is_none() {
        let folder = folder(app)?.join("state");
        let opened = tauri::async_runtime::spawn_blocking(move || Account::open(&folder, Arc::new(SystemStore)));
        *account = Some(opened.await.map_err(|_| Failure::new("storage_failed"))??);
    }
    Ok(account.as_mut().expect("it was just opened"))
}

#[tauri::command]
pub async fn session(app: AppHandle, state: State<'_, App>) -> Result<Session> {
    // The interface asks this first, so its window works.
    update::confirm();
    let mut account = state.account.lock().await;
    Ok(opened(&app, &mut account).await?.session().await)
}

/// Tells whether the hub can be reached.
#[tauri::command]
pub async fn check_hub(app: AppHandle, state: State<'_, App>) -> Result<()> {
    connection(&app, &state).await?.check().await
}

#[tauri::command]
pub async fn join(
    app: AppHandle,
    state: State<'_, App>,
    hub: String,
    invite_code: String,
    nickname: String,
    password: String,
) -> Result<Session> {
    let password = Zeroizing::new(password);
    let mut account = state.account.lock().await;
    opened(&app, &mut account).await?.join(&hub, &invite_code, &nickname, password).await
}

#[tauri::command]
pub async fn unlock(app: AppHandle, state: State<'_, App>, password: String) -> Result<Session> {
    let password = Zeroizing::new(password);
    let mut account = state.account.lock().await;
    opened(&app, &mut account).await?.unlock(password).await
}

async fn get(app: &AppHandle, state: &App, target: &str) -> Result<Value> {
    // The lock is released before the request, so that slow answers don't block others.
    let connection = opened(app, &mut *state.account.lock().await).await?.connection()?;
    connection.get(target).await
}

#[derive(Deserialize)]
pub struct GameQuery {
    q: Option<String>,
    tag: Option<String>,
    after: Option<String>,
    limit: Option<u32>,
}

impl GameQuery {
    fn target(self) -> String {
        let limit = self.limit.map(|limit| limit.to_string());
        let mut text = form_urlencoded::Serializer::new(String::new());
        for (name, value) in [("q", self.q), ("tag", self.tag), ("after", self.after), ("limit", limit)] {
            if let Some(value) = value {
                text.append_pair(name, &value);
            }
        }
        let text = text.finish();
        if text.is_empty() { "/api/v1/games".to_owned() } else { format!("/api/v1/games?{text}") }
    }
}

#[tauri::command]
pub async fn list_games(app: AppHandle, state: State<'_, App>, query: GameQuery) -> Result<Value> {
    get(&app, &state, &query.target()).await
}

#[tauri::command]
pub async fn get_game(app: AppHandle, state: State<'_, App>, game_id: String) -> Result<Value> {
    get(&app, &state, &format!("/api/v1/games/{}", segment(&game_id)?)).await
}

#[tauri::command]
pub async fn get_release(app: AppHandle, state: State<'_, App>, release_id: String) -> Result<Value> {
    get(&app, &state, &format!("/api/v1/releases/{}", segment(&release_id)?)).await
}

/// What is new in each version, a few at a time from the newest to the oldest.
#[tauri::command]
pub async fn list_releases(app: AppHandle, state: State<'_, App>, game_id: String, before: Option<u64>) -> Result<Value> {
    let before = before.map(|seq| format!("&before={seq}")).unwrap_or_default();
    get(&app, &state, &format!("/api/v1/games/{}/releases?limit=5{before}", segment(&game_id)?)).await
}

#[derive(Serialize)]
pub struct GamesHere {
    platform: Platform,
    installed: Vec<InstalledGame>,
}

#[tauri::command]
pub async fn games(app: AppHandle, state: State<'_, App>) -> Result<GamesHere> {
    Ok(GamesHere { platform: PLATFORM, installed: opened_games(&app, &state).await?.installed() })
}

#[tauri::command]
pub async fn install(
    app: AppHandle,
    state: State<'_, App>,
    game_id: String,
    release_id: String,
    on_progress: Channel<u64>,
) -> Result<InstalledGame> {
    let connection = opened(&app, &mut *state.account.lock().await).await?.connection()?;
    let games = opened_games(&app, &state).await?;
    // A closed window no longer listens, which is fine.
    let progress = move |received| drop(on_progress.send(received));
    games.install(&connection, segment(&game_id)?, segment(&release_id)?, progress).await
}

#[tauri::command]
pub async fn play(app: AppHandle, state: State<'_, App>, game_id: String) -> Result<()> {
    let games = opened_games(&app, &state).await?.clone();
    blocking(move || games.play(&game_id)).await
}

/// Tells whether files that did not come with the game were kept.
#[tauri::command]
pub async fn uninstall(app: AppHandle, state: State<'_, App>, game_id: String) -> Result<bool> {
    let games = opened_games(&app, &state).await?.clone();
    blocking(move || games.uninstall(&game_id)).await
}

/// Shows the folder of an installed game in the file manager.
#[tauri::command]
pub async fn browse_game(app: AppHandle, state: State<'_, App>, game_id: String) -> Result<()> {
    let folder = opened_games(&app, &state).await?.folder(&game_id)?;
    let mut opener = Command::new(if cfg!(windows) { "explorer" } else { OPENER });
    opener.arg(folder);
    start(opener)
}

/// How many people can play together.
#[derive(Deserialize, Serialize)]
pub struct Players {
    min: u32,
    max: u32,
}

#[tauri::command]
pub async fn create_game(
    app: AppHandle,
    state: State<'_, App>,
    game_id: String,
    title: String,
    description: String,
    tags: Vec<String>,
    players: Players,
) -> Result<Value> {
    let game = json!({ "game_id": game_id, "title": title, "description_md": description, "tags": tags, "players": players });
    change(&app, &state, Method::POST, "/api/v1/games", Body::Json(&game)).await
}

async fn change(app: &AppHandle, state: &App, method: Method, target: &str, body: Body<'_>) -> Result<Value> {
    let connection = opened(app, &mut *state.account.lock().await).await?.connection()?;
    connection.change(method, target, body).await
}

#[tauri::command]
pub async fn edit_game(
    app: AppHandle,
    state: State<'_, App>,
    game_id: String,
    title: String,
    description: String,
    tags: Vec<String>,
    players: Players,
) -> Result<Value> {
    let edited = json!({ "title": title, "description_md": description, "tags": tags, "players": players });
    change(&app, &state, Method::PUT, &format!("/api/v1/games/{}", segment(&game_id)?), Body::Json(&edited)).await
}

/// Takes a JPEG image in base64, or nothing to remove the picture.
#[tauri::command]
pub async fn set_picture(app: AppHandle, state: State<'_, App>, game_id: String, jpeg: Option<String>) -> Result<Value> {
    let target = format!("/api/v1/games/{}/picture", segment(&game_id)?);
    let Some(jpeg) = jpeg else { return change(&app, &state, Method::DELETE, &target, Body::Nothing).await };
    change(&app, &state, Method::PUT, &target, picture(&jpeg)?).await
}

fn picture(jpeg: &str) -> Result<Body<'static>> {
    Ok(Body::Jpeg(BASE64_STANDARD.decode(jpeg).map_err(|_| Failure::new("picture_invalid"))?))
}

/// Takes a JPEG image in base64.
#[tauri::command]
pub async fn add_screenshot(app: AppHandle, state: State<'_, App>, game_id: String, jpeg: String) -> Result<Value> {
    let target = format!("/api/v1/games/{}/screenshots", segment(&game_id)?);
    change(&app, &state, Method::POST, &target, picture(&jpeg)?).await
}

#[tauri::command]
pub async fn remove_screenshot(app: AppHandle, state: State<'_, App>, game_id: String, sha256: String) -> Result<Value> {
    let target = format!("/api/v1/games/{}/screenshots/{}", segment(&game_id)?, segment(&sha256)?);
    change(&app, &state, Method::DELETE, &target, Body::Nothing).await
}

#[tauri::command]
pub async fn get_picture(app: AppHandle, state: State<'_, App>, sha256: String) -> Result<String> {
    let connection = opened(&app, &mut *state.account.lock().await).await?.connection()?;
    connection.get_picture(segment(&sha256)?).await
}

/// Lets the author choose a folder. The interface only gets a number for it, so that it can
/// never publish a folder that nobody chose.
#[derive(Serialize)]
pub struct ChosenBuild {
    id: u64,
    #[serde(flatten)]
    summary: BuildSummary,
}

#[tauri::command]
pub async fn choose_build(app: AppHandle, state: State<'_, App>, os: System) -> Result<Option<ChosenBuild>> {
    let dialog = app.dialog().file().set_title("Folder with the finished game");
    let build = blocking(move || {
        let folder = dialog.blocking_pick_folder().and_then(|folder| folder.into_path().ok());
        folder.map(|folder| Build::read(folder, os)).transpose()
    });
    let Some(build) = build.await? else { return Ok(None) };
    let summary = build.summary();
    let mut builds = state.builds.lock().await;
    let id = builds.len() as u64 + 1;
    builds.insert(id, build);
    Ok(Some(ChosenBuild { id, summary }))
}

#[derive(Deserialize)]
pub struct BuildChoice {
    id: u64,
    program: String,
}

#[tauri::command]
pub async fn publish(
    app: AppHandle,
    state: State<'_, App>,
    game_id: String,
    version: String,
    notes: String,
    builds: Vec<BuildChoice>,
    on_progress: Channel<Progress>,
) -> Result<Value> {
    let connection = opened(&app, &mut *state.account.lock().await).await?.connection()?;
    let known = state.builds.lock().await;
    let builds = builds.into_iter().map(|choice| Some((known.get(&choice.id)?.clone(), choice.program))).collect::<Option<Vec<_>>>();
    drop(known);
    let builds = builds.ok_or_else(|| Failure::new("invalid_request"))?;
    let new = NewRelease { game_id: segment(&game_id)?, version: &version, notes: &notes, builds };
    let folder = folder(&app)?.join("state").join("uploads");
    // A closed window no longer listens, which is fine.
    crate::publish::publish(&connection, &folder, new, move |progress| drop(on_progress.send(progress))).await
}

fn client(app: &AppHandle) -> Result<update::Client> {
    let program = update::program().ok_or_else(|| Failure::new("storage_failed"))?;
    Ok(update::Client::new(program, folder(app)?.join("state")))
}

/// Looks for a newer client, prepares it, and returns its version.
#[tauri::command]
pub async fn check_update(app: AppHandle, state: State<'_, App>) -> Result<Option<String>> {
    if !update::enabled() {
        return Ok(None);
    }
    let (connection, hub_pubkey) = {
        let mut account = state.account.lock().await;
        let account = opened(&app, &mut account).await?;
        (account.connection()?, account.hub_pubkey().await?)
    };
    let mut ready = state.update.lock().await;
    *ready = client(&app)?.prepare(&connection, &hub_pubkey, ready.clone()).await?;
    Ok(ready.as_ref().map(|ready| ready.version.clone()))
}

/// Switches to the prepared version. If that works, this client quits.
#[tauri::command]
pub async fn restart_update(app: AppHandle, state: State<'_, App>) -> Result<()> {
    if opened_games(&app, &state).await?.is_busy() {
        return Err(Failure::new("update_busy"));
    }
    let mut ready = state.update.lock().await;
    let (client, next) = (client(&app)?, ready.take().ok_or_else(|| Failure::new("invalid_request"))?);
    blocking(move || client.restart(&next)).await?;
    app.exit(0);
    Ok(())
}

async fn connection(app: &AppHandle, state: &App) -> Result<Connection> {
    opened(app, &mut *state.account.lock().await).await?.connection()
}

#[tauri::command]
pub async fn list_users(app: AppHandle, state: State<'_, App>, after: Option<String>) -> Result<Value> {
    let after = after.as_deref().map(segment).transpose()?;
    admin::users(&connection(&app, &state).await?, after).await
}

#[tauri::command]
pub async fn list_invites(app: AppHandle, state: State<'_, App>, after: Option<String>) -> Result<Value> {
    let after = after.as_deref().map(segment).transpose()?;
    admin::invites(&connection(&app, &state).await?, after).await
}

#[tauri::command]
pub async fn create_invite(app: AppHandle, state: State<'_, App>, role: String, seconds: u32) -> Result<Value> {
    admin::create_invite(&connection(&app, &state).await?, &role, seconds).await
}

#[tauri::command]
pub async fn revoke_invite(app: AppHandle, state: State<'_, App>, invite_id: String) -> Result<Value> {
    admin::revoke_invite(&connection(&app, &state).await?, segment(&invite_id)?).await
}

#[tauri::command]
pub async fn withdraw_game(app: AppHandle, state: State<'_, App>, game_id: String, reason: Option<String>) -> Result<Value> {
    let target = format!("/api/v1/games/{}", segment(&game_id)?);
    admin::withdraw(&connection(&app, &state).await?, &target, reason.as_deref()).await
}

#[tauri::command]
pub async fn withdraw_release(app: AppHandle, state: State<'_, App>, release_id: String, reason: Option<String>) -> Result<Value> {
    let target = format!("/api/v1/releases/{}", segment(&release_id)?);
    admin::withdraw(&connection(&app, &state).await?, &target, reason.as_deref()).await
}

#[tauri::command]
pub async fn choose_version(
    app: AppHandle,
    state: State<'_, App>,
    game_id: String,
    release_id: Option<String>,
    required: bool,
) -> Result<Value> {
    admin::choose_version(&connection(&app, &state).await?, segment(&game_id)?, release_id.as_deref(), required).await
}

/// Lets an admin choose the finished client for one system, or a folder with all of them.
#[tauri::command]
pub async fn choose_client(app: AppHandle, state: State<'_, App>, system: Option<String>) -> Result<Option<BundleSummary>> {
    let dialog = app.dialog().file();
    let chosen = blocking(move || {
        let path = match system.as_deref() {
            None => dialog.set_title("Folder release/hub with the finished client").blocking_pick_folder(),
            Some("windows") => dialog.set_title("Client for Windows").add_filter("zip", &["zip"]).blocking_pick_file(),
            Some(_) => dialog.set_title("Client for Linux or macOS").add_filter("tar.gz", &["gz"]).blocking_pick_file(),
        };
        let path = path.and_then(|path| path.into_path().ok());
        path.map(|path| match system {
            None => Bundle::read(&path),
            Some(system) => Bundle::single(&system, path),
        })
        .transpose()
    });
    let Some(chosen) = chosen.await? else { return Ok(None) };
    let summary = chosen.summary();
    state.bundle.lock().await.add(chosen);
    Ok(Some(summary))
}

/// Publishes the archives that were chosen last for these systems.
#[tauri::command]
pub async fn publish_client(
    app: AppHandle,
    state: State<'_, App>,
    version: String,
    systems: Vec<String>,
    on_progress: Channel<Progress>,
) -> Result<Value> {
    let bundle = state.bundle.lock().await.clone();
    let connection = connection(&app, &state).await?;
    bundle.publish(&version, &systems, &connection, move |progress| drop(on_progress.send(progress))).await
}

#[tauri::command]
pub fn version(app: AppHandle) -> String {
    app.package_info().version.to_string()
}

/// Opens the source code in the browser. The interface can't choose the address.
#[tauri::command]
pub fn open_source() -> Result<()> {
    const ADDRESS: &str = "https://github.com/miese-gg/lan";
    let mut opener = Command::new(if cfg!(windows) { "rundll32" } else { OPENER });
    if cfg!(windows) {
        opener.arg("url.dll,FileProtocolHandler");
    }
    opener.arg(ADDRESS);
    start(opener)
}

/// Opens files, folders, and addresses with the program that the user prefers.
const OPENER: &str = if cfg!(target_os = "macos") { "open" } else { "xdg-open" };

fn start(mut program: Command) -> Result<()> {
    // The setting is only meant for the client's own window.
    let mut child = program.env_remove(crate::WEBKIT_SETTING).spawn().map_err(|_| Failure::new("not_opened"))?;
    std::thread::spawn(move || drop(child.wait()));
    Ok(())
}

/// IDs become part of an address, so they must not contain anything with a meaning there.
fn segment(id: &str) -> Result<&str> {
    let plain = !id.is_empty() && id.chars().all(|c| c.is_ascii_alphanumeric() || "-_@".contains(c));
    if plain { Ok(id) } else { Err(Failure::new("invalid_request")) }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn builds_safe_addresses() {
        let query = GameQuery { q: Some("ä & b=1#?".into()), tag: None, after: Some("quake".into()), limit: Some(5) };
        assert_eq!(query.target(), "/api/v1/games?q=%C3%A4+%26+b%3D1%23%3F&after=quake&limit=5");
        assert_eq!(GameQuery { q: None, tag: None, after: None, limit: None }.target(), "/api/v1/games");
        assert_eq!(segment("@miese-client"), Ok("@miese-client"));
        for id in ["", "..", "a/b", "a?b", "a#b", "a%2fb", "ä"] {
            assert!(segment(id).is_err(), "{id}");
        }
    }
}
