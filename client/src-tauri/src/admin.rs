//! What admins can do. The hub checks the role again for every request.

use reqwest::Method;
use serde_json::{Value, json};

use crate::account::Connection;
use crate::hub::{Body, Failure};

type Result = std::result::Result<Value, Failure>;

/// Returns one page of users in the order of their IDs.
pub async fn users(hub: &Connection, after: Option<&str>) -> Result {
    page(hub, "users", after).await
}

/// Returns one page of invites, the newest first.
pub async fn invites(hub: &Connection, after: Option<&str>) -> Result {
    page(hub, "invites", after).await
}

async fn page(hub: &Connection, list: &str, after: Option<&str>) -> Result {
    let after = after.map(|id| format!("&after={id}")).unwrap_or_default();
    hub.get(&format!("/api/v1/admin/{list}?limit=100{after}")).await
}

/// The answer is the only one that contains the code of an admin invite.
pub async fn create_invite(hub: &Connection, role: &str, seconds: u32) -> Result {
    let invite = json!({ "role": role, "expires_in_seconds": seconds });
    hub.change(Method::POST, "/api/v1/admin/invites", Body::Json(&invite)).await
}

pub async fn revoke_invite(hub: &Connection, id: &str) -> Result {
    hub.change(Method::POST, &format!("/api/v1/admin/invites/{id}/revoke"), Body::Nothing).await
}

/// Withdraws a game or a release, or without a reason, makes it available again.
pub async fn withdraw(hub: &Connection, target: &str, reason: Option<&str>) -> Result {
    let target = format!("{target}/yank");
    match reason {
        Some(reason) => hub.change(Method::POST, &target, Body::Json(&json!({ "reason": reason }))).await,
        None => hub.change(Method::DELETE, &target, Body::Nothing).await,
    }
}

/// Recommends or requires a release. Without one, everyone is offered the newest.
pub async fn choose_version(hub: &Connection, game_id: &str, release_id: Option<&str>, required: bool) -> Result {
    let choice = json!({ "release_id": release_id, "required": required });
    hub.change(Method::PUT, &format!("/api/v1/admin/games/{game_id}/version"), Body::Json(&choice)).await
}

#[cfg(test)]
mod tests;
