#!/usr/bin/env python3
"""Generate stateful admin-code vectors with hand-written outcomes."""

from __future__ import annotations

import json
from pathlib import Path
from typing import Any

from admin_codes_state import code_hash

ROOT = Path(__file__).resolve().parents[1]
OUTPUT = ROOT / "test-vectors" / "admin-codes-state-v1.json"
NOW = 100000
ANNI, FLO, JAN = "user_anni_1234", "user_flo_1234", "user_jan_1234"


def request(action: str, via: str = "desktop", user_id: str = ANNI, **values: Any) -> dict[str, Any]:
    operation = {
        "action": action,
        "via": via,
        "user_id": user_id,
        "authenticated": True,
        "csrf_origin_ok": via == "panel",
        "commit_ok": True,
        "now": NOW,
    }
    return {**operation, **values}


def invite(role: str = "member", number: int = 1, via: str = "desktop", **values: Any) -> dict[str, Any]:
    return request("create_invite", via, **{"role": role, "id": f"invite-new-{number}", "code": f"NEW-INVITE-{number}", **values})


def recovery(kind: str = "replace-key", number: int = 1, via: str = "desktop", target: str = FLO, **values: Any) -> dict[str, Any]:
    fields = {"target_user_id": target, "kind": kind, "id": f"recovery-new-{number}", "code": f"new_recovery_code_{number}"}
    return request("create_recovery", via, **{**fields, **values})


def redeem(kind: str, code: str, now: int = NOW) -> dict[str, Any]:
    return {"action": f"redeem_{kind}", "code": code, "now": now}


def host(action: str, nickname: str) -> dict[str, Any]:
    return {"action": action, "nickname": nickname, "id": "host-1", "code": "host_code_1", "commit_ok": True, "now": NOW}


def ok(status: int = 200, **values: Any) -> dict[str, Any]:
    return {"status": status, "reason": "ok", **values}


def no(status: int | None, reason: str) -> dict[str, Any]:
    return {"status": status, "reason": reason}


def entry(invite_id: str, status: str, code: str | None = None) -> dict[str, Any]:
    return {"id": invite_id, "status": status, "code": code}


def event(action: str, subject: str, actor: str | None = ANNI) -> dict[str, Any]:
    return {"action": action, "subject": subject, "actor": actor}


