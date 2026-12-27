#!/usr/bin/env python3
"""Generate stateful browser-code, session, CSRF, and Origin vectors."""

from __future__ import annotations

import json
from pathlib import Path
from typing import Any

ROOT = Path(__file__).resolve().parents[1]
OUTPUT = ROOT / "test-vectors" / "browser-auth-state-v1.json"


def cookie(purpose: str, token: str, https: bool = False, clear: bool = False) -> str:
    name = ("__Host-" if https else "") + f"miese_{purpose}_session"
    value = "" if clear else token
    max_age = 0 if clear else 28800
    result = f"{name}={value}; HttpOnly; SameSite=Strict; Path=/; Max-Age={max_age}"
    return result + ("; Secure" if https else "")


def operation(action: str, request: dict[str, Any], **overrides: Any) -> dict[str, Any]:
    result = {
        "action": action,
        "user_id": "user_flo_1234",
        "now": 1500,
        "https": False,
        "origin": True,
        "commit_ok": True,
        "role_override": None,
        "request": request,
    }
    result.update(overrides)
    return result


def issue(user_id: str, purpose: str, code_id: str, **overrides: Any) -> dict[str, Any]:
    return operation(
        "issue",
        {"purpose": purpose},
        user_id=user_id,
        code={"id": code_id, "secret": code_id + "-secret"},
        **overrides,
    )


def exchange(code_secret: str, session_id: str = "session-new-1", **overrides: Any) -> dict[str, Any]:
    return operation(
        "exchange",
        {"code": code_secret},
        session={
            "id": session_id,
            "token": session_id + "-token",
            "csrf_token": session_id + "-csrf",
        },
        **overrides,
    )


def logout(token: str, csrf: str | None, **overrides: Any) -> dict[str, Any]:
    return operation("logout", {"token": token, "csrf": csrf}, **overrides)


def authorize(token: str, access: str, **overrides: Any) -> dict[str, Any]:
    return operation("authorize", {"token": token, "access": access}, **overrides)


def expected(
    status: int,
    reason: str,
    *,
    purpose: str | None = None,
    cookie_value: str | None = None,
    code_id: str | None = None,
    session_id: str | None = None,
) -> dict[str, Any]:
    return {
        "status": status,
        "reason": reason,
        "purpose": purpose,
        "cookie": cookie_value,
        "code_id": code_id,
        "session_id": session_id,
    }


def final(
    *,
    redeemed: list[str] | None = None,
    revoked: list[str] | None = None,
    issued: list[str] | None = None,
    created: list[str] | None = None,
    anni_role: str = "admin",
    audit: tuple[str, str] | None = None,
) -> dict[str, Any]:
    return {
        "redeemed_codes": sorted({"member-used", *(redeemed or [])}),
        "revoked_sessions": sorted({"member-revoked", *(revoked or [])}),
        "issued_codes": sorted(issued or []),
        "created_sessions": sorted(created or []),
        "issue_audit": [{"user_id": audit[0], "purpose": audit[1]}] if audit else [],
        "roles": {
            "user_flo_1234": "member",
            "user_anni_1234": anni_role,
        },
    }


def case(name: str, operations: list[dict[str, Any]], outcomes: list[dict[str, Any]], final_state: dict[str, Any], mode: str = "sequence") -> dict[str, Any]:
    return {"name": name, "mode": mode, "operations": operations, "expected": outcomes, "final": final_state}


