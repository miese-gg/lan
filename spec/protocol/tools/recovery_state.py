"""Deterministic test model for recovery-code state transitions.

Inputs use symbolic account/key/backup identifiers. Structural encoding is covered by the
OpenAPI vectors; this model tests authorization state and mutation rules only.
"""

from __future__ import annotations

import unicodedata
from typing import Any


def nickname_key(value: str) -> str:
    return unicodedata.normalize("NFC", value).casefold()


def account_for_nickname(state: dict[str, Any], nickname: str) -> tuple[str, dict[str, Any]] | None:
    key = nickname_key(nickname)
    for user_id, account in state["accounts"].items():
        if nickname_key(account["nickname"]) == key:
            return user_id, account
    return None


def rejection(status: int, reason: str) -> dict[str, Any]:
    return {
        "status": status,
        "error": "recovery_rejected",
        "reason": reason,
        "backup_id": None,
        "voice_status": None,
    }


def prevalidate(
    state: dict[str, Any],
    operation: str,
    request: dict[str, Any],
    now: int,
    *,
    nip98_valid: bool = True,
) -> dict[str, Any]:
    """Return a commit context or rejection without mutating state."""
    if operation == "replace" and not nip98_valid:
        return rejection(401, "invalid_nip98")

    code = next(
        (item for item in state["codes"] if item["secret"] == request["recovery_code"]),
        None,
    )
    if code is None:
        return rejection(401, "wrong_code")

    expected_kind = "fetch-backup" if operation == "fetch" else "replace-key"
    if code["kind"] != expected_kind:
        return rejection(401, "wrong_kind")
    if code["revoked_at"] is not None:
        return rejection(401, "revoked_code")
    if code["redeemed_at"] is not None:
        return rejection(401, "used_code")
    if now >= code["expires_at"]:
        return rejection(401, "expired_code")

    if operation == "fetch":
        resolved = account_for_nickname(state, request["nickname"])
        if resolved is None:
            return rejection(401, "unknown_nickname")
        user_id, account = resolved
        if code["user_id"] != user_id:
            return rejection(401, "wrong_user")
    else:
        user_id = code["user_id"]
        account = state["accounts"][user_id]
        requested_pubkey = request["pubkey"]
        for existing in state["accounts"].values():
            if requested_pubkey == existing["active_pubkey"] or requested_pubkey in existing["revoked_pubkeys"]:
                return rejection(409, "duplicate_pubkey")

    return {
        "code": code,
        "user_id": user_id,
        "account": account,
        "operation": operation,
        "request": request,
    }


def success(
    state: dict[str, Any], context: dict[str, Any], now: int, *, voice_available: bool
) -> dict[str, Any]:
    """Atomically redeem the code and apply account changes."""
    code = context["code"]
    account = context["account"]
    request = context["request"]
    operation = context["operation"]
    code["redeemed_at"] = now

    if operation == "fetch":
        return {
            "status": 200,
            "error": None,
            "reason": "ok",
            "backup_id": account["backup_id"],
            "voice_status": None,
        }

    new_pubkey = request["pubkey"]
    if account["active_pubkey"] not in account["revoked_pubkeys"]:
        account["revoked_pubkeys"].append(account["active_pubkey"])
    account["active_pubkey"] = new_pubkey
    account["backup_id"] = request["ncryptsec"]
    for item in state["browser_sessions"] + state["browser_codes"]:
        unused = item.get("redeemed_at") is None
        if item["user_id"] == context["user_id"] and unused and item["revoked_at"] is None:
            item["revoked_at"] = now
    return {
        "status": 200,
        "error": None,
        "reason": "ok",
        "backup_id": None,
        "voice_status": "registered" if voice_available else "pending",
    }


def evaluate(
    state: dict[str, Any],
    operation: str,
    request: dict[str, Any],
    now: int,
    *,
    nip98_valid: bool = True,
    voice_available: bool = True,
) -> dict[str, Any]:
    context = prevalidate(state, operation, request, now, nip98_valid=nip98_valid)
    if "code" not in context:
        return context
    return success(state, context, now, voice_available=voice_available)
