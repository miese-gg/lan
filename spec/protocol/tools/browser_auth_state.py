"""Deterministic test model for browser-code, session, CSRF, and Origin rules."""

from __future__ import annotations

from typing import Any


def cookie_for(purpose: str, token: str, https: bool, *, clear: bool = False) -> str:
    name = f"miese_{purpose}_session"
    if https:
        name = "__Host-" + name
    value = "" if clear else token
    max_age = 0 if clear else 28800
    cookie = f"{name}={value}; HttpOnly; SameSite=Strict; Path=/; Max-Age={max_age}"
    if https:
        cookie += "; Secure"
    return cookie


def rejection(status: int, reason: str) -> dict[str, Any]:
    error = {
        401: "browser_auth_rejected",
        403: "browser_request_rejected",
        409: "browser_auth_rejected",
        503: "browser_auth_unavailable",
    }[status]
    return {
        "status": status,
        "error": error,
        "reason": reason,
        "purpose": None,
        "cookie": None,
        "code_id": None,
        "session_id": None,
    }


def success(
    status: int,
    *,
    purpose: str,
    cookie: str | None = None,
    code_id: str | None = None,
    session_id: str | None = None,
) -> dict[str, Any]:
    return {
        "status": status,
        "error": None,
        "reason": "ok",
        "purpose": purpose,
        "cookie": cookie,
        "code_id": code_id,
        "session_id": session_id,
    }


def find_session(state: dict[str, Any], token: str) -> dict[str, Any] | None:
    return next((session for session in state["sessions"] if session["token"] == token), None)


def valid_session(session: dict[str, Any], now: int) -> bool:
    return session["revoked_at"] is None and now < session["expires_at"]


def issue(state: dict[str, Any], operation: dict[str, Any]) -> dict[str, Any]:
    account = state["accounts"][operation["user_id"]]
    purpose = operation["request"].get("purpose", "member")
    if purpose == "admin" and account["role"] != "admin":
        return rejection(403, "purpose_role")
    if not operation["commit_ok"]:
        return rejection(503, "commit_failed")

    fixture = operation["code"]
    code = {
        "id": fixture["id"],
        "secret": fixture["secret"],
        "user_id": operation["user_id"],
        "purpose": purpose,
        "expires_at": operation["now"] + 300,
        "redeemed_at": None,
        "revoked_at": None,
    }
    state["codes"].append(code)
    state["issue_audit"].append({"user_id": operation["user_id"], "purpose": purpose})
    return success(201, purpose=purpose, code_id=code["id"])


def prevalidate_exchange(state: dict[str, Any], operation: dict[str, Any]) -> dict[str, Any]:
    if not operation["origin"]:
        return rejection(403, "origin")
    request = operation["request"]
    code = next((item for item in state["codes"] if item["secret"] == request["code"]), None)
    if code is None:
        return rejection(401, "wrong_code")
    if code["revoked_at"] is not None:
        return rejection(401, "revoked_code")
    if code["redeemed_at"] is not None:
        return rejection(401, "used_code")
    if operation["now"] >= code["expires_at"]:
        return rejection(401, "expired_code")

    account = state["accounts"][code["user_id"]]
    if code["purpose"] == "admin" and account["role"] != "admin":
        return rejection(403, "purpose_role")
    return {"code": code, "account": account}


def commit_exchange(
    state: dict[str, Any], operation: dict[str, Any], context: dict[str, Any]
) -> dict[str, Any]:
    if not operation["commit_ok"]:
        return rejection(503, "commit_failed")
    code = context["code"]
    fixture = operation["session"]
    code["redeemed_at"] = operation["now"]
    session = {
        "id": fixture["id"],
        "token": fixture["token"],
        "csrf_token": fixture["csrf_token"],
        "user_id": code["user_id"],
        "purpose": code["purpose"],
        "expires_at": operation["now"] + 28800,
        "revoked_at": None,
    }
    state["sessions"].append(session)
    cookie = cookie_for(code["purpose"], session["token"], operation["https"])
    return success(
        200,
        purpose=code["purpose"],
        cookie=cookie,
        code_id=code["id"],
        session_id=session["id"],
    )


def exchange(state: dict[str, Any], operation: dict[str, Any]) -> dict[str, Any]:
    context = prevalidate_exchange(state, operation)
    if "code" not in context:
        return context
    return commit_exchange(state, operation, context)


def logout(state: dict[str, Any], operation: dict[str, Any]) -> dict[str, Any]:
    if not operation["origin"]:
        return rejection(403, "origin")
    session = find_session(state, operation["request"]["token"])
    if session is None:
        return rejection(401, "session_rejected")
    if not valid_session(session, operation["now"]):
        return rejection(401, "session_rejected")
    if operation["request"].get("csrf") != session["csrf_token"]:
        return rejection(403, "csrf")
    if not operation["commit_ok"]:
        return rejection(503, "commit_failed")

    session["revoked_at"] = operation["now"]
    cookie = cookie_for(session["purpose"], session["token"], operation["https"], clear=True)
    return success(
        204,
        purpose=session["purpose"],
        cookie=cookie,
        session_id=session["id"],
    )


def authorize(state: dict[str, Any], operation: dict[str, Any]) -> dict[str, Any]:
    if not operation["origin"]:
        return rejection(403, "origin")
    session = find_session(state, operation["request"]["token"])
    if session is None or not valid_session(session, operation["now"]):
        return rejection(401, "session_rejected")
    access = operation["request"]["access"]
    if access == "admin":
        account = state["accounts"][session["user_id"]]
        if session["purpose"] != "admin" or account["role"] != "admin":
            return rejection(403, "purpose_role")
    return success(200, purpose=session["purpose"], session_id=session["id"])


def evaluate(state: dict[str, Any], operation: dict[str, Any]) -> dict[str, Any]:
    if operation.get("role_override") is not None:
        account = state["accounts"][operation["user_id"]]
        account["role"] = operation["role_override"]
    action = operation["action"]
    if action == "issue":
        return issue(state, operation)
    if action == "exchange":
        return exchange(state, operation)
    if action == "logout":
        return logout(state, operation)
    if action == "authorize":
        return authorize(state, operation)
    raise AssertionError(f"unknown action {action}")
