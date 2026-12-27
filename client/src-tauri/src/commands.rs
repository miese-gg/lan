//! Everything the interface can ask for. Secrets go in, but never come back out.

use std::path::PathBuf;
use std::sync::Arc;

use serde::{Deserialize, Serialize};
use serde_json::Value;
use tauri::ipc::Channel;
use tauri::{AppHandle, Manager, State};
use tokio::sync::{Mutex, OnceCell};
use url::form_urlencoded;
use zeroize::Zeroizing;

use crate::account::{Account, Session, SystemStore, blocking};
use crate::games::{Games, InstalledGame, PLATFORM, Platform};
use crate::hub::Failure;

/// Both are opened on first use, because disks and password stores can be slow.
#[derive(Default)]
pub struct App {
    account: Mutex<Option<Account>>,
    games: OnceCell<Games>,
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
    let mut account = state.account.lock().await;
    Ok(opened(&app, &mut account).await?.session().await)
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
