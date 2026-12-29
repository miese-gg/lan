#!/usr/bin/env python3
"""Generate audit-entry and audit-reading vectors."""

from __future__ import annotations

import json
from pathlib import Path
from typing import Any

ROOT = Path(__file__).resolve().parents[1]
OUTPUT = ROOT / "test-vectors" / "audit-log-v1.json"
FLO, ANNI, BEN = "user_flo_1234", "user_anni_1234", "user_ben_1234"
INVITE, RECOVERY, RELEASE, GAME = "invite_test_0001", "recovery_test_0001", "release_test_0001", "quake-iii"


def entry(action: str, actor: str = ANNI, via: str | None = "desktop", **details: Any) -> dict[str, Any]:
    is_user = actor not in {"code", "host"}
    return {
        "at": "2026-12-27T12:00:00Z",
        "action": action,
        "actor_type": "user" if is_user else actor,
        "actor_user_id": actor if is_user else None,
        "via": via if is_user else None,
        "details": details,
    }


def main() -> None:
    log = [
        entry("invite_create", "host", invite_id=INVITE, role="admin"),
        entry("invite_redeem", "code", invite_id=INVITE, user_id=ANNI, role="admin"),
        entry("invite_create", via="panel", invite_id=INVITE, role="member"),
        entry("invite_redeem", "code", invite_id=INVITE, user_id=FLO, role="member"),
        entry("game_create", FLO, game_id=GAME),
        entry("artifact_create", FLO, sha256="aa" * 32),
        entry("release_publish", FLO, game_id=GAME, release_id=RELEASE, version="lan-2026.3"),
        entry("version_choose", game_id=GAME, version_rule="required", release_id=RELEASE),
        entry("version_choose", game_id=GAME, version_rule="newest", release_id=None),
        entry("release_yank", FLO, game_id=GAME, release_id=RELEASE, reason="Crashes when joining a server."),
        entry("release_unyank", game_id=GAME, release_id=RELEASE),
        entry("game_yank", via="panel", game_id=GAME, reason="Wrong license."),
        entry("game_unyank", game_id=GAME),
        entry("recovery_create", recovery_id=RECOVERY, user_id=FLO, kind="replace-key"),
        entry("recovery_redeem", "code", recovery_id=RECOVERY, user_id=FLO, kind="replace-key"),
        entry("recovery_create", "host", recovery_id=RECOVERY, user_id=ANNI, kind="replace-key"),
        entry("recovery_revoke", via="panel", recovery_id=RECOVERY, user_id=ANNI),
        entry("invite_revoke", via="panel", invite_id=INVITE),
        entry("key_rotate", FLO, user_id=FLO),
        entry("browser_code_create", FLO, user_id=FLO, purpose="member"),
        entry("browser_login", "code", user_id=FLO, purpose="member"),
        entry("game_edit", FLO, game_id=GAME),
        entry("picture_set", FLO, game_id=GAME, sha256="bb" * 32),
        entry("picture_remove", via="panel", game_id=GAME),
        entry("release_publish", "host", game_id="@miese-client", release_id=RELEASE, version="0.1.0"),
    ]
    entries = [{"seq": seq, **value} for seq, value in enumerate(log, 1)]
    # Gaps have no meaning.
    for number, value in enumerate(entries[20:], 25):
        value["seq"] = number

    def invalid(name: str, value: dict[str, Any], **changes: Any) -> dict[str, Any]:
        return {"name": name, "entry": {"seq": 1, **value, **changes}}

    revoke = entry("invite_revoke", invite_id=INVITE)
    create = {"invite_id": INVITE, "role": "member"}
    invalid_entries = [
        invalid("unknown-action", entry("invite_steal", invite_id=INVITE)),
        invalid("plaintext-invite-code", entry("invite_create", **create, code="LAN-7K2Q-9F")),
        invalid("key-backup", entry("key_rotate", FLO, user_id=FLO, ncryptsec="ncryptsec1test")),
        invalid("ip-address", entry("browser_login", "code", user_id=FLO, purpose="member", ip="192.168.1.23")),
        invalid("missing-reason", entry("release_yank", game_id=GAME, release_id=RELEASE)),
        invalid("missing-release", entry("release_unyank", game_id=GAME, release_id=None)),
        invalid("host-cannot-publish-games", entry("release_publish", "host", game_id=GAME, release_id=RELEASE, version="1")),
        invalid("user-cannot-publish-client", entry("release_publish", game_id="@miese-client", release_id=RELEASE, version="1")),
        invalid("registration-by-user", entry("invite_redeem", ANNI, user_id=FLO, **create)),
        invalid("user-without-id", revoke, actor_user_id=None),
        invalid("user-without-client", revoke, via=None),
        invalid("host-with-user-id", entry("invite_create", "host", **create), actor_user_id=ANNI),
        invalid("newest-with-release", entry("version_choose", game_id=GAME, version_rule="newest", release_id=RELEASE)),
        invalid("required-without-release", entry("version_choose", game_id=GAME, version_rule="required", release_id=None)),
        invalid("local-time", revoke, at="2026-12-27T12:00:00+01:00"),
    ]

    def read(name: str, seqs: list[int], next_before: int | None = None, user: str = ANNI, **query: Any) -> dict[str, Any]:
        return {"name": name, "operation": {"user_id": user, "query": query}, "expected": {"status": 200, "seqs": seqs, "next_before": next_before}}

    def refused(name: str, user: str | None, status: int, error: str) -> dict[str, Any]:
        return {"name": name, "operation": {"user_id": user, "query": {}}, "expected": {"status": status, "error": error}}

    reads = [
        read("newest-first", [29, 28, 27, 26, 25, *range(20, 0, -1)]),
        read("first-page", [29, 28, 27], 27, limit=3),
        read("next-page", [18, 17, 16], 16, limit=3, before=19),
        read("last-page-exactly-full", [3, 2, 1], limit=3, before=4),
        read("before-number-in-gap", [20, 19], 19, limit=2, before=23),
        read("before-first-entry", [], before=1),
        read("filter-action", [3, 1], action="invite_create"),
        read("filter-author-and-hub", [29, 7], action="release_publish"),
        read("filter-unused-action", [], action="mumble_rotate"),
        read("filter-user-acting-or-affected", [27, 26, 25, 20, 19, 15, 14, 10, 7, 6, 5, 4], user_id=FLO),
        read("filters-combine", [14], user_id=FLO, action="recovery_create"),
        read("filter-with-paging", [16], 16, action="recovery_create", limit=1),
        read("filter-unknown-user", [], user_id="user_unknown_1"),
        refused("member-cannot-read", BEN, 403, "admin_required"),
        refused("unauthenticated", None, 401, "authentication_required"),
    ]
    output = {
        "vector_version": 1,
        "description": "Audit entries with exact fields per action, entries that must never be written, and reading with filters and paging.",
        "roles": {FLO: "member", ANNI: "admin", BEN: "member"},
        "entries": entries,
        "invalid_entries": invalid_entries,
        "reads": reads,
    }
    OUTPUT.write_text(json.dumps(output, indent=2) + "\n", encoding="utf-8")
    print(f"wrote {OUTPUT.relative_to(ROOT)} with {len(entries)} entries, {len(invalid_entries)} invalid entries, and {len(reads)} reads")


if __name__ == "__main__":
    main()
