//! Everything the interface can ask for. Secrets go in, but never come back out.

use std::path::PathBuf;
use std::sync::Arc;

use serde::Deserialize;
use serde_json::Value;
use tauri::{AppHandle, Manager, State};
use tokio::sync::Mutex;
use url::form_urlencoded;
use zeroize::Zeroizing;

use crate::account::{Account, Session, SystemStore};
use crate::hub::Failure;

/// The account is opened on first use, because the password store can be slow.
#[derive(Default)]
pub struct App(Mutex<Option<Account>>);

type Result<T> = std::result::Result<T, Failure>;

/// Where the app keeps its own data. MIESE_STATE_DIR allows a second account for trying things out.
fn state_folder(app: &AppHandle) -> Result<PathBuf> {
    if let Some(folder) = std::env::var_os("MIESE_STATE_DIR") {
        return Ok(folder.into());
    }
    let base = app.path().local_data_dir().map_err(|_| Failure::new("storage_failed"))?;
    Ok(base.join("miese").join("state"))
}

async fn opened<'a>(app: &AppHandle, account: &'a mut Option<Account>) -> Result<&'a mut Account> {
    if account.is_none() {
        let folder = state_folder(app)?;
        let opened = tauri::async_runtime::spawn_blocking(move || Account::open(&folder, Arc::new(SystemStore)));
        *account = Some(opened.await.map_err(|_| Failure::new("storage_failed"))??);
    }
    Ok(account.as_mut().expect("it was just opened"))
}

#[tauri::command]
pub async fn session(app: AppHandle, state: State<'_, App>) -> Result<Session> {
    let mut account = state.0.lock().await;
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
    let mut account = state.0.lock().await;
    opened(&app, &mut account).await?.join(&hub, &invite_code, &nickname, password).await
}

#[tauri::command]
pub async fn unlock(app: AppHandle, state: State<'_, App>, password: String) -> Result<Session> {
    let password = Zeroizing::new(password);
    let mut account = state.0.lock().await;
    opened(&app, &mut account).await?.unlock(password).await
}

async fn get(app: &AppHandle, state: &App, target: &str) -> Result<Value> {
    // The lock is released before the request, so that slow answers don't block others.
    let connection = opened(app, &mut *state.0.lock().await).await?.connection()?;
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
