"""Test model for live connections, messages, and client reactions."""

from __future__ import annotations

from typing import Any

MAX_CONNECTIONS = 5
CHANGES = {
    "game_create", "game_edit", "picture_set", "picture_remove", "release_publish", "release_yank", "release_unyank", "game_yank", "game_unyank",
    "version_choose",
}


def rejection(status: int, error: str) -> dict[str, Any]:
    return {"status": status, "error": error}


def connect(state: dict[str, Any], operation: dict[str, Any]) -> dict[str, Any]:
    if not operation["is_upgrade"]:
        return rejection(400, "invalid_request")
    if operation["nip98"] is not None:
        # Binding, signature, and replay checks have their own NIP-98 vectors.
        nip98 = operation["nip98"]
        if nip98["url"] != state["http_url"] or not nip98["valid"]:
            return rejection(401, "authentication_required")
        credential, user = "key", state["keys"].get(nip98["key"])
        credential_id = nip98["key"]
    else:
        session = state["sessions"].get(operation["cookie"])
        if session is None or operation["now"] >= session["expires_at"]:
            return rejection(401, "authentication_required")
        if operation["origin"] != state["origin"]:
            return rejection(403, "browser_request_rejected")
        credential, user, credential_id = "session", session["user_id"], operation["cookie"]
    if user is None:
        return rejection(401, "authentication_required")
    open_count = sum(item["user_id"] == user and item["closed"] is None for item in state["connections"].values())
    if open_count >= MAX_CONNECTIONS:
        return rejection(429, "rate_limited")
    state["connections"][operation["id"]] = {
        "user_id": user, "credential": credential, "credential_id": credential_id, "messages": [], "closed": None,
    }
    return {"status": 101}


def close(state: dict[str, Any], code: int, matches: Any) -> None:
    for connection in state["connections"].values():
        if connection["closed"] is None and matches(connection):
            connection["closed"] = code


def evaluate(state: dict[str, Any], operation: dict[str, Any]) -> dict[str, Any] | None:
    action = operation["action"]
    if action == "connect":
        return connect(state, operation)
    if action == "change":
        assert operation["change"] in CHANGES
        if operation["committed"] and operation["changed"]:
            for connection in state["connections"].values():
                if connection["closed"] is None:
                    connection["messages"].append({"type": "game_changed", "game_id": operation["game_id"]})
    elif action == "replace_key":
        user = operation["user_id"]
        state["keys"] = {key: owner for key, owner in state["keys"].items() if owner != user} | {operation["new_key"]: user}
        state["sessions"] = {key: item for key, item in state["sessions"].items() if item["user_id"] != user}
        close(state, 4401, lambda item: item["user_id"] == user)
    elif action == "logout":
        del state["sessions"][operation["cookie"]]
        close(state, 4401, lambda item: item["credential_id"] == operation["cookie"])
    elif action == "time":
        expired = {key for key, item in state["sessions"].items() if operation["now"] >= item["expires_at"]}
        close(state, 4401, lambda item: item["credential_id"] in expired)
    elif action == "client_message":
        close(state, 1008, lambda item: item is state["connections"][operation["id"]])
    elif action == "stop_hub":
        close(state, 1001, lambda item: True)
    else:
        raise AssertionError(f"unknown action {action}")
    return None


def should_fetch(message: dict[str, Any], installed: list[str], visible: list[str]) -> str | None:
    """Return the game a client reads after a message, or None."""
    if message["type"] != "game_changed":
        return None
    return message["game_id"] if message["game_id"] in {*installed, *visible} else None


def reconnect_wait(failures: int) -> int:
    """Seconds before the next attempt, before the random variation of up to 20 percent."""
    return min(60, 2**failures)