def main() -> None:
    fixtures = {
        "accounts": {
            "user_flo_1234": {"nickname": "flo", "role": "member"},
            "user_anni_1234": {"nickname": "anni", "role": "admin"},
        },
        "codes": [
            {"id": "member-valid", "secret": "member-code-valid", "user_id": "user_flo_1234", "purpose": "member", "expires_at": 2000, "redeemed_at": None, "revoked_at": None},
            {"id": "member-boundary", "secret": "member-code-boundary", "user_id": "user_flo_1234", "purpose": "member", "expires_at": 1500, "redeemed_at": None, "revoked_at": None},
            {"id": "member-expired", "secret": "member-code-expired", "user_id": "user_flo_1234", "purpose": "member", "expires_at": 1400, "redeemed_at": None, "revoked_at": None},
            {"id": "member-used", "secret": "member-code-used", "user_id": "user_flo_1234", "purpose": "member", "expires_at": 2000, "redeemed_at": 1200, "revoked_at": None},
            {"id": "member-revoked", "secret": "member-code-revoked", "user_id": "user_flo_1234", "purpose": "member", "expires_at": 2000, "redeemed_at": None, "revoked_at": 1200},
            {"id": "admin-valid", "secret": "admin-code-valid", "user_id": "user_anni_1234", "purpose": "admin", "expires_at": 2000, "redeemed_at": None, "revoked_at": None},
        ],
        "sessions": [
            {"id": "member-valid", "token": "member-token-valid", "csrf_token": "csrf-member-valid", "user_id": "user_flo_1234", "purpose": "member", "expires_at": 2000, "revoked_at": None},
            {"id": "member-expired", "token": "member-token-expired", "csrf_token": "csrf-member-expired", "user_id": "user_flo_1234", "purpose": "member", "expires_at": 1400, "revoked_at": None},
            {"id": "member-revoked", "token": "member-token-revoked", "csrf_token": "csrf-member-revoked", "user_id": "user_flo_1234", "purpose": "member", "expires_at": 2000, "revoked_at": 1200},
            {"id": "admin-valid", "token": "admin-token-valid", "csrf_token": "csrf-admin-valid", "user_id": "user_anni_1234", "purpose": "admin", "expires_at": 2000, "revoked_at": None},
        ],
    }
    fixtures["issue_audit"] = []
    unchanged = final()
    valid_member_exchange = exchange("member-code-valid")
    valid_admin_exchange = exchange("admin-code-valid", "admin-session-new", user_id="user_anni_1234", https=True)
    cases = [
        case("valid-member-issue", [issue("user_flo_1234", "member", "issued-member")], [expected(201, "ok", purpose="member", code_id="issued-member")], final(issued=["issued-member"], audit=("user_flo_1234", "member"))),
        case("invalid-admin-issue-by-member", [issue("user_flo_1234", "admin", "issued-admin")], [expected(403, "purpose_role")], unchanged),
        case("valid-admin-issue-by-admin", [issue("user_anni_1234", "admin", "issued-admin")], [expected(201, "ok", purpose="admin", code_id="issued-admin")], final(issued=["issued-admin"], audit=("user_anni_1234", "admin"))),
        case("valid-member-issue-by-admin", [issue("user_anni_1234", "member", "issued-member-by-admin")], [expected(201, "ok", purpose="member", code_id="issued-member-by-admin")], final(issued=["issued-member-by-admin"], audit=("user_anni_1234", "member"))),
        case("invalid-issue-commit-failure", [issue("user_flo_1234", "member", "issued-member", commit_ok=False)], [expected(503, "commit_failed")], unchanged),
        case("valid-member-exchange-http", [valid_member_exchange], [expected(200, "ok", purpose="member", cookie_value=cookie("member", "session-new-1-token"), code_id="member-valid", session_id="session-new-1")], final(redeemed=["member-valid"], created=["session-new-1"])),
        case("valid-admin-exchange-https", [valid_admin_exchange], [expected(200, "ok", purpose="admin", cookie_value=cookie("admin", "admin-session-new-token", https=True), code_id="admin-valid", session_id="admin-session-new")], final(redeemed=["admin-valid"], created=["admin-session-new"])),
        case("invalid-exchange-wellformed-wrong-code", [exchange("wrong-but-wellformed-code")], [expected(401, "wrong_code")], unchanged),
        case("invalid-exchange-expired-code", [exchange("member-code-expired")], [expected(401, "expired_code")], unchanged),
        case("valid-exchange-just-before-expiry", [exchange("member-code-boundary", now=1499)], [expected(200, "ok", purpose="member", cookie_value=cookie("member", "session-new-1-token"), code_id="member-boundary", session_id="session-new-1")], final(redeemed=["member-boundary"], created=["session-new-1"])),
        case("invalid-exchange-at-expiry", [exchange("member-code-boundary", now=1500)], [expected(401, "expired_code")], unchanged),
        case("invalid-exchange-used-code", [exchange("member-code-used")], [expected(401, "used_code")], unchanged),
        case("invalid-exchange-revoked-code", [exchange("member-code-revoked")], [expected(401, "revoked_code")], unchanged),
        case("invalid-exchange-origin", [exchange("member-code-valid", origin=False)], [expected(403, "origin")], unchanged),
        case("invalid-admin-exchange-after-role-downgrade", [exchange("admin-code-valid", user_id="user_anni_1234", role_override="member")], [expected(403, "purpose_role")], final(anni_role="member")),
        case("invalid-exchange-commit-failure", [exchange("member-code-valid", commit_ok=False)], [expected(503, "commit_failed")], unchanged),
        case(
            "stateful-exchange-replay",
            [valid_member_exchange, valid_member_exchange],
            [expected(200, "ok", purpose="member", cookie_value=cookie("member", "session-new-1-token"), code_id="member-valid", session_id="session-new-1"), expected(401, "used_code")],
            final(redeemed=["member-valid"], created=["session-new-1"]),
        ),
        case(
            "concurrent-exchange-redemption",
            [exchange("member-code-valid", "race-winner"), exchange("member-code-valid", "race-loser")],
            [expected(200, "ok", purpose="member", cookie_value=cookie("member", "race-winner-token"), code_id="member-valid", session_id="race-winner"), expected(409, "redemption_race")],
            final(redeemed=["member-valid"], created=["race-winner"]),
            mode="race",
        ),
        case("valid-member-logout-http", [logout("member-token-valid", "csrf-member-valid")], [expected(204, "ok", purpose="member", cookie_value=cookie("member", "member-token-valid", clear=True), session_id="member-valid")], final(revoked=["member-valid"])),
        case("valid-admin-logout-https", [logout("admin-token-valid", "csrf-admin-valid", https=True)], [expected(204, "ok", purpose="admin", cookie_value=cookie("admin", "admin-token-valid", https=True, clear=True), session_id="admin-valid")], final(revoked=["admin-valid"])),
        case("invalid-logout-wrong-csrf", [logout("member-token-valid", "wrong-csrf")], [expected(403, "csrf")], unchanged),
        case("invalid-logout-missing-csrf", [logout("member-token-valid", None)], [expected(403, "csrf")], unchanged),
        case("invalid-logout-origin", [logout("member-token-valid", "csrf-member-valid", origin=False)], [expected(403, "origin")], unchanged),
        case("invalid-logout-expired-session", [logout("member-token-expired", "csrf-member-expired")], [expected(401, "session_rejected")], unchanged),
        case("invalid-authorize-expired-session", [authorize("member-token-expired", "member")], [expected(401, "session_rejected")], unchanged),
        case("invalid-authorize-revoked-session", [authorize("member-token-revoked", "member")], [expected(401, "session_rejected")], unchanged),
        case("invalid-admin-authorize-with-member-session", [authorize("member-token-valid", "admin")], [expected(403, "purpose_role")], unchanged),
        case("invalid-admin-authorize-after-role-downgrade", [authorize("admin-token-valid", "admin", user_id="user_anni_1234", role_override="member")], [expected(403, "purpose_role")], final(anni_role="member")),
        case("invalid-authorize-origin", [authorize("member-token-valid", "member", origin=False)], [expected(403, "origin")], unchanged),
        case("valid-member-authorize", [authorize("member-token-valid", "member")], [expected(200, "ok", purpose="member", session_id="member-valid")], unchanged),
        case("valid-admin-authorize", [authorize("admin-token-valid", "admin")], [expected(200, "ok", purpose="admin", session_id="admin-valid")], unchanged),
        case("invalid-logout-commit-failure", [logout("member-token-valid", "csrf-member-valid", commit_ok=False)], [expected(503, "commit_failed")], unchanged),
    ]
    output = {
        "vector_version": 1,
        "description": "Stateful browser-code/session behavior with symbolic secrets and exact final state checks.",
        "fixtures": fixtures,
        "cases": cases,
    }
    OUTPUT.write_text(json.dumps(output, indent=2) + "\n", encoding="utf-8")
    print(f"wrote {OUTPUT.relative_to(ROOT)} with {len(cases)} cases")


if __name__ == "__main__":
    main()
