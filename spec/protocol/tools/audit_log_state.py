"""Test model for audit entries and reading the log."""

from __future__ import annotations

from typing import Any

USER, HOST, CODE = "user", "host", "code"
# action: (allowed actors, exact detail fields)
ACTIONS: dict[str, tuple[set[str], set[str]]] = {
    "invite_create": ({USER, HOST}, {"invite_id", "role"}),
    "invite_revoke": ({USER}, {"invite_id"}),
    "invite_redeem": ({CODE}, {"invite_id", "user_id", "role"}),
    "recovery_create": ({USER, HOST}, {"recovery_id", "user_id", "kind"}),
    "recovery_revoke": ({USER, HOST}, {"recovery_id", "user_id"}),
    "recovery_redeem": ({CODE}, {"recovery_id", "user_id", "kind"}),
    "key_rotate": ({USER}, {"user_id"}),
    "browser_code_create": ({USER, HOST}, {"user_id", "purpose"}),
    "browser_login": ({CODE}, {"user_id", "purpose"}),
    "artifact_create": ({USER}, {"sha256"}),
    "game_create": ({USER}, {"game_id"}),
    "game_edit": ({USER}, {"game_id"}),
    "picture_set": ({USER}, {"game_id", "sha256"}),
    "picture_remove": ({USER}, {"game_id"}),
    "release_publish": ({USER, HOST}, {"game_id", "release_id", "version"}),
    "release_yank": ({USER}, {"game_id", "release_id", "reason"}),
    "release_unyank": ({USER}, {"game_id", "release_id"}),
    "game_yank": ({USER}, {"game_id", "reason"}),
    "game_unyank": ({USER}, {"game_id"}),
    "version_choose": ({USER}, {"game_id", "version_rule", "release_id"}),
}


def entry_allowed(entry: dict[str, Any]) -> bool:
    """Check the per-action rules. The caller validates the AuditEntry schema separately."""
    if entry["action"] not in ACTIONS:
        return False
    actors, fields = ACTIONS[entry["action"]]
    details = entry["details"]
    if entry["actor_type"] not in actors or set(details) != fields:
        return False
    if entry["action"] == "release_publish" and (entry["actor_type"] == HOST) != (details["game_id"] == "@miese-client"):
        return False
    if entry["action"] == "version_choose":
        return (details["version_rule"] == "newest") == (details["release_id"] is None)
    return details.get("release_id", "") is not None


def read(entries: list[dict[str, Any]], roles: dict[str, str], operation: dict[str, Any]) -> dict[str, Any]:
    if operation["user_id"] is None:
        return {"status": 401, "error": "authentication_required"}
    if roles[operation["user_id"]] != "admin":
        return {"status": 403, "error": "admin_required"}
    query = operation["query"]
    matches = [
        entry["seq"]
        for entry in sorted(entries, key=lambda item: item["seq"], reverse=True)
        if entry["seq"] < query.get("before", entry["seq"] + 1)
        and query.get("action", entry["action"]) == entry["action"]
        and ("user_id" not in query or query["user_id"] in (entry["actor_user_id"], entry["details"].get("user_id")))
    ]
    page = matches[: query.get("limit", 50)]
    return {"status": 200, "seqs": page, "next_before": page[-1] if len(matches) > len(page) else None}
