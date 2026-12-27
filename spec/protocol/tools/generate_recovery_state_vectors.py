#!/usr/bin/env python3
"""Generate stateful recovery-code behavior vectors."""

from __future__ import annotations

import json
from pathlib import Path
from typing import Any

ROOT = Path(__file__).resolve().parents[1]
OUTPUT = ROOT / "test-vectors" / "recovery-state-v1.json"
FETCH_CODE = "fetch_flo_correct_01"
OTHER_FETCH_CODE = "fetch_anni_correct_01"
REPLACE_CODE = "replace_flo_correct_01"


def request(operation: str, code: str, **overrides: Any) -> dict[str, Any]:
    if operation == "fetch":
        result = {"nickname": "flo", "recovery_code": code}
    else:
        result = {
            "recovery_code": code,
            "pubkey": "key-flo-v2",
            "ncryptsec": "backup-flo-v2",
            "mumble_secret": "mumble-flo-v2",
        }
    result.update(overrides)
    return result


def operation(
    action: str,
    code: str,
    *,
    now: int = 1500,
    nip98_valid: bool = True,
    voice_available: bool = True,
    **overrides: Any,
) -> dict[str, Any]:
    return {
        "action": action,
        "now": now,
        "nip98_valid": nip98_valid,
        "voice_available": voice_available,
        "request": request(action, code, **overrides),
    }


def expected(
    status: int,
    reason: str,
    *,
    backup_id: str | None = None,
    voice_status: str | None = None,
) -> dict[str, Any]:
    return {
        "status": status,
        "reason": reason,
        "backup_id": backup_id,
        "voice_status": voice_status,
    }


def final(
    *,
    active: str = "key-flo-v1",
    backup: str = "backup-flo-v1",
    redeemed: list[str] | None = None,
    revoked: list[str] | None = None,
) -> dict[str, Any]:
    # Two fixtures begin already redeemed; expected finals include that baseline as well
    # as any codes redeemed by the operations under test.
    redeemed_codes = {"fetch-flo-used", "replace-flo-used", *(redeemed or [])}
    return {
        "user_id": "user_flo_1234",
        "active_pubkey": active,
        "backup_id": backup,
        "redeemed_codes": sorted(redeemed_codes),
        "revoked_pubkeys": sorted(revoked or []),
        # Only a successful key replacement revokes browser access, and only for that user.
        "revoked_browser_sessions": ["session-flo-admin", "session-flo-member"] if revoked else [],
        "revoked_browser_codes": ["login-flo-admin", "login-flo-member"] if revoked else [],
    }


def case(
    name: str,
    operations: list[dict[str, Any]],
    outcomes: list[dict[str, Any]],
    final_state: dict[str, Any],
    *,
    mode: str = "sequence",
) -> dict[str, Any]:
    return {
        "name": name,
        "mode": mode,
        "operations": operations,
        "expected": outcomes,
        "final": final_state,
    }


