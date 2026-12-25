"""Deterministic model of admin user listing, invites, and recovery codes."""

from __future__ import annotations

import hashlib
import unicodedata
from typing import Any

RECOVERY_LIFETIME = 900
DEFAULT_INVITE_LIFETIME = 86400


def rejection(status: int, error: str, reason: str) -> dict[str, Any]:
    return {"status": status, "error": error, "reason": reason}


def success(status: int, **values: Any) -> dict[str, Any]:
    return {"status": status, "error": None, "reason": "ok", **values}


def code_hash(code: str) -> str:
    return hashlib.sha256(code.encode("utf-8")).hexdigest()


def fold(value: str) -> str:
    return unicodedata.normalize("NFC", unicodedata.normalize("NFC", value).casefold())


def status_of(code: dict[str, Any], now: int) -> str:
    if code["used_at"] is not None:
        return "used"
    if code["revoked_at"] is not None:
        return "revoked"
    return "open" if now < code["expires_at"] else "expired"


def audit(state: dict[str, Any], action: str, subject: str, actor: str | None) -> None:
    state["audit"].append({"action": action, "subject": subject, "actor": actor})


def authorize(state: dict[str, Any], operation: dict[str, Any]) -> dict[str, Any] | None:
    """Authentication, panel request checks, current role, then desktop-only operations."""
    if not operation["authenticated"]:
        return rejection(401, "authentication_required", "auth_rejected")
    mutation = not operation["action"].startswith("list_")
    if mutation and operation["via"] == "panel" and not operation["csrf_origin_ok"]:
        return rejection(403, "browser_request_rejected", "csrf_origin_rejected")
    if state["users"][operation["user_id"]]["role"] != "admin":
        return rejection(403, "admin_required", "not_admin")
    desktop_only = operation["action"] == "create_recovery" or (
        operation["action"] == "create_invite" and operation["role"] == "admin"
    )
    if desktop_only and operation["via"] != "desktop":
        return rejection(403, "admin_desktop_required", "panel_forbidden")
    return None


def list_users(state: dict[str, Any], operation: dict[str, Any]) -> dict[str, Any]:
    matches = [
        user_id
        for user_id, user in sorted(state["users"].items())
        if user_id > operation.get("after", "") and fold(operation.get("q", "")) in fold(user["nickname"])
    ]
    page = matches[: operation.get("limit", 50)]
    return success(200, ids=page, next_after=page[-1] if len(matches) > len(page) else None)


def list_invites(state: dict[str, Any], operation: dict[str, Any]) -> dict[str, Any]:
    now = operation["now"]
    ordered = sorted(state["invites"].items(), key=lambda item: (item[1]["created_at"], item[0]), reverse=True)
    if "after" in operation:
        position = [invite_id for invite_id, _ in ordered].index(operation["after"])
        ordered = ordered[position + 1 :]
    entries = []
    for invite_id, invite in ordered:
        status = status_of(invite, now)
        if operation.get("status") in (None, status):
            entries.append({"id": invite_id, "status": status, "code": invite["code"] if status == "open" else None})
    page = entries[: operation.get("limit", 50)]
    return success(200, invites=page, next_after=page[-1]["id"] if len(entries) > len(page) else None)


def create_invite(state: dict[str, Any], operation: dict[str, Any], actor: str | None) -> dict[str, Any]:
    if not operation["commit_ok"]:
        return rejection(503, "admin_unavailable", "commit_failed")
    now = operation["now"]
    state["invites"][operation["id"]] = {
        "role": operation["role"],
        "code": operation["code"] if operation["role"] == "member" else None,
        "code_hash": code_hash(operation["code"]),
        "created_at": now,
        "expires_at": now + operation.get("expires_in_seconds", DEFAULT_INVITE_LIFETIME),
        "used_at": None,
        "revoked_at": None,
    }
    audit(state, "invite_create", operation["id"], actor)
    return success(201, code=operation["code"], expires_at=state["invites"][operation["id"]]["expires_at"])


