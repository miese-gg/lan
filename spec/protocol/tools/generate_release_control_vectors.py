#!/usr/bin/env python3
"""Generate vectors for withdrawing releases/games, version rules, and play decisions."""

from __future__ import annotations

import json
from pathlib import Path
from typing import Any

ROOT = Path(__file__).resolve().parents[1]
OUTPUT = ROOT / "test-vectors" / "release-control-v1.json"
OWNER, MEMBER, ADMIN = "user_flo_1234", "user_ben_1234", "user_anni_1234"
R1, R2, R3, OTHER = "release-quake-1", "release-quake-2", "release-quake-3", "release-other-1"
REASON = "Crashes when joining a server."


def op(action: str, user: str = ADMIN, client: str = "desktop", commit_ok: bool = True, **values: Any) -> dict[str, Any]:
    return {"action": action, "user_id": user, "client": client, "commit_ok": commit_ok, **values}


def yank(release_id: str = R3, user: str = ADMIN, reason: str = REASON, **options: Any) -> dict[str, Any]:
    return op("yank_release", user, release_id=release_id, reason=reason, **options)


def undo(release_id: str = R3, user: str = ADMIN, **options: Any) -> dict[str, Any]:
    return op("undo_release", user, release_id=release_id, **options)


def yank_game(user: str = ADMIN, game_id: str = "quake-iii", **options: Any) -> dict[str, Any]:
    return op("yank_game", user, game_id=game_id, reason=REASON, **options)


def undo_game(user: str = ADMIN, **options: Any) -> dict[str, Any]:
    return op("undo_game", user, game_id="quake-iii", **options)


def choose(release_id: str | None = R2, required: bool = False, user: str = ADMIN, game_id: str = "quake-iii", **options: Any) -> dict[str, Any]:
    return op("choose", user, game_id=game_id, release_id=release_id, required=required, **options)


def game(rule: str = "newest", selected: int | None = None, latest: int | None = 3, yanked: list[int] | None = None, reason: str | None = None) -> dict[str, Any]:
    return {"yank_reason": reason, "version_rule": rule, "latest_seq": latest, "selected_seq": selected, "yanked_seqs": yanked or []}


def ok(**values: Any) -> dict[str, Any]:
    return {"status": 200, "game": game(**values)}


def no(status: int, error: str) -> dict[str, Any]:
    return {"status": status, "error": error}


def event(action: str, actor: str = ADMIN, release_id: str | None = None, detail: str | None = None) -> dict[str, Any]:
    return {"action": action, "actor": actor, "game_id": "quake-iii", "release_id": release_id, "detail": detail}


def case(name: str, operations: list[Any], expected: list[Any], audit: list[Any] | None = None) -> dict[str, Any]:
    return {"name": name, "operations": operations, "expected": expected, "audit": audit or []}


