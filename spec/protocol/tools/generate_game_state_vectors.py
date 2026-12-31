#!/usr/bin/env python3
"""Generate stateful game-creation and catalogue vectors with hand-written outcomes."""

from __future__ import annotations

import json
from pathlib import Path
from typing import Any

ROOT = Path(__file__).resolve().parents[1]
OUTPUT = ROOT / "test-vectors" / "game-state-v1.json"
FLO_KEY, FLO_OLD_KEY, ANNI_KEY, UNKNOWN_KEY = "11" * 32, "12" * 32, "22" * 32, "33" * 32
FLO, ANNI = "user_flo_1234", "user_anni_1234"
NEW = {"game_id": "new-game", "title": "New Game", "description_md": "Clan-made.", "tags": ["racing", "arcade"], "players": {"min": 1, "max": 6}}
NEW_TAGS = ["arcade", "racing"]
QUAKE = {"game_id": "quake-iii", "title": "Quake III", "description_md": "Clan maps.", "tags": ["arena", "shooter"], "players": {"min": 2, "max": 16}}
RACER = {"game_id": "uber-racer", "title": "Über Racer 100%", "description_md": "", "tags": ["racing"]}
YANKED = {"game_id": "yanked-game", "title": "Yanked", "description_md": "", "tags": []}
CLIENT = {"game_id": "@miese-client", "title": "miese.gg client", "description_md": "", "tags": []}


def create(auth: str = FLO_KEY, request: dict[str, Any] = NEW, commit_ok: bool = True, **changes: Any) -> dict[str, Any]:
    return {"action": "create", "auth_pubkey": auth, "commit_ok": commit_ok, "request": {**request, **changes}}


def get(game_id: str, auth: str = ANNI_KEY) -> dict[str, Any]:
    return {"action": "get", "auth_pubkey": auth, "game_id": game_id}


def listing(auth: str = ANNI_KEY, **query: Any) -> dict[str, Any]:
    return {"action": "list", "auth_pubkey": auth, "query": query}


def rejected(status: int, reason: str) -> dict[str, Any]:
    return {"status": status, "reason": reason}


def game(status: int, request: dict[str, Any], owner: str, next_seq: int, latest: int | None, **changes: Any) -> dict[str, Any]:
    view = {
        "players": None,
        **request,
        "owner_user_id": owner,
        "yanked": False,
        "next_version_seq": next_seq,
        "latest_version_seq": latest,
        **changes,
    }
    return {"status": status, "reason": "ok", "game": view}


def page(ids: list[str], next_after: str | None = None) -> dict[str, Any]:
    return {"status": 200, "reason": "ok", "game_ids": ids, "next_after": next_after}


def stored(request: dict[str, Any], owner: str, releases: list[dict[str, Any]], yanked: bool = False) -> dict[str, Any]:
    metadata = {key: value for key, value in request.items() if key != "game_id"}
    return {"players": None, **metadata, "owner_user_id": owner, "yanked": yanked, "releases": releases}


def release(version_seq: int, yanked: bool = False) -> dict[str, Any]:
    return {"version_seq": version_seq, "yanked": yanked}