def main() -> None:
    def stored_invite(role: str, code: str, created_at: int, expires_at: int, **state: Any) -> dict[str, Any]:
        return {
            "role": role,
            "code": code if role == "member" else None,
            "code_hash": code_hash(code),
            "created_at": created_at,
            "expires_at": expires_at,
            "used_at": None,
            "revoked_at": None,
            **state,
        }

    def stored_recovery(user_id: str, code: str, **state: Any) -> dict[str, Any]:
        base = {"user_id": user_id, "kind": "fetch-backup", "code_hash": code_hash(code)}
        return {**base, "expires_at": NOW + 500, "used_at": None, "revoked_at": None, **state}

    fixtures = {
        "users": {
            ANNI: {"nickname": "anni", "role": "admin"},
            FLO: {"nickname": "Flö", "role": "member"},
            JAN: {"nickname": "jan", "role": "admin"},
        },
        "invites": {
            "invite-member": stored_invite("member", "OPEN-MEMBER", 500, NOW + 100),
            "invite-admin": stored_invite("admin", "OPEN-ADMIN-1", 400, NOW + 100),
            "invite-used": stored_invite("member", "USED-MEMBER", 300, NOW + 100, used_at=350),
            "invite-revoked": stored_invite("member", "REVOKED-MEMBER", 200, NOW + 100, revoked_at=250),
            "invite-expired": stored_invite("member", "EXPIRED-MEMBER", 100, NOW),
        },
        "recovery_codes": {
            "recovery-flo": stored_recovery(FLO, "open_recovery_flo"),
            "recovery-jan": stored_recovery(JAN, "open_recovery_jan"),
            "recovery-used": stored_recovery(FLO, "used_recovery_flo", used_at=50),
        },
        "audit": [],
    }
    open_invites = ["invite-admin", "invite-member"]
    open_recovery = ["recovery-flo", "recovery-jan"]

    def final(audit: list[Any] | None = None, invites: list[str] = open_invites, recoveries: list[str] = open_recovery) -> dict[str, Any]:
        """Open codes at the time of the last operation."""
        return {"open_invites": sorted(invites), "open_recovery_codes": sorted(recoveries), "audit": audit or []}

    unchanged = final()

    def case(name: str, operations: list[Any], expected: list[Any], end: dict[str, Any] = unchanged) -> dict[str, Any]:
        return {"name": name, "operations": operations, "expected": expected, "final": end}

    made = [event("invite_create", "invite-new-1")]
    invite_1 = final(made, [*open_invites, "invite-new-1"])
    replaced = [event("recovery_revoke", "recovery-flo"), event("recovery_create", "recovery-new-1")]
    recovery_1 = final(replaced, recoveries=["recovery-jan", "recovery-new-1"])
    day, quarter = NOW + 86400, NOW + 900
    forbidden = no(403, "panel_forbidden")
    not_admin = no(403, "not_admin")

    cases = [
        # Rights
        case("valid-desktop-creates-member-invite", [invite()], [ok(201, code="NEW-INVITE-1", expires_at=day)], invite_1),
        case("valid-panel-creates-member-invite", [invite(via="panel")], [ok(201, code="NEW-INVITE-1", expires_at=day)], invite_1),
        case("valid-desktop-creates-admin-invite", [invite("admin")], [ok(201, code="NEW-INVITE-1", expires_at=day)], invite_1),
        case("invalid-panel-creates-admin-invite", [invite("admin", via="panel")], [forbidden]),
        case("invalid-panel-creates-replace-key-code", [recovery(via="panel")], [forbidden]),
        case("invalid-panel-creates-fetch-backup-code", [recovery("fetch-backup", via="panel")], [forbidden]),
        case("invalid-panel-unknown-user-is-not-revealed", [recovery(via="panel", target="user_none_1234")], [forbidden]),
        case(
            "valid-panel-revokes-admin-invite-and-recovery-code",
            [request("revoke_invite", "panel", id="invite-admin"), request("revoke_recovery", "panel", id="recovery-flo")],
            [ok(revoked_at=NOW)] * 2,
            final([event("invite_revoke", "invite-admin"), event("recovery_revoke", "recovery-flo")], ["invite-member"], ["recovery-jan"]),
        ),
        case(
            "invalid-member-is-rejected-everywhere",
            [
                request("list_users", user_id=FLO),
                request("list_invites", user_id=FLO),
                invite(user_id=FLO),
                recovery(user_id=FLO),
                request("revoke_invite", user_id=FLO, id="missing"),
                request("revoke_recovery", user_id=FLO, id="missing"),
            ],
            [not_admin] * 6,
        ),
        case("invalid-unauthenticated", [invite(authenticated=False)], [no(401, "auth_rejected")]),
        case("invalid-panel-csrf-or-origin", [invite(via="panel", csrf_origin_ok=False)], [no(403, "csrf_origin_rejected")]),
        case(
            "invalid-role-removed-between-requests",
            [invite(), {"action": "set_role", "user_id": ANNI, "role": "member"}, invite(number=2), request("list_invites", "panel")],
            [ok(201, code="NEW-INVITE-1", expires_at=day), ok(), not_admin, not_admin],
            invite_1,
        ),
        # Invites
        case(
            "valid-invite-chosen-lifetime-boundary",
            [invite(expires_in_seconds=300), redeem("invite", "NEW-INVITE-1", NOW + 300), redeem("invite", "NEW-INVITE-1", NOW + 299)],
            [ok(201, code="NEW-INVITE-1", expires_at=NOW + 300), no(401, "code_rejected"), ok(role="member")],
            final([*made, event("invite_redeem", "invite-new-1", None)], []),
        ),
        case(
            "valid-admin-invite-grants-admin-once",
            [redeem("invite", "OPEN-ADMIN-1"), redeem("invite", "OPEN-ADMIN-1")],
            [ok(role="admin"), no(401, "code_rejected")],
            final([event("invite_redeem", "invite-admin", None)], ["invite-member"]),
        ),
        case(
            "valid-repeated-create-makes-second-invite",
            [invite(), invite(number=2)],
            [ok(201, code="NEW-INVITE-1", expires_at=day), ok(201, code="NEW-INVITE-2", expires_at=day)],
            final([*made, event("invite_create", "invite-new-2")], [*open_invites, "invite-new-1", "invite-new-2"]),
        ),
        case("stateful-invite-commit-failure", [invite(commit_ok=False), redeem("invite", "NEW-INVITE-1")], [no(503, "commit_failed"), no(401, "code_rejected")]),
        case(
            "valid-list-invites-hides-admin-and-closed-codes",
            [request("list_invites", "panel"), request("list_invites")],
            [
                ok(
                    invites=[
                        entry("invite-member", "open", "OPEN-MEMBER"),
                        entry("invite-admin", "open"),
                        entry("invite-used", "used"),
                        entry("invite-revoked", "revoked"),
                        entry("invite-expired", "expired"),
                    ],
                    next_after=None,
                )
            ]
            * 2,
        ),
        case(
            "valid-list-invites-filter-and-paging",
            [
                request("list_invites", status="expired"),
                request("list_invites", status="open", limit=1),
                request("list_invites", status="open", limit=1, after="invite-member"),
            ],
            [
                ok(invites=[entry("invite-expired", "expired")], next_after=None),
                ok(invites=[entry("invite-member", "open", "OPEN-MEMBER")], next_after="invite-member"),
                ok(invites=[entry("invite-admin", "open")], next_after=None),
            ],
        ),
        # Recovery codes
        case(
            "valid-new-recovery-code-replaces-other-kind",
            [recovery(), redeem("recovery", "open_recovery_flo"), redeem("recovery", "open_recovery_jan")],
            [ok(201, code="new_recovery_code_1", expires_at=quarter), no(401, "code_rejected"), ok(user_id=JAN)],
            final([*replaced, event("recovery_redeem", "recovery-jan", None)], recoveries=["recovery-new-1"]),
        ),
        case(
            "concurrent-recovery-codes-leave-one-open",
            [recovery(), recovery("fetch-backup", 2, user_id=JAN)],
            [ok(201, code="new_recovery_code_1", expires_at=quarter), ok(201, code="new_recovery_code_2", expires_at=quarter)],
            final(
                [*replaced, event("recovery_revoke", "recovery-new-1", JAN), event("recovery_create", "recovery-new-2", JAN)],
                recoveries=["recovery-jan", "recovery-new-2"],
            ),
        ),
        case(
            "valid-recovery-lifetime-boundary",
            [recovery(), redeem("recovery", "new_recovery_code_1", quarter), redeem("recovery", "new_recovery_code_1", quarter - 1)],
            [ok(201, code="new_recovery_code_1", expires_at=quarter), no(401, "code_rejected"), ok(user_id=FLO)],
            final([*replaced, event("recovery_redeem", "recovery-new-1", None)], [], []),
        ),
        case("invalid-recovery-unknown-user", [recovery(target="user_none_1234")], [no(404, "user_not_found")]),
        case(
            "stateful-recovery-commit-failure-keeps-old-code",
            [recovery(commit_ok=False), recovery()],
            [no(503, "commit_failed"), ok(201, code="new_recovery_code_1", expires_at=quarter)],
            recovery_1,
        ),
        # Revocation
        case(
            "valid-revoke-is-idempotent",
            [request("revoke_invite", id="invite-member"), request("revoke_invite", id="invite-member", now=NOW + 5)],
            [ok(revoked_at=NOW)] * 2,
            final([event("invite_revoke", "invite-member")], ["invite-admin"]),
        ),
        case("valid-revoke-expired-invite", [request("revoke_invite", id="invite-expired")], [ok(revoked_at=NOW)], final([event("invite_revoke", "invite-expired")])),
        case(
            "invalid-revoke-used-codes",
            [request("revoke_invite", id="invite-used"), request("revoke_recovery", id="recovery-used")],
            [no(409, "code_already_used")] * 2,
        ),
        case(
            "invalid-revoke-unknown-codes",
            [request("revoke_invite", id="missing"), request("revoke_recovery", id="missing")],
            [no(404, "invite_not_found"), no(404, "recovery_code_not_found")],
        ),
        case(
            "concurrent-revoke-wins-over-redeem",
            [request("revoke_recovery", id="recovery-flo"), redeem("recovery", "open_recovery_flo")],
            [ok(revoked_at=NOW), no(401, "code_rejected")],
            final([event("recovery_revoke", "recovery-flo")], recoveries=["recovery-jan"]),
        ),
        case(
            "concurrent-redeem-wins-over-revoke",
            [redeem("recovery", "open_recovery_flo"), request("revoke_recovery", id="recovery-flo")],
            [ok(user_id=FLO), no(409, "code_already_used")],
            final([event("recovery_redeem", "recovery-flo", None)], recoveries=["recovery-jan"]),
        ),
        case("stateful-revoke-commit-failure", [request("revoke_invite", id="invite-member", commit_ok=False)], [no(503, "commit_failed")]),
        # Users
        case(
            "valid-list-users",
            [request("list_users", "panel"), request("list_users", limit=2), request("list_users", after=FLO), request("list_users", q="FLO\u0308")],
            [ok(ids=[ANNI, FLO, JAN], next_after=None), ok(ids=[ANNI, FLO], next_after=FLO), ok(ids=[JAN], next_after=None), ok(ids=[FLO], next_after=None)],
        ),
        # Host commands
        case(
            "valid-host-creates-admin-invite",
            [host("host_create_admin", "mia"), redeem("invite", "host_code_1")],
            [ok(201, code="host_code_1", expires_at=day), ok(role="admin")],
            final([event("invite_create", "host-1", None), event("invite_redeem", "host-1", None)]),
        ),
        case(
            "valid-host-recovers-admin",
            [host("host_recover_admin", "jan"), redeem("recovery", "host_code_1")],
            [ok(201, code="host_code_1", expires_at=quarter), ok(user_id=JAN)],
            final(
                [event("recovery_revoke", "recovery-jan", None), event("recovery_create", "host-1", None), event("recovery_redeem", "host-1", None)],
                recoveries=["recovery-flo"],
            ),
        ),
        case("invalid-host-recovers-member-or-unknown", [host("host_recover_admin", "Flö"), host("host_recover_admin", "nobody")], [no(None, "host_refused")] * 2),
    ]
    output = {
        "vector_version": 1,
        "description": (
            "Admin rights by client type, invite and recovery-code state, and exact audit events. Concurrent cases list the "
            "serialized order. A null audit actor means a host command or a code redemption. A null status is a refused host command."
        ),
        "fixtures": fixtures,
        "cases": cases,
    }
    OUTPUT.write_text(json.dumps(output, indent=2) + "\n", encoding="utf-8")
    print(f"wrote {OUTPUT.relative_to(ROOT)} with {len(cases)} cases")


if __name__ == "__main__":
    main()