def main() -> None:
    def releases(ids: list[str]) -> dict[str, Any]:
        return {release_id: {"version_seq": seq, "yank_reason": None} for seq, release_id in enumerate(ids, 1)}

    fixtures = {
        "roles": {OWNER: "member", MEMBER: "member", ADMIN: "admin"},
        "games": {
            "quake-iii": {"owner": OWNER, "yank_reason": None, "rule": "newest", "selected": None, "releases": releases([R1, R2, R3])},
            "other-game": {"owner": MEMBER, "yank_reason": None, "rule": "newest", "selected": None, "releases": releases([OTHER])},
        },
        "audit": [],
    }
    withdrawn, admin_only = ok(latest=2, yanked=[3]), no(403, "admin_required")
    not_owner, desktop_only = no(403, "release_ownership_rejected"), no(403, "admin_desktop_required")
    yanked_event = event("release_yank", ADMIN, R3, REASON)
    chosen, required = event("version_choose", ADMIN, R2, "recommended"), event("version_choose", ADMIN, R2, "required")
    cases = [
        case("owner-withdraws-own-release", [yank(user=OWNER)], [withdrawn], [event("release_yank", OWNER, R3, REASON)]),
        case("admin-withdraws-release", [yank()], [withdrawn], [yanked_event]),
        case("panel-withdraws-release", [yank(client="panel")], [withdrawn], [yanked_event]),
        case("member-cannot-withdraw-release", [yank(user=MEMBER)], [not_owner]),
        case("owner-has-no-panel-rights", [yank(user=OWNER, client="panel")], [admin_only]),
        case("repeated-withdrawal-keeps-first-reason", [yank(), yank(reason="Other")], [withdrawn, withdrawn], [yanked_event]),
        case("all-releases-withdrawn", [yank(R1), yank(R2), yank(R3)], [ok(yanked=[1]), ok(yanked=[1, 2]), ok(latest=None, yanked=[1, 2, 3])], [event("release_yank", ADMIN, item, REASON) for item in (R1, R2, R3)]),
        case("admin-undoes-release", [yank(), undo()], [withdrawn, ok()], [yanked_event, event("release_unyank", ADMIN, R3)]),
        case("owner-cannot-undo", [yank(user=OWNER), undo(user=OWNER)], [withdrawn, admin_only], [event("release_yank", OWNER, R3, REASON)]),
        case("panel-cannot-undo", [yank(), undo(client="panel"), yank_game(), undo_game(client="panel")], [withdrawn, desktop_only, ok(latest=2, yanked=[3], reason=REASON), desktop_only], [yanked_event, event("game_yank", detail=REASON)]),
        case("undo-without-withdrawal", [undo(), undo_game()], [ok(), ok()]),
        case("unknown-release", [yank("release-unknown"), yank("release-unknown", user=MEMBER), undo("release-unknown")], [no(404, "release_not_found")] * 3),
        case("admin-withdraws-and-restores-game", [yank_game(), undo_game()], [ok(reason=REASON), ok()], [event("game_yank", detail=REASON), event("game_unyank")]),
        case("owner-cannot-withdraw-game", [yank_game(user=OWNER)], [admin_only]),
        case("unknown-game", [yank_game(game_id="missing"), choose(game_id="missing")], [no(404, "game_not_found")] * 2),
        case("recommend-then-require-then-newest", [choose(), choose(required=True), choose(None)], [ok(rule="recommended", selected=2), ok(rule="required", selected=2), ok()], [chosen, required, event("version_choose", detail="newest")]),
        case("panel-chooses-version", [choose(required=True, client="panel")], [ok(rule="required", selected=2)], [required]),
        case("repeated-choice", [choose(), choose()], [ok(rule="recommended", selected=2)] * 2, [chosen]),
        case("only-admins-choose", [choose(user=OWNER), choose(user=MEMBER)], [admin_only] * 2),
        case("choose-unknown-release", [choose("release-unknown")], [no(404, "release_not_found")]),
        case("choose-release-of-other-game", [choose(OTHER)], [no(409, "release_game_mismatch")]),
        case("choose-withdrawn-release", [yank(), choose(R3)], [withdrawn, no(409, "release_state_rejected")], [yanked_event]),
        case("choose-in-withdrawn-game", [yank_game(), choose()], [ok(reason=REASON), no(409, "release_state_rejected")], [event("game_yank", detail=REASON)]),
        case("withdrawing-selected-release-clears-choice", [choose(required=True), yank(R2), undo(R2)], [ok(rule="required", selected=2), ok(yanked=[2]), ok()], [required, event("release_yank", ADMIN, R2, REASON), event("release_unyank", ADMIN, R2)]),
        case("withdrawing-other-release-keeps-choice", [choose(), yank()], [ok(rule="recommended", selected=2), ok(rule="recommended", selected=2, latest=2, yanked=[3])], [chosen, yanked_event]),
        case("withdrawing-game-keeps-choice", [choose(), yank_game(), undo_game()], [ok(rule="recommended", selected=2), ok(rule="recommended", selected=2, reason=REASON), ok(rule="recommended", selected=2)], [chosen, event("game_yank", detail=REASON), event("game_unyank")]),
        case("commit-failure-changes-nothing", [choose(), yank(R2, commit_ok=False), choose(None, commit_ok=False), choose()], [ok(rule="recommended", selected=2), no(503, "game_unavailable"), no(503, "game_unavailable"), ok(rule="recommended", selected=2)], [chosen]),
    ]

    def decision(name: str, state: dict[str, Any] | None, installed: int, can_play: bool = True, offer: int | None = None, withdrawn: bool = False, older: bool = False, build: bool = True) -> dict[str, Any]:
        return {"name": name, "game": state, "installed_seq": installed, "has_build": build, "expected": {"can_play": can_play, "offer_seq": offer, "warn_withdrawn": withdrawn, "warn_older": older}}

    decisions = [
        decision("newest-installed", game(), 3),
        decision("newer-release-offered", game(), 2, offer=3),
        decision("newer-release-without-build", game(), 2, build=False),
        decision("withdrawn-with-newer-release", game(yanked=[2]), 2, offer=3, withdrawn=True),
        decision("withdrawn-newest-offers-older", game(latest=2, yanked=[3]), 3, offer=2, withdrawn=True, older=True),
        decision("withdrawn-only-release", game(latest=None, yanked=[1]), 1, withdrawn=True),
        decision("recommended-installed-hides-newer", game("recommended", 2), 2),
        decision("recommended-offered-to-older", game("recommended", 2), 1, offer=2),
        decision("recommended-does-not-pull-back-newer", game("recommended", 2), 3),
        decision("required-installed", game("required", 2), 2),
        decision("required-blocks-older", game("required", 2), 1, can_play=False, offer=2),
        decision("required-blocks-newer", game("required", 2), 3, can_play=False, offer=2, older=True),
        decision("required-without-build", game("required", 2), 3, build=False),
        decision("withdrawn-game-ignores-required", game("required", 2, reason=REASON), 1, withdrawn=True),
        decision("hub-unreachable", None, 1),
    ]
    release_id = "release_01J3RELEASE7K2P"
    requests = [
        ("YankRequest", "valid-reason", True, {"reason": REASON}),
        ("YankRequest", "invalid-missing-reason", False, {}),
        ("YankRequest", "invalid-empty-reason", False, {"reason": ""}),
        ("YankRequest", "invalid-blank-reason", False, {"reason": "  "}),
        ("YankRequest", "invalid-long-reason", False, {"reason": "x" * 501}),
        ("ChooseVersionRequest", "valid-recommended", True, {"release_id": release_id, "required": False}),
        ("ChooseVersionRequest", "valid-required", True, {"release_id": release_id, "required": True}),
        ("ChooseVersionRequest", "valid-newest", True, {"release_id": None, "required": False}),
        ("ChooseVersionRequest", "invalid-newest-required", False, {"release_id": None, "required": True}),
        ("ChooseVersionRequest", "invalid-missing-required", False, {"release_id": release_id}),
        ("ChooseVersionRequest", "invalid-missing-release", False, {"required": False}),
    ]
    output = {
        "vector_version": 1,
        "description": "Withdrawing releases and games, version rules, exact audit events, and the client's decision for an installed game.",
        "requests": [{"schema": schema, "name": name, "valid": valid, "request": value} for schema, name, valid, value in requests],
        "fixtures": fixtures,
        "cases": cases,
        "play_decisions": decisions,
    }
    OUTPUT.write_text(json.dumps(output, indent=2) + "\n", encoding="utf-8")
    print(f"wrote {OUTPUT.relative_to(ROOT)} with {len(requests)} requests, {len(cases)} cases, and {len(decisions)} decisions")


if __name__ == "__main__":
    main()