def main() -> None:
    fixtures = {
        "accounts": {
            "user_flo_1234": {
                "nickname": "flo",
                "role": "member",
                "active_pubkey": "key-flo-v1",
                "revoked_pubkeys": [],
                "backup_id": "backup-flo-v1",
            },
            "user_anni_1234": {
                "nickname": "anni",
                "role": "admin",
                "active_pubkey": "key-anni-v1",
                "revoked_pubkeys": [],
                "backup_id": "backup-anni-v1",
            },
        },
        "codes": [
            {"id": "fetch-flo-valid", "secret": FETCH_CODE, "kind": "fetch-backup", "user_id": "user_flo_1234", "expires_at": 2000, "redeemed_at": None, "revoked_at": None},
            {"id": "fetch-anni-valid", "secret": OTHER_FETCH_CODE, "kind": "fetch-backup", "user_id": "user_anni_1234", "expires_at": 2000, "redeemed_at": None, "revoked_at": None},
            {"id": "fetch-flo-expired", "secret": "fetch_flo_expired_01", "kind": "fetch-backup", "user_id": "user_flo_1234", "expires_at": 1400, "redeemed_at": None, "revoked_at": None},
            {"id": "fetch-flo-boundary", "secret": "fetch_flo_boundary_01", "kind": "fetch-backup", "user_id": "user_flo_1234", "expires_at": 1500, "redeemed_at": None, "revoked_at": None},
            {"id": "fetch-flo-used", "secret": "fetch_flo_used_01", "kind": "fetch-backup", "user_id": "user_flo_1234", "expires_at": 2000, "redeemed_at": 1200, "revoked_at": None},
            {"id": "fetch-flo-revoked", "secret": "fetch_flo_revoked_01", "kind": "fetch-backup", "user_id": "user_flo_1234", "expires_at": 2000, "redeemed_at": None, "revoked_at": 1200},
            {"id": "replace-flo-valid", "secret": REPLACE_CODE, "kind": "replace-key", "user_id": "user_flo_1234", "expires_at": 2000, "redeemed_at": None, "revoked_at": None},
            {"id": "replace-flo-expired", "secret": "replace_flo_expired_01", "kind": "replace-key", "user_id": "user_flo_1234", "expires_at": 1400, "redeemed_at": None, "revoked_at": None},
            {"id": "replace-flo-used", "secret": "replace_flo_used_01", "kind": "replace-key", "user_id": "user_flo_1234", "expires_at": 2000, "redeemed_at": 1200, "revoked_at": None},
        ],
        "browser_sessions": [
            {"id": "session-flo-member", "user_id": "user_flo_1234", "purpose": "member", "revoked_at": None},
            {"id": "session-flo-admin", "user_id": "user_flo_1234", "purpose": "admin", "revoked_at": None},
            {"id": "session-anni-admin", "user_id": "user_anni_1234", "purpose": "admin", "revoked_at": None},
        ],
        "browser_codes": [
            {"id": "login-flo-member", "user_id": "user_flo_1234", "purpose": "member", "redeemed_at": None, "revoked_at": None},
            {"id": "login-flo-admin", "user_id": "user_flo_1234", "purpose": "admin", "redeemed_at": None, "revoked_at": None},
            {"id": "login-flo-used", "user_id": "user_flo_1234", "purpose": "member", "redeemed_at": 1200, "revoked_at": None},
            {"id": "login-anni-member", "user_id": "user_anni_1234", "purpose": "member", "redeemed_at": None, "revoked_at": None},
        ],
    }

    valid_fetch = operation("fetch", FETCH_CODE)
    valid_replace = operation("replace", REPLACE_CODE)
    unchanged = final()
    cases = [
        case("valid-fetch", [valid_fetch], [expected(200, "ok", backup_id="backup-flo-v1")], final(redeemed=["fetch-flo-valid"])),
        case("valid-replace-voice-online", [valid_replace], [expected(200, "ok", voice_status="registered")], final(active="key-flo-v2", backup="backup-flo-v2", redeemed=["replace-flo-valid"], revoked=["key-flo-v1"])),
        case("valid-replace-voice-pending", [operation("replace", REPLACE_CODE, voice_available=False)], [expected(200, "ok", voice_status="pending")], final(active="key-flo-v2", backup="backup-flo-v2", redeemed=["replace-flo-valid"], revoked=["key-flo-v1"])),
        case("invalid-fetch-wellformed-wrong-code", [operation("fetch", "wrong_but_wellformed_123")], [expected(401, "wrong_code")], unchanged),
        case("invalid-replace-wellformed-wrong-code", [operation("replace", "wrong_but_wellformed_123")], [expected(401, "wrong_code")], unchanged),
        case("invalid-fetch-unknown-nickname", [operation("fetch", FETCH_CODE, nickname="unknown")], [expected(401, "unknown_nickname")], unchanged),
        case("invalid-fetch-code-bound-to-other-user", [operation("fetch", OTHER_FETCH_CODE)], [expected(401, "wrong_user")], unchanged),
        case("invalid-fetch-expired-code", [operation("fetch", "fetch_flo_expired_01")], [expected(401, "expired_code")], unchanged),
        case("valid-fetch-just-before-expiry", [operation("fetch", "fetch_flo_boundary_01", now=1499)], [expected(200, "ok", backup_id="backup-flo-v1")], final(redeemed=["fetch-flo-boundary"])),
        case("invalid-fetch-at-expiry-boundary", [operation("fetch", "fetch_flo_boundary_01", now=1500)], [expected(401, "expired_code")], unchanged),
        case("invalid-fetch-used-code", [operation("fetch", "fetch_flo_used_01")], [expected(401, "used_code")], final(redeemed=["fetch-flo-used"])),
        case("invalid-fetch-revoked-code", [operation("fetch", "fetch_flo_revoked_01")], [expected(401, "revoked_code")], unchanged),
        case("invalid-fetch-wrong-code-kind", [operation("fetch", REPLACE_CODE)], [expected(401, "wrong_kind")], unchanged),
        case("invalid-replace-wrong-code-kind", [operation("replace", FETCH_CODE)], [expected(401, "wrong_kind")], unchanged),
        case("invalid-replace-expired-code", [operation("replace", "replace_flo_expired_01")], [expected(401, "expired_code")], unchanged),
        case("invalid-replace-used-code", [operation("replace", "replace_flo_used_01")], [expected(401, "used_code")], final(redeemed=["replace-flo-used"])),
        case("invalid-replace-nip98-does-not-redeem", [operation("replace", REPLACE_CODE, nip98_valid=False)], [expected(401, "invalid_nip98")], unchanged),
        case("invalid-replace-duplicate-pubkey", [operation("replace", REPLACE_CODE, pubkey="key-anni-v1")], [expected(409, "duplicate_pubkey")], unchanged),
        case(
            "stateful-fetch-replay",
            [valid_fetch, valid_fetch],
            [expected(200, "ok", backup_id="backup-flo-v1"), expected(401, "used_code")],
            final(redeemed=["fetch-flo-valid"]),
        ),
        case(
            "stateful-replace-replay",
            [valid_replace, valid_replace],
            [expected(200, "ok", voice_status="registered"), expected(401, "used_code")],
            final(active="key-flo-v2", backup="backup-flo-v2", redeemed=["replace-flo-valid"], revoked=["key-flo-v1"]),
        ),
        case(
            "concurrent-fetch-redemption",
            [valid_fetch, valid_fetch],
            [expected(200, "ok", backup_id="backup-flo-v1"), expected(401, "redemption_race")],
            final(redeemed=["fetch-flo-valid"]),
            mode="race",
        ),
        case(
            "concurrent-replace-redemption",
            [valid_replace, operation("replace", REPLACE_CODE, pubkey="key-flo-v3", ncryptsec="backup-flo-v3", mumble_secret="mumble-flo-v3")],
            [expected(200, "ok", voice_status="registered"), expected(409, "redemption_race")],
            final(active="key-flo-v2", backup="backup-flo-v2", redeemed=["replace-flo-valid"], revoked=["key-flo-v1"]),
            mode="race",
        ),
    ]

    output = {
        "vector_version": 1,
        "description": (
            "Stateful recovery-code behavior. Symbolic keys/backups are assumed schema-valid; "
            "error reasons are test labels, while every rejection maps to recovery_rejected."
        ),
        "fixtures": fixtures,
        "cases": cases,
    }
    OUTPUT.write_text(json.dumps(output, indent=2) + "\n", encoding="utf-8")
    print(f"wrote {OUTPUT.relative_to(ROOT)} with {len(cases)} cases")


if __name__ == "__main__":
    main()