def create_recovery(state: dict[str, Any], operation: dict[str, Any], actor: str | None) -> dict[str, Any]:
    if operation["target_user_id"] not in state["users"]:
        return rejection(404, "user_not_found", "user_not_found")
    if not operation["commit_ok"]:
        return rejection(503, "admin_unavailable", "commit_failed")
    now = operation["now"]
    for recovery_id, code in state["recovery_codes"].items():
        if code["user_id"] == operation["target_user_id"] and status_of(code, now) in {"open", "expired"}:
            code["revoked_at"] = now
            audit(state, "recovery_revoke", recovery_id, actor)
    state["recovery_codes"][operation["id"]] = {
        "user_id": operation["target_user_id"],
        "kind": operation["kind"],
        "code_hash": code_hash(operation["code"]),
        "expires_at": now + RECOVERY_LIFETIME,
        "used_at": None,
        "revoked_at": None,
    }
    audit(state, "recovery_create", operation["id"], actor)
    return success(201, code=operation["code"], expires_at=now + RECOVERY_LIFETIME)


def revoke(state: dict[str, Any], operation: dict[str, Any], collection: str, prefix: str) -> dict[str, Any]:
    code = state[collection].get(operation["id"])
    if code is None:
        error = "invite_not_found" if prefix == "invite" else "recovery_code_not_found"
        return rejection(404, error, error)
    if code["used_at"] is not None:
        return rejection(409, "code_already_used", "code_already_used")
    if code["revoked_at"] is None:
        if not operation["commit_ok"]:
            return rejection(503, "admin_unavailable", "commit_failed")
        code["revoked_at"] = operation["now"]
        audit(state, f"{prefix}_revoke", operation["id"], operation["user_id"])
    return success(200, revoked_at=code["revoked_at"])


def redeem(state: dict[str, Any], operation: dict[str, Any], collection: str, prefix: str) -> dict[str, Any]:
    """Only code state is modelled; registration and recovery have their own vector families."""
    for code_id, code in state[collection].items():
        if code["code_hash"] == code_hash(operation["code"]) and status_of(code, operation["now"]) == "open":
            code["used_at"] = operation["now"]
            audit(state, f"{prefix}_redeem", code_id, None)
            return success(200, role=code["role"]) if prefix == "invite" else success(200, user_id=code["user_id"])
    error = "registration_rejected" if prefix == "invite" else "recovery_rejected"
    return rejection(401, error, "code_rejected")


def host_command(state: dict[str, Any], operation: dict[str, Any]) -> dict[str, Any]:
    if operation["action"] == "host_create_admin":
        return create_invite(state, {**operation, "role": "admin"}, None)
    for user_id, user in state["users"].items():
        if fold(user["nickname"]) == fold(operation["nickname"]) and user["role"] == "admin":
            return create_recovery(state, {**operation, "target_user_id": user_id, "kind": "replace-key"}, None)
    return {"status": None, "error": None, "reason": "host_refused"}


def evaluate(state: dict[str, Any], operation: dict[str, Any]) -> dict[str, Any]:
    action = operation["action"]
    if action == "set_role":
        state["users"][operation["user_id"]]["role"] = operation["role"]
        return success(200)
    if action.startswith("host_"):
        return host_command(state, operation)
    if action == "redeem_invite":
        return redeem(state, operation, "invites", "invite")
    if action == "redeem_recovery":
        return redeem(state, operation, "recovery_codes", "recovery")
    denied = authorize(state, operation)
    if denied:
        return denied
    if action == "list_users":
        return list_users(state, operation)
    if action == "list_invites":
        return list_invites(state, operation)
    if action == "create_invite":
        return create_invite(state, operation, operation["user_id"])
    if action == "create_recovery":
        return create_recovery(state, operation, operation["user_id"])
    if action == "revoke_invite":
        return revoke(state, operation, "invites", "invite")
    if action == "revoke_recovery":
        return revoke(state, operation, "recovery_codes", "recovery")
    raise AssertionError(f"unknown action {action}")
