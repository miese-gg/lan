"""Deterministic game-creation and catalogue model."""

from __future__ import annotations

import unicodedata
from typing import Any

RESERVED_GAME_ID = "@miese-client"


def rejection(status: int, error: str, reason: str) -> dict[str, Any]:
    return {"status": status, "error": error, "reason": reason}


def success(status: int, **values: Any) -> dict[str, Any]:
    return {"status": status, "error": None, "reason": "ok", **values}


def fold(value: str) -> str:
    return unicodedata.normalize("NFC", unicodedata.normalize("NFC", value).casefold())


def view(state: dict[str, Any], game_id: str) -> dict[str, Any]:
    game = state["games"][game_id]
    sequences = [release["version_seq"] for release in game["releases"]]
    available = [release["version_seq"] for release in game["releases"] if not release["yanked"]]
    return {
        "game_id": game_id,
        "title": game["title"],
        "description_md": game["description_md"],
        "tags": game["tags"],
        "players": game["players"],
        "owner_user_id": game["owner_user_id"],
        "yanked": game["yanked"],
        "next_version_seq": max(sequences, default=0) + 1,
        "latest_version_seq": max(available, default=None),
    }


def create(state: dict[str, Any], operation: dict[str, Any], user_id: str) -> dict[str, Any]:
    request = operation["request"]
    game_id = request["game_id"]
    tags = sorted(request["tags"])
    existing = state["games"].get(game_id)
    if existing is not None:
        same = (
            existing["owner_user_id"] == user_id
            and not existing["yanked"]
            and existing["title"] == request["title"]
            and existing["description_md"] == request["description_md"]
            and existing["tags"] == tags
            and existing["players"] == request.get("players")
        )
        if same:
            return success(200, game=view(state, game_id))
        return rejection(409, "game_id_conflict", "game_id_conflict")
    if not operation["commit_ok"]:
        return rejection(503, "game_unavailable", "commit_failed")
    state["games"][game_id] = {
        "title": request["title"],
        "description_md": request["description_md"],
        "tags": tags,
        "players": request.get("players"),
        "owner_user_id": user_id,
        "yanked": False,
        "releases": [],
    }
    state["audit_events"] += 1
    return success(201, game=view(state, game_id))


def list_games(state: dict[str, Any], query: dict[str, Any]) -> dict[str, Any]:
    matches = []
    for game_id, game in sorted(state["games"].items()):
        if game["yanked"] or game_id == RESERVED_GAME_ID:
            continue
        if "after" in query and game_id <= query["after"]:
            continue
        if "tag" in query and query["tag"] not in game["tags"]:
            continue
        if "q" in query and not any(fold(query["q"]) in fold(text) for text in (game["title"], game_id)):
            continue
        matches.append(game_id)
    page = matches[: query.get("limit", 50)]
    return success(200, game_ids=page, next_after=page[-1] if len(matches) > len(page) else None)


def evaluate(state: dict[str, Any], operation: dict[str, Any]) -> dict[str, Any]:
    key = state["keys"].get(operation["auth_pubkey"])
    if key is None or key["status"] != "active":
        return rejection(401, "authentication_required", "auth_rejected")
    if operation["action"] == "create":
        return create(state, operation, key["user_id"])
    if operation["action"] == "get":
        if operation["game_id"] not in state["games"]:
            return rejection(404, "game_not_found", "game_not_found")
        return success(200, game=view(state, operation["game_id"]))
    if operation["action"] == "list":
        return list_games(state, operation["query"])
    raise AssertionError(f"unknown action {operation['action']}")