def main() -> None:
    fixtures = {
        "keys": {
            FLO_KEY: {"user_id": FLO, "status": "active"},
            FLO_OLD_KEY: {"user_id": FLO, "status": "revoked"},
            ANNI_KEY: {"user_id": ANNI, "status": "active"},
        },
        "games": {
            "@miese-client": stored(CLIENT, None, [release(1)]),
            "quake-iii": stored(QUAKE, FLO, [release(1), release(2), release(3, yanked=True)]),
            "uber-racer": stored(RACER, ANNI, []),
            "yanked-game": stored(YANKED, FLO, [release(1)], yanked=True),
        },
        "audit_events": 0,
    }
    owners = {"@miese-client": None, "quake-iii": FLO, "uber-racer": ANNI, "yanked-game": FLO}
    unchanged = {"game_owners": owners, "audit_events": 0}
    flo_added = {"game_owners": {**owners, "new-game": FLO}, "audit_events": 1}
    anni_added = {"game_owners": {**owners, "new-game": ANNI}, "audit_events": 1}

    created = game(201, NEW, FLO, 1, None, tags=NEW_TAGS)
    existing = game(200, NEW, FLO, 1, None, tags=NEW_TAGS)
    quake = game(200, QUAKE, FLO, 4, 2)
    conflict = rejected(409, "game_id_conflict")
    unauthenticated = rejected(401, "auth_rejected")

    def case(name: str, operations: list[Any], expected: list[Any], final: dict[str, Any] = unchanged) -> dict[str, Any]:
        mode = "race" if name.startswith("concurrent-") else "sequence"
        return {"name": name, "mode": mode, "operations": operations, "expected": expected, "final": final}

    cases = [
        case("valid-create-sorts-tags", [create()], [created], flo_added),
        case(
            "valid-create-then-visible",
            [create(), get("new-game"), listing()],
            [created, existing, page(["new-game", "quake-iii", "uber-racer"])],
            flo_added,
        ),
        case("valid-idempotent-retry", [create(), create()], [created, existing], flo_added),
        case("valid-retry-ignores-tag-order", [create(), create(tags=NEW_TAGS)], [created, existing], flo_added),
        case("valid-retry-after-releases", [create(request=QUAKE)], [quake]),
        case(
            "valid-duplicate-title",
            [create(title="Quake III")],
            [game(201, NEW, FLO, 1, None, tags=NEW_TAGS, title="Quake III")],
            flo_added,
        ),
        case("invalid-id-owned-by-other-user", [create(ANNI_KEY, QUAKE)], [conflict]),
        case("invalid-retry-different-title", [create(), create(title="Other")], [created, conflict], flo_added),
        case("invalid-retry-different-description", [create(), create(description_md="Other")], [created, conflict], flo_added),
        case("invalid-retry-different-tags", [create(), create(tags=["racing"])], [created, conflict], flo_added),
        case("invalid-retry-different-players", [create(), create(players={"min": 1, "max": 7})], [created, conflict], flo_added),
        case("invalid-yanked-id-stays-claimed", [create(request=YANKED), create(ANNI_KEY, YANKED)], [conflict, conflict]),
        case("invalid-create-revoked-key", [create(FLO_OLD_KEY)], [unauthenticated]),
        case("invalid-create-unknown-key", [create(UNKNOWN_KEY)], [unauthenticated]),
        case(
            "stateful-commit-failure-then-retry",
            [create(commit_ok=False), get("new-game"), create()],
            [rejected(503, "commit_failed"), rejected(404, "game_not_found"), created],
            flo_added,
        ),
        case(
            "concurrent-same-id-different-users",
            [create(ANNI_KEY), create()],
            [game(201, NEW, ANNI, 1, None, tags=NEW_TAGS), conflict],
            anni_added,
        ),
        case("concurrent-identical-create", [create(), create()], [created, existing], flo_added),
        case("valid-get-skips-yanked-release", [get("quake-iii")], [quake]),
        case("valid-get-yanked-game", [get("yanked-game")], [game(200, YANKED, FLO, 2, 1, yanked=True)]),
        case("valid-get-reserved-client", [get("@miese-client")], [game(200, CLIENT, None, 2, 1)]),
        case("invalid-get-missing", [get("missing-game")], [rejected(404, "game_not_found")]),
        case("invalid-reads-revoked-key", [get("quake-iii", FLO_OLD_KEY), listing(FLO_OLD_KEY)], [unauthenticated] * 2),
        case("valid-list-hides-yanked-and-reserved", [listing()], [page(["quake-iii", "uber-racer"])]),
        case(
            "valid-list-pagination",
            [listing(limit=1), listing(limit=1, after="quake-iii")],
            [page(["quake-iii"], "quake-iii"), page(["uber-racer"])],
        ),
        case("valid-list-after-unknown-id", [listing(after="r")], [page(["uber-racer"])]),
        case("valid-list-tag-is-exact", [listing(tag="racing"), listing(tag="race")], [page(["uber-racer"]), page([])]),
        case("valid-list-query-title-unicode", [listing(q="ÜBER"), listing(q="u\u0308ber")], [page(["uber-racer"])] * 2),
        case("valid-list-query-game-id", [listing(q="uber-r")], [page(["uber-racer"])]),
        case("valid-list-query-is-literal", [listing(q="%"), listing(q="_")], [page(["uber-racer"]), page([])]),
        case(
            "valid-list-filters-combine",
            [listing(q="quake", tag="arena"), listing(q="quake", tag="racing")],
            [page(["quake-iii"]), page([])],
        ),
    ]
    output = {
        "vector_version": 1,
        "description": "Game creation, ownership, permanent IDs, and catalogue reads with exact final owners and audit counts.",
        "fixtures": fixtures,
        "cases": cases,
    }
    OUTPUT.write_text(json.dumps(output, indent=2) + "\n", encoding="utf-8")
    print(f"wrote {OUTPUT.relative_to(ROOT)} with {len(cases)} cases")


if __name__ == "__main__":
    main()
