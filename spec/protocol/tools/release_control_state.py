"""Test model for withdrawing releases/games, version rules, and the client's play decision."""

from __future__ import annotations

from typing import Any

AUDIT_ACTIONS = {
    "yank_release": "release_yank",
    "undo_release": "release_unyank",
    "yank_game": "game_yank",
    "undo_game": "game_unyank",
    "choose": "version_choose",
}


def rejection(status: int, error: str) -> dict[str, Any]:
    return {"status": status, "error": error}


def latest_seq(game: dict[str, Any]) -> int | None:
    return max((item["version_seq"] for item in game["releases"].values() if item["yank_reason"] is None), default=None)


def view(game: dict[str, Any]) -> dict[str, Any]:
    selected = game["selected"]
    return {
        "yank_reason": game["yank_reason"],
        "version_rule": game["rule"],
        "latest_seq": latest_seq(game),
        "selected_seq": game["releases"][selected]["version_seq"] if selected else None,
        "yanked_seqs": sorted(item["version_seq"] for item in game["releases"].values() if item["yank_reason"] is not None),
    }


def find_release(state: dict[str, Any], release_id: str) -> tuple[str, dict[str, Any]] | None:
    return next(((game_id, game) for game_id, game in state["games"].items() if release_id in game["releases"]), None)


def authorize(state: dict[str, Any], operation: dict[str, Any], owner: str | None) -> dict[str, Any] | None:
    """Return a rejection, or None if the actor may continue. `owner` is set only for release withdrawal."""
    is_admin = state["roles"][operation["user_id"]] == "admin"
    if operation["client"] == "panel":
        if not is_admin:
            return rejection(403, "admin_required")
        if operation["action"].startswith("undo_"):
            return rejection(403, "admin_desktop_required")
        return None
    if is_admin or operation["user_id"] == owner:
        return None
    return rejection(403, "release_ownership_rejected" if owner else "admin_required")


def evaluate(state: dict[str, Any], operation: dict[str, Any]) -> dict[str, Any]:
    action, release_id = operation["action"], operation.get("release_id")
    on_release = action in {"yank_release", "undo_release"}
    if on_release:
        found = find_release(state, release_id)
        game_id, game = found if found else (None, None)
        owner = game["owner"] if game and action == "yank_release" else None
        if found is None and state["roles"][operation["user_id"]] != "admin":
            return rejection(404, "release_not_found")
    else:
        game_id = operation["game_id"]
        game, owner = state["games"].get(game_id), None

    denied = authorize(state, operation, owner)
    if denied:
        return denied
    if game is None:
        return rejection(404, "release_not_found" if on_release else "game_not_found")

    changes: list[tuple[dict[str, Any], str, Any]] = []
    detail: Any = None
    if action in {"yank_release", "yank_game", "undo_release", "undo_game"}:
        target = game["releases"][release_id] if on_release else game
        detail = operation["reason"] if action.startswith("yank_") else None
        if (target["yank_reason"] is None) != (detail is None):
            changes.append((target, "yank_reason", detail))
            if action == "yank_release" and game["selected"] == release_id:
                changes += [(game, "selected", None), (game, "rule", "newest")]
    else:
        assert action == "choose"
        if release_id is not None:
            found = find_release(state, release_id)
            if found is None:
                return rejection(404, "release_not_found")
            if found[0] != game_id:
                return rejection(409, "release_game_mismatch")
            if game["yank_reason"] is not None or game["releases"][release_id]["yank_reason"] is not None:
                return rejection(409, "release_state_rejected")
        detail = "newest" if release_id is None else "required" if operation["required"] else "recommended"
        if (game["selected"], game["rule"]) != (release_id, detail):
            changes += [(game, "selected", release_id), (game, "rule", detail)]

    if changes:
        if not operation["commit_ok"]:
            return rejection(503, "game_unavailable")
        for target, field, value in changes:
            target[field] = value
        state["audit"].append({"action": AUDIT_ACTIONS[action], "actor": operation["user_id"], "game_id": game_id, "release_id": release_id, "detail": detail})
    return {"status": 200, "game": view(game)}


def play_decision(game: dict[str, Any] | None, installed_seq: int, has_build: bool) -> dict[str, Any]:
    """What a client does with an installed game. `game` is None when the hub cannot be reached."""
    if game is None:
        return {"can_play": True, "offer_seq": None, "warn_withdrawn": False, "warn_older": False}
    if game["yank_reason"] is not None:
        return {"can_play": True, "offer_seq": None, "warn_withdrawn": True, "warn_older": False}
    offered = game["selected_seq"] or game["latest_seq"]
    withdrawn = installed_seq in game["yanked_seqs"]
    differs = has_build and offered is not None and offered != installed_seq
    must_switch = differs and game["version_rule"] == "required"
    offer = offered if must_switch or (differs and (offered > installed_seq or withdrawn)) else None
    return {
        "can_play": not must_switch,
        "offer_seq": offer,
        "warn_withdrawn": withdrawn,
        "warn_older": offer is not None and offer < installed_seq,
    }
